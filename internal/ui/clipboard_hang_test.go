package ui

import (
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/job"
)

// impatientClip shortens the deadline of clipboard calls. At the end the
// queue must be idle (other tests share it).
func impatientClip(t *testing.T, d time.Duration) {
	t.Helper()
	old := clipPatience
	if old != 10*time.Second {
		t.Errorf("patience %v", old)
	}
	clipPatience = d
	t.Cleanup(func() {
		for t0 := time.Now(); clipBusy(); time.Sleep(5 * time.Millisecond) {
			if time.Since(t0) > 5*time.Second {
				t.Error("clipboard queue stays busy")
				break
			}
		}
		clipPatience = old
	})
}

// clipLog records what calls of a clipQueue did.
type clipLog struct {
	mu  sync.Mutex
	log []string
}

func (l *clipLog) add(s string) {
	l.mu.Lock()
	l.log = append(l.log, s)
	l.mu.Unlock()
}

func (l *clipLog) has(s string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Contains(l.log, s)
}

func (l *clipLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.log)
}

func (l *clipLog) wait(t *testing.T, s string) {
	t.Helper()
	for t0 := time.Now(); !l.has(s); time.Sleep(2 * time.Millisecond) {
		if time.Since(t0) > 3*time.Second {
			t.Fatalf("no %q in %q", s, l.all())
		}
	}
}

// call queues a call name that waits for gate (nil: not).
func (l *clipLog) call(q *clipQueue, name string, gate chan struct{}, own bool) {
	c := &clipCall{run: func() func(bool) {
		l.add("run " + name)
		if gate != nil {
			<-gate
		}
		return func(late bool) {
			if late {
				l.add("late " + name)
			} else {
				l.add("done " + name)
			}
		}
	}}
	if !own {
		c.failed = func() { l.add("failed " + name) }
	}
	q.add(c)
}

// A hanging call is reported once, with the ones waiting, which never run;
// further ones fail at once until it returns. Our own calls are kept.
func TestClipQueueHang(t *testing.T) {
	impatientClip(t, 100*time.Millisecond)
	var q clipQueue
	var l clipLog
	gate := make(chan struct{})
	t0 := time.Now()
	l.call(&q, "a", gate, false)
	l.wait(t, "run a")
	l.call(&q, "b", nil, false)
	l.call(&q, "own1", nil, true)
	l.call(&q, "c", nil, false)
	l.wait(t, "failed a")
	if d := time.Since(t0); d < clipPatience-5*time.Millisecond {
		t.Errorf("failed after %v", d)
	}
	l.call(&q, "d", nil, false)
	l.call(&q, "own2", nil, true)
	if got := l.all(); !slices.Equal(got, []string{"run a", "failed a", "failed d"}) {
		t.Fatalf("while it hangs: %q", got)
	}
	time.Sleep(2 * clipPatience)
	close(gate)
	l.wait(t, "done own2")
	l.call(&q, "e", nil, false)
	l.wait(t, "done e")
	if got := l.all(); !slices.Equal(got, []string{"run a", "failed a", "failed d", "late a",
		"run own1", "done own1", "run own2", "done own2", "run e", "done e"}) {
		t.Fatalf("after it: %q", got)
	}
}

// The time waiting in the queue counts: the second call fails before it ran
// for the whole time itself.
func TestClipQueueDeadlineFromQueued(t *testing.T) {
	impatientClip(t, 400*time.Millisecond)
	var q clipQueue
	var l clipLog
	a, b := make(chan struct{}), make(chan struct{})
	l.call(&q, "a", a, false)
	t0 := time.Now()
	l.call(&q, "b", b, false)
	time.Sleep(250 * time.Millisecond)
	close(a)
	l.wait(t, "failed b")
	if d := time.Since(t0); d > 600*time.Millisecond {
		t.Errorf("failed after %v", d)
	}
	if !l.has("done a") || l.has("failed a") {
		t.Errorf("%q", l.all())
	}
	close(b)
	l.wait(t, "late b")
}

// A hanging call of our own is not reported itself, but fails the ones
// waiting for it, once; its time starts when it runs.
func TestClipQueueOwnHangs(t *testing.T) {
	impatientClip(t, 100*time.Millisecond)
	var q clipQueue
	var l clipLog
	gate := make(chan struct{})
	l.call(&q, "own", gate, true)
	l.wait(t, "run own")
	l.call(&q, "a", nil, false)
	l.call(&q, "b", nil, false)
	l.wait(t, "failed a")
	gate2 := make(chan struct{})
	l.call(&q, "own2", gate2, true)
	time.Sleep(2 * clipPatience)
	close(gate)
	l.wait(t, "run own2")
	time.Sleep(clipPatience / 10)
	l.call(&q, "c", nil, false) // own2 just started
	close(gate2)
	l.wait(t, "done own2") // not late
	l.wait(t, "done c")
	if got := l.all(); l.has("failed b") || l.has("run a") || l.has("run b") {
		t.Fatalf("%q", got)
	}
}

// Ctrl+V while the clipboard hangs: one dialog, nothing is pasted later;
// after that it works again.
func TestPasteHangs(t *testing.T) {
	d, dest := dualFileDriver(t, "a.txt")
	src := d.u.lister().Path
	fc := testClip(t)
	impatientClip(t, 150*time.Millisecond)
	d.key("C", key.ModShortcut)
	d.waitFor("copied", func() bool { return fc.Available().Files && !clipBusy() })
	d.key(key.NameTab, 0)
	d.settleFocus()

	release := fc.holdOpen()
	for range 3 {
		d.key("V", key.ModShortcut)
	}
	d.key("V", key.ModShortcut|key.ModShift)
	d.waitFor("dialog", func() bool { return d.u.dlg.IsOpen() })
	if d.u.dlg.Title != "Clipboard" || d.u.dlg.Text != "the clipboard is not responding" {
		t.Fatalf("dialog %q: %q", d.u.dlg.Title, d.u.dlg.Text)
	}
	time.Sleep(2 * clipPatience)
	d.frame()
	if n := len(d.u.dlgQueue); n != 0 {
		t.Fatalf("%d more dialogs", n)
	}
	d.frame()
	d.key(key.NameEscape, 0)
	d.waitFor("closed", func() bool { return !d.u.dlg.IsOpen() })
	// Again while it hangs: at once.
	d.settleFocus()
	t0 := time.Now()
	d.key("V", key.ModShortcut)
	d.waitFor("dialog at once", func() bool { return d.u.dlg.IsOpen() })
	if took := time.Since(t0); took > clipPatience {
		t.Errorf("after %v", took)
	}
	release()
	d.waitFor("free", func() bool { return !clipBusy() })
	d.settle()
	if jobs := d.u.jobs.q.Snapshot(); len(jobs) != 0 || exists(filepath.Join(dest, "a.txt")) {
		t.Fatalf("pasted late: %v", jobs)
	}
	d.frame()
	d.key(key.NameEscape, 0)
	d.waitFor("closed", func() bool { return !d.u.dlg.IsOpen() })
	d.settleFocus()
	d.key("V", key.ModShortcut)
	d.waitFor("pasted", func() bool { return exists(filepath.Join(dest, "a.txt")) && exists(filepath.Join(src, "a.txt")) })
}

// Paste as shortcut that comes late creates none.
func TestPasteLinksHangs(t *testing.T) {
	d, dest := dualFileDriver(t, "a.txt")
	fc := testClip(t)
	impatientClip(t, 150*time.Millisecond)
	fc.WriteFiles([]string{d.u.lister().Join("a.txt")}, false)
	release := fc.holdOpen()
	d.u.pasteLinks(d.u.lister(), dest, job.LinkShortcut, false)
	d.waitFor("dialog", func() bool { return d.u.dlg.IsOpen() })
	release()
	d.waitFor("free", func() bool { return !clipBusy() })
	d.settle()
	if jobs := d.u.jobs.q.Snapshot(); len(jobs) != 0 {
		t.Fatalf("pasted late: %v", jobs)
	}
}

// failClip is a clipboard whose writes fail once it is released.
type failClip struct{ *fakeClip }

func (c failClip) WriteFiles([]string, bool) error {
	c.wait()
	return errors.New("no clipboard")
}

// Ctrl+X that comes late counts: the clipboard holds the files. Failing
// late it is not reported again.
func TestCutHangs(t *testing.T) {
	d, _ := dualFileDriver(t, "a.txt")
	src := d.u.lister().Path
	fc := testClip(t)
	impatientClip(t, 150*time.Millisecond)
	release := fc.holdOpen()
	d.key("X", key.ModShortcut)
	d.waitFor("dialog", func() bool { return d.u.dlg.IsOpen() })
	release()
	d.waitFor("cut", func() bool { return d.u.cut.has(filepath.Join(src, "a.txt")) })
	d.frame()
	d.key(key.NameEscape, 0)
	d.waitFor("closed", func() bool { return !d.u.dlg.IsOpen() })
	d.settleFocus()

	osClip = failClip{fc}
	defer func() { osClip = fc }()
	release = fc.holdOpen()
	d.key("X", key.ModShortcut)
	d.waitFor("dialog", func() bool { return d.u.dlg.IsOpen() })
	release()
	d.waitFor("free", func() bool { return !clipBusy() })
	d.settle()
	if len(d.u.dlgQueue) != 0 {
		t.Fatalf("reported again: %q", d.u.dlgQueue[0].d.Text)
	}
}

// A cut pasted while the clipboard then hangs is cleared when it is free.
func TestClearClipLate(t *testing.T) {
	fc := testClip(t)
	impatientClip(t, 50*time.Millisecond)
	fc.WriteFiles([]string{"x"}, true)
	release := fc.holdOpen()
	seq := fc.Sequence()
	clipJobs.add(&clipCall{run: func() func(bool) { osClip.ReadFiles(); return nil }, failed: func() {}})
	time.Sleep(2 * clipPatience)
	clearClip(seq)
	release()
	for t0 := time.Now(); fc.Available().Files; time.Sleep(2 * time.Millisecond) {
		if time.Since(t0) > 3*time.Second {
			t.Fatal("not cleared")
		}
	}
}
