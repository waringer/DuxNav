package stage

import (
	"io/fs"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// mkdirPrivate creates the folder path, an error if it exists. The user, the
// system and administrators have full access to it and to what is created in
// it, nobody else: it inherits nothing. The rights are there from the start.
func mkdirPrivate(path string) error {
	fail := func(err error) error { return &os.PathError{Op: "mkdir", Path: path, Err: err} }
	sid, err := platform.CurrentUserSID()
	if err != nil {
		return fail(err)
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + sid + ")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return fail(err)
	}
	p, err := winpath.UTF16(path)
	if err != nil {
		return fail(err)
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	if err := windows.CreateDirectory(p, &sa); err != nil {
		return fail(err)
	}
	return nil
}

// folderMeta gives the staged folder to the attributes and times of from, once
// it is filled. A read-only folder can still be filled and removed here.
func folderMeta(from, to string, _ fs.FileInfo) error {
	return winpath.Err(local.FS{}.CopyMeta(from, to))
}

// longPath expands 8.3 short names in p (the temp folder may be given as
// C:\Users\ABCDEF~1\...); p if that fails.
func longPath(p string) string {
	in, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return p
	}
	buf := make([]uint16, windows.MAX_PATH)
	for {
		n, err := windows.GetLongPathName(in, &buf[0], uint32(len(buf)))
		if err != nil || n == 0 {
			return p
		}
		if int(n) < len(buf) {
			return windows.UTF16ToString(buf[:n])
		}
		buf = make([]uint16, n)
	}
}

// running reports whether a process with the ID pid runs.
func running(pid uint32) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		// Access denied: it exists (another user's process).
		return err == windows.ERROR_ACCESS_DENIED
	}
	defer windows.CloseHandle(h)
	var code uint32
	if windows.GetExitCodeProcess(h, &code) != nil {
		return true
	}
	return code == 259 // STILL_ACTIVE
}
