//go:build !windows

package local

import (
	"io/fs"
	"strings"

	"github.com/waringer/DuxNav/internal/vfs"
)

// createdOf returns 0: the creation time is not portable.
func createdOf(fs.FileInfo) int64 { return 0 }

// folderLink reports whether link info points to a folder by its own
// attributes; a symbolic link here does not say.
func folderLink(fs.FileInfo) bool { return false }

func attrsOf(info fs.FileInfo) vfs.Attr {
	var a vfs.Attr
	if strings.HasPrefix(info.Name(), ".") {
		a |= vfs.AttrHidden
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		a |= vfs.AttrLink
	}
	if info.Mode().Perm()&0o200 == 0 {
		a |= vfs.AttrReadOnly
	}
	return a
}
