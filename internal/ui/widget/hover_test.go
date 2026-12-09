package widget

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// hoverDriver lays out a ColumnList or a Tree of 400×300 px through a
// router.
type hoverDriver struct {
	th     *theme.Theme
	router input.Router
	ops    op.Ops
	draw   func(gtx layout.Context)
}

func (d *hoverDriver) frame() {
	d.ops.Reset()
	gtx := layout.Context{Ops: &d.ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(400, 300)), Source: d.router.Source()}
	d.draw(gtx)
	d.router.Frame(gtx.Ops)
}

func (d *hoverDriver) queue(evs ...pointer.Event) {
	for _, e := range evs {
		e.Source = pointer.Mouse
		d.router.Queue(e)
	}
	d.frame()
	d.frame()
}

func (d *hoverDriver) move(p f32.Point) { d.queue(pointer.Event{Kind: pointer.Move, Position: p}) }

// newListHover returns a driver of a list with n rows in mode m.
func newListHover(n int, m Mode) (*hoverDriver, *ColumnList) {
	d := &hoverDriver{th: theme.New("")}
	c := NewColumnList([]Column{{Title: "Name", Width: 200}, {Title: "Kind", Width: 100}})
	c.Mode = m
	rows := Rows{N: n, Cursor: -1, Content: 1,
		Selected: func(i int) bool { return i == 1 },
		Cell:     func(i, j int) Cell { return Cell{Text: "file name"} },
		Icon:     func(i, px int) Icon { return Icon{} },
	}
	d.draw = func(gtx layout.Context) {
		c.Update(gtx, rows.N)
		c.Layout(gtx, d.th, rows)
	}
	d.frame()
	d.frame()
	return d, c
}

// itemCenter returns the centre of item i of c, relative to the list.
func itemCenter(t *testing.T, d *hoverDriver, c *ColumnList, i int) f32.Point {
	t.Helper()
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	r, ok := c.ItemRect(i, d.th, gtx)
	if !ok {
		t.Fatalf("item %d not visible", i)
	}
	p := r.Min.Add(r.Size().Div(2))
	return f32.Pt(float32(p.X), float32(p.Y))
}

// TestColumnListHover: the item under the mouse is the hovered one, in
// every mode, also selected ones; none on the free area, over the
// scrollbar, while a button is down or after the mouse left. Scrolling
// moves it to the item now under the mouse.
func TestColumnListHover(t *testing.T) {
	for _, m := range []Mode{ModeDetails, ModeList, ModeIcons, ModeLargeIcons} {
		d, c := newListHover(3, m)
		for i := range 3 {
			d.move(itemCenter(t, d, c, i))
			if got := c.Hovered(); got != i {
				t.Fatalf("mode %d: hovered %d over item %d", m, got, i)
			}
		}
		d.move(f32.Pt(390, 290)) // below or beside the items
		if got := c.Hovered(); got != -1 {
			t.Fatalf("mode %d: hovered %d on the free area", m, got)
		}
		d.move(itemCenter(t, d, c, 0))
		d.queue(pointer.Event{Kind: pointer.Leave, Position: f32.Pt(-10, -10)})
		if got := c.Hovered(); got != -1 {
			t.Fatalf("mode %d: hovered %d after leaving", m, got)
		}
	}

	d, c := newListHover(100, ModeDetails)
	p := itemCenter(t, d, c, 2)
	d.move(p)
	if c.Hovered() != 2 {
		t.Fatalf("hovered %d over row 2", c.Hovered())
	}
	c.list.Position.First += 5 // scrolled, the mouse rests
	d.frame()
	d.frame()
	if got := c.Hovered(); got != 7 {
		t.Fatalf("hovered %d after scrolling by 5", got)
	}
	d.queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: p})
	if got := c.Hovered(); got != -1 {
		t.Fatalf("hovered %d with the button down", got)
	}
	d.queue(pointer.Event{Kind: pointer.Release, Position: p})
	if got := c.Hovered(); got != 7 {
		t.Fatalf("hovered %d after the release", got)
	}
	d.move(f32.Pt(399, p.Y))
	if got := c.Hovered(); got != -1 {
		t.Fatalf("hovered %d over the scrollbar", got)
	}

	// NameOnly: only on icon and name.
	d, c = newListHover(3, ModeDetails)
	c.NameOnly = true
	d.frame()
	d.move(itemCenter(t, d, c, 1))
	if got := c.Hovered(); got != 1 {
		t.Fatalf("NameOnly: hovered %d on the name", got)
	}
	d.move(f32.Pt(250, itemCenter(t, d, c, 1).Y))
	if got := c.Hovered(); got != -1 {
		t.Fatalf("NameOnly: hovered %d beside the name", got)
	}
}

// TestTreeHover: the row under the mouse is the hovered one; none below
// the rows, while a button is down or after the mouse left.
func TestTreeHover(t *testing.T) {
	d := &hoverDriver{th: theme.New("")}
	tr := NewTree()
	rows := TreeRows{N: 3, Cursor: -1, Row: func(i int) TreeRow { return TreeRow{Label: "folder", Current: i == 1} }}
	d.draw = func(gtx layout.Context) {
		tr.Update(gtx, rows)
		tr.Layout(gtx, d.th, rows)
	}
	d.frame()
	d.frame()
	at := func(i int) f32.Point { return f32.Pt(50, float32(i*tr.rowH+tr.rowH/2)) }
	for i := range 3 {
		d.move(at(i))
		if got := tr.Hovered(); got != i {
			t.Fatalf("hovered %d over row %d", got, i)
		}
	}
	d.move(at(5))
	if got := tr.Hovered(); got != -1 {
		t.Fatalf("hovered %d below the rows", got)
	}
	d.move(at(0))
	d.queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: at(0)})
	if got := tr.Hovered(); got != -1 {
		t.Fatalf("hovered %d with the button down", got)
	}
	d.queue(pointer.Event{Kind: pointer.Release, Position: at(0)},
		pointer.Event{Kind: pointer.Leave, Position: f32.Pt(-10, -10)})
	if got := tr.Hovered(); got != -1 {
		t.Fatalf("hovered %d after leaving", got)
	}
}
