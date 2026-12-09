//go:build windows

package dnd

import (
	"testing"
	"unsafe"
)

func TestMouseKeysAndPoint(t *testing.T) {
	for _, c := range []struct {
		left, right, shift, ctrl bool
		want                     uintptr
	}{
		{true, false, false, false, mkLButton},
		{false, true, false, false, mkRButton},
		{true, false, true, false, mkLButton | mkShift},
		{false, true, false, true, mkRButton | mkControl},
		{false, false, false, false, 0},
	} {
		if got := mouseKeys(c.left, c.right, c.shift, c.ctrl); got != c.want {
			t.Errorf("mouseKeys(%v, %v, %v, %v) = %#x, want %#x", c.left, c.right, c.shift, c.ctrl, got, c.want)
		}
	}
	for _, p := range []point{{0, 0}, {100, 50}, {-20, 3000}, {-1, -32768}} {
		if got := lParamPoint(pointLParam(p)); got != p {
			t.Errorf("point %v round trip = %v", p, got)
		}
	}
	if got := pointLParam(point{X: -2, Y: 5}); got != 0x0005FFFE {
		t.Errorf("pointLParam(-2, 5) = %#x, want 0x5fffe", got)
	}
}

// fakeQueue stands in for the drag thread's queue under
// EnableMouseInPointer, as the PoC saw it: the pending pointer messages
// show only after a look at the mouse range. Pointer messages cannot be
// posted for a real test (PostMessage refuses them).
type fakeQueue struct {
	pending []winMsg
	shown   bool // the mouse range was looked at
	posted  []winMsg
}

func (q *fakeQueue) install(t *testing.T, capture uintptr) {
	oldPeek, oldPost, oldS2C, oldCapture, oldKeys := peekMessage, postMessage, screenToClient, getCapture, currentMouseKeys
	t.Cleanup(func() {
		peekMessage, postMessage, screenToClient, getCapture, currentMouseKeys = oldPeek, oldPost, oldS2C, oldCapture, oldKeys
	})
	peekMessage = func(m *winMsg, min, max, flags uint32) bool {
		if min == wmMouseFirst && max == wmMouseLast {
			if flags&pmRemove != 0 {
				t.Errorf("mouse range taken off the queue (flags %#x): that is OLE's", flags)
			}
			q.shown = true
			return false
		}
		if min != wmPointerFirst || max != wmPointerLast || flags&pmRemove == 0 {
			t.Errorf("unexpected PeekMessage(%#x, %#x, %#x)", min, max, flags)
			return false
		}
		if !q.shown || len(q.pending) == 0 {
			return false
		}
		*m, q.pending = q.pending[0], q.pending[1:]
		return true
	}
	postMessage = func(hwnd uintptr, msg uint32, wp, lp uintptr) {
		q.posted = append(q.posted, winMsg{hwnd: hwnd, message: msg, wParam: wp, lParam: lp})
	}
	screenToClient = func(hwnd uintptr, p *point) { p.X -= 10; p.Y -= 10 }
	getCapture = func() uintptr { return capture }
	currentMouseKeys = func() uintptr { return mkRButton | mkControl }
}

func pointerMsg(hwnd uintptr, message uint32, x, y int32) winMsg {
	return winMsg{hwnd: hwnd, message: message, wParam: 1, lParam: pointLParam(point{X: x, Y: y})}
}

// TestRequeuePointer: each WM_POINTERUPDATE becomes a WM_MOUSEMOVE to the
// capture window in client coordinates with the current keys; the other
// pointer messages are only taken.
func TestRequeuePointer(t *testing.T) {
	const wmPointerLeave = 0x024A
	q := &fakeQueue{pending: []winMsg{
		pointerMsg(9, wmPointerUpdate, 100, 50),
		pointerMsg(9, wmPointerLeave, 100, 50),
		pointerMsg(9, wmPointerUpdate, -5, 20),
	}}
	q.install(t, 7)
	requeued.Store(0)
	if n := requeuePointer(); n != 3 {
		t.Errorf("requeuePointer took %d messages, want 3", n)
	}
	if got := requeued.Load(); got != 3 {
		t.Errorf("requeued = %d, want 3", got)
	}
	want := []winMsg{
		{hwnd: 7, message: wmMouseMove, wParam: mkRButton | mkControl, lParam: pointLParam(point{X: 90, Y: 40})},
		{hwnd: 7, message: wmMouseMove, wParam: mkRButton | mkControl, lParam: pointLParam(point{X: -15, Y: 10})},
	}
	if len(q.posted) != len(want) {
		t.Fatalf("posted %+v, want %+v", q.posted, want)
	}
	for i := range want {
		if q.posted[i] != want[i] {
			t.Errorf("posted[%d] = %+v, want %+v", i, q.posted[i], want[i])
		}
	}
	if len(q.pending) != 0 {
		t.Errorf("%d pointer messages left", len(q.pending))
	}
}

// TestRequeuePointerNoCapture posts to the message's window when no window
// has the capture.
func TestRequeuePointerNoCapture(t *testing.T) {
	q := &fakeQueue{pending: []winMsg{pointerMsg(9, wmPointerUpdate, 30, 30)}}
	q.install(t, 0)
	requeuePointer()
	if len(q.posted) != 1 || q.posted[0].hwnd != 9 {
		t.Errorf("posted %+v, want one message to window 9", q.posted)
	}
}

// TestRequeuePointerBounded returns to OLE after maxRequeue messages.
func TestRequeuePointerBounded(t *testing.T) {
	q := &fakeQueue{}
	for i := 0; i < maxRequeue+10; i++ {
		q.pending = append(q.pending, pointerMsg(9, wmPointerUpdate, int32(i), 0))
	}
	q.install(t, 7)
	if n := requeuePointer(); n != maxRequeue {
		t.Errorf("requeuePointer took %d messages, want %d", n, maxRequeue)
	}
	if len(q.pending) != 10 {
		t.Errorf("%d messages left, want 10", len(q.pending))
	}
}

// TestQueryContinueDragRequeues: the drop source moves the pointer
// messages while the drag goes on, and leaves them when it ends.
func TestQueryContinueDragRequeues(t *testing.T) {
	oldButton, oldEsc := buttonDown, escDown
	t.Cleanup(func() { buttonDown, escDown = oldButton, oldEsc })
	escDown = func() bool { return false }
	held := true
	buttonDown = func(right bool) bool { return !right && held }
	src := dropSource{}
	this := uintptr(unsafe.Pointer(&src))

	q := &fakeQueue{pending: []winMsg{pointerMsg(9, wmPointerUpdate, 30, 30)}}
	q.install(t, 7)
	if r := dsQueryContinueDrag(this, 0, mkLButton); r != 0 {
		t.Fatalf("QueryContinueDrag = %#x, want 0 (go on)", r)
	}
	if len(q.posted) != 1 {
		t.Errorf("posted %+v while dragging, want one mouse move", q.posted)
	}

	held = false
	q.pending = []winMsg{pointerMsg(9, wmPointerUpdate, 40, 40)}
	if r := dsQueryContinueDrag(this, 0, 0); r != dragdropSDrop {
		t.Fatalf("QueryContinueDrag = %#x, want DRAGDROP_S_DROP", r)
	}
	if len(q.posted) != 1 || len(q.pending) != 1 {
		t.Errorf("drop requeued pointer messages: posted %d, pending %d", len(q.posted), len(q.pending))
	}
}
