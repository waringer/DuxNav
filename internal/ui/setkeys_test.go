package ui

import (
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// runLine runs a command line as the bar of the active pane would.
func (d *uiDriver) runLine(line string) {
	d.t.Helper()
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: d.router.Source()}
	if err := d.u.runCommandOn(gtx, cmdTarget{p: d.u.pane(d.u.ws.Active)}, line, nil); err != nil {
		d.t.Fatalf("%s: %v", line, err)
	}
	d.settleFocus()
}

// TestSettingsKeyPages: Keyboard and Mouse are pages of the panel
// "Settings": Ctrl+K opens it there, Tab goes pages → filter → table,
// Ctrl+Tab steps through all pages from any stop, each key page keeps its
// filter and cursor, Esc clears the filter and then closes the panel.
func TestSettingsKeyPages(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u, sp, kp := d.u, &d.u.setPanel, &d.u.keyPanel
	d.openPanel()
	if !sp.show || sp.pages.Value != setPageKeyboard || kp.page != pageKeys {
		t.Fatalf("Ctrl+K: settings %v, page %d, key page %d", sp.show, sp.pages.Value, kp.page)
	}
	if path := u.settingsTitlePath(); !strings.Contains(path, keymapFile) {
		t.Fatalf("title %q", path)
	}

	// Tab: table → search → pages → filter → table; Shift+Tab back.
	stops := func(want ...int) {
		t.Helper()
		for _, w := range want {
			back := w < 0
			if back {
				w = -w
			}
			var m key.Modifiers
			if back {
				m = key.ModShift
			}
			d.key(key.NameTab, m)
			d.settleFocus()
			if got := u.settingsFocusedStop(); got != w-1 {
				t.Fatalf("Tab (back %v): stop %d, want %d", back, got, w-1)
			}
		}
	}
	stops(4, 1, 2, 3, -2, -1, -4, -3) // stop+1, negative for Shift+Tab

	// Typing in the table filters; Ctrl+Tab from the table goes to Mouse.
	d.typeText("f8")
	d.settleFocus()
	keysShown := len(kp.shown)
	d.key(key.NameTab, key.ModShortcut)
	d.settleFocus()
	if sp.pages.Value != setPageMouse || kp.page != pageMouse || !sp.pages.Focused() {
		t.Fatalf("Ctrl+Tab in the table: page %d, key page %d, pages focused %v", sp.pages.Value, kp.page, sp.pages.Focused())
	}
	d.toTable()
	d.key(key.NameDownArrow, 0)
	d.key(key.NameDownArrow, 0)
	d.frame()
	// Ctrl+Tab in the filter: on to Toolbars, the key page goes; then Lister.
	d.key(key.NameTab, key.ModShift)
	d.settleFocus()
	if !kp.filterOn {
		t.Fatal("Shift+Tab: the filter has no focus")
	}
	d.key(key.NameTab, key.ModShortcut)
	d.settleFocus()
	if sp.pages.Value != setPageToolbars || kp.show || !u.toolPanel.show {
		t.Fatalf("Ctrl+Tab in the filter: page %d, key page shown %v", sp.pages.Value, kp.show)
	}
	d.key(key.NameTab, key.ModShortcut)
	d.settleFocus()
	if sp.pages.Value != setPageContextMenu || u.toolPanel.show || !u.ctxPanel.show {
		t.Fatalf("Ctrl+Tab: page %d, context menu shown %v", sp.pages.Value, u.ctxPanel.show)
	}
	d.key(key.NameTab, key.ModShortcut)
	d.settleFocus()
	if sp.pages.Value != setPageFavorites || !u.favPanel.show {
		t.Fatalf("Ctrl+Tab: page %d, favorites shown %v", sp.pages.Value, u.favPanel.show)
	}
	d.key(key.NameTab, key.ModShortcut)
	d.settleFocus()
	if sp.pages.Value != setPageLister || kp.show || !sp.show {
		t.Fatalf("Ctrl+Tab in the filter: page %d, key page shown %v", sp.pages.Value, kp.show)
	}
	if path := u.settingsTitlePath(); strings.Contains(path, keymapFile) {
		t.Fatalf("title on Lister %q", path)
	}

	// The commands: each page keeps its filter and cursor.
	d.runLine("Keymap PAGE=mouse")
	if sp.pages.Value != setPageMouse || kp.page != pageMouse || kp.cursor != 2 || kp.filter.Text() != "" || !kp.focused {
		t.Fatalf("Keymap PAGE=mouse: page %d, cursor %d, filter %q, focused %v", sp.pages.Value, kp.cursor, kp.filter.Text(), kp.focused)
	}
	d.runLine("Settings PAGE=keyboard")
	if sp.pages.Value != setPageKeyboard || kp.page != pageKeys || kp.filter.Text() != "f8" || len(kp.shown) != keysShown {
		t.Fatalf("Settings PAGE=keyboard: page %d, filter %q, %d rows (were %d)", sp.pages.Value, kp.filter.Text(), len(kp.shown), keysShown)
	}

	// Esc in the table: the filter first, then the panel.
	d.toTable()
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if !sp.show || kp.filter.Text() != "" {
		t.Fatalf("Esc: settings %v, filter %q", sp.show, kp.filter.Text())
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if sp.show || kp.show || !d.tv().listFocused {
		t.Fatalf("Esc Esc: settings %v, keys %v, list focused %v", sp.show, kp.show, d.tv().listFocused)
	}

	// Keymap CLOSE closes the panel on a key page.
	d.openPanel()
	d.runLine("Keymap CLOSE")
	if sp.show || kp.show || !d.tv().listFocused {
		t.Fatalf("Keymap CLOSE: settings %v, keys %v", sp.show, kp.show)
	}

	// Ctrl+Shift+B goes from a key page to the page Toolbars.
	d.openPanel()
	d.key("B", key.ModShortcut|key.ModShift)
	d.settleFocus()
	if !sp.show || sp.pages.Value != setPageToolbars || kp.show || !u.toolPanel.show || !u.toolPanel.focused {
		t.Fatalf("Ctrl+Shift+B: settings %v, keys %v, toolbars %v", sp.show, kp.show, u.toolPanel.show)
	}
}

// TestSettingsKeyPageLocked: while a key is recorded the list of pages is
// greyed and takes no clicks; a row with a bad command line keeps its page.
func TestSettingsKeyPageLocked(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u, sp, kp := d.u, &d.u.setPanel, &d.u.keyPanel
	d.openPanel()
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if kp.mode != keyCapture {
		t.Fatal("Enter does not record")
	}
	d.click(d.pageButton(setPageLister - setPageKeyboard))
	d.settleFocus()
	if sp.pages.Value != setPageKeyboard || kp.mode != keyCapture || !sp.pages.Off {
		t.Fatalf("click on Lister while recording: page %d, mode %v, off %v", sp.pages.Value, kp.mode, sp.pages.Off)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if kp.mode != keyView || !sp.show {
		t.Fatalf("Esc: mode %v, settings %v", kp.mode, sp.show)
	}

	// A bad command line: a click on Tree keeps the page and the row.
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.key("A", key.ModCtrl)
	d.typeText("Foo")
	d.click(d.pageButton(setPageTree - setPageKeyboard))
	d.settleFocus()
	if sp.pages.Value != setPageKeyboard || !kp.show || !kp.edit.on || kp.list.RenameError() == "" {
		t.Fatalf("click on Tree with a bad row: page %d, keys %v, editing %v, %q", sp.pages.Value, kp.show, kp.edit.on, kp.list.RenameError())
	}
	if lineOf(u.keys.list, key.NameF8, 0) != "Set TREE=toggle" {
		t.Fatal("the bad line was applied")
	}
}
