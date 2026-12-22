//go:build windows

package local

import (
	"context"
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
)

var _ vfs.Writer = FS{}

var (
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	procCopyFileExW  = kernel32.NewProc("CopyFileExW")
	copyProgressCall = syscall.NewCallback(copyProgress)
)

const (
	copyFileFailIfExists = 0x1
	copyFileCopySymlink  = 0x800
	progressContinue     = 0
	progressCancel       = 1
)

// longPath returns p in the `\\?\` form that raw Win32 calls need for paths
// longer than MAX_PATH. The os package does this on its own; CopyFileEx,
// MoveFileEx and friends do not.
func longPath(p string) string {
	if strings.HasPrefix(p, `\\?\`) || strings.HasPrefix(p, `\\.\`) {
		return p
	}
	if strings.HasPrefix(p, `\\`) {
		return `\\?\UNC\` + filepath.Clean(p)[2:]
	}
	if filepath.IsAbs(p) {
		return `\\?\` + filepath.Clean(p)
	}
	return p
}

func utf16(p string) (*uint16, error) { return windows.UTF16PtrFromString(longPath(p)) }

// Mkdir creates one folder.
func (FS) Mkdir(path string) error {
	p, err := utf16(path)
	if err != nil {
		return err
	}
	if err := windows.CreateDirectory(p, nil); err != nil {
		return &os.PathError{Op: "mkdir", Path: path, Err: err}
	}
	return nil
}

// Rename moves from to to without replacing an existing entry.
func (FS) Rename(from, to string) error { return moveFile(from, to, 0) }

// RenameReplace moves from to to, replacing a file to in one step.
// MoveFileEx refuses to replace read-only files, so to loses that first
// and gets it back if it cannot be replaced.
func (FS) RenameReplace(from, to string) error {
	if t, err := utf16(to); err == nil {
		if attrs, err := windows.GetFileAttributes(t); err == nil && attrs&windows.FILE_ATTRIBUTE_READONLY != 0 {
			windows.SetFileAttributes(t, attrs&^windows.FILE_ATTRIBUTE_READONLY)
			if err := moveFile(from, to, windows.MOVEFILE_REPLACE_EXISTING); err != nil {
				windows.SetFileAttributes(t, attrs)
				return err
			}
			return nil
		}
	}
	return moveFile(from, to, windows.MOVEFILE_REPLACE_EXISTING)
}

// Flush writes the content of the file at path to the disk. Read-only
// files lose the attribute while the handle is open, since flushing needs
// write access.
func (FS) Flush(path string) error {
	p, err := utf16(path)
	if err != nil {
		return err
	}
	if attrs, err := windows.GetFileAttributes(p); err == nil && attrs&windows.FILE_ATTRIBUTE_READONLY != 0 {
		windows.SetFileAttributes(p, attrs&^windows.FILE_ATTRIBUTE_READONLY)
		defer windows.SetFileAttributes(p, attrs)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return &os.PathError{Op: "flush", Path: path, Err: err}
	}
	defer windows.CloseHandle(h)
	if err := windows.FlushFileBuffers(h); err != nil {
		return &os.PathError{Op: "flush", Path: path, Err: err}
	}
	return nil
}

func moveFile(from, to string, flags uint32) error {
	f, err := utf16(from)
	if err != nil {
		return err
	}
	t, err := utf16(to)
	if err != nil {
		return err
	}
	if err := windows.MoveFileEx(f, t, flags); err != nil {
		if errors.Is(err, windows.ERROR_NOT_SAME_DEVICE) {
			err = crossVolume{err}
		}
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}

// crossVolume is an error of the system that matches vfs.ErrCrossVolume.
type crossVolume struct{ error }

func (e crossVolume) Is(target error) bool { return target == vfs.ErrCrossVolume }
func (e crossVolume) Unwrap() error        { return e.error }

// Remove deletes a file, link or empty folder. Read-only entries lose the
// attribute first, as Explorer does.
func (FS) Remove(path string) error {
	p, err := utf16(path)
	if err != nil {
		return err
	}
	attrs, err := windows.GetFileAttributes(p)
	if err != nil {
		return &os.PathError{Op: "remove", Path: path, Err: err}
	}
	if attrs&windows.FILE_ATTRIBUTE_READONLY != 0 {
		windows.SetFileAttributes(p, attrs&^windows.FILE_ATTRIBUTE_READONLY)
	}
	// A folder link is a folder to the file system but holds nothing.
	if attrs&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		err = windows.RemoveDirectory(p)
	} else {
		err = windows.DeleteFile(p)
	}
	if err != nil {
		if attrs&windows.FILE_ATTRIBUTE_READONLY != 0 {
			windows.SetFileAttributes(p, attrs)
		}
		return &os.PathError{Op: "remove", Path: path, Err: err}
	}
	return nil
}

// copyState is what the progress callback of one CopyFileEx call needs.
type copyState struct {
	ctx      context.Context
	progress func(done, total int64)
}

var (
	copies  sync.Map // id -> *copyState
	copySeq atomic.Uintptr
)

// copyProgress is the LPPROGRESS_ROUTINE of CopyFileEx. The LARGE_INTEGER
// arguments fit in one register on 64-bit Windows, the only targets.
func copyProgress(total, done, streamSize, streamDone int64, stream, reason uint32, src, dst, data uintptr) uintptr {
	v, ok := copies.Load(data)
	if !ok {
		return progressContinue
	}
	s := v.(*copyState)
	if s.progress != nil {
		s.progress(done, total)
	}
	if s.ctx.Err() != nil {
		return progressCancel
	}
	return progressContinue
}

// copyFileEx calls CopyFileEx with the progress state id; a variable for
// tests.
var copyFileEx = func(src, dst *uint16, id, flags uintptr) error {
	r, _, err := procCopyFileExW.Call(uintptr(unsafe.Pointer(src)), uintptr(unsafe.Pointer(dst)),
		copyProgressCall, id, 0, flags)
	if r != 0 {
		return nil
	}
	return err
}

// CopyFile copies src to dst with CopyFileEx, which keeps times, attributes
// and alternate data streams and removes dst itself when cancelled. It
// copies a symbolic link only with the symlink privilege, and then without
// its attributes, creation and access time; without the privilege
// copyFileLink does.
func (f FS) CopyFile(ctx context.Context, src, dst string, overwrite bool, progress func(done, total int64)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s, err := utf16(src)
	if err != nil {
		return err
	}
	d, err := utf16(dst)
	if err != nil {
		return err
	}
	flags := uintptr(copyFileCopySymlink)
	var hadAttrs uint32 // of dst, if they were removed
	if overwrite {
		// CopyFileEx refuses to replace hidden or read-only files.
		if attrs, err := windows.GetFileAttributes(d); err == nil &&
			attrs&(windows.FILE_ATTRIBUTE_READONLY|windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_SYSTEM) != 0 {
			hadAttrs = attrs
			windows.SetFileAttributes(d, windows.FILE_ATTRIBUTE_NORMAL)
		}
	} else {
		flags |= copyFileFailIfExists
	}
	id := copySeq.Add(1)
	copies.Store(id, &copyState{ctx: ctx, progress: progress})
	defer copies.Delete(id)
	e := copyFileEx(s, d, id, flags)
	if e == nil {
		if attrs, err := windows.GetFileAttributes(s); err == nil && attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			if _, ok := symlinkData(src); ok {
				f.copyLinkMeta(src, dst)
			}
		}
		return nil
	}
	if errors.Is(e, windows.ERROR_REQUEST_ABORTED) && ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(e, windows.ERROR_PRIVILEGE_NOT_HELD) {
		if data, ok := symlinkData(src); ok { // dst is untouched but for its attributes
			err := f.copyFileLink(src, dst, data, overwrite)
			if err != nil && hadAttrs != 0 {
				windows.SetFileAttributes(d, hadAttrs)
			}
			return err
		}
	}
	if errors.Is(e, windows.ERROR_FILE_EXISTS) || errors.Is(e, windows.ERROR_ALREADY_EXISTS) {
		e = os.ErrExist
	}
	return &os.LinkError{Op: "copy", Old: src, New: dst, Err: e}
}

// CopyDirLink creates dst as folder and gives it the reparse data of src
// (junction or symlink target), its times and attributes. Symlinks need
// developer mode or the symlink privilege (admin), junctions do not.
func (f FS) CopyDirLink(src, dst string) error {
	data, err := readReparse(src)
	if err != nil {
		return &os.PathError{Op: "readlink", Path: src, Err: err}
	}
	d, err := utf16(dst)
	if err != nil {
		return err
	}
	if err := windows.CreateDirectory(d, nil); err != nil {
		return &os.PathError{Op: "mkdir", Path: dst, Err: err}
	}
	if err := writeReparse(dst, data); err != nil {
		windows.RemoveDirectory(d)
		if !errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD) {
			return &os.PathError{Op: "link", Path: dst, Err: err}
		}
		// Elevated, the privilege is there but not enabled without developer
		// mode; CreateSymbolicLink enables it.
		target, rerr := winpath.Readlink(src)
		if rerr != nil {
			return &os.PathError{Op: "link", Path: dst, Err: symlinkErr(err)}
		}
		if err := f.Symlink(target, dst, true); err != nil {
			return err
		}
	}
	f.copyLinkMeta(src, dst)
	return nil
}

func openReparse(path string, access uint32) (windows.Handle, error) {
	p, err := utf16(path)
	if err != nil {
		return 0, err
	}
	return windows.CreateFile(p, access,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
}

func readReparse(path string) ([]byte, error) {
	h, err := openReparse(path, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h)
	buf := make([]byte, windows.MAXIMUM_REPARSE_DATA_BUFFER_SIZE)
	var n uint32
	if err := windows.DeviceIoControl(h, windows.FSCTL_GET_REPARSE_POINT, nil, 0, &buf[0], uint32(len(buf)), &n, nil); err != nil {
		return nil, err
	}
	return buf[:n], nil
}

func writeReparse(path string, data []byte) error {
	h, err := openReparse(path, windows.GENERIC_WRITE)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return setReparse(h, data)
}

// setReparse makes the empty file or folder h a link; a variable for tests.
var setReparse = func(h windows.Handle, data []byte) error {
	var n uint32
	return windows.DeviceIoControl(h, windows.FSCTL_SET_REPARSE_POINT, &data[0], uint32(len(data)), nil, 0, &n, nil)
}

// metaAttrs are the attributes CopyMeta carries over.
const metaAttrs = windows.FILE_ATTRIBUTE_READONLY | windows.FILE_ATTRIBUTE_HIDDEN |
	windows.FILE_ATTRIBUTE_SYSTEM | windows.FILE_ATTRIBUTE_ARCHIVE | windows.FILE_ATTRIBUTE_NOT_CONTENT_INDEXED

// CopyMeta copies attributes and the three times of folder or link src to
// dst; links are not followed.
func (FS) CopyMeta(src, dst string) error {
	s, err := utf16(src)
	if err != nil {
		return err
	}
	var fa windows.Win32FileAttributeData
	if err := windows.GetFileAttributesEx(s, windows.GetFileExInfoStandard, (*byte)(unsafe.Pointer(&fa))); err != nil {
		return &os.PathError{Op: "stat", Path: src, Err: err}
	}
	h, err := openReparse(dst, windows.FILE_WRITE_ATTRIBUTES)
	if err != nil {
		return &os.PathError{Op: "open", Path: dst, Err: err}
	}
	err = windows.SetFileTime(h, &fa.CreationTime, &fa.LastAccessTime, &fa.LastWriteTime)
	windows.CloseHandle(h)
	if err != nil {
		return &os.PathError{Op: "settime", Path: dst, Err: err}
	}
	if a := fa.FileAttributes & metaAttrs; a != 0 {
		d, _ := utf16(dst)
		if err := windows.SetFileAttributes(d, a); err != nil {
			return &os.PathError{Op: "chattr", Path: dst, Err: err}
		}
	}
	return nil
}

// HardLink gives the file src the further name dst (os.Link).
func (FS) HardLink(src, dst string) error {
	err := os.Link(winpath.Exact(src), winpath.Exact(dst))
	if le, ok := err.(*os.LinkError); ok {
		return &os.LinkError{Op: le.Op, Old: src, New: dst, Err: le.Err}
	}
	return err
}

// symlinkUnprivileged lets CreateSymbolicLink work without the privilege
// in developer mode.
const symlinkUnprivileged = 0x2

var createSymbolicLink = windows.CreateSymbolicLink // a variable for tests

// errSymlinkPrivilege is the missing symlink privilege: a permission error,
// so that "Retry as admin" is offered.
var errSymlinkPrivilege = privilegeError{}

type privilegeError struct{}

func (privilegeError) Error() string {
	return "symbolic links need developer mode or administrator rights"
}
func (privilegeError) Is(target error) bool { return target == fs.ErrPermission }
func (privilegeError) Unwrap() error        { return windows.ERROR_PRIVILEGE_NOT_HELD }

// symlinkErr maps the missing privilege to errSymlinkPrivilege.
func symlinkErr(err error) error {
	if errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD) {
		return errSymlinkPrivilege
	}
	if errors.Is(err, windows.ERROR_FILE_EXISTS) || errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return os.ErrExist
	}
	return err
}

// Symlink creates the symbolic link dst to target; dir makes it a folder
// link (not derived from the target, which may be missing or relative).
func (FS) Symlink(target, dst string, dir bool) error {
	d, err := utf16(dst)
	if err != nil {
		return err
	}
	t, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	flags := uint32(symlinkUnprivileged)
	if dir {
		flags |= windows.SYMBOLIC_LINK_FLAG_DIRECTORY
	}
	if err := createSymbolicLink(d, t, flags); err != nil {
		return &os.LinkError{Op: "symlink", Old: target, New: dst, Err: symlinkErr(err)}
	}
	return nil
}

// Junction creates the folder dst as junction to the absolute folder
// target.
func (FS) Junction(target, dst string) error {
	if !filepath.IsAbs(target) {
		return &os.LinkError{Op: "junction", Old: target, New: dst, Err: errors.New("the target is not an absolute path")}
	}
	d, err := utf16(dst)
	if err != nil {
		return err
	}
	if err := windows.CreateDirectory(d, nil); err != nil {
		return &os.LinkError{Op: "junction", Old: target, New: dst, Err: symlinkErr(err)}
	}
	if err := writeReparse(dst, mountPointData(target)); err != nil {
		windows.RemoveDirectory(d)
		return &os.LinkError{Op: "junction", Old: target, New: dst, Err: err}
	}
	return nil
}

// mountPointData is the reparse data of a junction to target: substitute
// name `\??\target` (as mklink /J writes it), print name target (REPARSE_DATA_BUFFER).
func mountPointData(target string) []byte {
	target = filepath.Clean(target)
	sub := windows.StringToUTF16(`\??\` + target)
	prt := windows.StringToUTF16(target)
	subN, prtN := (len(sub)-1)*2, (len(prt)-1)*2 // bytes without the NUL
	pathLen := subN + 2 + prtN + 2
	b := make([]byte, 8+8+pathLen)
	le := binary.LittleEndian
	le.PutUint32(b[0:], windows.IO_REPARSE_TAG_MOUNT_POINT)
	le.PutUint16(b[4:], uint16(8+pathLen)) // ReparseDataLength
	le.PutUint16(b[8:], 0)                 // SubstituteNameOffset
	le.PutUint16(b[10:], uint16(subN))
	le.PutUint16(b[12:], uint16(subN+2)) // PrintNameOffset
	le.PutUint16(b[14:], uint16(prtN))
	p := b[16:]
	for i, c := range sub {
		le.PutUint16(p[2*i:], c)
	}
	p = p[subN+2:]
	for i, c := range prt {
		le.PutUint16(p[2*i:], c)
	}
	return b
}
