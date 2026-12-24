//go:build windows

package dnd

import (
	"errors"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/platform/com"
)

var (
	procPostMessage               = user32.NewProc("PostMessageW")
	procDoDragDrop                = ole32.NewProc("DoDragDrop")
	procPeekMessage               = user32.NewProc("PeekMessageW")
	procPostThreadMessage         = user32.NewProc("PostThreadMessageW")
	procGetCurrentThreadId        = kernel32.NewProc("GetCurrentThreadId")
	procOleUninitialize           = ole32.NewProc("OleUninitialize")
	procAttachThreadInput         = user32.NewProc("AttachThreadInput")
	procGetWindowThreadProcessId  = user32.NewProc("GetWindowThreadProcessId")
	procGetCursorPos              = user32.NewProc("GetCursorPos")
	procMsgWaitForMultipleObjects = user32.NewProc("MsgWaitForMultipleObjects")
	procTranslateMessage          = user32.NewProc("TranslateMessage")
	procDispatchMessage           = user32.NewProc("DispatchMessageW")

	iidIDataObjectAsyncCapability = com.GUID{Data1: 0x3D8B0590, Data2: 0xF691, Data3: 0x11D2, Data4: [8]byte{0x8E, 0xA9, 0x00, 0x60, 0x97, 0xDF, 0x5B, 0xD4}}

	iidIDataObject        = com.GUID{Data1: 0x0000010e, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIDragSourceHelper2 = com.GUID{Data1: 0x83E07D0D, Data2: 0x0C5F, Data3: 0x4163, Data4: [8]byte{0xBF, 0x1A, 0x60, 0xB2, 0x74, 0x05, 0x1E, 0x40}}
	iidIDragSourceHelper  = com.GUID{Data1: 0xDE5BF786, Data2: 0x477A, Data3: 0x11D2, Data4: [8]byte{0x83, 0x9D, 0x00, 0xC0, 0x4F, 0xD9, 0x18, 0xD0}}
)

const (
	wmCancelMode = 0x001F
	wmMouseMove  = 0x0200
	wmMouseFirst = 0x0200
	wmMouseLast  = 0x020E
	pmRemove     = 0x0001
	qsAllInput   = 0x04FF

	dshAllowDropDescriptionText = 0x0001

	dragdropSDrop   = 0x00040100
	dragdropSCancel = 0x00040101
)

// DragFiles drags paths (all in one folder) out of the window hwnd, as
// Explorer does: the target copies, moves or links them; DuxNav deletes
// nothing itself. The drop source is our own (see dropSource). allowed
// are the effects the targets may choose (Link only for a drive); right
// tells that the right mouse button started it.
//
// The drag runs modally on a thread of its own, so that the window thread
// (Gio's event loop) goes on drawing, the drop frame over our own targets
// included. DragFiles blocks until the drag ended; it must not be called
// on the window thread or from the UI goroutine, which the drag thread
// waits for (the drag image, our own drop target). A second drag while one
// runs does nothing.
//
// Letting go of the button (or Esc) before the shell's data object is there
// ends the drag without a drop: it must not land wherever the pointer is by
// then. If that took dragPatience or too many data objects are still
// waited for, the error is ErrNotResponding.
func DragFiles(hwnd uintptr, paths []string, allowed Effect, right bool) (Effect, error) {
	return dragFiles(hwnd, paths, allowed, right, false)
}

// DragFilesOwn is DragFiles with the left button for paths that only our
// own window may take (items of the recycle bin): let go over another
// window, the drag is cancelled, so no other program gets them.
func DragFilesOwn(hwnd uintptr, paths []string, allowed Effect) (Effect, error) {
	return dragFiles(hwnd, paths, allowed, false, true)
}

func dragFiles(hwnd uintptr, paths []string, allowed Effect, right, own bool) (Effect, error) {
	if len(paths) == 0 || allowed == None || !dragBusy.CompareAndSwap(false, true) {
		return None, nil
	}
	defer dragBusy.Store(false)
	if dragsGivenUp.Load() >= maxDragsGivenUp {
		return None, ErrNotResponding
	}
	dragging.own.Store(own)
	defer dragging.own.Store(false)
	type result struct {
		e   Effect
		err error
	}
	done := make(chan result, 1)
	var state atomic.Int32
	begin := func() bool {
		if state.CompareAndSwap(dragPreparing, dragBegun) {
			return true
		}
		dragsGivenUp.Add(-1)
		return false
	}
	go func() {
		// The thread ends with the goroutine (no UnlockOSThread): OLE's
		// state on it goes with it.
		runtime.LockOSThread()
		reported := false
		report := func(e Effect, err error) {
			if !reported {
				reported = true
				done <- result{e, err}
			}
		}
		report(prepareOnThread(hwnd, paths, allowed, right, begin, report))
	}()
	start := time.Now()
	dump := time.After(5 * time.Second)
	poll := time.NewTicker(dragPoll)
	defer poll.Stop()
	for {
		select {
		case r := <-done:
			return r.e, r.err
		case <-poll.C:
			if state.Load() == dragBegun {
				poll.Stop()
				continue
			}
			end := continueDrag(false, right)
			if end == 0 || !state.CompareAndSwap(dragPreparing, dragGivenUp) {
				continue
			}
			dragsGivenUp.Add(1)
			diag("drag given up after %v", time.Since(start))
			if end == dragdropSCancel {
				cancelPointer(hwnd) // Gio has the button down still
			}
			if time.Since(start) >= dragPatience {
				return None, ErrNotResponding
			}
			return None, nil
		case <-dump:
			if dlog.Enabled(dlog.Debug) { // a drag is either short or moves: dump where it waits
				buf := make([]byte, 1<<20)
				diag("drag still running after 5s; goroutines:\n%s", buf[:runtime.Stack(buf, true)])
			}
		}
	}
}

// A drag is prepared (the data object) until either its thread begins it or
// DragFiles gives it up, whichever comes first; then it never begins.
const (
	dragPreparing = iota
	dragBegun
	dragGivenUp
)

const (
	dragPoll        = 15 * time.Millisecond // of the button while preparing
	maxDragsGivenUp = 4
)

// dragPatience is how long preparing a drag takes at most before its end is
// reported as ErrNotResponding (tests shorten it).
var dragPatience = 2 * time.Second

var (
	dragBusy     atomic.Bool
	dragsGivenUp atomic.Int32 // threads still waiting for the data object
)

// Steps of a drag; tests replace them.
var (
	dragData = dataObject
	runDrag  = dragOnThread
)

// prepareOnThread gets the data object on the current (locked) thread and
// runs the drag unless begin tells that it was given up.
func prepareOnThread(hwnd uintptr, paths []string, allowed Effect, right bool, begin func() bool, report func(Effect, error)) (Effect, error) {
	err := com.Check("OleInitialize", callProc(procOleInitialize, 0))
	var data unsafe.Pointer
	if err == nil {
		defer procOleUninitialize.Call()
		var free func()
		if data, free, err = dragData(hwnd, paths); err == nil {
			defer free()
		}
	}
	if !begin() || err != nil {
		return None, err
	}
	return runDrag(hwnd, data, allowed, right, report)
}

// dragOnThread runs the drag of data on the current (locked) thread. It
// reports the result as soon as the drag ended, then keeps the thread's
// apartment serving the data object while a target works asynchronously
// (waitAsync), and returns the result again.
func dragOnThread(hwnd uintptr, data unsafe.Pointer, allowed Effect, right bool, report func(Effect, error)) (Effect, error) {
	// The button press belongs to the window thread's input queue: without
	// sharing it, OLE on this thread gets no capture and no mouse messages
	// and waits forever in DoDragDrop (seen in the log's stack dump). The
	// movement still needs requeuePointer (see there).
	tid, _, _ := procGetCurrentThreadId.Call()
	wtid, _, _ := procGetWindowThreadProcessId.Call(hwnd, 0)
	if ok, _, _ := procAttachThreadInput.Call(tid, wtid, 1); ok == 0 {
		return None, errors.New("AttachThreadInput failed")
	}
	dragging.hwnd.Store(hwnd)
	dragging.right.Store(right)
	dragging.active.Store(true)
	if dlog.Enabled(dlog.Debug) {
		diag("drag start right=%v allowed=%d %s", right, allowed, windowInfo(hwnd))
	}
	if right {
		holdRightKeyState(true)
		primeRightDrag(hwnd)
	}
	src := newSource(right)
	diag("drag image")
	dragImage(hwnd, data)
	diag("DoDragDrop")
	dragDataObj.Store((*byte)(data))
	requeued.Store(0)
	hr, effect := dragIfHeld(data, src, allowed, right)
	dragDataObj.Store(nil)
	if right {
		holdRightKeyState(false)
	}
	dragging.active.Store(false)
	dragging.right.Store(false)
	procAttachThreadInput.Call(tid, wtid, 0)
	diag("drag end hr=%#x effect=%d pointer=%d", hr, effect, requeued.Load())
	cancelPointer(hwnd)
	var e Effect
	switch uint32(hr) {
	case 0, dragdropSDrop:
		e = Effect(effect)
	case dragdropSCancel:
	default:
		return None, com.Check("DoDragDrop", hr)
	}
	report(e, nil)
	if e != None {
		waitAsync(data)
	}
	return e, nil
}

// dragIfHeld runs OLE's drag if the button is still down: OLE would drop at
// once otherwise, wherever the pointer is after a slow preparation.
func dragIfHeld(data unsafe.Pointer, src uintptr, allowed Effect, right bool) (hr uintptr, effect uint32) {
	if continueDrag(false, right) != 0 {
		return dragdropSCancel, 0
	}
	return doDragDrop(data, src, allowed)
}

// doDragDrop is OLE's drag loop; tests replace it.
var doDragDrop = func(data unsafe.Pointer, src uintptr, allowed Effect) (hr uintptr, effect uint32) {
	hr = callProc(procDoDragDrop, uintptr(data), src, uintptr(allowed), uintptr(unsafe.Pointer(&effect)))
	return hr, effect
}

// waitAsync serves the data object while a target that dropped works with
// it asynchronously (IDataObjectAsyncCapability: the target calls
// StartOperation in Drop and reads the data later, from another process
// through this thread's apartment). Directory Opus needs the grace
// time: it starts no asynchronous operation (log) but still calls into the
// data object shortly after Drop returned; when the drag thread ended right
// away, its copies did nothing. The
// thread pumps messages a short while in any case (a target may start
// late) and as long as the operation runs, at most an hour.
func waitAsync(data unsafe.Pointer) {
	aop := com.QueryInterface(data, &iidIDataObjectAsyncCapability)
	if aop != nil {
		defer com.Release(aop)
	}
	const grace = 2 * time.Second
	start := time.Now()
	seen := false
	for {
		in := int32(0)
		if aop != nil {
			com.Call(aop, 6, uintptr(unsafe.Pointer(&in))) // InOperation
		}
		seen = seen || in != 0
		el := time.Since(start)
		if in == 0 && el >= grace {
			break
		}
		if el >= time.Hour {
			dlog.Errorf("dnd: drop target did not end its asynchronous operation within %v; gave up", time.Hour)
			break
		}
		pumpMessages(100 * time.Millisecond)
	}
	diag("async wait ended after %v: capability %v, operation seen %v", time.Since(start).Round(time.Millisecond), aop != nil, seen)
}

// pumpMessages waits up to d for messages of the thread and dispatches
// them (COM calls into this apartment arrive as messages).
func pumpMessages(d time.Duration) {
	procMsgWaitForMultipleObjects.Call(0, 0, 0, uintptr(d/time.Millisecond), qsAllInput)
	var msg [48]byte // MSG
	for {
		ok, _, _ := procPeekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, pmRemove)
		if ok == 0 {
			return
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

// dragImage puts the drag image into data: IDragSourceHelper asks the
// window for one (DI_GETDRAGIMAGE) and falls back to the shell's image of
// the items. IDragSourceHelper2 lets targets add their drop description
// ("+ Copy"), as with drags from Explorer.
func dragImage(hwnd uintptr, data unsafe.Pointer) {
	helper, err := com.CreateInstance(&clsidDragDropHelper, &iidIDragSourceHelper2)
	if err == nil {
		// IDragSourceHelper2::SetFlags(DSH_ALLOWDROPDESCRIPTIONTEXT)
		if hr := com.Call(helper, 5, dshAllowDropDescriptionText); hr != 0 {
			diag("drag image flags hr=%#x", hr)
		}
	} else if helper, err = com.CreateInstance(&clsidDragDropHelper, &iidIDragSourceHelper); err != nil {
		diag("drag image: %v", err)
		return
	}
	defer com.Release(helper)
	var p point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	// IDragSourceHelper::InitializeFromWindow(hwnd, ppt, pDataObject)
	if hr := com.Call(helper, 4, hwnd, uintptr(unsafe.Pointer(&p)), uintptr(data)); hr != 0 {
		diag("drag image hr=%#x", hr)
	}
}

// dragDataObj is the data object of the running drag, for the drop
// source's feedback.
var dragDataObj atomic.Pointer[byte]

// primeRightDrag makes OLE report the right button to the first target of
// a right drag. OLE takes the starting key state from a pending mouse
// message of the drag thread. On the window thread under
// EnableMouseInPointer that was a pointer message, whose wParam holds the
// pointer ID (1 for the mouse) and so reads as MK_LBUTTON: a target under
// the cursor at the start (after a quick move the cursor may be over the
// drop target already) took a right drag for a left one, with no menu.
// Shown by the drag and drop trace (log level Debug): a queued mouse move
// with MK_RBUTTON first makes the first state MK_RBUTTON. On the drag
// thread it is a thread message, as the thread has no window yet.
func primeRightDrag(hwnd uintptr) {
	var msg [48]byte // MSG
	n := 0
	for n < 1000 { // nothing should be there; PeekMessage also makes the queue
		ok, _, _ := procPeekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, wmMouseFirst, wmMouseLast, pmRemove)
		if ok == 0 {
			break
		}
		n++
	}
	var p point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&p)))
	tid, _, _ := procGetCurrentThreadId.Call()
	ok, _, _ := procPostThreadMessage.Call(tid, wmMouseMove, mkRButton, uintptr(uint32(uint16(p.X))|uint32(uint16(p.Y))<<16))
	diag("prime: removed %d messages, posted WM_MOUSEMOVE with MK_RBUTTON: %v", n, ok != 0)
}

// cancelPointer ends the press that started the drag in Gio: the release
// went to OLE. Gio reads pointer messages only (EnableMouseInPointer), so a
// posted button-up would be ignored; WM_CANCELMODE becomes pointer.Cancel.
func cancelPointer(hwnd uintptr) {
	procPostMessage.Call(hwnd, wmCancelMode, 0, 0)
}

// dataObject is the shell's data object for paths: what Explorer drags
// itself, also for items of several folders (search results) and for items
// the user may not read. free releases it.
func dataObject(hwnd uintptr, paths []string) (unsafe.Pointer, func(), error) {
	data, err := com.DragObjectOf(hwnd, paths, &iidIDataObject)
	if err != nil {
		return nil, nil, err
	}
	return data, func() { com.Release(data) }, nil
}
