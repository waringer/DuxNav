package platform

import (
	"errors"
	"io/fs"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// For tests: removeOpened runs once the entry is open and checked,
// plainDisposition leaves out the way of newer Windows.
var (
	removeOpened     = func() {}
	plainDisposition bool
)

const shareAll = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE

// RemoveExact deletes the file, link or empty folder path, read-only ones too.
// path must be where the entry really lies: if a folder on the way is a link,
// the error is ErrNotThere. What is deleted is the entry whose place was
// checked, whatever becomes of the path meanwhile.
func RemoveExact(path string) error {
	if err := removeExact(path); err != nil {
		return &fs.PathError{Op: "remove", Path: path, Err: err}
	}
	return nil
}

func removeExact(path string) error {
	h, err := openThere(path, windows.DELETE|windows.FILE_READ_ATTRIBUTES, windows.FILE_OPEN_REPARSE_POINT)
	if errors.Is(err, fs.ErrPermission) {
		// The right to delete may come from the folder alone.
		h, err = openThere(path, windows.DELETE, windows.FILE_OPEN_REPARSE_POINT)
	}
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	removeOpened()
	return removeHandle(h)
}

// samePlace reports whether path names the place real (HandlePath) without
// going through a link. Short names and a drive that stands for a folder or a
// share are no links.
func samePlace(real, path string) bool {
	same := func(p string) bool { return winpath.Same(trimSlash(real), trimSlash(p)) }
	path = winpath.Plain(path)
	if same(path) {
		return true
	}
	// Each name gets its long form; those of links stay names of the links.
	if long, err := longPath(path); err == nil {
		path = long
	}
	if same(path) {
		return true
	}
	vol := filepath.VolumeName(path)
	if len(vol) != 2 { // not a drive
		return false
	}
	root, err := FinalPath(vol + `\`)
	return err == nil && same(trimSlash(root)+path[len(vol):])
}

// longPath returns path with its short names (8.3) expanded.
func longPath(path string) (string, error) {
	p, err := winpath.UTF16(path)
	if err != nil {
		return "", err
	}
	buf := make([]uint16, windows.MAX_PATH)
	for {
		n, err := windows.GetLongPathName(p, &buf[0], uint32(len(buf)))
		if err != nil {
			return "", err
		}
		if int(n) < len(buf) {
			return winpath.Plain(windows.UTF16ToString(buf[:n])), nil
		}
		buf = make([]uint16, n+1)
	}
}

// removeHandle deletes the entry open as h with the right DELETE.
func removeHandle(h windows.Handle) error {
	// As DeleteFile does it, but a read-only file needs no change first: that
	// would also change it under its other names (hard links).
	flags := uint32(windows.FILE_DISPOSITION_DELETE | windows.FILE_DISPOSITION_POSIX_SEMANTICS | windows.FILE_DISPOSITION_IGNORE_READONLY_ATTRIBUTE)
	err := error(windows.ERROR_NOT_SUPPORTED)
	if !plainDisposition {
		err = windows.SetFileInformationByHandle(h, windows.FileDispositionInfoEx, (*byte)(unsafe.Pointer(&flags)), uint32(unsafe.Sizeof(flags)))
	}
	switch err {
	case windows.ERROR_NOT_SUPPORTED, windows.ERROR_INVALID_PARAMETER, windows.ERROR_INVALID_FUNCTION:
	default:
		return err
	}
	// Windows before 1809, or a file system that does not know it (FAT).
	cleared := setReadOnly(h, "", false)
	del := byte(1)
	err = windows.SetFileInformationByHandle(h, windows.FileDispositionInfo, &del, 1)
	if err != nil && cleared {
		setReadOnly(h, "", true)
	}
	return err
}

// basicInfo is FILE_BASIC_INFO. Times of 0 are left as they are.
type basicInfo struct {
	created, accessed, written, changed int64
	attributes                          uint32
	_                                   uint32
}

// setReadOnly gives the entry name in root the read-only attribute or takes it,
// and reports whether that changed it. With "" it is the entry open as root
// itself, not what its path names now.
func setReadOnly(root windows.Handle, name string, on bool) (changed bool) {
	h, err := ntOpen(root, name, windows.FILE_READ_ATTRIBUTES|windows.FILE_WRITE_ATTRIBUTES, shareAll, windows.FILE_OPEN_REPARSE_POINT)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var i basicInfo
	size := uint32(unsafe.Sizeof(i))
	if err := windows.GetFileInformationByHandleEx(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&i)), size); err != nil {
		return false
	}
	n := basicInfo{attributes: i.attributes &^ windows.FILE_ATTRIBUTE_READONLY}
	if on {
		n.attributes |= windows.FILE_ATTRIBUTE_READONLY
	}
	if n.attributes == i.attributes {
		return false
	}
	if n.attributes == 0 {
		n.attributes = windows.FILE_ATTRIBUTE_NORMAL // 0 changes nothing
	}
	return windows.SetFileInformationByHandle(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&n)), size) == nil
}
