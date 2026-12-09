package ui

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/ui/widget"
)

// Typing in the list opens the filter field with the focus: the filter can
// be edited in the middle, the list keys still work, Tab and Esc give the
// focus back (Rj).
func TestFilterField(t *testing.T) {
	d := newFileDriver(t, "file1.txt", "file2.txt", "fxle.txt", "other.go")
	l := d.u.lister()
	dir := filepath.Join(l.Path, "filedir")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	l.Reload()
	d.settle()
	f := &d.tv().filter

	// The first character goes to the list, the rest to the field.
	d.typeText("f")
	d.typeText("le")
	if !f.Open() || d.tv().listFocused || l.Filter != "fle" || f.Text() != "fle" {
		t.Fatalf("after typing: open %v, list focused %v, filter %q, field %q", f.Open(), d.tv().listFocused, l.Filter, f.Text())
	}
	// Caret two to the left, "i" in the middle: "file".
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameLeftArrow, 0)
	d.typeText("i")
	if l.Filter != "file" || l.Len() != 3 {
		t.Fatalf("edited in the middle: filter %q, %v", l.Filter, viewNamesUI(d))
	}
	// Down moves the list cursor, the field keeps the focus.
	c := l.Cursor
	d.key(key.NameDownArrow, 0)
	if l.Cursor != c+1 || d.tv().listFocused {
		t.Fatalf("down: cursor %d (was %d), list focused %v", l.Cursor, c, d.tv().listFocused)
	}
	// End moves the caret in the field (not the list), Backspace edits.
	d.key(key.NameEnd, 0)
	if l.Cursor != c+1 {
		t.Fatalf("end moved the list cursor to %d", l.Cursor)
	}
	d.key(key.NameDeleteBackward, 0)
	if l.Filter != "fil" {
		t.Fatalf("backspace: filter %q", l.Filter)
	}

	// Tab: the filter stays, the list has the focus; typing appends again.
	d.key(key.NameTab, 0)
	d.frame()
	if !d.tv().listFocused || !f.Open() || l.Filter != "fil" {
		t.Fatalf("tab: list focused %v, open %v, filter %q", d.tv().listFocused, f.Open(), l.Filter)
	}
	d.typeText("e")
	d.frame()
	if l.Filter != "file" || d.tv().listFocused {
		t.Fatalf("typing after tab: filter %q, list focused %v", l.Filter, d.tv().listFocused)
	}

	// Esc clears and closes; the next key goes to the list at once.
	d.key(key.NameEscape, 0)
	d.key("A", key.ModShortcut)
	if f.Open() || l.Filter != "" || l.SelFiles+l.SelDirs != l.Len() {
		t.Fatalf("esc: open %v, filter %q, %d of %d selected", f.Open(), l.Filter, l.SelFiles+l.SelDirs, l.Len())
	}
	if !d.tv().listFocused {
		t.Fatal("esc: list not focused")
	}

	// Enter opens the entry under the cursor: into the folder, the
	// filter goes with the folder and the field closes.
	d.key(key.NameEscape, 0) // clear the selection
	d.typeText("filed")
	d.frame()
	if l.Len() != 1 || l.Entry(l.Cursor).Name != "filedir" {
		t.Fatalf("filter filed: %v cursor %d", viewNamesUI(d), l.Cursor)
	}
	d.key(key.NameReturn, 0)
	d.settle()
	if l.Path != dir || l.Filter != "" || f.Open() || !d.tv().listFocused {
		t.Fatalf("enter: path %q, filter %q, open %v, list focused %v", l.Path, l.Filter, f.Open(), d.tv().listFocused)
	}
}

// The button × of the filter field clears the filter by mouse, as Esc
// does: the field closes and the next key goes to the list.
func TestFilterFieldClear(t *testing.T) {
	d := newFileDriver(t, "file1.txt", "file2.txt", "other.go")
	l := d.u.lister()
	f := &d.tv().filter
	d.typeText("fi")
	d.frame()
	r := f.ClearRect
	if l.Filter != "fi" || r.Empty() {
		t.Fatalf("filter %q, button %v", l.Filter, r)
	}
	// The field lies right above the tabs (and the status bar).
	p := d.u.pane(0)
	top := p.pv.tabsRect.Min.Y - r.Dy()
	d.click(widget.Center(r.Add(d.u.paneOrigin[0]).Add(image.Pt(0, top))))
	d.frame()
	if f.Open() || l.Filter != "" || l.Len() != 3 {
		t.Fatalf("after ×: open %v, filter %q, %v", f.Open(), l.Filter, viewNamesUI(d))
	}
	d.key("A", key.ModShortcut)
	if !d.tv().listFocused || l.SelFiles != 3 {
		t.Fatalf("after ×: list focused %v, %d selected", d.tv().listFocused, l.SelFiles)
	}
}

// Filter CLEAR clears the quick filter too, its field closes; with only a
// quick filter the tab menu offers "Clear filter".
func TestFilterClearQuick(t *testing.T) {
	d := newFileDriver(t, "file1.txt", "file2.txt", "other.go")
	u, l := d.u, d.u.lister()
	d.typeText("fi")
	d.frame()
	u.tabMenu(0, 0, image.Pt(50, 50))
	d.frame()
	d.choose(0, "Filter")
	d.waitFor("submenu", func() bool { return u.menu.Levels() == 2 })
	if got := d.menuLabels(1); !slices.Contains(got, "Clear filter") {
		t.Fatalf("submenu Filter with quick filter %q", got)
	}
	u.menu.Close()

	if err := d.runOn("Filter EXT=txt"); err != nil {
		t.Fatal(err)
	}
	if err := d.runOn("Filter CLEAR"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if l.Filter != "" || !l.AdvFilter().Empty() || d.tv().filter.Open() || l.Len() != 3 {
		t.Fatalf("CLEAR: filter %q, adv %q, open %v, %v", l.Filter, filterText(l.AdvFilter()), d.tv().filter.Open(), viewNamesUI(d))
	}
}
