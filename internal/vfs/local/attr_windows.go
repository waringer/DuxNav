//go:build windows

package local

import (
	"io/fs"
	"syscall"

	"github.com/waringer/DuxNav/internal/vfs"
)

// createdOf returns the creation time in unix seconds, 0 if unknown.
func createdOf(info fs.FileInfo) int64 {
	d, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok || d.CreationTime == (syscall.Filetime{}) {
		return 0
	}
	return d.CreationTime.Nanoseconds() / 1e9
}

func attrsOf(info fs.FileInfo) vfs.Attr {
	var a vfs.Attr
	if info.Mode()&fs.ModeSymlink != 0 {
		a |= vfs.AttrLink
	}
	d, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return a
	}
	fa := d.FileAttributes
	if fa&syscall.FILE_ATTRIBUTE_HIDDEN != 0 {
		a |= vfs.AttrHidden
	}
	if fa&syscall.FILE_ATTRIBUTE_SYSTEM != 0 {
		a |= vfs.AttrSystem
	}
	if fa&syscall.FILE_ATTRIBUTE_READONLY != 0 {
		a |= vfs.AttrReadOnly
	}
	if fa&syscall.FILE_ATTRIBUTE_ARCHIVE != 0 {
		a |= vfs.AttrArchive
	}
	if isFolderLink(info, fa) {
		a |= vfs.AttrLink
	}
	if offline(fa) {
		a |= vfs.AttrOffline
	}
	return a
}

// Attributes of files whose content is elsewhere (cloud placeholders);
// syscall has none of them.
const (
	fileAttributeOffline            = 0x00001000
	fileAttributeRecallOnOpen       = 0x00040000
	fileAttributeRecallOnDataAccess = 0x00400000
)

// offline reports whether reading a file with the attributes fa would
// fetch its content first.
func offline(fa uint32) bool {
	return fa&(fileAttributeOffline|fileAttributeRecallOnOpen|fileAttributeRecallOnDataAccess) != 0
}

// folderLink reports whether link info points to a folder by its own
// attributes: junctions, mount points and folder symlinks carry
// FILE_ATTRIBUTE_DIRECTORY, also when their target is gone.
func folderLink(info fs.FileInfo) bool {
	d, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && d.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY != 0
}

// isFolderLink reports a junction or mount point: a reparse point with the
// directory attribute that Go does not report as a directory, because its
// tag is a name surrogate (os/types_windows.go). Other reparse points are
// no links: cloud placeholders (OneDrive), dedup, ProjFS, app execution
// aliases are plain files and folders to their users. Symbolic links are
// ModeSymlink already.
func isFolderLink(info fs.FileInfo, fa uint32) bool {
	return fa&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 &&
		fa&syscall.FILE_ATTRIBUTE_DIRECTORY != 0 && !info.IsDir()
}
