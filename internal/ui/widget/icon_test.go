package widget

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// solid returns an image op of px×px pixels in color c.
func solid(px int, c color.NRGBA) paint.ImageOp {
	img := image.NewNRGBA(image.Rect(0, 0, px, px))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return paint.NewImageOp(img)
}

// TestIconBadge: the badge sits at the bottom right of the icon on its
// background and is never faded; without one the icon is drawn alone.
func TestIconBadge(t *testing.T) {
	const px, w = 16, 32
	win, err := headless.NewWindow(w, w)
	if err != nil {
		t.Skipf("headless rendering unavailable: %v", err)
	}
	defer win.Release()
	red, green, blue := color.NRGBA{R: 255, A: 255}, color.NRGBA{G: 255, A: 255}, color.NRGBA{B: 255, A: 255}
	draw := func(ic Icon) *image.RGBA {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(w, w))}
		drawIcon(gtx, ic, 0, px) // the icon at (0, 8)
		if err := win.Frame(&ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: image.Pt(w, w)})
		if err := win.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		return img
	}
	at := func(img *image.RGBA, x, y int) color.RGBA { return img.RGBAAt(x, (w-px)/2+y) }
	bs := BadgeSize(px)
	is := func(c color.RGBA, want color.NRGBA) bool {
		return c.R == want.R && c.G == want.G && c.B == want.B && c.A == 255
	}

	img := draw(Icon{Op: solid(px, red), Ok: true})
	if !is(at(img, 0, 0), red) || !is(at(img, px-1, px-1), red) {
		t.Fatalf("without badge: %v at the top left, %v at the bottom right", at(img, 0, 0), at(img, px-1, px-1))
	}
	img = draw(Icon{Op: solid(px, red), Ok: true, Badge: solid(bs, green), BadgeBg: blue})
	if !is(at(img, 0, 0), red) || !is(at(img, px-1, px-1), green) || !is(at(img, px-bs-1, px-bs-1), blue) {
		t.Errorf("badge: %v at the top left, %v at the bottom right, %v on its border", at(img, 0, 0), at(img, px-1, px-1), at(img, px-bs-1, px-bs-1))
	}
	img = draw(Icon{Op: solid(px, red), Ok: true, Faded: true, Badge: solid(bs, green), BadgeBg: blue})
	if is(at(img, 0, 0), red) || !is(at(img, px-1, px-1), green) {
		t.Errorf("faded: %v at the top left (want faded), %v at the bottom right (want green)", at(img, 0, 0), at(img, px-1, px-1))
	}
	// The mark (hard links) sits at the bottom left, smaller than the
	// badge, and both can be there at once.
	ms := MarkSize(px)
	img = draw(Icon{Op: solid(px, red), Ok: true, Mark: solid(ms, green), BadgeBg: blue})
	if !is(at(img, 0, px-1), green) || !is(at(img, ms, px-ms-1), blue) || !is(at(img, px-1, px-1), red) || !is(at(img, 0, 0), red) {
		t.Errorf("mark: %v at the bottom left, %v on its border, %v at the bottom right, %v at the top left",
			at(img, 0, px-1), at(img, ms, px-ms-1), at(img, px-1, px-1), at(img, 0, 0))
	}
	img = draw(Icon{Op: solid(px, red), Ok: true, Mark: solid(ms, green), Badge: solid(bs, green), BadgeBg: blue})
	if !is(at(img, 0, px-1), green) || !is(at(img, px-1, px-1), green) {
		t.Errorf("mark and badge: %v at the bottom left, %v at the bottom right", at(img, 0, px-1), at(img, px-1, px-1))
	}
	// Raised by 4 px; the badge keeps its place.
	img = draw(Icon{Op: solid(px, red), Ok: true, Raise: 4, Badge: solid(bs, green), BadgeBg: blue})
	if !is(at(img, 0, -4), red) || !is(at(img, 0, px-5), red) || is(at(img, 0, px-4), red) || !is(at(img, px-1, px-1), green) {
		t.Errorf("raised: %v at the new top, %v and %v at the new bottom, badge %v",
			at(img, 0, -4), at(img, 0, px-5), at(img, 0, px-4), at(img, px-1, px-1))
	}
}

// TestToolButtonNotice: a button with Notice has the dot in the accent
// colour at the top right of its icon; without, the icon is untouched
// there.
func TestToolButtonNotice(t *testing.T) {
	const w = 64
	win, err := headless.NewWindow(w, w)
	if err != nil {
		t.Skipf("headless rendering unavailable: %v", err)
	}
	defer win.Release()
	th := theme.New("")
	red := color.NRGBA{R: 255, A: 255}
	var px, h, pad int
	draw := func(notice bool) *image.RGBA {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(w, w))}
		var b Toolbar
		px, pad = gtx.Dp(th.UIIcon), gtx.Dp(th.Pad)
		h = b.Height(gtx, th)
		icon := func(px int, _ bool) Icon { return Icon{Op: solid(px, red), Ok: true} }
		b.Layout(gtx, th, []ToolButton{{Icon: icon, Notice: notice}})
		if err := win.Frame(&ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: image.Pt(w, w)})
		if err := win.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		return img
	}
	is := func(c color.RGBA, want color.NRGBA) bool {
		return c.R == want.R && c.G == want.G && c.B == want.B
	}
	img := draw(false)
	x, y := pad+px-1, (h-px)/2+1 // inside the icon, under the dot
	if !is(img.RGBAAt(x, y), red) {
		t.Fatalf("without the dot: %v", img.RGBAAt(x, y))
	}
	img = draw(true)
	if !is(img.RGBAAt(x, y), th.Accent) {
		t.Fatalf("with the dot: %v, want the accent %v", img.RGBAAt(x, y), th.Accent)
	}
}

// TestToolButtonOn: a button that is On is filled like a pressed one; a
// disabled one or one that is not On is not.
func TestToolButtonOn(t *testing.T) {
	const w = 64
	win, err := headless.NewWindow(w, w)
	if err != nil {
		t.Skipf("headless rendering unavailable: %v", err)
	}
	defer win.Release()
	th := theme.New("")
	draw := func(it ToolButton) color.RGBA {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(w, w))}
		var b Toolbar
		b.Layout(gtx, th, []ToolButton{it})
		if err := win.Frame(&ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: image.Pt(w, w)})
		if err := win.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		return img.RGBAAt(2, 2) // a corner of the button, off the text
	}
	is := func(c color.RGBA, want color.NRGBA) bool {
		return c.R == want.R && c.G == want.G && c.B == want.B
	}
	if c := draw(ToolButton{Text: "x", On: true}); !is(c, th.BarPressed) {
		t.Errorf("On: %v, want %v", c, th.BarPressed)
	}
	for _, it := range []ToolButton{{Text: "x"}, {Text: "x", On: true, Disabled: true}} {
		if c := draw(it); is(c, th.BarPressed) {
			t.Errorf("%+v: drawn pressed", it)
		}
	}
}
