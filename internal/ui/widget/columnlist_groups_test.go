package widget

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/unit"
)

// newGroupDriver is a list of 100 rows in groups of 3, 1, 46 and 50.
func newGroupDriver(icon unit.Dp) *clDriver {
	d := newCLDriver(100, ModeDetails)
	d.c.Groups = []RowGroup{{Label: "a", First: 0, N: 3}, {Label: "b", First: 3, N: 1}, {Label: "c", First: 4, N: 46}, {Label: "d", First: 50, N: 50}}
	d.rows.IconSize = icon
	d.frame()
	d.frame()
	d.take()
	return d
}

// TestGroupLines: lines, items and px convert into each other, for rows of
// text and of large icons.
func TestGroupLines(t *testing.T) {
	for _, icon := range []unit.Dp{0, 48} {
		d := newGroupDriver(icon)
		c := d.c
		if c.groupH != 26 || icon == 48 && c.rowH != 52 {
			t.Fatalf("header %d, row %d", c.groupH, c.rowH)
		}
		y, line := 0, 0
		check := func(item int, header bool, h int) {
			t.Helper()
			if i, hd := c.itemOfLine(line); i != item || hd != header {
				t.Fatalf("line %d: item %d %v, want %d %v", line, i, hd, item, header)
			}
			if c.lineTop(line) != y || c.rowOf(y) != line || c.rowOf(y+h-1) != line {
				t.Fatalf("line %d: top %d (want %d), lines %d %d", line, c.lineTop(line), y, c.rowOf(y), c.rowOf(y+h-1))
			}
			if !header && c.lineOf(item) != line {
				t.Fatalf("item %d in line %d, want %d", item, c.lineOf(item), line)
			}
			line, y = line+1, y+h
		}
		for _, g := range c.Groups {
			check(g.First, true, c.groupH)
			for i := range g.N {
				check(g.First+i, false, c.rowH)
			}
		}
		if r := c.rowOf(y); r != line || c.lineTop(line) != y {
			t.Fatalf("below the rows: line %d, want %d", r, line)
		}
		if i, _ := c.itemOfLine(line); i != 100 {
			t.Fatalf("below the rows: item %d", i)
		}
	}
}

// groupY is the middle of item i, or of the header above it, in the list.
func (d *clDriver) groupY(i int, header bool) float32 {
	l, h := d.c.lineOf(i), d.c.rowH
	if header {
		l, h = l-1, d.c.groupH
	}
	p := d.c.list.Position
	return float32(d.c.headerH + d.c.lineTop(l) - d.c.lineTop(p.First) - p.Offset + h/2)
}

// TestGroupClicks: a click and the hover hit the row drawn there; the
// header of a group reports GroupClicked, the free area for buttons 4 and 5.
func TestGroupClicks(t *testing.T) {
	d := newGroupDriver(0)
	d.c.ExtraButtons = true
	for _, c := range []struct {
		i      int
		header bool
		want   int
	}{{0, true, -1}, {0, false, 0}, {2, false, 2}, {3, true, -1}, {3, false, 3}, {4, false, 4}} {
		p := f32.Pt(50, d.groupY(c.i, c.header))
		d.later()
		d.queue(pointer.Event{Kind: pointer.Move, Position: p})
		d.click(p, pointer.ButtonPrimary, 0)
		if c.header {
			g := d.c.groupOf(c.i)
			if ev := only(t, "click", d.take(), GroupClicked); ev.Index != g || ev.Text != d.c.Groups[g].Label || ev.Secondary {
				t.Errorf("click on header %+v: %+v", c, ev)
			}
			if d.c.hovHead != g+1 {
				t.Errorf("hover on header %+v: %d", c, d.c.hovHead-1)
			}
		} else if ev := only(t, "click", d.take(), RowClicked); ev.Index != c.want {
			t.Errorf("click on %+v: row %d", c, ev.Index)
		}
		if h := d.c.Hovered(); h != c.want {
			t.Errorf("hover on %+v: row %d", c, h)
		}
		d.press(p, pointer.ButtonQuaternary, 0)
		if ev := only(t, "button 4", d.take(), RowClicked); ev.Index != c.want {
			t.Errorf("button 4 on %+v: row %d", c, ev.Index)
		}
		d.release(p, 0)
		d.take()
	}
	if r, ok := d.c.ItemRect(3, d.th, d.gtx()); !ok || float32(r.Min.Y+r.Dy()/2) != d.groupY(3, false) {
		t.Errorf("rect of row 3: %v %v", r, ok)
	}
	if first, n := d.c.VisibleRows(); first != 0 || n < 9 || n > 12 {
		t.Errorf("visible rows %d+%d", first, n)
	}
}

// TestGroupBand: a rubber band covers the rows it meets, not those beside a
// header; one within a header covers none.
func TestGroupBand(t *testing.T) {
	d := newGroupDriver(0)
	d.c.Band = true
	band := func(from, to float32) ListEvent {
		t.Helper()
		d.later()
		d.press(f32.Pt(250, from), pointer.ButtonPrimary, 0)
		d.drag(f32.Pt(300, to), pointer.ButtonPrimary)
		evs := d.take()
		d.release(f32.Pt(300, to), 0)
		d.take()
		return evs[len(evs)-1]
	}
	for _, c := range []struct {
		from, to float32
		a, b     int
	}{
		{d.groupY(1, false), d.groupY(4, false), 1, 4},
		{d.groupY(4, false), d.groupY(1, false), 4, 1},
		{d.groupY(1, false), d.groupY(3, true), 1, 2}, // ends on the header of b
		{d.groupY(3, true), d.groupY(4, true), 3, 3},  // from header to header
		{d.groupY(4, true), d.groupY(3, true), 3, 3},
	} {
		if ev := band(c.from, c.to); ev.Kind != BandChanged || ev.Index != c.a || ev.To != c.b || ev.Hit != nil {
			t.Errorf("band %v–%v: %d to %d (%v), want %d to %d", c.from, c.to, ev.Index, ev.To, ev.Hit != nil, c.a, c.b)
		}
	}
	if ev := band(d.groupY(3, true)-3, d.groupY(3, true)+3); ev.Hit == nil || ev.Hit(ev.Index) {
		t.Errorf("band in a header: %+v", ev)
	}
	// From the header on to the row below: a change although the row is the
	// one named before.
	d.press(f32.Pt(250, d.groupY(3, true)), pointer.ButtonPrimary, 0)
	d.drag(f32.Pt(300, d.groupY(3, true)+2), pointer.ButtonPrimary)
	d.take()
	d.drag(f32.Pt(300, d.groupY(3, false)), pointer.ButtonPrimary)
	if ev := only(t, "band into the row", d.take(), BandChanged); ev.Hit != nil || ev.Index != 3 || ev.To != 3 {
		t.Errorf("band into the row: %+v", ev)
	}
	d.release(f32.Pt(300, 100), key.Modifiers(0))
}

// TestGroupScroll: the first row of a group comes into view with its
// header, others just so; page keys move by what is on screen, and an
// anchor puts a row back where it was.
func TestGroupScroll(t *testing.T) {
	for _, icon := range []unit.Dp{0, 48} {
		d := newGroupDriver(icon)
		c := d.c
		show := func(i int) (top, bottom int) {
			c.EnsureVisible(i)
			d.frame()
			y, ok := c.ItemTop(i)
			if !ok {
				t.Fatal("no layout")
			}
			return y, y + c.rowH
		}
		if _, b := show(80); b != c.rowsH {
			t.Fatalf("down to 80: ends at %d of %d", b, c.rowsH)
		}
		if y, _ := show(50); y != c.groupH {
			t.Fatalf("up to 50, the first of d: at %d, want below its header %d", y, c.groupH)
		}
		if y, _ := show(20); y != 0 {
			t.Fatalf("up to 20: at %d", y)
		}
		if y, _ := show(0); y != c.groupH || c.list.Position.First != 0 {
			t.Fatalf("up to 0: at %d", y)
		}
		for i := 0; i < 99; {
			to := min(c.PageFrom(i, 1), 99)
			if d := c.lineTop(c.lineOf(to)) - c.lineTop(c.lineOf(i)); to <= i || d > c.rowsH || to < 99 && d < c.rowsH-2*c.rowH-c.groupH {
				t.Fatalf("page down from %d to %d: %d px of %d", i, to, d, c.rowsH)
			}
			i = to
		}
		for i := 99; i > 0; {
			to := max(c.PageFrom(i, -1), 0)
			if d := c.lineTop(c.lineOf(i)) - c.lineTop(c.lineOf(to)); to >= i || d > c.rowsH || to > 0 && d < c.rowsH-2*c.rowH-c.groupH {
				t.Fatalf("page up from %d to %d: %d px of %d", i, to, d, c.rowsH)
			}
			i = to
		}
		c.AnchorItem(50, 77)
		d.frame()
		if y, _ := c.ItemTop(50); y != 77 {
			t.Fatalf("anchor: at %d, want 77", y)
		}
	}
}

// TestGroupModes: List shows no headers; the first row on screen stays when
// the mode changes, both ways.
func TestGroupModes(t *testing.T) {
	d := newGroupDriver(0)
	c := d.c
	gs := c.Groups
	c.EnsureVisible(99)
	d.frame()
	first, _ := c.VisibleRows()
	c.Mode, c.Groups = ModeList, nil
	c.EnsureVisible(first) // applies the mode
	if at := c.list.Position.First; at != first/c.PerLine() {
		t.Fatalf("List: line %d, want that of %d", at, first)
	}
	d.frame()
	c.list.Position.First = 60 / c.PerLine()
	first = c.list.Position.First * c.PerLine()
	c.Mode, c.Groups = ModeDetails, gs
	c.setMode(c.Mode)
	if i, _ := c.itemOfLine(c.list.Position.First); i != first {
		t.Fatalf("Details: row %d, want %d", i, first)
	}
}

// TestGroupHeaderPress (L1b3): the header reports its click at the release,
// not after a rubber band; a second click is no double click on the free
// area. The right button is reported the same way.
func TestGroupHeaderPress(t *testing.T) {
	d := newGroupDriver(0)
	d.c.Band, d.c.FreeActivate = true, true
	p := f32.Pt(50, d.groupY(3, true))
	d.later()
	d.press(p, pointer.ButtonPrimary, 0)
	if evs := d.take(); len(evs) != 0 {
		t.Fatalf("at the press: %+v", evs)
	}
	d.release(p, 0)
	only(t, "release", d.take(), GroupClicked)
	d.click(p, pointer.ButtonPrimary, 0) // at once
	evs := d.take()
	only(t, "second click", evs, GroupClicked)
	none(t, "second click", evs, RowActivated)
	d.later()
	d.click(p, pointer.ButtonSecondary, 0)
	if ev := only(t, "right click", d.take(), GroupClicked); !ev.Secondary || ev.Text != "b" {
		t.Errorf("right click: %+v", ev)
	}
	d.later()
	d.press(p, pointer.ButtonPrimary, 0)
	d.drag(p.Add(f32.Pt(100, 60)), pointer.ButtonPrimary)
	d.release(p.Add(f32.Pt(100, 60)), 0)
	for _, ev := range d.take() {
		if ev.Kind == GroupClicked {
			t.Error("a click after a rubber band")
		}
	}
}

// TestGroupsCollapsed (L1b3): lines, items and px convert into each other
// with collapsed groups, also at the end and without any item.
func TestGroupsCollapsed(t *testing.T) {
	type gs = []RowGroup
	for _, c := range []struct {
		n      int
		groups gs
	}{
		{5, gs{{"a", 0, 2, false}, {"b", 2, 9, true}, {"c", 2, 7, true}, {"d", 2, 3, false}}},
		{5, gs{{"a", 0, 9, true}, {"b", 0, 5, false}, {"c", 5, 9, true}}},
		{0, gs{{"a", 0, 9, true}, {"b", 0, 5, true}}},
	} {
		d := newCLDriver(c.n, ModeDetails)
		d.c.Groups = c.groups
		d.frame()
		d.frame()
		d.take()
		l, y := 0, 0
		for g, gr := range c.groups {
			if i, header := d.c.itemOfLine(l); !header || i != gr.First || d.c.groupAtLine(l) != g || d.c.lineTop(l) != y || d.c.rowOf(y) != l {
				t.Errorf("%+v: header %d: item %d %v, top %d, want %d", c, g, i, header, d.c.lineTop(l), y)
			}
			p := f32.Pt(50, float32(d.c.headerH+y+d.c.groupH/2))
			d.later()
			d.click(p, pointer.ButtonPrimary, 0)
			if ev := only(t, "header", d.take(), GroupClicked); ev.Text != gr.Label {
				t.Errorf("%+v: click on header %d gives %q", c, g, ev.Text)
			}
			l, y = l+1, y+d.c.groupH
			for i := gr.First; !gr.Collapsed && i < gr.First+gr.N; i++ {
				if got, header := d.c.itemOfLine(l); header || got != i || d.c.lineOf(i) != l || d.c.lineTop(l) != y || d.c.rowOf(y) != l {
					t.Errorf("%+v: item %d: got %d %v, line %d, want %d", c, i, got, header, d.c.lineOf(i), l)
				}
				l, y = l+1, y+d.c.rowH
			}
		}
		if r := d.c.rowAt(float32(y + 5)); r >= 0 && r < c.n {
			t.Errorf("%+v: below the last line is row %d", c, r)
		}
		if c.n == 5 {
			for i := 0; i < 4; i++ {
				if to := d.c.PageFrom(i, 1); to <= i {
					t.Errorf("%+v: page down from %d to %d", c, i, to)
				}
			}
		}
	}
}
