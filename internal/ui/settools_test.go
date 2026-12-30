package ui

import (
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"
)

// toolToTable gives the table of the page Toolbars the focus from the list
// of pages: Tab to the filter, Tab to the table.
func (d *uiDriver) toolToTable() {
	d.t.Helper()
	d.key(key.NameTab, 0)
	d.settleFocus()
	d.key(key.NameTab, 0)
	d.settleFocus()
	if !d.u.toolPanel.focused {
		d.t.Fatal("Tab Tab: the table has no focus")
	}
}

// tabKey presses Tab, with Shift if back, and waits for the focus.
func (d *uiDriver) tabKey(back bool) {
	d.t.Helper()
	var m key.Modifiers
	if back {
		m = key.ModShift
	}
	d.key(key.NameTab, m)
	d.settleFocus()
}

// ctrlTab presses Ctrl+Tab, with Shift if back, and waits for the focus.
func (d *uiDriver) ctrlTab(back bool) {
	d.t.Helper()
	m := key.ModShortcut
	if back {
		m |= key.ModShift
	}
	d.key(key.NameTab, m)
	d.settleFocus()
}

// TestSettingsToolPage: Ctrl+Shift+B opens the panel "Settings" on the
// page Toolbars; Tab goes through the list of pages, the filter, the table
// and the list of commands while it is open; Ctrl+Tab steps through the
// pages from each of them; filter and cursor stay until the panel closes.
func TestSettingsToolPage(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u, sp, tp, c := d.u, &d.u.setPanel, &d.u.toolPanel, &d.u.toolCmds
	d.openToolPanel()
	if !sp.show || sp.pages.Value != setPageToolbars {
		t.Fatalf("Ctrl+Shift+B: settings %v, page %d", sp.show, sp.pages.Value)
	}
	if path := u.settingsTitlePath(); path != u.toolPanelPath() || !strings.Contains(path, "toolbars.json") {
		t.Fatalf("title %q, want %q", path, u.toolPanelPath())
	}

	// Tab and Shift+Tab without the list of commands.
	d.tabKey(false)
	if !sp.searchFocused {
		t.Fatal("Tab in the table: the search has no focus")
	}
	d.tabKey(false)
	if !sp.pages.Focused() {
		t.Fatal("Tab in the search: the pages have no focus")
	}
	d.tabKey(false)
	if !tp.filterOn {
		t.Fatal("Tab in the pages: the filter has no focus")
	}
	d.tabKey(false)
	if !tp.focused {
		t.Fatal("Tab in the filter: the table has no focus")
	}
	d.tabKey(true)
	if !tp.filterOn {
		t.Fatal("Shift+Tab in the table: the filter has no focus")
	}
	d.tabKey(true)
	if !sp.pages.Focused() {
		t.Fatal("Shift+Tab in the filter: the pages have no focus")
	}
	d.toolToTable()

	// With the list of commands: its filter and its list after the table.
	d.key("L", key.ModShortcut)
	d.settleFocus()
	if !c.show || !c.focused {
		t.Fatalf("Ctrl+L: list %v, focused %v", c.show, c.focused)
	}
	for _, want := range []string{"search", "pages", "filter", "table", "cmd filter", "cmd list"} {
		d.tabKey(false)
		got := map[string]bool{"search": sp.searchFocused, "pages": sp.pages.Focused(), "filter": tp.filterOn,
			"table": tp.focused, "cmd filter": c.filterOn, "cmd list": c.focused}
		if !got[want] {
			t.Fatalf("Tab: want %s, focus %v", want, got)
		}
	}
	d.tabKey(true)
	if !c.filterOn {
		t.Fatal("Shift+Tab in the list of commands: its filter has no focus")
	}
	d.tabKey(true)
	if !tp.focused {
		t.Fatal("Shift+Tab in the filter of commands: the table has no focus")
	}

	// Filter and cursor stay over Lister; the list of commands closes.
	d.typeText("o") // goes on in the filter
	d.settleFocus()
	d.key(key.NameDownArrow, 0)
	d.frame()
	filter, cursor, shown := tp.filter.Text(), tp.cursor, len(tp.shown)
	if filter != "o" || cursor == 0 || !tp.filterOn {
		t.Fatalf("filter %q, cursor %d, filter focused %v", filter, cursor, tp.filterOn)
	}
	for range 3 { // the table, the filter of commands, the list
		d.tabKey(false)
	}
	if !c.focused {
		t.Fatal("Tab Tab Tab: the list of commands has no focus")
	}
	d.ctrlTab(false)
	if sp.pages.Value != setPageContextMenu || tp.show || !u.ctxPanel.show || c.show || !sp.pages.Focused() {
		t.Fatalf("Ctrl+Tab in the list of commands: page %d, toolbars %v, list %v", sp.pages.Value, tp.show, c.show)
	}
	if path := u.settingsTitlePath(); !strings.Contains(path, contextMenuFile) {
		t.Fatalf("title on Context menu %q", path)
	}
	d.ctrlTab(true)
	if sp.pages.Value != setPageToolbars || !tp.show || c.show {
		t.Fatalf("Ctrl+Shift+Tab: page %d, toolbars %v, list %v", sp.pages.Value, tp.show, c.show)
	}
	if tp.filter.Text() != filter || tp.cursor != cursor || len(tp.shown) != shown {
		t.Fatalf("back: filter %q, cursor %d, %d rows (were %q, %d, %d)", tp.filter.Text(), tp.cursor, len(tp.shown), filter, cursor, shown)
	}

	// Ctrl+Tab in the table and in the filter.
	d.toolToTable()
	d.ctrlTab(false)
	if sp.pages.Value != setPageContextMenu || tp.show {
		t.Fatalf("Ctrl+Tab in the table: page %d", sp.pages.Value)
	}
	d.runLine("Settings PAGE=toolbars")
	if sp.pages.Value != setPageToolbars || !tp.show || tp.filter.Text() != filter {
		t.Fatalf("Settings PAGE=toolbars: page %d, filter %q", sp.pages.Value, tp.filter.Text())
	}
	d.tabKey(false)
	if !tp.filterOn {
		t.Fatal("Tab in the pages: the filter has no focus")
	}
	d.ctrlTab(true)
	if sp.pages.Value != setPageMouse || tp.show || !u.keyPanel.show {
		t.Fatalf("Ctrl+Shift+Tab in the filter: page %d, toolbars %v", sp.pages.Value, tp.show)
	}

	// Ctrl+Shift+B, Ctrl+K and Ctrl+, stay in the panel.
	d.key("B", key.ModShortcut|key.ModShift)
	d.settleFocus()
	if !sp.show || sp.pages.Value != setPageToolbars || !tp.focused {
		t.Fatalf("Ctrl+Shift+B: settings %v, page %d, focused %v", sp.show, sp.pages.Value, tp.focused)
	}
	d.key("K", key.ModShortcut)
	d.settleFocus()
	if !sp.show || sp.pages.Value != setPageMouse || tp.show || !u.keyPanel.focused { // the key page shown last
		t.Fatalf("Ctrl+K: settings %v, page %d, toolbars %v", sp.show, sp.pages.Value, tp.show)
	}
	d.key("B", key.ModShortcut|key.ModShift)
	d.settleFocus()
	d.key(",", key.ModShortcut)
	d.settleFocus()
	if !sp.show || sp.pages.Value != setPageToolbars || !tp.show || !sp.pages.Focused() {
		t.Fatalf("Ctrl+,: settings %v, page %d, pages focused %v", sp.show, sp.pages.Value, sp.pages.Focused())
	}

	// Esc: the filter first, then the panel; Toolbars CLOSE.
	d.toolToTable()
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if !sp.show || tp.filter.Text() != "" {
		t.Fatalf("Esc: settings %v, filter %q", sp.show, tp.filter.Text())
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if sp.show || tp.show || !d.tv().listFocused {
		t.Fatalf("Esc Esc: settings %v, toolbars %v, list focused %v", sp.show, tp.show, d.tv().listFocused)
	}
	d.openToolPanel()
	d.runLine("Toolbars CLOSE")
	if sp.show || tp.show || !d.tv().listFocused {
		t.Fatalf("Toolbars CLOSE: settings %v, toolbars %v", sp.show, tp.show)
	}
}

// TestSettingsToolPageLeave: leaving the page Toolbars takes the field
// being edited first; a draft that is not good keeps the page with the
// reason at its field. The icon panel closes with the page.
func TestSettingsToolPageLeave(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u, sp, tp := d.u, &d.u.setPanel, &d.u.toolPanel
	d.openToolPanel()
	toPage := func(page int) {
		t.Helper()
		d.click(d.pageButton(page - setPageKeyboard))
		d.settleFocus()
	}

	// A good field is taken and saved on a click on Tree.
	d.toolCursorTo("Copy")
	d.toolEdit()
	d.setText("Kopie")
	toPage(setPageTree)
	if sp.pages.Value != setPageTree || tp.show || tp.edit.on {
		t.Fatalf("click on Tree: page %d, toolbars %v, editing %v", sp.pages.Value, tp.show, tp.edit.on)
	}
	if _, ok := barButton(u, "Kopie"); !ok {
		t.Fatal("the toolbar does not show the new text")
	}
	if bs := savedText(t, u, 0); !slices.ContainsFunc(bs, func(s string) bool { return strings.Contains(s, `"Kopie"`) }) {
		t.Fatalf("saved %q", bs)
	}

	// A draft without a command keeps the page.
	toPage(setPageToolbars)
	if sp.pages.Value != setPageToolbars || !tp.show {
		t.Fatalf("click on Toolbars: page %d", sp.pages.Value)
	}
	d.toolToTable()
	d.toolCursorTo("Kopie")
	d.toolNew("Button")
	d.setText("X")
	d.ctrlTab(false)
	reason := slices.ContainsFunc(tp.edit.fields, func(f *toolField) bool { return errStr(f.err) != "" })
	if sp.pages.Value != setPageToolbars || !tp.show || !tp.edit.on || !reason {
		t.Fatalf("Ctrl+Tab on a bad draft: page %d, editing %v, reason %v", sp.pages.Value, tp.edit.on, reason)
	}
	toPage(setPageLister)
	if sp.pages.Value != setPageToolbars || !tp.edit.on {
		t.Fatalf("click on Lister on a bad draft: page %d, editing %v", sp.pages.Value, tp.edit.on)
	}
	d.key(key.NameEscape, 0) // drops the draft
	d.settleFocus()

	// Ctrl+Tab in a field takes it, then goes on.
	d.toolCursorTo("Kopie")
	d.toolEdit()
	d.setText("K2")
	d.ctrlTab(false)
	if sp.pages.Value != setPageContextMenu || tp.show {
		t.Fatalf("Ctrl+Tab in a field: page %d, toolbars %v", sp.pages.Value, tp.show)
	}
	if _, ok := barButton(u, "K2"); !ok {
		t.Fatal("the field was not taken")
	}

	// The icon panel closes with the page.
	d.ctrlTab(true)
	d.toolToTable()
	d.toolIconField("K2")
	d.key(key.NameSpace, key.ModShortcut)
	d.settleFocus()
	if !u.iconPanel.show {
		t.Fatal("Ctrl+Space: no icon panel")
	}
	toPage(setPageTree)
	if sp.pages.Value != setPageTree || u.iconPanel.show || tp.show {
		t.Fatalf("click on Tree: page %d, icon panel %v", sp.pages.Value, u.iconPanel.show)
	}
}
