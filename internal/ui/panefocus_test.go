package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/ui/widget"
)

// TestClickFieldInOtherPane: a click into a field of a panel ("Search",
// "Filter") in the other, inactive lister makes it active and gives the
// focus to the field, not to its list (the field took it with the press,
// the list must not take it back a frame later). A click on its list still
// focuses the list.
func TestClickFieldInOtherPane(t *testing.T) {
	d := searchDriver(t, searchRoot(t))
	u := d.u
	if !u.ws.Dual {
		u.ws.ToggleDual()
	}
	d.settle()
	at := func(r image.Rectangle) f32.Point {
		pv := u.pane(1).pv
		return widget.Center(r.Add(u.paneOrigin[1].Add(image.Pt(0, pv.advTop))))
	}
	back := func() {
		t.Helper()
		u.activate(0)
		d.settleFocus()
		if u.ws.Active != 0 || !u.pane(0).tv.listFocused {
			t.Fatalf("not back in pane 0: active %d", u.ws.Active)
		}
	}
	check := func(what string, tag any) {
		t.Helper()
		d.settleFocus()
		if u.ws.Active != 1 || !d.focusedOn(tag) {
			t.Fatalf("%s: active %d, focused %v, list focused %v", what, u.ws.Active, d.focusedOn(tag), u.pane(1).tv.listFocused)
		}
	}

	// The panel "Search" in pane 1, the focus in pane 0.
	u.activate(1)
	d.settleFocus()
	s := d.openSearchPanel()
	back()
	d.click(at(s.rects[searchCrit0]))
	check("search field", s.fields[searchCrit0].Tag())
	back()
	d.click(at(s.rects[searchFrom0]))
	check("search folder field", s.fields[searchFrom0].Tag())

	// Match case: enabled once Containing has a text.
	d.click(at(s.rects[searchContains0]))
	d.settleFocus()
	d.typeText("x")
	back()
	d.click(at(s.caseRect))
	check("Match case", s.matchCase.Tag())

	// The panel "Filter" in pane 1, opened from its list.
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.key("F", key.ModShortcut|key.ModShift)
	d.settleFocus()
	a := &u.pane(1).tv.adv
	if !a.open {
		t.Fatal("no panel Filter")
	}
	back()
	d.click(at(a.rects[2]))
	check("filter field", a.fields[2].Tag())

	// A click on the list of pane 1 focuses that list.
	d.key(key.NameEscape, 0)
	d.settleFocus()
	back()
	p := d.rowPoint(0)
	d.click(f32.Pt(p.X+float32(u.paneOrigin[1].X), p.Y+float32(u.paneOrigin[1].Y)))
	check("list", u.pane(1).tv.list.Tag())

	// A click on the free part of the breadcrumb of pane 1 edits the path
	// there, with the focus in the field.
	back()
	d.wider = 1200 // room beside the segments
	d.settle()
	d.click(f32.Pt(float32(u.paneOrigin[1].X)+900, float32(u.paneOrigin[1].Y)+markerHeight+float32(u.th.BarHeight)/2))
	d.settleFocus()
	if f := u.pane(1).tv.crumb.Field(); u.ws.Active != 1 || !f.Focused() {
		t.Fatalf("path field: active %d, editing %v, focused %v, list focused %v", u.ws.Active, u.pane(1).tv.crumb.Editing, f.Focused(), u.pane(1).tv.listFocused)
	}
}

// TestClickInactiveFromOtherWindow: back from another window, a click into
// the inactive lister makes it active and it keeps the focus. The window's
// FocusEvent is queued for the list that had the focus before; read after
// the click (the right pane comes after the left), it took the focus back.
func TestClickInactiveFromOtherWindow(t *testing.T) {
	d := newDriver(t)
	u := d.u
	d.u.Start(nil, t.TempDir())
	if !u.ws.Dual {
		u.ws.ToggleDual()
	}
	d.settle()
	for _, c := range []struct{ from, to int }{{1, 0}, {0, 1}} {
		u.activate(c.from)
		d.settleFocus()
		if u.ws.Active != c.from || !d.focusedOn(u.pane(c.from).tv.list.Tag()) {
			t.Fatalf("pane %d not active", c.from)
		}
		d.router.Queue(key.FocusEvent{Focus: false}) // another window
		d.frame()
		at := u.paneOrigin[c.to].Add(image.Pt(60, 200))
		d.now += 50 * time.Millisecond
		d.router.Queue(
			key.FocusEvent{Focus: true}, // back, by the click
			pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(at.X), float32(at.Y)), Time: d.now},
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(float32(at.X), float32(at.Y)), Time: d.now},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(float32(at.X), float32(at.Y)), Time: d.now},
		)
		d.settleFocus()
		if u.ws.Active != c.to || !d.focusedOn(u.pane(c.to).tv.list.Tag()) || !u.pane(c.to).tv.listFocused || u.pane(c.from).tv.listFocused {
			t.Fatalf("click into pane %d: active %d, focused %v", c.to, u.ws.Active, d.focusedOn(u.pane(c.to).tv.list.Tag()))
		}
	}
}
