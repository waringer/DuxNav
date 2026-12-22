package local

import (
	"os"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/samefile"
)

// InheritACL makes path take the inherited rights of its folder again
// (see platform.InheritACL).
func (FS) InheritACL(path string) error { return platform.InheritACL(path) }

// Create writes a new file; it fails if path exists.
func (FS) Create(path string, data []byte) error {
	f, err := os.OpenFile(winpath.Exact(path), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return winpath.Err(err, path)
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(winpath.Exact(path))
	}
	return err
}

// SameFile reports whether replacing dst with src would lose dst (see
// samefile.Checker.Same); link: src is a link. What this process cannot
// find makes the answer an error.
func (FS) SameFile(src, dst string, link bool) (bool, error) {
	c := samefile.Checker{FileID: platform.FileID, FinalPath: platform.FinalPath, Strict: true}
	return c.Same(src, dst, link)
}
