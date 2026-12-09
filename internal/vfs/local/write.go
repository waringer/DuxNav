package local

import (
	"os"

	"github.com/waringer/DuxNav/internal/platform"
)

// InheritACL makes path take the inherited rights of its folder again
// (see platform.InheritACL).
func (FS) InheritACL(path string) error { return platform.InheritACL(path) }

// Create writes a new file; it fails if path exists.
func (FS) Create(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}
