//go:build windows

package win

import (
	"strings"
	"unsafe"

	"github.com/waringer/DuxNav/internal/diag/dlog"
)

// Stuck modifiers: Windows keeps the state of the keys per input queue and
// updates it with the keyboard messages a thread takes out of it. Gio reads
// the modifiers from there (GetKeyState). A modifier released while the
// focus changes between the main window and a job window (windows of two
// threads whose queues are attached by the owner relation) can stay down in
// that state: clicks then act as Ctrl+Click and typed letters as shortcuts.
// releaseStaleMods compares the state with the keys themselves.

var (
	procGetKeyState      = user32.NewProc("GetKeyState")
	procGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")
	procGetQueueStatus   = user32.NewProc("GetQueueStatus")
	procGetKeyboardState = user32.NewProc("GetKeyboardState")
	procSetKeyboardState = user32.NewProc("SetKeyboardState")
)

const (
	wmSetFocus      = 0x0007
	wmKeyDown       = 0x0100
	wmSysKeyDown    = 0x0104
	wmPointerUpdate = 0x0245
	wmPointerDown   = 0x0246
	wmPointerWheel  = 0x024E

	qsKey = 0x0001

	vkShift    = 0x10
	vkControl  = 0x11
	vkMenu     = 0x12
	vkLWin     = 0x5B
	vkRWin     = 0x5C
	vkLShift   = 0xA0
	vkRShift   = 0xA1
	vkLControl = 0xA2
	vkRControl = 0xA3
	vkLMenu    = 0xA4
	vkRMenu    = 0xA5
)

// modKeys are the modifiers: the first key tells whether one is down, all
// are released together.
var modKeys = []struct {
	name string
	vks  []uintptr
}{
	{"Ctrl", []uintptr{vkControl, vkLControl, vkRControl}},
	{"Shift", []uintptr{vkShift, vkLShift, vkRShift}},
	{"Alt", []uintptr{vkMenu, vkLMenu, vkRMenu}},
	{"LWin", []uintptr{vkLWin}},
	{"RWin", []uintptr{vkRWin}},
}

// The system calls; tests replace them.
var (
	// queueKeyDown is the key state of the thread's input queue.
	queueKeyDown = func(vk uintptr) bool { r, _, _ := procGetKeyState.Call(vk); return r&0x8000 != 0 }
	// realKeyDown is the state of the key itself.
	realKeyDown = func(vk uintptr) bool { r, _, _ := procGetAsyncKeyState.Call(vk); return r&0x8000 != 0 }
	// keysPending tells whether keyboard messages wait in the queue (the
	// high word: there now, not only new since the last call).
	keysPending = func() bool { r, _, _ := procGetQueueStatus.Call(qsKey); return (r>>16)&qsKey != 0 }
	// releaseKeys releases vks in the key state of the queue.
	releaseKeys = func(vks []uintptr) {
		var ks [256]byte
		if r, _, _ := procGetKeyboardState.Call(uintptr(unsafe.Pointer(&ks))); r == 0 {
			return
		}
		for _, vk := range vks {
			ks[vk] &^= 0x80
		}
		procSetKeyboardState.Call(uintptr(unsafe.Pointer(&ks)))
	}
)

// releaseStaleMods releases the modifiers that are down in the key state of
// the window thread although the keys are up. It runs on the window thread,
// before message msg is handled.
//
// While keyboard messages wait, the state is merely behind: with a fast
// Ctrl+V the release of Ctrl is queued already when the V is handled, which
// has to count as Ctrl+V. A window in the background gets no keyboard
// messages, and Windows may not tell it the state of the keys.
func releaseStaleMods(hwnd, msg uintptr) {
	var names []string
	var vks []uintptr
	for _, m := range modKeys {
		if queueKeyDown(m.vks[0]) && !realKeyDown(m.vks[0]) {
			names = append(names, m.name)
			vks = append(vks, m.vks...)
		}
	}
	if len(vks) == 0 || keysPending() || foreground() != hwnd {
		return
	}
	releaseKeys(vks)
	dlog.Printf("window %#x: released stuck %s (message %#x)", hwnd, strings.Join(names, "+"), msg)
}
