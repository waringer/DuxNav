package widget

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// Icon is a file icon drawn before a text (list rows, tree rows, tabs, the
// path bar).
type Icon struct {
	Op    paint.ImageOp
	Ok    bool // Op is set; else the slot stays empty
	Faded bool // drawn half transparent (hidden files, missing favorites)
	// Badge, if set, is drawn small at the bottom right on a BadgeBg square,
	// never faded (sources of running copies).
	Badge   paint.ImageOp
	BadgeBg color.NRGBA
	// Mark, if set, is drawn small at the bottom left the same way (files
	// with hard links).
	Mark paint.ImageOp
	// Size, if 0 < Size < px, draws it at Size×Size, at the bottom in the
	// middle of the px×px place (in the icon modes: a file icon standing
	// for a picture lower than the place, until its thumbnail is made).
	Size int
	// Raise draws Op that many px higher, not Badge and Mark (rows of a
	// list: a thumbnail stands at the bottom of its square, in a row it
	// belongs in the middle).
	Raise int
}

// BadgeSize is the side of the badge of an icon of px×px pixels.
func BadgeSize(px int) int { return max(px*5/8, 8) }

// MarkSize is the side of the mark of an icon of px×px pixels: smaller
// than the badge, so both fit side by side.
func MarkSize(px int) int { return max(px/2, 7) }

// IconFunc returns an icon at px×px pixels; nil means no icon slot.
type IconFunc func(px int) Icon

// iconSlot is the width of an icon slot before a text: padding and icon.
func iconSlot(gtx layout.Context, th *theme.Theme) int {
	return gtx.Dp(th.Pad) + gtx.Dp(th.IconSize)
}

// drawIcon draws ic at x, centred vertically and clipped to the cell.
func drawIcon(gtx layout.Context, ic Icon, x, px int) {
	if !ic.Ok {
		return
	}
	size := gtx.Constraints.Max
	cell := clip.Rect{Max: size}.Push(gtx.Ops)
	defer cell.Pop()
	st := op.Offset(image.Pt(x, (size.Y-px)/2)).Push(gtx.Ops)
	defer st.Pop()
	up := op.Offset(image.Pt(0, -ic.Raise)).Push(gtx.Ops)
	drawImage(gtx, ic.Op, px, ic.Faded)
	up.Pop()
	bs := BadgeSize(px)
	ms := MarkSize(px)
	drawBadge(gtx, ic.Mark, ic.BadgeBg, image.Pt(0, px-ms), ms)
	drawBadge(gtx, ic.Badge, ic.BadgeBg, image.Pt(px-bs, px-bs), bs)
}

// drawBadge draws img at bs×bs pixels at at on a square of bg, if set.
func drawBadge(gtx layout.Context, img paint.ImageOp, bg color.NRGBA, at image.Point, bs int) {
	if s := img.Size(); s.X <= 0 || s.Y <= 0 {
		return
	}
	defer op.Offset(at).Push(gtx.Ops).Pop()
	r := clip.Rect{Min: image.Pt(-1, -1), Max: image.Pt(bs+1, bs+1)}.Push(gtx.Ops)
	paint.ColorOp{Color: bg}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	r.Pop()
	drawImage(gtx, img, bs, false)
}

// drawImage draws img scaled to px×px pixels at the origin.
func drawImage(gtx layout.Context, img paint.ImageOp, px int, faded bool) {
	if s := img.Size(); s.X > 0 && s.Y > 0 && (s.X != px || s.Y != px) {
		img.Filter = paint.FilterLinear
		sc := f32.Pt(float32(px)/float32(s.X), float32(px)/float32(s.Y))
		defer op.Affine(f32.Affine2D{}.Scale(f32.Point{}, sc)).Push(gtx.Ops).Pop()
	}
	if faded {
		defer paint.PushOpacity(gtx.Ops, 0.5).Pop()
	}
	defer clip.Rect{Max: img.Size()}.Push(gtx.Ops).Pop()
	img.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

// layoutIcon draws the icon of f in a slot at the left of gtx (exact
// constraints) and returns the slot width; 0 without f.
func layoutIcon(gtx layout.Context, th *theme.Theme, f IconFunc) int {
	if f == nil {
		return 0
	}
	px := gtx.Dp(th.IconSize)
	drawIcon(gtx, f(px), gtx.Dp(th.Pad), px)
	return iconSlot(gtx, th)
}

// LayoutIcon is layoutIcon, for windows outside this package.
func LayoutIcon(gtx layout.Context, th *theme.Theme, f IconFunc) int {
	return layoutIcon(gtx, th, f)
}

// uiIcon draws UI icon id of the theme in color c, centred in the exact
// constraints of gtx. It reports false if the theme has no such icon; the
// caller then draws its text symbol.
func uiIcon(gtx layout.Context, th *theme.Theme, id string, c color.NRGBA) bool {
	return UIIcon(gtx, th, id, c, gtx.Dp(th.UIIcon))
}

// UIIcon is uiIcon at px×px pixels, for windows outside this package.
func UIIcon(gtx layout.Context, th *theme.Theme, id string, c color.NRGBA, px int) bool {
	img, ok := th.Icons.Icon(id, px, c)
	if !ok {
		return false
	}
	size := gtx.Constraints.Max
	defer op.Offset(image.Pt((size.X-px)/2, (size.Y-px)/2)).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(px, px)}.Push(gtx.Ops).Pop()
	img.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	return true
}

// iconOrText draws UI icon id, or the text symbol sym if the theme lacks
// it, centred in the exact constraints of gtx.
func iconOrText(gtx layout.Context, th *theme.Theme, id, sym string, c color.NRGBA) layout.Dimensions {
	if !uiIcon(gtx, th, id, c) {
		th.Text(gtx, sym, text.Middle, c)
	}
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

// uiSlot is the width of a UI icon placed before a text: padding and icon.
func uiSlot(gtx layout.Context, th *theme.Theme) int {
	return gtx.Dp(th.Pad) + gtx.Dp(th.UIIcon)
}

// hasUIIcon reports whether the theme can draw icon id.
func hasUIIcon(gtx layout.Context, th *theme.Theme, id string) bool {
	_, ok := th.Icons.Icon(id, gtx.Dp(th.UIIcon), th.Fg)
	return ok
}

// drawNotice draws the notice dot (something waits, e.g. a new version)
// centred at x, y: a small circle in the accent colour with a ring in the
// background colour, so it stands out on an icon.
func drawNotice(gtx layout.Context, th *theme.Theme, x, y int) {
	d := max(gtx.Dp(7), 5)
	w := max(gtx.Dp(1), 1)
	r := image.Rect(x-d/2, y-d/2, x-d/2+d, y-d/2+d)
	paint.FillShape(gtx.Ops, th.Bg, clip.Ellipse(r.Inset(-w)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, th.Accent, clip.Ellipse(r).Op(gtx.Ops))
}
