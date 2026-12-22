//go:build windows

package platform

import (
	"errors"
	"runtime"
	"unsafe"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

var (
	procExtractIconExW            = shell32.NewProc("ExtractIconExW")
	procShellGetCachedImageIndexW = shell32.NewProc("Shell_GetCachedImageIndexW")
)

// IconCount returns the number of icons in file (an .ico, .exe, .dll …);
// 0 if it has none or cannot be read. An error (winpath.ErrInexact) means
// that the shell would take the path for another entry.
func IconCount(file string) (int, error) {
	p, err := winpath.ShellUTF16("read icon", file)
	if err != nil {
		return 0, err
	}
	n, _, _ := procExtractIconExW.Call(uintptr(unsafe.Pointer(p)), ^uintptr(0), 0, 0, 0) // nIconIndex -1: count
	runtime.KeepAlive(p)
	if int32(n) < 0 {
		return 0, nil
	}
	return int(uint32(n)), nil
}

// FileIconIndex adds icon index (counted from 0) of file to the system image
// lists and returns its ID there, for IconImage. It runs on a thread
// prepared by IconThread.
func FileIconIndex(file string, index int) (IconID, error) {
	if index < 0 {
		return 0, errors.New("negative icon index")
	}
	p, err := winpath.ShellUTF16("read icon", file)
	if err != nil {
		return 0, err
	}
	if _, err := winpath.Stat(file); err != nil {
		return 0, err // the shell would return its generic icon instead
	}
	if n, err := IconCount(file); err != nil || index >= n {
		return 0, errors.New("no such icon in the file")
	}
	r, _, _ := procShellGetCachedImageIndexW.Call(uintptr(unsafe.Pointer(p)), uintptr(index), 0)
	runtime.KeepAlive(p)
	if int32(r) < 0 {
		return 0, errors.New("Shell_GetCachedImageIndex failed")
	}
	return IconID(uint32(r)), nil
}
