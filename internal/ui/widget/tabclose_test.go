package widget

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
)

// frameEvents is frame, returning the events of the bar.
func (d *tabBarDriver) frameEvents(w, current int) []TabEvent {
	d.ops.Reset()
	gtx := layout.Context{Ops: &d.ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(w, 40)), Now: time.Now().Add(d.skew), Source: d.router.Source()}
	evs := d.b.Update(gtx)
	d.b.Layout(gtx, d.th, d.items, current, true)
	d.router.Frame(gtx.Ops)
	return evs
}

// moveTo moves the pointer to p and lays out a frame.
func (d *tabBarDriver) moveTo(p image.Point, w, current int) {
	d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(p.X), float32(p.Y))})
	d.frame(w, current)
}

// clickAt clicks at p and returns the events of the bar.
func (d *tabBarDriver) clickAt(p image.Point, w, current int) []TabEvent {
	pos := f32.Pt(float32(p.X), float32(p.Y))
	d.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pos},
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos},
	)
	return d.frameEvents(w, current)
}

func hasKind(evs []TabEvent, k TabEventKind, i int) bool {
	for _, e := range evs {
		if e.Kind == k && e.Index == i {
			return true
		}
	}
	return false
}

// Only TabCloseAlways keeps room for the × in each tab; the others a
// padding after the name.
func TestTabCloseWidth(t *testing.T) {
	widths := map[TabCloseMode]int{}
	for _, m := range []TabCloseMode{TabCloseHover, TabCloseAlways, TabCloseNever} {
		d := newTabBarDriver(3)
		d.items[1].Label = "a rather long folder name" // above the minimum width
		d.b.Close = m
		d.frame(1000, 0)
		d.frame(1000, 0)
		widths[m] = d.b.TabRect(1).Dx()
	}
	saved := int(tabClose) - int(newTabBarDriver(0).th.Pad)
	if got := widths[TabCloseAlways] - widths[TabCloseHover]; got != saved {
		t.Errorf("Always %d, Hover %d: difference %d, want %d", widths[TabCloseAlways], widths[TabCloseHover], got, saved)
	}
	if widths[TabCloseNever] != widths[TabCloseHover] {
		t.Errorf("Never %d, want as Hover %d", widths[TabCloseNever], widths[TabCloseHover])
	}
}

// With TabCloseHover (the default) only the hovered tab shows its ×, the
// current one too only under the pointer; a click on it closes the tab,
// one in its middle selects it. The widths stay as the pointer moves.
func TestTabCloseHover(t *testing.T) {
	d := newTabBarDriver(3)
	d.frame(1000, 0)
	d.frame(1000, 0)
	for i := range 3 {
		if d.b.xs[i] {
			t.Fatalf("tab %d shows × without the pointer", i)
		}
		if d.b.CloseRect(i).Empty() {
			t.Fatalf("tab %d: no place for the ×", i)
		}
	}
	before := d.b.TabRect(2)
	d.moveTo(d.b.TabRect(1).Min.Add(image.Pt(5, 5)), 1000, 0)
	if !d.b.xs[1] || d.b.xs[0] || d.b.xs[2] {
		t.Fatalf("× shown %v; want only on the hovered tab 1", d.b.xs)
	}
	if d.b.TabRect(2) != before {
		t.Fatalf("tab 2 moved with the hover: %v, was %v", d.b.TabRect(2), before)
	}
	d.moveTo(d.b.TabRect(0).Min.Add(image.Pt(5, 5)), 1000, 0)
	if !d.b.xs[0] {
		t.Fatal("current tab under the pointer shows no ×")
	}

	r := d.b.TabRect(2)
	mid := image.Pt(r.Min.X+r.Dx()/3, 10)
	if evs := d.clickAt(mid, 1000, 0); !hasKind(evs, TabSelected, 2) || hasKind(evs, TabClosed, 2) {
		t.Fatalf("click in the middle: %v; want TabSelected 2", evs)
	}
	d.skew += time.Second // no double click
	x := d.b.CloseRect(2)
	if evs := d.clickAt(x.Min.Add(x.Size().Div(2)), 1000, 2); !hasKind(evs, TabClosed, 2) {
		t.Fatalf("click on the ×: %v; want TabClosed 2", evs)
	}
}

// TabCloseAlways shows the × on the current tab without the pointer.
func TestTabCloseAlways(t *testing.T) {
	d := newTabBarDriver(3)
	d.b.Close = TabCloseAlways
	d.frame(1000, 1)
	d.frame(1000, 1)
	if !d.b.xs[1] || d.b.xs[0] || d.b.xs[2] {
		t.Fatalf("× shown %v; want only on the current tab 1", d.b.xs)
	}
}

// TabCloseNever shows no × and a click at the right end selects the tab.
func TestTabCloseNever(t *testing.T) {
	d := newTabBarDriver(3)
	d.b.Close = TabCloseNever
	d.frame(1000, 0)
	d.frame(1000, 0)
	r := d.b.TabRect(1)
	d.moveTo(r.Min.Add(image.Pt(5, 5)), 1000, 0)
	if d.b.xs[1] || !d.b.CloseRect(1).Empty() {
		t.Fatalf("Never: × shown %v, place %v", d.b.xs, d.b.CloseRect(1))
	}
	if evs := d.clickAt(image.Pt(r.Max.X-3, 10), 1000, 0); !hasKind(evs, TabSelected, 1) || hasKind(evs, TabClosed, 1) {
		t.Fatalf("click at the right end: %v; want TabSelected 1", evs)
	}
}
