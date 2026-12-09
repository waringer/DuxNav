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
}
