package platform

import (
	"context"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/waringer/DuxNav/internal/platform/com"

	"golang.org/x/sys/windows"
)

var (
	procSHChangeNotifyRegister     = shell32.NewProc("SHChangeNotifyRegister")
	procSHChangeNotifyDeregister   = shell32.NewProc("SHChangeNotifyDeregister")
	procSHChangeNotificationLock   = shell32.NewProc("SHChangeNotification_Lock")
	procSHChangeNotificationUnlock = shell32.NewProc("SHChangeNotification_Unlock")
	procSHChangeNotify             = shell32.NewProc("SHChangeNotify")
	procSHUpdateRecycleBinIcon     = shell32.NewProc("SHUpdateRecycleBinIcon")
	procRegisterClassExW           = user32.NewProc("RegisterClassExW")
	procCreateWindowExW            = user32.NewProc("CreateWindowExW")
	procDestroyWindow              = user32.NewProc("DestroyWindow")
	procDefWindowProcW             = user32.NewProc("DefWindowProcW")
	procGetMessageW                = user32.NewProc("GetMessageW")
	procTranslateMessage           = user32.NewProc("TranslateMessage")
	procDispatchMessageW           = user32.NewProc("DispatchMessageW")
	procPostMessageW               = user32.NewProc("PostMessageW")
	binWatchClassOnce              sync.Once
	binWatchClass                  *uint16
	binWatchClassErr               error
	binWatchers                    sync.Map // window → func(), what to call on a notification
)

const (
	recycleBinPath = "::{645FF040-5081-101B-9F08-00AA002F954E}"

	shcnrfInterruptLevel     = 0x0001
	shcnrfShellLevel         = 0x0002
	shcnrfRecursiveInterrupt = 0x1000
	shcnrfNewDelivery        = 0x8000
	shcneAllEvents           = 0x7FFFFFFF
	shcneUpdateDir           = 0x00001000
	shcnfIDList              = 0x0000

	hwndMessage = ^uintptr(2) // HWND_MESSAGE (-3)
	wmApp       = 0x8000
	wmBinNotify = wmApp + 1 // a shell notification for the recycle bin
	wmBinStop   = wmApp + 2 // end the watcher's loop
)

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wparam  uintptr
	lparam  uintptr
	time    uint32
	pt      [2]int32
	private uint32
}

type changeNotifyEntry struct {
	pidl      unsafe.Pointer
	recursive int32
}

// binWndProc handles the messages of the watchers' windows: a shell
// notification calls the window's function, the rest goes the default way.
func binWndProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	if msg == wmBinNotify {
		// New delivery: the notification has to be locked and unlocked,
		// else the shell keeps its memory. What changed does not matter,
		// the bin is read anew anyway.
		var pidls unsafe.Pointer
		var event int32
		lock, _, _ := procSHChangeNotificationLock.Call(wparam, lparam,
			uintptr(unsafe.Pointer(&pidls)), uintptr(unsafe.Pointer(&event)))
		if lock != 0 {
			procSHChangeNotificationUnlock.Call(lock)
		}
		if f, ok := binWatchers.Load(hwnd); ok {
			f.(func())()
		}
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wparam, lparam)
	return r
}

// registerBinWatchClass registers the window class of the watchers once:
// a callback made by syscall.NewCallback is never freed.
func registerBinWatchClass() (*uint16, error) {
	binWatchClassOnce.Do(func() {
		var inst windows.Handle
		if err := windows.GetModuleHandleEx(0, nil, &inst); err != nil {
			binWatchClassErr = err
			return
		}
		name, _ := syscall.UTF16PtrFromString("DuxNavRecycleBinWatch")
		wc := wndClassEx{
			wndProc:   syscall.NewCallback(binWndProc),
			instance:  uintptr(inst),
			className: name,
		}
		wc.size = uint32(unsafe.Sizeof(wc))
		if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			binWatchClassErr = err
			return
		}
		binWatchClass = name
	})
	return binWatchClass, binWatchClassErr
}

// recycleBinPIDL returns the item ID list of the recycle bin; free it with
// com.Free. COM must be set up on the calling thread.
func recycleBinPIDL() (unsafe.Pointer, error) {
	p, _ := syscall.UTF16PtrFromString(recycleBinPath)
	var pidl unsafe.Pointer
	var sfgao uint32
	hr, _, _ := procSHParseDisplayName.Call(uintptr(unsafe.Pointer(p)), 0,
		uintptr(unsafe.Pointer(&pidl)), 0, uintptr(unsafe.Pointer(&sfgao)))
	if err := com.Check("SHParseDisplayName", hr); err != nil {
		return nil, err
	}
	return pidl, nil
}

// WatchRecycleBin calls changed whenever the shell reports a change of the
// recycle bin (items added, restored, deleted, emptied), until ctx ends.
// changed runs on the watcher's own thread and must not block. The
// notifications come to a message-only window on a thread of its own; no
// other code sends it anything synchronously.
func WatchRecycleBin(ctx context.Context, changed func()) error {
	runtime.LockOSThread() // the window belongs to this thread
	defer runtime.UnlockOSThread()
	done, err := com.InitSTA()
	if err != nil {
		return err
	}
	defer done()
	class, err := registerBinWatchClass()
	if err != nil {
		return err
	}
	pidl, err := recycleBinPIDL()
	if err != nil {
		return err
	}
	defer com.Free(pidl)
	hwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(class)), 0, 0,
		0, 0, 0, 0, hwndMessage, 0, 0, 0)
	if hwnd == 0 {
		return err
	}
	defer procDestroyWindow.Call(hwnd)
	binWatchers.Store(hwnd, changed)
	defer binWatchers.Delete(hwnd)
	entry := changeNotifyEntry{pidl: pidl, recursive: 1}
	id, _, err := procSHChangeNotifyRegister.Call(hwnd,
		shcnrfInterruptLevel|shcnrfShellLevel|shcnrfRecursiveInterrupt|shcnrfNewDelivery,
		shcneAllEvents, wmBinNotify, 1, uintptr(unsafe.Pointer(&entry)))
	if id == 0 {
		return err
	}
	defer procSHChangeNotifyDeregister.Call(id)

	stop := context.AfterFunc(ctx, func() { procPostMessageW.Call(hwnd, wmBinStop, 0, 0) })
	defer stop()
	var m winMsg
	for {
		r, _, err := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		switch {
		case int32(r) < 0:
			return err
		case r == 0, m.message == wmBinStop:
			return nil
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// NotifyRecycleBinChanged tells the shell that the recycle bin changed
// behind its back (items deleted or moved without the shell): Explorer,
// the desktop icon and WatchRecycleBin read it anew. It may wait for other
// windows: not on the UI goroutine.
func NotifyRecycleBinChanged() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	done, err := com.InitSTA()
	if err != nil {
		return
	}
	defer done()
	if pidl, err := recycleBinPIDL(); err == nil {
		procSHChangeNotify.Call(shcneUpdateDir, shcnfIDList, uintptr(pidl), 0)
		com.Free(pidl)
	}
	if procSHUpdateRecycleBinIcon.Find() == nil {
		procSHUpdateRecycleBinIcon.Call()
	}
}
