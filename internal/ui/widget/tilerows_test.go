package widget

import (
	"image"
	"testing"

	"gioui.org/f32"
)

// flatDriver shows n tiles of ModeLargeIcons whose pictures are half as
// high as the icon, but the first of row 1, which is as high.
func flatDriver(n int) *clDriver {
	d := newCLDriver(n, ModeLargeIcons)
	d.rows.IconHeight = func(i, px int) int {
		if i == d.c.PerLine() {
			return px
		}
		return px / 2
	}
	d.rows.IconHeightVer = 1
	d.frame()
	d.frame()
	return d
}

// TestTileRowHeights: a row is as high as its highest picture; the tops
// add up; rowOf finds the row of a content point.
func TestTileRowHeights(t *testing.T) {
	d := flatDriver(9)
	c := d.c
	if c.PerLine() < 2 {
		t.Fatalf("%d tiles per row", c.PerLine())
	}
	px := c.tileRows.key.px
	if h0, h1 := c.lineH(0), c.lineH(1); h1 != c.tileH || h0 != c.tileH-px+px/2 {
		t.Fatalf("rows %d and %d high, want %d and %d", h0, h1, c.tileH-px+px/2, c.tileH)
	}
	if c.lineTop(2) != c.lineH(0)+c.lineH(1) {
		t.Fatalf("top of row 2 %d", c.lineTop(2))
	}
	for _, y := range []struct{ y, row int }{
		{0, 0}, {c.lineTop(1) - 1, 0}, {c.lineTop(1), 1}, {c.lineTop(2) - 1, 1}, {c.lineTop(2), 2},
	} {
		if got := c.rowOf(y.y); got != y.row {
			t.Errorf("rowOf(%d) = %d, want %d", y.y, got, y.row)
		}
	}

	// Without heights all rows are tileH high again.
	d.rows.IconHeight = nil
	d.frame()
	if c.lineH(0) != c.tileH || c.lineTop(2) != 2*c.tileH {
		t.Fatalf("without heights: %d, %d", c.lineH(0), c.lineTop(2))
	}
}

// TestTileRowHits: a click on a picture finds it in rows of different
// heights; one above a low picture finds nothing.
func TestTileRowHits(t *testing.T) {
	d := flatDriver(9)
	c := d.c
	pl, pad, px := c.PerLine(), int(tilePad), c.tileRows.key.px
	for i := range 2 * pl {
		o, ok := c.cellOrigin(i)
		if !ok {
			t.Fatalf("item %d not on screen", i)
		}
		h := px / 2
		if i == pl {
			h = px
		}
		band := c.bandH(i / pl)
		p := o.Add(image.Pt(c.cellSize(i).X/2, pad+band-h/2))
		if got := c.gridItemAt(f32.Pt(float32(p.X), float32(p.Y)), 9); got != i {
			t.Fatalf("the middle of picture %d (row top %d): item %d", i, o.Y, got)
		}
	}
	// Above the low picture next to the high one.
	o, _ := c.cellOrigin(pl + 1)
	p := o.Add(image.Pt(c.cellSize(pl+1).X/2, pad+4))
	if got := c.gridItemAt(f32.Pt(float32(p.X), float32(p.Y)), 9); got != -1 {
		t.Fatalf("above a low picture: item %d", got)
	}
}

// TestTileRowEnsureVisible: a row below the view is scrolled fully into
// it, one above to its top.
func TestTileRowEnsureVisible(t *testing.T) {
	d := flatDriver(60)
	c := d.c
	pl := c.PerLine()
	last := 59
	c.EnsureVisible(last)
	d.frame()
	o, ok := c.cellOrigin(last)
	if !ok || o.Y < 0 || o.Y+c.lineH(last/pl) > c.rowsH {
		t.Fatalf("last row at %d (ok %v), %d high, view %d", o.Y, ok, c.lineH(last/pl), c.rowsH)
	}
	if o.Y+c.lineH(last/pl) < c.rowsH-1 {
		t.Fatalf("scrolled too far: last row ends at %d of %d", o.Y+c.lineH(last/pl), c.rowsH)
	}
	c.EnsureVisible(pl) // row 1
	d.frame()
	if o, ok := c.cellOrigin(pl); !ok || o.Y != 0 {
		t.Fatalf("row 1 at %d (ok %v)", o.Y, ok)
	}
}

// TestEnsureVisibleFits: in Details a last line that is fully shown does
// not scroll (the fill column kept the strip of the scrollbar for a frame,
// the columns twitched); one cut off at the bottom scrolls just as far as
// it ends at the edge.
func TestEnsureVisibleFits(t *testing.T) {
	cols := []Column{{Title: "Name", Width: 100, Fill: true}, {Title: "Size", Width: 80}}
	d := newCLDriver(5, ModeDetails, cols...)
	c := d.c
	w := c.ShownWidth(0)
	c.EnsureVisible(4)
	if p := c.list.Position; p.First != 0 || p.Offset != 0 {
		t.Fatalf("all fit: scrolled to %+v", p)
	}
	d.frame()
	if c.ShownWidth(0) != w {
		t.Fatalf("name column %v, was %v", c.ShownWidth(0), w)
	}

	d = newCLDriver(50, ModeDetails, cols...)
	c = d.c
	full := c.rowsH / c.rowH // fully shown lines
	c.EnsureVisible(full - 1)
	if p := c.list.Position; p.First != 0 || p.Offset != 0 {
		t.Fatalf("line %d fully shown: scrolled to %+v", full-1, p)
	}
	c.EnsureVisible(full) // cut off at the bottom
	d.frame()
	top, ok := c.RowTop(full, d.th, d.gtx())
	if !ok || top+c.rowH != c.HeaderHeight()+c.rowsH {
		t.Fatalf("line %d ends at %d, the view at %d", full, top+c.rowH, c.HeaderHeight()+c.rowsH)
	}
}
