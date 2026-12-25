package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// itemPoint returns a window position on the name of item i of the active
// list (any view).
func (d *uiDriver) itemPoint(i int) f32.Point {
	d.t.Helper()
	p := d.u.pane(d.u.ws.Active)
	r, ok := p.tv.list.ItemRect(i, d.u.th, layout.Context{})
	if !ok {
		d.t.Fatalf("item %d not visible", i)
	}
	o := p.pv.listRect.Min.Add(d.u.paneOrigin[p.idx]).Add(r.Min)
	return f32.Pt(float32(o.X)+float32(r.Dx())/2, float32(o.Y)+float32(r.Dy())/2)
}

// wheel turns the wheel by dy px at p. A command of the frame before (the
// focus back to the list after renaming) holds the events back a frame.
func (d *uiDriver) wheel(p f32.Point, dy float32, mods key.Modifiers) {
	d.now += 50 * time.Millisecond
	d.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p, Time: d.now},
		pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: p, Scroll: f32.Pt(0, dy), Modifiers: mods, Time: d.now},
	)
	d.frame()
	d.frame()
}

func numbered(n int) []string {
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("f%03d", i)
	}
	return names
}

func TestListView(t *testing.T) {
	d := newFileDriver(t, numbered(60)...)
	d.settleFocus()
	l := d.u.lister()
	list := d.tv().list
	sel := func() []string { return l.SelectedNames() }

	d.key("5", key.ModShortcut|key.ModShift)
	d.frame()
	if l.View != app.ViewList || list.Mode != widget.ModeList {
		t.Fatalf("view %v mode %v", l.View, list.Mode)
	}
	pl := list.PerLine()
	if pl < 3 || 2*pl+2 >= 60 {
		t.Fatalf("%d per column", pl)
	}

	// A click on an item of the second column selects it.
	d.clickMods(d.itemPoint(pl+1), 0, false)
	if !slices.Equal(sel(), []string{l.Entry(pl + 1).Name}) || l.Cursor != pl+1 {
		t.Fatalf("click: %v cursor %d", sel(), l.Cursor)
	}

	// → goes a column on, Shift+← back with a range, ↓ one item.
	d.key(key.NameRightArrow, 0)
	if l.Cursor != 2*pl+1 {
		t.Fatalf("right: cursor %d", l.Cursor)
	}
	d.key(key.NameLeftArrow, key.ModShift)
	if l.Cursor != pl+1 || len(sel()) != pl+1 {
		t.Fatalf("shift left: cursor %d, %d selected", l.Cursor, len(sel()))
	}
	d.key(key.NameDownArrow, 0)
	if l.Cursor != pl+2 {
		t.Fatalf("down: cursor %d", l.Cursor)
	}
	// From the first column ← stays.
	d.key(key.NameHome, 0)
	d.key(key.NameLeftArrow, 0)
	if l.Cursor != 0 {
		t.Fatalf("left in the first column: cursor %d", l.Cursor)
	}

	// A band from the free area right of the columns over two places of
	// the second and third column.
	a := d.itemPoint(pl + 1)
	b := d.itemPoint(2)
	pn := d.u.pane(d.u.ws.Active)
	free := f32.Pt(float32(pn.pv.listRect.Max.X+d.u.paneOrigin[pn.idx].X-30), b.Y)
	d.band(free, a, 0, true)
	want := []string{l.Entry(pl + 1).Name, l.Entry(pl + 2).Name, l.Entry(2*pl + 1).Name, l.Entry(2*pl + 2).Name}
	if got := sel(); !slices.Equal(got, want) {
		t.Fatalf("band: %v, want %v", got, want)
	}

	// F2 renames in place; Esc ends it.
	d.clickMods(d.itemPoint(pl), 0, false)
	d.key(key.NameF2, 0)
	if !list.Renaming() || list.RenameRow() != pl {
		t.Fatalf("rename row %d", list.RenameRow())
	}
	d.key(key.NameEscape, 0)
	if list.Renaming() {
		t.Fatal("still renaming")
	}

	// Ctrl+wheel: up goes to larger items, down back to Details;
	// Ctrl+Shift+5/6 switch too.
	d.wheel(d.itemPoint(0), -120, key.ModShortcut)
	if l.View != app.ViewIcons {
		t.Fatalf("ctrl+wheel up: %v", l.View)
	}
	for range 3 { // List, Power, Details
		d.wheel(d.itemPoint(0), 120, key.ModShortcut)
	}
	if l.View != app.ViewDetails {
		t.Fatalf("ctrl+wheel down: %v", l.View)
	}
	d.frame()
	d.key("5", key.ModShortcut|key.ModShift)
	d.key("6", key.ModShortcut|key.ModShift)
	if l.View != app.ViewDetails {
		t.Fatalf("ctrl+shift+6: %v", l.View)
	}
}

// In the list view the vertical wheel scrolls the columns sideways.
func TestListViewWheel(t *testing.T) {
	d := newFileDriver(t, numbered(400)...)
	l := d.u.lister()
	l.SetView(app.ViewList)
	d.frame()
	d.frame()
	list := d.tv().list
	p := d.itemPoint(0)
	for range 5 {
		d.wheel(p, 200, 0)
	}
	if first, _ := list.VisibleRows(); first == 0 {
		t.Fatal("not scrolled")
	}
	// The cursor is kept visible when it moves.
	d.settleFocus()
	d.key(key.NameHome, 0)
	d.frame()
	if first, _ := list.VisibleRows(); first != 0 {
		t.Fatalf("Home: first %d", first)
	}
}

// "View" and "Sort by" in the tab menu.
func TestViewAndSortMenus(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.doc")
	l := d.u.lister()
	var b menuBuilder
	d.u.tabSettings(&b, cmdTarget{p: d.u.pane(0)})
	choose := func(sub, label string) {
		t.Helper()
		for _, it := range b.items {
			if it.Label != sub || it.Sub == nil {
				continue
			}
			for _, s := range it.Sub.Items {
				if s.Label == label {
					b.acts[s.ID](layout.Context{})
					return
				}
			}
		}
		t.Fatalf("no %q in %q", label, sub)
	}
	for _, v := range []struct {
		label string
		want  app.ViewMode
	}{
		{"Huge icons", app.ViewHugeIcons}, {"Extra large icons", app.ViewXLargeIcons},
		{"Large icons", app.ViewLargeIcons}, {"Medium icons", app.ViewIcons}, {"List", app.ViewList}, {"Power", app.ViewPower},
	} {
		choose("View", v.label)
		if l.View != v.want {
			t.Fatalf("%s: view %v", v.label, l.View)
		}
	}
	choose("Sort by", "Type")
	choose("Sort by", "Descending")
	d.settle()
	if l.Sort.Key != app.ByType || !l.Sort.Desc {
		t.Fatalf("sort %+v", l.Sort)
	}
}

func TestIconView(t *testing.T) {
	d := newFileDriver(t, numbered(60)...)
	d.settleFocus()
	l := d.u.lister()
	list := d.tv().list
	sel := func() []string { return l.SelectedNames() }

	d.key("3", key.ModShortcut|key.ModShift)
	d.frame()
	if l.View != app.ViewIcons || list.Mode != widget.ModeIcons {
		t.Fatalf("view %v mode %v", l.View, list.Mode)
	}
	pl := list.PerLine()
	if pl < 3 || 2*pl+2 >= 60 {
		t.Fatalf("%d per row", pl)
	}

	// A click on a tile of the second row selects it.
	d.clickMods(d.itemPoint(pl+1), 0, false)
	if !slices.Equal(sel(), []string{l.Entry(pl + 1).Name}) || l.Cursor != pl+1 {
		t.Fatalf("click: %v cursor %d", sel(), l.Cursor)
	}

	// → one tile, ↓ a row, ↑ back, ← one tile; ↑ in the first row stays.
	for _, s := range []struct {
		name key.Name
		want int
	}{
		{key.NameRightArrow, pl + 2},
		{key.NameDownArrow, 2*pl + 2},
		{key.NameUpArrow, pl + 2},
		{key.NameLeftArrow, pl + 1},
		{key.NameUpArrow, 1},
		{key.NameUpArrow, 1},
	} {
		d.key(s.name, 0)
		if l.Cursor != s.want {
			t.Fatalf("%v: cursor %d, want %d", s.name, l.Cursor, s.want)
		}
	}
	// ↓ into the shorter last row goes to the last entry, from there stays.
	last := l.Len() - 1
	if last%pl != pl-1 {
		l.MoveCursor(last-last%pl-1, false, false)
		d.key(key.NameDownArrow, 0)
		if l.Cursor != last {
			t.Fatalf("down into the last row: cursor %d, want %d", l.Cursor, last)
		}
	}
	d.key(key.NameHome, 0)
	d.frame()

	// Beside the icon of a tile is free area: a click there clears the
	// selection, a drag from there draws a band over a rectangle of tiles.
	pn := d.u.pane(d.u.ws.Active)
	r, ok := list.ItemRect(pl+1, d.u.th, layout.Context{})
	if !ok {
		t.Fatal("tile not visible")
	}
	o := pn.pv.listRect.Min.Add(d.u.paneOrigin[pn.idx])
	free := f32.Pt(float32(o.X+r.Min.X-3), float32(o.Y+r.Min.Y+3))
	d.clickMods(free, 0, false)
	if len(sel()) != 0 {
		t.Fatalf("click beside the icon: %v", sel())
	}
	d.band(free, d.itemPoint(2*pl+2), 0, true)
	want := []string{l.Entry(pl + 1).Name, l.Entry(pl + 2).Name, l.Entry(2*pl + 1).Name, l.Entry(2*pl + 2).Name}
	if got := sel(); !slices.Equal(got, want) {
		t.Fatalf("band: %v, want %v", got, want)
	}

	// F2 renames in place; Esc ends it.
	d.clickMods(d.itemPoint(pl), 0, false)
	d.key(key.NameF2, 0)
	if !list.Renaming() || list.RenameRow() != pl {
		t.Fatalf("rename row %d", list.RenameRow())
	}
	d.key(key.NameEscape, 0)

	// Ctrl+wheel through the huge icons (the end) and back to List;
	// Ctrl+Shift+2/6.
	for _, s := range []struct {
		dy   float32
		want app.ViewMode
	}{
		{-120, app.ViewLargeIcons}, {-120, app.ViewXLargeIcons}, {-120, app.ViewHugeIcons}, {-120, app.ViewHugeIcons},
		{120, app.ViewXLargeIcons}, {120, app.ViewLargeIcons}, {120, app.ViewIcons}, {120, app.ViewList},
	} {
		d.wheel(d.itemPoint(0), s.dy, key.ModShortcut)
		if l.View != s.want {
			t.Fatalf("ctrl+wheel %v: %v, want %v", s.dy, l.View, s.want)
		}
	}
	d.key("2", key.ModShortcut|key.ModShift)
	d.frame()
	if l.View != app.ViewLargeIcons || list.Mode != widget.ModeLargeIcons || list.PerLine() >= pl {
		t.Fatalf("ctrl+shift+2: %v, %d per row", l.View, list.PerLine())
	}
	d.key("6", key.ModShortcut|key.ModShift)
	if l.View != app.ViewDetails {
		t.Fatalf("ctrl+shift+6: %v", l.View)
	}
}

// Extra large and huge icons (M10a): Set VIEW and Ctrl+Shift+1 switch to
// them; the tiles get larger step by step, and click and arrow keys work
// as in the medium icons.
func TestLargeTileViews(t *testing.T) {
	d := newFileDriver(t, numbered(60)...)
	d.settleFocus()
	l := d.u.lister()
	list := d.tv().list

	d.runLine("Set VIEW=large")
	d.frame()
	perLine := map[app.ViewMode]int{app.ViewLargeIcons: list.PerLine()}
	for _, s := range []struct {
		run  func()
		want app.ViewMode
		mode widget.Mode
	}{
		{func() { d.key("1", key.ModShortcut|key.ModShift) }, app.ViewXLargeIcons, widget.ModeXLargeIcons},
		{func() { d.runLine("Set VIEW=huge") }, app.ViewHugeIcons, widget.ModeHugeIcons},
	} {
		s.run()
		d.frame()
		if l.View != s.want || list.Mode != s.mode {
			t.Fatalf("view %v mode %v, want %v", l.View, list.Mode, s.want)
		}
		pl := list.PerLine()
		perLine[s.want] = pl
		if pl < 1 {
			t.Fatalf("%v: %d per row", s.want, pl)
		}

		// A click on the tile after the first row selects it; → and ↓
		// move by one tile and one row, ↑ and ← back.
		d.clickMods(d.itemPoint(pl), 0, false)
		if l.Cursor != pl || !slices.Equal(l.SelectedNames(), []string{l.Entry(pl).Name}) {
			t.Fatalf("%v click: cursor %d, %v", s.want, l.Cursor, l.SelectedNames())
		}
		for _, k := range []struct {
			name key.Name
			want int
		}{{key.NameRightArrow, pl + 1}, {key.NameDownArrow, 2*pl + 1}, {key.NameUpArrow, pl + 1}, {key.NameLeftArrow, pl}} {
			d.key(k.name, 0)
			if l.Cursor != k.want {
				t.Fatalf("%v %v: cursor %d, want %d", s.want, k.name, l.Cursor, k.want)
			}
		}
	}
	if !(perLine[app.ViewLargeIcons] > perLine[app.ViewXLargeIcons] && perLine[app.ViewXLargeIcons] > perLine[app.ViewHugeIcons]) {
		t.Fatalf("tiles per row %v", perLine)
	}
}

// Ctrl+wheel shows the new view in the same frame, not only with the next
// event.
func TestZoomWheelSameFrame(t *testing.T) {
	d := newFileDriver(t, numbered(60)...)
	l := d.u.lister()
	list := d.tv().list
	l.SetView(app.ViewList)
	d.frame()
	d.frame()
	p := d.itemPoint(0)
	d.now += 50 * time.Millisecond
	d.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p, Time: d.now},
		pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: p, Scroll: f32.Pt(0, -120), Modifiers: key.ModShortcut, Time: d.now},
	)
	d.frame()
	if l.View != app.ViewIcons || list.Mode != widget.ModeIcons || list.PerLineOf(widget.ModeIcons) < 2 {
		t.Fatalf("view %v, mode %v, %d per row", l.View, list.Mode, list.PerLineOf(widget.ModeIcons))
	}
}
