//go:build windows

package dnd

import (
	"fmt"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/platform/com"
)

// Gio turns on EnableMouseInPointer. In that mode the key state OLE hands
// the drop source and the targets during our drags lacks the right mouse
// button: OLE reads it from the thread's key state, which pointer messages
// do not update for that button. The shell's default drop source dropped
// at once, and targets took a right drag for a left one. dropSource asks
// the mouse itself; holdRightKeyState puts the button into the key state
// for the targets, primeRightDrag into the first one (see there).

var (
	procGetAsyncKeyState    = user32.NewProc("GetAsyncKeyState")
	procGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	procGetKeyState         = user32.NewProc("GetKeyState")
	procGetAncestor         = user32.NewProc("GetAncestor")
	procGetClassName        = user32.NewProc("GetClassNameW")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procGetActiveWindow     = user32.NewProc("GetActiveWindow")
	procGetCapture          = user32.NewProc("GetCapture")
	procWindowFromPoint     = user32.NewProc("WindowFromPoint")
	procGetKeyboardState    = user32.NewProc("GetKeyboardState")
	procSetKeyboardState    = user32.NewProc("SetKeyboardState")
	procLoadCursor          = user32.NewProc("LoadCursorW")
	procSetCursor           = user32.NewProc("SetCursor")

	iidIDropSource = com.GUID{Data1: 0x00000121, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

const (
	vkLButton                  = 0x01
	vkRButton                  = 0x02
	vkEscape                   = 0x1B
	smSwapButton               = 23
	dragdropSUseDefaultCursors = 0x00040102
	ddwmSetCursor              = 0x0402 // WM_USER+2 to the drag image window
	idcArrow                   = 32512
	dropEffectScroll           = 0x80000000
)

// dragging is set while DragFiles runs (on the drag thread); our own
// target reads it on the window thread and takes the button from it.
var dragging struct {
	active, right atomic.Bool
	own           atomic.Bool    // drops only on our window (DragFilesOwn)
	hwnd          atomic.Uintptr // for diag and own
}

// Dragging reports whether a drag of this process runs: asked by a Target
// while it is called, whether the drag is our own.
func Dragging() bool { return dragging.active.Load() }

// windowInfo describes for diag who has the foreground, the capture and
// the window under the cursor, relative to our window self.
func windowInfo(self uintptr) string {
	name := func(h uintptr) string {
		switch h {
		case 0:
			return "-"
		case self:
			return "self"
		}
		root, _, _ := procGetAncestor.Call(h, 2) // GA_ROOT
		var buf [64]uint16
		procGetClassName.Call(root, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if root == self {
			return fmt.Sprintf("self/%#x", h)
		}
		return fmt.Sprintf("%#x(%s)", root, syscall.UTF16ToString(buf[:]))
	}
	var p point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	fg, _, _ := procGetForegroundWindow.Call()
	act, _, _ := procGetActiveWindow.Call()
	capt, _, _ := procGetCapture.Call()
	under, _, _ := procWindowFromPoint.Call(uintptr(uint32(p.X)) | uintptr(uint32(p.Y))<<32)
	return fmt.Sprintf("fg=%s active=%s capture=%s under=%s", name(fg), name(act), name(capt), name(under))
}

// buttonDown tells whether the logical left or right mouse button is down
// right now; tests replace it.
var buttonDown = func(right bool) bool {
	vk := uintptr(vkLButton)
	if right {
		vk = vkRButton
	}
	if swapped, _, _ := procGetSystemMetrics.Call(smSwapButton); swapped != 0 {
		vk ^= vkLButton ^ vkRButton // GetAsyncKeyState reads the physical buttons
	}
	r, _, _ := procGetAsyncKeyState.Call(vk)
	return r&0x8000 != 0
}

// escDown tells whether Esc is down right now. The drag thread gets no
// keyboard messages (the focus is on the window thread), so OLE's own Esc
// flag never comes; tests replace it.
var escDown = func() bool {
	r, _, _ := procGetAsyncKeyState.Call(vkEscape)
	return r&0x8000 != 0
}

// overSelf tells whether the window under the cursor belongs to our window
// self; tests replace it.
var overSelf = func(self uintptr) bool {
	var p point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	under, _, _ := procWindowFromPoint.Call(uintptr(uint32(p.X)) | uintptr(uint32(p.Y))<<32)
	if under == 0 {
		return false
	}
	root, _, _ := procGetAncestor.Call(under, 2) // GA_ROOT
	return root == self
}

// ownOnly turns the drop of a drag that must stay in our window (see
// DragFilesOwn) into a cancel when it is let go over another window.
func ownOnly(r uintptr, self bool) uintptr {
	if r == dragdropSDrop && !self {
		return dragdropSCancel
	}
	return r
}

// continueDrag is the drop source's answer: Esc or the other button
// cancels, letting go of the starting button drops.
func continueDrag(esc, right bool) uintptr {
	switch {
	case esc, escDown(), buttonDown(!right):
		return dragdropSCancel
	case !buttonDown(right):
		return dragdropSDrop
	}
	return 0
}

// dropSource is an IDropSource implemented in Go; there is one, since
// there is one drag at a time (see DragFiles).
type dropSource struct {
	vtbl  *[5]uintptr // must stay the first field: the COM object pointer
	right bool
}

var (
	sourceVtbl     [5]uintptr
	sourceVtblOnce sync.Once
	theSource      dropSource // global: never moves, never collected
)

func newSource(right bool) uintptr {
	sourceVtblOnce.Do(func() {
		sourceVtbl = [5]uintptr{
			syscall.NewCallback(dsQueryInterface),
			syscall.NewCallback(func(this uintptr) uintptr { return 1 }), // AddRef: static
			syscall.NewCallback(func(this uintptr) uintptr { return 1 }), // Release
			syscall.NewCallback(dsQueryContinueDrag),
			syscall.NewCallback(dsGiveFeedback),
		}
	})
	theSource = dropSource{vtbl: &sourceVtbl, right: right}
	return uintptr(unsafe.Pointer(&theSource))
}

func dsQueryInterface(this, riid, out uintptr) uintptr {
	iid := (*com.GUID)(comPtr(riid))
	if *iid != com.IIDIUnknown && *iid != iidIDropSource {
		*(*uintptr)(comPtr(out)) = 0
		return eNoInterface
	}
	*(*uintptr)(comPtr(out)) = this
	return 0
}

func dsQueryContinueDrag(this, esc, state uintptr) uintptr {
	right := (*dropSource)(comPtr(this)).right
	r := continueDrag(esc != 0, right)
	if dragging.own.Load() && r == dragdropSDrop {
		r = ownOnly(r, overSelf(dragging.hwnd.Load()))
	}
	n := 0
	if r == 0 {
		n = requeuePointer()
	}
	if right && r == 0 {
		holdRightKeyState(true) // messages OLE handled may have reset it
	}
	if dlog.Enabled(dlog.Debug) {
		diag("source state=%#x keyL=%v keyR=%v pointer=%d -> %#x %s", state, keyDown(vkLButton), keyDown(vkRButton), n, r, windowInfo(dragging.hwnd.Load()))
	}
	return r
}

// holdRightKeyState sets the right button in the thread's key state, which
// OLE reads for the key state it reports to the targets (shown by the
// trace at log level Debug); under EnableMouseInPointer it stays up otherwise.
func holdRightKeyState(down bool) {
	var ks [256]byte
	procGetKeyboardState.Call(uintptr(unsafe.Pointer(&ks)))
	if down {
		ks[vkRButton] |= 0x80
	} else {
		ks[vkRButton] &^= 0x80
	}
	procSetKeyboardState.Call(uintptr(unsafe.Pointer(&ks)))
}

// keyDown is GetKeyState: the thread's view of a key.
func keyDown(vk uintptr) bool {
	r, _, _ := procGetKeyState.Call(vk)
	return int16(r) < 0
}

// diag writes a line of the drag and drop trace to the log at level Debug.
func diag(format string, args ...any) { dlog.Tracef("dnd: "+format, args...) }

// dsGiveFeedback tells the shell's drag image the effect, as Explorer's own
// drop source does. With the shell's default drag image (a layered window,
// UsingDefaultDragImage) the image shows the effect and the targets' drop
// description itself, but only once the source sends it the effect
// (DDWM_SETCURSOR); with the default cursors alone Explorer's description
// never showed, while Opus's did (Opus updates the image as a target).
// The cursor then is the plain arrow: the image carries the effect.
// Known from TimoSoft's drag source (forum post "ListView Drag Image").
//
// Only while the image is shown (IsShowingLayered, set by the targets'
// IDropTargetHelper): over a target without the helper (PowerShell ISE)
// the image is hidden, and the plain arrow alone lost every sign of the
// effect. There the default cursors show it, as with Explorer.
func dsGiveFeedback(this, effect uintptr) uintptr {
	data := dragDataObj.Load()
	if data == nil {
		return dragdropSUseDefaultCursors
	}
	if v, ok := sourceIO.getDWORD(unsafe.Pointer(data), "UsingDefaultDragImage"); !ok || v == 0 {
		return dragdropSUseDefaultCursors
	}
	if v, ok := sourceIO.getDWORD(unsafe.Pointer(data), "IsShowingLayered"); !ok || v == 0 {
		diag("source feedback effect=%d layered=false -> default cursors", effect)
		return dragdropSUseDefaultCursors
	}
	diag("source feedback effect=%d layered=true -> image", effect)
	if w, ok := sourceIO.getDWORD(unsafe.Pointer(data), "DragWindow"); ok && w != 0 {
		procPostMessage.Call(uintptr(w), ddwmSetCursor, dragCursorID(uint32(effect)), 0)
	}
	arrow, _, _ := procLoadCursor.Call(0, idcArrow)
	procSetCursor.Call(arrow)
	return 0
}

// dragCursorID is the drag image's cursor id (DCID_*) for a DROPEFFECT.
func dragCursorID(effect uint32) uintptr {
	switch effect &^ dropEffectScroll {
	case uint32(None):
		return 1 // DCID_NO
	case uint32(Move):
		return 2 // DCID_MOVE
	case uint32(Copy):
		return 3 // DCID_COPY
	case uint32(Link):
		return 4 // DCID_LINK
	}
	return 0 // DCID_NULL
}

// sourceIO holds the drop source's data object calls (on the drag thread;
// one drag at a time).
var sourceIO = &dropTarget{io: new(callIO)}
