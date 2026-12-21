//go:build windows

package shell

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform/com"
)

// The menu of a worker that was closed answers at once: Expand with no items,
// Invoke with ErrClosed; Close does not block.
func TestMenuClosedWorker(t *testing.T) {
	w, err := NewWorker()
	if err != nil {
		t.Fatal(err)
	}
	w.Close()
	m := &Menu{w: w}
	items := make(chan []Item, 1)
	m.Expand(7, func(it []Item) { items <- it })
	errs := make(chan error, 1)
	m.Invoke(1, InvokeOptions{}, func(err error) { errs <- err })
	select {
	case it := <-items:
		if it != nil {
			t.Errorf("Expand: %v", it)
		}
	case <-time.After(time.Second):
		t.Error("Expand never answers")
	}
	select {
	case err := <-errs:
		if !errors.Is(err, ErrClosed) {
			t.Errorf("Invoke: %v", err)
		}
	case <-time.After(time.Second):
		t.Error("Invoke never answers")
	}
	closed := make(chan struct{})
	go func() { m.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Error("Close blocks")
	}
}

// countWakes replaces postWake for the test: it counts the posts and fails
// the first fail of them.
func countWakes(t *testing.T, fail int) *atomic.Int32 {
	var n atomic.Int32
	old := postWake
	postWake = func(tid uintptr) error {
		if n.Add(1) <= int32(fail) {
			return errors.New("queue full")
		}
		return old(tid)
	}
	t.Cleanup(func() { postWake = old })
	return &n
}

// A worker that is busy gets one wake-up however many jobs wait, and runs
// them all once it is free.
func TestWakeCoalesced(t *testing.T) {
	w, err := NewWorker()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	posts := countWakes(t, 0)
	started, release := make(chan struct{}), make(chan struct{})
	w.do(func() { close(started); <-release })
	<-started
	posts.Store(0)
	var ran atomic.Int32
	var wg sync.WaitGroup
	wg.Add(100)
	for range 100 {
		w.do(func() { ran.Add(1); wg.Done() })
	}
	if n := posts.Load(); n > 1 {
		t.Errorf("%d wake-ups for 100 jobs", n)
	}
	close(release)
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%d of 100 jobs ran", ran.Load())
	}
}

// A wake-up that cannot be posted is tried again with the next job: the job
// before it is not stranded.
func TestWakeFailed(t *testing.T) {
	w, err := NewWorker()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	countWakes(t, 1)
	first, second := make(chan struct{}), make(chan struct{})
	w.do(func() { close(first) })
	select {
	case <-first:
		t.Fatal("ran without a wake-up")
	case <-time.After(100 * time.Millisecond):
	}
	w.do(func() { close(second) })
	for _, c := range []chan struct{}{first, second} {
		select {
		case <-c:
		case <-time.After(5 * time.Second):
			t.Fatal("a job was stranded")
		}
	}
}

// hangingBase makes the base queries of s block while the test holds a gate:
// push a channel to gates before a query, close it to let the query go on.
func hangingBase(t *testing.T, s *Set) (gates chan chan struct{}, started chan struct{}) {
	gates, started = make(chan chan struct{}, 10), make(chan struct{}, 10)
	orig := s.query
	var held []chan struct{}
	var mu sync.Mutex
	s.query = func(b *baseWorker, ctx context.Context, r Request) (*Menu, error) {
		select {
		case g := <-gates:
			mu.Lock()
			held = append(held, g)
			mu.Unlock()
			started <- struct{}{}
			<-g
		default:
		}
		return orig(b, ctx, r)
	}
	t.Cleanup(func() { // before s.Close (cleanups run last first)
		mu.Lock()
		defer mu.Unlock()
		for _, g := range held {
			select {
			case <-g:
			default:
				close(g)
			}
		}
	})
	return gates, started
}

// askAsync queries s and returns the channel of its base answer.
func askAsync(s *Set, ctx context.Context, r Request) chan result {
	ch := make(chan result, 1)
	s.Query(ctx, r, func(m *Menu, items []Item, _ []Extension, err error) {
		if m != nil {
			m.Close()
		}
		ch <- result{nil, items, err}
	}, func(_ Extension, m *Menu, _ []Item, _ error) {
		if m != nil {
			m.Close()
		}
	})
	return ch
}

func setGiveUp(t *testing.T, d time.Duration) {
	old := baseGiveUp
	baseGiveUp = d
	t.Cleanup(func() { baseGiveUp = old })
}

func quiet(t *testing.T, ch chan result, what string) {
	t.Helper()
	select {
	case r := <-ch:
		t.Fatalf("%s: answered %+v", what, r)
	case <-time.After(200 * time.Millisecond):
	}
}

func answered(t *testing.T, ch chan result, what string) result {
	t.Helper()
	select {
	case r := <-ch:
		return r
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: no answer", what)
	}
	return result{}
}

func lostCount(s *Set) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.lost)
}

// A base query that hangs after its menu went away is given up once it hung
// for baseGiveUp: the next menu comes from a new worker, which refuses the
// extensions in its own apartment. A query whose menu is still open, or that
// has not hung long enough, is waited for.
func TestSetGivesUpBase(t *testing.T) {
	setGiveUp(t, 50*time.Millisecond)
	s := fakeSet(t, &fakeExt{label: "A"})
	gates, started := hangingBase(t, s)
	r := Request{Folder: t.TempDir()}

	g := make(chan struct{})
	gates <- g
	ctx1, cancel1 := context.WithCancel(context.Background())
	first := askAsync(s, ctx1, r)
	<-started
	time.Sleep(2 * baseGiveUp)
	open := askAsync(s, context.Background(), r)
	quiet(t, open, "behind an open menu")

	cancel1()
	time.Sleep(2 * baseGiveUp)
	old := s.base.w
	base, exts, parts := ask(t, s, context.Background(), r)
	if base.err != nil || !slices.Equal(labels(base.items), []string{"base"}) {
		t.Fatalf("new worker: %+v", base)
	}
	if s.base.w == old || lostCount(s) != 1 {
		t.Fatalf("not replaced (lost %d)", lostCount(s))
	}
	if len(exts) != 1 || exts[0].Name != "ext0" {
		t.Fatalf("extensions of the new worker: %+v", exts)
	}
	if p := next(t, parts); p.err != nil || len(p.items) != 1 {
		t.Fatalf("part: %+v", p)
	}
	refused := make(chan error, 1)
	s.base.w.do(func() {
		g, _ := guidOf(testID(0))
		p, err := com.CreateInstance(&g, &iidIContextMenu)
		com.Release(p)
		refused <- err
	})
	if err := <-refused; !errors.As(err, new(*com.Error)) || uint32(err.(*com.Error).HR) != classUnavailable {
		t.Fatalf("the new worker does not refuse the extension: %v", err)
	}

	close(g)
	if r := answered(t, first, "the hung query"); !errors.Is(r.err, context.Canceled) {
		t.Errorf("hung query: %+v", r)
	}
	answered(t, open, "the query behind it")
	select {
	case <-old.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the old worker did not end")
	}
	for deadline := time.Now().Add(5 * time.Second); lostCount(s) != 0; {
		if time.Now().After(deadline) {
			t.Fatal("the old worker is still counted")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A query that has not hung for baseGiveUp is waited for, also when its menu
// is gone.
func TestSetGivesUpBaseLate(t *testing.T) {
	setGiveUp(t, time.Hour)
	s := fakeSet(t)
	gates, started := hangingBase(t, s)
	r := Request{Folder: t.TempDir()}
	g := make(chan struct{})
	gates <- g
	ctx, cancel := context.WithCancel(context.Background())
	askAsync(s, ctx, r)
	<-started
	cancel()
	second := askAsync(s, context.Background(), r)
	quiet(t, second, "before baseGiveUp")
	close(g)
	answered(t, second, "after the hung query")
	if n := lostCount(s); n != 0 {
		t.Errorf("%d given up", n)
	}
}

// A command of the base menu that runs long is never given up.
func TestSetGivesUpNoInvoke(t *testing.T) {
	setGiveUp(t, time.Millisecond)
	s := fakeSet(t)
	started, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	orig := s.query
	s.query = func(b *baseWorker, ctx context.Context, r Request) (*Menu, error) {
		m, err := orig(b, ctx, r)
		if m != nil {
			m.cm = fakeContextMenu(func() { close(started); <-release })
		}
		return m, err
	}
	r := Request{Folder: t.TempDir()}
	base, _, _ := ask(t, s, context.Background(), r)
	base.m.Invoke(base.items[0].Cmd, InvokeOptions{}, nil)
	<-started
	time.Sleep(10 * time.Millisecond)
	waiting := askAsync(s, context.Background(), r)
	quiet(t, waiting, "behind a command")
	if n := lostCount(s); n != 0 {
		t.Errorf("%d given up", n)
	}
}

// At most maxLost base workers hang at a time: then a menu gets
// ErrNotResponding at once, until one of them has returned.
func TestSetGivesUpBaseLimit(t *testing.T) {
	setGiveUp(t, 20*time.Millisecond)
	s := fakeSet(t)
	gates, started := hangingBase(t, s)
	r := Request{Folder: t.TempDir()}
	var hung []chan struct{}
	for i := range maxLost + 1 {
		g := make(chan struct{})
		gates <- g
		ctx, cancel := context.WithCancel(context.Background())
		askAsync(s, ctx, r)
		<-started
		cancel()
		hung = append(hung, g)
		time.Sleep(2 * baseGiveUp)
		if n := lostCount(s); n != i {
			t.Fatalf("query %d: %d given up, want %d", i, n, i)
		}
	}
	// maxLost workers hang and the base worker hangs too.
	if res := answered(t, askAsync(s, context.Background(), r), "over the limit"); !errors.Is(res.err, ErrNotResponding) {
		t.Fatalf("over the limit: %+v", res)
	}
	close(hung[0]) // the first given up returns
	hung = hung[1:]
	for deadline := time.Now().Add(5 * time.Second); lostCount(s) == maxLost; {
		if time.Now().After(deadline) {
			t.Fatal("the returned worker is still counted")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if res := answered(t, askAsync(s, context.Background(), r), "after one returned"); res.err != nil {
		t.Fatalf("after one returned: %+v", res)
	}
	for _, g := range hung {
		close(g)
	}
}

// hangMenu makes the menu of the first base query of s hang in the call slot
// of its IContextMenu until release is called; started tells that it does.
func hangMenu(t *testing.T, s *Set, slot int) (started chan struct{}, release func()) {
	started = make(chan struct{})
	gate := make(chan struct{})
	var begin, end sync.Once
	release = func() { end.Do(func() { close(gate) }) }
	t.Cleanup(release) // before s.Close (cleanups run last first)
	orig := s.query
	var asked atomic.Bool
	s.query = func(b *baseWorker, ctx context.Context, r Request) (*Menu, error) {
		m, err := orig(b, ctx, r)
		if err == nil && !asked.Swap(true) {
			vt := *(**[64]uintptr)(m.cm)
			vt[slot] = syscall.NewCallback(func() uintptr {
				begin.Do(func() { close(started) })
				<-gate
				return 0x80004001
			})
			if slot == 6 {
				m.cm2 = m.cm
			}
		}
		return m, err
	}
	return started, release
}

// replaced asks for a menu, which has to come from a new worker, and checks
// that old ends once release let its call return.
func replaced(t *testing.T, s *Set, old *Worker, release func()) {
	t.Helper()
	base := answered(t, askAsync(s, context.Background(), Request{}), "the next menu")
	if base.err != nil || !slices.Equal(labels(base.items), []string{"base"}) {
		t.Fatalf("new worker: %+v", base)
	}
	if s.base.w == old || lostCount(s) != 1 {
		t.Fatalf("not replaced (lost %d)", lostCount(s))
	}
	release()
	select {
	case <-old.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the old worker did not end")
	}
	waitFor(t, func() bool { return lostCount(s) == 0 })
}

// An extension that hangs while the items of the base menu are read counts
// like one that hangs in the query.
func TestSetGivesUpRead(t *testing.T) {
	setGiveUp(t, 50*time.Millisecond)
	s := fakeSet(t)
	started, release := hangMenu(t, s, 5) // GetCommandString
	old := s.base.w
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	first := askAsync(s, ctx, Request{})
	<-started
	time.Sleep(2 * baseGiveUp)
	open := askAsync(s, context.Background(), Request{})
	quiet(t, open, "behind an open menu")
	cancel()
	replaced(t, s, old, release)
	answered(t, first, "the hung query")
	answered(t, open, "the query behind it")
}

// So does one that hangs while a submenu is filled, once the menu is closed.
func TestSetGivesUpExpand(t *testing.T) {
	setGiveUp(t, 50*time.Millisecond)
	s := fakeSet(t)
	started, release := hangMenu(t, s, 6) // HandleMenuMsg
	old := s.base.w
	base, _, _ := ask(t, s, context.Background(), Request{})
	sub := make(chan []Item, 1)
	base.m.Expand(base.m.hmenu, func(items []Item) { sub <- items })
	<-started
	time.Sleep(2 * baseGiveUp)
	open := askAsync(s, context.Background(), Request{})
	quiet(t, open, "behind an open menu")
	base.m.Close()
	replaced(t, s, old, release)
	select {
	case <-sub:
	case <-time.After(5 * time.Second):
		t.Error("Expand never answers")
	}
	answered(t, open, "the query behind it")
}

// And one that hangs while its closed menu is released.
func TestSetGivesUpRelease(t *testing.T) {
	setGiveUp(t, 50*time.Millisecond)
	s := fakeSet(t)
	started, release := hangMenu(t, s, 2) // Release
	old := s.base.w
	base, _, _ := ask(t, s, context.Background(), Request{})
	base.m.Close()
	<-started
	time.Sleep(2 * baseGiveUp)
	replaced(t, s, old, release)
}

// Only Stop ends a worker: a WM_QUIT of an extension, posted from the thread
// or from outside, does not.
func TestWorkerForeignQuit(t *testing.T) {
	w, err := NewWorker()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	runs := func(what string) {
		t.Helper()
		time.Sleep(50 * time.Millisecond) // the loop is back in GetMessage
		ran := make(chan struct{})
		w.do(func() { close(ran) })
		select {
		case <-ran:
		case <-time.After(2 * time.Second):
			t.Fatalf("%s: no job runs any more", what)
		}
	}
	w.do(func() { user32.NewProc("PostQuitMessage").Call(0) })
	runs("PostQuitMessage")
	procPostThreadMessage.Call(w.tid, 0x0012, 0, 0) // WM_QUIT
	runs("WM_QUIT from outside")
	w.Stop()
	select {
	case <-w.done:
	case <-time.After(time.Second):
		t.Error("Stop does not end the worker")
	}
}

// A worker that answered everything is kept, however long ago its menu went.
func TestSetKeepsIdleBase(t *testing.T) {
	setGiveUp(t, 10*time.Millisecond)
	s := fakeSet(t)
	old := s.base.w
	ctx, cancel := context.WithCancel(context.Background())
	base, _, _ := ask(t, s, ctx, Request{})
	sub := make(chan []Item, 1)
	base.m.Expand(base.m.hmenu, func(items []Item) { sub <- items })
	<-sub
	cancel()
	base.m.Close()
	idle := make(chan struct{})
	old.do(func() { close(idle) })
	<-idle
	time.Sleep(5 * baseGiveUp)
	answered(t, askAsync(s, context.Background(), Request{}), "the next menu")
	if s.base.w != old {
		t.Error("an idle worker was replaced")
	}
}
