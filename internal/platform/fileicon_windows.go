//go:build windows

package platform

import (
	"errors"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	procExtractIconExW            = shell32.NewProc("ExtractIconExW")
	procShellGetCachedImageIndexW = shell32.NewProc("Shell_GetCachedImageIndexW")
)

// IconCount returns the number of icons in file (an .ico, .exe, .dll …);
// 0 if it has none or cannot be read.
func IconCount(file string) int {
	p, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		return 0
	}
	n, _, _ := procExtractIconExW.Call(uintptr(unsafe.Pointer(p)), ^uintptr(0), 0, 0, 0) // nIconIndex -1: count
	runtime.KeepAlive(p)
	if int32(n) < 0 {
		return 0
	}
	return int(uint32(n))
}

// FileIconIndex adds icon index (counted from 0) of file to the system image
// lists and returns its ID there, for IconImage. It runs on a thread
// prepared by IconThread.
func FileIconIndex(file string, index int) (IconID, error) {
	if index < 0 {
		return 0, errors.New("negative icon index")
	}
	if _, err := os.Stat(file); err != nil {
		return 0, err // the shell would return its generic icon instead
	}
	if index >= IconCount(file) {
		return 0, errors.New("no such icon in the file")
	}
	p, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		return 0, err
	}
	r, _, _ := procShellGetCachedImageIndexW.Call(uintptr(unsafe.Pointer(p)), uintptr(index), 0)
	runtime.KeepAlive(p)
	if int32(r) < 0 {
		return 0, errors.New("Shell_GetCachedImageIndex failed")
	}
	return IconID(uint32(r)), nil
}
