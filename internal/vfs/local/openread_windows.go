package local

import (
	"errors"
	"io/fs"
	"os"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
)

// OpenRead opens the file path for reading on the thread of the caller, so
// with the rights that has (platform.WithBackup), and returns where it really
// lies. Others may change, rename and delete it meanwhile.
func (FS) OpenRead(path string) (f vfs.ReadFile, real string, err error) {
	return openRead(path)
}

// zoneStream is the stream that marks a file as downloaded.
const zoneStream = ":Zone.Identifier"

// OpenZone is OpenRead for the mark of the file path as downloaded, with the ID
// of the file (platform.HandleID). If only the mark cannot be opened, real and id
// are set all the same; the error is fs.ErrNotExist if there is none.
func (FS) OpenZone(path string) (f vfs.ReadFile, real, id string, err error) {
	h, err := platform.OpenFile(path, windows.FILE_READ_ATTRIBUTES) // the target of a link
	if err == nil {
		defer windows.CloseHandle(h)
		real, err = platform.HandlePath(h)
	}
	if err != nil {
		return nil, "", "", &fs.PathError{Op: "open", Path: path, Err: err}
	}
	id = platform.HandleID(h)
	// Relative to the open file: the mark is its own, whatever path leads to.
	z, err := platform.OpenStream(h, zoneStream+":$DATA", false)
	switch {
	case errors.Is(err, windows.ERROR_INVALID_NAME), errors.Is(err, windows.ERROR_NOT_SUPPORTED),
		errors.Is(err, windows.ERROR_INVALID_PARAMETER): // a volume without streams
		err = fs.ErrNotExist
	case err == nil:
		return os.NewFile(uintptr(z), path+zoneStream), real, id, nil
	}
	return nil, real, id, &fs.PathError{Op: "open", Path: path, Err: err}
}

// realPath returns where the open folder d really lies.
func realPath(d *winpath.File) (real string, err error) {
	c, err := d.SyscallConn()
	if err != nil {
		return "", err
	}
	if cerr := c.Control(func(h uintptr) { real, err = platform.HandlePath(windows.Handle(h)) }); cerr != nil {
		return "", cerr
	}
	return real, err
}

func openRead(path string) (f vfs.ReadFile, real string, err error) {
	fail := func(err error) (vfs.ReadFile, string, error) {
		return nil, "", &fs.PathError{Op: "open", Path: path, Err: err}
	}
	name, err := winpath.UTF16(path)
	if err != nil {
		return fail(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return fail(err)
	}
	file := os.NewFile(uintptr(h), path)
	fi, err := file.Stat()
	if err == nil && fi.IsDir() {
		err = windows.ERROR_DIRECTORY_NOT_SUPPORTED
	}
	if err == nil {
		real, err = platform.HandlePath(h)
	}
	if err != nil {
		file.Close()
		return fail(err)
	}
	return file, real, nil
}
