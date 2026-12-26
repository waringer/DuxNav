package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs"
)

// foldText shows the groups of l with their visible rows, the collapsed
// ones with their count.
func foldText(l *Lister) string {
	var gs []string
	for _, g := range l.Groups() {
		s := g.Label + ":"
		if g.Collapsed {
			s = g.Label + "+" + string(rune('0'+g.N))
		} else {
			for i := range g.N {
				s += " " + l.Entry(g.First+i).Name
			}
		}
		gs = append(gs, s)
	}
	return strings.Join(gs, " | ")
}

// newFoldLister is grouped by extension: jpg b d | log e | txt a c.
func newFoldLister() *Lister {
	l := newMemLister([]vfs.Entry{{Name: "a.txt"}, {Name: "b.jpg"}, {Name: "c.txt"}, {Name: "d.jpg"}, {Name: "e.log"}})
	l.SetGroup(GroupBy(ByExt))
	return l
}

func checkFold(t *testing.T, what string, l *Lister, want string) {
	t.Helper()
	if got := foldText(l); got != want {
		t.Fatalf("%s: %s\nwant %s", what, got, want)
	}
}

func checkCursor(t *testing.T, what string, l *Lister, want string) {
	t.Helper()
	if e, ok := l.CursorEntry(); !ok || e.Name != want {
		t.Fatalf("%s: cursor on %v, want %s", what, e, want)
	}
}

// TestCollapse (L1b3): the entries of a collapsed group leave the view and
// the selection but do not count as filtered out; the cursor goes to the
// next visible entry, else to the last one.
func TestCollapse(t *testing.T) {
	l := newFoldLister()
	l.Click(l.IndexOf("e.log"), false, false)
	l.SelectAll()
	l.Collapse("log", true)
	checkFold(t, "log", l, "jpg: b.jpg d.jpg | log+1 | txt: a.txt c.txt")
	checkCursor(t, "log", l, "a.txt")
	if l.Len() != 4 || l.Matching() != 5 || l.FilteredOut() != 0 || l.SelFiles != 4 {
		t.Fatalf("%d rows of %d, %d filtered out, %d selected", l.Len(), l.Matching(), l.FilteredOut(), l.SelFiles)
	}
	l.ClearSelection()
	l.SelectAll()
	if got := l.SelectedNames(); slices.Contains(got, "e.log") || len(got) != 4 {
		t.Fatalf("select all: %v", got)
	}
	l.Collapse("txt", true)
	checkCursor(t, "the last group", l, "d.jpg")
	l.Collapse("jpg", true)
	checkFold(t, "all", l, "jpg+2 | log+1 | txt+2")
	if _, ok := l.CursorEntry(); ok || l.Len() != 0 || l.SelFiles != 0 {
		t.Fatalf("all collapsed: %d rows, %d selected", l.Len(), l.SelFiles)
	}
	l.CollapseAll(false)
	checkFold(t, "expanded", l, "jpg: b.jpg d.jpg | log: e.log | txt: a.txt c.txt")
	checkCursor(t, "expanded", l, "d.jpg")
	l.CollapseAll(true)
	if l.AnyGroup(false) || !l.AnyGroup(true) {
		t.Fatal("CollapseAll left a group")
	}
	l.Collapse("txt", false)
	checkFold(t, "one expanded", l, "jpg+2 | log+1 | txt: a.txt c.txt")
	checkCursor(t, "one expanded", l, "a.txt")
}

// TestReopen: the group collapsed at the cursor opens again with the cursor
// where it was, until the cursor is moved.
func TestReopen(t *testing.T) {
	l := newFoldLister()
	l.Click(l.IndexOf("d.jpg"), false, false)
	l.CollapseAtCursor()
	checkFold(t, "collapsed", l, "jpg+2 | log: e.log | txt: a.txt c.txt")
	checkCursor(t, "collapsed", l, "e.log")
	if !l.CanReopen() {
		t.Fatal("cannot reopen")
	}
	l.Reopen()
	checkFold(t, "reopened", l, "jpg: b.jpg d.jpg | log: e.log | txt: a.txt c.txt")
	checkCursor(t, "reopened", l, "d.jpg")
	l.CollapseAtCursor()
	l.MoveCursor(2, false, false)
	if l.CanReopen() {
		t.Fatal("reopens after the cursor moved")
	}
}

// TestCollapseChanges: changes of the watcher keep groups collapsed, also
// one that comes, goes or gets its entry back; the filter and the sort too.
func TestCollapseChanges(t *testing.T) {
	l := newFoldLister()
	l.Click(l.IndexOf("a.txt"), false, false)
	l.Collapse("jpg", true)
	l.applyChanges([]watchItem{foundItem("a.jpg", vfs.Entry{Name: "a.jpg"}), {name: "d.jpg"}, {name: "b.jpg"}, foundItem("b.log", vfs.Entry{Name: "b.log"})})
	checkFold(t, "changes", l, "jpg+1 | log: b.log e.log | txt: a.txt c.txt")
	checkCursor(t, "changes", l, "a.txt")
	l.applyChanges([]watchItem{{name: "a.jpg"}})
	checkFold(t, "group gone", l, "log: b.log e.log | txt: a.txt c.txt")
	l.applyChanges([]watchItem{foundItem("z.jpg", vfs.Entry{Name: "z.jpg"})})
	checkFold(t, "group back", l, "jpg+1 | log: b.log e.log | txt: a.txt c.txt")
	l.compact()
	checkFold(t, "compacted", l, "jpg+1 | log: b.log e.log | txt: a.txt c.txt")
	l.SetSortSpec(SortSpec{Key: ByName, Desc: true})
	checkFold(t, "sorted", l, "jpg+1 | log: e.log b.log | txt: c.txt a.txt")
	l.SetView(ViewList)
	if l.Len() != 5 {
		t.Fatalf("List shows %d rows", l.Len())
	}
	l.SetView(ViewDetails)
	checkFold(t, "back in Details", l, "jpg+1 | log: e.log b.log | txt: c.txt a.txt")
	l.SetGroup(GroupBy(ByType))
	if l.AnyGroup(true) {
		t.Fatal("collapsed by another column")
	}
	l.SetGroup(GroupBy(ByExt))
	if l.AnyGroup(true) {
		t.Fatal("still collapsed after another column")
	}
}

// TestCollapseShow: an entry that is to be shown opens its group, and only
// that one.
func TestCollapseShow(t *testing.T) {
	l := newFoldLister()
	l.CollapseAll(true)
	l.SelectWhenAppears([]string{"d.jpg"})
	checkFold(t, "awaited", l, "jpg: b.jpg d.jpg | log+1 | txt+2")
	checkCursor(t, "awaited", l, "d.jpg")
	if got := l.SelectedNames(); !slices.Equal(got, []string{"d.jpg"}) {
		t.Fatalf("selected %v", got)
	}
	l.ShowRenamed("e.log", true, true)
	checkFold(t, "renamed", l, "jpg: b.jpg d.jpg | log: e.log | txt+2")
	checkCursor(t, "renamed", l, "e.log")
}

// TestCollapseLoad: a refresh keeps groups collapsed, Reveal opens the one
// of its entry, another folder has all of them open.
func TestCollapseLoad(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, "a.txt", "b.jpg", "c.txt")
	h := newHarness(t)
	l := h.l
	l.Navigate(dir)
	h.settle(t)
	l.SetGroup(GroupBy(ByExt))
	l.Collapse("txt", true)
	l.Refresh()
	h.settle(t)
	checkFold(t, "refresh", l, "jpg: b.jpg | txt+2")
	checkCursor(t, "refresh", l, "b.jpg")
	l.Reveal(l.Join("c.txt"))
	h.settle(t)
	checkFold(t, "reveal", l, "jpg: b.jpg | txt: a.txt c.txt")
	checkCursor(t, "reveal", l, "c.txt")
	l.Collapse("txt", true)
	l.Navigate(t.TempDir())
	h.settle(t)
	l.Navigate(dir)
	h.settle(t)
	checkFold(t, "back", l, "jpg: b.jpg | txt: a.txt c.txt")
}

func writeFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o666); err != nil {
			t.Fatal(err)
		}
	}
}

// TestCollapseMoves: a selected entry with the cursor that changes into one
// of a collapsed group is deselected, and the group stays collapsed, also
// if it is the cursor of a refresh.
func TestCollapseMoves(t *testing.T) {
	l := newFoldLister()
	l.Collapse("jpg", true)
	l.Click(l.IndexOf("c.txt"), false, false)
	it := foundItem("x.jpg", vfs.Entry{Name: "x.jpg"})
	it.from = "c.txt"
	l.applyChanges([]watchItem{{name: "c.txt"}, it})
	checkFold(t, "moved", l, "jpg+3 | log: e.log | txt: a.txt")
	if l.SelFiles != 0 || l.SelectedSet() != nil {
		t.Fatalf("selected %v", l.SelectedSet())
	}
	if _, ok := l.CursorEntry(); !ok {
		t.Fatal("no cursor")
	}
	l.wantSelect, l.wantRow, l.keepSel = "x.jpg", 0, true // as Refresh leaves them
	l.Update()
	checkFold(t, "refreshed", l, "jpg+3 | log: e.log | txt: a.txt")
	checkCursor(t, "refreshed", l, "e.log")
}

// An anchor not consumed yet (F27a) does not hold for a later scroll to the
// cursor, but stays where the list does not scroll.
func TestAnchoredScroll(t *testing.T) {
	l := newFoldLister()
	for _, tc := range []struct {
		what string
		f    func()
		held bool
	}{
		{"click", func() { l.Click(l.IndexOf("c.txt"), false, false) }, false},
		{"sorted", func() { l.SetSort(ByName) }, false},
		{"collapse", func() { l.Collapse("jpg", true) }, true},
		{"expand all", func() { l.CollapseAll(false) }, false},
	} {
		l.ScrollTo, l.ScrollAnchor, l.Anchored = 9, -5, true
		tc.f()
		if l.Anchored != tc.held || tc.held != (l.ScrollTo == 9) {
			t.Errorf("%s: scroll to %d, anchored %v", tc.what, l.ScrollTo, l.Anchored)
		}
	}
}
