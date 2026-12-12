//go:build windows

package dnd

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

// fakeDrag replaces the mouse, the data object and the drag itself. No real
// drag runs.
type fakeDrag struct {
	held, esc, other atomic.Bool   // the mouse and Esc
	gate             chan struct{} // the data object waits for it
	fail             atomic.Bool   // the data object fails

	mu                    sync.Mutex
	asked, freed, dragged int
}

func fakeDrags(t *testing.T) *fakeDrag {
	t.Helper()
	f := &fakeDrag{gate: make(chan struct{})}
	f.held.Store(true)
	oldData, oldRun, oldButton, oldEsc, oldPatience := dragData, runDrag, buttonDown, escDown, dragPatience
	if oldPatience != 2*time.Second {
		t.Errorf("patience %v", oldPatience)
	}
	t.Cleanup(func() {
		f.open()
		waitFor(t, "threads", func() bool { return dragsGivenUp.Load() == 0 && !dragBusy.Load() })
		dragData, runDrag, buttonDown, escDown, dragPatience = oldData, oldRun, oldButton, oldEsc, oldPatience
	})
	dragData = func(uintptr, []string) (unsafe.Pointer, func(), error) {
		f.mu.Lock()
		f.asked++
		gate := f.gate
		f.mu.Unlock()
		<-gate
		if f.fail.Load() {
			return nil, nil, errors.New("no data")
		}
		return nil, func() { f.mu.Lock(); f.freed++; f.mu.Unlock() }, nil
	}
	runDrag = func(_ uintptr, _ unsafe.Pointer, allowed Effect, _ bool, report func(Effect, error)) (Effect, error) {
		f.mu.Lock()
		f.dragged++
		f.mu.Unlock()
		report(allowed, nil)
		return allowed, nil
	}
	buttonDown = func(right bool) bool {
		if right {
			return f.other.Load()
		}
		return f.held.Load()
	}
	escDown = f.esc.Load
	return f
}

// open lets the data objects be there.
func (f *fakeDrag) open() {
	f.mu.Lock()
	defer f.mu.Unlock()
	select {
	case <-f.gate:
	default:
		close(f.gate)
	}
}

// hang makes later data objects wait again; it returns the release of the
// earlier ones.
func (f *fakeDrag) hang() (release func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	old := f.gate
	f.gate = make(chan struct{})
	return func() { close(old) }
}

func (f *fakeDrag) counts() (asked, freed, dragged int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asked, f.freed, f.dragged
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for t0 := time.Now(); !ok(); time.Sleep(2 * time.Millisecond) {
		if time.Since(t0) > 5*time.Second {
			t.Fatal(what)
		}
	}
}

type dragResult struct {
	e   Effect
	err error
}

// start drags a file; the result comes over the channel once the data
// object was asked for.
func (f *fakeDrag) start(t *testing.T) chan dragResult {
	t.Helper()
	n, _, _ := f.counts()
	c := make(chan dragResult, 1)
	go func() {
		e, err := DragFiles(0, []string{`C:\x`}, Copy, false)
		c <- dragResult{e, err}
	}()
	for t0 := time.Now(); ; time.Sleep(2 * time.Millisecond) {
		if a, _, _ := f.counts(); a == n+1 {
			return c
		}
		select {
		case r := <-c: // OleInitialize failed, say
			oleFailed(t, r.err)
			t.Fatalf("ended before the data object was asked for: %v %v", r.e, r.err)
		default:
		}
		if time.Since(t0) > 5*time.Second {
			t.Fatal("not asked")
		}
	}
}

func result(t *testing.T, c chan dragResult) dragResult {
	t.Helper()
	select {
	case r := <-c:
		oleFailed(t, r.err)
		return r
	case <-time.After(3 * time.Second):
		t.Fatal("the drag does not end")
		return dragResult{}
	}
}

// Letting go, Esc or the other button before the data object is there ends
// the drag at once; its thread never drags afterwards, and a new drag runs
// meanwhile.
func TestDragGivenUp(t *testing.T) {
	f := fakeDrags(t)
	for i, end := range []func(on bool){
		func(on bool) { f.held.Store(!on) },
		f.esc.Store,
		f.other.Store,
	} {
		_, freed, dragged := f.counts()
		c := f.start(t)
		time.Sleep(3 * dragPoll)
		if len(c) != 0 {
			t.Fatalf("%d: ended with the button held", i)
		}
		end(true)
		if r := result(t, c); r.e != None || r.err != nil {
			t.Fatalf("%d: %+v", i, r)
		}
		end(false)
		release := f.hang() // of the first
		c = f.start(t)
		f.open()
		if r := result(t, c); r.e != Copy || r.err != nil {
			t.Fatalf("%d, next: %+v", i, r)
		}
		f.hang()
		release()
		waitFor(t, "freed", func() bool { _, n, _ := f.counts(); return n == freed+2 && dragsGivenUp.Load() == 0 })
		if _, _, n := f.counts(); n != dragged+1 {
			t.Fatalf("%d: %d drags", i, n-dragged)
		}
	}
}

// The button held, a slow data object only delays the drag.
func TestDragSlowData(t *testing.T) {
	f := fakeDrags(t)
	dragPatience = 10 * time.Millisecond
	c := f.start(t)
	time.Sleep(100 * time.Millisecond)
	f.open()
	if r := result(t, c); r.e != Copy || r.err != nil {
		t.Fatalf("%+v", r)
	}
	f.fail.Store(true)
	if r := result(t, f.start(t)); r.e != None || r.err == nil || r.err.Error() != "no data" {
		t.Fatalf("failing: %+v", r)
	}
}

// A drag begun is not given up by the poll: OLE ends it.
func TestDragBegun(t *testing.T) {
	f := fakeDrags(t)
	f.open()
	running, end := make(chan struct{}), make(chan struct{})
	runDrag = func(_ uintptr, _ unsafe.Pointer, allowed Effect, _ bool, _ func(Effect, error)) (Effect, error) {
		close(running)
		<-end
		return Move, nil
	}
	c := f.start(t)
	<-running
	f.held.Store(false)
	time.Sleep(5 * dragPoll)
	if len(c) != 0 || dragsGivenUp.Load() != 0 {
		t.Fatal("given up")
	}
	if e, err := DragFiles(0, []string{`C:\y`}, Copy, false); e != None || err != nil {
		t.Fatalf("second drag: %v %v", e, err)
	}
	close(end)
	if r := result(t, c); r.e != Move || r.err != nil {
		t.Fatalf("%+v", r)
	}
}

// After a long wait the end is an error; so is a drag while too many data
// objects are waited for, until one of them comes.
func TestDragNotResponding(t *testing.T) {
	f := fakeDrags(t)
	dragPatience = 50 * time.Millisecond
	if maxDragsGivenUp != 4 {
		t.Errorf("limit %d", maxDragsGivenUp)
	}
	var releases []func()
	for i := range maxDragsGivenUp {
		c := f.start(t)
		if i == 0 {
			time.Sleep(2 * dragPatience)
		}
		f.held.Store(false)
		r := result(t, c)
		if i == 0 && !errors.Is(r.err, ErrNotResponding) || i > 0 && r.err != nil && !errors.Is(r.err, ErrNotResponding) || r.e != None {
			t.Fatalf("%d: %+v", i, r)
		}
		f.held.Store(true)
		releases = append(releases, f.hang())
	}
	n, _, _ := f.counts()
	if e, err := DragFiles(0, []string{`C:\x`}, Copy, false); e != None || !errors.Is(err, ErrNotResponding) {
		t.Fatalf("at the limit: %v %v", e, err)
	}
	if a, _, _ := f.counts(); a != n || dragBusy.Load() {
		t.Fatalf("at the limit: asked %d, busy %v", a-n, dragBusy.Load())
	}
	releases[0]()
	waitFor(t, "returned", func() bool { return dragsGivenUp.Load() == maxDragsGivenUp-1 })
	f.open()
	if r := result(t, f.start(t)); r.e != Copy || r.err != nil {
		t.Fatalf("after the limit: %+v", r)
	}
	for _, release := range releases[1:] {
		release()
	}
}

// A failing data object of a drag given up counts as returned too.
func TestDragGivenUpFails(t *testing.T) {
	f := fakeDrags(t)
	f.fail.Store(true)
	c := f.start(t)
	f.held.Store(false)
	if r := result(t, c); r.err != nil {
		t.Fatal(r.err)
	}
	f.open()
	waitFor(t, "returned", func() bool { return dragsGivenUp.Load() == 0 })
}

// With the button up right before OLE's drag there is none: it would drop at
// once.
func TestDragIfHeld(t *testing.T) {
	f := fakeDrags(t)
	old := doDragDrop
	t.Cleanup(func() { doDragDrop = old })
	n := 0
	doDragDrop = func(unsafe.Pointer, uintptr, Effect) (uintptr, uint32) { n++; return dragdropSDrop, uint32(Copy) }
	if hr, e := dragIfHeld(nil, 0, Copy, false); hr != dragdropSDrop || Effect(e) != Copy || n != 1 {
		t.Fatalf("held: %#x %d, %d", hr, e, n)
	}
	for _, right := range []bool{false, true} { // held is the left one
		f.held.Store(right)
		if hr, e := dragIfHeld(nil, 0, Copy, right); hr != dragdropSCancel || e != 0 || n != 1 {
			t.Fatalf("right %v: %#x %d, %d", right, hr, e, n)
		}
	}
	f.held.Store(true)
	f.esc.Store(true)
	if hr, _ := dragIfHeld(nil, 0, Copy, false); hr != dragdropSCancel || n != 1 {
		t.Fatalf("esc: %#x, %d", hr, n)
	}
}
