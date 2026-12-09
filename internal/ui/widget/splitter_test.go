package widget

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// With SizeSecond the second side keeps its size: on a wider window and
// while the bar is dragged.
func TestSplitterSizeSecond(t *testing.T) {
	s := Splitter{Bar: 4, MinSize: 100, Size: 300, SizeSecond: true}
	th := theme.New("")
	var router input.Router
	var ops op.Ops
	var second int
	frame := func(w int) {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(w, 400)), Now: time.Now(), Source: router.Source()}
		s.Update(gtx)
		s.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}, func(gtx layout.Context) layout.Dimensions {
			second = gtx.Constraints.Max.X
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		router.Frame(gtx.Ops)
	}
	frame(1000)
	if second != 300 || s.BarPos() != 1000-4-300 {
		t.Fatalf("1000 px: second %d bar %d", second, s.BarPos())
	}
	frame(1200)
	if second != 300 || s.BarPos() != 1200-4-300 {
		t.Fatalf("1200 px: second %d bar %d", second, s.BarPos())
	}
	// Drag the bar 50 px to the left: the second side grows.
	x := float32(s.BarPos()) + 2
	router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, 100)},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x-50, 100)},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(x-50, 100)},
	)
	frame(1200)
	frame(1200)
	if s.Size != 350 || second != 350 {
		t.Fatalf("drag: size %v second %d", s.Size, second)
	}
}

// With MinSecond the second side keeps its minimum: a drag stops there, and
// on a narrow window the first side gives way down to its own minimum.
func TestSplitterMinSecond(t *testing.T) {
	s := Splitter{Bar: 4, MinSize: 100, MinSecond: 240, Size: 160}
	th := theme.New("")
	var router input.Router
	var ops op.Ops
	var first, second int
	frame := func(w int) {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(w, 400)), Now: time.Now(), Source: router.Source()}
		s.Update(gtx)
		s.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
			first = gtx.Constraints.Max.X
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}, func(gtx layout.Context) layout.Dimensions {
			second = gtx.Constraints.Max.X
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		router.Frame(gtx.Ops)
	}
	frame(1000)
	if first != 160 || second != 1000-4-160 {
		t.Fatalf("1000 px: first %d second %d", first, second)
	}
	// Drag the bar far to the right: it stops where the second side has
	// its minimum, and so does Size.
	x := float32(s.BarPos()) + 2
	router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, 100)},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x+900, 100)},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(x+900, 100)},
	)
	frame(1000)
	frame(1000)
	if second != 240 || s.Size != unit.Dp(1000-4-240) {
		t.Fatalf("drag: size %v second %d", s.Size, second)
	}
	// A narrow window: the first side gives way, Size stays.
	frame(500)
	if second != 240 || first != 500-4-240 || s.Size != unit.Dp(1000-4-240) {
		t.Fatalf("500 px: first %d second %d size %v", first, second, s.Size)
	}
	// Narrower still: the first side keeps its minimum.
	frame(300)
	if first != 100 {
		t.Fatalf("300 px: first %d", first)
	}
}
