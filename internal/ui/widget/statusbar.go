package widget

import (
	"image"
	"image/color"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// Status is the content of the status bar.
type Status struct {
	Left      string
	LeftColor color.NRGBA
	Right     string // e.g. free space; empty hides the meter
	Used      float32
	ShowMeter bool
	// Jobs is drawn left of Right; a click on it is reported for JobsTag
	// (see StatusClicked).
	Jobs    string
	JobsTag *StatusButton
	// Items are drawn left of Jobs, in this order; one with a Tag is a
	// button (see StatusClicked).
	Items []StatusItem
}

// StatusItem is a text of the status bar right of Left.
type StatusItem struct {
	Text string
	// Short replaces Text where Text does not fit (empty: none).
	Short string
	Color color.NRGBA
	Tag   *StatusButton // nil: no button
	// Open draws the button pressed: its menu is open.
	Open bool
}

// StatusButton is the tag of a button of the status bar (the jobs text,
// an item). It acts on a press (StatusClicked) and is drawn pressed while
// the primary button is held on it.
type StatusButton struct {
	down  bool // the primary button was pressed on it and is held
	over  bool // the pointer is over it
	drawn bool // drawn pressed in the last layout
}

// pressed reports whether the primary button is held on b.
func (b *StatusButton) pressed() bool { return b.down && b.over }

// Pressed reports whether b was drawn pressed in the last layout.
func (b *StatusButton) Pressed() bool { return b.drawn }

// statusItemText returns the text of item it as drawn in r (see
// statusItems): Text, or Short where Text did not fit.
func statusItemText(gtx layout.Context, th *theme.Theme, it StatusItem, r image.Rectangle) string {
	if it.Short != "" && r.Dx() < th.TextWidth(gtx, it.Text)+gtx.Dp(th.Pad) {
		return it.Short
	}
	return it.Text
}

// StatusClicked reports whether the button b of a status bar was clicked
// (pressed with the primary button) since the last call; it also follows
// whether b is held.
func StatusClicked(gtx layout.Context, b *StatusButton) bool {
	clicked := false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: b, Kinds: pointer.Press | pointer.Release | pointer.Cancel | pointer.Enter | pointer.Leave})
		if !ok {
			return clicked
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			if e.Buttons == pointer.ButtonPrimary {
				clicked, b.down, b.over = true, true, true
			}
		case pointer.Release, pointer.Cancel:
			b.down = false
		case pointer.Enter:
			b.over = true
		case pointer.Leave:
			b.over = false
		}
	}
}

// statusItems returns where the items of s go in a bar as wide as
// gtx.Constraints.Max.X whose right part already takes rightW (empty: no
// room, the last item always gets one), and the width taken with them.
func statusItems(gtx layout.Context, th *theme.Theme, s Status, rightW int) ([]image.Rectangle, int) {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(th.BarHeight))
	pad := gtx.Dp(th.Pad)
	rs := make([]image.Rectangle, len(s.Items))
	for i := len(s.Items) - 1; i >= 0; i-- {
		w := th.TextWidth(gtx, s.Items[i].Text) + pad
		if sh := s.Items[i].Short; sh != "" && rightW+w+pad > size.X/2 {
			w = th.TextWidth(gtx, sh) + pad
		}
		if rightW+w+pad > size.X/2 && i < len(s.Items)-1 {
			break // keep half of the bar for Left
		}
		rightW += w
		x := max(size.X-rightW, 0)
		rs[i] = image.Rect(x, 0, x+w, size.Y)
	}
	if len(s.Items) > 0 {
		rightW += pad
	}
	return rs, rightW
}

// StatusItemTexts returns the texts LayoutStatus draws for the items of s:
// Text or Short, "" for an item without room.
func StatusItemTexts(gtx layout.Context, th *theme.Theme, s Status) []string {
	out := make([]string, len(s.Items))
	for i, r := range StatusItemRects(gtx, th, s) {
		if !r.Empty() {
			out[i] = statusItemText(gtx, th, s.Items[i], r)
		}
	}
	return out
}

// StatusItemRects returns where LayoutStatus draws the items of s, relative
// to the bar; empty for an item without room.
func StatusItemRects(gtx layout.Context, th *theme.Theme, s Status) []image.Rectangle {
	rightW := 0
	if s.Right != "" {
		rightW = th.TextWidth(gtx, s.Right) + gtx.Dp(th.Pad)
		if s.ShowMeter {
			rightW += gtx.Dp(120)
		}
	}
	if s.Jobs != "" {
		rightW += th.TextWidth(gtx, s.Jobs) + 2*gtx.Dp(th.Pad)
	}
	rs, _ := statusItems(gtx, th, s, rightW)
	return rs
}

// LayoutStatus draws the status bar: text on the left, the jobs text and the
// free space with a usage meter on the right.
func LayoutStatus(gtx layout.Context, th *theme.Theme, s Status) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(th.BarHeight))
	theme.Fill(gtx, th.Bar, size)

	rightW := 0
	if s.Right != "" {
		meterW := 0
		if s.ShowMeter {
			meterW = gtx.Dp(120)
		}
		textW := th.TextWidth(gtx, s.Right)
		rightW = textW + meterW + gtx.Dp(th.Pad)
		x := size.X - rightW
		st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Exact(image.Pt(textW, size.Y))
		th.Text(cgtx, s.Right, text.End, th.FgDim)
		st.Pop()
		if s.ShowMeter {
			mh := gtx.Dp(10)
			st := op.Offset(image.Pt(x+textW, (size.Y-mh)/2)).Push(gtx.Ops)
			theme.Fill(gtx, th.MeterBg, image.Pt(meterW, mh))
			fill := th.Accent
			if s.Used > 0.9 {
				fill = th.MeterFull
			}
			theme.Fill(gtx, fill, image.Pt(int(float32(meterW)*min(max(s.Used, 0), 1)), mh))
			st.Pop()
		}
	}

	if s.Jobs != "" {
		pad := gtx.Dp(th.Pad)
		w := th.TextWidth(gtx, s.Jobs) + pad
		rightW += w + pad
		x := max(size.X-rightW, 0)
		st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		area := clip.Rect{Max: image.Pt(w, size.Y)}.Push(gtx.Ops)
		if s.JobsTag != nil {
			event.Op(gtx.Ops, s.JobsTag)
			pointer.CursorPointer.Add(gtx.Ops)
		}
		pressed := s.JobsTag != nil && s.JobsTag.pressed()
		if s.JobsTag != nil {
			s.JobsTag.drawn = pressed
		}
		theme.ButtonFill(gtx, th, true, pressed, image.Pt(w, size.Y))
		cgtx := gtx
		cgtx.Constraints = layout.Exact(image.Pt(w, size.Y))
		th.Text(cgtx, s.Jobs, text.Middle, th.Accent)
		area.Pop()
		st.Pop()
	}

	rs, rightW := statusItems(gtx, th, s, rightW)
	for i, r := range rs {
		if r.Empty() {
			continue
		}
		it := s.Items[i]
		st := op.Offset(r.Min).Push(gtx.Ops)
		area := clip.Rect{Max: r.Size()}.Push(gtx.Ops)
		if it.Tag != nil {
			event.Op(gtx.Ops, it.Tag)
			pointer.CursorPointer.Add(gtx.Ops)
			it.Tag.drawn = it.Tag.pressed() || it.Open
			theme.ButtonFill(gtx, th, true, it.Tag.drawn, r.Size())
		}
		cgtx := gtx
		cgtx.Constraints = layout.Exact(r.Size())
		th.Text(cgtx, statusItemText(gtx, th, it, r), text.Middle, it.Color)
		area.Pop()
		st.Pop()
	}

	cgtx := gtx
	cgtx.Constraints = layout.Exact(image.Pt(max(size.X-rightW, 0), size.Y))
	th.Text(cgtx, s.Left, text.Start, s.LeftColor)
	return layout.Dimensions{Size: size}
}
