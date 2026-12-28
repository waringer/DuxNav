package ui

import (
	"context"
	"image"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
)

// searchPanelOf is the panel "Search" of the current tab.
func (d *uiDriver) searchPanelOf() *searchPanel { return &d.tv().search }

// searchField returns a window position inside field j of the panel
// "Search" of the current tab of the active pane.
func (d *uiDriver) searchField(j int) f32.Point {
	i := d.u.ws.Active
	p := d.u.pane(i)
	off := d.u.paneOrigin[i].Add(image.Pt(0, p.pv.advTop))
	return widget.Center(p.tv.search.rects[j].Add(off))
}

// enterField replaces the text of field j of the panel by text.
func (d *uiDriver) enterField(j int, text string) {
	d.t.Helper()
	d.click(d.searchField(j))
	d.settleFocus()
	d.key("A", key.ModShortcut)
	d.key(key.NameDeleteBackward, 0)
	d.typeText(text)
}

// openSearchPanel opens the panel with Ctrl+F and waits for the focus.
func (d *uiDriver) openSearchPanel() *searchPanel {
	d.t.Helper()
	d.key("F", key.ModShortcut)
	d.settleFocus()
	s := d.searchPanelOf()
	if !s.open {
		d.t.Fatal("Ctrl+F: no panel")
	}
	return s
}

// Ctrl+F opens the panel with the focus in Name; Esc, Search PANEL CLOSE
// and × close it; the panels "Search" and "Filter" exclude each other.
func TestSearchPanelOpen(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	s := d.openSearchPanel()
	if !d.focusedOn(s.fields[searchCrit0].Tag()) || s.fields[searchFrom0].Text() != "" || s.rects[0].Empty() {
		t.Fatalf("open: name focused %v, from %q", d.focusedOn(s.fields[searchCrit0].Tag()), s.fields[searchFrom0].Text())
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if s.open || !d.tv().listFocused {
		t.Fatalf("Esc: open %v, list focused %v", s.open, d.tv().listFocused)
	}
	if err := d.runOn("Search PANEL"); err != nil || !s.open {
		t.Fatalf("Search PANEL: %v, open %v", err, s.open)
	}
	if err := d.runOn("Search PANEL CLOSE"); err != nil || s.open {
		t.Fatalf("Search PANEL CLOSE: %v, open %v", err, s.open)
	}
	for _, line := range []string{"Search PANEL NAME=x", "Search PANEL NEWTAB", "Search CLOSE"} {
		if err := d.runOn(line); err == nil {
			t.Errorf("%s: no error", line)
		}
	}

	// The panel "Filter" closes it and the other way round.
	d.settleFocus()
	d.openSearchPanel()
	d.u.focusList = true // the keys of the list; a field keeps them
	d.settleFocus()
	a := d.openAdv()
	if s.open || !a.open {
		t.Fatalf("Ctrl+Shift+F: search %v filter %v", s.open, a.open)
	}
	d.u.focusList = true
	d.settleFocus()
	d.openSearchPanel()
	if a.open || !d.focusedOn(s.fields[searchCrit0].Tag()) {
		t.Fatalf("Ctrl+F: filter %v, name focused %v", a.open, d.focusedOn(s.fields[searchCrit0].Tag()))
	}

	// ×
	d.tabTo(&s.close.Clickable)
	d.key(key.NameSpace, 0)
	d.settleFocus()
	if s.open {
		t.Fatal("×: still open")
	}
}

// Enter searches; the panel goes with the search into the new tab and
// shows it there. From the results, a search replaces them and Back leads
// to the one before, the fields follow; leaving the search empties From.
func TestSearchPanelSearch(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	u := d.u
	first := u.lister()
	s := d.openSearchPanel()
	d.typeText("*.txt")
	d.key(key.NameReturn, 0)
	d.waitFor("results tab", func() bool { d.frame(); return u.lister() != first && !u.lister().Loading })
	d.settleFocus()
	l := u.lister()
	if got := hitNames(l); !slices.Equal(got, []string{"a.txt", "b.txt"}) {
		t.Fatalf("hits %v", got)
	}
	ns := d.searchPanelOf()
	if s.open || !ns.open || ns.fields[searchCrit0].Text() != "*.txt" || ns.fields[searchFrom0].Text() != root || !d.tv().listFocused {
		t.Fatalf("after: old open %v, new open %v name %q from %q, list focused %v",
			s.open, ns.open, ns.fields[searchCrit0].Text(), ns.fields[searchFrom0].Text(), d.tv().listFocused)
	}

	// Refine in the results tab.
	d.enterField(searchCrit0, "*.go")
	d.key(key.NameReturn, 0)
	d.waitFor("refined", func() bool { d.frame(); return !l.Loading && slices.Equal(hitNames(l), []string{"c.go"}) })
	if n := len(u.ws.Panes[u.ws.Active].Tabs); n != 2 || u.lister() != l {
		t.Fatalf("refine: %d tabs", n)
	}
	if err := d.runOn("Go BACK"); err != nil {
		t.Fatal(err)
	}
	d.waitFor("back", func() bool { d.frame(); return !l.Loading && slices.Equal(hitNames(l), []string{"a.txt", "b.txt"}) })
	if ns.fields[searchCrit0].Text() != "*.txt" {
		t.Fatalf("back: name %q", ns.fields[searchCrit0].Text())
	}
	// A search by command shows in the fields too.
	if err := d.runOn("Search SIZE=<1KB HERE"); err != nil {
		t.Fatal(err)
	}
	d.waitFor("command", func() bool {
		d.frame()
		return !l.Loading && app.IsSearch(l.Path) && ns.fields[searchCrit0+2].Text() == "<1KB"
	})
	if ns.fields[searchCrit0].Text() != "" {
		t.Fatalf("command: name %q", ns.fields[searchCrit0].Text())
	}

	if err := d.runOn("Go UP"); err != nil {
		t.Fatal(err)
	}
	d.waitFor("up", func() bool { d.frame(); return l.Path == root })
	d.frame()
	if !ns.open || ns.fields[searchFrom0].Text() != "" || ns.fields[searchCrit0+2].Text() != "<1KB" {
		t.Fatalf("up: open %v from %q size %q", ns.open, ns.fields[searchFrom0].Text(), ns.fields[searchCrit0+2].Text())
	}
}

// A criterion that is not valid shows why at Enter and nothing is searched;
// From must be a folder (checked off the UI thread), relative to the tab.
func TestSearchPanelChecks(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	u := d.u
	l := u.lister()
	tabs := func() int { return len(u.ws.Panes[u.ws.Active].Tabs) }
	s := d.openSearchPanel()
	d.enterField(searchCrit0+2, "huge") // Size
	if s.fields[searchCrit0+2].Hint != "" {
		t.Fatalf("hint while typing: %q", s.fields[searchCrit0+2].Hint)
	}
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if s.fields[searchCrit0+2].Hint == "" || !d.focusedOn(s.fields[searchCrit0+2].Tag()) || tabs() != 1 {
		t.Fatalf("bad size: hint %q focused %v tabs %d", s.fields[searchCrit0+2].Hint, d.focusedOn(s.fields[searchCrit0+2].Tag()), tabs())
	}
	d.enterField(searchCrit0+2, "")

	for _, c := range []struct{ from, hint string }{{"nope", "Not found"}, {"a.txt", "Not a folder"}, {"C:x", "Not a full path"}} {
		d.enterField(searchFrom0, c.from)
		d.key(key.NameReturn, 0)
		d.waitFor(c.from, func() bool { d.frame(); return s.fields[searchFrom0].Hint != "" })
		d.settle()
		if s.fields[searchFrom0].Hint != c.hint || tabs() != 1 || l.Path != root {
			t.Fatalf("from %s: hint %q tabs %d", c.from, s.fields[searchFrom0].Hint, tabs())
		}
	}

	d.enterField(searchFrom0, "sub")
	d.key(key.NameReturn, 0)
	d.waitFor("sub", func() bool { d.frame(); return u.lister() != l && !u.lister().Loading })
	if got := hitNames(u.lister()); !slices.Equal(got, []string{"b.txt", "c.go"}) {
		t.Fatalf("sub: %v", got)
	}
	if q, _ := app.ParseSearchPath(u.lister().Path); q.From != filepath.Join(root, "sub") {
		t.Fatalf("from %q", q.From)
	}
}

// While the search of the tab runs the button says Stop and stops it.
func TestSearchPanelStop(t *testing.T) {
	root := searchRoot(t)
	gateListing(t, filepath.Join(root, "sub"))
	d := searchDriver(t, root)
	u := d.u
	if err := d.runOn("Search *.txt HERE"); err != nil {
		t.Fatal(err)
	}
	l := u.lister()
	d.waitFor("a.txt", func() bool { d.frame(); return l.Len() == 1 })
	s := d.openSearchPanel()
	if !searching(l) {
		t.Fatal("not searching")
	}
	logged := logsCommands(t)
	d.tabTo(&s.run.Clickable)
	d.key(key.NameSpace, 0)
	d.settle()
	if !l.Stopped || l.Loading || !s.open {
		t.Fatalf("stopped %v loading %v open %v", l.Stopped, l.Loading, s.open)
	}
	logged("Search STOP (button)")
}

// fromSuggested returns the texts of the completions of From.
func fromSuggested(s *searchPanel) []string {
	items, _ := s.fields[searchFrom0].Completions()
	var out []string
	for _, c := range items {
		out = append(out, c.Text)
	}
	return out
}

// From suggests folders as it is typed: relative ones in the folder of the
// tab, absolute ones; Tab takes one, Enter searches there, Esc closes the
// list before the panel. A From set by a command asks for no list.
func TestSearchPanelFromSuggest(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	u := d.u
	first := u.lister()
	s := d.openSearchPanel()
	d.enterField(searchFrom0, "s")
	d.waitFor("relative suggestion", func() bool {
		d.frame()
		return slices.Contains(fromSuggested(s), `sub\`)
	})
	d.key(key.NameTab, 0)
	d.settleFocus()
	if got := s.fields[searchFrom0].Text(); got != `sub\` || !d.focusedOn(s.fields[searchFrom0].Tag()) {
		t.Fatalf("Tab: from %q, focused %v", got, d.focusedOn(s.fields[searchFrom0].Tag()))
	}

	abs := filepath.Join(root, "s")
	d.enterField(searchFrom0, abs)
	want := filepath.Join(root, "sub") + `\`
	d.waitFor("absolute suggestion", func() bool {
		d.frame()
		return slices.Equal(fromSuggested(s), []string{want})
	})
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if !s.open || len(fromSuggested(s)) != 0 {
		t.Fatalf("Esc: open %v, list %v", s.open, fromSuggested(s))
	}

	d.enterField(searchFrom0, "s")
	// Not the list of the emptied field, which may come late.
	d.waitFor("list again", func() bool { d.frame(); l := fromSuggested(s); return len(l) > 0 && l[0] == `sub\` })
	d.key(key.NameDownArrow, 0)
	d.key(key.NameReturn, 0) // takes sub\ and searches
	d.waitFor("results tab", func() bool { d.frame(); return u.lister() != first && !u.lister().Loading })
	d.settleFocus()
	l := u.lister()
	if got := hitNames(l); !slices.Equal(got, []string{"b.txt", "c.go"}) {
		t.Fatalf("hits %v", got)
	}

	// A command sets From (the focus is in the list): no list, no folder
	// listed for one.
	ns := d.searchPanelOf()
	var listed atomic.Int32
	list := listSuggestions
	listSuggestions = func(ctx context.Context, fs vfs.Provider, dir string, vis app.Visibility, exts []string) ([]app.Folder, error) {
		listed.Add(1)
		return list(ctx, fs, dir, vis, exts)
	}
	t.Cleanup(func() { listSuggestions = list })
	if err := d.runOn("Search *.go FROM=" + root + " HERE"); err != nil {
		t.Fatal(err)
	}
	d.waitFor("command", func() bool {
		d.frame()
		return !l.Loading && ns.fields[searchFrom0].Text() == root && ns.fields[searchCrit0].Text() == "*.go"
	})
	d.settle()
	if got := fromSuggested(ns); len(got) != 0 || listed.Load() != 0 {
		t.Fatalf("after the command: list %v, %d folders listed", got, listed.Load())
	}
}

// A list that comes after From was left is dropped.
func TestSearchPanelFromSuggestLate(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	gate := make(chan struct{})
	var asked, answered atomic.Int32
	list := listSuggestions
	listSuggestions = func(ctx context.Context, fs vfs.Provider, dir string, vis app.Visibility, exts []string) ([]app.Folder, error) {
		asked.Add(1)
		<-gate
		defer answered.Add(1)
		return list(ctx, fs, dir, vis, exts)
	}
	t.Cleanup(func() { listSuggestions = list })
	s := d.openSearchPanel()
	d.enterField(searchFrom0, "s")
	d.waitFor("asked", func() bool { d.frame(); return asked.Load() > 0 })
	d.key(key.NameTab, 0) // no list yet: on to Containing
	d.settleFocus()
	close(gate)
	d.waitFor("answered", func() bool { d.frame(); return answered.Load() == asked.Load() })
	d.settle()
	if got := fromSuggested(s); len(got) != 0 {
		t.Fatalf("late list %v", got)
	}
}

// searchCase returns a window position on Match case of the panel of the
// current tab of the active pane.
func (d *uiDriver) searchCase() f32.Point {
	i := d.u.ws.Active
	p := d.u.pane(i)
	off := d.u.paneOrigin[i].Add(image.Pt(0, p.pv.advTop))
	return widget.Center(p.tv.search.caseRect.Add(off))
}

// Containing searches the text in the files, Match case (grey while
// Containing is empty) tells the case apart; both go into the results tab,
// follow a search by command and are emptied by Clear.
func TestSearchPanelContains(t *testing.T) {
	root := contentRoot(t)
	d := searchDriver(t, root)
	u := d.u
	first := u.lister()
	s := d.openSearchPanel()
	d.click(d.searchCase())
	d.settleFocus()
	if s.matchCase.Checked {
		t.Fatal("grey Match case switched by a click")
	}
	d.key(key.NameSpace, 0)
	d.settle()
	if s.matchCase.Checked {
		t.Fatal("grey Match case switched by Space")
	}
	d.enterField(searchContains0, "Needle")
	d.click(d.searchCase())
	d.settle()
	if !s.matchCase.Checked || !d.focusedOn(s.matchCase.Tag()) {
		t.Fatalf("click: checked %v focused %v", s.matchCase.Checked, d.focusedOn(s.matchCase.Tag()))
	}
	d.key(key.NameReturn, 0) // searches from the box
	d.waitFor("results tab", func() bool { d.frame(); return u.lister() != first && !u.lister().Loading })
	d.settleFocus()
	l := u.lister()
	if got := hitNames(l); !slices.Equal(got, []string{"a.txt"}) {
		t.Fatalf("case hits %v", got)
	}
	if q, err := app.ParseSearchPath(l.Path); err != nil || q.Contains != "Needle" || !q.Case {
		t.Fatalf("path %q %v", l.Path, err)
	}
	ns := d.searchPanelOf()
	if !ns.open || ns.fields[searchContains0].Text() != "Needle" || !ns.matchCase.Checked {
		t.Fatalf("new panel: open %v text %q case %v", ns.open, ns.fields[searchContains0].Text(), ns.matchCase.Checked)
	}

	// Without Match case: Space switches it.
	d.click(d.searchCase())
	d.settleFocus()
	d.key(key.NameSpace, 0)
	d.settle()
	if !ns.matchCase.Checked {
		t.Fatal("click and Space: Match case off")
	}
	d.key(key.NameSpace, 0)
	d.settle()
	d.click(d.searchField(searchContains0))
	d.settleFocus()
	d.key(key.NameReturn, 0)
	d.waitFor("no case", func() bool {
		d.frame()
		return !l.Loading && slices.Equal(hitNames(l), []string{"Big.txt", "a.txt", "c.go"})
	})
	if q, _ := app.ParseSearchPath(l.Path); q.Case {
		t.Fatalf("path %q", l.Path)
	}

	// A search by command shows in the fields.
	if err := d.runOn("Search CONTAINS=nothing CASE HERE"); err != nil {
		t.Fatal(err)
	}
	d.waitFor("command", func() bool { d.frame(); return !l.Loading && ns.fields[searchContains0].Text() == "nothing" })
	if !ns.matchCase.Checked {
		t.Fatal("command: Match case off")
	}

	d.click(d.searchField(searchFrom0))
	d.settleFocus()
	d.tabTo(&ns.clear.Clickable)
	d.key(key.NameSpace, 0)
	d.settle()
	if ns.fields[searchContains0].Text() != "" || ns.matchCase.Checked {
		t.Fatalf("clear: text %q case %v", ns.fields[searchContains0].Text(), ns.matchCase.Checked)
	}
}

// Tab and Shift+Tab go round From, Containing, Match case (unless it is
// grey), the criteria, Show, Search, Clear and ×.
func TestSearchPanelFocus(t *testing.T) {
	d := searchDriver(t, searchRoot(t))
	s := d.openSearchPanel()
	// Grey: Containing and Name are next to each other.
	d.key(key.NameTab, key.ModShift)
	d.settleFocus()
	if !d.focusedOn(s.fields[searchContains0].Tag()) {
		t.Fatal("grey Match case is a stop")
	}
	d.key(key.NameTab, 0)
	d.settleFocus()
	if !d.focusedOn(s.fields[searchCrit0].Tag()) {
		t.Fatal("grey Match case is a stop")
	}
	d.enterField(searchContains0, "x")
	d.click(d.searchField(searchCrit0))
	d.settleFocus()
	stops := []any{s.fields[searchFrom0].Tag(), s.fields[searchContains0].Tag(), s.matchCase.Tag()}
	for j := searchCrit0; j < searchFieldCount; j++ {
		stops = append(stops, s.fields[j].Tag())
	}
	stops = append(stops, s.show.Tag(), &s.run.Clickable, &s.clear.Clickable, &s.close.Clickable)
	for k := 4; k <= len(stops)+3; k++ { // from Name
		d.key(key.NameTab, 0)
		d.settleFocus()
		if want := stops[k%len(stops)]; !d.focusedOn(want) {
			t.Fatalf("Tab %d: stop %d not focused", k, k%len(stops))
		}
	}
	for _, want := range []any{s.matchCase.Tag(), s.fields[searchContains0].Tag(), s.fields[searchFrom0].Tag(), &s.close.Clickable, &s.clear.Clickable, &s.run.Clickable, s.show.Tag(), s.fields[searchFieldCount-1].Tag()} {
		d.key(key.NameTab, key.ModShift)
		d.settleFocus()
		if !d.focusedOn(want) {
			t.Fatalf("Shift+Tab: %T not focused", want)
		}
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if s.open {
		t.Fatal("Esc: panel open")
	}
}

// From and Containing span the panel, Match case at the right of
// Containing; the criteria stand in two columns. In a narrow pane they
// stand in one, Match case below Containing. The panel belongs to its tab.
func TestSearchPanelLayout(t *testing.T) {
	d := searchDriver(t, searchRoot(t))
	d.runLine("Set DUAL=off")
	d.settle()
	s := d.openSearchPanel()
	const from, cont, name, next = searchFrom0, searchContains0, searchCrit0, searchCrit0 + 1
	r, c := s.rects, s.caseRect
	if r[from].Dx() <= r[name].Dx() || r[next].Min.Y != r[name].Min.Y || r[next].Min.X <= r[name].Min.X ||
		r[cont].Min.Y < r[from].Max.Y || r[name].Min.Y < r[cont].Max.Y {
		t.Fatalf("wide: %v %v %v %v", r[from], r[cont], r[name], r[next])
	}
	if c.Empty() || c.Min.X < r[cont].Max.X || c.Min.Y < r[cont].Min.Y || c.Max.Y > r[cont].Max.Y {
		t.Fatalf("wide: case %v, containing %v", c, r[cont])
	}
	d.runLine("Set DUAL=on")
	d.settle()
	r, c = s.rects, s.caseRect
	if r[next].Min.X != r[name].Min.X || r[next].Min.Y <= r[name].Min.Y {
		t.Fatalf("narrow: %v %v", r[name], r[next])
	}
	if c.Empty() || c.Min.Y < r[cont].Max.Y || r[name].Min.Y < c.Max.Y || c.Max.X > r[cont].Max.X {
		t.Fatalf("narrow: case %v, containing %v, name %v", c, r[cont], r[name])
	}
	if err := d.runOn("Tab NEW"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if d.searchPanelOf().open {
		t.Fatal("new tab shows the panel")
	}
	if err := d.runOn("Tab PREV"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if !s.open {
		t.Fatal("panel of the first tab closed")
	}
}

// searchMenuItem returns the item "Search…" of the menu b and runs it.
func searchMenuItem(t *testing.T, b *menuBuilder) widget.MenuItem {
	t.Helper()
	for _, it := range b.items {
		if it.Label == "Search…" {
			b.acts[it.ID](layout.Context{})
			return it
		}
	}
	t.Fatalf("no Search… in %v", builderLabels(b))
	return widget.MenuItem{}
}

// builderLabels returns the labels of the items of b.
func builderLabels(b *menuBuilder) []string {
	var ls []string
	for _, it := range b.items {
		ls = append(ls, it.Label)
	}
	return ls
}

// "Search…" in the folder and tab menu opens the panel, also at This PC
// (like Ctrl+F); the default toolbar has the button "Search".
func TestSearchPanelEntries(t *testing.T) {
	d := toolbarDriver(t, "", "a.txt")
	s := d.searchPanelOf()
	var b menuBuilder
	d.u.folderMenu(&b, d.u.pane(0))
	if it := searchMenuItem(t, &b); it.Disabled {
		t.Fatal("folder menu: Search… greyed")
	}
	d.settleFocus()
	if !s.open || !d.focusedOn(s.fields[searchCrit0].Tag()) {
		t.Fatalf("folder menu: open %v, name focused %v", s.open, d.focusedOn(s.fields[searchCrit0].Tag()))
	}
	d.runOn("Search PANEL CLOSE")
	d.settleFocus()
	b = menuBuilder{}
	d.u.tabSettings(&b, cmdTarget{p: d.u.pane(0)})
	searchMenuItem(t, &b)
	d.settleFocus()
	if !s.open {
		t.Fatal("tab menu: no panel")
	}
	d.runOn("Search PANEL CLOSE")
	d.settleFocus()

	// At This PC: only for the menu, no listing of the drives.
	l := d.u.lister()
	path := l.Path
	l.Path = app.ThisPC
	b = menuBuilder{}
	d.u.folderMenu(&b, d.u.pane(0))
	l.Path = path
	if it := searchMenuItem(t, &b); it.Disabled {
		t.Fatal("This PC: Search… greyed")
	}
	d.runOn("Search PANEL CLOSE")
	d.settleFocus()

	// The button of the default toolbars.
	const button = "Search this folder and below"
	j, k := d.toolAt(button)
	bt := defaultToolbars()[j].Buttons[k]
	if bt.Icon != "tabler:search" || !uiicons.HasNamed("search") || !slices.Equal(bt.Command, cmdLines{"Search PANEL"}) {
		t.Fatalf("button %+v, icon built in %v", bt, uiicons.HasNamed("search"))
	}
	if d.greyed(button) {
		t.Fatal("Search greyed")
	}
	d.click(d.toolPoint(button))
	d.settleFocus()
	if !s.open || !d.focusedOn(s.fields[searchCrit0].Tag()) {
		t.Fatalf("button: open %v, name focused %v", s.open, d.focusedOn(s.fields[searchCrit0].Tag()))
	}
}

// TestSearchPanelListEsc: with the focus in the list, Esc closes the panel
// "Search" once nothing else is to cancel (jump, search, quick filter,
// sizes), before it clears the selection (F9j).
func TestSearchPanelListEsc(t *testing.T) {
	d := searchDriver(t, searchRoot(t))
	s := d.openSearchPanel()
	d.u.focusList = true
	d.settleFocus()
	l := d.u.lister()
	l.SelectAll()
	n := len(l.SelectedNames())
	if n == 0 || !d.tv().listFocused {
		t.Fatalf("selected %d, list focused %v", n, d.tv().listFocused)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if s.open || len(l.SelectedNames()) != n || !d.tv().listFocused {
		t.Fatalf("Esc: open %v, selected %d of %d, list focused %v", s.open, len(l.SelectedNames()), n, d.tv().listFocused)
	}
	d.key(key.NameEscape, 0)
	d.settle()
	if len(l.SelectedNames()) != 0 {
		t.Fatalf("2nd Esc: selected %v", l.SelectedNames())
	}

	// A quick filter goes first, then the panel.
	d.openSearchPanel()
	d.u.focusList = true
	d.settleFocus()
	d.typeText("a")
	if l.Filter != "a" {
		t.Fatalf("quick filter %q", l.Filter)
	}
	d.u.focusList = true // the list itself, not the field of the filter
	d.settleFocus()
	if !d.tv().listFocused || l.Filter != "a" {
		t.Fatalf("list focused %v, filter %q", d.tv().listFocused, l.Filter)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if l.Filter != "" || !s.open {
		t.Fatalf("Esc: filter %q, open %v", l.Filter, s.open)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if s.open {
		t.Fatal("2nd Esc: still open")
	}
}
