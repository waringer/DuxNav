package widget

import (
	"image"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/op"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// A button of a row of dialog buttons is drawn pressed while the primary
// button is held on it, not while the pointer is off it; a disabled one
// never, also not with Open; Open draws an enabled one pressed.
func TestButtonsPressed(t *testing.T) {
	var router input.Router
	var ops op.Ops
	th := theme.New("")
	labels := []string{"OK", "Cancel"}
	btns := make([]Button, 2)
	enabled := []bool{true, false}
	frame := func(kind pointer.Kind, p image.Point) {
		queuePointer(&router, kind, p)
		gtx := barGtx(&ops, &router, 400)
		Buttons(gtx, th, labels, btns, enabled)
		router.Frame(gtx.Ops)
	}
	frame(pointer.Move, image.Pt(0, 200))
	widths, total := buttonWidths(barGtx(new(op.Ops), &router, 400), th, labels)
	ok := image.Pt(400-total+widths[0]/2, 10)
	cancel := image.Pt(400-widths[1]/2, 10)
	check := func(when string, want ...bool) {
		t.Helper()
		for i, w := range want {
			if btns[i].DrawnPressed() != w {
				t.Errorf("%s: %s pressed %v, want %v", when, labels[i], btns[i].DrawnPressed(), w)
			}
		}
	}
	frame(pointer.Move, ok)
	check("hovered", false, false)
	frame(pointer.Press, ok)
	check("pressed", true, false)
	frame(pointer.Move, image.Pt(ok.X, 200))
	check("dragged off", false, false)
	frame(pointer.Move, ok)
	check("back on it", true, false)
	frame(pointer.Release, ok)
	check("released", false, false)

	frame(pointer.Press, cancel)
	check("disabled", false, false)
	if hot, _ := btns[1].Look(false); hot {
		t.Error("disabled: hovered")
	}
	frame(pointer.Release, cancel)

	btns[0].Open, btns[1].Open = true, true
	frame(pointer.Move, image.Pt(0, 200))
	check("open", true, false)
}

// A button of the IconBar is drawn pressed while the primary button is held
// on it, not while the pointer is off it.
func TestIconBarPressed(t *testing.T) {
	var router input.Router
	var ops op.Ops
	th := theme.New("")
	var b IconBar
	items := []IconButton{{Sym: "a", Tip: "A"}, {Sym: "b", Tip: "B", Off: true}}
	frame := func(kind pointer.Kind, p image.Point) {
		queuePointer(&router, kind, p)
		gtx := barGtx(&ops, &router, 400)
		b.Layout(gtx, th, "Title", items)
		router.Frame(gtx.Ops)
	}
	frame(pointer.Move, image.Pt(0, 200))
	h := b.Height(barGtx(new(op.Ops), &router, 400), th)
	for i := range items {
		c := image.Pt(400-(len(items)-i)*h+h/2, h/2)
		frame(pointer.Move, c)
		if b.buttons[i].DrawnPressed() {
			t.Fatalf("%d: pressed when hovered", i)
		}
		frame(pointer.Press, c)
		if !b.buttons[i].DrawnPressed() || b.buttons[1-i].DrawnPressed() {
			t.Fatalf("%d: pressed %v, other %v", i, b.buttons[i].DrawnPressed(), b.buttons[1-i].DrawnPressed())
		}
		frame(pointer.Move, image.Pt(c.X, 200))
		if b.buttons[i].DrawnPressed() {
			t.Fatalf("%d: pressed when dragged off", i)
		}
		frame(pointer.Release, image.Pt(c.X, 200))
	}
}
