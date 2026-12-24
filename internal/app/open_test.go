package app

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// openRecorder replaces openFile: it records the paths and waits for a value
// in answer, the result.
type openRecorder struct {
	mu     sync.Mutex
	paths  []string
	answer chan error
}

func recordOpens(t *testing.T) *openRecorder {
	t.Helper()
	r := &openRecorder{answer: make(chan error)}
	old := openFile
	t.Cleanup(func() { openFile = old })
	openFile = func(p string) error {
		r.mu.Lock()
		r.paths = append(r.paths, p)
		r.mu.Unlock()
		return <-r.answer
	}
	return r
}

func (r *openRecorder) opened() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.paths)
}

// impatient lets the steps before opening take d.
func impatient(t *testing.T, d time.Duration) {
	t.Helper()
	old := openPatience
	if old < 5*time.Second || old > 15*time.Second {
		t.Errorf("patience %v", old)
	}
	t.Cleanup(func() { openPatience = old })
	openPatience = d
}

// heldLink replaces linkedDir: it waits for the value to return.
func heldLink(t *testing.T) (answer chan string, asked chan struct{}) {
	t.Helper()
	answer, asked = make(chan string), make(chan struct{}, 10)
	old := linkedDir
	t.Cleanup(func() { linkedDir = old })
	linkedDir = func(string) (string, error) { asked <- struct{}{}; return <-answer, nil }
	return answer, asked
}

func (l *Lister) noneOpening() bool { _, _, ok := l.Unopened(); return !ok }

// A file that is being opened is not opened again until the system has
// answered; another one is, and the oldest is the one reported.
func TestActivateOnce(t *testing.T) {
	r := recordOpens(t)
	root := makeTree(t, 2)
	h := newHarness(t)
	l := h.l
	l.Navigate(root)
	h.settle(t)
	a, b := l.IndexOf("file0.txt"), l.IndexOf("file1.txt")
	t0 := time.Now()
	for range 5 {
		l.Activate(a)
	}
	h.waitFor(t, "opened", func() bool { return len(r.opened()) == 1 })
	l.Activate(b)
	h.waitFor(t, "other opened", func() bool { return len(r.opened()) == 2 })
	time.Sleep(50 * time.Millisecond)
	if got := r.opened(); !slices.Equal(got, []string{l.Join("file0.txt"), l.Join("file1.txt")}) {
		t.Fatalf("opened %q", got)
	}
	p, start, ok := l.Unopened()
	if !ok || p != l.Join("file0.txt") || start.Before(t0) || start.After(time.Now()) {
		t.Fatalf("unopened %q %v %v", p, start, ok)
	}
	// Also after moving on; another location does not end it.
	l.Navigate(filepath.Join(root, "alpha"))
	h.settle(t)
	if l.noneOpening() {
		t.Fatal("ended by navigating")
	}
	r.answer <- errors.New("first")
	r.answer <- errors.New("second")
	h.waitFor(t, "answered", l.noneOpening)
	h.waitFor(t, "message", func() bool { return strings.HasPrefix(l.Message, "Cannot open file") })
	l.Message = ""

	// Answered: it opens again.
	l.Navigate(root)
	h.settle(t)
	l.Activate(l.IndexOf("file0.txt"))
	r.answer <- nil
	h.waitFor(t, "answered again", l.noneOpening)
	if n := len(r.opened()); n != 3 || l.Message != "" {
		t.Fatalf("%d opened, message %q", n, l.Message)
	}
}

// If finding out where a shortcut leads takes too long, that is reported,
// and the late answer neither opens the file nor enters a folder.
func TestActivateLateShortcut(t *testing.T) {
	for _, toDir := range []bool{false, true} {
		r := recordOpens(t)
		close(r.answer)
		answer, asked := heldLink(t)
		impatient(t, 100*time.Millisecond)
		root := makeTree(t, 0)
		if err := os.WriteFile(filepath.Join(root, "x.lnk"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		h := newHarness(t)
		l := h.l
		l.Navigate(root)
		h.settle(t)
		l.Activate(l.IndexOf("x.lnk"))
		<-asked
		if l.noneOpening() {
			t.Fatal("not shown as being opened")
		}
		h.waitFor(t, "message", func() bool { return l.Message == "Cannot open x.lnk: Windows is not responding" })
		h.waitFor(t, "ended", l.noneOpening)
		dir := ""
		if toDir {
			dir = filepath.Join(root, "alpha")
		}
		answer <- dir
		time.Sleep(50 * time.Millisecond)
		h.settle(t)
		if got := r.opened(); len(got) != 0 || l.Path != root {
			t.Fatalf("late answer %q: opened %q, path %q", dir, got, l.Path)
		}
		openPatience = 10 * time.Second // for the check of the next round
	}
}

// A shortcut to a folder answered in time is not followed once the lister
// has moved on.
func TestActivateShortcutMovedOn(t *testing.T) {
	answer, asked := heldLink(t)
	root := makeTree(t, 0)
	if err := os.WriteFile(filepath.Join(root, "x.lnk"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t)
	l := h.l
	l.Navigate(root)
	h.settle(t)
	l.Activate(l.IndexOf("x.lnk"))
	<-asked
	beta := filepath.Join(root, "beta")
	l.Navigate(beta)
	h.settle(t)
	answer <- filepath.Join(root, "alpha")
	h.waitFor(t, "ended", l.noneOpening)
	h.settle(t)
	if l.Path != beta || l.Message != "" {
		t.Fatalf("path %q, message %q", l.Path, l.Message)
	}
}

// OpenPath gives up the same way; a file opens once it is known to be one.
func TestOpenPathLate(t *testing.T) {
	r := recordOpens(t)
	close(r.answer)
	answer, _ := heldLink(t)
	impatient(t, 100*time.Millisecond)
	root := makeTree(t, 1)
	lnk := filepath.Join(root, "x.lnk")
	if err := os.WriteFile(lnk, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if dir, err := OpenPath(lnk, true); dir != "" || !errors.Is(err, ErrNotResponding) {
		t.Fatalf("%q, %v", dir, err)
	}
	answer <- ""
	time.Sleep(50 * time.Millisecond)
	if got := r.opened(); len(got) != 0 {
		t.Fatalf("opened %q", got)
	}
	// In time: the answer comes at once, but the Stat before it may take a
	// while on a slow runner (ARM64 CI), so not with the short patience.
	openPatience = 10 * time.Second
	go func() { answer <- "" }()
	if dir, err := OpenPath(lnk, true); dir != "" || err != nil || !slices.Equal(r.opened(), []string{lnk}) {
		t.Fatalf("in time: %q, %v, opened %q", dir, err, r.opened())
	}
	// The call of the system itself has no limit.
	openPatience = 100 * time.Millisecond
	openFile = func(string) error { time.Sleep(3 * openPatience); return nil }
	if _, err := OpenPath(filepath.Join(root, "file0.txt"), true); err != nil {
		t.Fatal(err)
	}
}

// Programs may be started several times at once (once false).
func TestBeginOpenTwice(t *testing.T) {
	l := newHarness(t).l
	end1, ok1 := l.BeginOpen("x.exe", false)
	end2, ok2 := l.BeginOpen("x.exe", false)
	if _, ok := l.BeginOpen(spelled("x.exe", "X.EXE"), true); !ok1 || !ok2 || ok {
		t.Fatalf("%v %v %v", ok1, ok2, ok)
	}
	end1()
	if l.noneOpening() {
		t.Fatal("both ended")
	}
	end2()
	if !l.noneOpening() {
		t.Fatal("not ended")
	}
}
