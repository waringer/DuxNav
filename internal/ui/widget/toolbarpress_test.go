package widget

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

// pointerAt queues a pointer event of kind at p (with the primary button
// held for presses and moves) and lays out the next frame at width w.
func (d *toolbarDriver) pointerAt(w int, kind pointer.Kind, p f32.Point, mods key.Modifiers) {
	ev := pointer.Event{Kind: kind, Source: pointer.Mouse, Position: p, Modifiers: mods}
	if kind != pointer.Release {
		ev.Buttons = pointer.ButtonPrimary
	}
	d.router.Queue(ev)
	d.frame(w)
}

// centre is the middle of r.
func centre(r image.Rectangle) f32.Point {
	return f32.Pt(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
}

// A button is drawn pressed while the primary button is held on it, not
// while the pointer is off it; disabled buttons and separators never.
func TestToolbarPressed(t *testing.T) {
	d := newToolbarDriver()
	d.frame(800)
	check := func(when string, want ToolClick) {
		t.Helper()
		if got := d.b.Pressed(); got.Index != want.Index || got.Arrow != want.Arrow {
			t.Errorf("%s: pressed %+v, want %+v", when, got, want)
		}
	}
	check("at the start", ToolClick{Index: -1})
	at := centre(d.b.Rect(0))
	d.pointerAt(800, pointer.Move, at, 0)
	check("hovered", ToolClick{Index: -1})
	d.pointerAt(800, pointer.Press, at, 0)
	check("pressed", ToolClick{Index: 0})
	d.pointerAt(800, pointer.Move, f32.Pt(at.X, 200), 0)
	check("dragged off", ToolClick{Index: -1})
	d.pointerAt(800, pointer.Move, at, 0)
	check("back on it", ToolClick{Index: 0})
	d.pointerAt(800, pointer.Release, at, 0)
	check("released", ToolClick{Index: -1})

	for _, i := range []int{2, 3} { // the separator, Delete (disabled)
		at := centre(d.b.Rect(i))
		d.pointerAt(800, pointer.Press, at, 0)
		check("pressed on a separator or a disabled button", ToolClick{Index: -1})
		d.pointerAt(800, pointer.Release, at, 0)
	}
}

// A press with Alt that became a drag does not show the button pressed.
func TestToolbarPressedDrag(t *testing.T) {
	d := newToolbarDriver()
	d.items = []ToolButton{{Text: "A button with a rather long text"}}
	d.b.AltDrag = true
	d.frame(800)
	r := d.b.Rect(0)
	from := f32.Pt(float32(r.Min.X+20), 20)
	d.pointerAt(800, pointer.Press, from, key.ModAlt)
	if d.b.Pressed().Index != 0 {
		t.Fatalf("Alt press: pressed %+v", d.b.Pressed())
	}
	to := from.Add(f32.Pt(60, 0))
	if !image.Pt(int(to.X), int(to.Y)).In(r) {
		t.Fatalf("%v is off the button %v", to, r)
	}
	d.pointerAt(800, pointer.Move, to, key.ModAlt)
	if !d.b.Dragging() {
		t.Fatal("no drag")
	}
	if got := d.b.Pressed(); got.Index != -1 {
		t.Errorf("dragged: pressed %+v", got)
	}
	d.pointerAt(800, pointer.Release, to, key.ModAlt)
}

// The arrow of a split button is pressed apart from its main part; a menu
// button is pressed as a whole (Arrow, as its clicks).
func TestToolbarPressedParts(t *testing.T) {
	d := newToolbarDriver()
	d.items = []ToolButton{
		{Text: "Go", Menu: true},
		{Text: "Copy", Split: true},
	}
	d.frame(800)
	main := d.b.Rect(1)
	main.Max.X = d.b.ArrowRect(1).Min.X
	for _, c := range []struct {
		r    image.Rectangle
		want ToolClick
	}{
		{d.b.Rect(0), ToolClick{Index: 0, Arrow: true}},
		{main, ToolClick{Index: 1}},
		{d.b.ArrowRect(1), ToolClick{Index: 1, Arrow: true}},
	} {
		d.pointerAt(800, pointer.Press, centre(c.r), 0)
		if got := d.b.Pressed(); got != c.want {
			t.Errorf("press at %v: pressed %+v, want %+v", c.r, got, c.want)
		}
		d.pointerAt(800, pointer.Release, centre(c.r), 0)
	}
}

// Open draws the button whose menu is open pressed without a press: a
// menu button, the arrow of a split button, the more button.
func TestToolbarOpen(t *testing.T) {
	d := newToolbarDriver()
	d.items = []ToolButton{
		{Text: "Go", Menu: true},
		{Text: "Copy", Split: true},
		{Text: "Move"},
		{Text: "Rename"},
		{Text: "Delete"},
	}
	full := 800
	for _, c := range []struct {
		open ToolClick
		w    int
		want ToolClick
	}{
		{ToolClick{Index: 0, Arrow: true}, full, ToolClick{Index: 0, Arrow: true}},
		{ToolClick{Index: 1, Arrow: true}, full, ToolClick{Index: 1, Arrow: true}},
		{ToolClick{Index: 1}, full, ToolClick{Index: -1}},              // no menu of the main part
		{ToolClick{Index: 2, Arrow: true}, full, ToolClick{Index: -1}}, // no menu button
		{ToolClick{Index: ToolMore}, 150, ToolClick{Index: ToolMore}},
	} {
		d.b.Open = &c.open
		d.frame(c.w)
		if got := d.b.Pressed(); got != c.want {
			t.Errorf("open %+v at %d: pressed %+v, want %+v", c.open, c.w, got, c.want)
		}
	}
	d.b.Open = nil
	d.frame(150)
	if got := d.b.Pressed(); got.Index != -1 {
		t.Errorf("no menu: pressed %+v", got)
	}
}
