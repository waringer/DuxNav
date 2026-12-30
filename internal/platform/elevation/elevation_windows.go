//go:build windows

package elevation

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"os"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
)

var (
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
	// exitTimeout is how long the helper may take to end after its
	// connection, for its exit code to be logged.
	exitTimeout = 5 * time.Second
)

// Variables for tests.
var (
	blockForeignJunctions = platform.BlockForeignJunctions
	onlySystemDLLs        = platform.OnlySystemDLLs
)

// The exit codes of the helper: it has no log of its own, so they are all
// that tells of errors without a connection. A crash of Go ends with 2.
const (
	exitArgs   = 10 // bad arguments
	exitPipe   = 11 // the pipe could not be opened
	exitToken  = 12 // the token could not be sent
	exitServe  = 13 // the connection ended with an error
	exitServer = 14 // the server of the pipe is not this program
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
		return nil, i18n.Errorf("the pipe to the helper cannot be created: %w", err)
	}
	proc, err := start(name, token)
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	watched := false // logExit closes proc
	defer func() {
		if !watched {
			windows.CloseHandle(proc)
		}
	}()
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
		return nil, i18n.Errorf("unexpected client of the pipe (process %d, want %d)", got, want)
	}
	f := os.NewFile(uintptr(h), name) // overlapped: reads and writes go on at once
	f.SetReadDeadline(time.Now().Add(tokenTimeout))
	buf := make([]byte, len(token)+1)
	if _, err := io.ReadFull(f, buf); err != nil || subtle.ConstantTimeCompare(buf, []byte(token+"\n")) != 1 {
		f.Close()
		watched = true
		go logExit(proc)
		return nil, i18n.Errorf("the helper did not identify itself")
	}
	f.SetReadDeadline(time.Time{})
	// The helper shows the questions of the shell (delete permanently?);
	// without this they would only flash in the taskbar.
	procAllowSetForegroundWindow.Call(uintptr(want))
	c := elevate.NewClient(f)
	watched = true
	go func() {
		<-c.Done()
		logExit(proc)
	}()
	return c, nil
}

// logExit waits until the helper proc has ended, logs an exit code other than
// 0 and closes the handle.
func logExit(proc windows.Handle) {
	defer windows.CloseHandle(proc)
	if ev, err := windows.WaitForSingleObject(proc, uint32(exitTimeout.Milliseconds())); err != nil || ev != windows.WAIT_OBJECT_0 {
		dlog.Errorf("elevation: the helper still runs %v after its connection ended", exitTimeout)
		return
	}
	var code uint32
	if err := windows.GetExitCodeProcess(proc, &code); err != nil {
		dlog.Errorf("elevation: exit code of the helper: %v", err)
	} else if code != 0 {
		dlog.Errorf("elevation: the helper ended with exit code %d", code)
	}
}

// createPipe creates the one instance of the pipe name, open only to the
// user and to administrators (the UAC prompt may name another account). The
// user owns it: that tells the helper the account (checkServer).
func createPipe(name string) (windows.Handle, error) {
	tok := windows.GetCurrentProcessToken()
	user, err := tok.GetTokenUser()
	if err != nil {
		return 0, err
	}
	sid := user.User.Sid.String()
	sd, err := windows.SecurityDescriptorFromString("O:" + sid + "D:P(A;;GA;;;" + sid + ")(A;;GA;;;BA)")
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
		var code uint32
		if err := windows.GetExitCodeProcess(proc, &code); err != nil {
			return i18n.Errorf("the helper ended before it connected (exit code unknown: %w)", err)
		}
		err := i18n.Errorf("the helper ended before it connected (exit code %d)", code)
		dlog.Errorf("elevation: %v", err)
		return err
	}
	return i18n.Errorf("the helper did not connect")
}

// shellExecute starts something by the shell (a variable for tests: the real
// one shows the UAC prompt).
var shellExecute = platform.ShellExecute

// runas starts this program elevated as helper; the UAC prompt belongs to
// owner. ShellExecuteEx returns once the prompt was answered.
func runas(owner uintptr) starter {
	return func(pipe, token string) (windows.Handle, error) {
		return runasSelf(owner, HelperFlag, pipe, token)
	}
}

// runasSelf starts this program elevated with args and returns a handle of
// the process.
func runasSelf(owner uintptr, args ...string) (windows.Handle, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	proc, err := shellExecute(platform.ShellStart{
		File: exe, Params: windows.ComposeCommandLine(args), Admin: true,
		Owner: owner, Show: windows.SW_HIDE, Process: true,
	})
	switch {
	case errors.Is(err, platform.ErrDeclined):
		return 0, ErrDeclined
	case errors.Is(err, windows.ERROR_ACCESS_DISABLED_BY_POLICY):
		dlog.Errorf("elevation: %v", err)
		return 0, ErrBlocked
	case err != nil:
		return 0, err
	case proc == 0:
		return 0, i18n.Errorf("the helper did not start")
	}
	return proc, nil
}

// RunHelper is the helper process: args are the pipe name and the token
// from the command line. It serves what newFS returns until the main process closes the
// connection (or ends) and returns the exit code. It opens no files of its
// own: the log goes to the main process.
func RunHelper(args []string, newFS func() elevate.FS) int {
	dllErr := onlySystemDLLs() // before anything loads one
	lines := elevate.NewLog()
	log.SetOutput(lines)
	log.SetFlags(0) // the main process adds date and time
	if dllErr != nil {
		log.Printf("elevation: DLLs may come from the folder of the program: %v", dllErr)
	}
	if len(args) != 2 || !strings.HasPrefix(args[0], pipePrefix) {
		return exitArgs
	}
	// Another program could put a junction into the way after a path was
	// checked (elevate). Not in RunStarter: programs it starts may inherit it.
	if err := blockForeignJunctions(); err != nil {
		log.Printf("elevation: no protection from foreign junctions: %v", err)
	}
	fsys := newFS()
	go idleLoop()
	f, err := openPipe(args[0])
	if err != nil {
		return exitPipe
	}
	defer f.Close()
	account, err := checkServer(windows.Handle(f.Fd()))
	if err != nil {
		return exitServer
	}
	if _, err := f.Write([]byte(args[1] + "\n")); err != nil {
		return exitToken
	}
	if err := elevate.ServeLog(f, fsys, account, lines); err != nil {
		return exitServe
	}
	return 0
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

// openPipe opens the pipe name. Its server can see who the helper is, but
// cannot act in its name.
func openPipe(name string) (*os.File, error) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(n, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: name, Err: err}
	}
	return os.NewFile(uintptr(h), name), nil
}
