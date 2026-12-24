package elevation

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// checkServer returns the account of the server of the pipe h, open in the
// helper, or an error unless the server is this same program: any other could
// start the helper too, and the UAC prompt would name DuxNav.
func checkServer(h windows.Handle) (account string, err error) {
	var pid uint32
	if err := windows.GetNamedPipeServerProcessId(h, &pid); err != nil {
		return "", err
	}
	server, err := imagePath(pid)
	if err != nil {
		return "", err
	}
	self, err := imagePath(uint32(os.Getpid()))
	if err != nil {
		return "", err
	}
	if !winpath.Same(server, self) {
		return "", fmt.Errorf("elevation: the server of the pipe is %s", server)
	}
	// The owner of the pipe, as createPipe set it: only administrators can
	// name an account other than their own there.
	sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return "", err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return "", err
	}
	return owner.String(), nil
}

// imagePath returns the path of the program that process pid runs, in the form
// of the kernel (\Device\...). It needs no rights to the process: the UAC
// prompt may name an administrator who has none to those of the user.
func imagePath(pid uint32) (string, error) {
	buf := make([]uint16, 0x7fff)
	info := struct { // SYSTEM_PROCESS_ID_INFORMATION
		pid  uintptr
		name windows.NTUnicodeString
	}{pid: uintptr(pid)}
	info.name.MaximumLength = uint16(len(buf) * 2)
	info.name.Buffer = &buf[0]
	err := windows.NtQuerySystemInformation(windows.SystemProcessIdInformation, unsafe.Pointer(&info), uint32(unsafe.Sizeof(info)), nil)
	if err != nil {
		return "", fmt.Errorf("elevation: program of process %d: %w", pid, err)
	}
	if info.name.Length == 0 {
		return "", fmt.Errorf("elevation: process %d has no program", pid)
	}
	return windows.UTF16ToString(buf[:info.name.Length/2]), nil
}
