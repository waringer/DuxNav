//go:build windows

package shell

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
)

// hangLog records the calls of a lane's onHang.
type hangLog struct {
	mu  sync.Mutex
	got []bool
}

func (h *hangLog) add(b bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.got = append(h.got, b)
}

func (h *hangLog) is(want ...bool) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Equal(h.got, want)
}

func testLane(t *testing.T) (*Lane, *hangLog) {
	h := &hangLog{}
	l := NewLane(h.add)
	t.Cleanup(func() { l.Stop(); l.Wait(testWait) })
	return l, h
}

// call runs f on l in the background; the result comes on the channel.
func call(ctx context.Context, l *Lane, p patience, f func()) <-chan error {
	ch := make(chan error, 1)
	go func() { ch <- l.run(ctx, p, func(context.Context, func()) { f() }) }()
	return ch
}

// answer waits for a call to return.
func answer(t *testing.T, ch <-chan error) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(testWait):
		t.Fatal("call does not return")
		return nil
	}
}

// hang starts a call on l that hangs until the test ends or release is
// called, and returns once it runs.
func hang(t *testing.T, ctx context.Context, l *Lane, p patience) (ch <-chan error, release func()) {
	t.Helper()
	gate, started := make(chan struct{}), make(chan struct{})
	release = sync.OnceFunc(func() { close(gate) })
	t.Cleanup(release)
	ch = call(ctx, l, p, func() { close(started); <-gate })
	select {
	case <-started:
	case <-time.After(testWait):
		t.Fatal("call does not start")
	}
	return ch, release
}

var bg = context.Background()

// Calls run one after the other on one worker.
func TestLane(t *testing.T) {
	l, h := testLane(t)
	var tids []uintptr
	for range 3 {
		if err := l.run(bg, patience{}, func(context.Context, func()) {
			tid, _, _ := procGetCurrentThreadID.Call()
			tids = append(tids, tid)
		}); err != nil {
			t.Fatal(err)
		}
	}
	if len(tids) != 3 || tids[0] != tids[1] || tids[0] != tids[2] {
		t.Errorf("threads %v", tids)
	}
	first, release := hang(t, bg, l, patience{})
	ran := make(chan struct{})
	second := call(bg, l, patience{}, func() { close(ran) })
	select {
	case <-ran:
		t.Error("ran beside the first call")
	case <-time.After(100 * time.Millisecond):
	}
	release()
	if err := errors.Join(answer(t, first), answer(t, second)); err != nil {
		t.Error(err)
	}
	if !h.is() {
		t.Errorf("hangs %v", h.got)
	}
}

// A cancelled call returns at once, or after answer; its worker is given up
// only after giveUp.
func TestLaneCancel(t *testing.T) {
	l, h := testLane(t)
	ctx, cancel := context.WithCancel(bg)
	defer cancel()
	ch, release := hang(t, ctx, l, patience{giveUp: 300 * time.Millisecond})
	// A call that waits for its turn ends on its own cancel, without running.
	wctx, wcancel := context.WithCancel(bg)
	ran := make(chan struct{})
	wait := call(wctx, l, patience{}, func() { close(ran) })
	time.Sleep(50 * time.Millisecond)
	wcancel()
	if err := answer(t, wait); !errors.Is(err, context.Canceled) {
		t.Errorf("waiting call: %v", err)
	}
	next := make(chan struct{})
	after := call(bg, l, patience{}, func() { close(next) })
	t0 := time.Now()
	cancel()
	if err := answer(t, ch); !errors.Is(err, context.Canceled) {
		t.Errorf("running call: %v", err)
	}
	if d := time.Since(t0); d > 200*time.Millisecond {
		t.Errorf("cancel took %v", d)
	}
	if err := answer(t, after); err != nil {
		t.Error(err)
	}
	if d := time.Since(t0); d < 250*time.Millisecond {
		t.Errorf("worker given up after %v", d)
	}
	if !h.is(true) {
		t.Errorf("hangs %v", h.got)
	}
	release()
	waitFor(t, func() bool { return h.is(true, false) })
	select {
	case <-ran:
		t.Error("a cancelled call ran")
	default:
	}
	for range 30 { // the free turn may win a select by chance
		if err := l.run(wctx, patience{}, func(context.Context, func()) { t.Error("ran") }); !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	}
}

// A call that ends soon after its cancel does not cost its worker.
func TestLaneCancelSoon(t *testing.T) {
	l, h := testLane(t)
	ctx, cancel := context.WithCancel(bg)
	defer cancel()
	ch, release := hang(t, ctx, l, patience{answer: testWait, giveUp: testWait})
	l.mu.Lock()
	w := l.w
	l.mu.Unlock()
	cancel()
	select {
	case <-ch:
		t.Fatal("did not wait for the answer")
	case <-time.After(100 * time.Millisecond):
	}
	release()
	if err := answer(t, ch); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if err := answer(t, call(bg, l, patience{}, func() {})); err != nil {
		t.Error(err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.w != w || !h.is() {
		t.Errorf("worker replaced, hangs %v", h.got)
	}
}

// Without progress a call ends as not responding; progress keeps it.
func TestLaneIdle(t *testing.T) {
	l, h := testLane(t)
	p := patience{idle: 300 * time.Millisecond}
	if err := l.run(bg, p, func(_ context.Context, progress func()) {
		for range 10 {
			time.Sleep(60 * time.Millisecond)
			progress()
		}
	}); err != nil {
		t.Errorf("with progress: %v", err)
	}
	ch, release := hang(t, bg, l, p)
	if err := answer(t, ch); !errors.Is(err, ErrNotResponding) {
		t.Errorf("without progress: %v", err)
	}
	if !h.is(true) {
		t.Errorf("hangs %v", h.got)
	}
	if err := answer(t, call(bg, l, p, func() {})); err != nil {
		t.Errorf("next call: %v", err)
	}
	release()
	waitFor(t, func() bool { return h.is(true, false) })
}

// The call sees that it is given up, so it does nothing more.
func TestLaneIdleContext(t *testing.T) {
	l, _ := testLane(t)
	seen := make(chan struct{})
	err := l.run(bg, patience{idle: 50 * time.Millisecond}, func(ctx context.Context, _ func()) {
		<-ctx.Done()
		time.Sleep(50 * time.Millisecond)
		close(seen)
	})
	if !errors.Is(err, ErrNotResponding) {
		t.Error(err)
	}
	select {
	case <-seen:
	case <-time.After(testWait):
		t.Error("the context of the call goes on")
	}
}

// So many workers may hang at a time; once one returns there is a new one.
func TestLaneLimit(t *testing.T) {
	l, h := testLane(t)
	p := patience{idle: 50 * time.Millisecond}
	var releases []func()
	for range maxLost {
		ch, release := hang(t, bg, l, p)
		releases = append(releases, release)
		if err := answer(t, ch); !errors.Is(err, ErrNotResponding) {
			t.Fatal(err)
		}
	}
	if err := answer(t, call(bg, l, p, func() { t.Error("ran") })); !errors.Is(err, ErrNotResponding) {
		t.Errorf("over the limit: %v", err)
	}
	releases[0]()
	waitFor(t, func() bool {
		l.mu.Lock()
		defer l.mu.Unlock()
		return len(l.lost) == maxLost-1
	})
	if err := answer(t, call(bg, l, p, func() {})); err != nil {
		t.Errorf("after a return: %v", err)
	}
	if !h.is(true) {
		t.Errorf("hangs %v", h.got)
	}
	for _, r := range releases {
		r()
	}
	waitFor(t, func() bool { return h.is(true, false) })
}

// The thread of a worker given up ends with its call.
func TestLaneGivenUpEnds(t *testing.T) {
	l, _ := testLane(t)
	ch, release := hang(t, bg, l, patience{idle: 50 * time.Millisecond})
	l.mu.Lock()
	w := l.w
	l.mu.Unlock()
	answer(t, ch)
	release()
	select {
	case <-w.done:
	case <-time.After(testWait):
		t.Error("the thread goes on")
	}
}

// Stop ends the worker after its call and the calls that wait.
func TestLaneStop(t *testing.T) {
	l := NewLane(nil)
	ch, release := hang(t, bg, l, patience{})
	wait := call(bg, l, patience{}, func() { t.Error("ran") })
	time.Sleep(50 * time.Millisecond)
	t0 := time.Now()
	l.Stop()
	l.Stop()
	if err := answer(t, wait); !errors.Is(err, ErrClosed) {
		t.Errorf("waiting call: %v", err)
	}
	l.Wait(50 * time.Millisecond)
	if d := time.Since(t0); d > time.Second {
		t.Errorf("took %v", d)
	}
	if err := answer(t, call(bg, l, patience{}, func() { t.Error("ran") })); !errors.Is(err, ErrClosed) {
		t.Errorf("after Stop: %v", err)
	}
	l.mu.Lock()
	w := l.w
	l.mu.Unlock()
	release()
	if err := answer(t, ch); err != nil {
		t.Errorf("running call: %v", err)
	}
	l.Wait(testWait)
	select {
	case <-w.done:
	default:
		t.Error("the thread goes on")
	}
}

// A lane stopped does not wait for workers it gave up.
func TestLaneStopLost(t *testing.T) {
	l := NewLane(nil)
	ch, _ := hang(t, bg, l, patience{idle: 50 * time.Millisecond})
	answer(t, ch)
	t0 := time.Now()
	l.Stop()
	l.Wait(testWait)
	if d := time.Since(t0); d > time.Second {
		t.Errorf("took %v", d)
	}
}

// Reading the recycle bin answers with what it read, and at once if it is
// cancelled; what comes late is dropped.
func TestLaneRecycleBin(t *testing.T) {
	l, _ := testLane(t)
	want := []string{`C:\$Recycle.Bin\x\$RA.txt`}
	fail := errors.New("fail")
	for _, err := range []error{nil, fail} {
		got, e := l.recycleBin(bg, func(context.Context, func()) ([]string, error) { return want, err })
		if !slices.Equal(got, want) || e != err {
			t.Errorf("%v %v", got, e)
		}
	}
	gate, started := make(chan struct{}), make(chan struct{})
	defer close(gate)
	ctx, cancel := context.WithCancel(bg)
	ch := make(chan error, 1)
	go func() {
		got, err := l.recycleBin(ctx, func(context.Context, func()) ([]string, error) {
			close(started)
			<-gate
			return want, nil
		})
		if got != nil {
			t.Error(got)
		}
		ch <- err
	}()
	<-started
	t0 := time.Now()
	cancel()
	if err := answer(t, ch); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if d := time.Since(t0); d > time.Second {
		t.Errorf("cancel took %v", d)
	}
	if binPatience.idle == 0 || binPatience.giveUp == 0 {
		t.Error("no time limit")
	}
}
