package widget

import (
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// Splitter lays out two widgets separated by a draggable bar. Ratio is the
// share of the first widget (0..1); a double click on the bar resets it to
// one half.
type Splitter struct {
	Axis    layout.Axis // Horizontal: side by side; Vertical: above each other
	Ratio   float32
	Bar     unit.Dp // thickness of the bar
	MinSize unit.Dp // minimum size of each side
	// Size, if set, fixes the size of the first widget instead of Ratio, so
	// that it keeps its width when the window is resized. Dragging changes
	// Size; a double click does nothing.
	Size unit.Dp
	// SizeSecond makes Size the size of the second widget (a panel at the
	// right or bottom).
	SizeSecond bool
	// MinSecond, if set, is the minimum size of the second widget instead of
	// MinSize, with Size of the first (not SizeSecond); a drag then keeps
	// Size within what the layout can show.
	MinSecond unit.Dp

	tag       int
	dragging  bool
	grab      float32 // pointer offset within the bar when the drag started
	barPos    int     // bar position of the last layout, in px
	total     int     // available length of the last layout, in px
	pxPerDp   float32
	lastClick time.Duration
}

// Update processes drags and reports whether Ratio changed.
func (s *Splitter) Update(gtx layout.Context) (changed bool) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &s.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			return changed
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		pos := pe.Position.X
		if s.Axis == layout.Vertical {
			pos = pe.Position.Y
		}
		switch pe.Kind {
		case pointer.Press:
			if !pe.Buttons.Contain(pointer.ButtonPrimary) {
				continue
			}
			if s.Size > 0 {
				s.dragging, s.grab = true, pos
				continue
			}
			if s.lastClick > 0 && pe.Time-s.lastClick < DoubleClickTime {
				s.Ratio, changed = 0.5, true
				s.lastClick = 0
				continue
			}
			s.lastClick = pe.Time
			s.dragging, s.grab = true, pos
		case pointer.Drag:
			if s.dragging && s.Size > 0 && s.pxPerDp > 0 {
				n := float32(s.barPos) + pos - s.grab
				if s.SizeSecond {
					n = float32(s.total) - n
				}
				if s.MinSecond > 0 {
					n = min(n, float32(s.total)-float32(s.MinSecond)*s.pxPerDp)
				}
				s.Size = max(unit.Dp(n/s.pxPerDp), s.MinSize)
				changed = true
				continue
			}
			if s.dragging && s.total > 0 {
				// Positions are relative to the bar, which moves with the drag.
				s.Ratio = (float32(s.barPos) + pos - s.grab) / float32(s.total)
				changed = true
			}
		case pointer.Release, pointer.Cancel:
			s.dragging = false
		}
	}
}

// Layout draws first and second with the bar between them.
func (s *Splitter) Layout(gtx layout.Context, th *theme.Theme, first, second layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	length := size.X
	if s.Axis == layout.Vertical {
		length = size.Y
	}
	bar := gtx.Dp(s.Bar)
	s.total = max(length-bar, 1)
	minSize := min(gtx.Dp(s.MinSize), s.total/2)
	if s.Ratio <= 0 || s.Ratio >= 1 {
		s.Ratio = 0.5
	}
	a := min(max(int(float32(s.total)*s.Ratio), minSize), s.total-minSize)
	if s.Size > 0 {
		s.pxPerDp = gtx.Metric.PxPerDp
		maxA := s.total - minSize
		if s.MinSecond > 0 {
			// The second widget keeps its minimum; the first gives way,
			// down to its own minimum or half of the length.
			minSize = min(gtx.Dp(s.MinSize), s.total/2)
			maxA = max(s.total-gtx.Dp(s.MinSecond), minSize)
		}
		a = min(max(gtx.Dp(s.Size), minSize), maxA)
		if s.SizeSecond {
			a = s.total - a
		}
	}
	s.barPos = a

	pt := func(along, across int) image.Point {
		if s.Axis == layout.Vertical {
			return image.Pt(across, along)
		}
		return image.Pt(along, across)
	}
	across := size.Y
	if s.Axis == layout.Vertical {
		across = size.X
	}

	cgtx := gtx
	cgtx.Constraints = layout.Exact(pt(a, across))
	first(cgtx)

	st := op.Offset(pt(a, 0)).Push(gtx.Ops)
	barSize := pt(bar, across)
	theme.Fill(gtx, th.Border, barSize)
	area := clip.Rect{Max: barSize}.Push(gtx.Ops)
	event.Op(gtx.Ops, &s.tag)
	if s.Axis == layout.Vertical {
		pointer.CursorRowResize.Add(gtx.Ops)
	} else {
		pointer.CursorColResize.Add(gtx.Ops)
	}
	area.Pop()
	st.Pop()

	st = op.Offset(pt(a+bar, 0)).Push(gtx.Ops)
	cgtx.Constraints = layout.Exact(pt(s.total-a, across))
	second(cgtx)
	st.Pop()
	return layout.Dimensions{Size: size}
}

// BarPos returns the bar position of the last layout in pixels.
func (s *Splitter) BarPos() int { return s.barPos }
