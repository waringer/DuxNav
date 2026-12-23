//go:build windows

package platform

import (
	"errors"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procShellExecuteExW = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

// shellExecuteInfo is SHELLEXECUTEINFOW.
type shellExecuteInfo struct {
	cbSize       uint32
	fMask        uint32
	hwnd         uintptr
	verb         *uint16
	file         *uint16
	parameters   *uint16
	directory    *uint16
	show         int32
	instApp      uintptr
	idList       uintptr
	class        *uint16
	keyClass     uintptr
	hotKey       uint32
	iconOrMonitr uintptr
	process      windows.Handle
}

const (
	seeMaskNoAsync  = 0x00000100
	seeMaskFlagNoUI = 0x00000400
)

// Run starts file (a program, or a document opened by its application)
// with args, each quoted by the Windows rules, in folder dir ("": none),
// elevated if admin; owner is the window the UAC prompt belongs to. It
// does not wait for the program. Declining the UAC prompt returns
// ErrDeclined. Windows shows no error dialogs of its own.
func Run(file string, args []string, dir string, admin bool, owner uintptr) error {
	if _, err := checkStart(file, dir, admin); err != nil {
		return err // names the program before an argument
	}
	args, err := PassPaths(args)
	if err != nil {
		return err
	}
	return RunParams(file, JoinArgs(args), dir, admin, owner)
}

// RunParams is Run with the parameters as one finished command line text
// ("": none), e.g. the arguments of a shortcut followed by quoted paths. For
// a file or dir the shell would take for another entry, also in a shortcut,
// see SetStartDirect.
func RunParams(file, params string, dir string, admin bool, owner uintptr) error {
	direct, err := checkStart(file, dir, admin)
	if err != nil {
		return err
	}
	if direct {
		return startExact(file, params, dir)
	}
	if done, err := startShortcut(file, params, dir, admin); done {
		return err
	}
	verb := "open"
	if admin {
		verb = "runas"
	}
	v, err := windows.UTF16PtrFromString(verb)
	if err != nil {
		return err
	}
	f, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	var p, directory *uint16
	if params != "" {
		if p, err = windows.UTF16PtrFromString(params); err != nil {
			return err
		}
	}
	if dir != "" {
		if directory, err = windows.UTF16PtrFromString(dir); err != nil {
			return err
		}
	}
	// ShellExecuteEx wants COM on an apartment thread; NOASYNC because the
	// thread ends its apartment right after the call.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE) == nil {
		defer windows.CoUninitialize()
	}
	info := shellExecuteInfo{
		fMask: seeMaskNoAsync | seeMaskFlagNoUI,
		hwnd:  owner, verb: v, file: f, parameters: p, directory: directory,
		show: windows.SW_SHOWNORMAL,
	}
	info.cbSize = uint32(unsafe.Sizeof(info))
	r, _, e := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		if errors.Is(e, windows.ERROR_CANCELLED) {
			return ErrDeclined
		}
		return e
	}
	return nil
}

// JoinArgs quotes each value by the rules of CommandLineToArgvW and joins
// them with spaces.
func JoinArgs(args []string) string {
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = windows.EscapeArg(a)
	}
	return strings.Join(q, " ")
}
