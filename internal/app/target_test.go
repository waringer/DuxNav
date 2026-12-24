package app

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// jobMarksFake are the entries some job uses, and the questions about them.
type jobMarksFake struct {
	busy        map[string]bool
	seq         uint64
	single, all int // calls of JobBusy and JobsBusy
}

func (f *jobMarksFake) use(l *Lister, together bool) {
	l.JobBusy = func(name string) bool { f.single++; return f.busy[name] }
	if !together {
		return
	}
	l.JobSeq = func() uint64 { return f.seq }
	l.JobsBusy = func(n int, name func(i int) string) []bool {
		f.all++
		var out []bool
		for i := range n {
			if f.busy[name(i)] {
				if out == nil {
					out = make([]bool, n)
				}
				out[i] = true
			}
		}
		return out
	}
}

// TestBusyTogether: asking the jobs for many entries at once selects the
// same as asking for each.
func TestBusyTogether(t *testing.T) {
	for seed := range uint64(300) {
		var got [2]string
		for i := range got {
			r := rand.New(rand.NewPCG(seed, 5))
			l := randomLister(r)
			var ghosts []vfs.Entry
			for range r.IntN(30) {
				ghosts = append(ghosts, randomEntry(r, 400+r.IntN(100)))
			}
			l.SetPlaceholders(1, ghosts)
			f := &jobMarksFake{busy: map[string]bool{}}
			for k := range 500 {
				if r.IntN(4) == 0 {
					f.busy[randomEntry(r, k).Name] = true
				}
			}
			f.use(l, i == 1)
			for range 12 {
				n := l.Len()
				if n == 0 {
					break
				}
				a, b := r.IntN(n), r.IntN(n)
				switch r.IntN(7) {
				case 0:
					l.SelectAll()
				case 1:
					l.InvertSelection()
				case 2:
					l.Click(a, false, false)
					l.Click(b, r.IntN(2) == 0, true)
				case 3:
					p, _ := ParsePattern("*1*")
					l.SelectPattern(p, r.IntN(2) == 0)
				case 4:
					l.SelectNames(map[string]bool{l.Entry(a).Name: true, l.Entry(b).Name: true})
				case 5:
					l.BeginBand(r.IntN(2) == 0, r.IntN(2) == 0)
					l.SetBand(a, b)
					l.SetBand(a, r.IntN(n))
					l.EndBand(a, b)
				case 6:
					l.ClearSelection()
				}
				got[i] += fmt.Sprintln(l.SelectedNames(), l.SelFiles, l.SelDirs, l.Cursor, l.SelectedUpTo(2))
			}
			if i == 1 && l.Len() > busyFew && f.all == 0 {
				t.Fatalf("seed %d: never asked together", seed)
			}
		}
		if got[0] != got[1] {
			t.Fatalf("seed %d\neach:\n%s\ntogether:\n%s", seed, got[0], got[1])
		}
	}
}

// TestManyAskedOnce: a large selection asks the jobs once, not per entry.
func TestManyAskedOnce(t *testing.T) {
	l := newMemLister(pendingFiles(3000))
	f := &jobMarksFake{}
	f.use(l, true)
	all := l.view
	for what, do := range map[string]func(){
		"all":     l.SelectAll,
		"invert":  l.InvertSelection,
		"names":   func() { l.SelectAll(); f.all--; l.SelectedNames() },
		"range":   func() { l.Click(0, false, false); f.single = 0; l.Click(len(all)-1, false, true) },
		"pattern": func() { p, _ := ParsePattern("*"); l.SelectPattern(p, true) },
		"band":    func() { l.BeginBand(false, false); l.SetBand(0, len(all)-1); l.EndBand(0, 0) },
	} {
		f.single, f.all = 0, 0
		do()
		if f.single > 0 || f.all != 1 {
			t.Errorf("%s: asked %d times for one, %d times for many", what, f.single, f.all)
		}
	}
}

// TestDeselectBusy: entries that got busy after they were selected can be
// deselected.
func TestDeselectBusy(t *testing.T) {
	l := newMemLister(pendingFiles(100))
	f := &jobMarksFake{busy: map[string]bool{}}
	f.use(l, true)
	l.SelectAll()
	for pos := range l.Len() {
		f.busy[l.Entry(pos).Name] = true
	}
	p, _ := ParsePattern("*")
	if l.SelectPattern(p, false); l.SelFiles != 0 {
		t.Fatalf("%d still selected", l.SelFiles)
	}
}

// TestHasTarget: as the names a command would work on, also while jobs use
// all or some of the selection.
func TestHasTarget(t *testing.T) {
	free := 0
	big := func(e *vfs.Entry) bool { return e.Size > 5 }
	for seed := range uint64(2000) {
		r := rand.New(rand.NewPCG(seed, 9))
		l := randomLister(r)
		l.ClearSelection()
		f := &jobMarksFake{busy: map[string]bool{}}
		f.use(l, r.IntN(2) == 0)
		if n := l.Len(); n > 0 {
			l.Click(r.IntN(n), false, false)
			switch r.IntN(4) {
			case 0:
				l.SelectAll()
			case 1:
				l.ClearSelection()
			case 2:
				l.Click(r.IntN(n), true, true)
			}
			l.MoveCursor(r.IntN(n), true, false) // also to an entry not selected
		}
		for range 6 {
			share := r.IntN(3) // of 2: how many are busy
			for pos := range l.Len() {
				f.busy[l.Entry(pos).Name] = r.IntN(2) < share
			}
			f.seq++
			l.free.next = time.Time{} // not the pace: TestHasTargetPaced
			names := l.SelectedNames()
			if len(names) == 0 {
				if e, ok := l.CursorEntry(); ok && !l.Busy(l.Cursor) {
					names = []string{e.Name}
				}
			}
			for range 2 { // the second time from memory
				if got := l.HasTarget(); got != (len(names) > 0) {
					t.Fatalf("seed %d: %v with %q", seed, got, names)
				}
			}
			want := slices.ContainsFunc(names, func(n string) bool { return big(l.Entry(l.IndexOf(n))) })
			if got := l.HasTargetWith(big); got != want {
				t.Fatalf("seed %d: large ones %v, want %v in %q", seed, got, want, names)
			}
			if len(names) > 0 {
				free++
			}
		}
	}
	if free < 1000 || free > 11000 {
		t.Fatalf("%d of 12000 with a target", free)
	}
}

// TestHasTargetCheap: asked every frame, the jobs are not asked for the
// whole selection, neither if the first entries are free nor again if none
// is and nothing changed.
func TestHasTargetCheap(t *testing.T) {
	l := newMemLister(pendingFiles(3000))
	f := &jobMarksFake{busy: map[string]bool{}}
	f.use(l, true)
	l.SelectAll()
	ask := func(want bool) {
		t.Helper()
		f.single, f.all = 0, 0
		if l.HasTarget() != want {
			t.Fatalf("want %v", want)
		}
	}
	ask(true)
	if f.all > 0 || f.single > busyFew {
		t.Errorf("free: asked %d and %d times", f.single, f.all)
	}
	for pos := range l.Len() {
		f.busy[l.Entry(pos).Name] = true
	}
	f.seq++
	ask(false)
	if f.all == 0 || f.all > 5 {
		t.Errorf("busy: asked %d times for many", f.all)
	}
	l.free.next = time.Time{} // not the pace
	ask(false)
	if f.all > 0 || f.single > 1 { // the cursor
		t.Errorf("busy again: asked %d and %d times", f.single, f.all)
	}
}

// TestHasTargetPaced: while the jobs change all the time, a selection they
// use whole is searched again only after a while, and then a redraw comes;
// a new selection counts at once.
func TestHasTargetPaced(t *testing.T) {
	l := newMemLister(pendingFiles(100))
	f := &jobMarksFake{busy: map[string]bool{}}
	f.use(l, true)
	for pos := range l.Len() {
		f.busy[l.Entry(pos).Name] = true
	}
	l.setAll(l.view[:50], true)
	redraw := make(chan struct{}, 10)
	l.invalidate = func() { redraw <- struct{}{} }
	if l.HasTarget() {
		t.Fatal("busy ones count")
	}
	l.free.next = time.Now().Add(50 * time.Millisecond)
	delete(f.busy, l.Entry(3).Name)
	f.seq++
	for range 2 { // a single redraw all the same
		if l.HasTarget() {
			t.Fatal("searched at once")
		}
	}
	select {
	case <-redraw:
	case <-time.After(5 * time.Second):
		t.Fatal("no redraw")
	}
	if !l.HasTarget() {
		t.Fatal("still not found")
	}
	if len(redraw) > 0 {
		t.Error("more than one redraw")
	}

	f.busy[l.Entry(3).Name] = true
	f.seq++
	l.HasTarget()
	l.free.next = time.Now().Add(time.Hour)
	delete(f.busy, l.Entry(70).Name)
	f.seq++
	l.setSelected(l.view[70], true)
	if !l.HasTarget() {
		t.Fatal("a new selection waits")
	}
}
