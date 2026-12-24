//go:build !windows

package local

import (
	"io/fs"
	"os"
	"syscall"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
)

// realPath returns where the path of the open folder d leads to; the elevated
// helper, which needs it exact, exists only on Windows.
func realPath(d *winpath.File) (string, error) { return platform.FinalPath(d.Name()) }

// OpenRead opens the file path for reading and returns where it really lies.
func (FS) OpenRead(path string) (vfs.ReadFile, string, error) {
	fi, err := os.Stat(path) // first: opening a pipe would wait
	if err != nil {
		return nil, "", err
	}
	if fi.IsDir() {
		return nil, "", &fs.PathError{Op: "open", Path: path, Err: syscall.EISDIR}
	}
	if !fi.Mode().IsRegular() {
		return nil, "", &fs.PathError{Op: "open", Path: path, Err: fs.ErrInvalid}
	}
	real, err := platform.FinalPath(path)
	if err != nil {
		return nil, "", err
	}
	f, err := os.Open(real)
	if err != nil {
		return nil, "", err
	}
	return f, real, nil
}
