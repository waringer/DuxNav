//go:build windows

package dnd

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"github.com/waringer/DuxNav/internal/platform/com"
)

var (
	procCreateWindowEx = user32.NewProc("CreateWindowExW")
	procDestroyWindow  = user32.NewProc("DestroyWindow")
	procGetProp        = user32.NewProc("GetPropW")

	procGetCurrentThreadID = kernel32.NewProc("GetCurrentThreadId")
)

const (
	wsPopup            = 0x80000000
	dragdropEAlreadyOK = 0x80040101 // DRAGDROP_E_ALREADYREGISTERED
)

// TestRegisterForeignWindow registers a window that belongs to another
// thread, as DuxNav does with Gio's window: Register runs on a thread of
// its own, the window thread never calls into OLE. A real drop needs the
// mouse; this only checks that the registration takes hold of that window.
func TestRegisterForeignWindow(t *testing.T) {
	hwndc := make(chan uintptr)
	stop := make(chan struct{})
	done := make(chan struct{})
	var winThread uintptr
	go func() { // the window's thread: creates it, never pumps or touches OLE
		defer close(done)
		runtime.LockOSThread()
		winThread, _, _ = procGetCurrentThreadID.Call()
		class, _ := syscall.UTF16PtrFromString("STATIC")
		h, _, _ := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), 0, wsPopup, 0, 0, 0, 0, 0, 0, 0, 0)
		hwndc <- h
		<-stop
		if h != 0 {
			procDestroyWindow.Call(h) // only its own thread may
		}
	}()
	hwnd := <-hwndc
	defer func() { close(stop); <-done }()
	if hwnd == 0 {
		t.Fatal("CreateWindowEx failed")
	}

	if err := Register(hwnd, &fakeTarget{over: Move}); err != nil {
		t.Fatal(err)
	}

	// OLE keeps the target in a property of the window.
	prop, _ := syscall.UTF16PtrFromString("OleDropTargetInterface")
	if p, _, _ := procGetProp.Call(hwnd, uintptr(unsafe.Pointer(prop))); p == 0 {
		t.Error("window has no OleDropTargetInterface property")
	}

	// Registering again, from any other OLE thread, must be refused.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	uninit, err := com.InitOLE()
	if err != nil {
		t.Fatal(err)
	}
	defer uninit()
	if me, _, _ := procGetCurrentThreadID.Call(); me == winThread {
		t.Fatal("test runs on the window's thread")
	}
	d := newTarget(hwnd, &fakeTarget{})
	defer func() {
		targetsMu.Lock()
		delete(targets, d.ptr())
		targetsMu.Unlock()
	}()
	if hr := callProc(procRegisterDragDrop, hwnd, d.ptr()); hr != dragdropEAlreadyOK {
		t.Errorf("second RegisterDragDrop: %#x, want DRAGDROP_E_ALREADYREGISTERED", hr)
	}
}
