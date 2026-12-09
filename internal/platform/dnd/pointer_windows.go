//go:build windows

package dnd

import (
	"sync/atomic"
	"unsafe"
)

// Under Gio's EnableMouseInPointer the mouse reaches the drag thread as
// pointer messages. OLE's drag loop takes them off the queue but only
// dispatches them: it reads movement from mouse messages (WM_MOUSEFIRST to
// WM_MOUSELAST) alone. On the window thread Windows turns the dispatched
// pointer messages into mouse messages; on our drag thread, attached to the
// window thread's input (AttachThreadInput), it never does, so the drag
// found no new target once it had left our window and the targets' drag
// image was gone (seen after Notepad++ or PowerShell ISE; traced with
// WinDbg in poc/ddpoc, see its RESULTS.md). requeuePointer, called from
// QueryContinueDrag, does what Windows does on the window thread.

const (
	wmPointerUpdate = 0x0245
	wmPointerFirst  = 0x0245 // the range OLE's loop takes, WM_POINTERUPDATE..
	wmPointerLast   = 0x0257
	pmNoRemove      = 0x0000
	pmNoYield       = 0x0002
	mkLButton       = 0x01
	vkShift         = 0x10
	vkControl       = 0x11

	// maxRequeue bounds the messages one call moves: QueryContinueDrag
	// must return to OLE's loop.
	maxRequeue = 256
)

// winMsg is MSG.
type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

var (
	// getCapture is GetCapture; tests replace it.
	getCapture = func() uintptr {
		h, _, _ := procGetCapture.Call()
		return h
	}
	// currentMouseKeys is the MK_* state of the buttons and Shift/Ctrl
	// right now; tests replace it.
	currentMouseKeys = func() uintptr {
		return mouseKeys(buttonDown(false), buttonDown(true), asyncDown(vkShift), asyncDown(vkControl))
	}
	// peekMessage, postMessage and screenToClient are the Win32 calls of
	// requeuePointer; tests replace them, as pointer messages cannot be
	// posted (PostMessage refuses them).
	peekMessage = func(m *winMsg, min, max, flags uint32) bool {
		ok, _, _ := procPeekMessage.Call(uintptr(unsafe.Pointer(m)), 0, uintptr(min), uintptr(max), uintptr(flags))
		return ok != 0
	}
	postMessage = func(hwnd uintptr, msg uint32, wp, lp uintptr) {
		procPostMessage.Call(hwnd, uintptr(msg), wp, lp)
	}
	screenToClient = func(hwnd uintptr, p *point) {
		procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(p)))
	}
	// requeued counts the pointer messages requeuePointer took during the
	// running drag (diag).
	requeued atomic.Int64
)

func asyncDown(vk uintptr) bool {
	r, _, _ := procGetAsyncKeyState.Call(vk)
	return r&0x8000 != 0
}

// mouseKeys is the wParam of a mouse message for the given state.
func mouseKeys(left, right, shift, ctrl bool) uintptr {
	var k uintptr
	if left {
		k |= mkLButton
	}
	if right {
		k |= mkRButton
	}
	if shift {
		k |= mkShift
	}
	if ctrl {
		k |= mkControl
	}
	return k
}

// pointLParam packs a client point as a mouse message's lParam.
func pointLParam(p point) uintptr {
	return uintptr(uint32(uint16(int16(p.X))) | uint32(uint16(int16(p.Y)))<<16)
}

// lParamPoint unpacks the screen point of a pointer message.
func lParamPoint(lp uintptr) point {
	return point{X: int32(int16(uint16(lp))), Y: int32(int16(uint16(lp >> 16)))}
}

// requeuePointer takes the pointer messages waiting on the drag thread and
// posts a WM_MOUSEMOVE for each WM_POINTERUPDATE to OLE's capture window,
// where OLE's drag loop picks it up. The other pointer messages are only
// taken: OLE would just dispatch them; letting go and Esc come from
// continueDrag. It returns the number of pointer messages taken.
//
// The first look at the mouse range (without removing) is needed: in the
// PoC the pointer range alone found nothing, the pending pointer message
// shows only after it.
func requeuePointer() int {
	var m winMsg
	peekMessage(&m, wmMouseFirst, wmMouseLast, pmNoRemove|pmNoYield)
	n := 0
	for n < maxRequeue {
		if !peekMessage(&m, wmPointerFirst, wmPointerLast, pmRemove|pmNoYield) {
			break
		}
		n++
		if m.message != wmPointerUpdate {
			continue
		}
		to := getCapture()
		if to == 0 {
			to = m.hwnd
		}
		if to == 0 {
			continue
		}
		p := lParamPoint(m.lParam)
		screenToClient(to, &p)
		postMessage(to, wmMouseMove, currentMouseKeys(), pointLParam(p))
	}
	requeued.Add(int64(n))
	return n
}
