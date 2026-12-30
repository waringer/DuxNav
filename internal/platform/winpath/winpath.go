// Package winpath is the one way to the entries of the user in the file
// system. Win32 rewrites ordinary paths: it drops a dot or a space at the
// end of a name, which NTFS and file servers can hold (`C:\a\foo.` means
// `C:\a\foo`, another entry if both exist), takes names like NUL for
// devices and refuses long paths. Only the `\\?\` form of a path names
// exactly the entry it spells. The functions here use it for every path, so
// that their callers need not know about names; errors come back with the
// path as people write it. Outside Windows the functions change nothing.
//
// The shell knows no such form: see Check.
package winpath

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
)

// ErrInexact is the refusal of a call that knows no exact form of a path.
var ErrInexact = i18n.Errorf("the Windows shell cannot address a name that ends with a dot or a space")

// prefix starts the paths Win32 takes as they are.
const prefix = `\\?\`

// Inexact reports whether Win32 may take the absolute path for that of
// another entry: a name in it ends with a dot or a space. The names "." and
// ".." are none.
func Inexact(path string) bool {
	if runtime.GOOS != "windows" || !strings.ContainsAny(path, ". ") {
		return false
	}
	path, isLong := strings.CutPrefix(path, prefix)
	if !isLong && (strings.HasPrefix(path, `\\.\`) || !filepath.IsAbs(path)) {
		return false
	}
	path = filepath.Clean(path)
	for _, n := range strings.Split(path[len(filepath.VolumeName(path)):], `\`) {
		if strings.HasSuffix(n, ".") || strings.HasSuffix(n, " ") {
			return true
		}
	}
	return false
}

// Long returns the full path in the form that names exactly the entry it
// spells, with `\\?\` and clean. Other paths are returned unchanged:
// relative ones, devices, a server without a share, objects of the shell.
func Long(path string) string {
	if runtime.GOOS != "windows" || !filepath.IsAbs(path) {
		return path
	}
	vol := filepath.VolumeName(path)
	if len(vol) == 2 && vol[1] == ':' {
		return prefix + filepath.Clean(path)
	}
	// \\server\share, with either slash
	if len(vol) < 5 || !os.IsPathSeparator(vol[0]) || !os.IsPathSeparator(vol[1]) || vol[2] == '?' || vol[2] == '.' {
		return path
	}
	if i := strings.IndexAny(vol[2:], `\/`); i < 1 || i+3 == len(vol) {
		return path
	}
	return prefix + `UNC` + filepath.Clean(path)[1:]
}

// Plain is the reverse of Long, for people: path without \\?\.
func Plain(path string) string {
	rest, ok := strings.CutPrefix(path, prefix)
	if !ok {
		return path
	}
	if unc, ok := strings.CutPrefix(rest, `UNC\`); ok {
		return `\\` + unc
	}
	return rest
}

// LinkTarget returns target as it is to be written into a symbolic link.
// People and programs read it, so it has the `\\?\` form only if it is
// Inexact: Windows drops the end of the names otherwise.
func LinkTarget(target string) string {
	if !Inexact(target) {
		return target
	}
	return Long(target)
}

// Check returns an error (ErrInexact) if path is Inexact, for calls into
// the shell, which has no exact form: it would act on another entry.
func Check(op, path string) error {
	if !Inexact(path) {
		return nil
	}
	return &fs.PathError{Op: op, Path: path, Err: ErrInexact}
}

// Err returns err, of a call with Long paths, naming them as people write
// them.
func Err(err error) error {
	switch e := err.(type) {
	case *fs.PathError:
		if p := Plain(e.Path); p != e.Path {
			return &fs.PathError{Op: e.Op, Path: p, Err: e.Err}
		}
	case *os.LinkError:
		if o, n := Plain(e.Old), Plain(e.New); o != e.Old || n != e.New {
			return &os.LinkError{Op: e.Op, Old: o, New: n, Err: e.Err}
		}
	}
	return err
}

// File is an open file or folder. Its errors and name have the path as
// people write it.
type File struct{ f *os.File }

func open(f *os.File, err error) (*File, error) {
	if err != nil {
		return nil, Err(err)
	}
	return &File{f}, nil
}

// Open is os.Open.
func Open(path string) (*File, error) { return open(os.Open(Long(path))) }

// OpenFile is os.OpenFile.
func OpenFile(path string, flag int, perm fs.FileMode) (*File, error) {
	return open(os.OpenFile(Long(path), flag, perm))
}

// Name is the path of the file.
func (f *File) Name() string { return Plain(f.f.Name()) }

func (f *File) Read(b []byte) (int, error) {
	n, err := f.f.Read(b)
	return n, Err(err)
}

func (f *File) ReadAt(b []byte, off int64) (int, error) {
	n, err := f.f.ReadAt(b, off)
	return n, Err(err)
}

func (f *File) Write(b []byte) (int, error) {
	n, err := f.f.Write(b)
	return n, Err(err)
}

func (f *File) Seek(off int64, whence int) (int64, error) {
	n, err := f.f.Seek(off, whence)
	return n, Err(err)
}

// Sync writes what the system still holds of the file to the disk.
func (f *File) Sync() error { return Err(f.f.Sync()) }

func (f *File) Stat() (fs.FileInfo, error) {
	fi, err := f.f.Stat()
	return fi, Err(err)
}

// ReadDir is that of os.File.
func (f *File) ReadDir(n int) ([]fs.DirEntry, error) {
	des, err := f.f.ReadDir(n)
	return des, Err(err)
}

// SyscallConn is that of os.File.
func (f *File) SyscallConn() (syscall.RawConn, error) { return f.f.SyscallConn() }

func (f *File) Close() error { return Err(f.f.Close()) }

// Stat is os.Stat.
func Stat(path string) (fs.FileInfo, error) {
	fi, err := os.Stat(Long(path))
	return fi, Err(err)
}

// Lstat is os.Lstat.
func Lstat(path string) (fs.FileInfo, error) {
	fi, err := os.Lstat(Long(path))
	return fi, Err(err)
}

// Readlink is os.Readlink.
func Readlink(path string) (string, error) {
	t, err := os.Readlink(Long(path))
	return t, Err(err)
}

// ReadFile is os.ReadFile.
func ReadFile(path string) ([]byte, error) {
	b, err := os.ReadFile(Long(path))
	return b, Err(err)
}

// ReadDir is os.ReadDir.
func ReadDir(path string) ([]fs.DirEntry, error) {
	des, err := os.ReadDir(Long(path))
	return des, Err(err)
}

// Mkdir is os.Mkdir.
func Mkdir(path string, perm fs.FileMode) error { return Err(os.Mkdir(Long(path), perm)) }

// MkdirAll is os.MkdirAll.
func MkdirAll(path string, perm fs.FileMode) error { return Err(os.MkdirAll(Long(path), perm)) }

// Remove is os.Remove.
func Remove(path string) error { return Err(os.Remove(Long(path))) }

// RemoveAll is os.RemoveAll.
func RemoveAll(path string) error { return Err(os.RemoveAll(Long(path))) }

// Link is os.Link.
func Link(old, path string) error { return Err(os.Link(Long(old), Long(path))) }

// Chmod is os.Chmod.
func Chmod(path string, mode fs.FileMode) error { return Err(os.Chmod(Long(path), mode)) }

// Chtimes is os.Chtimes.
func Chtimes(path string, atime, mtime time.Time) error {
	return Err(os.Chtimes(Long(path), atime, mtime))
}
