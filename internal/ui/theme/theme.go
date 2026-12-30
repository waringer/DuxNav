// Package theme holds colors, sizes and fonts of the UI: the built-in
// dark default and a light theme; theme files come later.
package theme

import (
	"image"
	"image/color"
	"math"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"golang.org/x/image/math/fixed"

	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// Theme is shared by all widgets.
type Theme struct {
	*material.Theme
	Colors // set with SetColors

	TextSize  unit.Sp
	RowHeight unit.Dp
	BarHeight unit.Dp
	Pad       unit.Dp
	IconSize  unit.Dp // file icons in lists
	UIIcon    unit.Dp // UI icons (buttons)

	Icons *uiicons.Set // UI icons of the theme
}

// New creates a theme with the colors of the default dark theme. face is
// the preferred UI font family; the bundled Go fonts are the fallback.
func New(face string) *Theme {
	mt := material.NewTheme()
	mt.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	t := &Theme{
		Theme:    mt,
		Pad:      6,
		IconSize: 16,
		UIIcon:   16,
		Icons:    uiicons.Default(),
	}
	t.SetColors(DarkColors())
	t.SetTextSize(DefaultTextSize)
	t.SetFace(face)
	return t
}

// SetFace makes the font family face the font of t, also of the material
// widgets, with the bundled Go fonts as the fallback; "" is the Go fonts.
func (t *Theme) SetFace(face string) {
	t.Theme.Face = "Go"
	if face != "" {
		t.Theme.Face = font.Typeface(face + ", Go")
	}
	t.setHeights()
}

// DefaultTextSize is the text size of a new theme.
const DefaultTextSize unit.Sp = 13

// SetTextSize gives t the text size sp, also to the material widgets, with
// row and bar heights that grow with it: 22 and 28 at DefaultTextSize.
func (t *Theme) SetTextSize(sp unit.Sp) {
	t.TextSize = sp
	t.Theme.TextSize = sp
	t.setHeights()
}

// rowGap is the least space above and below the line of the font in a row,
// together; a font with a taller line than usual gets taller rows.
const rowGap = 4

// setHeights sets the row and bar heights for text size and font: they grow
// with the size (22 and 28 at DefaultTextSize), and with the line of the
// font if it is taller than that leaves room for (such as Amiri Quran).
func (t *Theme) setHeights() {
	t.RowHeight, t.BarHeight = heights(t.TextSize, t.LineHeight())
}

// heights returns the row and bar heights for text size sp and a line of
// the font of height line (in sp).
func heights(sp unit.Sp, line float32) (row, bar unit.Dp) {
	r := math.Round(float64(sp) * 22 / float64(DefaultTextSize))
	b := math.Round(float64(sp) * 28 / float64(DefaultTextSize))
	if l := math.Ceil(float64(line)) + rowGap; l > r {
		b += l - r // the bar keeps its room around the row
		r = l
	}
	return unit.Dp(r), unit.Dp(b)
}

// LineHeight returns the height of a line of text of the font at the text
// size (ascent and descent), in units of the text size (sp).
func (t *Theme) LineHeight() float32 {
	if t.Theme.Shaper == nil {
		return 0
	}
	t.Theme.Shaper.LayoutString(text.Parameters{
		Font:     font.Font{Typeface: t.Theme.Face},
		PxPerEm:  fixed.Int26_6(math.Round(float64(t.TextSize) * 64)),
		MaxWidth: 1 << 20,
		MaxLines: 1,
		//i18n:skip only measured
	}, "H")
	var h float32
	for g, ok := t.Theme.Shaper.NextGlyph(); ok; g, ok = t.Theme.Shaper.NextGlyph() {
		h = max(h, float32(g.Ascent+g.Descent)/64)
	}
	return h
}

// SetColors gives t the colors c, also to the material widgets.
func (t *Theme) SetColors(c Colors) {
	t.Colors = c
	t.Theme.Palette.Fg = c.Fg
	t.Theme.Palette.Bg = c.Bg
	t.Theme.Palette.ContrastBg = c.Accent
	t.Theme.Palette.ContrastFg = c.ContrastFg
}

// Fill paints a rectangle of the given size at the current offset.
func Fill(gtx layout.Context, c color.NRGBA, size image.Point) {
	paint.FillShape(gtx.Ops, c, clip.Rect{Max: size}.Op())
}

// ButtonFill paints the background of a button of the given size: BarPressed
// while it is pressed (or its menu is open), else BarHover while the
// pointer is over it, else nothing.
func ButtonFill(gtx layout.Context, th *Theme, hovered, pressed bool, size image.Point) {
	switch {
	case pressed:
		Fill(gtx, th.BarPressed, size)
	case hovered:
		Fill(gtx, th.BarHover, size)
	}
}

// ButtonBg returns the background of a framed button whose resting colour
// is base: BarPressed while pressed, BarHover while hovered, else base.
func ButtonBg(th *Theme, base color.NRGBA, hovered, pressed bool) color.NRGBA {
	switch {
	case pressed:
		return th.BarPressed
	case hovered:
		return th.BarHover
	}
	return base
}

// Frame draws a rectangle outline of width w inside size.
func Frame(gtx layout.Context, c color.NRGBA, size image.Point, w int) {
	for _, r := range []image.Rectangle{
		{Max: image.Pt(size.X, w)},
		{Min: image.Pt(0, size.Y-w), Max: size},
		{Max: image.Pt(w, size.Y)},
		{Min: image.Pt(size.X-w, 0), Max: size},
	} {
		paint.FillShape(gtx.Ops, c, clip.Rect(r).Op())
	}
}

// Text draws single-line, truncated text vertically centered in the exact
// constraints of gtx, with horizontal padding.
func (t *Theme) Text(gtx layout.Context, s string, align text.Alignment, c color.NRGBA) layout.Dimensions {
	return t.TextWeight(gtx, s, align, c, font.Normal)
}

// TextWeight is Text with a font weight (e.g. bold for default menu items).
func (t *Theme) TextWeight(gtx layout.Context, s string, align text.Alignment, c color.NRGBA, weight font.Weight) layout.Dimensions {
	return t.TextFont(gtx, s, align, c, weight, font.Regular)
}

// TextFont is Text with a font weight and style (e.g. italic for
// placeholders of entries still to create).
func (t *Theme) TextFont(gtx layout.Context, s string, align text.Alignment, c color.NRGBA, weight font.Weight, style font.Style) layout.Dimensions {
	return t.TextMarked(gtx, s, nil, align, c, weight, style)
}

// TextMarked is TextFont with the runes of marks drawn as marked blanks in
// Accent (LayoutMarked); nil: none.
func (t *Theme) TextMarked(gtx layout.Context, s string, marks []bool, align text.Alignment, c color.NRGBA, weight font.Weight, style font.Style) layout.Dimensions {
	size := gtx.Constraints.Max
	pad := gtx.Dp(t.Pad)
	inner := gtx
	inner.Constraints = layout.Exact(image.Pt(max(size.X-2*pad, 0), size.Y))
	st := op.Offset(image.Pt(pad, 0)).Push(gtx.Ops)
	cl := clip.Rect{Max: inner.Constraints.Max}.Push(gtx.Ops)
	lbl := material.Label(t.Theme, t.TextSize, s)
	lbl.Color = c
	lbl.MaxLines = 1
	lbl.Alignment = align
	lbl.Font.Weight = weight
	lbl.Font.Style = style
	dir := layout.W
	switch align {
	case text.End:
		dir = layout.E
	case text.Middle:
		dir = layout.Center
	}
	dir.Layout(inner, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Min.Y = 0 // W/E keep Min.Y; the label would fill it top-aligned
		if marks != nil {
			return LayoutMarked(gtx, lbl, marks, t.Accent)
		}
		return lbl.Layout(gtx)
	})
	cl.Pop()
	st.Pop()
	return layout.Dimensions{Size: size}
}

// TextWidth measures s in pixels including padding, for content-sized
// elements such as breadcrumb segments.
func (t *Theme) TextWidth(gtx layout.Context, s string) int {
	m := op.Record(gtx.Ops)
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Dp(t.RowHeight))}
	lbl := material.Label(t.Theme, t.TextSize, s)
	lbl.MaxLines = 1
	d := lbl.Layout(gtx)
	m.Stop()
	return d.Size.X + 2*gtx.Dp(t.Pad)
}
