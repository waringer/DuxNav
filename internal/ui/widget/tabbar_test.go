package widget

import (
	"fmt"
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

// tabBarDriver lays out a TabBar of n tabs at a given width.
type tabBarDriver struct {
	b      TabBar
	th     *theme.Theme
	router input.Router
	ops    op.Ops
	items  []TabItem
	skew   time.Duration // added to the frame time
}

func newTabBarDriver(n int) *tabBarDriver {
	d := &tabBarDriver{th: theme.New("")}
	for i := range n {
		d.items = append(d.items, TabItem{Label: fmt.Sprintf("tab %02d", i)})
	}
	return d
}

func (d *tabBarDriver) frame(w, current int) {
	d.ops.Reset()
	gtx := layout.Context{Ops: &d.ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(w, 40)), Now: time.Now().Add(d.skew), Source: d.router.Source()}
	d.b.Update(gtx)
	d.b.Layout(gtx, d.th, d.items, current, true)
	d.router.Frame(gtx.Ops)
}

// shown returns the first drawn tab.
func (d *tabBarDriver) shown() int {
	for i, r := range d.b.tabs {
		if !r.Empty() {
			return i
		}
	}
	return -1
}

// A restored scroll position survives a first frame at another width and
// is kept exactly, even with the current tab scrolled out of view.
func TestTabBarRestore(t *testing.T) {
	d := newTabBarDriver(20)
	d.b.Restore(8, 2, 20)
	d.frame(300, 2) // narrow first frame (window not yet at its size)
	d.frame(1200, 2)
	d.frame(600, 2)
	if got := d.shown(); got != 8 || d.b.First() != 8 {
		t.Fatalf("first shown %d, First %d; want 8", got, d.b.First())
	}

	// Choosing another tab ends the restored position: it scrolls as usual.
	d.frame(600, 19)
	if r := d.b.TabRect(19); r.Empty() || r.Max.X > 600 {
		t.Fatalf("current tab 19 not visible: %v", r)
	}
	if d.b.First() == 8 {
		t.Fatal("restored position kept after choosing another tab")
	}
}

// The wheel ends the restored position.
func TestTabBarRestoreWheel(t *testing.T) {
	d := newTabBarDriver(20)
	d.b.Restore(5, 5, 20)
	d.frame(600, 5)
	d.frame(600, 5)
	d.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(100, 10), Scroll: f32.Pt(0, -120)})
	d.frame(600, 5)
	d.frame(300, 5)
	if got := d.b.First(); got != 6 {
		t.Fatalf("First after wheel %d, want 6", got)
	}
}

// The wheel turned down shows the tabs further left, with WheelDownRight
// further right; a horizontal wheel to the right always further right.
func TestTabBarWheelDirection(t *testing.T) {
	for _, c := range []struct {
		name      string
		downRight bool
		scroll    f32.Point
		want      int
	}{
		{"down", false, f32.Pt(0, 120), 4},
		{"up", false, f32.Pt(0, -120), 6},
		{"down, WheelDownRight", true, f32.Pt(0, 120), 6},
		{"up, WheelDownRight", true, f32.Pt(0, -120), 4},
		{"right", false, f32.Pt(120, 0), 6},
		{"right, WheelDownRight", true, f32.Pt(120, 0), 6},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := newTabBarDriver(20)
			d.b.WheelDownRight = c.downRight
			d.b.Restore(5, 5, 20)
			d.frame(600, 5)
			d.frame(600, 5)
			d.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(100, 10), Scroll: c.scroll})
			d.frame(600, 5)
			if got := d.b.First(); got != c.want {
				t.Fatalf("First %d, want %d", got, c.want)
			}
		})
	}
}

// The buttons and the × of a tab show the pointer over them.
func TestTabBarHover(t *testing.T) {
	d := newTabBarDriver(20)
	d.frame(600, 0)
	d.frame(600, 0)
	move := func(r image.Rectangle) {
		c := r.Min.Add(r.Size().Div(2))
		d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(c.X), float32(c.Y))})
		d.frame(600, 0)
	}
	for name, r := range map[string]image.Rectangle{"+": d.b.plus, "‹": d.b.left, "›": d.b.right, "×": d.b.closes[1]} {
		if r.Empty() {
			t.Fatalf("%s not laid out", name)
		}
		move(r)
		if !d.b.hovers(r) {
			t.Fatalf("%s: no hover", name)
		}
		if name != "×" && d.b.hovers(d.b.closes[1]) || name == "×" && d.b.hovers(d.b.plus) {
			t.Fatalf("%s: hover on another button", name)
		}
	}
	d.router.Queue(pointer.Event{Kind: pointer.Leave, Source: pointer.Mouse, Position: f32.Pt(-10, -10)})
	d.frame(600, 0)
	if d.b.hovers(d.b.closes[1]) {
		t.Fatal("hover kept after the pointer left")
	}
}

// Without a saved position (older sessions) the current tab is shown.
func TestTabBarRestoreNone(t *testing.T) {
	d := newTabBarDriver(20)
	d.frame(600, 0)
	d.b.Restore(-1, 15, 20)
	d.frame(600, 15)
	if r := d.b.TabRect(15); r.Empty() || r.Max.X > 600 {
		t.Fatalf("current tab 15 not visible: %v", r)
	}
}

// The buttons of the bar show their tooltip after the delay; a click hides
// it, a button at its stop has none.
func TestTabBarTooltip(t *testing.T) {
	d := newTabBarDriver(20)
	wakes := 0
	d.b.Wake = func(time.Duration) { wakes++ }
	d.frame(600, 0)
	d.frame(600, 0)
	at := func(r image.Rectangle) f32.Point {
		c := r.Min.Add(r.Size().Div(2))
		return f32.Pt(float32(c.X), float32(c.Y))
	}
	rest := func(r image.Rectangle) string {
		d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at(r)})
		d.frame(600, 0)
		if got := d.b.TipShown(); got != "" {
			t.Fatalf("tip %q shown at once", got)
		}
		d.skew += tipDelay
		d.frame(600, 0)
		return d.b.TipShown()
	}
	if got := rest(d.b.plus); got != "New tab (behind the last one)" {
		t.Fatalf("+: tip %q", got)
	}
	if wakes == 0 {
		t.Fatal("no frame asked for the delay")
	}
	if got := rest(d.b.right); got != "Scroll tabs right" {
		t.Fatalf("›: tip %q", got)
	}
	d.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(d.b.right)},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at(d.b.right)},
	)
	d.frame(600, 0)
	if got := d.b.TipShown(); got != "" {
		t.Fatalf("tip %q kept after the click", got)
	}
	// ‹ is at its stop while the first tab is shown.
	d.b.first = 0
	d.frame(600, 0)
	if got := rest(d.b.left); got != "" {
		t.Fatalf("‹ at the stop: tip %q", got)
	}
}

// With more tabs than fit, ‹ sits at the left edge and › at the right one,
// the tabs and "+" between them; without overflow there are no buttons.
func TestTabBarScrollButtonsAtEdges(t *testing.T) {
	d := newTabBarDriver(20)
	d.frame(600, 0)
	d.frame(600, 0)
	b := &d.b
	if b.left.Min.X != 0 || b.right.Max.X != 600 || b.left.Empty() || b.right.Empty() {
		t.Fatalf("buttons %v %v", b.left, b.right)
	}
	first := d.shown()
	if first < 0 {
		t.Fatal("no tab shown")
	}
	last := first
	for i, r := range b.tabs {
		if r.Empty() {
			continue
		}
		last = i
		if r.Min.X < b.left.Max.X || r.Max.X > b.plus.Min.X {
			t.Errorf("tab %d %v outside the room between ‹ and +", i, r)
		}
	}
	if b.tabs[first].Min.X != b.left.Max.X {
		t.Errorf("first tab at %d, ‹ ends at %d", b.tabs[first].Min.X, b.left.Max.X)
	}
	if b.plus.Min.X != b.tabs[last].Max.X || b.plus.Max.X > b.right.Min.X {
		t.Errorf("+ %v, last tab %v, › %v", b.plus, b.tabs[last], b.right)
	}

	d2 := newTabBarDriver(2)
	d2.frame(600, 0)
	if !d2.b.left.Empty() || !d2.b.right.Empty() || d2.b.tabs[0].Min.X != 0 {
		t.Errorf("no overflow: buttons %v %v, tab %v", d2.b.left, d2.b.right, d2.b.tabs[0])
	}
}

// A tab with a question gets the icon slot, and the scroll button towards
// it is marked while it is out of view, not while it is shown.
func TestTabBarQuestionMarks(t *testing.T) {
	d := newTabBarDriver(20)
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	plain := tabWidth(gtx, d.th, d.items[0], TabCloseHover)
	d.items[19].Question = true
	if w := tabWidth(gtx, d.th, d.items[19], TabCloseHover); w <= plain {
		t.Errorf("width with question %d, without %d", w, plain)
	}
	d.frame(600, 0)
	d.frame(600, 0)
	if l, r := d.b.QuestionMarks(); l || !r {
		t.Fatalf("question right of the view: marks %v %v", l, r)
	}
	d.frame(600, 19) // the asking tab comes into view
	d.frame(600, 19)
	if l, r := d.b.QuestionMarks(); l || r {
		t.Fatalf("question in view: marks %v %v", l, r)
	}
	d.items[0].Question = true
	d.frame(600, 19)
	if l, r := d.b.QuestionMarks(); !l || r {
		t.Fatalf("question left of the view: marks %v %v", l, r)
	}
}
