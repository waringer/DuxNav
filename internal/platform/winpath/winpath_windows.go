package winpath

import (
	"io/fs"
	"os"

	"golang.org/x/sys/windows"
)

// OpenDir is Open for a folder to be listed, but lets others rename and
// delete it meanwhile, which os.Open does not (no FILE_SHARE_DELETE).
// Windows may still refuse to rename a folder above it.
func OpenDir(path string) (*File, error) {
	name, err := UTF16(path)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: Plain(path), Err: err}
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: Plain(path), Err: err}
	}
	return open(os.NewFile(uintptr(h), Long(path)), nil)
}

// UTF16 returns path in its Long form for a call of Win32.
func UTF16(path string) (*uint16, error) { return windows.UTF16PtrFromString(Long(path)) }

// ShellUTF16 returns path for a call into the shell, the one way there for
// an existing or new entry: ErrInexact, as from Check, if the shell would
// take it for another entry.
func ShellUTF16(op, path string) (*uint16, error) {
	if err := Check(op, path); err != nil {
		return nil, err
	}
	return windows.UTF16PtrFromString(path)
}
