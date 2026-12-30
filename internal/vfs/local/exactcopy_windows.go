package local

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
)

// copyBlock is how much CopyFile reads at once, and so how often it reports.
const copyBlock = 1 << 20

// fileAttrs are the attributes CopyFile carries over.
const fileAttrs = windows.FILE_ATTRIBUTE_READONLY | windows.FILE_ATTRIBUTE_HIDDEN | windows.FILE_ATTRIBUTE_SYSTEM | windows.FILE_ATTRIBUTE_TEMPORARY

// CopyFile is FS.CopyFile without CopyFileEx, which knows only paths: source
// and target stay the files that were opened and checked, whatever becomes of
// their paths meanwhile. A link at dst is not written through.
func (Exact) CopyFile(ctx context.Context, src, dst string, overwrite bool, progress func(done, total int64)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := copyExact(ctx, src, dst, overwrite, progress)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
		return err
	}
	if errors.Is(err, fs.ErrExist) {
		err = os.ErrExist
	}
	return &os.LinkError{Op: "copy", Old: src, New: dst, Err: err}
}

func copyExact(ctx context.Context, src, dst string, overwrite bool, progress func(done, total int64)) error {
	if done, err := copyLinkExact(src, dst, overwrite); done || err != nil {
		return err
	}
	s, err := platform.OpenContent(src)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(s)
	c := copying{ctx: ctx, src: s, progress: progress}
	if c.basic, err = basicOf(s); err != nil {
		return err
	}
	if err := c.findStreams(); err != nil {
		return err
	}
	// Created encrypted, no plain content ever gets to the disk.
	encrypted := c.basic.attributes & windows.FILE_ATTRIBUTE_ENCRYPTED
	attributes := encrypted | windows.FILE_ATTRIBUTE_NORMAL
	err = fs.ErrNotExist
	if overwrite {
		c.dst, err = platform.ReplaceContent(dst, attributes)
	}
	if !overwrite || errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		c.dst, err = platform.CreateContent(dst, attributes)
	}
	if err != nil {
		return err
	}
	defer windows.CloseHandle(c.dst)
	ok := false
	defer func() { // after a panic of progress too
		if !ok {
			drop(c.dst)
		}
	}()
	if encrypted != 0 {
		i, err := basicOf(c.dst)
		if err != nil {
			return err
		}
		if i.attributes&windows.FILE_ATTRIBUTE_ENCRYPTED == 0 {
			return windows.ERROR_ENCRYPTION_FAILED
		}
	}
	if err := c.run(); err != nil {
		return err
	}
	ok = true
	return nil
}

// copyLinkExact copies src if it is a symbolic link, with its times and
// attributes; done tells whether it is one.
func copyLinkExact(src, dst string, overwrite bool) (done bool, err error) {
	s, err := platform.OpenExact(src, readAttrs)
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(s)
	i, err := basicOf(s)
	if err != nil || i.attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0 {
		return false, err
	}
	data, err := reparseOf(s)
	if err != nil || len(data) < 4 || binary.LittleEndian.Uint32(data) != windows.IO_REPARSE_TAG_SYMLINK {
		return false, err
	}
	if !overwrite {
		return true, makeLink(dst, false, data, s)
	}
	at := filepath.Join(filepath.Dir(dst), fmt.Sprintf(".duxnav-link-%08x", rand.Uint32()))
	if err := makeLink(at, false, data, s); err != nil {
		return true, err
	}
	if err := platform.RenameExact(at, dst, true); err != nil {
		if rerr := platform.RemoveExact(at); rerr != nil {
			dlog.Printf("remove what was begun: %v", rerr)
		}
		return true, err
	}
	return true, nil
}

// copying is one copy between two open files.
type copying struct {
	ctx         context.Context
	src, dst    windows.Handle
	basic       basicInfo // of src
	streams     []stream  // besides the content
	size        int64     // of the content
	done, total int64     // with the streams
	progress    func(done, total int64)
	buf         []byte
}

type stream struct {
	name string // ":name:$DATA"
	size int64
}

func (c *copying) run() error {
	if err := c.report(0); err != nil {
		return err
	}
	c.buf = make([]byte, copyBlock)
	if err := c.content(c.src, c.dst, c.size); err != nil {
		return err
	}
	if err := c.copyStreams(); err != nil {
		return err
	}
	if err := c.copyEAs(); err != nil {
		return err
	}
	// Last, since writing changes the times. The rest is as CopyFileEx does it.
	return setBasic(c.dst, basicInfo{
		written:    c.basic.written,
		attributes: c.basic.attributes&fileAttrs | windows.FILE_ATTRIBUTE_ARCHIVE,
	})
}

// report tells how far the copy is; it may block. The error is that of a
// cancelled copy.
func (c *copying) report(n int) error {
	c.done += int64(n)
	if c.progress != nil {
		c.progress(c.done, max(c.done, c.total)) // src may have grown
	}
	return c.ctx.Err()
}

// content copies from src, of about size bytes, to dst.
func (c *copying) content(src, dst windows.Handle, size int64) error {
	if size > copyBlock {
		// A full disk shows at once, and the file is in fewer pieces.
		err := windows.SetFileInformationByHandle(dst, windows.FileAllocationInfo, (*byte)(unsafe.Pointer(&size)), uint32(unsafe.Sizeof(size)))
		if err == windows.ERROR_DISK_FULL {
			return err
		}
	}
	for {
		var n uint32
		err := windows.ReadFile(src, c.buf, &n, nil)
		if err != nil && err != windows.ERROR_HANDLE_EOF {
			return err
		}
		if n == 0 {
			return nil
		}
		for b := c.buf[:n]; len(b) > 0; {
			var w uint32
			if err := windows.WriteFile(dst, b, &w, nil); err != nil {
				return err
			}
			b = b[w:]
		}
		if err := c.report(int(n)); err != nil {
			return err
		}
	}
}

// findStreams sets the sizes and the alternate data streams of src.
func (c *copying) findStreams() error {
	var fi windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(c.src, &fi); err != nil {
		return err
	}
	c.size = int64(fi.FileSizeHigh)<<32 | int64(fi.FileSizeLow)
	c.total = c.size
	if !volumeHas(c.src, windows.FILE_NAMED_STREAMS) {
		return nil
	}
	buf := alignedBytes(4096)
	for {
		err := windows.GetFileInformationByHandleEx(c.src, windows.FileStreamInfo, &buf[0], uint32(len(buf)))
		if err == nil {
			break
		}
		if err == windows.ERROR_HANDLE_EOF { // none at all
			return nil
		}
		if err != windows.ERROR_MORE_DATA && err != windows.ERROR_INSUFFICIENT_BUFFER || len(buf) >= 1<<24 {
			return err
		}
		buf = alignedBytes(2 * len(buf))
	}
	for { // FILE_STREAM_INFO: offset of the next, length of the name, size, allocated, name
		le := binary.LittleEndian
		next, length := le.Uint32(buf), le.Uint32(buf[4:])
		name := make([]uint16, length/2)
		for i := range name {
			name[i] = le.Uint16(buf[24+2*i:])
		}
		if s := (stream{windows.UTF16ToString(name), int64(le.Uint64(buf[8:]))}); s.name != "::$DATA" && strings.HasSuffix(s.name, ":$DATA") {
			c.streams = append(c.streams, s)
			c.total += s.size
		}
		if next == 0 {
			return nil
		}
		buf = buf[next:]
	}
}

// alignedBytes returns a buffer for structures that Windows wants aligned, which
// a slice of bytes on the stack is not.
func alignedBytes(n int) []byte {
	b := make([]uint64, (n+7)/8)
	return unsafe.Slice((*byte)(unsafe.Pointer(&b[0])), n)
}

// copyStreams copies the alternate data streams, if the target can have any
// (CopyFileEx leaves them out there too).
func (c *copying) copyStreams() error {
	if len(c.streams) == 0 || !volumeHas(c.dst, windows.FILE_NAMED_STREAMS) {
		return nil
	}
	for _, s := range c.streams {
		if err := c.copyStream(s); err != nil {
			return i18n.Errorf("data stream %s: %w", s.name, err)
		}
	}
	return nil
}

func (c *copying) copyStream(s stream) error {
	from, err := platform.OpenStream(c.src, s.name, false)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(from)
	to, err := platform.OpenStream(c.dst, s.name, true)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(to)
	return c.content(from, to, s.size)
}

// copyEAs copies the extended attributes, if the target can have any.
func (c *copying) copyEAs() error {
	if !volumeHas(c.src, windows.FILE_SUPPORTS_EXTENDED_ATTRIBUTES) || !volumeHas(c.dst, windows.FILE_SUPPORTS_EXTENDED_ATTRIBUTES) {
		return nil
	}
	buf := alignedBytes(1 << 17) // Windows allows 64 KB
	var iosb windows.IO_STATUS_BLOCK
	err := windows.NtQueryEaFile(c.src, &iosb, &buf[0], uint32(len(buf)), false, nil, 0, nil, true)
	if err == windows.STATUS_NO_EAS_ON_FILE || err == windows.STATUS_EAS_NOT_SUPPORTED {
		return nil
	}
	if err != nil {
		return i18n.Errorf("extended attributes: %w", ntErrno(err))
	}
	if buf = userEAs(buf); len(buf) == 0 {
		return nil
	}
	if err := windows.NtSetEaFile(c.dst, &iosb, &buf[0], uint32(len(buf))); err != nil {
		return i18n.Errorf("extended attributes: %w", ntErrno(err))
	}
	return nil
}

func ntErrno(err error) error {
	if s, ok := err.(windows.NTStatus); ok {
		return s.Errno()
	}
	return err
}

// userEAs returns the list of extended attributes (FILE_FULL_EA_INFORMATION)
// without those that only Windows itself may set.
func userEAs(list []byte) []byte {
	var out []byte
	last := 0
	le := binary.LittleEndian
	for {
		next := le.Uint32(list)
		size := 8 + int(list[5]) + 1 + int(le.Uint16(list[6:])) // name with a 0, value
		if name := string(list[8 : 8+int(list[5])]); !strings.HasPrefix(strings.ToUpper(name), "$KERNEL.") {
			for len(out)%4 != 0 {
				out = append(out, 0)
			}
			if len(out) > 0 {
				le.PutUint32(out[last:], uint32(len(out)-last))
			}
			last = len(out)
			out = append(out, list[:size]...)
			le.PutUint32(out[last:], 0)
		}
		if next == 0 {
			return out
		}
		list = list[next:]
	}
}

// volumeHas reports whether the file system of the file open as h has the
// feature flag.
func volumeHas(h windows.Handle, flag uint32) bool {
	var flags uint32
	err := windows.GetVolumeInformationByHandle(h, nil, 0, nil, nil, &flags, nil, 0)
	return err == nil && flags&flag != 0
}
