package widget

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// gridDriver renders an IconGrid of 8×2 cells (36 px at 1 px/dp, plus room
// for the scrollbar) at the window origin through a real input router.
type gridDriver struct {
	g      *IconGrid
	th     *theme.Theme
	router input.Router
	ops    op.Ops
	now    time.Duration
	chosen []int
}

// Size of the test grid in px.
const gridW, gridH = 8*36 + 20, 2*36 + 10

func newGridDriver(n int) *gridDriver {
	d := &gridDriver{g: NewIconGrid(), th: theme.New("")}
	d.g.Icon = func(int, int) Icon { return Icon{} }
	d.g.Reset(n, -1)
	d.frame()
	return d
}

func (d *gridDriver) frame() {
	d.ops.Reset()
	gtx := layout.Context{
		Ops:         &d.ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(gridW, gridH)),
		Now:         time.Now(),
		Source:      d.router.Source(),
	}
	if i, ok := d.g.Update(gtx); ok {
		d.chosen = append(d.chosen, i)
	}
	d.g.Layout(gtx, d.th)
	d.router.Frame(gtx.Ops)
}

func (d *gridDriver) key(name key.Name) {
	d.router.Queue(key.Event{Name: name, State: key.Press}, key.Event{Name: name, State: key.Release})
	d.frame()
	d.frame() // layout reveals the cursor
}

func (d *gridDriver) cell(col, row int) f32.Point {
	return f32.Pt(float32(col*36+18), float32(row*36+18))
}

func (d *gridDriver) press(p f32.Point) {
	d.now += time.Second
	d.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p, Time: d.now},
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p, Time: d.now},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p, Time: d.now},
	)
	d.frame()
	d.frame()
}

func TestIconGridMouseAndKeys(t *testing.T) {
	d := newGridDriver(20) // 3 rows, 2 visible
	if d.g.cols != 8 || d.g.rows != 2 {
		t.Fatalf("layout %d×%d", d.g.cols, d.g.rows)
	}
	d.press(d.cell(3, 1)) // chooses at once and focuses
	if len(d.chosen) != 1 || d.chosen[0] != 11 || d.g.Sel != 11 || d.g.Cursor != 11 || !d.g.Focused() {
		t.Fatalf("click: chosen %v sel %d cursor %d focused %v", d.chosen, d.g.Sel, d.g.Cursor, d.g.Focused())
	}
	for i, s := range []struct {
		key         key.Name
		cursor, top int
	}{
		{key.NameRightArrow, 12, 0},
		{key.NameDownArrow, 12, 0}, // no icon 20
		{key.NameLeftArrow, 11, 0},
		{key.NameDownArrow, 19, 1}, // row 2 scrolls in
		{key.NameUpArrow, 11, 1},
		{key.NameUpArrow, 3, 0},
		{key.NameEnd, 19, 1},
		{key.NameHome, 0, 0},
		{key.NamePageDown, 16, 1},
		{key.NamePageUp, 0, 0},
	} {
		d.key(s.key)
		if d.g.Cursor != s.cursor || d.g.top != s.top {
			t.Fatalf("step %d (%s): cursor %d top %d, want %d %d", i, s.key, d.g.Cursor, d.g.top, s.cursor, s.top)
		}
	}
	if len(d.chosen) != 1 || d.g.Sel != 11 {
		t.Fatalf("moving chose: %v sel %d", d.chosen, d.g.Sel)
	}
	d.key(key.NameRightArrow)
	d.key(key.NameReturn)
	d.key(key.NameEnd)
	d.key(key.NameSpace)
	if len(d.chosen) != 3 || d.chosen[1] != 1 || d.chosen[2] != 19 || d.g.Sel != 19 {
		t.Fatalf("enter/space: %v sel %d", d.chosen, d.g.Sel)
	}
	// Wheel up: back to the first row; a click on an empty cell chooses nothing.
	d.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: d.cell(0, 0), Scroll: f32.Pt(0, -40), Time: d.now})
	d.frame()
	if d.g.top != 0 {
		t.Fatalf("scroll: top %d", d.g.top)
	}
	d.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: d.cell(0, 0), Scroll: f32.Pt(0, 40), Time: d.now})
	d.frame()
	d.press(d.cell(7, 1)) // icon 23 does not exist
	if len(d.chosen) != 3 {
		t.Fatalf("empty cell chose %v", d.chosen)
	}
}

// With a message or dimmed, nothing can be chosen; Reset starts over.
func TestIconGridInactive(t *testing.T) {
	d := newGridDriver(20)
	d.g.Message = "No icons in this file."
	d.frame()
	d.press(d.cell(0, 0))
	d.key(key.NameReturn)
	d.g.Message, d.g.Dim = "", true
	d.press(d.cell(1, 0))
	d.key(key.NameRightArrow)
	d.key(key.NameReturn)
	if len(d.chosen) != 0 {
		t.Fatalf("chosen %v", d.chosen)
	}
	d.g.Dim = false
	d.g.Reset(30, 25)
	d.frame()
	d.frame()
	if d.g.Sel != 25 || d.g.Cursor != 25 || d.g.top != 2 {
		t.Fatalf("reset: sel %d cursor %d top %d", d.g.Sel, d.g.Cursor, d.g.top)
	}
	d.g.Reset(5, 9) // out of range: nothing chosen
	if d.g.Sel != -1 || d.g.Cursor != -1 {
		t.Fatalf("reset out of range: %d %d", d.g.Sel, d.g.Cursor)
	}
}

// The scrollbar can be dragged and its track clicked.
func TestIconGridScrollbar(t *testing.T) {
	d := newGridDriver(40) // 5 rows, 2 visible
	x := float32(gridW - 3)
	// Drag the thumb (at the top) down by half the height: 2.5 rows.
	d.now += time.Second
	d.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(x, 10), Time: d.now},
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, 10), Time: d.now},
	)
	d.frame()
	for y := float32(15); y <= 10+gridH/2; y += 5 {
		d.now += 10 * time.Millisecond
		d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y), Time: d.now})
		d.frame()
	}
	d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(x, 10+gridH/2), Time: d.now})
	d.frame()
	if d.g.top < 2 || d.g.top > 3 {
		t.Fatalf("drag: top %d", d.g.top)
	}
	// A click on the track above the thumb scrolls up.
	before := d.g.top
	d.press(f32.Pt(x, 2))
	if d.g.top >= before {
		t.Fatalf("track click: top %d, was %d", d.g.top, before)
	}
	if len(d.chosen) != 0 {
		t.Fatalf("scrollbar chose %v", d.chosen)
	}
}
