//go:build windows

package platform

import (
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// LinkCount returns the number of hard links of the file at path: how
// many names it has (1 for an ordinary file). A symbolic link or junction
// itself is asked, not its target. The file is opened without access to
// its content, so cloud placeholders are not fetched.
func LinkCount(path string) (uint32, error) {
	fi, err := fileInfo(path)
	if err != nil {
		return 0, err
	}
	return fi.NumberOfLinks, nil
}

// FileID returns the identity of the file at path, the same for all its
// names, and its number of names; like LinkCount it does not open the
// content.
func FileID(path string) (FileIdentity, uint32, error) {
	fi, err := fileInfo(path)
	if err != nil {
		return FileIdentity{}, 0, err
	}
	return FileIdentity{Dev: uint64(fi.VolumeSerialNumber), Ino: uint64(fi.FileIndexHigh)<<32 | uint64(fi.FileIndexLow)}, fi.NumberOfLinks, nil
}

// Stamp returns the identity, size and last write time of the file at
// path, to notice a change between two reads; like FileID it does not open
// the content.
func Stamp(path string) (FileStamp, error) {
	fi, err := fileInfo(path)
	if err != nil {
		return FileStamp{}, err
	}
	return FileStamp{
		ID:    FileIdentity{Dev: uint64(fi.VolumeSerialNumber), Ino: uint64(fi.FileIndexHigh)<<32 | uint64(fi.FileIndexLow)},
		Size:  int64(fi.FileSizeHigh)<<32 | int64(fi.FileSizeLow),
		Write: int64(fi.LastWriteTime.HighDateTime)<<32 | int64(fi.LastWriteTime.LowDateTime),
		Dir:   fi.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0,
	}, nil
}

// fileInfo reads the information of the file at path through a handle
// without access to its content.
func fileInfo(path string) (windows.ByHandleFileInformation, error) {
	var fi windows.ByHandleFileInformation
	p, err := windows.UTF16PtrFromString(winpath.Exact(path))
	if err != nil {
		return fi, err
	}
	h, err := windows.CreateFile(p, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return fi, err
	}
	defer windows.CloseHandle(h)
	err = windows.GetFileInformationByHandle(h, &fi)
	return fi, err
}

var (
	procFindFirstFileNameW = windows.NewLazySystemDLL("kernel32.dll").NewProc("FindFirstFileNameW")
	procFindNextFileNameW  = windows.NewLazySystemDLL("kernel32.dll").NewProc("FindNextFileNameW")
)

// HardLinkNames returns the other names (full paths) of the file at path,
// at most limit of them; none for a file with one name.
func HardLinkNames(path string, limit int) ([]string, error) {
	p, err := windows.UTF16PtrFromString(winpath.Exact(path))
	if err != nil {
		return nil, err
	}
	// The names come without the volume: \dir\name.
	vol := make([]uint16, windows.MAX_PATH+1)
	if err := windows.GetVolumePathName(p, &vol[0], uint32(len(vol))); err != nil {
		return nil, err
	}
	root := strings.TrimRight(stripLongPrefix(windows.UTF16ToString(vol)), `\`)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	h, _, e := procFindFirstFileNameW.Call(uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0])))
	if windows.Handle(h) == windows.InvalidHandle {
		return nil, e
	}
	defer windows.FindClose(windows.Handle(h))
	self := filepath.Clean(path)
	var out []string
	for {
		name := root + windows.UTF16ToString(buf[:n])
		if !strings.EqualFold(filepath.Clean(name), self) {
			if len(out) == limit {
				break
			}
			out = append(out, name)
		}
		n = uint32(len(buf))
		ok, _, e := procFindNextFileNameW.Call(h, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0])))
		if ok == 0 {
			if e == windows.ERROR_HANDLE_EOF {
				break
			}
			return out, e
		}
	}
	return out, nil
}
