package ui

import (
	"image"
	"reflect"
	"slices"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

// menuStep opens a menu, chooses the items of path, one per level, and
// expects line in the log.
type menuStep struct {
	path []string
	line string
}

// runMenuSteps does steps on the row menu (Shift+F10) of the shown page.
func (d *uiDriver) runMenuSteps(logged func(string), steps []menuStep) {
	d.t.Helper()
	for _, s := range steps {
		d.settleFocus()
		d.key(key.NameF10, key.ModShift)
		if !d.u.menu.IsOpen() {
			d.t.Fatalf("no row menu for %q", s.path)
		}
		logged("Toolbars MENU")
		for li, label := range s.path {
			if d.menuItem(li, label).Disabled {
				d.t.Fatalf("%q is grey", s.path)
			}
			d.choose(li, label)
		}
		logged(s.line + " (menu)")
	}
}

// TestToolRowMenuRunsCommands: the row menu of the page "Toolbars" runs
// Toolbars, with the keys of the section "menus".
func TestToolRowMenuRunsCommands(t *testing.T) {
	d := toolPanelDriver(t, rowMenuToolbars)
	u := d.u
	d.openToolPanel()
	d.withMenusKeys(map[keyCombo]string{{"H", key.ModShortcut}: "Toolbars SHOW"})
	d.toolCursorTo("B")
	logged := logsCommands(t)

	d.key(key.NameF10, key.ModShift)
	for label, line := range map[string]string{
		"New": "Toolbars ADD", "Edit": "Toolbars EDIT", "Move up": "Toolbars UP", "Move down": "Toolbars DOWN",
		"Duplicate": "Toolbars DUPLICATE", "Remove": "Toolbars REMOVE", "Commands": "Toolbars COMMANDS", "Shown": "Toolbars SHOW",
	} {
		if got, want := d.menuItem(0, label).Shortcut, shortcutIn(u.keys.menus, line); got != want {
			t.Errorf("%s: key %q, want %q", label, got, want)
		}
	}
	if d.menuItem(0, "Edit").Shortcut == "" || d.menuItem(0, "Shown").Shortcut == "" {
		t.Error("no key for Edit or Shown")
	}
	if !d.menuItem(0, "Shown").Checked || d.menuItem(0, "Same row").Checked {
		t.Error("checks of B")
	}
	d.key(key.NameEscape, 0)
	logged("Toolbars MENU")

	d.runMenuSteps(logged, []menuStep{
		{[]string{"Shown"}, "Toolbars SHOW"},
		{[]string{"Shown"}, "Toolbars SHOW"},
		{[]string{"Same row"}, "Toolbars ROW=same"},
		{[]string{"Same row"}, "Toolbars ROW=new"},
		{[]string{"Position", "Bottom"}, "Toolbars POSITION=bottom"},
		{[]string{"Position", "Top"}, "Toolbars POSITION=top"},
		{[]string{"Align", "Right"}, "Toolbars ALIGN=right"},
		{[]string{"Align", "Left"}, "Toolbars ALIGN=left"},
		{[]string{"Move down"}, "Toolbars DOWN"},
		{[]string{"Move up"}, "Toolbars UP"},
	})
	if got := toolBarNames(u); !slices.Equal(got, []string{"A", "B", "H", "C", "D"}) {
		t.Fatalf("toolbars %q", got)
	}
	d.runMenuSteps(logged, []menuStep{
		{[]string{"New", "Default toolbar", "Files"}, "Toolbars RESTORE=files"},
	})
	if got := toolBarNames(u); !slices.Equal(got, []string{"A", "B", "Files", "H", "C", "D"}) {
		t.Fatalf("toolbars after Default toolbar %q", got)
	}
	d.runMenuSteps(logged, []menuStep{
		{[]string{"Shown"}, "Toolbars SHOW"},
		{[]string{"Reset to default"}, "Toolbars RESET"},
	})
	d.toolCursorTo("B")
	d.runMenuSteps(logged, []menuStep{
		{[]string{"Collapse"}, "Toolbars FOLD=collapse"},
		{[]string{"Expand"}, "Toolbars FOLD=expand"},
		{[]string{"Collapse all"}, "Toolbars FOLD=all"},
		{[]string{"Expand all"}, "Toolbars FOLD=none"},
	})
	d.toolCursorTo("Two")
	d.runMenuSteps(logged, []menuStep{
		{[]string{"Duplicate"}, "Toolbars DUPLICATE"},
		{[]string{"Remove"}, "Toolbars REMOVE"},
	})
	d.toolCursorTo("Two")
	d.runMenuSteps(logged, []menuStep{
		{[]string{"New", "Separator"}, "Toolbars NEW=separator"},
	})
	if n := len(u.toolbarsState.defs()[1].Buttons); n != 2 {
		t.Fatalf("%d buttons in B, want 2", n)
	}
	d.runMenuSteps(logged, []menuStep{{[]string{"Commands"}, "Toolbars COMMANDS"}})
	if !u.toolCmds.show {
		t.Fatal("command list not shown")
	}
	u.closeToolCmds()
	d.toolCursorTo("Two")
	d.settle()
	u.toolPanel.focusReq = true
	d.runMenuSteps(logged, []menuStep{{[]string{"Edit"}, "Toolbars EDIT"}})
	if !u.toolPanel.edit.on {
		t.Fatal("not editing")
	}
}

// TestToolFreeMenuRunsCommands: the menu of the free area runs Toolbars
// where the command does not depend on the cursor.
func TestToolFreeMenuRunsCommands(t *testing.T) {
	d := toolPanelDriver(t, rowMenuToolbars)
	u := d.u
	d.openToolPanel()
	logged := logsCommands(t)
	for _, s := range []menuStep{
		{[]string{"Collapse all"}, "Toolbars FOLD=all"},
		{[]string{"Expand all"}, "Toolbars FOLD=none"},
		{[]string{"Commands"}, "Toolbars COMMANDS"},
	} {
		u.toolFreeMenu(&u.toolPanel, image.Pt(300, 200))
		d.settle()
		d.choose(0, s.path[0])
		logged(s.line + " (menu)")
	}
	u.closeToolCmds()
	// At the end, wherever the cursor is.
	d.toolCursorTo("A")
	u.toolFreeMenu(&u.toolPanel, image.Pt(300, 200))
	d.settle()
	d.choose(0, "New")
	d.choose(1, "Default toolbar")
	d.choose(2, "Files")
	if got := toolBarNames(u); !slices.Equal(got, []string{"A", "B", "H", "C", "D", "Files"}) {
		t.Fatalf("toolbars %q", got)
	}
	logged = logsCommands(t)
	u.toolFreeMenu(&u.toolPanel, image.Pt(300, 200))
	d.settle()
	d.choose(0, "Reset all toolbars…")
	logged("Toolbars RESETALL (menu)")
	if !u.dlg.IsOpen() {
		t.Fatal("Reset all does not ask")
	}
}

// TestCtxRowMenuRunsCommands: the row menu of the page "Context menu" runs
// the same commands on its entries and leaves the toolbars alone.
func TestCtxRowMenuRunsCommands(t *testing.T) {
	d := ctxPageDriver(t, `{"version": 1, "entries": [
		{"text": "One", "command": "Go UP"}, {"text": "Two", "command": "Go BACK"}]}`)
	u, p := d.u, &d.u.ctxPanel
	bars := u.toolbarsState.defs()
	logged := logsCommands(t)
	labels := func() []string {
		var out []string
		for _, r := range p.rows {
			out = append(out, r.label())
		}
		return out
	}
	before := labels()
	d.ctxToTable("One")
	d.runMenuSteps(logged, []menuStep{{[]string{"Move down"}, "Toolbars DOWN"}})
	if slices.Equal(labels(), before) {
		t.Fatal("not moved")
	}
	d.runMenuSteps(logged, []menuStep{
		{[]string{"Move up"}, "Toolbars UP"},
		{[]string{"Duplicate"}, "Toolbars DUPLICATE"},
		{[]string{"Remove"}, "Toolbars REMOVE"},
	})
	if got := labels(); !slices.Equal(got, before) {
		t.Fatalf("entries %q, want %q", got, before)
	}
	d.runMenuSteps(logged, []menuStep{{[]string{"New", "Separator"}, "Toolbars NEW=separator"}})
	if len(labels()) != len(before)+1 {
		t.Fatalf("entries %q", labels())
	}
	if !reflect.DeepEqual(u.toolbarsState.defs(), bars) {
		t.Error("the toolbars changed")
	}
}

// TestKeyRowMenuRunsCommands: the row menu and the buttons of the page
// "Keyboard" run Keymap, with the keys of the section "keys".
func TestKeyRowMenuRunsCommands(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u, p := d.u, &d.u.keyPanel
	d.openPanel()
	logged := logsCommands(t)
	open := func() {
		t.Helper()
		u.keyContextMenu(image.Pt(300, 200))
		d.settle()
	}
	open()
	for act, label := range keyPanelButtons {
		it := d.menuItem(0, english(label))
		if want := shortcutIn(u.keys.keys, "Keymap "+keyPanelArgs[act]); it.Shortcut != want {
			t.Errorf("%s: key %q, want %q", label, it.Shortcut, want)
		}
		if it.Disabled == u.keyActionEnabled(act) {
			t.Errorf("%s: grey %v", label, it.Disabled)
		}
	}
	d.choose(0, english(keyPanelButtons[keyActRemove]))
	logged("Keymap REMOVE (menu)")
	if r, ok := p.cursorRow(); !ok || r.source != keySrcRemoved {
		t.Fatalf("row %+v not removed", r)
	}
	open()
	if !d.menuItem(0, english(keyPanelButtons[keyActRemove])).Disabled {
		t.Error("Remove of a removed key not grey")
	}
	d.choose(0, english(keyPanelButtons[keyActReset]))
	logged("Keymap RESET (menu)")
	if r, _ := p.cursorRow(); r.source == keySrcRemoved {
		t.Fatal("not reset")
	}
	p.btns[keyActRemove].Click()
	d.settle()
	logged("Keymap REMOVE (button)")
}

// TestToolbarMenuOpensPage: "Toolbars..." in the menu of a toolbar runs
// Toolbars.
func TestToolbarMenuOpensPage(t *testing.T) {
	d := toolPanelDriver(t, rowMenuToolbars)
	logged := logsCommands(t)
	d.press(d.barPoint(1, "Two", 0.5), pointer.ButtonSecondary)
	if got, want := d.menuItem(0, "Toolbars...").Shortcut, shortcutIn(d.u.keys.list, "Toolbars"); got != want || got == "" {
		t.Errorf("key %q, want %q", got, want)
	}
	d.choose(0, "Toolbars...")
	logged("Toolbars (menu)")
	if !d.u.toolPanel.show {
		t.Fatal("page not shown")
	}
}

// TestPageMenuQuestionFocus: a question that an item of the row menu asks
// has the keyboard: Esc and the buttons answer it, not the page. Then the
// table has the focus again.
func TestPageMenuQuestionFocus(t *testing.T) {
	for _, c := range []struct {
		item string
		want []string // the toolbars after the first button
	}{
		{"Remove", []string{"A", "H", "C", "D"}},
		{"Reset all toolbars…", []string{"Files", "View", "Tools"}},
	} {
		for _, how := range []string{"mouse", "keyboard"} {
			t.Run(c.item+" "+how, func(t *testing.T) {
				d := toolPanelDriver(t, rowMenuToolbars)
				u, p := d.u, &d.u.toolPanel
				d.openToolPanel()
				d.toolCursorTo("B")
				ask := func() {
					t.Helper()
					d.key(key.NameF10, key.ModShift)
					if how == "mouse" {
						d.choose(0, c.item)
					} else {
						d.menuPick(c.item)
					}
					d.settleFocus()
					if !u.dlg.IsOpen() {
						t.Fatal("no question")
					}
				}
				back := func(after string) {
					t.Helper()
					d.settleFocus()
					if u.dlg.IsOpen() || !p.show || p.edit.on || !p.focused {
						t.Fatalf("%s: question %v, page %v, editing %v, table focused %v", after, u.dlg.IsOpen(), p.show, p.edit.on, p.focused)
					}
				}
				before := toolBarNames(u)
				ask()
				d.key(key.NameEscape, 0)
				back("Esc")
				if got := toolBarNames(u); !slices.Equal(got, before) {
					t.Fatalf("toolbars after Esc %q", got)
				}
				ask()
				d.key(key.NameLeftArrow, 0)
				d.key(key.NameReturn, 0)
				back("Enter")
				if got := toolBarNames(u); !slices.Equal(got, c.want) {
					t.Fatalf("toolbars %q, want %q", got, c.want)
				}
			})
		}
	}
}
