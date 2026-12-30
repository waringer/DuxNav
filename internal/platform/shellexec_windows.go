package platform

import (
	"errors"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/waringer/DuxNav/internal/i18n"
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
	seeMaskClassKey       = 0x00000003
	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00000100
	seeMaskFlagNoUI       = 0x00000400
)

// shellExecuteEx is a variable for tests: the real one starts something.
var shellExecuteEx = func(info *shellExecuteInfo) error {
	if r, _, e := procShellExecuteExW.Call(uintptr(unsafe.Pointer(info))); r == 0 {
		return e
	}
	return nil
}

// ShellStart is what ShellExecute starts.
type ShellStart struct {
	File   string // the shell must take it for itself (checkStart)
	Params string // the finished command line text; "": none
	Dir    string // the working folder; "": none
	Admin  bool   // elevated, with the UAC prompt
	Owner  uintptr
	Show   int32 // SW_*

	// Process asks for a handle of the process, which the caller closes. It is
	// 0 if there is none, e.g. because a running program took the file.
	Process bool
}

// ShellExecute starts s by the shell and returns once the UAC prompt, if any,
// was answered; declining it is ErrDeclined. Windows shows no error dialogs of
// its own. Programs and batch files with a full path start elevated by the
// command Windows has for them, whatever the user's own file types say (adminClass).
func ShellExecute(s ShellStart) (windows.Handle, error) {
	verb := "open"
	info := shellExecuteInfo{fMask: seeMaskNoAsync | seeMaskFlagNoUI, hwnd: s.Owner, show: s.Show}
	if s.Process {
		info.fMask |= seeMaskNoCloseProcess
	}
	if s.Admin {
		verb = "runas"
		if class := adminClass(s.File); class != "" {
			k, err := registry.OpenKey(registry.LOCAL_MACHINE, machineClasses+class, registry.QUERY_VALUE|registry.ENUMERATE_SUB_KEYS)
			if err != nil { // never by the user's file types instead
				return 0, i18n.Errorf("the file type %s of Windows cannot be read: %w", class, err)
			}
			defer k.Close()
			info.fMask |= seeMaskClassKey
			info.keyClass = uintptr(k)
			s.File = filepath.Clean(s.File) // with a class key the shell finds no path with / or ..
		}
	}
	for _, t := range []struct {
		to   **uint16
		text string
	}{{&info.verb, verb}, {&info.file, s.File}, {&info.parameters, s.Params}, {&info.directory, s.Dir}} {
		if t.text == "" && t.to != &info.file { // no file would be the working folder
			continue
		}
		p, err := windows.UTF16PtrFromString(t.text)
		if err != nil {
			return 0, err
		}
		*t.to = p
	}
	// ShellExecuteEx wants COM on an apartment thread; NOASYNC because the
	// thread ends its apartment right after the call.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE) == nil {
		defer windows.CoUninitialize()
	}
	info.cbSize = uint32(unsafe.Sizeof(info))
	if err := shellExecuteEx(&info); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return 0, ErrDeclined
		}
		return 0, err
	}
	return info.process, nil
}

// machineClasses holds the file types of Windows, which only administrators
// can change (a variable for tests).
var machineClasses = `SOFTWARE\Classes\`

// adminClass is the file type of Windows that says how file starts elevated,
// "" if it is no program or batch file by its name. Without it the shell asks
// the file types of the user first (HKCU), where any program of the account
// may name another one to start; the UAC prompt would come after DuxNav has
// said what starts.
//
// Only for full paths: with a class key the shell does not search for a bare
// name. The user's account decides what that is anyway (PATH, App Paths).
//
//i18n:skip names of file types
func adminClass(file string) string {
	if !filepath.IsAbs(file) {
		return ""
	}
	switch typeExt(file) {
	case ".exe":
		return "exefile"
	case ".bat":
		return "batfile"
	case ".cmd":
		return "cmdfile"
	}
	return ""
}
