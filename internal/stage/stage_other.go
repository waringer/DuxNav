//go:build !windows

package stage

import (
	"errors"
	"io/fs"
	"math"
	"os"
	"syscall"
)

// mkdirPrivate creates the folder path for the user alone, an error if it
// exists.
func mkdirPrivate(path string) error { return os.Mkdir(path, 0o700) }

// folderMeta gives the staged folder to the times of from, whose info is fi;
// not its mode: a read-only folder could not be emptied.
func folderMeta(_, to string, fi fs.FileInfo) error {
	return os.Chtimes(to, fi.ModTime(), fi.ModTime())
}

func longPath(p string) string { return p }

// running reports whether a process with the ID pid runs. IDs above the
// range of an int32 exist nowhere (kill would take them as negative).
func running(pid uint32) bool {
	if pid > math.MaxInt32 {
		return false
	}
	err := syscall.Kill(int(pid), 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
