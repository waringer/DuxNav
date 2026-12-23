package ui

import (
	"slices"
	"strconv"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
)

// defIndex returns the index in settingDefs of the setting at path.
func defIndex(t *testing.T, path string) int {
	t.Helper()
	i := slices.IndexFunc(settingDefs, func(d settingDef) bool { return d.path == path })
	if i < 0 {
		t.Fatalf("no setting %s", path)
	}
	return i
}

// formPoint returns the window position of the first row of the stop tag
// in the form (scrolled to the top): title row and gap, the frame, then its
// place in the form, a little right of the form's padding.
func (d *uiDriver) formPoint(tag event.Tag) f32.Point {
	d.t.Helper()
	th, p := d.u.th, &d.u.setPanel
	r, ok := p.stopY[tag]
	if !ok {
		d.t.Fatal("the stop is not in the form")
	}
	pad, line := float32(th.Pad), float32(th.RowHeight)
	y := pad + float32(th.BarHeight) + 6 + 1 + float32(r[0]) + line/2
	x := pad + float32(p.split.BarPos()) + float32(p.split.Bar) + 1 + pad + line/2
	return f32.Pt(x, y)
}

// search puts the focus in the search with Ctrl+F and types text over it.
func (d *uiDriver) search(text string) {
	d.t.Helper()
	d.key("F", key.ModShortcut)
	d.settleFocus()
	if !d.u.setPanel.searchFocused {
		d.t.Fatal("Ctrl+F: the search has no focus")
	}
	d.typeText(text)
	d.settleFocus()
}

// TestSettingsSearch: Ctrl+F goes to the search above the pages; the form
// shows the settings that match, page by page, and they work there; Tab
// goes round them and the field; Esc ends the search, then closes; a page
// chosen ends it; typing in the pages goes on in the field; Settings
// SEARCH= opens the panel with a search.
func TestSettingsSearch(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`)
	u, p := d.u, &d.u.setPanel
	d.openSettings()
	hidden, follow := defIndex(t, "tree.showHidden"), defIndex(t, "tree.follow")

	d.search("hidden")
	if !p.searching() || !p.pages.None || p.pages.Value != setPageLister {
		t.Fatalf("hidden: searching %v, none %v, page %d", p.searching(), p.pages.None, p.pages.Value)
	}
	if items := p.formItems(); !slices.Contains(items, hidden) || slices.Contains(items, follow) ||
		slices.Contains(items, defIndex(t, "lister.typeAhead")) {
		t.Fatalf("hidden: items %v", items)
	}
	// A click on the hit switches it, at once and in the file.
	was := u.settings.Tree.ShowHidden
	d.click(d.formPoint(p.checks[hidden].Tag()))
	d.settleFocus()
	if u.settings.Tree.ShowHidden == was || !p.checks[hidden].Focused() {
		t.Fatalf("click on the hit: showHidden %v, focused %v", u.settings.Tree.ShowHidden, p.checks[hidden].Focused())
	}
	tree, _ := savedSettings(t, u, file)["tree"].(map[string]any)
	if tree["showHidden"] != !was {
		t.Fatalf("saved %v", tree)
	}

	// Esc on a hit ends the search: the page is back, the field has the
	// focus; Esc again closes the panel.
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.searching() || p.pages.None || p.search.Text() != "" || p.pages.Value != setPageLister || !p.searchFocused {
		t.Fatalf("Esc: searching %v, none %v, text %q, page %d, field focused %v",
			p.searching(), p.pages.None, p.search.Text(), p.pages.Value, p.searchFocused)
	}
	if items := p.formItems(); slices.Contains(items, hidden) {
		t.Fatalf("Esc: items %v", items)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.show {
		t.Fatal("Esc Esc: the panel is open")
	}

	// The options count: a language finds the sort order.
	d.openSettings()
	d.search("swed")
	if items := p.formItems(); !slices.Equal(items, []int{defIndex(t, "lister.sortLanguage")}) {
		t.Fatalf("swed: items %v", items)
	}
	// The name of a page finds all its settings, the groups too; the hits
	// stand under the name of their page.
	// The keys of the tree and its toolbar button are linked after them
	// (TestSettingsSearchLinks).
	d.search("tree")
	// lister.markBlanks names the tree in its help.
	want := []int{defIndex(t, "lister.markBlanks"), follow, hidden, defIndex(t, "tree.showSystem"), defIndex(t, "tree.recycleBin"), treeGroupsItem, userFoldersItem,
		linkItem(setPageKeyboard), linkItem(setPageMouse), linkItem(setPageToolbars)}
	if items := p.formItems(); !slices.Equal(items, want) || p.hits.count() != 7+p.hits.links[0]+p.hits.links[1]+p.hits.links[2] {
		t.Fatalf("tree: items %v, want %v, count %d", items, want, p.hits.count())
	}
	if _, ok := p.stopY[p.treeGroups.Tag()]; !ok {
		t.Fatal("tree: the groups are not drawn")
	}
	// Tab: search → pages → the hits → search; Shift+Tab back.
	stops := len(p.focusStops())
	if stops != 1+len(want)+1 {
		t.Fatalf("tree: %d stops", stops)
	}
	for _, w := range []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 0} {
		d.key(key.NameTab, 0)
		d.settleFocus()
		if got := p.focusedStop(); got != w {
			t.Fatalf("Tab: stop %d, want %d", got, w)
		}
	}
	d.key(key.NameTab, key.ModShift)
	d.settleFocus()
	if !p.searchFocused {
		t.Fatal("Shift+Tab in the pages: the field has no focus")
	}
	// ↓ in the field goes to the first hit.
	d.key(key.NameDownArrow, 0)
	d.settleFocus()
	if p.focusedStop() != 1 { // 0 is the page list
		t.Fatalf("↓ in the field: stop %d", p.focusedStop())
	}

	// No hits.
	d.search("zzzz")
	if items := p.formItems(); p.searching() && len(items) != 0 || p.hits.count() != 0 {
		t.Fatalf("zzzz: searching %v, items %v", p.searching(), items)
	}

	// A click on a page ends the search and shows it.
	d.search("tree")
	d.click(d.settingsPageButton(setPageTabs))
	d.settleFocus()
	if p.searching() || p.search.Text() != "" || p.pages.Value != setPageTabs || !p.pages.Focused() {
		t.Fatalf("click on Tabs: searching %v, text %q, page %d, pages focused %v",
			p.searching(), p.search.Text(), p.pages.Value, p.pages.Focused())
	}

	// Typing in the pages goes on in the field.
	d.typeText("wheel")
	d.settleFocus()
	if p.search.Text() != "wheel" || !p.searchFocused || !p.searching() {
		t.Fatalf("typing in the pages: text %q, field focused %v", p.search.Text(), p.searchFocused)
	}
	if items := p.formItems(); !slices.Equal(items, []int{defIndex(t, "tabs.wheelDown")}) {
		t.Fatalf("wheel: items %v", items)
	}
	// A click on the page shown before ends it too.
	d.click(d.settingsPageButton(setPageTabs))
	d.settleFocus()
	if p.searching() || p.pages.Value != setPageTabs || !p.pages.Focused() {
		t.Fatalf("click on Tabs again: searching %v, page %d", p.searching(), p.pages.Value)
	}
	// ↓ in the pages during a search ends it, as Ctrl+F in the pages.
	d.typeText("wheel")
	d.settleFocus()
	d.key(key.NameTab, 0)
	d.settleFocus()
	d.key(key.NameDownArrow, 0)
	d.settleFocus()
	if p.searching() || p.pages.Value != setPageTree {
		t.Fatalf("↓ in the pages: searching %v, page %d", p.searching(), p.pages.Value)
	}

	// Settings SEARCH= from a lister.
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.show {
		t.Fatal("Esc: the panel is open")
	}
	d.runLine("Settings SEARCH=hidden")
	d.settleFocus()
	if !p.show || !p.searching() || !p.searchFocused || !slices.Contains(p.formItems(), hidden) {
		t.Fatalf("Settings SEARCH=hidden: shown %v, searching %v, field focused %v, items %v",
			p.show, p.searching(), p.searchFocused, p.formItems())
	}
	if err := commands.Validate("Settings SEARCH=x PAGE=tree"); err == nil {
		t.Fatal("SEARCH with PAGE: no error")
	}
}

// settingsPageButton is the window position of page in the list of pages:
// below the title row and the search field.
func (d *uiDriver) settingsPageButton(page int) f32.Point {
	th := d.u.th
	pad, bar := float32(th.Pad), float32(th.BarHeight)
	return f32.Pt(pad+40, pad+2*(bar+6)+bar*(float32(page)+0.5))
}

// TestSettingsSearchLeave: a search from a key page leaves it as a change
// of page does and brings it back with its filter and cursor; a row that
// cannot be taken keeps the page and drops the search; while a key is
// recorded the field is grey.
func TestSettingsSearchLeave(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	sp, kp := &d.u.setPanel, &d.u.keyPanel
	d.openPanel()
	d.typeText("f")
	d.settleFocus()
	d.key(key.NameDownArrow, 0)
	d.key(key.NameDownArrow, 0)
	d.frame()
	filter, cur, shown := kp.filter.Text(), kp.cursor, len(kp.shown)
	if filter != "f" || cur != 2 {
		t.Fatalf("filter %q, cursor %d", filter, cur)
	}
	d.search("tree")
	if kp.show || !sp.searching() || sp.pages.Value != setPageKeyboard {
		t.Fatalf("search from Keyboard: keys %v, searching %v, page %d", kp.show, sp.searching(), sp.pages.Value)
	}
	if d.u.settingsTitlePath() == d.u.keymapState.path {
		t.Fatal("search: the title shows keymap.json")
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if !kp.show || kp.filter.Text() != filter || kp.cursor != cur || len(kp.shown) != shown || !sp.searchFocused {
		t.Fatalf("Esc: keys %v, filter %q, cursor %d, %d rows (were %d), field focused %v",
			kp.show, kp.filter.Text(), kp.cursor, len(kp.shown), shown, sp.searchFocused)
	}

	// A bad command line keeps the page and the row; the search is empty.
	d.key(key.NameTab, 0) // to the pages
	d.settleFocus()
	d.toTable()
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.key("A", key.ModCtrl)
	d.typeText("Foo")
	// Ctrl+F in the cell takes the row as a click elsewhere: it stays with
	// its reason, the field gets no focus.
	d.key("F", key.ModShortcut)
	d.settleFocus()
	if !kp.show || !kp.edit.on || kp.list.RenameError() == "" || sp.searchFocused {
		t.Fatalf("Ctrl+F with a bad row: keys %v, editing %v, %q, field focused %v",
			kp.show, kp.edit.on, kp.list.RenameError(), sp.searchFocused)
	}
	// Text in the field (as a click there would let one type) does not
	// leave the page either: it is dropped.
	sp.search.Set("tree")
	d.frame()
	if !kp.show || !kp.edit.on || kp.list.RenameError() == "" || sp.searching() || sp.search.Text() != "" {
		t.Fatalf("search with a bad row: keys %v, editing %v, %q, searching %v, text %q",
			kp.show, kp.edit.on, kp.list.RenameError(), sp.searching(), sp.search.Text())
	}
	d.key(key.NameEscape, 0) // drops the row
	d.settleFocus()

	// While a key is recorded, the field is grey like the pages.
	if !kp.focused || kp.edit.on {
		t.Fatalf("Esc in the row: table focused %v, editing %v", kp.focused, kp.edit.on)
	}
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if kp.mode != keyCapture || !sp.search.Off {
		t.Fatalf("recording: mode %v, field off %v", kp.mode, sp.search.Off)
	}
}

// TestSettingsSearchLinks: a search links to the key pages with the number
// of rows their filter shows; Enter or a click on a link opens the page
// with the search as its filter and the focus in the table; a page whose
// name alone matches opens as it was left.
func TestSettingsSearchLinks(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	sp, kp := &d.u.setPanel, &d.u.keyPanel
	d.openPanel()
	d.search("f8")
	n := sp.hits.links[pageKeys]
	if items := sp.formItems(); len(items) == 0 || items[0] != linkItem(setPageKeyboard) || n == 0 || sp.hits.count() < n {
		t.Fatalf("f8: items %v, %d keys, count %d", items, n, sp.hits.count())
	}
	if l := sp.hits.linkLabel(pageKeys); l != "Show "+strconv.Itoa(n)+" keys" && !(n == 1 && l == "Show 1 key") {
		t.Fatalf("f8: label %q", l)
	}
	// ↓ in the field goes to the link, Enter opens the page filtered.
	d.key(key.NameDownArrow, 0)
	d.settleFocus()
	if !sp.linkFocused[pageKeys] || sp.focusedStop() != 1 {
		t.Fatalf("↓: link focused %v, stop %d", sp.linkFocused[pageKeys], sp.focusedStop())
	}
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if sp.searching() || sp.search.Text() != "" || sp.pages.Value != setPageKeyboard || !kp.show ||
		kp.page != pageKeys || kp.filter.Text() != "f8" || len(kp.shown) != n || !kp.focused {
		t.Fatalf("Enter on the link: searching %v, text %q, page %d, keys %v, filter %q, %d rows (want %d), table focused %v",
			sp.searching(), sp.search.Text(), sp.pages.Value, kp.show, kp.filter.Text(), len(kp.shown), n, kp.focused)
	}

	// A click on the link to Mouse.
	d.search("middle")
	m := sp.hits.links[pageMouse]
	if m == 0 || !slices.Contains(sp.formItems(), linkItem(setPageMouse)) {
		t.Fatalf("middle: %d mouse actions, items %v", m, sp.formItems())
	}
	d.click(d.formPoint(&sp.links[pageMouse].Clickable))
	d.settleFocus()
	if sp.searching() || sp.pages.Value != setPageMouse || kp.page != pageMouse || kp.filter.Text() != "middle" ||
		len(kp.shown) != m || !kp.focused {
		t.Fatalf("click on the link: searching %v, page %d, filter %q, %d rows (want %d), table focused %v",
			sp.searching(), sp.pages.Value, kp.filter.Text(), len(kp.shown), m, kp.focused)
	}

	// The name alone: Open page, with the filter it was left with.
	d.search("mouse")
	if sp.hits.links[pageMouse] != 0 || !sp.hits.linkPage[pageMouse] || sp.hits.linkLabel(pageMouse) != "Open page" {
		t.Fatalf("mouse: %d rows, name %v, label %q", sp.hits.links[pageMouse], sp.hits.linkPage[pageMouse], sp.hits.linkLabel(pageMouse))
	}
	d.click(d.formPoint(&sp.links[pageMouse].Clickable))
	d.settleFocus()
	if sp.searching() || sp.pages.Value != setPageMouse || kp.filter.Text() != "middle" || !kp.focused {
		t.Fatalf("Open page: searching %v, page %d, filter %q, table focused %v",
			sp.searching(), sp.pages.Value, kp.filter.Text(), kp.focused)
	}
}

// TestSettingsSearchToolLink: the link to Toolbars counts the entries that
// match, not their parents, and opens the page filtered.
func TestSettingsSearchToolLink(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	sp, tp := &d.u.setPanel, &d.u.toolPanel
	d.openToolPanel()
	d.search("go up")
	const k = setPageToolbars - setPageKeyboard
	if n := sp.hits.links[k]; n != 4 { // Here, Split, Var, A
		t.Fatalf("go up: %d toolbar entries", n)
	}
	// Tab from the field: the pages, then the hits up to the link.
	for range len(sp.focusStops()) {
		if sp.linkFocused[k] {
			break
		}
		d.key(key.NameTab, 0)
		d.settleFocus()
	}
	if !sp.linkFocused[k] {
		t.Fatal("Tab: the link to Toolbars has no focus")
	}
	d.key(key.NameSpace, 0)
	d.settleFocus()
	hits := 0
	for _, i := range tp.shown {
		if toolRowMatches(tp.rows[i], "go up") {
			hits++
		}
	}
	if sp.searching() || sp.pages.Value != setPageToolbars || !tp.show || tp.filter.Text() != "go up" || hits != 4 || !tp.focused {
		t.Fatalf("Space on the link: searching %v, page %d, shown %v, filter %q, %d hits, table focused %v",
			sp.searching(), sp.pages.Value, tp.show, tp.filter.Text(), hits, tp.focused)
	}
}

// TestSettingsSearchToolPage: Ctrl+F works on the page Toolbars, in the
// table and in the list of commands; a search leaves the page and Esc
// brings it back with its filter.
func TestSettingsSearchToolPage(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	sp, tp, c := &d.u.setPanel, &d.u.toolPanel, &d.u.toolCmds
	d.openToolPanel()
	d.typeText("o") // goes on in the filter
	d.settleFocus()
	d.tabKey(false) // back to the table
	d.key("L", key.ModShortcut)
	d.settleFocus()
	if !c.show || !c.focused {
		t.Fatalf("Ctrl+L: list %v, focused %v", c.show, c.focused)
	}
	d.search("tree")
	if tp.show || c.show || !sp.searching() || sp.pages.Value != setPageToolbars {
		t.Fatalf("search from Toolbars: page %v, commands %v, searching %v", tp.show, c.show, sp.searching())
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if !tp.show || tp.filter.Text() != "o" || !sp.searchFocused {
		t.Fatalf("Esc: page %v, filter %q, field focused %v", tp.show, tp.filter.Text(), sp.searchFocused)
	}
	// From the table: search → pages → filter → table.
	d.tabKey(false)
	d.toolToTable()
	d.key("F", key.ModShortcut)
	d.settleFocus()
	if !sp.searchFocused {
		t.Fatal("Ctrl+F in the table: the field has no focus")
	}
}
