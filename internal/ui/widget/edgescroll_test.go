package widget

import (
	"testing"
	"time"
)

func TestEdgeScrollX(t *testing.T) {
	var e edgeScroll
	now := time.Now()
	x := 50
	// The first step only starts the clock.
	if !e.stepX(now, 10, 20, &x, 100, bandSpeed) || x != 50 {
		t.Fatalf("first step: x %d", x)
	}
	now = now.Add(50 * time.Millisecond)
	e.stepX(now, 10, 20, &x, 100, bandSpeed)
	if x <= 50 {
		t.Fatalf("no scroll to the right: %d", x)
	}
	// Left, clamped at 0, then stopped.
	for range 20 {
		now = now.Add(100 * time.Millisecond)
		e.stepX(now, -200, 20, &x, 100, bandSpeed)
	}
	if x != 0 {
		t.Fatalf("not at 0: %d", x)
	}
	if e.stepX(now, -10, 20, &x, 100, bandSpeed) {
		t.Fatal("scrolling at 0")
	}
	// Right, clamped at the limit.
	for range 20 {
		now = now.Add(100 * time.Millisecond)
		e.stepX(now, 200, 20, &x, 100, bandSpeed)
	}
	if x != 100 || e.stepX(now, 10, 20, &x, 100, bandSpeed) {
		t.Fatalf("limit: %d", x)
	}
	if e.stepX(now, 0, 20, &x, 100, bandSpeed) {
		t.Fatal("scrolling without distance")
	}
}
