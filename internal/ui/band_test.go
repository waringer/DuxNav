package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

// bandX is an x inside the Size column of the first pane (Name is 360 dp).
const bandX = 400

// band presses at from, drags to to and, if release, lets go.
func (d *uiDriver) band(from, to f32.Point, mods key.Modifiers, release bool) {
	d.now += time.Second // never a double click
	b := pointer.ButtonPrimary
	mid := f32.Pt(from.X, from.Y+(to.Y-from.Y)/2)
	evs := []pointer.Event{
		{Kind: pointer.Move, Source: pointer.Mouse, Position: from, Time: d.now},
		{Kind: pointer.Press, Source: pointer.Mouse, Buttons: b, Position: from, Modifiers: mods, Time: d.now},
		{Kind: pointer.Move, Source: pointer.Mouse, Buttons: b, Position: mid, Modifiers: mods, Time: d.now},
		{Kind: pointer.Move, Source: pointer.Mouse, Buttons: b, Position: to, Modifiers: mods, Time: d.now},
	}
	if release {
		evs = append(evs, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: to, Modifiers: mods, Time: d.now})
	}
	for _, e := range evs {
		d.router.Queue(e)
	}
	d.frame()
}

func at(p f32.Point, x float32) f32.Point { return f32.Pt(x, p.Y) }

func TestRubberBand(t *testing.T) {
	d := newFileDriver(t, "a", "b", "c", "d", "e", "f")
	d.settleFocus()
	l := d.u.lister()
	drags := d.recordDrags()
	sel := func() []string { return l.SelectedNames() }
	row := func(name string) f32.Point { return at(d.rowPoint(l.IndexOf(name)), bandX) }

	// From the Size column over b..d: exactly those, no file drag.
	d.click(d.rowPoint(l.IndexOf("a")))
	d.band(row("b"), row("d"), 0, false)
	if !slices.Equal(sel(), []string{"b", "c", "d"}) || !d.tv().list.Banding() {
		t.Fatalf("while dragging: %v", sel())
	}
	d.router.Queue( // back up to c: d is no longer covered
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: row("c"), Time: d.now},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: row("c"), Time: d.now},
	)
	d.frame()
	if !slices.Equal(sel(), []string{"b", "c"}) || len(*drags) != 0 || d.tv().list.Banding() {
		t.Fatalf("after release: %v, drags %v", sel(), *drags)
	}
	if l.Cursor != l.IndexOf("c") {
		t.Fatalf("cursor %d", l.Cursor)
	}

	// Shift adds, Ctrl inverts.
	d.band(row("e"), row("f"), key.ModShift, true)
	if !slices.Equal(sel(), []string{"b", "c", "e", "f"}) {
		t.Fatalf("shift: %v", sel())
	}
	d.band(row("c"), row("e"), key.ModShortcut, true)
	if !slices.Equal(sel(), []string{"b", "d", "f"}) {
		t.Fatalf("ctrl: %v", sel())
	}

	// From the free area below the rows up to e.
	below := at(d.rowPoint(l.Len()+2), bandX)
	d.band(below, row("e"), 0, true)
	if !slices.Equal(sel(), []string{"e", "f"}) {
		t.Fatalf("from below: %v", sel())
	}

	// A click in the Size column selects the row (at the release).
	d.click(row("b"))
	if !slices.Equal(sel(), []string{"b"}) {
		t.Fatalf("click in Size: %v", sel())
	}

	// From the Name column it still drags the files.
	d.pressMove(d.rowPoint(l.IndexOf("b")), 30, false, true, 0)
	if len(*drags) != 1 {
		t.Fatalf("name column drags %v", *drags)
	}
}

func TestRubberBandAutoScroll(t *testing.T) {
	var names []string
	for i := range 200 {
		names = append(names, fmt.Sprintf("f%03d", i))
	}
	d := newFileDriver(t, names...)
	d.settleFocus()
	l := d.u.lister()
	list := d.tv().list
	start := at(d.rowPoint(2), bandX)
	first, n := list.VisibleRows()
	if first != 0 || n >= 200 {
		t.Fatalf("visible %d+%d", first, n)
	}
	// Hold the pointer below the list: it scrolls and the band grows.
	below := at(d.rowPoint(n+3), bandX)
	d.band(start, below, 0, false)
	for range 20 {
		time.Sleep(20 * time.Millisecond)
		d.frame()
	}
	if f, _ := list.VisibleRows(); f == 0 {
		t.Fatal("no auto scroll")
	}
	got := l.SelFiles
	if got <= n {
		t.Fatalf("band did not grow: %d selected, %d visible", got, n)
	}
	d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: below, Time: d.now})
	d.frame()
	if l.SelFiles < got || !l.IsSelected(2) || l.IsSelected(1) {
		t.Fatalf("after release: %d selected", l.SelFiles)
	}
}
