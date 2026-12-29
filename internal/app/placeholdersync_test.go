package app

import (
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// pendingFiles returns n entries a job has still to create.
func pendingFiles(n int) []vfs.Entry {
	es := make([]vfs.Entry, n)
	for i := range es {
		es[i] = vfs.Entry{Name: fmt.Sprintf("New%06d.txt", i), Size: 1}
	}
	return es
}

// BenchmarkPlaceholders measures the UI goroutine with n placeholders in an
// empty folder: shown first, and compared again after ten were copied.
func BenchmarkPlaceholders(b *testing.B) {
	for _, n := range []int{10_000, 100_000} {
		es := pendingFiles(n)
		g := &ghostList{es: es}
		g.addKeys(nil) // in the background
		b.Run(fmt.Sprintf("first/%d", n), func(b *testing.B) {
			for b.Loop() {
				newMemLister(nil).setPlaceholders(1, es, g.keys)
			}
		})
		b.Run(fmt.Sprintf("again/%d", n), func(b *testing.B) {
			l := newMemLister(nil)
			l.fs = statFS{}
			l.SetPlaceholders(1, es)
			key, left := uint64(1), es
			for b.Loop() {
				if len(left) > n/2 {
					left = left[10:]
				}
				key++
				l.SetPlaceholders(key, left)
			}
		})
	}
}

// syncUntil runs frames of l with key and pending until done is met.
func syncUntil(t *testing.T, l *Lister, key uint64, pending func(string) []vfs.Entry, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("%s: placeholders %v", what, ghostNames(l))
		}
		l.Update()
		l.SyncPlaceholders(key, pending)
		time.Sleep(time.Millisecond)
	}
}

// ghostsAre reports whether l has the placeholders names, for syncUntil.
func ghostsAre(l *Lister, names ...string) func() bool {
	return func() bool { return slices.Equal(ghostNames(l), names) }
}

// reload shows path in l as a finished load of an empty folder does.
func reload(l *Lister, path string) {
	l.switched, l.target = false, loadTarget{path: path}
	l.switchToTarget()
}

// TestSyncPlaceholdersInBackground: a slow question does not stop the UI,
// only one is under way, and the answer for a folder left is dropped.
func TestSyncPlaceholdersInBackground(t *testing.T) {
	l := newMemLister(nil)
	l.fs = statFS{}
	hold := make(chan struct{})
	var asked atomic.Int32
	pending := func(dir string) []vfs.Entry {
		asked.Add(1)
		<-hold
		return []vfs.Entry{{Name: "in " + dir}}
	}
	returned := make(chan struct{})
	go func() {
		defer close(returned)
		for key := range uint64(20) {
			l.Update()
			l.SyncPlaceholders(key+1, pending)
		}
	}()
	select {
	case <-returned:
	case <-time.After(3 * time.Second):
		close(hold)
		t.Fatal("the UI goroutine waited for the jobs")
	}
	for asked.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	if n := asked.Load(); n != 1 {
		t.Fatalf("%d questions at once", n)
	}
	reload(l, "other")
	close(hold)
	seen := false
	syncUntil(t, l, 20, pending, "other folder", func() bool {
		seen = seen || l.IndexOf("in mem") >= 0
		return ghostsAre(l, "in other")()
	})
	if seen {
		t.Error("the answer for the folder left was shown")
	}
}

// TestSyncPlaceholdersRefresh: after a refresh the placeholders are back in
// the same frame, without a question.
func TestSyncPlaceholdersRefresh(t *testing.T) {
	l := newMemLister(nil)
	l.fs = statFS{}
	var asked atomic.Int32
	pending := func(string) []vfs.Entry { asked.Add(1); return []vfs.Entry{{Name: "a"}, {Name: "b"}} }
	syncUntil(t, l, 1, pending, "shown", ghostsAre(l, "a", "b"))
	reload(l, l.Path)
	l.SyncPlaceholders(1, pending)
	if !ghostsAre(l, "a", "b")() || asked.Load() != 1 {
		t.Fatalf("after the refresh: %v, %d questions", ghostNames(l), asked.Load())
	}
}

// TestSyncPlaceholdersHidden: a lister not visible asks nothing, and what
// it knew before is not shown when it is visible again.
func TestSyncPlaceholdersHidden(t *testing.T) {
	l := newMemLister(nil)
	l.fs = statFS{}
	var asked atomic.Int32
	pending := func(string) []vfs.Entry { return []vfs.Entry{{Name: fmt.Sprint(asked.Add(1))}} }
	syncUntil(t, l, 1, pending, "shown", ghostsAre(l, "1"))
	l.Suspend()
	for key := uint64(2); key < 10; key++ {
		l.SyncPlaceholders(key, pending)
		time.Sleep(time.Millisecond)
	}
	if n := asked.Load(); n != 1 {
		t.Fatalf("%d questions, hidden", n)
	}
	l.suspended = false // Resume, which lists the folder anew
	reload(l, l.Path)
	l.SyncPlaceholders(10, pending)
	if got := ghostNames(l); len(got) != 0 {
		t.Fatalf("out of date placeholders %v", got)
	}
	syncUntil(t, l, 10, pending, "visible again", ghostsAre(l, "2"))
}

// TestSyncPlaceholdersPaced: after a question that took long the next one
// waits, a timer wakes the list, and the last state arrives.
func TestSyncPlaceholdersPaced(t *testing.T) {
	l := newMemLister(nil)
	l.fs = statFS{}
	var key atomic.Uint64
	var first, second time.Time // when the first question ended, the second came
	pending := func(string) []vfs.Entry {
		if key.Load() == 1 {
			time.Sleep(20 * time.Millisecond)
			first = time.Now()
		} else if second.IsZero() {
			second = time.Now()
		}
		return []vfs.Entry{{Name: fmt.Sprint(key.Load())}}
	}
	woken := make(chan struct{}, 1)
	l.invalidate = func() {
		select {
		case woken <- struct{}{}:
		default:
		}
	}
	key.Store(1)
	syncUntil(t, l, 1, pending, "first", ghostsAre(l, "1"))
	key.Store(2)
	for !ghostsAre(l, "2")() { // a frame only when the list asks for one
		l.Update()
		l.SyncPlaceholders(2, pending)
		if ghostsAre(l, "2")() {
			break
		}
		select {
		case <-woken:
		case <-time.After(5 * time.Second):
			t.Fatalf("not woken: %v", ghostNames(l))
		}
	}
	if d := second.Sub(first); d < 150*time.Millisecond {
		t.Errorf("asked again after %v", d)
	}
}

// TestSyncPlaceholdersNone: with nothing pending the placeholders go
// without a question, and a late answer does not bring them back.
func TestSyncPlaceholdersNone(t *testing.T) {
	l := newMemLister(nil)
	l.fs = statFS{}
	syncUntil(t, l, 1, func(string) []vfs.Entry { return []vfs.Entry{{Name: "a"}} }, "shown", ghostsAre(l, "a"))
	hold, asked := make(chan struct{}), make(chan struct{})
	l.ghostSync.next = time.Time{}
	l.SyncPlaceholders(2, func(string) []vfs.Entry { close(asked); <-hold; return []vfs.Entry{{Name: "late"}} })
	<-asked
	syncUntil(t, l, 3, nil, "nothing pending", ghostsAre(l))
	close(hold)
	seen := false
	next := func(string) []vfs.Entry { return nil } // another job, elsewhere
	syncUntil(t, l, 4, next, "late answer", func() bool {
		seen = seen || len(ghostNames(l)) > 0
		return l.PlaceholderKey() == 4
	})
	if seen {
		t.Error("the late answer was shown")
	}
}

// TestGhostKeys: the sort keys are computed in the background, once per
// name, and the keys the UI may read do not change.
func TestGhostKeys(t *testing.T) {
	a, b := vfs.Entry{Name: "a10.txt"}, vfs.Entry{Name: "b.txt"}
	one := &ghostList{es: []vfs.Entry{a}}
	one.addKeys(nil)
	two := &ghostList{es: []vfs.Entry{a, b}}
	two.addKeys(one)
	if len(one.keys) != 1 || len(two.keys) != 2 || two.keys[a.Name] != EntryKey(&a) || two.keys[b.Name] != EntryKey(&b) {
		t.Fatalf("keys %v, then %v", one.keys, two.keys)
	}
	l := newMemLister(nil)
	marked := NameKey{s: "marked"}
	l.setPlaceholders(1, one.es, map[string]NameKey{a.Name: marked})
	if l.st.keys[0] != marked {
		t.Error("the key known was not used")
	}
}
