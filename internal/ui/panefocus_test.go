package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"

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
