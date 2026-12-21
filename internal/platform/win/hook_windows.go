//go:build windows

package win

import (
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/waringer/DuxNav/internal/diag/dlog"
)

var (
	user32                 = syscall.NewLazyDLL("user32.dll")
	procSetWindowLongPtr   = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProc     = user32.NewProc("CallWindowProcW")
	procPostMessage        = user32.NewProc("PostMessageW")
	procGetWindowPlacement = user32.NewProc("GetWindowPlacement")
	procSetWindowPlacement = user32.NewProc("SetWindowPlacement")
	procIsIconic           = user32.NewProc("IsIconic")
	procShowWindow         = user32.NewProc("ShowWindow")
	procSetForeground      = user32.NewProc("SetForegroundWindow")
	procGetForeground      = user32.NewProc("GetForegroundWindow")
	procSetWindowText      = user32.NewProc("SetWindowTextW")
	procGetWindow          = user32.NewProc("GetWindow")
)

const (
	gwlpWndProc    = ^uintptr(3) // -4
	gwlpHwndParent = ^uintptr(7) // -8: the owner of a top-level window

	wmDestroy          = 0x0002
	wmClose            = 0x0010
	wmWindowPosChanged = 0x0047
	wmNCDestroy        = 0x0082
	wmDeviceChange     = 0x0219
	wmEndSession       = 0x0016
	dbtDeviceArrival   = 0x8000
	dbtRemoveComplete  = 0x8004
	wmApp              = 0x8000
	wmAppInit          = wmApp + 0x101
	wmAppPlace         = wmApp + 0x102
	wmAppActivate      = wmApp + 0x103
	wmAppOwner         = wmApp + 0x104
	wmAppTitle         = wmApp + 0x105
	wmAppRun           = wmApp + 0x106
	wmAppCloseWait     = wmApp + 0x108 // caption_windows.go has 0x107

	swShowNormal      = 1
	swShowMinimized   = 2
	swRestore         = 9
	swShowMaximized   = 3
	wpfRestoreToMaxed = 0x0002
	swShowMinNoActive = 7
	swMinimize        = 6
)

type point struct{ X, Y int32 }

type rect struct{ Left, Top, Right, Bottom int32 }

type windowPlacement struct {
	length    uint32
	flags     uint32
	showCmd   uint32
	minPos    point
	maxPos    point
	normalPos rect
}

// Placement is the restored ("normal") position and size of a window in
// workspace coordinates (physical pixels) and whether it is maximized.
type Placement struct {
	X, Y, Width, Height int
	Maximized           bool
	// Minimized shows the window minimized without activating it; with
	// Maximized it comes back maximized when restored (start with Windows).
	Minimized bool
}

// Hook is an attached main window.
type Hook struct {
	hwnd     uintptr
	old      uintptr
	onChange func()

	cur        atomic.Pointer[Placement]
	device     atomic.Pointer[func()]
	endSession atomic.Pointer[func()]
	inFront    atomic.Bool // the window was the foreground when destroyed
	closeStep  int         // of a close in two steps (deferClose); on the window thread
	mu         sync.Mutex
	pending    *Placement
	title      *string  // set by SetTitle, applied on the window thread
	caption    *Caption // set by SetCaption, applied on the window thread
	run        []func() // set by Run, called on the window thread
}

var (
	hooksMu sync.Mutex
	hooks   = map[uintptr]*Hook{}
	procCB  = syscall.NewCallback(wndProc)
)

// Attach subclasses the window hwnd. onChange (may be nil) is called on the
// window thread whenever the placement changed.
//
// Attach may be called from another goroutine while the window thread is
// blocked (Gio delivers app.Win32ViewEvent that way). Therefore everything
// that must run on the window thread is posted, never sent.
func Attach(hwnd uintptr, onChange func()) *Hook {
	h := &Hook{hwnd: hwnd, onChange: onChange}
	hooksMu.Lock()
	hooks[hwnd] = h
	hooksMu.Unlock()
	// Both calls fail only for an invalid window. Every window has a window
	// procedure, so 0 means failure; err (GetLastError) may be stale and is
	// only logged. Without subclassing wndProc never runs and h.old is unused.
	var err error
	h.old, _, err = procSetWindowLongPtr.Call(hwnd, gwlpWndProc, procCB)
	if h.old == 0 {
		dlog.Errorf("window %#x: subclassing failed: %v", hwnd, err)
	}
	if r, _, err := procPostMessage.Call(hwnd, wmAppInit, 0, 0); r == 0 {
		dlog.Errorf("window %#x: posting the init message failed: %v", hwnd, err)
	}
	return h
}

// OnEndSession sets f to be called (on the window thread) when Windows ends
// the session (log off, shut down). The process is ended after f returns.
func (h *Hook) OnEndSession(f func()) { h.endSession.Store(&f) }

// OnDeviceChange sets f to be called (on the window thread) when a device
// such as a USB drive was added or removed.
func (h *Hook) OnDeviceChange(f func()) { h.device.Store(&f) }

// Activate restores the window if it is minimized and brings it to the
// front (asynchronously, on the window thread). Windows only allows that
// when the foreground process permitted it (AllowSetForegroundWindow).
//
// Windows refuses that while another process has the foreground, for
// example the UAC prompt just being closed; the window that had the
// foreground before gets it back then. So the window tries again for a
// while until it is in front. The latest Activate (of any window) wins:
// earlier ones stop trying.
func (h *Hook) Activate() {
	procPostMessage.Call(h.hwnd, wmAppActivate, uintptr(activateGen.Add(1)), 0)
}

// Retries of Activate.
var (
	activateGen   atomic.Uint64 // the latest Activate; older ones give up
	activateTries = 12
	activateEvery = 250 * time.Millisecond

	// The system calls; tests replace them.
	setForeground = func(hwnd uintptr) { procSetForeground.Call(hwnd) }
	foreground    = func() uintptr { r, _, _ := procGetForeground.Call(); return r }
	postActivate  = func(hwnd, gen, attempt uintptr) { procPostMessage.Call(hwnd, wmAppActivate, gen, attempt) }
	afterFunc     = func(d time.Duration, f func()) { time.AfterFunc(d, f) }
)

// activateStep is attempt (0 first) of the Activate gen of hwnd, on its
// window thread.
func activateStep(hwnd, gen, attempt uintptr) {
	if uint64(gen) != activateGen.Load() {
		return // a later Activate took over
	}
	setForeground(hwnd)
	if foreground() == hwnd {
		if attempt > 0 {
			dlog.Printf("window %#x: in front after %d retries", hwnd, attempt)
		}
		return
	}
	if int(attempt) >= activateTries {
		dlog.Printf("window %#x: Windows did not let it to the front (foreground %#x)", hwnd, foreground())
		return
	}
	afterFunc(activateEvery, func() { postActivate(hwnd, gen, attempt+1) })
}

// SetOwner makes owner (a window handle) the owner of the window
// (asynchronously, on the window thread): it then stays above the owner and
// is minimized with it.
func (h *Hook) SetOwner(owner uintptr) { procPostMessage.Call(h.hwnd, wmAppOwner, owner, 0) }

// SetTitle sets the window title (asynchronously, on the window thread). It
// is a lighter way than Gio's app.Title option, whose Configure also calls
// SetWindowPos and ShowWindow(SW_SHOWNORMAL): that activates the window and,
// for an owned window, waits for the owner's thread.
func (h *Hook) SetTitle(s string) {
	h.mu.Lock()
	h.title = &s
	h.mu.Unlock()
	procPostMessage.Call(h.hwnd, wmAppTitle, 0, 0)
}

// Run calls f on the window thread (asynchronously, in order).
func (h *Hook) Run(f func()) {
	h.mu.Lock()
	h.run = append(h.run, f)
	h.mu.Unlock()
	procPostMessage.Call(h.hwnd, wmAppRun, 0, 0)
}

// HWND returns the window handle.
func (h *Hook) HWND() uintptr { return h.hwnd }

// Placement returns the last known placement of the window. It is kept
// after the window is destroyed.
func (h *Hook) Placement() (Placement, bool) {
	if p := h.cur.Load(); p != nil {
		return *p, true
	}
	return Placement{}, false
}

// SetPlacement moves the window to p (asynchronously, on the window
// thread). A position on a monitor that no longer exists is moved into view
// by Windows.
func (h *Hook) SetPlacement(p Placement) {
	h.mu.Lock()
	h.pending = &p
	h.mu.Unlock()
	procPostMessage.Call(h.hwnd, wmAppPlace, 0, 0)
}

func wndProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	hooksMu.Lock()
	h := hooks[hwnd]
	hooksMu.Unlock()
	if h == nil { // cannot happen: the hook is registered before subclassing
		return 0
	}
	switch msg {
	case wmSetFocus, wmKeyDown, wmSysKeyDown, wmPointerDown, wmPointerUpdate, wmPointerWheel:
		releaseStaleMods(hwnd, msg) // then on to the window
	case wmAppInit:
		h.capture()
		return 0
	case wmAppPlace:
		h.mu.Lock()
		p := h.pending
		h.pending = nil
		h.mu.Unlock()
		if p != nil {
			h.apply(*p)
		}
		return 0
	case wmAppActivate:
		if r, _, _ := procIsIconic.Call(hwnd); r != 0 {
			procShowWindow.Call(hwnd, swRestore)
		}
		activateStep(hwnd, wparam, lparam)
		return 0
	case wmAppOwner:
		procSetWindowLongPtr.Call(hwnd, gwlpHwndParent, wparam)
		return 0
	case wmAppTitle:
		h.mu.Lock()
		t := h.title
		h.title = nil
		h.mu.Unlock()
		if t != nil {
			if p, err := syscall.UTF16PtrFromString(*t); err == nil {
				procSetWindowText.Call(hwnd, uintptr(unsafe.Pointer(p)))
			}
		}
		return 0
	case wmAppCaption:
		h.applyCaption()
		return 0
	case wmNCActivate:
		h.activated(wparam != 0) // then on to the window
	case wmAppRun:
		h.mu.Lock()
		fs := h.run
		h.run = nil
		h.mu.Unlock()
		for _, f := range fs {
			f()
		}
		return 0
	case wmWindowPosChanged:
		h.capture()
	case wmDeviceChange:
		if f := h.device.Load(); f != nil && (wparam == dbtDeviceArrival || wparam == dbtRemoveComplete) {
			(*f)()
		}
	case wmEndSession:
		if f := h.endSession.Load(); f != nil && wparam != 0 {
			(*f)() // the process ends when this returns
		}
	case wmClose:
		if h.deferClose() {
			return 0
		}
		h.closing()
	case wmAppCloseWait:
		h.closeWait(wparam, lparam)
		return 0
	case wmDestroy:
		h.destroyed()
	case wmNCDestroy:
		hooksMu.Lock()
		delete(hooks, hwnd)
		hooksMu.Unlock()
		procSetWindowLongPtr.Call(hwnd, gwlpWndProc, h.old)
	}
	r, _, _ := procCallWindowProc.Call(h.old, hwnd, msg, wparam, lparam)
	return r
}

// capture reads the placement on the window thread.
func (h *Hook) capture() {
	wp := windowPlacement{length: uint32(unsafe.Sizeof(windowPlacement{}))}
	if r, _, _ := procGetWindowPlacement.Call(h.hwnd, uintptr(unsafe.Pointer(&wp))); r == 0 {
		return
	}
	p := Placement{
		X:      int(wp.normalPos.Left),
		Y:      int(wp.normalPos.Top),
		Width:  int(wp.normalPos.Right - wp.normalPos.Left),
		Height: int(wp.normalPos.Bottom - wp.normalPos.Top),
	}
	switch wp.showCmd {
	case swShowMaximized:
		p.Maximized = true
	case swShowMinimized, swMinimize, swShowMinNoActive:
		p.Maximized = wp.flags&wpfRestoreToMaxed != 0
	}
	if old := h.cur.Load(); old != nil && *old == p {
		return
	}
	h.cur.Store(&p)
	if h.onChange != nil {
		h.onChange()
	}
}

func (h *Hook) apply(p Placement) {
	if p.Width <= 0 || p.Height <= 0 {
		return
	}
	wp := windowPlacement{
		length:  uint32(unsafe.Sizeof(windowPlacement{})),
		showCmd: swShowNormal,
		normalPos: rect{
			Left: int32(p.X), Top: int32(p.Y),
			Right: int32(p.X + p.Width), Bottom: int32(p.Y + p.Height),
		},
	}
	if p.Maximized {
		wp.showCmd = swShowMaximized
	}
	if p.Minimized {
		wp.showCmd = swShowMinNoActive
		if p.Maximized {
			wp.flags = wpfRestoreToMaxed
		}
	}
	procSetWindowPlacement.Call(h.hwnd, uintptr(unsafe.Pointer(&wp)))
}

// closing notes, on the window thread, whether the window is the foreground
// when it is asked to close (ClosedInFront): DestroyWindow hides it first,
// which deactivates it, so at WM_DESTROY the foreground is gone already
// (0 in the log of H1-Fix).
func (h *Hook) closing() {
	fg := foreground()
	h.inFront.Store(fg == h.hwnd)
	h.logFocus("closing", fg)
}

// destroyed logs the foreground while the window is destroyed.
func (h *Hook) destroyed() {
	fg := foreground()
	if fg == h.hwnd { // destroyed without WM_CLOSE
		h.inFront.Store(true)
	}
	h.logFocus("destroyed", fg)
}

func (h *Hook) logFocus(what string, fg uintptr) {
	if dlog.Enabled(dlog.Debug) {
		const gwOwner = 4
		owner, _, _ := procGetWindow.Call(h.hwnd, gwOwner)
		dlog.Debugf("window %#x %s: foreground %#x, owner %#x", h.hwnd, what, fg, owner)
	}
}

// ClosedInFront reports whether the window was the foreground window when
// it was closed (or destroyed without closing). Normally deferClose brought
// the owner to the front first; true means that did not work, and the
// focus went to another program: the owner has to take it back.
func (h *Hook) ClosedInFront() bool { return h.inFront.Load() }

// Steps of a close in two steps (deferClose).
const (
	closeAtOnce = iota
	closeWaiting
	closeNow
)

// Waiting for the owner to come to the front before closing.
var (
	closeWaitEvery = 20 * time.Millisecond
	closeWaitTries = 25 // then it closes anyway (ClosedInFront)
)

// deferClose holds back WM_CLOSE of a window in front that has an owner,
// and brings the owner to the front first. Destroying the window hides it
// before, which deactivates it, and Windows then activates another
// program, not the owner (H1-Fix): the owner flickered when it took the
// focus back. Once the owner is in front (closeWait), the window closes
// without the focus. It reports whether WM_CLOSE was held back.
func (h *Hook) deferClose() bool {
	switch h.closeStep {
	case closeWaiting:
		return true // a second click meanwhile
	case closeNow:
		return false
	}
	if foreground() != h.hwnd {
		return false
	}
	const gwOwner = 4
	owner, _, _ := procGetWindow.Call(h.hwnd, gwOwner)
	if owner == 0 {
		return false
	}
	h.closeStep = closeWaiting
	postActivate(owner, uintptr(activateGen.Add(1)), 0) // as Hook.Activate of the owner
	procPostMessage.Call(h.hwnd, wmAppCloseWait, owner, 0)
	return true
}

// closeWait is attempt (0 first) of waiting for owner to be in front; then
// (or after closeWaitTries) the window closes.
func (h *Hook) closeWait(owner, attempt uintptr) {
	if foreground() != owner && int(attempt) < closeWaitTries {
		afterFunc(closeWaitEvery, func() { procPostMessage.Call(h.hwnd, wmAppCloseWait, owner, attempt+1) })
		return
	}
	dlog.Debugf("window %#x: closing after %d waits for its owner %#x", h.hwnd, attempt, owner)
	h.closeStep = closeNow
	procPostMessage.Call(h.hwnd, wmClose, 0, 0)
}
