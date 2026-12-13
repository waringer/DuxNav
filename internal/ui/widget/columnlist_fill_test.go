package widget

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// fillDriver lays out a list of Name (200 dp, filling) and Kind (100 dp)
// at a width of w px through a router.
type fillDriver struct {
	th     *theme.Theme
	router input.Router
	ops    op.Ops
	c      *ColumnList
	rows   Rows
	w      int
}

func newFillDriver() *fillDriver {
	d := &fillDriver{th: theme.New(""), w: 400}
	d.c = NewColumnList([]Column{{ID: "name", Title: "Name", Width: 200, Fill: true}, {ID: "kind", Title: "Kind", Width: 100}})
	d.rows = Rows{N: 3, Cursor: -1, Content: 1,
		Selected: func(int) bool { return false },
		Cell:     func(i, j int) Cell { return Cell{Text: "file name"} },
	}
	d.frame()
	d.frame()
	return d
}

func (d *fillDriver) frame() {
	d.ops.Reset()
	gtx := layout.Context{Ops: &d.ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(d.w, 300)), Source: d.router.Source()}
	d.c.Update(gtx, d.rows.N)
	d.c.Layout(gtx, d.th, d.rows)
	d.router.Frame(gtx.Ops)
}

// press sends a primary press and release at x in the header.
func (d *fillDriver) press(x float32, mods key.Modifiers) {
	p := f32.Pt(x, float32(d.th.RowHeight)/2)
	for _, k := range []pointer.Kind{pointer.Move, pointer.Press, pointer.Release} {
		e := pointer.Event{Kind: k, Source: pointer.Mouse, Position: p, Modifiers: mods}
		if k == pointer.Press {
			e.Buttons = pointer.ButtonPrimary
		}
		d.router.Queue(e)
	}
	d.frame()
}

// TestColumnFillFollowsWidth: the fill column takes what the others leave
// of the list width, grows and shrinks with it but never below its own
// width; then the list scrolls sideways. Header borders lie at the shown
// widths.
func TestColumnFillFollowsWidth(t *testing.T) {
	d := newFillDriver()
	c := d.c
	for _, tc := range []struct{ w, name int }{{400, 300}, {600, 500}, {250, 200}, {400, 300}} {
		d.w = tc.w
		d.frame()
		if got := int(c.ShownWidth(0)); got != tc.name {
			t.Fatalf("list %d: name shows %d, want %d", tc.w, got, tc.name)
		}
		if c.Columns[0].Width != 200 {
			t.Fatalf("list %d: own width changed to %v", tc.w, c.Columns[0].Width)
		}
		if bar := !c.HBar().Empty(); bar != (tc.w < 300) {
			t.Fatalf("list %d: horizontal scrollbar %v", tc.w, bar)
		}
	}
	// The border of Name is where it shows, not at its own width.
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	if got := c.borderAt(gtx, 300); got != 0 {
		t.Fatalf("border at 300: %d, want 0", got)
	}
	if got := c.columnAt(gtx, 250); got != 0 {
		t.Fatalf("column at 250: %d, want 0", got)
	}

	// Without a fill column the columns keep their widths.
	c.Columns[0].Fill = false
	d.frame()
	if got := int(c.ShownWidth(0)); got != 200 {
		t.Fatalf("without fill: name shows %d", got)
	}
}

// TestColumnFillDragAndFit: dragging the border of the fill column starts
// at the width it shows and sets its own width; a double click on a
// border fits that column only, with Ctrl all of them.
func TestColumnFillDragAndFit(t *testing.T) {
	d := newFillDriver()
	c := d.c

	// Drag the border of Name (shown at 300) to 350: its own width is 350
	// and so the list scrolls.
	y := float32(d.th.RowHeight) / 2
	for _, e := range []pointer.Event{
		{Kind: pointer.Move, Position: f32.Pt(300, y)},
		{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: f32.Pt(300, y)},
		{Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: f32.Pt(350, y)},
		{Kind: pointer.Release, Position: f32.Pt(350, y)},
	} {
		e.Source = pointer.Mouse
		d.router.Queue(e)
	}
	d.frame()
	d.frame()
	if c.Columns[0].Width != 350 || c.HBar().Empty() {
		t.Fatalf("after drag: width %v, bar %v", c.Columns[0].Width, c.HBar())
	}
	c.Columns[0].Width = 200
	d.frame()

	// Double click on the border of Kind (at 400): Kind fits, Name keeps
	// its width and fills the rest.
	d.press(399, 0)
	d.press(399, 0)
	d.frame()
	kind := c.Columns[1].Width
	if kind == 100 || c.Columns[0].Width != 200 {
		t.Fatalf("double click: name %v, kind %v", c.Columns[0].Width, kind)
	}
	if got := int(c.ShownWidth(0) + kind); got != 400 {
		t.Fatalf("double click: columns show %d, list 400", got)
	}

	// Ctrl+double click: all columns fit.
	c.Columns[1].Width = 100
	d.frame()
	d.frame()
	d.press(399, key.ModShortcut)
	d.press(399, key.ModShortcut)
	d.frame()
	if c.Columns[0].Width == 200 || c.Columns[1].Width != kind {
		t.Fatalf("Ctrl+double click: name %v, kind %v (fitted %v)", c.Columns[0].Width, c.Columns[1].Width, kind)
	}
}
