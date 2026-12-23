package theme

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/image/math/fixed"
)

// BlankRune stands for a marked blank in the text of a label with marks
// (LayoutMarked). It is never drawn, only its width counts: Gio takes the
// last blank of a line as 0 wide, and a blank is narrow for the bracket.
// A letter, as a digit would move to the left of right-to-left text before
// it and joins a following x in some fonts.
const BlankRune = 'n'

// LayoutMarked lays lbl out as lbl.Layout does, but draws an open bracket
// (as ␣) in markColor in place of each rune i of its text with marks[i].
// The bracket is a shape, no glyph: few fonts have one.
func LayoutMarked(gtx layout.Context, lbl material.LabelStyle, marks []bool, markColor color.NRGBA) layout.Dimensions {
	// The label itself only measures; it draws into a dropped macro.
	m := op.Record(gtx.Ops)
	dims := lbl.Layout(gtx)
	m.Stop()

	rs := []rune(lbl.Text)
	for i := range rs {
		if i < len(marks) && marks[i] {
			rs[i] = ' '
		}
	}
	semantic.LabelOp(string(rs)).Add(gtx.Ops)

	em := gtx.Sp(lbl.TextSize)
	lbl.Shaper.LayoutString(text.Parameters{
		Font:            lbl.Font,
		PxPerEm:         fixed.I(em),
		MaxLines:        lbl.MaxLines,
		Truncator:       lbl.Truncator,
		Alignment:       lbl.Alignment,
		WrapPolicy:      lbl.WrapPolicy,
		MaxWidth:        gtx.Constraints.Max.X,
		MinWidth:        gtx.Constraints.Min.X,
		Locale:          gtx.Locale,
		LineHeight:      fixed.I(gtx.Sp(lbl.LineHeight)),
		LineHeightScale: lbl.LineHeightScale,
	}, lbl.Text)
	var buf [32]text.Glyph
	run := buf[:0]
	flush := func() {
		if len(run) > 0 {
			paintGlyphs(gtx, lbl.Shaper, run, lbl.Color)
			run = run[:0]
		}
	}
	lines := 0
	for i := 0; ; { // i is the rune of the next cluster
		g, ok := lbl.Shaper.NextGlyph()
		if !ok || lbl.MaxLines > 0 && lines == lbl.MaxLines {
			break
		}
		switch {
		case g.Flags&text.FlagParagraphBreak != 0: // no glyph of a font
		case g.Flags&text.FlagTruncator == 0 && i < len(marks) && marks[i]:
			flush()
			paintBracket(gtx, g.X, g.X+g.Advance, int(g.Y), em, markColor)
		default:
			run = append(run, g)
		}
		if g.Flags&text.FlagClusterBreak != 0 {
			i += int(g.Runes)
		}
		if g.Flags&text.FlagLineBreak != 0 {
			flush()
			lines++
		} else if len(run) == cap(run) {
			flush()
		}
	}
	flush()
	return dims
}

// paintGlyphs draws gs, glyphs of one line that follow each other, in c.
func paintGlyphs(gtx layout.Context, sh *text.Shaper, gs []text.Glyph, c color.NRGBA) {
	at := f32.Pt(float32(gs[0].X)/64, float32(gs[0].Y))
	defer op.Affine(f32.AffineId().Offset(at)).Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, c, clip.Outline{Path: sh.Shape(gs)}.Op())
	if call := sh.Bitmaps(gs); call != (op.CallOp{}) {
		call.Add(gtx.Ops)
	}
}

// LayoutMarkedEditor lays ed out and draws a bracket as LayoutMarked over
// each rune i of its text with marks(text)[i]. Unlike there the blanks keep
// their own width: the editor places its caret and selection by them.
func LayoutMarkedEditor(gtx layout.Context, ed material.EditorStyle, marks func(string) []bool, markColor color.NRGBA) layout.Dimensions {
	dims := ed.Layout(gtx) // handles events: the text is that of this frame only now
	ms := marks(ed.Editor.Text())
	if ms == nil {
		return dims
	}
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	em := gtx.Sp(ed.TextSize)
	var buf [1]widget.Region
	var last image.Rectangle // of the bracket before, from the start of its blank
	for i, m := range ms {
		if !m {
			continue
		}
		for _, r := range ed.Editor.Regions(i, i+1, buf[:0]) {
			b := r.Bounds
			if b.Dx() == 0 {
				continue // the end of a line before the one of the blank
			}
			x0, y := b.Min.X, b.Max.Y-r.Baseline
			if y == last.Max.Y && x0 > last.Min.X {
				x0 = max(x0, last.Max.X) // rounded, a blank may be too narrow
			}
			end := paintBracket(gtx, fixed.I(x0), fixed.I(b.Max.X), y, em, markColor)
			last = image.Rect(b.Min.X, y, end, y)
		}
	}
	return dims
}

// paintBracket draws the bracket from x0 to x1 on the baseline y in c and
// returns its right edge.
func paintBracket(gtx layout.Context, x0, x1 fixed.Int26_6, y, em int, c color.NRGBA) int {
	bars := bracket(x0, x1, y, em)
	for _, r := range bars {
		paint.FillShape(gtx.Ops, c, clip.Rect(r).Op())
	}
	return bars[2].Max.X
}

// bracket returns the left, bottom and right bar of the bracket from x0 to
// x1 on the baseline y, for text of em px. Whole pixels keep it sharp; the
// gaps at its sides keep brackets in a row apart.
func bracket(x0, x1 fixed.Int26_6, y, em int) [3]image.Rectangle {
	part := func(f float64) int { return max(int(math.Round(float64(em)*f)), 1) }
	w, gap, h := part(1.0/9), part(1.0/14), part(0.35)
	if avail := x1.Round() - x0.Round(); avail < 2*w+1+2*gap {
		// A blank as narrow as in an editor: thin bars, one gap at the left.
		w, gap = min(max((avail-2)/2, 1), w), 1
		x1 += fixed.I(gap)
	}
	l := x0.Round() + gap
	r := max(x1.Round()-gap, l+2*w+1)
	bottom := y + w
	top := bottom - h
	return [3]image.Rectangle{
		image.Rect(l, top, l+w, bottom-w),
		image.Rect(l, bottom-w, r, bottom),
		image.Rect(r-w, top, r, bottom-w),
	}
}
