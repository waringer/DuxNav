package app

import (
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs"
)

// TestListerBusy: entries a job uses (JobBusy) and placeholders cannot be
// selected in any way, but the cursor goes to them; an entry selected before
// it got busy stays selected (also across a watcher update) but is left out
// of SelectedNames until the job is done with it.
func TestListerBusy(t *testing.T) {
	l := newMemLister([]vfs.Entry{{Name: "a.txt", Size: 1}, {Name: "b.txt", Size: 1}, {Name: "c.txt", Size: 1}})
	busy := map[string]bool{"b.txt": true}
	l.JobBusy = func(name string) bool { return busy[name] }
	l.SetPlaceholders(1, []vfs.Entry{{Name: "d.txt"}})
	if got := viewNames(l); !slices.Equal(got, []string{"a.txt", "b.txt", "c.txt", "d.txt"}) {
		t.Fatalf("view %v", got)
	}
	sel := func(what string) {
		t.Helper()
		if got := l.SelectedNames(); !slices.Equal(got, []string{"a.txt", "c.txt"}) && len(got) != 0 {
			t.Errorf("%s: selected %v", what, got)
		}
		for _, n := range []string{"b.txt", "d.txt"} {
			if l.IsSelected(l.IndexOf(n)) {
				t.Errorf("%s: %s selected", what, n)
			}
		}
	}

	l.Click(1, false, false)
	if l.Cursor != 1 || len(l.SelectedNames()) != 0 {
		t.Errorf("click: cursor %d selected %v", l.Cursor, l.SelectedNames())
	}
	sel("click")
	l.Click(3, true, false)
	sel("ctrl click")
	l.Click(0, false, false)
	l.Click(3, false, true)
	sel("shift click")
	l.ClearSelection()
	l.SelectAll()
	sel("select all")
	l.ClearSelection()
	l.InvertSelection()
	sel("invert")
	l.ClearSelection()
	p, _ := ParsePattern("*.txt")
	l.SelectPattern(p, true)
	sel("pattern")
	l.ClearSelection()
	l.SelectNames(map[string]bool{"b.txt": true, "d.txt": true})
	sel("names")
	l.MoveCursor(1, false, false)
	l.ToggleAtCursor()
	sel("toggle")
	l.BeginBand(false, false)
	l.SetBand(0, 3)
	l.EndBand(0, 3)
	sel("band")
	if len(l.SelectedNames()) != 2 {
		t.Errorf("band: selected %v", l.SelectedNames())
	}

	// Selected before it got busy: kept, but not for commands.
	busy["a.txt"] = true
	if !l.IsSelected(0) || !slices.Equal(l.SelectedNames(), []string{"c.txt"}) || !l.Busy(0) {
		t.Errorf("busy later: selected %v names %v busy %v", l.IsSelected(0), l.SelectedNames(), l.Busy(0))
	}
	l.InvertSelection() // leaves busy entries alone
	if !l.IsSelected(0) {
		t.Error("invert deselected a busy entry")
	}
	l.InvertSelection()
	l.applyChanges([]watchItem{{name: "a.txt", entry: vfs.Entry{Name: "a.txt", Size: 2}, exists: true}})
	if !l.IsSelected(l.IndexOf("a.txt")) {
		t.Error("the watcher dropped the selection of a busy entry")
	}
	delete(busy, "a.txt")
	if !slices.Equal(l.SelectedNames(), []string{"a.txt", "c.txt"}) {
		t.Errorf("done: selected %v", l.SelectedNames())
	}
}
