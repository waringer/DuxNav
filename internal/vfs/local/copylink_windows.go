//go:build windows

package local

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// symlinkData returns the reparse data of path if it is a symbolic link.
func symlinkData(path string) ([]byte, bool) {
	data, err := readReparse(path)
	if err != nil || len(data) < 4 || binary.LittleEndian.Uint32(data) != windows.IO_REPARSE_TAG_SYMLINK {
		return nil, false
	}
	return data, true
}

// copyFileLink re-creates the symbolic link src to a file as dst from its
// reparse data, so that the target stays as it is written there. Unlike
// CopyFileEx this works without the symlink privilege in developer mode.
// An existing dst is only replaced with overwrite, and only once the new
// link is complete.
func (f FS) copyFileLink(src, dst string, data []byte, overwrite bool) error {
	at := dst
	if overwrite {
		at = filepath.Join(filepath.Dir(dst), fmt.Sprintf(".duxnav-link-%08x", rand.Uint32()))
	}
	if err := createFileLink(at, data); err != nil {
		return &os.LinkError{Op: "copy", Old: src, New: dst, Err: symlinkErr(err)}
	}
	f.copyLinkMeta(src, at)
	if overwrite {
		if err := f.RenameReplace(at, dst); err != nil {
			f.Remove(at)
			return err
		}
	}
	return nil
}

// createFileLink creates the file link path with the reparse data of
// another one; it fails if path exists.
func createFileLink(path string, data []byte) error {
	p, err := winpath.UTF16(path)
	if err != nil {
		return err
	}
	// Without OPEN_REPARSE_POINT a link to nowhere at path would be followed
	// and its target created.
	h, err := windows.CreateFile(p, windows.GENERIC_WRITE, 0, nil, windows.CREATE_NEW,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	err = setReparse(h, data)
	windows.CloseHandle(h)
	if err != nil {
		windows.DeleteFile(p)
	}
	return err
}

// copyLinkMeta gives the link dst the times and attributes of the link src.
// A link without them is still a good copy, so errors are only logged.
func (f FS) copyLinkMeta(src, dst string) {
	if err := f.CopyMeta(src, dst); err != nil {
		dlog.Printf("times and attributes of the link %s: %v", src, err)
	}
}
