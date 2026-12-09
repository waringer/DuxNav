package widget

import (
	"time"

	"gioui.org/layout"
)

// edgeScroll scrolls a list while the pointer is at or beyond one of its
// edges (rubber band, drags over the list), at a speed growing with the
// distance.
type edgeScroll struct {
	last time.Time // of the last step; zero: none yet
	acc  float32   // px not yet applied
}

// edgeSpeed is the speed of an edge scroll in rows per second: minimum at
// the edge, plus gain per row of distance, up to the maximum.
type edgeSpeed struct{ min, gain, max float32 }

var (
	bandSpeed = edgeSpeed{2, 4, 40}  // the pointer beyond the edge
	dragSpeed = edgeSpeed{2, 18, 20} // the pointer inside the edge zone
)

// stop ends a scroll; the next step starts the clock anew.
func (e *edgeScroll) stop() { *e = edgeScroll{} }

// step scrolls p by d px of distance (negative: up) for the time since the
// last step and reports whether it keeps scrolling (the caller asks for
// another frame) and whether p moved.
func (e *edgeScroll) step(now time.Time, d float32, rowH int, p *layout.Position, sp edgeSpeed) (scrolling, moved bool) {
	if d == 0 || rowH <= 0 || (d < 0 && p.First == 0 && p.Offset <= 0) || (d > 0 && !p.BeforeEnd) {
		e.stop()
		return false, false
	}
	n := e.advance(now, d, rowH, sp)
	p.Offset += n
	if p.First == 0 && p.Offset < 0 {
		p.Offset = 0
	}
	return true, n != 0
}

// stepX scrolls *x (0…limit) sideways by d px of distance (negative: left)
// like step, with unit px per "row" of speed, and reports whether it keeps
// scrolling.
func (e *edgeScroll) stepX(now time.Time, d float32, unit int, x *int, limit int, sp edgeSpeed) bool {
	if d == 0 || unit <= 0 || (d < 0 && *x <= 0) || (d > 0 && *x >= limit) {
		e.stop()
		return false
	}
	*x = min(max(*x+e.advance(now, d, unit, sp), 0), limit)
	return true
}

// advance returns the whole px to scroll by for the time since the last
// step (negative: up or left); the first step only starts the clock.
func (e *edgeScroll) advance(now time.Time, d float32, unit int, sp edgeSpeed) int {
	n := 0
	if !e.last.IsZero() {
		dt := min(now.Sub(e.last), 100*time.Millisecond)
		dist := d
		if dist < 0 {
			dist = -dist
		}
		speed := min(sp.min+dist/float32(unit)*sp.gain, sp.max)
		px := speed * float32(unit) * float32(dt.Seconds())
		if d < 0 {
			px = -px
		}
		e.acc += px
		n = int(e.acc)
		e.acc -= float32(n)
	}
	e.last = now
	return n
}

// zoneDepth is how far y lies inside the edge zone (zone px wide) of a
// rows area of height h: negative at the top, positive at the bottom, 0
// outside the zones.
func zoneDepth(y float32, h, zone int) float32 {
	switch {
	case y < float32(zone):
		return y - float32(zone)
	case y >= float32(h-zone):
		return y - float32(h-zone-1)
	}
	return 0
}
