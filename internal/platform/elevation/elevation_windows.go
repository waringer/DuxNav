//go:build windows

package elevation

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/elevate"
)

var (
	procShellExecuteExW     = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procGetMessageW         = user32.NewProc("GetMessageW")

	procAllowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
)

// Supported: jobs can run elevated on this system.
const Supported = true

const pipePrefix = `\\.\pipe\DuxNav-elev-`

var (
	// connectTimeout is how long the helper may take to connect once it
	// was started.
	connectTimeout = 60 * time.Second
	// tokenTimeout is how long the connected helper may take to send the
	// token.
	tokenTimeout = 10 * time.Second
)

// starter starts the helper process for pipe and token and returns a
// handle of it (tests start it without UAC).
type starter func(pipe, token string) (windows.Handle, error)

func launchRunas(ctx context.Context, owner uintptr) (*elevate.Client, error) {
	return launchWith(ctx, runas(currentOwner(owner)))
}

// currentOwner is the window a prompt for the user belongs to now (see
// pickOwner); main is the main window.
func currentOwner(main uintptr) uintptr {
	fg, _, _ := procGetForegroundWindow.Call()
	var pid uint32
	if fg != 0 {
		windows.GetWindowThreadProcessId(windows.HWND(fg), &pid)
	}
	return pickOwner(fg, pid, windows.GetCurrentProcessId(), main)
}

// pickOwner chooses the window the UAC prompt belongs to: the foreground
// window fg (of process fgPID) if it is one of ours, a job window say,
// else the main window. UAC prompts at once only for the foreground
// window; for another it just flashes in the taskbar.
func pickOwner(fg uintptr, fgPID, self uint32, main uintptr) uintptr {
	if fg != 0 && fgPID == self {
		return fg
	}
	return main
}

func randomHex() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// launchWith creates the pipe, starts the helper with start and returns
// the connection once the helper proved to be the process started.
func launchWith(ctx context.Context, start starter) (*elevate.Client, error) {
	name, token := pipePrefix+randomHex(), randomHex()
	h, err := createPipe(name)
	if err != nil {
		return nil, fmt.Errorf("elevation: pipe: %w", err)
	}
	proc, err := start(name, token)
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	defer windows.CloseHandle(proc)
	if err := connect(ctx, h, proc); err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	// Only the process just started may be the client.
	var got uint32
	want, err := windows.GetProcessId(proc)
	if err == nil {
		err = windows.GetNamedPipeClientProcessId(h, &got)
	}
	if err != nil || got != want {
		windows.DisconnectNamedPipe(h)
		windows.CloseHandle(h)
		return nil, fmt.Errorf("elevation: unexpected client of the pipe (process %d, want %d)", got, want)
	}
	f := os.NewFile(uintptr(h), name) // overlapped: reads and writes go on at once
	f.SetReadDeadline(time.Now().Add(tokenTimeout))
	buf := make([]byte, len(token)+1)
	if _, err := io.ReadFull(f, buf); err != nil || subtle.ConstantTimeCompare(buf, []byte(token+"\n")) != 1 {
		f.Close()
		return nil, errors.New("elevation: the helper did not identify itself")
	}
	f.SetReadDeadline(time.Time{})
	// The helper shows the questions of the shell (delete permanently?);
	// without this they would only flash in the taskbar.
	procAllowSetForegroundWindow.Call(uintptr(want))
	return elevate.NewClient(f), nil
}

// createPipe creates the one instance of the pipe name, open only to the
// user and to administrators (the UAC prompt may name another account).
func createPipe(name string) (windows.Handle, error) {
	tok := windows.GetCurrentProcessToken()
	user, err := tok.GetTokenUser()
	if err != nil {
		return 0, err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;GA;;;" + user.User.Sid.String() + ")(A;;GA;;;BA)")
	if err != nil {
		return 0, err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	flags := uint32(windows.PIPE_ACCESS_DUPLEX | windows.FILE_FLAG_FIRST_PIPE_INSTANCE | windows.FILE_FLAG_OVERLAPPED)
	mode := uint32(windows.PIPE_TYPE_BYTE | windows.PIPE_READMODE_BYTE | windows.PIPE_WAIT | windows.PIPE_REJECT_REMOTE_CLIENTS)
	return windows.CreateNamedPipe(n, flags, mode, 1, 64<<10, 64<<10, 0, sa)
}

// connect waits until the helper connects to h, gives up when the process
// ends, ctx is cancelled or connectTimeout passes.
func connect(ctx context.Context, h, proc windows.Handle) error {
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(ev)
	ov := &windows.Overlapped{HEvent: ev}
	err = windows.ConnectNamedPipe(h, ov)
	if err == nil || errors.Is(err, windows.ERROR_PIPE_CONNECTED) {
		return nil
	}
	if !errors.Is(err, windows.ERROR_IO_PENDING) {
		return err
	}
	done := make(chan struct{})
	defer close(done)
	go func() { // also keeps ov on the heap while the call is pending
		select {
		case <-ctx.Done():
			windows.CancelIoEx(h, ov)
		case <-done:
		}
	}()
	r, err := windows.WaitForMultipleObjects([]windows.Handle{ev, proc}, false, uint32(connectTimeout.Milliseconds()))
	var n uint32
	if r == windows.WAIT_OBJECT_0 {
		if err := windows.GetOverlappedResult(h, ov, &n, false); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		return nil
	}
	windows.CancelIoEx(h, ov)
	windows.GetOverlappedResult(h, ov, &n, true) // the call must end before ov goes
	switch {
	case err != nil:
		return err
	case r == windows.WAIT_OBJECT_0+1:
		return errors.New("elevation: the helper ended before it connected")
	}
	return errors.New("elevation: the helper did not connect")
}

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
	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00000100
	seeMaskFlagNoUI       = 0x00000400
)

// runas starts this program elevated as helper; the UAC prompt belongs to
// owner. ShellExecuteEx returns once the prompt was answered.
func runas(owner uintptr) starter {
	return func(pipe, token string) (windows.Handle, error) {
		exe, err := os.Executable()
		if err != nil {
			return 0, err
		}
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE) == nil {
			defer windows.CoUninitialize()
		}
		verb, _ := windows.UTF16PtrFromString("runas")
		file, _ := windows.UTF16PtrFromString(exe)
		params, _ := windows.UTF16PtrFromString(HelperFlag + " " + pipe + " " + token)
		info := shellExecuteInfo{
			fMask: seeMaskNoCloseProcess | seeMaskNoAsync | seeMaskFlagNoUI,
			hwnd:  owner, verb: verb, file: file, parameters: params,
			show: windows.SW_HIDE,
		}
		info.cbSize = uint32(unsafe.Sizeof(info))
		r, _, e := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
		if r == 0 {
			if errors.Is(e, windows.ERROR_CANCELLED) {
				return 0, ErrDeclined
			}
			return 0, fmt.Errorf("elevation: %w", e)
		}
		if info.process == 0 {
			return 0, errors.New("elevation: the helper did not start")
		}
		return info.process, nil
	}
}

// RunHelper is the helper process: args are the pipe name and the token
// from the command line. It serves fsys until the main process closes the
// connection (or ends).
func RunHelper(args []string, fsys elevate.FS) error {
	if len(args) != 2 || !strings.HasPrefix(args[0], pipePrefix) {
		return errors.New("elevation: bad helper arguments")
	}
	go idleLoop()
	f, err := openPipe(args[0])
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write([]byte(args[1] + "\n")); err != nil {
		return err
	}
	return elevate.Serve(f, fsys)
}

// idleLoop waits for window messages that never come. Windows shows the
// "app starting" cursor for a process started by ShellExecute until it
// waits for input (or a while passes); the helper has no window, so
// without this the cursor kept spinning over DuxNav.
func idleLoop() {
	runtime.LockOSThread() // the queue belongs to this thread
	var msg [64]byte       // MSG
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
	}
}

func openPipe(name string) (*os.File, error) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(n, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: name, Err: err}
	}
	return os.NewFile(uintptr(h), name), nil
}
