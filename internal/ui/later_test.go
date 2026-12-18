package ui

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/command"
)

// setLaterLimit sets laterLimit for the test.
func setLaterLimit(t *testing.T, d time.Duration) {
	old := laterLimit
	laterLimit = d
	t.Cleanup(func() { laterLimit = old })
}

// laterRecord collects the outcomes a command hands to done.
type laterRecord struct {
	mu   sync.Mutex
	errs []error
}

func (r *laterRecord) done(err error) {
	r.mu.Lock()
	r.errs = append(r.errs, err)
	r.mu.Unlock()
}

func (r *laterRecord) get() []error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]error(nil), r.errs...)
}

// frames renders frames for dur, so posted functions run.
func (d *uiDriver) frames(dur time.Duration) {
	end := time.Now().Add(dur)
	for time.Now().Before(end) {
		d.frame()
		time.Sleep(10 * time.Millisecond)
	}
}

// A check that does not answer in time ends with errNoAnswer; its late
// answer is dropped, act never runs.
func TestLaterTimeout(t *testing.T) {
	setLaterLimit(t, 50*time.Millisecond)
	d := newFileDriver(t, "a.txt")
	var rec laterRecord
	c := &cmdCtx{cmdTarget: d.u.toolbarTarget(), u: d.u, done: rec.done}
	gate := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-gate:
		default:
			close(gate)
		}
	})
	ran := false
	err := c.later(func() (func() error, error) {
		<-gate
		return func() error { ran = true; return nil }, nil
	})
	if !errors.Is(err, errPending) {
		t.Fatalf("later: %v", err)
	}
	d.waitFor("done", func() bool { return len(rec.get()) > 0 })
	var na errNoAnswer
	if errs := rec.get(); !errors.As(errs[0], &na) {
		t.Fatalf("done got %v, want errNoAnswer", errs[0])
	}
	close(gate)
	d.frames(200 * time.Millisecond)
	if ran || len(rec.get()) != 1 {
		t.Fatalf("late answer: act ran %v, done %d times", ran, len(rec.get()))
	}
}

// A check that answers in time runs act; the time limit does not report.
func TestLaterInTime(t *testing.T) {
	setLaterLimit(t, 100*time.Millisecond)
	d := newFileDriver(t, "a.txt")
	var rec laterRecord
	c := &cmdCtx{cmdTarget: d.u.toolbarTarget(), u: d.u, done: rec.done}
	ran := false
	_ = c.later(func() (func() error, error) {
		return func() error { ran = true; return nil }, nil
	})
	d.waitFor("done", func() bool { return len(rec.get()) > 0 })
	d.frames(250 * time.Millisecond)
	if errs := rec.get(); !ran || len(errs) != 1 || errs[0] != nil {
		t.Fatalf("act ran %v, done %v", ran, errs)
	}
}

// act does not run if the tab of the command was closed meanwhile.
func TestLaterTabClosed(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	l := d.u.lister()
	mkdir(t, l.Join("sub"))
	d.waitFor("sub listed", func() bool { return l.IndexOf("sub") >= 0 })
	l.Cursor = l.IndexOf("sub")
	d.runBar("Open NEWTAB BACKGROUND")
	pane := d.u.ws.Panes[d.u.ws.Active]
	if len(pane.Tabs) != 2 {
		t.Fatalf("%d tabs", len(pane.Tabs))
	}
	x := d.u.toolbarTarget()
	x.p.l = pane.Tabs[1]
	var rec laterRecord
	c := &cmdCtx{cmdTarget: x, u: d.u, done: rec.done}
	gate := make(chan struct{})
	ran := false
	_ = c.later(func() (func() error, error) {
		<-gate
		return func() error { ran = true; return nil }, nil
	})
	d.u.closeTab(d.u.ws.Active, 1)
	d.settle()
	close(gate)
	d.waitFor("done", func() bool { return len(rec.get()) > 0 })
	if errs := rec.get(); ran || errs[0] != nil {
		t.Fatalf("act ran %v, done %v", ran, errs)
	}
}

// A sequence whose line does not answer ends with the dialog "Command
// failed"; its button is free again and the late answer starts nothing.
func TestSequenceLaterTimeout(t *testing.T) {
	setLaterLimit(t, 50*time.Millisecond)
	d, root := seqDriver(t, "Copy TO=x", "CreateFolder NAME=y")
	gate := make(chan struct{})
	statPath = func(p string) (os.FileInfo, error) {
		<-gate
		return os.Stat(p)
	}
	t.Cleanup(func() {
		select {
		case <-gate:
		default:
			close(gate)
		}
		statPath = os.Stat
	})
	mkdir(t, filepath.Join(root, "x"))
	key := seqKey{bar: 0, button: 0}
	d.u.runLines(d.gtx(), key, cmdLines{`Copy "` + filepath.Join(root, "a.txt") + `" TO=x`, "CreateFolder NAME=y"})
	d.waitFor("dialog", d.tq().IsOpen)
	if d.tq().Title != "Command failed" {
		t.Fatalf("dialog %q: %s", d.tq().Title, d.tq().Text)
	}
	if len(d.u.seqs) != 0 || d.u.seqRunning(key) {
		t.Fatal("sequence still runs")
	}
	close(gate)
	d.frames(300 * time.Millisecond)
	if exists(filepath.Join(root, "x", "a.txt")) || exists(filepath.Join(root, "y")) {
		t.Fatal("the late answer started something")
	}
}

// Open waits for Windows without a time limit.
func TestOpenNoLimit(t *testing.T) {
	setLaterLimit(t, 50*time.Millisecond)
	d := newFileDriver(t, "a.txt")
	gate := make(chan struct{})
	old := openPath
	openPath = func(path string, open bool) (string, error) {
		<-gate
		return "", nil
	}
	t.Cleanup(func() {
		select {
		case <-gate:
		default:
			close(gate)
		}
		openPath = old
	})
	var rec laterRecord
	file := d.u.lister().Join("a.txt")
	if err := d.u.runCommandOn(d.gtx(), d.u.toolbarTarget(), "Open PATH="+command.Quote(file), rec.done); !errors.Is(err, errPending) {
		t.Fatalf("Open: %v", err)
	}
	d.frames(250 * time.Millisecond)
	if errs := rec.get(); len(errs) != 0 {
		t.Fatalf("done before the answer: %v", errs)
	}
	close(gate)
	d.waitFor("done", func() bool { return len(rec.get()) > 0 })
	if errs := rec.get(); errs[0] != nil {
		t.Fatalf("done %v", errs)
	}
}
