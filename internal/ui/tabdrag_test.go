package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/app"
)

// dragTab drags tab i of pane from its bar to to (window coordinates) and
// releases it there with mods; esc presses Esc on the way.
func (d *uiDriver) dragTab(pane, i int, to f32.Point, mods key.Modifiers, esc bool) {
	d.t.Helper()
	pv := &d.u.panes[pane]
	r := pv.tabs.TabRect(i).Add(pv.tabsRect.Min).Add(d.u.paneOrigin[pane])
	start := f32.Pt(float32(r.Min.X+10), float32((r.Min.Y+r.Max.Y)/2))
	mid := f32.Pt((start.X+to.X)/2, (start.Y+to.Y)/2-40)
	d.dragTabVia(start, []f32.Point{mid, to}, mods, esc)
}

// dragTabVia presses at start, moves through via and releases at the last
// point of via.
func (d *uiDriver) dragTabVia(start f32.Point, via []f32.Point, mods key.Modifiers, esc bool) {
	d.t.Helper()
	to := via[len(via)-1]
	d.now += time.Second
	d.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: start, Time: d.now})
	d.frame()
	for _, p := range via {
		d.now += 20 * time.Millisecond
		d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p, Time: d.now})
		d.frame()
	}
	if esc {
		d.key(key.NameEscape, 0)
	}
	d.now += 20 * time.Millisecond
	d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: to, Modifiers: mods, Time: d.now})
	d.frame()
	d.settle()
}

// barPointOf is a window point on the tab bar of pane at x (relative to
// the bar).
func (d *uiDriver) barPointOf(pane, x int) f32.Point {
	pv := &d.u.panes[pane]
	r := pv.tabsRect.Add(d.u.paneOrigin[pane])
	return f32.Pt(float32(r.Min.X+x), float32((r.Min.Y+r.Max.Y)/2))
}

func TestTabDragToOtherLister(t *testing.T) {
	d := newFileDriver(t, "a")
	ws := d.u.ws
	p0, p1 := ws.Panes[0], ws.Panes[1]
	path := p0.Lister().Path
	ws.AddTab(0, path, -1, false)
	ws.AddTab(0, path, -1, false)
	d.settle()
	if !ws.Dual || len(p1.Tabs) != 1 {
		t.Fatalf("setup: dual %v, %d tabs right", ws.Dual, len(p1.Tabs))
	}

	// Tab 1 of the left lister onto the start of the right tab bar: moved.
	moved := p0.Tabs[1]
	moved.SetView(app.ViewList)
	d.u.view(moved).list.Columns[colName].Width = 222
	d.dragTab(0, 1, d.barPointOf(1, 3), 0, false)
	if len(p0.Tabs) != 2 || p0.Index(moved) >= 0 || p1.Index(moved) != 0 || p1.Current != 0 || ws.Active != 1 {
		t.Fatalf("move: left %d tabs, right at %d, current %d, active %d", len(p0.Tabs), p1.Index(moved), p1.Current, ws.Active)
	}
	if moved.View != app.ViewList || d.u.view(moved).list.Columns[colName].Width != 222 {
		t.Fatal("the moved tab must keep its view and columns")
	}
	if d.u.tabDrag.active {
		t.Fatal("drag state left over")
	}

	// With Ctrl into the right list: copied behind its current tab.
	src := p0.Tabs[0]
	list := d.u.panes[1].listRect.Add(d.u.paneOrigin[1])
	d.dragTab(0, 0, f32.Pt(float32(list.Min.X+50), float32(list.Min.Y+50)), key.ModShortcut, false)
	if len(p0.Tabs) != 2 || p0.Index(src) != 0 || len(p1.Tabs) != 3 || p1.Current != 1 || p1.Tabs[1] == src {
		t.Fatalf("copy: left %d, right %d current %d", len(p0.Tabs), len(p1.Tabs), p1.Current)
	}

	// Dropped back over the own lister, or cancelled with Esc: nothing.
	own := d.u.panes[0].listRect.Add(d.u.paneOrigin[0]).Min.Add(image.Pt(40, 40))
	d.dragTab(0, 0, f32.Pt(float32(own.X), float32(own.Y)), 0, false)
	d.dragTab(0, 0, d.barPointOf(1, 3), 0, true)
	if len(p0.Tabs) != 2 || len(p1.Tabs) != 3 {
		t.Fatalf("no-op drops: left %d, right %d", len(p0.Tabs), len(p1.Tabs))
	}

	// The last tab of a lister is copied.
	ws.CloseOthers(0, 0)
	d.settle()
	last := p0.Tabs[0]
	d.dragTab(0, 0, d.barPointOf(1, 3), 0, false)
	if len(p0.Tabs) != 1 || p0.Tabs[0] != last || len(p1.Tabs) != 4 || p1.Current != 0 {
		t.Fatalf("last tab: left %d, right %d current %d", len(p0.Tabs), len(p1.Tabs), p1.Current)
	}
}

// While a tab is dragged over the other bar, it shows where it goes.
func TestTabDragInsertMark(t *testing.T) {
	d := newFileDriver(t, "a")
	ws := d.u.ws
	ws.AddTab(0, ws.Panes[0].Lister().Path, -1, false)
	d.settle()
	w := d.barPointOf(1, 3)
	own := d.u.panes[0].tabsRect.Min.Add(d.u.paneOrigin[0])
	d.u.tabDrag = tabDrag{active: true, pane: 0, tab: 1, rel: f32.Pt(w.X-float32(own.X), w.Y-float32(own.Y))}
	d.u.finishTabDrag()
	if got := d.u.tabDragInsert(1); got != 0 {
		t.Fatalf("insert at %d", got)
	}
	if got := d.u.tabDragInsert(0); got != -1 {
		t.Fatalf("own bar: %d", got)
	}
	d.u.tabDrag = tabDrag{}
}

// Passing over the own tabs on the way out reorders nothing: the tab leaves
// from where it started, and its right neighbour becomes current.
func TestTabDragOutUndoesReorder(t *testing.T) {
	d := newFileDriver(t, "a")
	ws := d.u.ws
	p0, p1 := ws.Panes[0], ws.Panes[1]
	path := p0.Lister().Path
	ws.AddTab(0, path, -1, false)
	ws.AddTab(0, path, -1, false)
	d.settle()
	t0, t1, t2 := p0.Tabs[0], p0.Tabs[1], p0.Tabs[2]
	pv := &d.u.panes[0]
	tab := func(i int) f32.Point {
		r := pv.tabs.TabRect(i).Add(pv.tabsRect.Min).Add(d.u.paneOrigin[0])
		return f32.Pt(float32((r.Min.X+r.Max.X)/2), float32((r.Min.Y+r.Max.Y)/2))
	}
	start, over := tab(0), tab(2)
	start.X -= 20
	over.X += 20
	list := d.u.panes[1].listRect.Add(d.u.paneOrigin[1])
	d.dragTabVia(start, []f32.Point{tab(1), over, f32.Pt(float32(list.Min.X+50), float32(list.Min.Y+50))}, 0, false)
	if p1.Index(t0) < 0 || len(p0.Tabs) != 2 || p0.Tabs[0] != t1 || p0.Tabs[1] != t2 || p0.Lister() != t1 {
		t.Fatalf("left: %d tabs, t1 at %d, t2 at %d, current %d", len(p0.Tabs), p0.Index(t1), p0.Index(t2), p0.Current)
	}

	// Cancelled with Esc after the detour: the order is as before.
	a, b := p0.Tabs[0], p0.Tabs[1]
	d.dragTabVia(tab(0), []f32.Point{tab(1), f32.Pt(start.X, start.Y-80)}, 0, true)
	if p0.Tabs[0] != a || p0.Tabs[1] != b {
		t.Fatal("a cancelled drag out must leave the order alone")
	}
}

// "Move to other lister" in the tab menu moves the tab behind the current
// tab of the other lister; for the last tab it is greyed out.
func TestTabMenuMoveToOther(t *testing.T) {
	d := newFileDriver(t, "a")
	ws := d.u.ws
	p0, p1 := ws.Panes[0], ws.Panes[1]
	ws.AddTab(0, p0.Lister().Path, -1, false)
	d.settle()
	l := p0.Tabs[1]
	l.SetView(app.ViewList)
	d.u.tabMenu(0, 1, image.Pt(50, 50))
	clickMenuItem(d, "Move to other lister")
	d.settle()
	if len(p0.Tabs) != 1 || p1.Index(l) != 1 || p1.Current != 1 || ws.Active != 1 || l.View != app.ViewList {
		t.Fatalf("move: left %d, right at %d current %d, active %d", len(p0.Tabs), p1.Index(l), p1.Current, ws.Active)
	}
	d.u.tabMenu(0, 0, image.Pt(50, 50))
	d.frame()
	for _, it := range d.u.menu.Menu(0).Items {
		if it.Label == "Move to other lister" && !it.Disabled {
			t.Fatal("the last tab cannot move")
		}
	}
}
