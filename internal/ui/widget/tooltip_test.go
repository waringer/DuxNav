package widget

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// With Fit a tip that would leave the bottom of the constraints shows
// above its control; without Fit it stays below.
func TestTooltipFit(t *testing.T) {
	th := theme.New("")
	var ops op.Ops
	t0 := time.Now()
	r := image.Rect(10, 70, 30, 90)
	for _, fit := range []bool{true, false} {
		tip := Tooltip{Fit: fit}
		for _, at := range []time.Duration{0, tipDelay} {
			ops.Reset()
			gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
				Constraints: layout.Exact(image.Pt(400, 100)), Now: t0.Add(at)}
			tip.Layout(gtx, th, 1, "Tip", r)
		}
		h := int(th.RowHeight)
		want := r.Max.Y
		if fit {
			want = r.Min.Y - h
		}
		if tip.Drawn() != "Tip" || tip.DrawnY() != want {
			t.Errorf("Fit %v: %q at %d, want at %d", fit, tip.Drawn(), tip.DrawnY(), want)
		}
	}
}

// The tip shows after the pointer rested for tipDelay, asks for one frame
// at that time, and starts over after Reset or on another control.
func TestTooltipDelay(t *testing.T) {
	th := theme.New("")
	var wakes []time.Duration
	tip := Tooltip{Wake: func(d time.Duration) { wakes = append(wakes, d) }}
	t0 := time.Now()
	var ops op.Ops
	frame := func(at time.Duration, key int) string {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(400, 40)), Now: t0.Add(at)}
		tip.Layout(gtx, th, key, "Tip", image.Rect(10, 0, 30, 20))
		return tip.Drawn()
	}

	if got := frame(0, 1); got != "" {
		t.Fatalf("shown at once: %q", got)
	}
	if got := frame(100*time.Millisecond, 1); got != "" {
		t.Fatalf("shown after 100 ms: %q", got)
	}
	if len(wakes) != 1 || wakes[0] != tipDelay {
		t.Fatalf("wakes %v, want one of %v", wakes, tipDelay)
	}
	if got := frame(tipDelay, 1); got != "Tip" {
		t.Fatalf("not shown after the delay: %q", got)
	}

	// After a click the delay starts over.
	tip.Reset()
	if got := frame(tipDelay+time.Millisecond, 1); got != "" {
		t.Fatalf("shown right after Reset: %q", got)
	}
	if got := frame(2*tipDelay+time.Millisecond, 1); got != "Tip" {
		t.Fatalf("not shown again: %q", got)
	}

	// Another control starts over too; none hides it.
	if got := frame(2*tipDelay+2*time.Millisecond, 2); got != "" {
		t.Fatalf("other control shown at once: %q", got)
	}
	if got := frame(4*tipDelay, 0); got != "" {
		t.Fatalf("shown without a control: %q", got)
	}
}

// A tip stays inside Room, which may reach beyond the constraints (a bar
// narrower than the window); without Room inside their width.
func TestTooltipRoom(t *testing.T) {
	th := theme.New("")
	var ops op.Ops
	t0 := time.Now()
	r := image.Rect(10, 0, 30, 20)
	for _, tc := range []struct {
		room image.Rectangle
		want func(w int) int
	}{
		{image.Rectangle{}, func(int) int { return 0 }},                   // the width of 40: from 0
		{image.Rect(-500, 0, 40, 100), func(w int) int { return 40 - w }}, // ends at the right of Room
		{image.Rect(-500, 0, 400, 100), func(int) int { return 10 }},      // at the control
	} {
		tip := Tooltip{Room: tc.room}
		for _, at := range []time.Duration{0, tipDelay} {
			ops.Reset()
			gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
				Constraints: layout.Exact(image.Pt(40, 20)), Now: t0.Add(at)}
			tip.Layout(gtx, th, 1, "A rather long tip", r)
		}
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
		w := th.TextWidth(gtx, "A rather long tip") + 2*gtx.Dp(th.Pad)
		if tip.Drawn() == "" || tip.DrawnX() != tc.want(w) {
			t.Errorf("room %v: at %d, want %d", tc.room, tip.DrawnX(), tc.want(w))
		}
	}
}
