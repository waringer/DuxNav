package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

// beside is an x in the name column of the first pane right of a short
// name such as "a.txt" but on a long one (icon slot, text, padding).
const beside = 150

const nameOnlySettings = `{"version": 1, "lister": {"fullRowSelect": false}}`

// TestNameOnlySelection: with lister.fullRowSelect false only icon and
// name are the entry in Details: beside them a click clears the selection,
// a right click opens the folder's menu, a drag draws a rubber band that
// hits only the names it meets; from the name the files are dragged.
func TestNameOnlySelection(t *testing.T) {
	long := "b-with-a-rather-long-name.txt"
	d, _ := setPanelDriver(t, nameOnlySettings, "a.txt", long, "c.txt")
	d.settleFocus()
	l := d.u.lister()
	if !d.tv().list.NameOnly {
		t.Fatal("NameOnly not set from settings.json")
	}
	drags := d.recordDrags()
	sel := func() []string { return l.SelectedNames() }
	row := func(name string, x float32) f32.Point { return at(d.rowPoint(l.IndexOf(name)), x) }
	// Clicks a second apart: never a double click, which would open the
	// file with its program.
	click := func(p f32.Point) {
		d.now += time.Second
		d.click(p)
	}

	click(row("a.txt", 50))
	if !slices.Equal(sel(), []string{"a.txt"}) {
		t.Fatalf("click on the name: %v", sel())
	}
	click(row("a.txt", beside))
	if len(sel()) != 0 {
		t.Fatalf("click beside the name: %v", sel())
	}
	click(row("a.txt", 50))
	click(row("c.txt", bandX))
	if len(sel()) != 0 {
		t.Fatalf("click in Size: %v", sel())
	}
	click(row(long, beside))
	if !slices.Equal(sel(), []string{long}) {
		t.Fatalf("click on the long name: %v", sel())
	}

	// A right click beside the name: the folder's menu, though
	// rowRightClick is "row".
	hasOpen := func() bool { return slices.Contains(menuLabels(d.u.menu.Menu(0)), "Open") }
	d.clickMods(row("a.txt", beside), 0, true)
	d.frame()
	if d.u.menu.Menu(0) == nil || hasOpen() || len(sel()) != 0 {
		t.Fatalf("right click beside the name: menu %v, selection %v", d.u.menu.Menu(0) != nil, sel())
	}
	d.key(key.NameEscape, 0)
	d.clickMods(row("a.txt", 50), 0, true)
	d.frame()
	if d.u.menu.Menu(0) == nil || !hasOpen() {
		t.Fatal("right click on the name: no entry menu")
	}
	d.key(key.NameEscape, 0)

	// A band right of the short names hits only the long one; to the left
	// it meets them all.
	cursor := l.Cursor
	d.band(row("a.txt", beside), row("c.txt", beside+10), 0, false)
	if !slices.Equal(sel(), []string{long}) || len(*drags) != 0 {
		t.Fatalf("band beside: %v, drags %v", sel(), *drags)
	}
	// Only sideways, while dragging: the rows stay, the hits change.
	d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: row("c.txt", 40), Time: d.now})
	d.frame()
	if !slices.Equal(sel(), []string{"a.txt", long, "c.txt"}) {
		t.Fatalf("band to the left: %v", sel())
	}
	d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: row("c.txt", 40), Time: d.now})
	d.frame()
	// A band in the Size column meets no name: nothing, the cursor stays.
	d.band(row("a.txt", bandX), row("c.txt", bandX+10), 0, true)
	if len(sel()) != 0 || l.Cursor != l.IndexOf("c.txt") {
		t.Fatalf("band in Size: %v, cursor %d (was %d)", sel(), l.Cursor, cursor)
	}

	// From the name the file is dragged.
	d.pressMove(row("a.txt", 50), 30, false, true, 0)
	if len(*drags) != 1 {
		t.Fatalf("drag from the name: %v", *drags)
	}
}

// TestNameOnlyAutoScroll: a band right of the short names keeps hitting
// only the long ones while the list scrolls, also those not drawn.
func TestNameOnlyAutoScroll(t *testing.T) {
	var names []string
	for i := range 100 {
		names = append(names, fmt.Sprintf("n%03d", i), fmt.Sprintf("n%03d-a-rather-long-name.txt", i))
	}
	d, _ := setPanelDriver(t, nameOnlySettings, names...)
	d.settleFocus()
	l := d.u.lister()
	list := d.tv().list
	first, n := list.VisibleRows()
	if first != 0 || n >= 200 {
		t.Fatalf("visible %d+%d", first, n)
	}
	d.band(at(d.rowPoint(2), beside), at(d.rowPoint(n+3), beside), 0, false)
	for range 20 {
		time.Sleep(20 * time.Millisecond)
		d.frame()
	}
	if f, _ := list.VisibleRows(); f == 0 {
		t.Fatal("no auto scroll")
	}
	got := l.SelectedNames()
	if len(got) <= n/2 {
		t.Fatalf("band did not grow: %d selected, %d visible", len(got), n)
	}
	for _, s := range got {
		if !strings.Contains(s, "-") {
			t.Fatalf("short name %q selected", s)
		}
	}
	d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at(d.rowPoint(n+3), beside), Time: d.now})
	d.frame()
}

// TestNameOnlyNoDoubleClickAcross: a click on a name, one beside it and
// one on the name again are no double click, however fast. Folders, so
// that a wrong double click only opens one in the list.
func TestNameOnlyNoDoubleClickAcross(t *testing.T) {
	root := t.TempDir()
	for _, n := range []string{"a", "b"} {
		if err := os.Mkdir(filepath.Join(root, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t)
	off := false
	d.u.settings.Lister.FullRowSelect = &off
	d.u.Open(root)
	d.settle()
	l := d.u.lister()
	a := l.IndexOf("a")
	d.click(at(d.rowPoint(a), 40))
	d.click(at(d.rowPoint(a), beside))
	d.click(at(d.rowPoint(a), 40))
	d.settle()
	if l.Path != root || !slices.Equal(l.SelectedNames(), []string{"a"}) {
		t.Fatalf("path %q, selection %v", l.Path, l.SelectedNames())
	}
	// Two fast clicks on the name still open it.
	d.click(at(d.rowPoint(a), 40))
	d.settle()
	if want := filepath.Join(root, "a"); l.Path != want {
		t.Fatalf("double click: path %q, want %q", l.Path, want)
	}
}
