package ui

import (
	"image"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// bannerPoint returns the window position of the middle of r, a rectangle
// in the banner of pane i.
func (d *uiDriver) bannerPoint(i int, r image.Rectangle) f32.Point {
	d.t.Helper()
	if r.Empty() {
		d.t.Fatal("button not shown")
	}
	p := d.u.pane(i)
	top := p.pv.listRect.Min.Y - int(d.u.th.BarHeight) - 1
	return widget.Center(r.Add(d.u.paneOrigin[i]).Add(image.Pt(0, top)))
}

// runOK runs line and waits for its result.
func (d *uiDriver) runOK(line string) {
	d.t.Helper()
	if err := d.runOn(line); err != nil {
		d.t.Fatalf("%s: %v", line, err)
	}
	d.settle()
}

// The banner shows in search results with an advanced filter, inherited
// (HERE) or set there, and nowhere else.
func TestFilterBannerShown(t *testing.T) {
	d := searchDriver(t, searchRoot(t))
	u := d.u
	root := u.lister().Path
	want := func(when, text string) {
		t.Helper()
		if got := d.tv().banner.text; got != text {
			t.Fatalf("%s: banner %q, want %q", when, got, text)
		}
	}
	d.runOK("Filter EXT=go")
	want("folder with a filter", "")
	d.runOK("Search *.txt")
	want("new tab", "")
	d.runOK("Filter EXT=go")
	want("set in the results", "Filter active: EXT=go")
	d.runOK("Filter CLEAR")
	want("cleared", "")

	u.ws.Panes[u.ws.Active].Current = 0
	d.settle()
	d.runOK("Search * SHOW=files HERE")
	want("HERE", "Filter active: EXT=go")
	if got := hitNames(u.lister()); !slices.Equal(got, []string{"c.go"}) {
		t.Fatalf("hits %v", got)
	}
	d.runOK("Go UP")
	if u.lister().Path != root {
		t.Fatalf("up: %q", u.lister().Path)
	}
	want("up", "")
	d.runOK("Go BACK")
	want("back", "Filter active: EXT=go")

	u.lister().Missing = true
	d.frame()
	want("missing", "")
	u.lister().Missing = false
	d.frame()
	want("found", "Filter active: EXT=go")

	// The setting, at once.
	d.runOK("Setting tabs.filterBanner=false")
	want("off", "")
	if d.u.pane(0).pv.listRect.Min.Y != markerHeight+int(u.th.BarHeight)+1 {
		t.Fatalf("off: list at %v", d.u.pane(0).pv.listRect)
	}
	d.runOK("Setting tabs.filterBanner=true")
	want("on", "Filter active: EXT=go")
}

// "Clear filter" shows all hits and gives the focus to the list, "Edit
// filter…" opens the panel "Filter" with the focus in its first field.
func TestFilterBannerButtons(t *testing.T) {
	d := searchDriver(t, searchRoot(t))
	d.runOK("Filter EXT=go")
	d.runOK("Search * SHOW=files HERE")
	d.click(d.bannerPoint(0, d.tv().banner.editRect))
	d.settleFocus()
	a := d.adv()
	if !a.open || !d.focusedOn(a.fields[0].Tag()) {
		t.Fatalf("edit: open %v", a.open)
	}
	if d.tv().banner.text == "" {
		t.Fatal("no banner with the panel open")
	}
	d.click(d.bannerPoint(0, d.tv().banner.clearRect))
	d.settle()
	d.settleFocus()
	l := d.u.lister()
	if !l.AdvFilter().Empty() || d.tv().banner.text != "" || !d.tv().listFocused {
		t.Fatalf("clear: filter %v, banner %q, list focused %v", l.AdvFilter().Terms(), d.tv().banner.text, d.tv().listFocused)
	}
	if got := hitNames(l); !slices.Equal(got, []string{"a.txt", "b.txt", "c.go"}) {
		t.Fatalf("hits %v", got)
	}
}

// The buttons of the inactive lister work on that lister and make it the
// active one.
func TestFilterBannerInactive(t *testing.T) {
	for _, edit := range []bool{false, true} {
		d := searchDriver(t, searchRoot(t))
		u := d.u
		d.runOK("Set DUAL=on")
		u.ws.Active = 0
		d.runOK("Filter EXT=txt")
		u.ws.Active = 1
		d.runOK("Go PATH=" + u.ws.Panes[0].Lister().Path)
		d.runOK("Filter EXT=go")
		d.runOK("Search * SHOW=files HERE")
		u.ws.Active = 0
		d.frame()
		b := &u.pane(1).tv.banner
		r := b.clearRect
		if edit {
			r = b.editRect
		}
		d.click(d.bannerPoint(1, r))
		d.settle()
		d.settleFocus()
		p := u.pane(1)
		if u.ws.Active != 1 || p.l.AdvFilter().Empty() == edit || p.tv.adv.open != edit {
			t.Fatalf("edit %v: active %d, filter %v, panel %v", edit, u.ws.Active, p.l.AdvFilter().Terms(), p.tv.adv.open)
		}
		if edit && !d.focusedOn(p.tv.adv.fields[0].Tag()) || !edit && !p.tv.listFocused {
			t.Fatalf("edit %v: focus", edit)
		}
		if o := u.pane(0); o.l.AdvFilter().Get("EXT") != "txt" || o.tv.adv.open {
			t.Fatalf("edit %v: other lister filter %v, panel %v", edit, o.l.AdvFilter().Terms(), o.tv.adv.open)
		}
	}
}

// The list starts below the banner: a click hits its row, the button of
// the filter in the status bar stays at its place.
func TestFilterBannerGeometry(t *testing.T) {
	d := searchDriver(t, searchRoot(t))
	u := d.u
	d.runOK("Filter EXT=txt")
	list, filter := u.pane(0).pv.listRect, u.pane(0).pv.filterRect
	d.runOK("Search * SHOW=files HERE")
	pv := u.pane(0).pv
	h := int(u.th.BarHeight) + 1
	if want := image.Rect(list.Min.X, list.Min.Y+h, list.Max.X, list.Max.Y); pv.listRect != want {
		t.Fatalf("list %v, want %v", pv.listRect, want)
	}
	if pv.filterRect.Min.Y != filter.Min.Y {
		t.Fatalf("filter button %v, before %v", pv.filterRect, filter)
	}
	d.click(d.itemPoint(1))
	l := u.lister()
	if l.Cursor != 1 || !l.IsSelected(1) {
		t.Fatalf("click on row 1: cursor %d", l.Cursor)
	}
	d.click(widget.Center(pv.filterRect.Add(u.paneOrigin[0])))
	d.frame()
	if !u.menu.IsOpen() {
		t.Fatal("no filter menu")
	}
	u.menu.Close()
}

// In a narrow lister first "Edit filter…" goes, then "Clear filter"; the
// text stays.
func TestFilterBannerNarrow(t *testing.T) {
	d := searchDriver(t, searchRoot(t))
	d.runOK("Filter EXT=go")
	d.runOK("Search * HERE")
	p := d.u.pane(0)
	b := &p.tv.banner
	at := func(w int) (clear, edit bool) {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(w, 600))}
		d.u.layoutFilterBanner(gtx, p)
		if b.text == "" {
			t.Fatalf("%d: no text", w)
		}
		for _, r := range []image.Rectangle{b.clearRect, b.editRect} {
			if r.Max.X > w || !r.Empty() && r.Min.X < int(d.u.th.BarHeight)+int(bannerMinText) {
				t.Fatalf("%d: button at %v", w, r)
			}
		}
		if b.clearRect.Overlaps(b.editRect) {
			t.Fatalf("%d: buttons %v and %v overlap", w, b.clearRect, b.editRect)
		}
		return !b.clearRect.Empty(), !b.editRect.Empty()
	}
	var got [][2]bool
	for w := 600; w > 50; w -= 10 {
		c, e := at(w)
		if s := [2]bool{c, e}; len(got) == 0 || got[len(got)-1] != s {
			got = append(got, s)
		}
	}
	if !slices.Equal(got, [][2]bool{{true, true}, {true, false}, {false, false}}) {
		t.Fatalf("buttons (clear, edit) from wide to narrow: %v", got)
	}
}

// The banner names the named filter.
func TestFilterBannerNamed(t *testing.T) {
	d := filterPresetsDriver(t, filtersWith(t, filterOf("Pictures", "EXT", "png,jpg")))
	d.runOK("Filter PRESET=Pictures")
	d.runOK("Search * HERE")
	if got := d.tv().banner.text; got != "Filter active: Pictures" || !app.IsSearch(d.u.lister().Path) {
		t.Fatalf("banner %q at %q", got, d.u.lister().Path)
	}
}
