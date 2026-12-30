package ui

import (
	"image"
	"path/filepath"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/ui/widget"
)

// adv is the panel "Filter" of the current tab.
func (d *uiDriver) adv() *advPanel { return &d.tv().adv }

// advField returns a window position inside field j of the panel of the
// current tab of pane i.
func (d *uiDriver) advField(i, j int) f32.Point {
	p := d.u.pane(i)
	off := d.u.paneOrigin[i].Add(image.Pt(0, p.pv.advTop))
	return widget.Center(p.tv.adv.rects[j].Add(off))
}

// openAdv opens the panel with Ctrl+Shift+F and waits for the focus.
func (d *uiDriver) openAdv() *advPanel {
	d.t.Helper()
	d.key("F", key.ModShortcut|key.ModShift)
	d.settleFocus()
	a := d.adv()
	if !a.open {
		d.t.Fatal("Ctrl+Shift+F: no panel")
	}
	return a
}

// Ctrl+Shift+F opens the panel with the filter of the tab and the focus in
// Name; Esc closes it and the filter stays; Filter PANEL CLOSE closes it;
// the items of the tab menu and the filter menu open it with the focus in
// Name.
func TestFilterPanelOpen(t *testing.T) {
	d := filterDriver(t)
	u := d.u
	if err := d.runOn("Filter EXT=md"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	a := d.openAdv()
	if a.fields[1].Text() != "md" || a.fields[0].Text() != "" || !d.focusedOn(a.fields[0].Tag()) {
		t.Fatalf("open: ext %q name %q, name focused %v", a.fields[1].Text(), a.fields[0].Text(), d.focusedOn(a.fields[0].Tag()))
	}
	if d.u.pane(0).pv.advTop == 0 || a.rects[0].Empty() {
		t.Fatal("panel not laid out")
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if a.open || filterText(u.lister().AdvFilter()) != "EXT=md" || !d.tv().listFocused {
		t.Fatalf("Esc: open %v filter %q list focused %v", a.open, filterText(u.lister().AdvFilter()), d.tv().listFocused)
	}

	if err := d.runOn("Filter PANEL"); err != nil || !a.open {
		t.Fatalf("Filter PANEL: %v, open %v", err, a.open)
	}
	if err := d.runOn("Filter PANEL CLOSE"); err != nil || a.open {
		t.Fatalf("Filter PANEL CLOSE: %v, open %v", err, a.open)
	}
	d.settleFocus()

	open := func(what string, menu func(), labels ...string) {
		t.Helper()
		menu()
		d.frame()
		for li, label := range labels {
			d.choose(li, label)
			if li < len(labels)-1 {
				d.waitFor("submenu", func() bool { return u.menu.Levels() == li+2 })
			}
		}
		d.settleFocus()
		if !a.open || !d.focusedOn(a.fields[0].Tag()) {
			t.Fatalf("%s: open %v, name focused %v", what, a.open, d.focusedOn(a.fields[0].Tag()))
		}
		d.key(key.NameEscape, 0)
		d.settleFocus()
	}
	open("tab menu", func() { u.tabMenu(0, 0, image.Pt(100, 100)) }, "Filter", "Edit filter…")
	open("filter menu", func() { u.filterMenu(u.pane(0), image.Pt(100, 400)) }, "Edit filter…")

	// The command bar gives the focus back to the list as it closes.
	d.runBar("Filter PANEL")
	d.settleFocus()
	if !a.open || !d.focusedOn(a.fields[0].Tag()) {
		t.Fatalf("command bar: open %v, name focused %v", a.open, d.focusedOn(a.fields[0].Tag()))
	}
}

// Typing in a field filters at once; a text that is not valid leaves the
// list and shows why only on Enter; Enter with a valid text goes to the
// list, the panel stays; Show and Clear work by key.
func TestFilterPanelLive(t *testing.T) {
	d := filterDriver(t)
	l := d.u.lister()
	a := d.openAdv()
	list := func(what string, want ...string) {
		t.Helper()
		d.settle()
		if got := listNames(l); !slices.Equal(got, want) {
			t.Fatalf("%s: %v, want %v", what, got, want)
		}
	}
	d.click(d.advField(0, 2)) // Size
	d.settleFocus()
	d.typeText(">1MB")
	list(">1MB", "sub", "big.bin")
	d.typeText("x")
	list(">1MBx", "sub", "big.bin")
	if a.fields[2].Hint != "" {
		t.Fatalf("hint while typing: %q", a.fields[2].Hint)
	}
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if a.fields[2].Hint == "" || !d.focusedOn(a.fields[2].Tag()) || !a.open {
		t.Fatalf("Enter on a bad text: hint %q, focused %v", a.fields[2].Hint, d.focusedOn(a.fields[2].Tag()))
	}
	d.key(key.NameDeleteBackward, 0)
	list("back to >1MB", "sub", "big.bin")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if a.fields[2].Hint != "" || !d.tv().listFocused || !a.open {
		t.Fatalf("Enter: hint %q, list focused %v, open %v", a.fields[2].Hint, d.tv().listFocused, a.open)
	}

	d.click(d.advField(0, 5))
	d.settleFocus()
	d.tabTo(a.show.Tag())
	d.key(key.NameRightArrow, 0)
	list("Show files", "big.bin")
	if got := filterText(l.AdvFilter()); got != "SIZE=>1MB SHOW=files" {
		t.Fatalf("filter %q", got)
	}
	d.tabTo(&a.clear.Clickable)
	d.key(key.NameSpace, 0)
	list("Clear", "sub", "a.txt", "b.md", "big.bin")
	if !l.AdvFilter().Empty() || a.fields[2].Text() != "" || a.show.Value != 0 || !a.open {
		t.Fatalf("Clear: filter %q size %q show %d open %v", filterText(l.AdvFilter()), a.fields[2].Text(), a.show.Value, a.open)
	}
}

// A filter changed elsewhere shows in the fields, except a field with a
// text that is not valid being typed in.
func TestFilterPanelSync(t *testing.T) {
	d := filterDriver(t)
	a := d.openAdv()
	d.click(d.advField(0, 2))
	d.settleFocus()
	d.typeText("abc")
	if err := d.runOn("Filter EXT=md ADD"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if a.fields[1].Text() != "md" || a.fields[2].Text() != "abc" {
		t.Fatalf("ext %q, size %q", a.fields[1].Text(), a.fields[2].Text())
	}
}

// The panel belongs to its tab: another tab shows its own (closed), the
// panel stays open in another folder.
func TestFilterPanelTabs(t *testing.T) {
	d := filterDriver(t)
	l := d.u.lister()
	root := l.Path
	d.openAdv()
	if err := d.runOn("Tab NEW"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if d.adv().open {
		t.Fatal("new tab shows the panel")
	}
	if err := d.runOn("Tab PREV"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if !d.adv().open {
		t.Fatal("panel of the first tab closed")
	}
	l.Navigate(filepath.Join(root, "sub"))
	d.settle()
	if !d.adv().open {
		t.Fatal("panel closed in another folder")
	}
}

// Tab and Shift+Tab go round the fields, Show, Clear and ×.
func TestFilterPanelFocus(t *testing.T) {
	d := filterDriver(t)
	a := d.openAdv()
	var stops []any
	for j := range a.fields {
		stops = append(stops, a.fields[j].Tag())
	}
	stops = append(stops, a.show.Tag(), &a.presets.Clickable, &a.clear.Clickable, &a.close.Clickable)
	for k := 1; k <= len(stops); k++ {
		d.key(key.NameTab, 0)
		d.settleFocus()
		if want := stops[k%len(stops)]; !d.focusedOn(want) {
			t.Fatalf("Tab %d: stop %d not focused", k, k%len(stops))
		}
	}
	for _, want := range []any{&a.close.Clickable, &a.clear.Clickable, &a.presets.Clickable, a.show.Tag(), a.fields[5].Tag()} {
		d.key(key.NameTab, key.ModShift)
		d.settleFocus()
		if !d.focusedOn(want) {
			t.Fatalf("Shift+Tab: %T not focused", want)
		}
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if a.open {
		t.Fatal("Esc on ×: panel open")
	}
}

// A pane narrower than two columns shows the fields in one column.
func TestFilterPanelNarrow(t *testing.T) {
	d := filterDriver(t)
	d.runLine("Set DUAL=off")
	d.settle()
	a := d.openAdv()
	if r := a.rects; r[1].Min.Y != r[0].Min.Y || r[1].Min.X <= r[0].Min.X {
		t.Fatalf("wide: %v %v", r[0], r[1])
	}
	// The fields are framed boxes, in line, with room before each label.
	pad := d.u.th.Pad
	for j := range a.fields {
		if f := &a.fields[j]; !f.Boxed || f.FieldX() != f.LabelWidth+int(pad) || f.LabelWidth != a.fields[0].LabelWidth {
			t.Fatalf("field %d: boxed %v at %d", j, f.Boxed, f.FieldX())
		}
	}
	d.runLine("Set DUAL=on")
	d.settle()
	if r := a.rects; r[1].Min.X != r[0].Min.X || r[1].Min.Y <= r[0].Min.Y {
		t.Fatalf("narrow: %v %v", r[0], r[1])
	}
}

// TestFilterPanelListEsc: with the focus in the list, Esc closes the panel
// "Filter" before it clears the selection; the filter of the tab stays
// (F9j).
func TestFilterPanelListEsc(t *testing.T) {
	d := searchDriver(t, searchRoot(t))
	if err := d.runOn("Filter EXT=txt"); err != nil {
		t.Fatal(err)
	}
	a := d.openAdv()
	d.u.focusList = true
	d.settleFocus()
	l := d.u.lister()
	l.SelectAll()
	n := len(l.SelectedNames())
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if a.open || n == 0 || len(l.SelectedNames()) != n || l.AdvFilter().Get("EXT") != "txt" || !d.tv().listFocused {
		t.Fatalf("Esc: open %v, selected %d of %d, filter %q, list focused %v", a.open, len(l.SelectedNames()), n, l.AdvFilter().Get("EXT"), d.tv().listFocused)
	}
	d.key(key.NameEscape, 0)
	d.settle()
	if len(l.SelectedNames()) != 0 {
		t.Fatalf("2nd Esc: selected %v", l.SelectedNames())
	}
}

// Clear in the panel is Filter CLEAR: it clears the quick filter too, also
// if that is the only one, and empties a field with a text that is not
// valid; the panel stays open and the button keeps the focus.
func TestFilterPanelClearQuick(t *testing.T) {
	for _, line := range []string{"Filter EXT=md", ""} {
		d := filterDriver(t)
		l := d.u.lister()
		all := l.Len()
		d.typeText("b")
		if line != "" {
			d.runLine(line)
		}
		a := &d.tv().adv
		d.runLine("Filter PANEL")
		d.settleFocus()
		d.click(d.advField(0, 2)) // Size
		d.settleFocus()
		d.typeText("x")
		d.settle()
		if l.Filter != "b" || !d.tv().filter.Open() || a.bad[2] == nil {
			t.Fatalf("%q: quick filter %q, open %v, size %q", line, l.Filter, d.tv().filter.Open(), a.bad[2])
		}
		d.tabTo(&a.clear.Clickable)
		d.key(key.NameSpace, 0)
		d.settle()
		if l.Filter != "" || d.tv().filter.Open() || !l.AdvFilter().Empty() || l.Len() != all {
			t.Errorf("%q: Clear: quick filter %q, open %v, filter %q, %v", line, l.Filter, d.tv().filter.Open(), filterText(l.AdvFilter()), listNames(l))
		}
		if !a.open || a.fields[2].Text() != "" || a.bad[2] != nil || !d.focusedOn(&a.clear.Clickable) {
			t.Errorf("%q: Clear: panel open %v, size %q (%v), focused %v", line, a.open, a.fields[2].Text(), a.bad[2], d.focusedOn(&a.clear.Clickable))
		}
	}
}
