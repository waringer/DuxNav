// Package winpath deals with names that end with a dot or a space. NTFS
// and file servers can hold them (WSL, a NAS or another system creates
// them), but Win32 drops the end of such names: `C:\a\foo.` means
// `C:\a\foo`, another entry if both exist. Only the `\\?\` form of a path
// names them exactly. Outside Windows the functions change nothing.
package winpath

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrInexact is the refusal of a call that knows no exact form of a path.
var ErrInexact = errors.New("the Windows shell cannot address a name that ends with a dot or a space")

// long is the prefix of paths Win32 takes as they are.
const long = `\\?\`

// Inexact reports whether Win32 may take the absolute path for that of
// another entry: a name in it ends with a dot or a space. The names "." and
// ".." are none.
func Inexact(path string) bool {
	if runtime.GOOS != "windows" || !strings.ContainsAny(path, ". ") {
		return false
	}
	path, isLong := strings.CutPrefix(path, long)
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

// Exact returns path in the form that names exactly the entry it spells:
// with `\\?\` if it is Inexact, otherwise unchanged, so that nothing
// changes for ordinary paths.
func Exact(path string) string {
	if strings.HasPrefix(path, long) || !Inexact(path) {
		return path
	}
	path = filepath.Clean(path)
	if strings.HasPrefix(path, `\\`) {
		return long + `UNC` + path[1:]
	}
	return long + path
}

// Check returns an error (ErrInexact) if path is Inexact, for calls into
// the shell, which has no exact form: it would act on another entry.
func Check(op, path string) error {
	if !Inexact(path) {
		return nil
	}
	return &fs.PathError{Op: op, Path: path, Err: ErrInexact}
}

// Err returns err, of a call with Exact(path), naming path as given.
func Err(err error, path string) error {
	if pe, ok := err.(*fs.PathError); ok && pe.Path == Exact(path) && pe.Path != path {
		return &fs.PathError{Op: pe.Op, Path: path, Err: pe.Err}
	}
	return err
}

// Open is os.Open of exactly path.
func Open(path string) (*os.File, error) {
	f, err := os.Open(Exact(path))
	return f, Err(err, path)
}

// Stat is os.Stat of exactly path.
func Stat(path string) (fs.FileInfo, error) {
	fi, err := os.Stat(Exact(path))
	return fi, Err(err, path)
}

// Lstat is os.Lstat of exactly path.
func Lstat(path string) (fs.FileInfo, error) {
	fi, err := os.Lstat(Exact(path))
	return fi, Err(err, path)
}

// Readlink is os.Readlink of exactly path.
func Readlink(path string) (string, error) {
	t, err := os.Readlink(Exact(path))
	return t, Err(err, path)
}

// Loose returns path as Win32 reads it, for a typed or pasted path whose
// exact entry does not exist: without the dots at the end of its names and
// without the dots and spaces at the end of the path. Outside Windows only
// the spaces at the end of the path are dropped.
func Loose(path string) string {
	if strings.HasPrefix(path, long) || !filepath.IsAbs(path) {
		return path
	}
	if runtime.GOOS != "windows" {
		return filepath.Clean(strings.TrimRight(path, " "))
	}
	if !Inexact(path) {
		return path
	}
	path = filepath.Clean(path)
	vol := filepath.VolumeName(path)
	names := strings.Split(path[len(vol):], `\`)
	for i, n := range names {
		cut := "."
		if i == len(names)-1 {
			cut = ". "
		}
		if n = strings.TrimRight(n, cut); n != "" {
			names[i] = n
		}
	}
	return vol + strings.Join(names, `\`)
}
