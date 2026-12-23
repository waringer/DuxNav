package widget

import (
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/widget/material"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// TextTip shows a text that is cut off in full, right over it, once the
// pointer has rested on it for tipDelay. A widget keeps one for all its
// texts and calls Layout each frame with the one under the pointer, or Hide
// or Leave. The tip takes no input: clicks reach what lies below it.
type TextTip struct {
	// Wake asks for a frame after d (for the delay).
	Wake func(d time.Duration)
	// Room is the space the tip stays inside, in the current coordinates;
	// empty: the constraints of gtx.
	Room image.Rectangle

	rest   restTimer
	key    textTipKey
	on     bool // key is under the pointer
	hushed bool // no tip for key: it was clicked

	drawn string          // text of the tip drawn by the last Layout
	rect  image.Rectangle // its area
}

// textTipKey tells the texts of a widget apart. The text belongs to it: a
// new one below the resting pointer starts the delay over.
type textTipKey struct {
	row, col int
	text     string
}

// Hush keeps the tip of the text under the pointer hidden until the pointer
// goes to another one or leaves it: after a click it would be in the way.
func (t *TextTip) Hush() { t.hushed = true }

// Hide shows no tip in this frame, while something is in its way (a button
// is down, a menu is open); the delay starts over after it.
func (t *TextTip) Hide() { t.on, t.drawn, t.rect = false, "", image.Rectangle{} }

// Leave notes that no text is under the pointer.
func (t *TextTip) Leave() {
	t.Hide()
	t.key, t.hushed = textTipKey{}, false
}

// Layout notes that the text of cl, drawn in r (its padding included), is
// under the pointer; if it is cut (cut) and the pointer has rested on it, the
// tip is drawn over it. It starts at the left of r, moves left if Room ends
// before it does, and breaks into lines if it is wider than Room. It is
// deferred: it covers what is drawn later, menus and dialogs too.
func (t *TextTip) Layout(gtx layout.Context, th *theme.Theme, key textTipKey, cl Cell, r image.Rectangle, cut bool) {
	if !t.due(gtx, key, cut) {
		return
	}
	room := t.room(gtx)
	pad := gtx.Dp(th.Pad)
	line := cellTextSize(gtx, th, cl, 0) // on one line
	size := image.Pt(line.X+2*pad, r.Dy())
	top := (r.Dy() - line.Y) / 2 // the text stands where that of the cell does
	wrapW := 0
	if size.X > room.Dx() {
		size.X = room.Dx()
		wrapW = max(size.X-2*pad, 1)
		size.Y = cellTextSize(gtx, th, cl, wrapW).Y + 2*top
	}
	at := image.Pt(max(min(r.Min.X, room.Max.X-size.X), room.Min.X), r.Min.Y)
	if at.Y+size.Y > room.Max.Y {
		at.Y = max(r.Max.Y-size.Y, room.Min.Y) // grows upwards
	}
	t.draw(gtx, th, cl.Text, image.Rectangle{Min: at, Max: at.Add(size)}, image.Pt(pad, top), func() {
		layoutCellText(gtx, th, cl, wrapW)
	})
}

// LayoutTile is Layout for the name of a tile, drawn centred in lines in r:
// the tip shows it centred on r, broken into lines as wide as r but at least
// minW, and is at least as high as r. pad is the space around the text; the
// tip reaches that far beyond r.
func (t *TextTip) LayoutTile(gtx layout.Context, th *theme.Theme, key textTipKey, cl Cell, r image.Rectangle, minW, pad int, cut bool) {
	if !t.due(gtx, key, cut) {
		return
	}
	room := t.room(gtx)
	r = r.Inset(-pad)
	size := image.Pt(min(max(r.Dx(), minW), room.Dx()), r.Dy())
	s, marks := cl.shown()
	box := image.Rect(pad, pad, max(size.X-pad, pad+1), 1<<20)
	m := op.Record(gtx.Ops)
	h := drawTileText(gtx, th, cl, s, marks, 0, box).Dy()
	call := m.Stop()
	size.Y = max(size.Y, h+2*pad)

	at := image.Pt(r.Min.X+(r.Dx()-size.X)/2, r.Min.Y)
	at.X = max(min(at.X, room.Max.X-size.X), room.Min.X)
	at.Y = max(min(at.Y, room.Max.Y-size.Y), room.Min.Y)
	t.draw(gtx, th, cl.Text, image.Rectangle{Min: at, Max: at.Add(size)}, image.Point{}, func() {
		call.Add(gtx.Ops)
	})
}

// due notes that the text of key is under the pointer and reports whether
// its tip is to be drawn now. No tip counts as drawn until draw.
func (t *TextTip) due(gtx layout.Context, key textTipKey, cut bool) bool {
	t.drawn, t.rect = "", image.Rectangle{}
	if key != t.key {
		t.key, t.on, t.hushed = key, false, false
	}
	if !t.on {
		t.on = true
		t.rest.start(gtx)
	}
	return cut && !t.hushed && t.rest.rested(gtx, t.Wake)
}

// room returns the space the tip stays inside.
func (t *TextTip) room(gtx layout.Context) image.Rectangle {
	if t.Room.Empty() {
		return image.Rectangle{Max: gtx.Constraints.Max}
	}
	return t.Room
}

// draw draws the tip for s in r, deferred, with its text by content at in.
func (t *TextTip) draw(gtx layout.Context, th *theme.Theme, s string, r image.Rectangle, in image.Point, content func()) {
	m := op.Record(gtx.Ops)
	st := op.Offset(r.Min).Push(gtx.Ops)
	theme.Fill(gtx, th.Bg, r.Size())
	theme.Frame(gtx, th.Border, r.Size(), 1)
	ct := op.Offset(in).Push(gtx.Ops)
	content()
	ct.Pop()
	st.Pop()
	op.Defer(gtx.Ops, m.Stop())
	t.drawn, t.rect = s, r
}

// Drawn returns the text of the tip drawn by the last Layout and its area;
// "" if none.
func (t *TextTip) Drawn() (string, image.Rectangle) { return t.drawn, t.rect }

// layoutCellText draws the text of cl uncut: on one line (w 0) or broken
// into lines of at most w px, within words too.
func layoutCellText(gtx layout.Context, th *theme.Theme, cl Cell, w int) layout.Dimensions {
	s, marks := cl.shown()
	lbl := material.Label(th.Theme, th.TextSize, s)
	lbl.Color = cl.Color
	if cl.Italic {
		lbl.Font.Style = font.Italic
	}
	if cl.bold {
		lbl.Font.Weight = font.Bold
	}
	if w <= 0 {
		w, lbl.MaxLines = 1<<20, 1
	}
	lbl.WrapPolicy = text.WrapGraphemes
	gtx.Constraints = layout.Constraints{Max: image.Pt(w, 1<<20)}
	if marks != nil {
		return theme.LayoutMarked(gtx, lbl, marks, th.Accent)
	}
	return lbl.Layout(gtx)
}

// cellTextSize measures what layoutCellText draws.
func cellTextSize(gtx layout.Context, th *theme.Theme, cl Cell, w int) image.Point {
	m := op.Record(gtx.Ops)
	d := layoutCellText(gtx, th, cl, w)
	m.Stop()
	return d.Size
}
