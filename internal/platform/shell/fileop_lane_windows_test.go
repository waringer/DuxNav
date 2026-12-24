//go:build windows

package shell

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// shortPatience shortens the wait for a cancelled Recycle.
func shortPatience(t *testing.T) {
	old := recyclePatience
	if old.idle != 0 {
		t.Error("a time limit without a cancel")
	}
	if old.answer == 0 || old.answer > 3*time.Second || old.giveUp > old.answer {
		t.Errorf("patience %+v", old)
	}
	recyclePatience = patience{answer: 200 * time.Millisecond, giveUp: 200 * time.Millisecond}
	t.Cleanup(func() { recyclePatience = old })
}

// doneLog records the calls of done.
type doneLog struct {
	mu  sync.Mutex
	got []string
}

func (d *doneLog) add(orig, bin string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.got = append(d.got, orig+">"+bin)
}

func (d *doneLog) is(want ...string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Equal(d.got, want)
}

// hangRecycle stands in for the shell: it moves "a", then hangs until gate
// is closed and reports "b" although it was cancelled; late is closed then.
func hangRecycle(started, gate, late chan struct{}) func(context.Context, func(orig, bin string)) error {
	return func(_ context.Context, done func(orig, bin string)) error {
		defer close(late)
		done("a", "ra")
		close(started)
		<-gate
		done("b", "rb")
		return nil
	}
}

// Recycle answers with what the shell said; without a done it works too.
func TestLaneRecycle(t *testing.T) {
	l, _ := testLane(t)
	for _, want := range []error{nil, ErrAborted} {
		var d doneLog
		err := l.recycle(bg, d.add, func(_ context.Context, done func(orig, bin string)) error {
			done("a", "ra")
			return want
		})
		if err != want || !d.is("a>ra") {
			t.Errorf("%v, done %v", err, d.got)
		}
	}
	if err := l.recycle(bg, nil, func(_ context.Context, done func(orig, bin string)) error {
		done("a", "ra")
		return nil
	}); err != nil {
		t.Error(err)
	}
	// A path that is not there: nothing reaches the recycle bin.
	if err := l.Recycle(bg, []string{`C:\duxnav-not-there`}, 0, nil); err == nil {
		t.Error("a missing path is no error")
	}
	l.Stop()
	if err := l.Recycle(bg, []string{`C:\duxnav-not-there`}, 0, nil); !errors.Is(err, ErrClosed) {
		t.Errorf("after Stop: %v", err)
	}
}

// A call that hangs ends for its caller a while after the cancel; what comes
// later is not reported, and the next call runs meanwhile.
func TestLaneRecycleHangs(t *testing.T) {
	shortPatience(t)
	l, h := testLane(t)
	started, gate, late := make(chan struct{}), make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	defer release()
	ctx, cancel := context.WithCancel(bg)
	defer cancel()
	var d doneLog
	ch := make(chan error, 1)
	go func() { ch <- l.recycle(ctx, d.add, hangRecycle(started, gate, late)) }()
	<-started
	next := make(chan error, 1)
	go func() {
		next <- l.recycle(bg, nil, func(context.Context, func(orig, bin string)) error { return nil })
	}()
	select {
	case err := <-ch:
		t.Fatalf("ended without a cancel: %v", err)
	case <-next:
		t.Fatal("the next call runs beside it")
	case <-time.After(500 * time.Millisecond):
	}
	t0 := time.Now()
	cancel()
	if err := answer(t, ch); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if el := time.Since(t0); el < 150*time.Millisecond || el > time.Second {
		t.Errorf("the cancel took %v", el)
	}
	if err := answer(t, next); err != nil {
		t.Errorf("next call: %v", err)
	}
	if !h.is(true) {
		t.Errorf("hangs %v", h.got)
	}
	release()
	<-late
	if !d.is("a>ra") {
		t.Errorf("done %v", d.got)
	}
}

// A call that stops soon after its cancel reports what it did until then and
// keeps its worker.
func TestLaneRecycleStops(t *testing.T) {
	shortPatience(t)
	l, h := testLane(t)
	ctx, cancel := context.WithCancel(bg)
	defer cancel()
	var d doneLog
	err := l.recycle(ctx, d.add, func(ctx context.Context, done func(orig, bin string)) error {
		cancel()
		<-ctx.Done()
		time.Sleep(50 * time.Millisecond) // the entry it is busy with
		done("a", "ra")
		return ctx.Err()
	})
	if !errors.Is(err, context.Canceled) || !d.is("a>ra") || !h.is() {
		t.Errorf("%v, done %v, hangs %v", err, d.got, h.got)
	}
}

// laneFS is a helper's file system: Recycle hangs for the path "hang".
type laneFS struct {
	local.FS
	l                   *Lane
	started, gate, late chan struct{}
}

func (f laneFS) Recycle(ctx context.Context, paths []string, _ uintptr, done func(orig, bin string)) error {
	name := strings.TrimPrefix(paths[0], `C:\`) // the helper takes absolute paths only
	if name == "hang" {
		return f.l.recycle(ctx, done, hangRecycle(f.started, f.gate, f.late))
	}
	return f.l.recycle(ctx, done, func(_ context.Context, done func(orig, bin string)) error {
		done(name, "r"+name)
		return nil
	})
}

// The same through the elevated helper: the client waits for its answer.
func TestLaneRecycleHelper(t *testing.T) {
	shortPatience(t)
	l, _ := testLane(t)
	f := laneFS{l: l, started: make(chan struct{}), gate: make(chan struct{}), late: make(chan struct{})}
	a, b := net.Pipe()
	served := make(chan struct{})
	go func() { defer close(served); elevate.Serve(b, f, ""); b.Close() }()
	cl := elevate.NewClient(a)
	defer func() { cl.Close(); <-served }()
	c, err := cl.Lease(elevate.FixRoots(nil, []string{`C:\`}))
	if err != nil {
		t.Fatal(err)
	}
	release := sync.OnceFunc(func() { close(f.gate) })
	defer release()

	ctx, cancel := context.WithCancel(bg)
	defer cancel()
	var d doneLog
	ch := make(chan error, 1)
	go func() { ch <- c.Recycle(ctx, []string{`C:\hang`}, 0, d.add) }()
	<-f.started
	cancel()
	if err := answer(t, ch); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	var d2 doneLog
	go func() { ch <- c.Recycle(bg, []string{`C:\x`}, 0, d2.add) }()
	if err := answer(t, ch); err != nil || !d2.is("x>rx") {
		t.Errorf("next call: %v, done %v", err, d2.got)
	}
	release()
	<-f.late
	if !d.is("a>ra") {
		t.Errorf("done %v", d.got)
	}
}
