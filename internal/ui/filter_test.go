package ui

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// filterDriver is a window in a folder with a subfolder, a large and two
// small files.
func filterDriver(t *testing.T) *uiDriver {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for n, size := range map[string]int{"big.bin": 2 << 20, "a.txt": 10, "b.md": 20} {
		if err := os.WriteFile(filepath.Join(root, n), make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	return d
}

func listNames(l *app.Lister) []string {
	var out []string
	for i := range l.Len() {
		out = append(out, l.Entry(i).DisplayName())
	}
	return out
}

// Filter replaces the filter of the tab, with ADD it changes the criteria
// given, an empty value removes one, CLEAR all; bad values leave it.
func TestFilterCommand(t *testing.T) {
	d := filterDriver(t)
	l := d.u.lister()
	step := func(line string, want ...string) {
		t.Helper()
		if err := d.runOn(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		d.settle()
		if got := listNames(l); !slices.Equal(got, want) {
			t.Fatalf("%s: %v, want %v", line, got, want)
		}
	}
	step("Filter SIZE=1MB..", "sub", "big.bin")
	step("Filter EXT=txt,md", "sub", "a.txt", "b.md")
	step("Filter SIZE=..15 ADD", "sub", "a.txt")
	step("Filter SHOW=files ADD", "a.txt")
	step("Filter SIZE= ADD", "a.txt", "b.md")
	if got := filterText(l.AdvFilter()); got != "EXT=txt,md SHOW=files" {
		t.Fatalf("text %q", got)
	}
	for _, c := range []struct{ line, err string }{
		{"Filter SIZE=abc", "invalid size"},
		{"Filter", "needs PANEL, CLEAR"},
		{"Filter PANEL SIZE=1", "PANEL takes no"},
		{"Filter PANEL CLEAR", "PANEL takes no"},
		{"Filter CLOSE", "CLOSE needs PANEL"},
		{"Filter CLEAR SIZE=1", "CLEAR takes no"},
		{"Filter COLOR=red", "unknown argument"},
	} {
		if err := d.runOn(c.line); err == nil || !strings.Contains(err.Error(), c.err) {
			t.Errorf("%s: %v, want %q", c.line, err, c.err)
		}
	}
	if got := filterText(l.AdvFilter()); got != "EXT=txt,md SHOW=files" {
		t.Fatalf("changed by an error: %q", got)
	}
	step("Filter CLEAR", "sub", "a.txt", "b.md", "big.bin")

	// Comparisons pass the command line as typed.
	step("Filter SIZE=>1MB", "sub", "big.bin")
	step("Filter SIZE=<=10", "sub", "a.txt")
	if got := filterText(l.AdvFilter()); got != "SIZE=<=10" {
		t.Fatalf("text %q", got)
	}
	d.runLine("Filter CLEAR")

	// The text is a command line again, also with spaces and braces.
	d.runLine(`Filter NAME="a {{x} b*" SIZE=1KB..`)
	f := l.AdvFilter()
	if f.Get("NAME") != "a {x} b*" {
		t.Fatalf("NAME %q", f.Get("NAME"))
	}
	d.runLine("Filter CLEAR")
	d.runLine("Filter " + filterText(f))
	if !l.AdvFilter().Equal(f) {
		t.Fatalf("round trip %q", filterText(l.AdvFilter()))
	}
}

// An active filter shows in the status bar as a button with a menu, and in
// the tab menu as "Clear filter".
func TestFilterStatus(t *testing.T) {
	d := filterDriver(t)
	u, l := d.u, d.u.lister()
	if s := u.status(l); strings.Contains(s.Left, "filtered out") {
		t.Fatalf("without filter: %q", s.Left)
	}
	// tabMenu returns the submenu Filter of the tab menu, left open.
	tabMenu := func() []string {
		t.Helper()
		u.tabMenu(0, 0, image.Pt(50, 50))
		d.frame()
		d.choose(0, "Filter")
		d.waitFor("submenu", func() bool { return u.menu.Levels() == 2 })
		return d.menuLabels(1)
	}
	if got := tabMenu(); !slices.Equal(got, []string{"Edit filter…"}) {
		t.Fatalf("submenu Filter without filter %q", got)
	}
	u.menu.Close()
	if !u.pane(0).pv.filterRect.Empty() {
		t.Fatal("filter button without filter")
	}

	d.runLine("Filter SIZE=1MB..")
	d.settle()
	if s := u.status(l); !strings.Contains(s.Left, "2 filtered out") {
		t.Fatalf("status %q", s.Left)
	}
	if got := tabMenu(); !slices.Equal(got, []string{"Edit filter…", "-", "Clear filter"}) {
		t.Fatalf("submenu Filter %q", got)
	}
	d.choose(1, "Clear filter")
	if !l.AdvFilter().Empty() || l.Len() != 4 {
		t.Fatalf("tab menu did not clear: %v", listNames(l))
	}

	// The button in the status bar opens a menu: remove one criterion, or
	// all of them.
	d.runLine("Filter SIZE=..1MB EXT=md")
	d.settle()
	openMenu := func() []string {
		t.Helper()
		r := u.pane(0).pv.filterRect
		if r.Empty() {
			t.Fatal("no filter button")
		}
		d.click(widget.Center(r.Add(u.paneOrigin[0])))
		d.frame()
		if !u.menu.IsOpen() {
			t.Fatal("no filter menu")
		}
		return d.menuLabels(0)
	}
	want := []string{"Edit filter…", "-", "Save filter as…", "-", "Remove SIZE=..1MB", "Remove EXT=md", "-", "Clear filter"}
	if got := openMenu(); !slices.Equal(got, want) {
		t.Fatalf("menu %q, want %q", got, want)
	}
	d.choose(0, "Remove SIZE=..1MB")
	if got := filterText(l.AdvFilter()); got != "EXT=md" {
		t.Fatalf("after Remove: %q", got)
	}
	openMenu()
	d.choose(0, "Clear filter")
	if !l.AdvFilter().Empty() || l.Len() != 4 {
		t.Fatalf("menu did not clear: %v", listNames(l))
	}
	d.frame()
	if !u.pane(0).pv.filterRect.Empty() {
		t.Fatal("filter button without filter")
	}
}

// The filter menu of the right lister opens above its button, not at the
// left of the window; the click makes that lister active.
func TestFilterMenuRight(t *testing.T) {
	d := filterDriver(t)
	u := d.u
	d.runLine("Set DUAL=on")
	d.settle()
	u.ws.Active = 1
	d.runLine("Filter EXT=md")
	d.settle()
	u.ws.Active = 0
	d.frame()
	r := u.pane(1).pv.filterRect.Add(u.paneOrigin[1])
	if u.pane(1).pv.filterRect.Empty() || u.paneOrigin[1].X == 0 {
		t.Fatalf("button %v, origin %v", u.pane(1).pv.filterRect, u.paneOrigin[1])
	}
	d.click(widget.Center(r))
	d.frame()
	if !u.menu.IsOpen() {
		t.Fatal("no filter menu")
	}
	m := u.menu.ItemRect(0, 0)
	if m.Min.X < r.Min.X-5 || m.Min.X > r.Max.X || m.Max.Y > r.Min.Y+5 {
		t.Fatalf("menu item at %v, button at %v", m, r)
	}
	if u.ws.Active != 1 {
		t.Fatalf("active lister %d", u.ws.Active)
	}
	u.menu.Close()
}

// In a narrow status bar the filter shows as "Filter ▾" instead of being
// cut to nothing.
func TestFilterStatusNarrow(t *testing.T) {
	d := newDriver(t)
	s := widget.Status{Left: "0/7 folders", Right: "46.3 GB free of 50.0 GB", ShowMeter: true}
	s.Items = []widget.StatusItem{{Text: "Filter: SIZE=1MB.. EXT=jpg,png ▾", Short: "Filter ▾", Tag: new(widget.StatusButton)}}
	texts := func(w int) []string {
		gtx := d.gtx()
		gtx.Constraints = layout.Exact(image.Pt(w, 30))
		return widget.StatusItemTexts(gtx, d.u.th, s)
	}
	if got := texts(1500); got[0] != s.Items[0].Text {
		t.Fatalf("wide: %q", got)
	}
	if got := texts(450); got[0] != "Filter ▾" {
		t.Fatalf("narrow: %q", got)
	}
}

// The filter is saved with the tab; one that is not valid starts without.
func TestFilterSession(t *testing.T) {
	d := filterDriver(t)
	d.runLine("Filter SIZE=1MB.. SHOW=files")
	d.settle()
	ps := d.u.paneState(0)
	ts := ps.Tabs[ps.Current]
	if len(ts.Filter) != 2 || ts.Filter["SIZE"] != "1MB.." || ts.Filter["SHOW"] != "files" {
		t.Fatalf("saved %v", ts.Filter)
	}
	raw, err := json.Marshal(ps)
	if err != nil {
		t.Fatal(err)
	}
	var back PaneState
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	d2 := newDriver(t)
	d2.u.Open(t.TempDir())
	d2.settle()
	d2.u.restorePane(0, back)
	d2.settle()
	l := d2.u.ws.Panes[0].Lister()
	if got := filterText(l.AdvFilter()); got != "SIZE=1MB.. SHOW=files" {
		t.Fatalf("restored %q", got)
	}
	d2.waitFor("loaded", func() bool { return !l.Loading && l.Len() > 0 })
	if got := listNames(l); !slices.Equal(got, []string{"big.bin"}) {
		t.Fatalf("restored view %v", got)
	}

	if f := tabFilter(TabState{Filter: map[string]string{"SIZE": "abc", "EXT": "md"}}); !f.Empty() {
		t.Fatalf("bad filter kept: %v", f.Terms())
	}
	if ps := d2.u.paneState(0); ps.Tabs[0].Filter == nil {
		t.Fatal("lost on saving again")
	}
	other := newFileDriver(t, "x")
	if ps := other.u.paneState(0); ps.Tabs[0].Filter != nil {
		t.Fatalf("filter without one: %v", ps.Tabs[0].Filter)
	}
}
