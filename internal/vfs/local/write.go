package local

import (
	"errors"
	"os"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/samefile"
)

// Replaced in tests.
var (
	removeExact = platform.RemoveExact
	isElevated  = platform.IsElevated
)

// RemoveExact deletes the entry path only if it really lies there (see
// platform.RemoveExact). Where the system cannot tell that (some RAM disks), it
// is Remove, but not with administrator rights: the path could lead elsewhere by
// now. The elevated helper refuses, too (Exact).
func (f FS) RemoveExact(path string) error {
	err := removeExact(path)
	if errors.Is(err, platform.ErrNoPlace) && !isElevated() {
		return f.Remove(path)
	}
	return err
}

// InheritACL makes path take the inherited rights of its folder again
// (see platform.InheritACL).
func (FS) InheritACL(path string) error { return platform.InheritACL(path) }

// GrantRead gives the account sid the right to read the folder f (see
// platform.GrantRead).
func (FS) GrantRead(f platform.Folder, sid string) (before, after string, err error) {
	return platform.GrantRead(f, sid)
}

// UserRights returns the own entries of the account sid of f (see
// platform.UserRights).
func (FS) UserRights(f platform.Folder, sid string) (string, error) {
	return platform.UserRights(f, sid)
}

// SetUserRights makes rights the own entries of the account sid of f (see
// platform.SetUserRights).
func (FS) SetUserRights(f platform.Folder, sid, rights string) error {
	return platform.SetUserRights(f, sid, rights)
}

// Create writes a new file; it fails if path exists.
func (FS) Create(path string, data []byte) error {
	f, err := winpath.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		winpath.Remove(path)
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
