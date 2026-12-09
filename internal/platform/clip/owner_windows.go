package clip

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	procCreateWindowEx   = user32.NewProc("CreateWindowExW")
	procGetMessage       = user32.NewProc("GetMessageW")
	procDispatchMessage  = user32.NewProc("DispatchMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")

	ownerOnce sync.Once
	ownerWnd  uintptr
)

const hwndMessage = ^uintptr(2) // HWND_MESSAGE (-3)

// owner returns the window that owns what we put on the clipboard.
//
// Emptying the clipboard sends WM_DESTROYCLIPBOARD to the previous owner
// and waits for it. A Gio window does not process messages while the
// program draws a frame, which is exactly when a key or menu command writes
// the clipboard; Windows then waits for a timeout of several seconds. So
// the owner is a message-only window on a thread of its own that always
// processes its messages. It lives as long as the process.
func owner() uintptr {
	ownerOnce.Do(func() {
		ready := make(chan uintptr)
		go func() {
			runtime.LockOSThread() // the window belongs to this thread
			class, _ := syscall.UTF16PtrFromString("STATIC")
			h, _, _ := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), 0, 0,
				0, 0, 0, 0, hwndMessage, 0, 0, 0)
			ready <- h
			if h == 0 {
				return
			}
			var m struct {
				hwnd    uintptr
				message uint32
				wparam  uintptr
				lparam  uintptr
				time    uint32
				pt      [2]int32
				private uint32
			}
			for {
				if r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
					return
				}
				procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
				procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
			}
		}()
		ownerWnd = <-ready
	})
	return ownerWnd
}
