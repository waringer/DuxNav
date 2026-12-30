package ui

import (
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
)

// TestKeymapMenusSection: the section "menus" binds the pages Toolbars and
// Context menu; its fixed keys, commands other than those of the panels
// and two entries of one key are reported and skipped. A key of "menus"
// may run something else in "keys".
func TestKeymapMenusSection(t *testing.T) {
	writeKeymap(t, `{"version": 1, "keys": {"Ctrl+D": "Keymap EDIT"}, "menus": {
		"Ctrl+D": "Toolbars DUPLICATE", "F2": null, "Down": "Toolbars UP", "Ctrl+G": "Go UP",
		"Ctrl+E": "Toolbars EDIT", "ctrl+e": "Toolbars ADD"}}`)
	km, _, ps := loadKeymap()
	msg := problemsText(ps)
	for _, want := range []string{
		`menus "Down": fixed in the page`,
		`menus "Ctrl+G": only Keymap, Toolbars and Settings commands in the pages Toolbars and Context menu`,
		`menus "Ctrl+E": the same key as "ctrl+e"`,
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("message lacks %q:\n%s", want, msg)
		}
	}
	ms := km.menus
	if lineOf(ms, "D", key.ModShortcut) != "Toolbars DUPLICATE" || lineOf(km.keys, "D", key.ModShortcut) != "Keymap EDIT" {
		t.Errorf("Ctrl+D: menus %q, keys %q", lineOf(ms, "D", key.ModShortcut), lineOf(km.keys, "D", key.ModShortcut))
	}
	if lineOf(ms, key.NameF2, 0) != "" || lineOf(ms, key.NameReturn, 0) != "Toolbars EDIT" || lineOf(ms, key.NameDeleteForward, 0) != "Toolbars REMOVE" {
		t.Errorf("menus: %v", ms)
	}
	if lineOf(ms, key.NameDownArrow, 0) != "" || lineOf(ms, "G", key.ModShortcut) != "" || lineOf(ms, "E", key.ModShortcut) != "" {
		t.Error("a skipped entry applies")
	}
	if lineOf(km.list, "D", key.ModShortcut) == "Toolbars DUPLICATE" {
		t.Error("menus binds the list")
	}
}

// TestKeyPanelMenusArea: the page Keyboard shows the keys of "menus" as the
// area Menus; M in the area cell moves a row there, which is saved in the
// section and changes nothing in the others.
func TestKeyPanelMenusArea(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	p := &u.keyPanel
	d.openPanel()
	rows := panelRows(u)
	for _, want := range [][2]string{{"F2", "Toolbars EDIT"}, {"Ins", "Toolbars ADD"}, {"Del", "Toolbars REMOVE"}, {"Alt+Up", "Toolbars UP"}, {"Ctrl+L", "Toolbars COMMANDS"}} {
		if !hasRow(rows, "Menus", want[0], want[1], keySrcDefault) {
			t.Errorf("no row Menus %s %s", want[0], want[1])
		}
	}
	d.cursorTo("Keys", "Ctrl+R", keySrcDefault)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.toArea()
	d.key("M", 0)
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if p.edit.on {
		t.Fatalf("still editing: %q", p.list.RenameError())
	}
	if lineOf(u.keys.menus, "R", key.ModShortcut) != "Keymap RESET" || lineOf(u.keys.keys, "R", key.ModShortcut) != "" {
		t.Fatalf("Ctrl+R: menus %q, keys %q", lineOf(u.keys.menus, "R", key.ModShortcut), lineOf(u.keys.keys, "R", key.ModShortcut))
	}
	if v, ok := savedSection(t, u, "menus")["Ctrl+R"]; !ok || v == nil || *v != "Keymap RESET" {
		t.Errorf("saved menus: %v %v", v, ok)
	}
	if !hasRow(panelRows(u), "Menus", "Ctrl+R", "Keymap RESET", keySrcFile) {
		t.Error("no row Menus Ctrl+R")
	}
}

// TestReloadKeymapMenus: a changed section "menus" takes effect and shows
// in the open page Keyboard.
func TestReloadKeymapMenus(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	d.openPanel()
	reloadKeymapFile(t, u, `{"version": 1, "menus": {"Ctrl+D": "Toolbars DUPLICATE", "F2": null}}`)
	if l := lineOf(u.keys.menus, "D", key.ModShortcut); l != "Toolbars DUPLICATE" || lineOf(u.keys.menus, key.NameF2, 0) != "" {
		t.Fatalf("Ctrl+D runs %q", l)
	}
	rows := panelRows(u)
	if !hasRow(rows, "Menus", "Ctrl+D", "Toolbars DUPLICATE", keySrcFile) || !hasRow(rows, "Menus", "F2", "Toolbars EDIT", keySrcRemoved) {
		t.Fatal("rows of Menus not reloaded")
	}
}

// TestToolbarsCommandCtxPage: the Toolbars actions work on the shown page
// Context menu; showing and placing a toolbar has nothing to do there;
// without a page none of them has.
func TestToolbarsCommandCtxPage(t *testing.T) {
	d := ctxPageDriver(t, ctxPageFile)
	u := d.u
	const orig = "Git[Log - Status] ? Half[A B] - Conv"
	d.ctxToTable("Conv")
	d.runLine("Toolbars DUPLICATE")
	if got := ctxState(u); got != orig+" Conv" {
		t.Fatalf("DUPLICATE: %s", got)
	}
	d.runLine("Toolbars REMOVE")
	if got := ctxState(u); got != orig {
		t.Fatalf("REMOVE: %s", got)
	}
	d.runLine("Toolbars UP")
	if got := ctxState(u); got != "Git[Log - Status] ? Half[A B] Conv -" {
		t.Fatalf("UP: %s", got)
	}
	x := cmdTarget{p: u.pane(u.ws.Active)}
	for _, l := range []string{"Toolbars SHOW", "Toolbars POSITION=bottom", "Toolbars ALIGN=right"} {
		if !u.commandDisabled(x, l) {
			t.Errorf("%s on Context menu", l)
		}
	}
	d.runLine("Toolbars ADD")
	if !d.menuHas("Item") {
		t.Fatalf("ADD opened no menu New (note %q)", errStr(u.ctxPanel.note))
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.runLine("Toolbars MENU")
	if !d.menuHas("Remove") {
		t.Fatal("MENU opened no row menu")
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.runLine("Toolbars EDIT")
	if !u.ctxPanel.edit.on {
		t.Fatalf("EDIT: not editing (note %q)", errStr(u.ctxPanel.note))
	}
	if !u.commandDisabled(x, "Toolbars EDIT") || !u.commandDisabled(x, "Toolbars ADD") {
		t.Error("EDIT or ADD while editing")
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()

	u.closeSettingsPanel(layout.Context{})
	d.settleFocus()
	for _, l := range []string{"Toolbars EDIT", "Toolbars ADD", "Toolbars REMOVE", "Toolbars MENU", "Toolbars COMMANDS", "Toolbars NEW=item"} {
		if !u.commandDisabled(x, l) {
			t.Errorf("%s without a page", l)
		}
	}
	if u.commandDisabled(x, "Toolbars") {
		t.Error("Toolbars off without a page")
	}
}

// TestToolbarsCommandEditAdd: Toolbars EDIT and ADD on the page Toolbars.
func TestToolbarsCommandEditAdd(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	d.openToolPanel()
	d.toolCursorTo("Copy")
	d.runLine("Toolbars ADD")
	if !d.menuHas("Button") {
		t.Fatalf("ADD opened no menu New (note %q)", errStr(u.toolPanel.note))
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.runLine("Toolbars EDIT")
	if !u.toolPanel.edit.on {
		t.Fatalf("EDIT: not editing (note %q)", errStr(u.toolPanel.note))
	}
}

// menuShortcut returns the key text of the item label of the open menu;
// false without that item.
func (d *uiDriver) menuShortcut(label string) (string, bool) {
	m := d.u.menu
	if !m.IsOpen() {
		return "", false
	}
	for _, it := range m.Menu(0).Items {
		if it.Label == label {
			return it.Shortcut, true
		}
	}
	return "", false
}

// withMenusKeys replaces the bindings of the section "menus" and draws a
// frame, so that the router knows the new keys: set binds a
// key anew, a key with "" loses its binding.
func (d *uiDriver) withMenusKeys(set map[keyCombo]string) {
	u := d.u
	var bs []binding
	for _, b := range u.keys.menus {
		if _, ok := set[keyCombo{b.name, b.mods}]; !ok {
			bs = append(bs, b)
		}
	}
	for c, line := range set {
		if line != "" {
			bs = append(bs, binding{c.name, c.mods, 0, line})
		}
	}
	u.keys.menus = bs
	d.frame()
}

// TestMenusKeysCtxPage: the page Context menu runs the keys of "menus", in
// the table and the moving keys from the filter too; a key with nothing to
// do says why in the status row; a key bound anew works, a removed one
// does nothing, and the row menu shows the keys as bound.
func TestMenusKeysCtxPage(t *testing.T) {
	d := ctxPageDriver(t, ctxPageFile)
	u, p := d.u, &d.u.ctxPanel
	const orig = "Git[Log - Status] ? Half[A B] - Conv"
	const up = "Git[Log - Status] ? Half[A B] Conv -"
	d.ctxToTable("Conv")
	d.tabKey(true)
	if !p.filterOn || errStr(p.note) != "" {
		t.Fatalf("filter focused %v, note %q", p.filterOn, errStr(p.note))
	}
	d.key(key.NameDownArrow, key.ModAlt) // the last row
	if got := ctxState(u); got != orig || errStr(p.note) == "" {
		t.Fatalf("Alt+Down on the last row: %s, note %q", got, errStr(p.note))
	}
	d.key(key.NameUpArrow, key.ModAlt)
	if got := ctxState(u); got != up || !p.filterOn {
		t.Fatalf("Alt+Up from the filter: %s, filter focused %v, note %q", got, p.filterOn, errStr(p.note))
	}
	d.key(key.NameDownArrow, key.ModAlt)
	if got := ctxState(u); got != orig {
		t.Fatalf("Alt+Down from the filter: %s", got)
	}
	d.key(key.NameF10, key.ModShift)
	if !d.menuHas("Remove") {
		t.Fatal("Shift+F10 from the filter: no row menu")
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()

	d.ctxToTable("Conv")
	d.key(key.NameUpArrow, key.ModAlt)
	if got := ctxState(u); got != up {
		t.Fatalf("Alt+Up: %s", got)
	}
	d.withMenusKeys(map[keyCombo]string{
		{"D", key.ModShortcut}:        "Toolbars DUPLICATE",
		{key.NameDeleteForward, 0}:    "",
		{key.NameF2, 0}:               "",
		{key.NameUpArrow, key.ModAlt}: "",
	})
	d.key("D", key.ModShortcut)
	const dup = "Git[Log - Status] ? Half[A B] Conv Conv -"
	if got := ctxState(u); got != dup {
		t.Fatalf("Ctrl+D: %s (note %q)", got, errStr(p.note))
	}
	d.key(key.NameDeleteForward, 0)
	d.key(key.NameUpArrow, key.ModAlt)
	if got := ctxState(u); got != dup {
		t.Fatalf("removed Del, Alt+Up: %s", got)
	}
	d.key(key.NameF10, key.ModShift)
	for label, want := range map[string]string{"Duplicate": "Ctrl+D", "Remove": "", "Move up": "", "Move down": "Alt+Down", "Edit": "Enter", "New": "Ins", "Commands": "Ctrl+L"} {
		if got, ok := d.menuShortcut(label); !ok || got != want {
			t.Errorf("row menu %s: %q %v, want %q", label, got, ok, want)
		}
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()

	u.keys.menus = nil // Ctrl+Tab without a binding
	d.ctrlTab(false)
	if sp := &u.setPanel; sp.pages.Value != setPageFavorites || p.show {
		t.Fatalf("Ctrl+Tab: page %d", sp.pages.Value)
	}
}

// TestMenusKeysToolbarsPage: the page Toolbars runs the keys of "menus":
// the defaults, a key bound anew, not a removed one and no list key.
func TestMenusKeysToolbarsPage(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u, p := d.u, &d.u.toolPanel
	d.openToolPanel()
	if k := shortcutIn(defaultMenusBindings, "Toolbars EDIT"); k != "F2" {
		t.Errorf("row menu Edit shows %q by default", k)
	}
	d.toolCursorTo("Copy")
	d.toolEdit()
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.edit.on || !p.focused {
		t.Fatalf("Esc: editing %v, table focused %v", p.edit.on, p.focused)
	}
	u.keys.list = append(u.keys.list, binding{"J", key.ModShortcut, 0, "Toolbars EDIT"})
	d.withMenusKeys(map[keyCombo]string{{"E", key.ModShortcut}: "Toolbars EDIT", {key.NameF2, 0}: ""})
	for _, k := range []keyCombo{{key.NameF2, 0}, {"J", key.ModShortcut}} {
		d.key(k.name, k.mods)
		if p.edit.on {
			t.Fatalf("%v edits", k)
		}
	}
	d.key("E", key.ModShortcut)
	if !p.edit.on {
		t.Fatalf("Ctrl+E: not editing (note %q)", errStr(p.note))
	}
}
