package platform

import (
	"errors"
	"io/fs"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// The calls here work on the entry whose place was checked, whatever becomes of
// its path meanwhile. The place is the path itself: if a folder on the way is a
// link, the error is ErrNotThere. A link at the path itself is not followed.
// Errors are those of the system, without the path.

// For tests: exactOpened runs once the folder or entry is open and checked,
// plainRename leaves out the way of newer Windows, placeOf tells where an open
// entry lies.
var (
	exactOpened = func() {}
	plainRename bool
	placeOf     = HandlePath
)

// noPlaceError is ErrNoPlace with what the system said. Of that only a missing
// right counts: "not found" would make the entry look gone.
type noPlaceError struct{ cause error }

func (e *noPlaceError) Error() string   { return e.Text().Error() }
func (e *noPlaceError) ErrText() string { return i18n.ErrText(e.Text()) }

// Text is what the error says, for i18n.Parts.
func (e *noPlaceError) Text() error { return i18n.Errorf("%v (%v)", ErrNoPlace, e.cause) }

func (e *noPlaceError) Is(target error) bool {
	return target == ErrNoPlace || target == fs.ErrPermission && errors.Is(e.cause, fs.ErrPermission)
}

// Classes of NtSetInformationFile.
const (
	fileRenameInformation   = 10
	fileLinkInformation     = 11
	fileRenameInformationEx = 65
)

// OpenExact opens the entry path with the rights access.
func OpenExact(path string, access uint32) (windows.Handle, error) {
	options := uint32(windows.FILE_OPEN_REPARSE_POINT)
	if access&windows.SYNCHRONIZE != 0 {
		options |= windows.FILE_SYNCHRONOUS_IO_NONALERT
	}
	h, err := openThere(path, access, options)
	if err == nil {
		exactOpened()
	}
	return h, err
}

// openThere opens the entry path, which must really lie there. If the system
// cannot tell, the error is ErrNoPlace.
func openThere(path string, access, options uint32) (windows.Handle, error) {
	return openThereShared(path, access, shareAll, options)
}

func openThereShared(path string, access, share, options uint32) (windows.Handle, error) {
	h, err := openEntry(path, access, share, options)
	if IsForeignJunction(err) {
		return 0, ErrNotThere
	}
	if err != nil {
		return 0, err
	}
	real, err := placeOf(h)
	if err != nil {
		err = &noPlaceError{err}
	} else if !samePlace(real, path) {
		err = ErrNotThere
	}
	if err != nil {
		windows.CloseHandle(h)
		return 0, err
	}
	return h, nil
}

// openParent opens the folder above path and returns the name of path in it.
// The folder may be one a volume is mounted in: it is followed, but a link
// leads to another place.
func openParent(path string) (dir windows.Handle, name string, err error) {
	p := filepath.Clean(winpath.Plain(path))
	up := filepath.Dir(p)
	if up == p || !filepath.IsAbs(p) {
		return 0, "", fs.ErrInvalid
	}
	dir, err = openThere(up, windows.FILE_READ_ATTRIBUTES|windows.FILE_TRAVERSE, windows.FILE_DIRECTORY_FILE)
	if errors.Is(err, fs.ErrPermission) {
		dir, err = openThere(up, windows.FILE_READ_ATTRIBUTES, windows.FILE_DIRECTORY_FILE)
	}
	if err == windows.ERROR_DIRECTORY || err == windows.ERROR_FILE_NOT_FOUND { // a file or nothing: as CreateFile says it
		err = windows.ERROR_PATH_NOT_FOUND
	}
	if err != nil {
		return 0, "", err
	}
	exactOpened()
	return dir, filepath.Base(p), nil
}

// CreateExact creates the file or empty folder path, with the access rights sd
// if that is not nil, and opens it with the rights access and SYNCHRONIZE. It
// fails if path exists.
func CreateExact(path string, folder bool, access, share uint32, sd *windows.SECURITY_DESCRIPTOR) (windows.Handle, error) {
	dir, name, err := openParent(path)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(dir)
	options := uint32(windows.FILE_OPEN_REPARSE_POINT | windows.FILE_SYNCHRONOUS_IO_NONALERT)
	if folder {
		options |= windows.FILE_DIRECTORY_FILE
	} else {
		options |= windows.FILE_NON_DIRECTORY_FILE
	}
	h, err := ntCreate(dir, name, access|windows.SYNCHRONIZE, share, windows.FILE_CREATE, options, windows.FILE_ATTRIBUTE_NORMAL, sd)
	return h, movedError(err)
}

// RenameExact moves the entry from to to on the same volume. With replace a
// file to is replaced in one step, a read-only one too.
func RenameExact(from, to string, replace bool) error {
	h, err := openThere(from, windows.DELETE|windows.FILE_READ_ATTRIBUTES, windows.FILE_OPEN_REPARSE_POINT)
	if errors.Is(err, fs.ErrPermission) {
		h, err = openThere(from, windows.DELETE, windows.FILE_OPEN_REPARSE_POINT)
	}
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	dir, name, err := openParent(to)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(dir)
	if !replace {
		return setName(h, dir, name, fileRenameInformation, 0)
	}
	err = windows.ERROR_NOT_SUPPORTED
	if !plainRename {
		err = setName(h, dir, name, fileRenameInformationEx, windows.FILE_RENAME_REPLACE_IF_EXISTS|windows.FILE_RENAME_IGNORE_READONLY_ATTRIBUTE)
	}
	switch err {
	case windows.ERROR_NOT_SUPPORTED, windows.ERROR_INVALID_PARAMETER, windows.ERROR_INVALID_FUNCTION:
	default:
		return err
	}
	// Windows before 1809, or a file system that does not know it.
	cleared := setReadOnly(dir, name, false)
	err = setName(h, dir, name, fileRenameInformation, windows.FILE_RENAME_REPLACE_IF_EXISTS)
	if err != nil && cleared {
		setReadOnly(dir, name, true)
	}
	return err
}

// LinkExact gives the file from the further name to; it fails if to exists.
func LinkExact(from, to string) error {
	h, err := openThere(from, windows.FILE_WRITE_ATTRIBUTES, windows.FILE_OPEN_REPARSE_POINT)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	dir, name, err := openParent(to)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(dir)
	return setName(h, dir, name, fileLinkInformation, 0)
}

// setName gives the entry open as h the name in the folder open as dir.
func setName(h, dir windows.Handle, name string, class, flags uint32) error {
	n, err := windows.UTF16FromString(name)
	if err != nil {
		return err
	}
	n = n[:len(n)-1]
	// FILE_RENAME_INFORMATION and FILE_LINK_INFORMATION, with the name behind.
	type header struct {
		flags  uint32 // or the BOOLEAN ReplaceIfExists
		dir    windows.Handle
		length uint32 // in bytes
		name   [1]uint16
	}
	at := unsafe.Offsetof(header{}.name)
	size := max(at+uintptr(len(n))*2, unsafe.Sizeof(header{}))
	buf := make([]uint64, (size+7)/8) // aligned
	i := (*header)(unsafe.Pointer(&buf[0]))
	i.flags, i.dir, i.length = flags, dir, uint32(len(n)*2)
	copy(unsafe.Slice((*uint16)(unsafe.Add(unsafe.Pointer(i), at)), len(n)), n)
	var iosb windows.IO_STATUS_BLOCK
	return movedError(ntError(windows.NtSetInformationFile(h, &iosb, (*byte)(unsafe.Pointer(i)), uint32(size), class)))
}

// movedError makes the error for a folder that became a link while it was open
// ErrNotThere: Windows does not follow it then.
func movedError(err error) error {
	if err == windows.ERROR_CANT_RESOLVE_FILENAME || IsForeignJunction(err) {
		return ErrNotThere
	}
	return err
}
