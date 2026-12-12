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
	procIsWindowVisible  = user32.NewProc("IsWindowVisible")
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

// TestClosedInFront: a window knows after its end whether it was the
// foreground window when it was closed. DestroyWindow hides it before
// WM_DESTROY, which deactivates it: then the foreground is gone already.
func TestClosedInFront(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	old := foreground
	t.Cleanup(func() { foreground = old })
	class, _ := syscall.UTF16PtrFromString("STATIC")
	for _, c := range []struct {
		name         string
		close, front bool
	}{
		{"closed in front", true, true},
		{"closed behind", true, false},
		{"destroyed in front", false, true},
		{"destroyed behind", false, false},
	} {
		// Visible (off screen, not activated): DestroyWindow hides it first.
		const wsVisible, wsExNoActivate = 0x10000000, 0x08000000
		off := uintptr(^uint32(31999)) // int32 -32000
		hwnd, _, err := procCreateWindowEx.Call(wsExNoActivate, uintptr(unsafe.Pointer(class)), 0, 0x00CF0000|wsVisible,
			off, off, 400, 300, 0, 0, 0, 0)
		if hwnd == 0 {
			t.Fatalf("CreateWindowEx: %v", err)
		}
		h := Attach(hwnd, nil)
		fg := hwnd + 4 // another window
		if c.front {
			fg = hwnd
		}
		// Closed: hiding deactivates the window, the foreground is gone at
		// WM_DESTROY (0 in the log of H1-Fix). Destroyed directly: it stays.
		foreground = func() uintptr {
			if fg == hwnd && c.close {
				if r, _, _ := procIsWindowVisible.Call(hwnd); r == 0 {
					return 0
				}
			}
			return fg
		}
		if c.close {
			procSendMessage.Call(hwnd, wmClose, 0, 0) // DefWindowProc destroys it
		} else {
			procDestroyWindow.Call(hwnd)
		}
		if h.ClosedInFront() != c.front {
			t.Fatalf("%s: ClosedInFront %v", c.name, !c.front)
		}
	}
}

// TestCloseOwnerFirst: a window in front that is closed brings its owner
// to the front first and closes only then, so the focus never goes to
// another program (H1-Fix). If the owner does not come, it closes anyway.
func TestCloseOwnerFirst(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	oldSet, oldFg, oldAfter, oldEvery := setForeground, foreground, afterFunc, closeWaitEvery
	t.Cleanup(func() { setForeground, foreground, afterFunc, closeWaitEvery = oldSet, oldFg, oldAfter, oldEvery })
	waits := 0 // retries of Activate and of closeWait
	afterFunc = func(_ time.Duration, f func()) { waits++; f() }
	isWindow := user32.NewProc("IsWindow")
	getWindow := user32.NewProc("GetWindow")
	class, _ := syscall.UTF16PtrFromString("STATIC")
	create := func() uintptr {
		hwnd, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), 0, 0x00CF0000,
			100, 100, 400, 300, 0, 0, 0, 0)
		if hwnd == 0 {
			t.Fatalf("CreateWindowEx: %v", err)
		}
		return hwnd
	}
	for _, refuse := range []bool{false, true} {
		owner, owned := create(), create()
		Attach(owner, nil)
		h := Attach(owned, nil)
		h.SetOwner(owner)
		pump(t, func() bool { r, _, _ := getWindow.Call(owned, 4); return r == owner })
		fg := owned
		waits = 0
		setForeground = func(hwnd uintptr) {
			if !refuse {
				fg = hwnd
			}
		}
		foreground = func() uintptr { return fg }
		procSendMessage.Call(owned, wmClose, 0, 0)
		procSendMessage.Call(owned, wmClose, 0, 0) // a second click meanwhile
		if r, _, _ := isWindow.Call(owned); r == 0 {
			t.Fatalf("refuse %v: closed before its owner was asked to the front", refuse)
		}
		pump(t, func() bool { r, _, _ := isWindow.Call(owned); return r == 0 })
		if got := h.ClosedInFront(); got != refuse { // closed without the focus, or the fallback
			t.Fatalf("refuse %v: ClosedInFront %v", refuse, got)
		}
		if !refuse && (fg != owner || waits != 0) {
			t.Fatalf("foreground %#x after %d waits, want the owner %#x at once", fg, waits, owner)
		}
		if refuse && waits < closeWaitTries {
			t.Fatalf("closed after %d waits, want %d", waits, closeWaitTries)
		}
		procDestroyWindow.Call(owner)
	}
}
