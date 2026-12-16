package widget

import (
	"image"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/unit"
)

// metricGtx is a context for the geometry helpers (1 px per dp).
func metricGtx() layout.Context {
	return layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
}

// TestColumnListRowAt: rows follow from y and the scroll position, with
// the place in the row; RowTop gives the top of visible rows below the
// header and nothing for others.
func TestColumnListRowAt(t *testing.T) {
	if row, _ := NewColumnList(nil).RowAt(5); row != -1 {
		t.Fatalf("RowAt before any layout: %d, want -1", row)
	}
	d := newCLDriver(100, ModeDetails)
	c := d.c
	h := float32(c.rowH)
	if c.rowH != 22 {
		t.Fatalf("row height %d", c.rowH)
	}
	for _, tc := range []struct {
		y    float32
		row  int
		frac float32
	}{{0, 0, 0}, {h / 2, 0, 0.5}, {h - 0.5, 0, (h - 0.5) / h}, {h, 1, 0}, {3*h + 11, 3, 0.5}} {
		row, frac := c.RowAt(tc.y)
		if row != tc.row || !near(frac, tc.frac) || c.rowAt(tc.y) != tc.row {
			t.Fatalf("RowAt(%v) = %d, %v; rowAt %d; want %d, %v", tc.y, row, frac, c.rowAt(tc.y), tc.row, tc.frac)
		}
	}

	c.list.Position.First, c.list.Position.Offset = 3, 5
	if row, frac := c.RowAt(0); row != 3 || !near(frac, 5/h) {
		t.Fatalf("scrolled: RowAt(0) = %d, %v", row, frac)
	}
	if row := c.rowAt(h - 5); row != 4 {
		t.Fatalf("scrolled: rowAt(%v) = %d, want 4", h-5, row)
	}
	d.frame()

	gtx := metricGtx()
	header := gtx.Dp(d.th.RowHeight) + gtx.Dp(4)
	p := c.list.Position
	if top, ok := c.RowTop(p.First, d.th, gtx); !ok || top != header-p.Offset {
		t.Fatalf("RowTop of the first visible row %d: %d, %v (header %d, offset %d)", p.First, top, ok, header, p.Offset)
	}
	if top, ok := c.RowTop(p.First+2, d.th, gtx); !ok || top != header+2*c.rowH-p.Offset {
		t.Fatalf("RowTop of row %d: %d, %v", p.First+2, top, ok)
	}
	if _, ok := c.RowTop(p.First-1, d.th, gtx); ok {
		t.Fatal("row above the visible ones reported visible")
	}
	if _, ok := c.RowTop(p.First+p.Count, d.th, gtx); ok {
		t.Fatal("row below the visible ones reported visible")
	}
}

// TestColumnListColumnHit: columnAt, borderAt (4 px on either side of the
// right border) and gapAt (before the middle of a column, never in front
// of FixedCols) work in content coordinates, also scrolled sideways.
func TestColumnListColumnHit(t *testing.T) {
	c := NewColumnList([]Column{{Title: "Name", Width: 200}, {Title: "Size", Width: 150}, {Title: "Date", Width: 150}})
	gtx := metricGtx()
	for _, tc := range []struct {
		x                float32
		col, border, gap int
	}{
		{0, 0, -1, 0}, {99, 0, -1, 0}, {100, 0, -1, 1}, {195, 0, -1, 1}, {196, 0, 0, 1}, {200, 1, 0, 1},
		{204, 1, 0, 1}, {205, 1, -1, 1}, {274, 1, -1, 1}, {275, 1, -1, 2}, {350, 2, 1, 2},
		{424, 2, -1, 2}, {425, 2, -1, 3}, {499, 2, 2, 3}, {500, -1, 2, 3}, {600, -1, -1, 3},
	} {
		if got := c.columnAt(gtx, tc.x); got != tc.col {
			t.Fatalf("columnAt(%v) = %d, want %d", tc.x, got, tc.col)
		}
		if got := c.borderAt(gtx, tc.x); got != tc.border {
			t.Fatalf("borderAt(%v) = %d, want %d", tc.x, got, tc.border)
		}
		if got := c.gapAt(gtx, tc.x); got != tc.gap {
			t.Fatalf("gapAt(%v) = %d, want %d", tc.x, got, tc.gap)
		}
	}

	c.scrollX = 60
	if got := c.columnAt(gtx, 150); got != 1 {
		t.Fatalf("scrolled by 60: columnAt(150) = %d, want 1", got)
	}
	if got := c.borderAt(gtx, 290); got != 1 {
		t.Fatalf("scrolled by 60: borderAt(290) = %d, want 1", got)
	}
	if got := c.gapAt(gtx, 50); got != 1 {
		t.Fatalf("scrolled by 60: gapAt(50) = %d, want 1", got)
	}
	c.scrollX = 0

	c.FixedCols = 1
	if got := c.gapAt(gtx, 10); got != 1 {
		t.Fatalf("gapAt in front of the fixed column: %d, want 1", got)
	}
}

// TestColumnListMoveColumn: moveColumn takes the column into the gap and
// the sort marks along; a gap beside the column changes nothing.
func TestColumnListMoveColumn(t *testing.T) {
	cols := func() []Column { return []Column{{Title: "A"}, {Title: "B"}, {Title: "C"}} }
	c := NewColumnList(cols())
	c.Sorts = []SortMark{{Col: 0}, {Col: 2, Level: 2}}
	if to := c.moveColumn(0, 3); to != 2 || !slices.Equal(colTitles(c), []string{"B", "C", "A"}) {
		t.Fatalf("A behind the last: to %d, columns %v", to, colTitles(c))
	}
	if c.Sorts[0].Col != 2 || c.Sorts[1].Col != 1 {
		t.Fatalf("sort marks after the move: %+v", c.Sorts)
	}
	c = NewColumnList(cols())
	c.Sorts = []SortMark{{Col: 0}, {Col: 2}}
	if to := c.moveColumn(2, 0); to != 0 || !slices.Equal(colTitles(c), []string{"C", "A", "B"}) {
		t.Fatalf("C to the front: to %d, columns %v", to, colTitles(c))
	}
	if c.Sorts[0].Col != 1 || c.Sorts[1].Col != 0 {
		t.Fatalf("sort marks after the move: %+v", c.Sorts)
	}
	c = NewColumnList(cols())
	for _, gap := range []int{1, 2} {
		if to := c.moveColumn(1, gap); to != 1 || !slices.Equal(colTitles(c), []string{"A", "B", "C"}) {
			t.Fatalf("B into gap %d: to %d, columns %v", gap, to, colTitles(c))
		}
	}
}

// TestColumnListGridHit: outside ModeDetails an item is hit on its icon
// and name, not in the gap between cells and not behind the last item;
// the next line starts after PerLine items.
func TestColumnListGridHit(t *testing.T) {
	for _, m := range []Mode{ModeList, ModeIcons, ModeLargeIcons} {
		d := newCLDriver(3, m)
		c := d.c
		gtx := metricGtx()
		for i := range 3 {
			r, ok := c.ItemRect(i, d.th, gtx)
			if !ok {
				t.Fatalf("mode %d: item %d not visible", m, i)
			}
			mid := r.Min.Add(r.Size().Div(2))
			p := f32.Pt(float32(mid.X), float32(mid.Y))
			if got := c.gridItemAt(p, 3); got != i {
				t.Fatalf("mode %d: gridItemAt the middle of item %d = %d", m, i, got)
			}
			if got := c.itemAt(gtx, p, 3); got != i {
				t.Fatalf("mode %d: itemAt the middle of item %d = %d", m, i, got)
			}
		}
		// The gap after the cell of item 0.
		o, _ := c.cellOrigin(0)
		if c.gapW <= 0 {
			t.Fatalf("mode %d: no gap between cells", m)
		}
		p := o.Add(image.Pt(c.cellSize(0).X+c.gapW/2, c.cellSize(0).Y/2))
		if got := c.gridItemAt(f32.Pt(float32(p.X), float32(p.Y)), 3); got != -1 {
			t.Fatalf("mode %d: gridItemAt the gap after item 0 = %d", m, got)
		}
		// Where item n would be, in the line of the last item n-1.
		n := c.PerLine() + 1
		d = newCLDriver(n, m)
		c = d.c
		on, ok := c.cellOrigin(n)
		if !ok {
			t.Fatalf("mode %d: the place of item %d is not on screen", m, n)
		}
		h := c.handle(0)
		mid := on.Add(h.Min.Add(h.Size().Div(2)))
		if got := c.gridItemAt(f32.Pt(float32(mid.X), float32(mid.Y)), n); got != -1 {
			t.Fatalf("mode %d: gridItemAt behind the last item = %d", m, got)
		}
		if got := c.gridItemAt(f32.Pt(float32(mid.X), float32(mid.Y)), n+1); got != n {
			t.Fatalf("mode %d: gridItemAt the place of item %d with %d items = %d", m, n, n+1, got)
		}
		// PerLine items fill a line; the next starts a new one.
		d = newCLDriver(3*c.PerLine()+1, m)
		c = d.c
		pl := c.PerLine()
		o0, _ := c.cellOrigin(0)
		o1, _ := c.cellOrigin(pl)
		if m == ModeList {
			if o1.X <= o0.X || o1.Y != o0.Y {
				t.Fatalf("mode %d: item %d at %v, item 0 at %v: not in the next column", m, pl, o1, o0)
			}
		} else if o1.Y <= o0.Y || o1.X != o0.X {
			t.Fatalf("mode %d: item %d at %v, item 0 at %v: not in the next line", m, pl, o1, o0)
		}
		if first, n := c.VisibleRows(); first != 0 || n < pl || n%pl != 0 {
			t.Fatalf("mode %d: VisibleRows %d, %d with %d per line", m, first, n, pl)
		}
	}
}

// TestColumnListEnsureVisible: a row above or below the visible ones is
// scrolled in minimally (fully visible after the next layout); a visible
// row stays where it is.
func TestColumnListEnsureVisible(t *testing.T) {
	d := newCLDriver(100, ModeDetails)
	c := d.c
	gtx := metricGtx()
	fully := func(i int) bool {
		top, ok := c.RowTop(i, d.th, gtx)
		return ok && top >= gtx.Dp(d.th.RowHeight)+gtx.Dp(4) && top+c.rowH <= 300
	}
	c.EnsureVisible(50)
	d.frame()
	if !fully(50) || fully(51) {
		t.Fatalf("after EnsureVisible(50): first %d, offset %d", c.list.Position.First, c.list.Position.Offset)
	}
	first := c.list.Position.First
	c.EnsureVisible(first + 2)
	d.frame()
	if c.list.Position.First != first {
		t.Fatalf("EnsureVisible of a visible row scrolled from %d to %d", first, c.list.Position.First)
	}
	c.EnsureVisible(10)
	d.frame()
	if c.list.Position.First != 10 || c.list.Position.Offset != 0 {
		t.Fatalf("after EnsureVisible(10): first %d, offset %d", c.list.Position.First, c.list.Position.Offset)
	}
}

// near reports whether a and b differ by less than 1e-5.
func near(a, b float32) bool { return a-b < 1e-5 && b-a < 1e-5 }
