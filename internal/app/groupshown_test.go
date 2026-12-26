package app

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// newDateFoldLister is grouped by the date of change, at a fixed time:
// Today new | Older old, both collapsed.
func newDateFoldLister(t *testing.T) (l *Lister, today int64) {
	t.Helper()
	now := time.Date(2026, 6, 17, 12, 0, 0, 0, time.Local)
	fixNow(t, now)
	today = now.Unix()
	l = newMemLister([]vfs.Entry{{Name: "new", ModTime: today}, {Name: "old", ModTime: 1}})
	l.SetGroup(GroupBy(ByModified))
	l.CollapseAll(true)
	checkFold(t, "collapsed", l, "Today+1 | Older+1")
	return l, today
}

// TestShownKeepsVisible (L1b6): the result of a job is selected as soon as
// its placeholder is there, which has no date. The real entry then opens
// its group instead of going into a collapsed one; so does a date that
// comes after that. Other entries open nothing.
func TestShownKeepsVisible(t *testing.T) {
	l, today := newDateFoldLister(t)
	l.fs = statFS{"x": {Name: "x", ModTime: today}}
	l.SetPlaceholders(1, []vfs.Entry{{Name: "x"}})
	l.SelectWhenAppears([]string{"x"})
	l.SetPlaceholders(2, nil) // the job is done
	deadline := time.Now().Add(10 * time.Second)
	for len(l.ghosts) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("not resolved")
		}
		l.Update()
		time.Sleep(time.Millisecond)
	}
	shown := func(what, want string) {
		t.Helper()
		checkFold(t, what, l, want)
		checkCursor(t, what, l, "x")
		if got := l.SelectedNames(); !slices.Equal(got, []string{"x"}) {
			t.Fatalf("%s: selected %v", what, got)
		}
	}
	shown("resolved", "Today: new x | Older+1")
	l.applyChanges([]watchItem{foundItem("y", vfs.Entry{Name: "y", ModTime: 1})})
	shown("another entry", "Today: new x | Older+2")
	l.applyChanges([]watchItem{foundItem("x", vfs.Entry{Name: "x", ModTime: 2})})
	shown("its date came later", "Today: new | Older: old x y")

	// Collapsed by the user or too late: it stays collapsed.
	l.Collapse("Older", true)
	l.applyChanges([]watchItem{foundItem("x", vfs.Entry{Name: "x", ModTime: 3})})
	checkFold(t, "collapsed by the user", l, "Today: new | Older+3")
	l.Collapse("Today", true)
	l.SelectWhenAppears([]string{"x"})
	checkFold(t, "shown again", l, "Today+1 | Older: old x y")
	l.shown.until = time.Time{}
	l.applyChanges([]watchItem{foundItem("x", vfs.Entry{Name: "x", ModTime: today})})
	checkFold(t, "too late", l, "Today+2 | Older: old y")
}

// TestShownRenamed (L1b6): the same for an entry renamed.
func TestShownRenamed(t *testing.T) {
	l, today := newDateFoldLister(t)
	l.ShowRenamed("old", true, true)
	checkFold(t, "renamed", l, "Today+1 | Older: old")
	l.applyChanges([]watchItem{foundItem("old", vfs.Entry{Name: "old", ModTime: today})})
	checkFold(t, "changed", l, "Today: new old")
	checkCursor(t, "changed", l, "old")
}

// TestExposeNames (L1b6): an awaited entry opens its group also under
// another spelling and if it comes later; one the filter hides does not.
func TestExposeNames(t *testing.T) {
	l := newFoldLister()
	l.CollapseAll(true)
	l.SelectWhenAppears([]string{spelled("d.jpg", "D.JPG"), "z.log"})
	want := "jpg: b.jpg d.jpg | log+1 | txt+2"
	checkFold(t, "one is missing", l, want)
	l.Update()
	checkFold(t, "again", l, want)
	l.applyChanges([]watchItem{foundItem(spelled("z.log", "Z.log"), vfs.Entry{Name: spelled("z.log", "Z.log")})})
	l.Update()
	if l.Awaiting() || l.SelFiles != 2 || !l.AnyGroup(false) || l.IndexOf("z.log") < 0 {
		t.Fatalf("it came: awaiting %v, %s, selected %v", l.Awaiting(), foldText(l), l.SelectedNames())
	}

	// Nothing new in the list, but another name.
	l = newFoldLister()
	l.CollapseAll(true)
	l.SelectWhenAppears([]string{"nope"})
	l.SelectWhenAppears([]string{"d.jpg"})
	checkFold(t, "another name", l, want)
	l.ShowRenamed("nope", false, false)
	l.ShowRenamed("e.log", false, false)
	checkFold(t, "another renamed", l, "jpg: b.jpg d.jpg | log: e.log | txt+2")

	l = newFoldLister()
	l.SetFilter("a")
	l.CollapseAll(true)
	l.SelectWhenAppears([]string{"c.txt"}) // hidden, but its group is not
	checkFold(t, "hidden", l, "txt+1")
}

// BenchmarkAwait: an Update while an entry is awaited that does not come,
// with all groups collapsed.
func BenchmarkAwait(b *testing.B) {
	es := make([]vfs.Entry, 1_000_000)
	for i := range es {
		es[i] = vfs.Entry{Name: fmt.Sprintf("file%07d.ex%d", i, i%40)}
	}
	l := newMemLister(es)
	l.SetGroup(GroupBy(ByExt))
	for l.Sorting {
		l.Update()
		time.Sleep(time.Millisecond)
	}
	l.CollapseAll(true)
	l.SelectWhenAppears([]string{"missing"})
	for b.Loop() {
		l.awaitUntil = time.Now().Add(time.Hour)
		l.Update()
	}
}
