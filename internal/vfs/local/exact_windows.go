package local

import (
	"context"
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
)

// Exact is FS for the elevated helper: what it creates, renames or changes lies
// where the path says. If a folder on the way is a link, also one that took its
// place a moment ago, the error is platform.ErrNotThere and nothing happens
// where it leads to. A link at the path itself is not followed either. The
// targets of links it lists are not touched.
type Exact struct{ FS }

var _ vfs.Writer = Exact{}

// List is FS.List, but a link is a folder if it says so itself: its target may
// lie anywhere, also on a server that would get the logon of an administrator.
func (e Exact) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	return e.list(ctx, dir, nil, false, out)
}

// ListChecked is FS.ListChecked for List.
func (e Exact) ListChecked(ctx context.Context, dir string, check func(real string) error, out func([]vfs.Entry)) error {
	return e.list(ctx, dir, check, false, out)
}

// Stat is FS.Stat with links as in List.
func (Exact) Stat(dir, name string) (vfs.Entry, error) { return stat(dir, name, false) }

const (
	shareAll  = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
	readAttrs = windows.FILE_READ_ATTRIBUTES | windows.SYNCHRONIZE
)

// RemoveExact is platform.RemoveExact: unlike FS it never deletes by the path.
func (Exact) RemoveExact(path string) error { return removeExact(path) }

// Create writes a new file; it fails if path exists.
func (Exact) Create(path string, data []byte) error {
	h, err := platform.CreateExact(path, false, windows.FILE_WRITE_DATA|windows.DELETE, windows.FILE_SHARE_READ, nil)
	if err != nil {
		return &os.PathError{Op: "create", Path: path, Err: err}
	}
	defer windows.CloseHandle(h)
	for len(data) > 0 {
		var n uint32
		if err := windows.WriteFile(h, data[:min(len(data), 1<<20)], &n, nil); err != nil {
			drop(h)
			return &os.PathError{Op: "write", Path: path, Err: err}
		}
		data = data[n:]
	}
	return nil
}

// drop removes the new entry open as h with the right DELETE.
func drop(h windows.Handle) {
	del := byte(1)
	if err := windows.SetFileInformationByHandle(h, windows.FileDispositionInfo, &del, 1); err != nil {
		dlog.Printf("remove what was begun: %v", err)
	}
}

// CreateWithACL is FS.CreateWithACL.
func (Exact) CreateWithACL(path, model string) (bool, error) {
	m, err := platform.OpenExact(model, windows.READ_CONTROL)
	if noModel(err) {
		return false, nil
	}
	if err != nil {
		return false, &os.PathError{Op: "read rights of", Path: model, Err: err}
	}
	defer windows.CloseHandle(m)
	sd, err := windows.GetSecurityInfo(m, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if noACLs(err) {
		return false, nil
	}
	if err != nil {
		return false, &os.PathError{Op: "read rights of", Path: model, Err: err}
	}
	if own, err := ownRights(sd); err != nil || !own {
		return false, err
	}
	h, err := platform.CreateExact(path, false, windows.GENERIC_WRITE|windows.WRITE_DAC, windows.FILE_SHARE_READ|windows.FILE_SHARE_DELETE, sd)
	if err != nil {
		return false, &os.PathError{Op: "create", Path: path, Err: err}
	}
	defer windows.CloseHandle(h)
	keepAutoInherit(h, sd)
	return true, nil
}

// Mkdir creates one folder.
func (Exact) Mkdir(path string) error {
	h, err := platform.CreateExact(path, true, windows.FILE_READ_ATTRIBUTES, shareAll, nil)
	if err != nil {
		return &os.PathError{Op: "mkdir", Path: path, Err: err}
	}
	windows.CloseHandle(h)
	return nil
}

// Rename moves from to to without replacing an existing entry.
func (Exact) Rename(from, to string) error { return renameExact(from, to, false) }

// RenameReplace moves from to to, replacing a file to in one step.
func (Exact) RenameReplace(from, to string) error { return renameExact(from, to, true) }

func renameExact(from, to string, replace bool) error {
	err := platform.RenameExact(from, to, replace)
	if err == nil {
		return nil
	}
	if errors.Is(err, windows.ERROR_NOT_SAME_DEVICE) {
		err = crossVolume{err}
	}
	return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
}

// HardLink gives the file src the further name dst.
func (Exact) HardLink(src, dst string) error {
	if err := platform.LinkExact(src, dst); err != nil {
		return &os.LinkError{Op: "link", Old: src, New: dst, Err: err}
	}
	return nil
}

// Flush writes the content of the file at path to the disk.
func (Exact) Flush(path string) error {
	fail := func(err error) error { return &os.PathError{Op: "flush", Path: path, Err: err} }
	const access = windows.FILE_WRITE_DATA | windows.SYNCHRONIZE
	h, err := platform.OpenExact(path, access)
	if errors.Is(err, fs.ErrPermission) {
		// A read-only file loses the attribute while it is opened for writing.
		a, aerr := platform.OpenExact(path, readAttrs|windows.FILE_WRITE_ATTRIBUTES)
		if aerr != nil {
			return fail(err)
		}
		defer windows.CloseHandle(a)
		i, aerr := basicOf(a)
		if aerr != nil || i.attributes&windows.FILE_ATTRIBUTE_READONLY == 0 {
			return fail(err)
		}
		if aerr := setBasic(a, basicInfo{attributes: i.attributes&^windows.FILE_ATTRIBUTE_READONLY | windows.FILE_ATTRIBUTE_NORMAL}); aerr != nil {
			return fail(aerr)
		}
		defer setBasic(a, basicInfo{attributes: i.attributes})
		h, err = platform.OpenExact(path, access)
	}
	if err != nil {
		return fail(err)
	}
	defer windows.CloseHandle(h)
	if err := windows.FlushFileBuffers(h); err != nil {
		return fail(err)
	}
	return nil
}

// InheritACL makes path take the inherited rights of its folder again
// (see platform.InheritACL).
func (Exact) InheritACL(path string) error {
	if err := platform.InheritACLExact(path); err != nil {
		return &os.PathError{Op: "inheritacl", Path: path, Err: err}
	}
	return nil
}

// CopyMeta copies attributes and the three times of folder or link src to
// dst; links are not followed.
func (Exact) CopyMeta(src, dst string) error {
	s, err := platform.OpenExact(src, readAttrs)
	if err != nil {
		return &os.PathError{Op: "stat", Path: src, Err: err}
	}
	defer windows.CloseHandle(s)
	d, err := platform.OpenExact(dst, readAttrs|windows.FILE_WRITE_ATTRIBUTES)
	if err != nil {
		return &os.PathError{Op: "open", Path: dst, Err: err}
	}
	defer windows.CloseHandle(d)
	if err := copyMeta(s, d); err != nil {
		return &os.PathError{Op: "settime", Path: dst, Err: err}
	}
	return nil
}

// copyMeta is CopyMeta for open entries.
func copyMeta(src, dst windows.Handle) error {
	i, err := basicOf(src)
	if err != nil {
		return err
	}
	i.changed = 0             // left as it is
	i.attributes &= metaAttrs // 0 changes nothing
	return setBasic(dst, i)
}

// basicInfo is FILE_BASIC_INFO. What is 0 is left as it is.
type basicInfo struct {
	created, accessed, written, changed int64
	attributes                          uint32
	_                                   uint32
}

func basicOf(h windows.Handle) (i basicInfo, err error) {
	err = windows.GetFileInformationByHandleEx(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&i)), uint32(unsafe.Sizeof(i)))
	return i, err
}

func setBasic(h windows.Handle, i basicInfo) error {
	return windows.SetFileInformationByHandle(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&i)), uint32(unsafe.Sizeof(i)))
}

// CopyDirLink creates dst as folder and gives it the reparse data of src
// (junction or symlink target), its times and attributes.
func (Exact) CopyDirLink(src, dst string) error {
	s, err := platform.OpenExact(src, readAttrs)
	if err != nil {
		return &os.PathError{Op: "readlink", Path: src, Err: err}
	}
	defer windows.CloseHandle(s)
	data, err := reparseOf(s)
	if err != nil {
		return &os.PathError{Op: "readlink", Path: src, Err: err}
	}
	if err := makeLink(dst, true, data, s); err != nil {
		return &os.PathError{Op: "link", Path: dst, Err: err}
	}
	return nil
}

// Symlink creates the symbolic link dst to target; dir makes it a folder link.
func (Exact) Symlink(target, dst string, dir bool) error {
	data, err := symlinkTo(target)
	if err == nil {
		err = makeLink(dst, dir, data, 0)
	}
	if err != nil {
		return &os.LinkError{Op: "symlink", Old: target, New: dst, Err: err}
	}
	return nil
}

// Junction creates the folder dst as junction to the absolute folder target.
func (Exact) Junction(target, dst string) error {
	err := errTargetNotAbs
	if filepath.IsAbs(target) {
		err = makeLink(dst, true, mountPointData(target), 0)
	}
	if err != nil {
		return &os.LinkError{Op: "junction", Old: target, New: dst, Err: err}
	}
	return nil
}

var errTargetNotAbs = i18n.Errorf("the target is not an absolute path")

// withoutAdmin is platform.WithoutAdmin; tests replace it.
var withoutAdmin = platform.WithoutAdmin

// makeLink creates the link path with the reparse data, for a folder with dir,
// and gives it the times and attributes of the link open as like, if not 0. Such
// a copy counts as made without administrator rights: the original may be of any
// program, and the copy must not be trusted more.
func makeLink(path string, dir bool, data []byte, like windows.Handle) error {
	h, err := platform.CreateExact(path, dir, windows.GENERIC_WRITE|windows.FILE_READ_ATTRIBUTES|windows.DELETE, 0, nil)
	if err != nil {
		return symlinkErr(err)
	}
	defer windows.CloseHandle(h)
	if like != 0 {
		if terr := withoutAdmin(func() { err = setReparse(h, data) }); terr != nil {
			err = terr
		}
	} else if err = setReparse(h, data); errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD) {
		// Elevated, the privilege is there but not on without developer mode.
		platform.WithSymlinks(func() { err = setReparse(h, data) })
	}
	if err != nil {
		drop(h)
		return symlinkErr(err)
	}
	if like != 0 {
		// A link without them is still a good copy.
		if err := copyMeta(like, h); err != nil {
			dlog.Printf("times and attributes of the link %s: %v", path, err)
		}
	}
	return nil
}

// symlinkTo is the reparse data of a symbolic link to target, as
// CreateSymbolicLink writes it: a relative target stays as it is.
func symlinkTo(target string) ([]byte, error) {
	if target == "" || strings.ContainsRune(target, 0) {
		return nil, fs.ErrInvalid
	}
	const relative = 1 // SYMLINK_FLAG_RELATIVE
	flags, sub, prt := uint32(relative), target, target
	switch {
	case filepath.IsAbs(target):
		prt = winpath.LinkTarget(target)
		full := winpath.Plain(target)
		if !strings.HasPrefix(full, `\\?\`) && !strings.HasPrefix(full, `\\.\`) {
			full = filepath.Clean(full)
		}
		flags, sub = 0, `\??\`+full
		if unc, ok := strings.CutPrefix(full, `\\`); ok {
			sub = `\??\UNC\` + unc
			if len(unc) > 1 && (unc[0] == '?' || unc[0] == '.') && unc[1] == '\\' {
				sub = `\??\` + unc[2:] // a device or volume
			}
		}
	case filepath.VolumeName(target) != "":
		return nil, i18n.Errorf("the target %q names a drive without a folder", target)
	}
	s, p := windows.StringToUTF16(sub), windows.StringToUTF16(prt)
	s, p = s[:len(s)-1], p[:len(p)-1]
	size := 12 + 2*(len(s)+len(p)) // without the header of 8 bytes
	if 8+size > windows.MAXIMUM_REPARSE_DATA_BUFFER_SIZE {
		return nil, windows.ERROR_FILENAME_EXCED_RANGE
	}
	le := binary.LittleEndian
	b := le.AppendUint32(nil, windows.IO_REPARSE_TAG_SYMLINK)
	for _, v := range []int{size, 0, 2 * len(p), 2 * len(s), 0, 2 * len(p)} {
		b = le.AppendUint16(b, uint16(v)) // length, reserved; substitute and print name: offset, length
	}
	b = le.AppendUint32(b, flags)
	for _, c := range append(p, s...) {
		b = le.AppendUint16(b, c)
	}
	return b, nil
}
