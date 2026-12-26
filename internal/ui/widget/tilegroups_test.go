package widget

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

// tileGroups are groups of 7 (two rows of 5 tiles), 2, 9 collapsed and 20.
var tileGroups = []RowGroup{{"a", 0, 7, false}, {"b", 7, 2, false}, {"c", 9, 9, true}, {"d", 9, 20, false}}

// newTileGroupDriver is a list of the items of tileGroups in medium icons,
// 5 per row; with pictures (every fourth one low) if variable is set.
func newTileGroupDriver(t *testing.T, variable bool) *clDriver {
	t.Helper()
	d := newCLDriver(29, ModeIcons)
	d.c.Groups = tileGroups
	if variable {
		d.rows.IconHeight = func(i, px int) int {
			if i < 7 || i >= 19 {
				return px / 2
			}
			return px
		}
	}
	d.frame()
	d.frame()
	d.take()
	if pl := d.c.PerLine(); pl != 5 {
		t.Fatalf("%d tiles per row, want 5", pl)
	}
	return d
}

// cellPt is the middle of the cell of item i relative to the list.
func (d *clDriver) cellPt(t *testing.T, i int) f32.Point {
	t.Helper()
	o, ok := d.c.cellOrigin(i)
	if !ok {
		t.Fatalf("item %d not on screen", i)
	}
	s := d.c.cellSize(i)
	return f32.Pt(float32(o.X+s.X/2), float32(d.c.headerH+o.Y+s.Y/2))
}

// TestTileGroupLines (L1b4): every group starts a new row of tiles below
// its header; lines, items and px convert into each other, also for rows
// of different heights.
func TestTileGroupLines(t *testing.T) {
	type line struct{ first, n int } // n 0: a header
	want := []line{{0, 0}, {0, 5}, {5, 2}, {7, 0}, {7, 2}, {9, 0}, {9, 0}, {9, 5}, {14, 5}, {19, 5}, {24, 5}}
	for _, variable := range []bool{false, true} {
		d := newTileGroupDriver(t, variable)
		c := d.c
		if c.tileLines() != len(want) {
			t.Fatalf("%d lines, want %d", c.tileLines(), len(want))
		}
		y := 0
		for l, w := range want {
			first, n := c.lineItems(l)
			if first != w.first || n != w.n || c.isHeader(l) != (w.n == 0) {
				t.Errorf("line %d: %d+%d, header %v, want %+v", l, first, n, c.isHeader(l), w)
			}
			h := c.tileH
			if w.n == 0 {
				h = c.groupH
			} else if variable && (w.first < 7 || w.first >= 19) {
				h -= 24 // half of 48 px
			}
			if c.lineTop(l) != y || c.rowOf(y) != l || c.rowOf(y+h-1) != l {
				t.Errorf("line %d: top %d, want %d; lines %d %d", l, c.lineTop(l), y, c.rowOf(y), c.rowOf(y+h-1))
			}
			for i := first; i < first+n; i++ {
				if c.lineOf(i) != l || c.slotOf(i) != i-first {
					t.Errorf("item %d: line %d place %d, want %d %d", i, c.lineOf(i), c.slotOf(i), l, i-first)
				}
			}
			y += h
		}
		if l := c.rowOf(y + 1); l != len(want) {
			t.Errorf("below the rows: line %d", l)
		}
	}
}

// TestTileGroupClicks: a click hits the tile drawn there, beside a short
// row the free area, on a header the header.
func TestTileGroupClicks(t *testing.T) {
	d := newTileGroupDriver(t, true)
	for _, i := range []int{0, 4, 6, 8} {
		p := d.cellPt(t, i)
		d.later()
		d.queue(pointer.Event{Kind: pointer.Move, Position: p})
		if h := d.c.Hovered(); h != i {
			t.Errorf("hover on %d: %d", i, h)
		}
		d.click(p, pointer.ButtonPrimary, 0)
		if ev := only(t, "click", d.take(), RowClicked); ev.Index != i {
			t.Errorf("click on %d: %d", i, ev.Index)
		}
	}
	p := d.cellPt(t, 6)
	p.X += float32(d.c.tileW)
	d.later()
	d.click(p, pointer.ButtonPrimary, 0)
	if ev := only(t, "beside", d.take(), RowClicked); ev.Index != -1 {
		t.Errorf("click beside a short row: %d", ev.Index)
	}
	d.later()
	d.click(f32.Pt(150, float32(d.c.headerH+d.c.lineTop(3)+d.c.groupH/2)), pointer.ButtonPrimary, 0)
	if ev := only(t, "header", d.take(), GroupClicked); ev.Text != "b" {
		t.Errorf("click on the header: %+v", ev)
	}
}

// TestTileGroupBand: a rubber band covers the tiles whose cells it meets,
// across groups; one on a header covers none.
func TestTileGroupBand(t *testing.T) {
	d := newTileGroupDriver(t, false)
	c := d.c
	c.Band = true
	at := func(l, slot int) f32.Point { // in line l
		return f32.Pt(float32(slot*c.tileW+c.tileW/2), float32(c.headerH+c.lineTop(l)+c.lineH(l)/2))
	}
	hits := func(from, to f32.Point) (hit []int, ev ListEvent) {
		t.Helper()
		var b ListEvent
		c.band = rubberBand{active: true, y0: c.contentMain(from.Y - float32(c.headerH)), x0: from.X, cur: f32.Pt(to.X, to.Y-float32(c.headerH))}
		b = c.bandEvent(d.gtx(), nil, BandChanged, true)[0]
		c.band = rubberBand{}
		lo, hi := min(b.Span[0], b.Span[1]), max(b.Span[0], b.Span[1])
		for i := max(lo, 0); i <= min(hi, 28); i++ {
			if b.Hit(i) {
				hit = append(hit, i)
			}
		}
		return hit, b
	}
	for _, k := range []struct {
		l0, s0, l1, s1 int
		want           []int
		from, to       int
	}{
		{1, 1, 4, 0, []int{0, 1, 5, 6, 7, 8}, 1, 7},
		{4, 0, 1, 1, []int{0, 1, 5, 6, 7, 8}, 7, 1},
		{1, 3, 2, 4, []int{3, 4}, 3, 6},
		{2, 0, 3, 1, []int{5, 6}, 5, 6},       // ends on a header
		{3, 1, 7, 2, []int{8, 10, 11}, 8, 11}, // over the collapsed group
		{3, 0, 3, 4, nil, 7, 6},               // within a header
		{2, 3, 2, 4, nil, 6, 6},               // beside a short row
	} {
		hit, ev := hits(at(k.l0, k.s0), at(k.l1, k.s1))
		if len(hit) != len(k.want) {
			t.Errorf("%+v: hits %v", k, hit)
			continue
		}
		for j := range hit {
			if hit[j] != k.want[j] {
				t.Errorf("%+v: hits %v", k, hit)
				break
			}
		}
		if len(hit) > 0 && (ev.Index != k.from || ev.To != k.to) {
			t.Errorf("%+v: from %d to %d", k, ev.Index, ev.To)
		}
	}
}

// TestTileGroupKeys: up and down go to the next row, over headers, and keep
// the place in the line after shorter rows; a page key passes no row and
// ends at the first and the last item.
func TestTileGroupKeys(t *testing.T) {
	for _, variable := range []bool{false, true} {
		d := newTileGroupDriver(t, variable)
		c := d.c
		i := 4
		for _, want := range []int{6, 8, 13, 18, 23, 28, 28} {
			if i = c.RowFrom(i, 1, 29); i != want {
				t.Fatalf("down: %d, want %d", i, want)
			}
		}
		for _, want := range []int{23, 18, 13, 8, 6, 4, 4} {
			if i = c.RowFrom(i, -1, 29); i != want {
				t.Fatalf("up: %d, want %d", i, want)
			}
		}
		if to := c.RowFrom(8, 1, 29); to != 10 {
			t.Errorf("down from 8 itself: %d, want 10", to)
		}
		page := func(i, dir, end int) {
			t.Helper()
			for n := 0; i != end; n++ {
				to := c.PageFrom(i, dir)
				if (to-i)*dir <= 0 || to < 0 || to > 28 || n > 20 {
					t.Fatalf("page %d from %d: %d", dir, i, to)
				}
				from, at := c.lineOf(i), c.lineOf(to)
				if px := (c.lineTop(at) - c.lineTop(from)) * dir; px > c.rowsH && at-from != dir {
					t.Fatalf("page %d from %d to %d: %d px of %d", dir, i, to, px, c.rowsH)
				}
				if px := c.lineTop(from+1) - c.lineTop(at); dir < 0 && px > c.rowsH && c.lineItemsBetween(at, from) > 0 {
					t.Fatalf("page up from %d to %d: both need %d px of %d", i, to, px, c.rowsH)
				}
				i = to
			}
		}
		page(0, 1, 28)
		page(28, -1, 0)
	}
	// Without groups as before.
	d := newCLDriver(12, ModeIcons)
	for _, k := range [][3]int{{0, -1, 0}, {3, 1, 8}, {8, 1, 11}, {11, 1, 11}, {8, -1, 3}} {
		if to := d.c.RowFrom(k[0], k[1], 12); to != k[2] {
			t.Errorf("ungrouped %v: %d", k, to)
		}
	}
}

// TestTileGroupScroll: the first row of a group comes into view with its
// header, unless there is no room for both; the first item on screen stays
// when the view changes.
func TestTileGroupScroll(t *testing.T) {
	d := newTileGroupDriver(t, true)
	c := d.c
	show := func(i int) int {
		t.Helper()
		c.EnsureVisible(i)
		d.frame()
		y, _ := c.ItemTop(i)
		if y < 0 || y+c.lineH(c.lineOf(i)) > c.rowsH {
			t.Fatalf("item %d at %d of %d", i, y, c.rowsH)
		}
		return y
	}
	show(28)
	if y := show(9); y != c.groupH {
		t.Errorf("the first of d at %d, want below its header %d", y, c.groupH)
	}
	c.Mode = ModeXLargeIcons // one tile per row, about as high as the list
	d.frame()
	d.frame()
	if first, _ := c.VisibleRows(); first != 9 {
		t.Errorf("larger icons: first item %d, want 9", first)
	}
	c.Mode = ModeDetails
	d.frame()
	if first, _ := c.VisibleRows(); first != 9 {
		t.Errorf("Details: first item %d, want 9", first)
	}
	c.Mode = ModeHugeIcons // higher than the list with the header
	d.frame()
	c.EnsureVisible(0)
	d.frame()
	c.EnsureVisible(9)
	d.frame()
	if y, _ := c.ItemTop(9); y != 0 {
		t.Errorf("huge icons: item 9 at %d, want 0", y)
	}
}

// TestTileGroupsChange: groups that change between two layouts give new
// lines at once, also for fewer items and without groups.
func TestTileGroupsChange(t *testing.T) {
	d := newTileGroupDriver(t, true)
	c := d.c
	c.lineTop(11)
	c.Groups = []RowGroup{{"a", 0, 7, true}, {"b", 0, 2, false}}
	if got, want := c.lineTop(2), 2*c.groupH; got != want {
		t.Errorf("collapsed: line 2 at %d, want %d", got, want)
	}
	d.rows.N = 2
	d.frame()
	c.Groups = nil
	if got := c.lineTop(1); got != c.lineH(0) || c.rowOf(1) != 0 || got == c.groupH {
		t.Errorf("without groups: line 1 at %d", got)
	}
	// An anchor (Back) lets go when a header is clicked.
	d = newTileGroupDriver(t, false)
	d.c.AnchorItem(9, 100)
	d.frame()
	p := f32.Pt(150, float32(d.c.headerH+100-d.c.groupH/2))
	d.click(p, pointer.ButtonPrimary, 0)
	only(t, "header", d.take(), GroupClicked)
	if d.c.Anchored() {
		t.Error("anchored after a click on a header")
	}
}

// lineItemsBetween counts the items of the lines between a and b.
func (c *ColumnList) lineItemsBetween(a, b int) (n int) {
	for l := a + 1; l < b; l++ {
		_, k := c.lineItems(l)
		n += k
	}
	return n
}
