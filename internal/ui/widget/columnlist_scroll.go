package widget

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// scrollState is the state of the wheel and of horizontal scrolling, when
// the columns are wider than the list.
type scrollState struct {
	scrollX   int // px scrolled to the right
	contentW  int // width of all columns, px
	viewW     int // visible width, px
	scrollTag int // horizontal wheel over the whole list
	hsb       widget.Scrollbar
	hbar      image.Rectangle // track of the horizontal scrollbar (list coordinates; empty if none)

	// Vertical wheel over the whole list (see wheelEvents).
	wheelTag int
	wheelAcc float32 // px not yet scrolled
	zoomAcc  float32 // Ctrl+wheel px not yet reported
}

// autoScroll scrolls the list while the band pointer is above or below
// the rows and reports the new rows.
func (c *ColumnList) autoScroll(gtx layout.Context, evs []ListEvent) []ListEvent {
	b := &c.band
	if !b.active || c.rowH <= 0 {
		return evs
	}
	var d float32 // px beyond the edge, negative above (left)
	switch v, limit := c.mainOf(b.cur), c.mainLimit(); {
	case v < 0:
		d = v
	case v >= float32(limit):
		d = v - float32(limit-1)
	}
	scrolling, moved := b.scroll.step(gtx.Now, d, c.textH, &c.list.Position, bandSpeed)
	if moved {
		evs = c.bandEvent(gtx, evs, BandChanged, false)
	}
	if scrolling {
		c.wake(gtx)
	}
	return evs
}

// wake asks for a frame soon, for scrolling.
func (c *ColumnList) wake(gtx layout.Context) {
	if c.Wake != nil {
		c.Wake(16 * time.Millisecond)
	} else {
		gtx.Execute(op.InvalidateCmd{})
	}
}

// DragScroll scrolls the list while something is dragged over it at pt
// (relative to the window area of the list, header included) near the top
// or bottom edge of the rows (left or right in ModeList). It reports
// whether it keeps scrolling; the caller asks for the next frame.
func (c *ColumnList) DragScroll(now time.Time, pt f32.Point) bool {
	if c.rowH <= 0 {
		return false
	}
	pt.Y -= float32(c.headerH)
	d := zoneDepth(c.mainOf(pt), c.mainLimit(), c.textH)
	scrolling, _ := c.drag.step(now, d, c.textH, &c.list.Position, dragSpeed)
	return scrolling
}

// StopDragScroll ends a drag scroll.
func (c *ColumnList) StopDragScroll() { c.drag.stop() }

// dragRowsScroll scrolls the list while a row is dragged (DragRows) near
// the top or bottom edge of the rows and reports the rows moving below
// the pointer.
func (c *ColumnList) dragRowsScroll(gtx layout.Context, evs []ListEvent) []ListEvent {
	p := &c.press
	if !c.DragRows || c.DragOut || !p.active || !p.dragged || c.rowH <= 0 {
		return evs
	}
	d := zoneDepth(c.mainOf(p.cur), c.mainLimit(), c.textH)
	scrolling, moved := c.drag.step(gtx.Now, d, c.textH, &c.list.Position, dragSpeed)
	if moved {
		evs = append(evs, ListEvent{Kind: RowDragMoved, Index: p.row, Secondary: p.secondary, Pos: p.cur})
	}
	if scrolling {
		c.wake(gtx)
	}
	return evs
}

// wheelEvents handles the vertical wheel (see Layout).
func (c *ColumnList) wheelEvents(gtx layout.Context, evs []ListEvent) []ListEvent {
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  &c.wheelTag,
			Kinds:   pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: -1 << 30, Max: 1 << 30},
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok || pe.Scroll.Y == 0 {
			continue
		}
		if pe.Modifiers.Contain(key.ModShortcut) {
			c.zoomAcc += pe.Scroll.Y
			if step := float32(max(c.textH, 1)); c.zoomAcc <= -step || c.zoomAcc >= step {
				to := 1
				if c.zoomAcc > 0 {
					to = -1
				}
				c.zoomAcc = 0
				evs = append(evs, ListEvent{Kind: ZoomWheel, To: to})
			}
			continue
		}
		c.zoomAcc = 0
		c.scrollLines(pe.Scroll.Y)
	}
	return evs
}

// scrollLines scrolls the lines by d px (negative: back).
func (c *ColumnList) scrollLines(d float32) {
	p := &c.list.Position
	if d > 0 && !p.BeforeEnd || d < 0 && p.First == 0 && p.Offset <= 0 {
		c.wheelAcc = 0
		return
	}
	c.wheelAcc += d
	n := int(c.wheelAcc)
	c.wheelAcc -= float32(n)
	p.Offset += n
	if p.First == 0 && p.Offset < 0 {
		p.Offset = 0
	}
}

// maxScrollX is the largest horizontal scroll position.
func (c *ColumnList) maxScrollX() int { return max(c.contentW-c.viewW, 0) }

func (c *ColumnList) setScrollX(x int) { c.scrollX = min(max(x, 0), c.maxScrollX()) }

// ScrollXBy scrolls the columns by dx px (negative: to the left).
func (c *ColumnList) ScrollXBy(dx int) { c.setScrollX(c.scrollX + dx) }

// ScrollX returns the horizontal scroll position in px.
func (c *ColumnList) ScrollX() int { return c.scrollX }

// ViewWidth is the width in pixels the list had in the last frame.
func (c *ColumnList) ViewWidth() int { return c.viewW }

// hscrollEvents handles horizontal wheel scrolling (the scrollbar handles
// its own input in layoutHBar).
func (c *ColumnList) hscrollEvents(gtx layout.Context, evs []ListEvent) []ListEvent {
	if c.Mode != ModeDetails {
		return evs // no columns to scroll; the list scrolls sideways itself
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  &c.scrollTag,
			Kinds:   pointer.Scroll,
			ScrollX: pointer.ScrollRange{Min: -c.scrollX, Max: c.maxScrollX() - c.scrollX},
		})
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok {
			c.setScrollX(c.scrollX + int(pe.Scroll.X))
		}
	}
	return evs
}

// HBar returns the track of the horizontal scrollbar relative to the list,
// or an empty rectangle if the columns fit.
func (c *ColumnList) HBar() image.Rectangle { return c.hbar }

// layoutHBar draws the horizontal scrollbar below the rows, in the same
// style as the vertical one of the list.
func (c *ColumnList) layoutHBar(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	sb := material.Scrollbar(th.Theme, &c.hsb)
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(sb.Width()))
	c.hbar = image.Rectangle{Max: size}
	theme.Fill(gtx, th.Bg, size)
	gtx.Constraints = layout.Exact(size)
	w := float32(c.contentW)
	sb.Layout(gtx, layout.Horizontal, float32(c.scrollX)/w, float32(c.scrollX+c.viewW)/w)
	if d := c.hsb.ScrollDistance(); d != 0 {
		c.setScrollX(c.scrollX + int(d*w+0.5*sign32(d)))
		gtx.Execute(op.InvalidateCmd{})
	}
	return layout.Dimensions{Size: size}
}

func sign32(f float32) float32 {
	if f < 0 {
		return -1
	}
	return 1
}

// onScrollbar reports whether x hits the scrollbar of l: the strip of
// width bar at the right edge, drawn only when the content does not fit.
// The row handlers sit below the list (parent area), so they see clicks on
// the scrollbar too and must ignore them.
func onScrollbar(l *widget.List, x float32, width, bar int) bool {
	p := l.Position
	scrolls := p.First > 0 || p.Offset > 0 || p.BeforeEnd
	return scrolls && int(x) >= width-bar
}
