package widget

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// tipDelay is how long the pointer rests on a control before its tooltip
// shows.
const tipDelay = 500 * time.Millisecond

// restTimer is the wait until the pointer has rested for tipDelay.
type restTimer struct {
	at    time.Time
	woken bool // wake was called for the end of the wait
}

func (r *restTimer) start(gtx layout.Context) { r.at, r.woken = gtx.Now, false }

// rested reports whether tipDelay has passed since start; until then it
// asks once for a frame at the end (wake, may be nil).
func (r *restTimer) rested(gtx layout.Context, wake func(d time.Duration)) bool {
	wait := tipDelay - gtx.Now.Sub(r.at)
	if wait > 0 && !r.woken && wake != nil {
		r.woken = true
		wake(wait)
	}
	return wait <= 0
}

// Tooltip shows a tip below a control the pointer rests on, after
// tipDelay. A widget keeps one Tooltip for all its controls and calls
// Layout each frame with the hovered one.
type Tooltip struct {
	// Wake asks for a frame after d (for the delay).
	Wake func(d time.Duration)
	// Above shows the tip above the control instead of below (for bars at
	// the bottom of the window).
	Above bool
	// Fit shows the tip above the control if below it would leave the
	// height of the constraints (gtx spans the window, as for menus).
	Fit bool
	// Room is the space the tip stays inside, horizontally, in the current
	// coordinates; empty: the width of gtx's constraints.
	Room image.Rectangle

	key    int // hovered control + 1, 0 for none
	rest   restTimer
	drawn  string // tip drawn by the last Layout
	drawnY int    // its top edge
	drawnX int    // its left edge
}

// Reset hides the tip until the pointer moves to another control or rests
// on this one again: after a click the control may have changed.
func (t *Tooltip) Reset() { t.key = 0 }

// Layout notes that control key (0: none) is hovered; once the pointer has
// rested on it for tipDelay it draws tip below r (above with Above) (in the current
// coordinates), kept inside the width of gtx's constraints (with Fit also
// inside their height). The tip is deferred: it covers what is drawn later.
func (t *Tooltip) Layout(gtx layout.Context, th *theme.Theme, key int, tip string, r image.Rectangle) {
	t.drawn = ""
	if key != t.key {
		t.key = key
		t.rest.start(gtx)
	}
	if key == 0 || tip == "" {
		return
	}
	if !t.rest.rested(gtx, t.Wake) {
		return
	}
	pad := gtx.Dp(th.Pad)
	size := image.Pt(th.TextWidth(gtx, tip)+2*pad, gtx.Dp(th.RowHeight))
	lo, hi := 0, gtx.Constraints.Max.X
	if !t.Room.Empty() {
		lo, hi = t.Room.Min.X, t.Room.Max.X
	}
	x := max(min(r.Min.X, hi-size.X), lo)
	m := op.Record(gtx.Ops)
	y := r.Max.Y
	above := t.Above
	if t.Fit && !above && y+size.Y > gtx.Constraints.Max.Y && r.Min.Y-size.Y >= 0 {
		above = true
	}
	if above {
		y = r.Min.Y - size.Y
	}
	t.drawnX, t.drawnY = x, y
	st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	theme.Fill(gtx, th.Border, size)
	in := op.Offset(image.Pt(1, 1)).Push(gtx.Ops)
	theme.Fill(gtx, th.Bg, size.Sub(image.Pt(2, 2)))
	in.Pop()
	tgtx := gtx
	tgtx.Constraints = layout.Exact(size)
	th.Text(tgtx, tip, text.Middle, th.Fg)
	st.Pop()
	op.Defer(gtx.Ops, m.Stop())
	t.drawn = tip
}

// Drawn returns the tip drawn by the last Layout, "" if none.
func (t *Tooltip) Drawn() string { return t.drawn }

// DrawnY returns the top edge of the tip drawn by the last Layout.
func (t *Tooltip) DrawnY() int { return t.drawnY }

// DrawnX returns the left edge of the tip drawn by the last Layout.
func (t *Tooltip) DrawnX() int { return t.drawnX }
