//go:build windows

package win

import (
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

var (
	procCreateWindowEx   = user32.NewProc("CreateWindowExW")
	procDestroyWindow    = user32.NewProc("DestroyWindow")
	procPeekMessage      = user32.NewProc("PeekMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procDispatchMessage  = user32.NewProc("DispatchMessageW")
)

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

// pump dispatches the messages of this thread until cond holds or the
// timeout expires.
func pump(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	var m msg
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timeout")
		}
		for {
			r, _, _ := procPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1) // PM_REMOVE
			if r == 0 {
				break
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestPlacement(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := syscall.UTF16PtrFromString("STATIC")
	const wsOverlappedWindow = 0x00CF0000
	hwnd, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), 0, wsOverlappedWindow,
		100, 100, 400, 300, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatalf("CreateWindowEx: %v", err)
	}
	defer procDestroyWindow.Call(hwnd)

	changes := 0
	h := Attach(hwnd, func() { changes++ })
	pump(t, func() bool { _, ok := h.Placement(); return ok })
	if p, _ := h.Placement(); p.Width != 400 || p.Height != 300 || p.Maximized {
		t.Fatalf("initial placement %+v", p)
	}

	want := Placement{X: 150, Y: 120, Width: 500, Height: 350}
	h.SetPlacement(want)
	pump(t, func() bool { p, _ := h.Placement(); return p == want })

	h.SetPlacement(Placement{X: 150, Y: 120, Width: 500, Height: 350, Maximized: true})
	pump(t, func() bool { p, _ := h.Placement(); return p.Maximized })
	if p, _ := h.Placement(); p.X != 150 || p.Width != 500 {
		t.Fatalf("restore rect lost while maximized: %+v", p)
	}
	if changes < 3 {
		t.Fatalf("onChange called %d times", changes)
	}

	procDestroyWindow.Call(hwnd)
	if _, ok := h.Placement(); !ok {
		t.Fatal("placement must survive the window")
	}
}

func TestSetOwner(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := syscall.UTF16PtrFromString("STATIC")
	const wsOverlappedWindow = 0x00CF0000
	create := func() uintptr {
		hwnd, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), 0, wsOverlappedWindow,
			100, 100, 400, 300, 0, 0, 0, 0)
		if hwnd == 0 {
			t.Fatalf("CreateWindowEx: %v", err)
		}
		return hwnd
	}
	owner, owned := create(), create()
	defer procDestroyWindow.Call(owner)
	defer procDestroyWindow.Call(owned)
	getWindow := user32.NewProc("GetWindow")
	const gwOwner = 4
	h := Attach(owned, nil)
	h.SetOwner(owner)
	pump(t, func() bool { r, _, _ := getWindow.Call(owned, gwOwner); return r == owner })
}

func TestSetTitle(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := syscall.UTF16PtrFromString("STATIC")
	hwnd, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), 0, 0x00CF0000,
		100, 100, 400, 300, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatalf("CreateWindowEx: %v", err)
	}
	defer procDestroyWindow.Call(hwnd)
	getText := user32.NewProc("GetWindowTextW")
	h := Attach(hwnd, nil)
	h.SetTitle("first")
	h.SetTitle("(40%) Copying – DuxNav") // only the last one counts
	pump(t, func() bool {
		buf := make([]uint16, 64)
		n, _, _ := getText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		return syscall.UTF16ToString(buf[:n]) == "(40%) Copying – DuxNav"
	})
}

func TestRun(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := syscall.UTF16PtrFromString("STATIC")
	hwnd, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), 0, 0x00CF0000,
		100, 100, 400, 300, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatalf("CreateWindowEx: %v", err)
	}
	defer procDestroyWindow.Call(hwnd)
	h := Attach(hwnd, nil)
	var got []int
	h.Run(func() { got = append(got, 1) })
	h.Run(func() { got = append(got, 2) })
	pump(t, func() bool { return len(got) == 2 })
	if got[0] != 1 || got[1] != 2 {
		t.Fatalf("order %v", got)
	}
}

// fakeForeground replaces the system calls of Activate: the window becomes
// the foreground on the try refuse+1 (Windows refusing the first ones),
// retries run at once.
func fakeForeground(t *testing.T, refuse int) (tries *int) {
	t.Helper()
	oldSet, oldFg, oldPost, oldAfter := setForeground, foreground, postActivate, afterFunc
	t.Cleanup(func() { setForeground, foreground, postActivate, afterFunc = oldSet, oldFg, oldPost, oldAfter })
	n := 0
	var fg uintptr
	setForeground = func(hwnd uintptr) {
		n++
		if n > refuse {
			fg = hwnd
		}
	}
	foreground = func() uintptr { return fg }
	postActivate = func(hwnd, gen, attempt uintptr) { activateStep(hwnd, gen, attempt) }
	afterFunc = func(_ time.Duration, f func()) { f() }
	return &n
}

// TestActivateRetries: a window Windows does not let to the front at once
// (the UAC prompt just closing) tries again until it is in front.
func TestActivateRetries(t *testing.T) {
	tries := fakeForeground(t, 3)
	activateStep(0x10, uintptr(activateGen.Add(1)), 0)
	if *tries != 4 {
		t.Fatalf("%d tries, want 4 (3 refused)", *tries)
	}
	// It gives up after activateTries.
	tries = fakeForeground(t, 1000)
	activateStep(0x10, uintptr(activateGen.Add(1)), 0)
	if *tries != activateTries+1 {
		t.Fatalf("%d tries, want %d", *tries, activateTries+1)
	}
}

// TestActivateLatestWins: a later Activate (of another window) stops the
// retries of an earlier one.
func TestActivateLatestWins(t *testing.T) {
	tries := fakeForeground(t, 1000)
	var later func()
	afterFunc = func(_ time.Duration, f func()) {
		if later == nil {
			later = f // the first retry waits
		}
	}
	activateStep(0x10, uintptr(activateGen.Add(1)), 0)
	activateGen.Add(1) // another window was activated meanwhile
	later()
	if *tries != 1 {
		t.Fatalf("%d tries, want 1: the earlier Activate went on", *tries)
	}
}
