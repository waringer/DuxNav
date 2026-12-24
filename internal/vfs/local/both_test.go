package local

import (
	"testing"

	"github.com/waringer/DuxNav/internal/vfs"
)

// fullFS is what FS and Exact both can.
type fullFS interface {
	vfs.Provider
	vfs.Writer
	InheritACL(path string) error
	CreateWithACL(path, model string) (bool, error)
}

// bothFS runs f with FS and with the file system of the elevated helper.
func bothFS(t *testing.T, f func(t *testing.T, fsys fullFS)) {
	t.Run("FS", func(t *testing.T) { f(t, FS{}) })
	if exact != nil {
		t.Run("Exact", func(t *testing.T) { f(t, exact) })
	}
}

// exact is Exact, where there is one.
var exact fullFS
