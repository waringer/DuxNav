package widget

import (
	"image"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// IconButton is a button of an IconBar.
type IconButton struct {
	ID  string // UI icon
	Sym string // fallback symbol without the icon
	Tip string // tooltip
	Off bool   // a switch that is off: drawn faint
}

// IconBar is a header row with a title on the left and small icon buttons
// on the right, each with a tooltip.
type IconBar struct {
	// Wake asks for a frame after d (for the tooltip delay).
	Wake func(d time.Duration)

	buttons []Button
	tip     Tooltip
}

// Height is the height of the bar in pixels.
func (b *IconBar) Height(gtx layout.Context, th *theme.Theme) int {
	return gtx.Dp(th.RowHeight) + gtx.Dp(4)
}

// Layout draws the bar and returns the index of the clicked button, -1 if
// none was clicked.
func (b *IconBar) Layout(gtx layout.Context, th *theme.Theme, title string, items []IconButton) int {
	for len(b.buttons) < len(items) {
		b.buttons = append(b.buttons, Button{})
	}
	clicked := -1
	for i := range items {
		if b.buttons[i].Clicked(gtx) {
			clicked = i
			b.tip.Reset() // no tooltip over what the click changed
		}
	}

	h := b.Height(gtx, th)
	size := image.Pt(gtx.Constraints.Max.X, h)
	theme.Fill(gtx, th.Bar, size)
	pad := gtx.Dp(th.Pad)
	tgtx := gtx
	tgtx.Constraints = layout.Exact(image.Pt(max(size.X-len(items)*h-pad, 0), h))
	st := op.Offset(image.Pt(pad, 0)).Push(gtx.Ops)
	th.Text(tgtx, title, text.Start, th.FgDim)
	st.Pop()

	hovered := 0
	for i, it := range items {
		x := size.X - (len(items)-i)*h
		btn := &b.buttons[i]
		st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		bgtx := gtx
		bgtx.Constraints = layout.Exact(image.Pt(h, h))
		btn.Layout(bgtx, func(gtx layout.Context) layout.Dimensions {
			hot, pressed := btn.Look(true)
			theme.ButtonFill(gtx, th, hot, pressed, gtx.Constraints.Max)
			if hot {
				pointer.CursorPointer.Add(gtx.Ops)
				hovered = i + 1
			}
			c := th.Fg
			if it.Off {
				c = th.FgOff
			}
			inset := gtx.Dp(3)
			igtx := gtx
			igtx.Constraints = layout.Exact(image.Pt(h-2*inset, h-2*inset))
			ist := op.Offset(image.Pt(inset, inset)).Push(gtx.Ops)
			iconOrText(igtx, th, it.ID, it.Sym, c)
			ist.Pop()
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		st.Pop()
	}
	b.tip.Wake = b.Wake
	var tip string
	var r image.Rectangle
	if i := hovered - 1; i >= 0 && clicked < 0 {
		tip = items[i].Tip
		x := size.X - (len(items)-i)*h
		r = image.Rect(x, 0, x+h, h)
	} else {
		hovered = 0
	}
	b.tip.Layout(gtx, th, hovered, tip, r)
	return clicked
}
