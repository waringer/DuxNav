package local

import (
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// deleted reports whether the open folder d was deleted meanwhile, which
// openDir allows. Reading it then ends as if it had no (more) entries.
func deleted(d *winpath.File) bool {
	c, err := d.SyscallConn()
	if err != nil {
		return false
	}
	var info struct { // FILE_STANDARD_INFO
		allocationSize, endOfFile int64
		links                     uint32
		deletePending, directory  byte
	}
	cerr := c.Control(func(h uintptr) {
		err = windows.GetFileInformationByHandleEx(windows.Handle(h), windows.FileStandardInfo, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	})
	return cerr == nil && err == nil && info.deletePending != 0
}
