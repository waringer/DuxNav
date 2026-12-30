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

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
)

// toolbarDriver lays out a Toolbar at a given width.
type toolbarDriver struct {
	b      Toolbar
	th     *theme.Theme
	router input.Router
	ops    op.Ops
	items  []ToolButton
	now    time.Time
}

func newToolbarDriver() *toolbarDriver {
	return &toolbarDriver{th: theme.New(""), now: time.Now(), items: []ToolButton{
		{Text: "Copy", Tip: "Copy it"},
		{Text: "Move"},
		{Separator: true},
		{Text: "Delete", Disabled: true},
		{Text: "Undo"},
	}}
}

// frame lays the bar out at width w and returns its result.
func (d *toolbarDriver) frame(w int) ToolClick {
	d.ops.Reset()
	gtx := layout.Context{Ops: &d.ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(w, 40)), Now: d.now, Source: d.router.Source()}
	got := d.b.Layout(gtx, d.th, d.items)
	d.router.Frame(gtx.Ops)
	return got
}

// click clicks at the centre of r and returns the result of the next frame.
func (d *toolbarDriver) click(w int, r image.Rectangle) ToolClick {
	at := f32.Pt(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
	d.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
	)
	return d.frame(w)
}

// A click reports the button; a disabled button and a separator report
// nothing.
func TestToolbarClick(t *testing.T) {
	d := newToolbarDriver()
	d.frame(800)
	if d.b.Hidden() != len(d.items) || !d.b.MoreRect().Empty() {
		t.Fatalf("hidden %d, more %v at full width", d.b.Hidden(), d.b.MoreRect())
	}
	for i, want := range []int{0, 1, -1, -1, 4} {
		if got := d.click(800, d.b.Rect(i)); got.Index != want || got.Arrow {
			t.Errorf("click on %d: got %+v, want %d", i, got, want)
		}
	}
	// Buttons follow each other from the left.
	if r0, r1 := d.b.Rect(0), d.b.Rect(1); r0.Min.X != 0 || r1.Min.X != r0.Max.X {
		t.Errorf("rects %v %v", r0, r1)
	}
}

// Buttons that do not fit are left out from the end, without a separator
// at the end; the more button reports ToolMore.
func TestToolbarOverflow(t *testing.T) {
	d := newToolbarDriver()
	d.frame(800)
	// Room for Copy, Move and the separator, plus the more button.
	w := d.b.Rect(2).Max.X + d.b.Height(layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}, d.th)
	d.frame(w)
	if got := d.b.Hidden(); got != 2 {
		t.Fatalf("first hidden %d, want 2 (the separator is dropped too)", got)
	}
	if !d.b.Rect(2).Empty() || !d.b.Rect(4).Empty() || d.b.Rect(1).Empty() {
		t.Fatalf("rects %v %v %v", d.b.Rect(1), d.b.Rect(2), d.b.Rect(4))
	}
	mr := d.b.MoreRect()
	if mr.Empty() || mr.Max.X != w {
		t.Fatalf("more button %v, want at the right end of %d", mr, w)
	}
	if got := d.click(w, mr); got.Index != ToolMore {
		t.Fatalf("click on more: got %+v, want ToolMore", got)
	}
	// Wider again: all fit, no more button.
	d.frame(800)
	if d.b.Hidden() != len(d.items) || !d.b.MoreRect().Empty() {
		t.Fatalf("hidden %d, more %v after widening", d.b.Hidden(), d.b.MoreRect())
	}
}

// The tooltip shows after the delay over an enabled button, not over a
// disabled one.
func TestToolbarTip(t *testing.T) {
	d := newToolbarDriver()
	d.frame(800)
	hover := func(i int) string {
		r := d.b.Rect(i)
		d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(r.Min.X+2), float32(r.Min.Y+2))})
		d.frame(800)
		d.now = d.now.Add(tipDelay)
		d.frame(800)
		return d.b.TipShown()
	}
	if got := hover(0); got != "Copy it" {
		t.Errorf("tip over Copy %q", got)
	}
	if got := hover(3); got != "" {
		t.Errorf("tip over the disabled button %q", got)
	}
}

// Moves with Alt over the bar, also over a button, set AltOver; a move
// without Alt and leaving clear it. A press with Alt on the grip drags the
// bar (ToolGrip), beside it the button; without Alt the grip clicks the
// button below it.
func TestToolbarGrip(t *testing.T) {
	d := newToolbarDriver()
	d.b.AltDrag, d.b.Grip = true, true
	d.frame(800)
	move := func(x float32, mods key.Modifiers) {
		d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(x, 20), Modifiers: mods})
		d.frame(800)
	}
	move(20, key.ModAlt) // over Copy
	if !d.b.AltOver() {
		t.Fatal("no AltOver with Alt over a button")
	}
	move(20, 0)
	if d.b.AltOver() {
		t.Fatal("AltOver without Alt")
	}
	move(500, key.ModAlt) // the free part
	if !d.b.AltOver() {
		t.Fatal("no AltOver over the free part")
	}
	move(900, key.ModAlt) // outside
	if d.b.AltOver() {
		t.Fatal("AltOver after leaving")
	}

	drag := func(x float32) ToolDrag {
		from, to := f32.Pt(x, 20), f32.Pt(x+40, 20)
		d.router.Queue(
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: from, Modifiers: key.ModAlt},
			pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: to, Modifiers: key.ModAlt},
		)
		c := d.frame(800)
		d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: to, Modifiers: key.ModAlt})
		d.frame(800)
		return c.Drag
	}
	if got := drag(3); got.Kind != ToolDragMoved || got.Index != ToolGrip {
		t.Fatalf("drag at the grip %+v", got)
	}
	if got := drag(float32(d.b.Rect(1).Min.X + 10)); got.Kind != ToolDragMoved || got.Index != 1 {
		t.Fatalf("drag of Move %+v", got)
	}
	if got := d.click(800, image.Rect(0, 0, 6, 40)); got.Index != 0 {
		t.Fatalf("click on the grip without Alt %+v", got)
	}
}

// A menu button reports Arrow for a click anywhere; a split button reports
// its main part and its arrow apart, and the arrow stays active while the
// main part is greyed.
func TestToolbarMenuButtons(t *testing.T) {
	d := newToolbarDriver()
	d.items = []ToolButton{
		{Text: "Go", Menu: true},
		{Text: "Copy", Split: true},
		{Text: "Undo", Split: true, Disabled: true},
	}
	d.frame(800)
	if !d.b.ArrowRect(0).Empty() || d.b.ArrowRect(1).Empty() {
		t.Fatalf("arrows %v %v", d.b.ArrowRect(0), d.b.ArrowRect(1))
	}
	if a, r := d.b.ArrowRect(1), d.b.Rect(1); a.Max.X != r.Max.X || a.Min.X <= r.Min.X {
		t.Fatalf("arrow %v not at the right end of %v", a, r)
	}
	main := func(i int) image.Rectangle { r := d.b.Rect(i); r.Max.X = r.Min.X + 4; return r }
	for _, c := range []struct {
		r    image.Rectangle
		want ToolClick
	}{
		{d.b.Rect(0), ToolClick{Index: 0, Arrow: true}},
		{main(1), ToolClick{Index: 1, Arrow: false}},
		{d.b.ArrowRect(1), ToolClick{Index: 1, Arrow: true}},
		{main(2), ToolClick{Index: -1, Arrow: false}},
		{d.b.ArrowRect(2), ToolClick{Index: 2, Arrow: true}},
	} {
		if got := d.click(800, c.r); got.Index != c.want.Index || got.Arrow != c.want.Arrow {
			t.Errorf("click at %v: got %+v, want %+v", c.r, got, c.want)
		}
	}
}

// Icon sets the size of the icons: the bar grows to Icon+8, the buttons
// (icon between two pads) and the square more button with it, and the icons are asked in that
// size.
func TestToolbarIconSize(t *testing.T) {
	d := newToolbarDriver()
	var asked []int
	icon := func(px int, off bool) Icon {
		asked = append(asked, px)
		return Icon{}
	}
	d.items = []ToolButton{{Icon: icon}, {Icon: icon, Text: "Copy"}, {Icon: icon}}
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	d.frame(800)
	small, w0, w1 := d.b.Height(gtx, d.th), d.b.Rect(0).Dx(), d.b.Rect(1).Dx()
	if small != int(d.th.BarHeight) || asked[0] != int(d.th.UIIcon) {
		t.Fatalf("small: height %d, icon %d", small, asked[0])
	}

	d.b.Icon = 24
	asked = nil
	d.frame(800)
	h := d.b.Height(gtx, d.th)
	if want := max(int(d.th.BarHeight), 32); h != want {
		t.Fatalf("large: height %d, want %d", h, want)
	}
	if want := max(2*int(d.th.Pad)+24, h); d.b.Rect(0).Dy() != h || d.b.Rect(0).Dx() != want {
		t.Fatalf("large: icon button %v, want %dx%d", d.b.Rect(0), want, h)
	}
	if got := d.b.Rect(1).Dx(); got != w1+24-int(d.th.UIIcon) {
		t.Fatalf("large: button with text %d wide, want %d (small %d, %d)", got, w1+24-int(d.th.UIIcon), w0, w1)
	}
	for _, px := range asked {
		if px != 24 {
			t.Fatalf("large: icons asked in %v", asked)
		}
	}
	// Too narrow for all: the more button is square at the new height, so
	// room for button 1 plus a more button of the small height is too
	// little for both.
	w := d.b.Rect(1).Max.X + int(d.th.BarHeight)
	d.frame(w)
	if mr := d.b.MoreRect(); mr.Dx() != h || mr.Dy() != h || d.b.Hidden() != 1 {
		t.Fatalf("large overflow: more %v, hidden %d, height %d", mr, d.b.Hidden(), h)
	}
}

// Gap puts room before the buttons: at the left, with End at their right;
// the grip starts at the first button, a click in the gap hits nothing.
// Too narrow for the gap, the buttons start at the left edge (U1f1).
func TestToolbarGap(t *testing.T) {
	d := newToolbarDriver()
	d.b.Gap = 50
	d.frame(800)
	w := d.b.Rect(len(d.items)-1).Max.X - 50 // the width of the buttons
	if r := d.b.Rect(0); r.Min.X != 50 || d.b.GripX() != 50 || d.b.InsertX(d.b.Hidden()) != 50+w {
		t.Fatalf("left: first button %v, grip %d", r, d.b.GripX())
	}
	if got := d.click(800, image.Rect(0, 0, 50, 40)); got.Index != -1 {
		t.Fatalf("click in the gap: %+v", got)
	}
	if got := d.click(800, d.b.Rect(0)); got.Index != 0 {
		t.Fatalf("click on the first button: %+v", got)
	}
	d.b.End = true
	d.frame(800)
	if r := d.b.Rect(0); r.Min.X != 800-50-w || d.b.GripX() != r.Min.X || d.b.InsertX(d.b.Hidden()) != 800-50 {
		t.Fatalf("end: first button %v, grip %d", r, d.b.GripX())
	}
	d.b.End = false
	d.frame(w + 20)
	if r := d.b.Rect(0); r.Min.X != 20 {
		t.Fatalf("narrow: first button %v", r)
	}
	// Too narrow for all: the gap stays before the buttons, with End after
	// the more button.
	n := 50 + w*3/4
	d.frame(n)
	if mr := d.b.MoreRect(); mr.Empty() || mr.Max.X != n || d.b.Rect(0).Min.X != 50 || d.b.GripX() != 50 {
		t.Fatalf("overflow: more %v, first button %v", mr, d.b.Rect(0))
	}
	if last := d.b.Rect(d.b.Hidden() - 1); last.Max.X > n-d.b.MoreRect().Dx() {
		t.Fatalf("overflow: last shown %v under the more button %v", last, d.b.MoreRect())
	}
	d.b.End = true
	d.frame(n)
	if mr := d.b.MoreRect(); mr.Empty() || mr.Max.X != n-50 || d.b.Rect(0).Min.X != 0 {
		t.Fatalf("overflow end: more %v, first button %v", mr, d.b.Rect(0))
	}
	if last := d.b.Rect(d.b.Hidden() - 1); last.Max.X > d.b.MoreRect().Min.X {
		t.Fatalf("overflow end: last shown %v under the more button %v", last, d.b.MoreRect())
	}
}

// TestToolbarMoreTip: the tip of the more button follows the language.
func TestToolbarMoreTip(t *testing.T) {
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	i18n.Use(c)
	t.Cleanup(func() { i18n.Use(nil) })
	d := newToolbarDriver()
	d.frame(800)
	w := d.b.Rect(2).Max.X + d.b.Height(layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}, d.th)
	d.frame(w)
	d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: centre(d.b.MoreRect())})
	d.frame(w)
	d.now = d.now.Add(tipDelay)
	d.frame(w)
	if got := d.b.TipShown(); got != "Weitere Knöpfe" {
		t.Errorf("tip %q", got)
	}
}
