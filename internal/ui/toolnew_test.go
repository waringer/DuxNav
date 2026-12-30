package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/config"
)

// toolFile returns toolbars.json as it is on disk once saved.
func toolFile(t *testing.T, u *Window) string {
	t.Helper()
	u.toolbarsSaver.wait()
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, toolbarsFile))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// toolNew adds an entry at the cursor row with Ins and the item label of
// the menu "New".
func (d *uiDriver) toolNew(label string) {
	d.t.Helper()
	d.key(key.NameInsert, 0)
	d.frame()
	if !d.menuHas("Button") {
		d.t.Fatalf("Ins opened no menu New (note %q)", errStr(d.u.toolPanel.note))
	}
	d.menuPick(label)
	d.settleFocus()
}

// TestToolNewButton: a new button is a draft right below the cursor row,
// edited at once; the toolbar and the file get it only once it is good.
func TestToolNewButton(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	d.toolCursorTo("Copy")
	d.toolNew("Button")
	if s := cursorSig(u); s != "1 Button (new)" {
		t.Fatalf("cursor on %q", s)
	}
	if i := slices.Index(shownSigs(u), "1 Button (new)"); i < 1 || shownSigs(u)[i-1] != "1 Button Copy" {
		t.Fatalf("rows %q", shownSigs(u))
	}
	if !p.edit.on || !p.edit.active || d.toolField().name != toolFieldText {
		t.Fatalf("editing %v, field focused %v", p.edit.on, p.edit.active)
	}
	// Bad and Odd are not on the toolbar.
	if len(u.toolbars[0].def.Buttons) != 4 || toolFile(t, u) != panelToolbars {
		t.Fatal("the draft is on the toolbar or in the file")
	}
	d.setText("X")
	for range 3 { // Icon, Tip, Command
		d.toolTab()
	}
	if toolFile(t, u) != panelToolbars {
		t.Fatal("a field of the draft was saved")
	}
	d.setText("Copy")
	d.key(key.NameReturn, key.ModShortcut)
	d.settleFocus()
	if p.edit.on || !p.focused {
		t.Fatalf("Enter: editing %v (error %q), table focused %v", p.edit.on, errStr(d.toolField().err), p.focused)
	}
	if b := u.toolbars[0].def.Buttons; len(b) != 5 || b[0].Text != "Copy" || b[1].Text != "X" {
		t.Fatalf("toolbar %+v", b)
	}
	if bs := savedText(t, u, 0); len(bs) != 7 || bs[1] != `{"text":"X","command":"Copy"}` {
		t.Fatalf("saved %q", bs)
	}
	if s := cursorSig(u); s != "1 Button X" {
		t.Errorf("cursor on %q", s)
	}
}

// TestToolNewInvalid: Enter on a draft that is not good keeps it, with the
// reason below its field; Esc drops it and the cursor goes back.
func TestToolNewInvalid(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	d.toolCursorTo("Copy")
	d.toolNew("Button")
	d.setText("X")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if !p.edit.on || u.toolbarsState.draft == nil {
		t.Fatal("Enter took a button without a command")
	}
	if f := d.toolField(); f.name != toolFieldCommand || !strings.Contains(errStr(f.err), "no command or menu") {
		t.Fatalf("field %s, error %q", f.name, errStr(f.err))
	}
	if strings.Contains(errStr(p.edit.fields[0].err), "command") {
		t.Errorf("Text says %q", errStr(p.edit.fields[0].err))
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.edit.on || u.toolbarsState.draft != nil || slices.Contains(shownSigs(u), "1 Button X") {
		t.Fatalf("Esc: editing %v, rows %q", p.edit.on, shownSigs(u))
	}
	if s := cursorSig(u); s != "1 Button Copy" {
		t.Errorf("cursor on %q", s)
	}
	if toolFile(t, u) != panelToolbars || len(u.toolbars[0].def.Buttons) != 4 {
		t.Error("Esc left something behind")
	}
}

// TestToolNewPlace: a new entry is the first child of the cursor row if it
// can take it, else its next sibling; what cannot go there says why.
func TestToolNewPlace(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	st := &u.toolbarsState
	place := func(label string, kind int) (toolRow, error) {
		t.Helper()
		d.toolCursorTo(label)
		r, ok := u.toolPanel.cursorRow()
		return st.newPlace(r, ok, kind)
	}
	d.openToolPanel()
	for _, c := range []struct {
		label  string
		kind   int
		button int
		item   []int
	}{
		{"Main", toolNewButton, 0, nil},
		{"Copy", toolNewMenu, 1, nil},
		{"Here", toolNewButton, 3, nil},
		{"Go", toolNewItem, 2, []int{0}},
		{"Here", toolNewItem, 2, []int{1}},
		{"More", toolNewSubmenu, 2, []int{2, 0}},
		{"Here", toolNewSeparator, 2, []int{1}},
		{"Copy", toolNewSeparator, 1, nil},
		{"Copy", toolNewItem, 0, []int{0}},
		{"A", toolNewItem, 4, []int{1}},
	} {
		at, err := place(c.label, c.kind)
		if err != nil || at.bar != 0 || at.button != c.button || !slices.Equal(at.item, c.item) {
			t.Errorf("%s on %s: %d %v, %v", toolNewArgs[c.kind], c.label, at.button, at.item, err)
		}
	}
	if at, err := place("Here", toolNewToolbar); err != nil || at.bar != 1 || at.button != -1 {
		t.Errorf("toolbar on Here: %+v, %v", at, err)
	}
	for _, c := range []struct {
		label string
		kind  int
		err   error
	}{
		{"Main", toolNewItem, errToolNeedButton},
		{"Main", toolNewSubmenu, errToolNeedButton},
		{"Toolbar 2", toolNewButton, errToolOutside},
		{"Odd", toolNewItem, errToolOutside},
		{`unknown field "extra"`, toolNewButton, errToolNeedBar},
	} {
		if _, err := place(c.label, c.kind); err != c.err {
			t.Errorf("%s on %s: %v", toolNewArgs[c.kind], c.label, err)
		}
	}
	// Separator on the separator of the toolbar: another one behind it.
	d.toolCursorTo("Copy")
	d.key(key.NameDownArrow, 0)
	d.frame()
	if r, ok := u.toolPanel.cursorRow(); !ok || r.kind != toolKindSeparator {
		t.Fatal("not on the separator")
	} else if _, err := st.newPlace(r, ok, toolNewItem); err != errToolNeedButton {
		t.Errorf("item on the separator: %v", err)
	}

	// The menu greys what cannot go at the cursor row.
	d.toolCursorTo("Main")
	d.key(key.NameInsert, 0)
	d.frame()
	for _, it := range u.menu.Menu(0).Items {
		dis := it.Label == "Item" || it.Label == "Submenu"
		if it.Disabled != dis {
			t.Errorf("on Main: %s disabled %v", it.Label, it.Disabled)
		}
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()

	// An item on a plain button makes it a split button.
	d.toolCursorTo("Copy")
	d.toolNew("Item")
	if s := shownSigs(u); !slices.Contains(s, "1 Split button Copy") || !slices.Contains(s, "2 Item (new)") {
		t.Fatalf("rows %q", s)
	}
	d.setText("V")
	d.toolTab() // Icon
	d.toolTab() // Tip
	d.toolTab() // Command
	d.setText("Go UP")
	d.key(key.NameReturn, key.ModShortcut)
	d.settleFocus()
	if b, ok := barButton(u, "Copy"); u.toolPanel.edit.on || !ok || len(b.Menu) != 1 || b.Menu[0].Text != "V" {
		t.Fatalf("Copy %+v (editing %v)", b, u.toolPanel.edit.on)
	}
}

// TestToolNewMenu: a new menu button comes with the fields of its first
// item; a bad item says so below its field.
func TestToolNewMenu(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	d.toolCursorTo("Copy")
	d.toolNew("Menu button")
	var names []string
	for _, f := range p.edit.fields {
		names = append(names, f.name)
	}
	if !slices.Equal(names, []string{toolFieldText, toolFieldIcon, toolFieldTip, toolFieldCommand, toolFieldItemText, toolFieldItemCommand}) {
		t.Fatalf("fields %q", names)
	}
	d.setText("M")
	for range 4 { // Icon, Tip, Command, Item text
		d.toolTab()
	}
	d.setText("I")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if f := d.toolField(); !p.edit.on || f.name != toolFieldItemCommand || errStr(f.err) == "" {
		t.Fatalf("no item command: editing %v, field %s %q", p.edit.on, f.name, errStr(f.err))
	}
	if errStr(p.edit.fields[3].err) != "" {
		t.Errorf("Command says %q", errStr(p.edit.fields[3].err))
	}
	d.setText("Go UP")
	d.key(key.NameReturn, key.ModShortcut)
	d.settleFocus()
	if p.edit.on {
		t.Fatalf("still editing: %q", errStr(d.toolField().err))
	}
	b, ok := barButton(u, "M")
	if !ok || len(b.Menu) != 1 || b.Menu[0].Text != "I" || b.Menu[0].Command.first() != "Go UP" || b.Command != nil {
		t.Fatalf("M %+v", b)
	}
	if bs := savedText(t, u, 0); bs[1] != `{"text":"M","menu":[{"text":"I","command":"Go UP"}]}` {
		t.Errorf("saved %q", bs[1])
	}

	// A new submenu: its first item too.
	d.toolCursorTo("Here")
	d.toolNew("Submenu")
	if s := cursorSig(u); s != "2 Submenu (new)" || len(p.edit.fields) != 4 {
		t.Fatalf("cursor on %q, %d fields", s, len(p.edit.fields))
	}
	d.setText("S")
	d.toolTab() // Icon
	d.toolTab() // Item text
	d.setText("T")
	d.toolTab() // Item command
	d.setText("Go UP")
	d.key(key.NameReturn, key.ModShortcut)
	d.settleFocus()
	if b, _ := barButton(u, "Go"); p.edit.on || len(b.Menu) != 4 || b.Menu[1].Text != "S" || b.Menu[1].Menu[0].Text != "T" {
		t.Fatalf("Go %+v", b.Menu)
	}
}

// TestToolNewSeparator: a separator has no fields; it is added at once, in
// the toolbar or in the menu of the cursor row.
func TestToolNewSeparator(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	d.openToolPanel()
	d.toolCursorTo("Here")
	d.toolNew("Separator")
	if u.toolPanel.edit.on || u.toolbarsState.draft != nil {
		t.Fatal("a separator is edited")
	}
	if b, _ := barButton(u, "Go"); len(b.Menu) != 4 || !b.Menu[1].Separator {
		t.Fatalf("Go %+v", b.Menu)
	}
	if s := cursorSig(u); s != "2 Separator " {
		t.Errorf("cursor on %q", s)
	}
	d.toolCursorTo("Copy")
	d.toolNew("Separator")
	if bs := savedText(t, u, 0); len(bs) != 7 || bs[1] != `{"separator":true}` || bs[2] != `{"separator":true}` {
		t.Fatalf("saved %q", bs)
	}
}

// TestToolNewToolbar: a toolbar can be added to a file without any; its
// name may stay empty.
func TestToolNewToolbar(t *testing.T) {
	d := toolPanelDriver(t, `{"version": 1, "toolbars": []}`)
	u := d.u
	d.openToolPanel()
	if len(u.toolPanel.shown) != 0 {
		t.Fatalf("rows %q", shownSigs(u))
	}
	d.toolNew("Toolbar")
	if s := cursorSig(u); s != "0 Toolbar (new)" || d.toolField().name != toolFieldName {
		t.Fatalf("cursor on %q", s)
	}
	d.setText("Extra")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	// A toolbar without buttons is not shown.
	if st := &u.toolbarsState; u.toolPanel.edit.on || st.draft != nil || len(st.bars) != 1 {
		t.Fatalf("editing %v, %d toolbars", u.toolPanel.edit.on, len(st.bars))
	}
	if !strings.Contains(compactJSON(t, savedToolbars(t, u)["toolbars"]), `"name":"Extra"`) {
		t.Errorf("saved %s", toolFile(t, u))
	}
	if s := cursorSig(u); s != "0 Toolbar Extra" {
		t.Errorf("cursor on %q", s)
	}
	// Behind it, with no name.
	d.toolNew("Toolbar")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if s := shownSigs(u); u.toolPanel.edit.on || !slices.Equal(s, []string{"0 Toolbar Extra", "0 Toolbar Toolbar 2"}) {
		t.Errorf("rows %q", s)
	}
}

// TestToolNewMenuKeys: the context menu has New as a submenu; Toolbars
// NEW=... adds an entry; while editing NEW is off and Ins is the field's;
// the draft stays shown with a filter.
func TestToolNewMenuKeys(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	d.key(key.NameInsert, 0)
	d.frame()
	var got []string
	for _, it := range u.menu.Menu(0).Items {
		got = append(got, it.Label)
	}
	if want := append(englishTexts(toolNewLabels[:]), "", "Default toolbar"); !slices.Equal(got, want) {
		t.Fatalf("New %q", got)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()

	d.toolCursorTo("Copy")
	d.key(key.NameF10, key.ModShift)
	d.frame()
	if it := u.menu.Menu(0).Items[0]; it.Label != "New" || it.Sub == nil || len(it.Sub.Items) != len(toolNewLabels)+2 {
		t.Fatalf("first item %+v", it)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()

	x := cmdTarget{p: u.pane(u.ws.Active)}
	d.toolCursorTo("Main")
	if u.commandDisabled(x, "Toolbars NEW=button") || !u.commandDisabled(x, "Toolbars NEW=item") {
		t.Fatal("NEW on Main")
	}
	if err := u.runCommandOn(d.gtx(), x, "Toolbars NEW=item REMOVE", nil); err == nil || !strings.Contains(err.Error(), "exclude") {
		t.Errorf("NEW and REMOVE together: %v", err)
	}
	d.toolCursorTo("Here")
	if err := u.runCommandOn(d.gtx(), x, "Toolbars NEW=item", nil); err != nil {
		t.Fatal(err)
	}
	d.settleFocus()
	if s := cursorSig(u); !p.edit.on || s != "2 Item (new)" {
		t.Fatalf("NEW=item: editing %v, cursor on %q", p.edit.on, s)
	}
	if !u.commandDisabled(x, "Toolbars NEW=button") {
		t.Error("NEW while editing")
	}
	d.typeText("Z")
	d.key(key.NameInsert, 0)
	d.frame()
	if u.menu.IsOpen() || d.toolField().editor.Text() != "Z" {
		t.Fatalf("Ins in the field: menu %v, %q", u.menu.IsOpen(), d.toolField().editor.Text())
	}

	// A filter keeps the draft shown; its text counts once applied.
	p.filter.Show("copy")
	p.refilter()
	if s := shownSigs(u); !slices.Contains(s, "2 Item (new)") || !slices.Contains(s, "1 Button Copy") || slices.Contains(s, "2 Item Here") {
		t.Errorf("filtered %q", s)
	}
}

// TestToolNewClose: closing the panel keeps a draft that is not good, with
// the reason at its field; taking the edits (the end of the program, the
// rename panel) drops it.
func TestToolNewClose(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u, p := d.u, &d.u.toolPanel
	d.openToolPanel()
	d.toolCursorTo("Copy")
	d.toolNew("Button")
	d.setText("X")
	if u.closeSettingsPanel(layout.Context{}) {
		t.Fatal("closed with a button without a command")
	}
	d.settleFocus()
	if !u.setPanel.show || !p.edit.on || u.toolbarsState.draft == nil {
		t.Fatalf("shown %v, editing %v", u.setPanel.show, p.edit.on)
	}
	if f := d.toolField(); f.name != toolFieldCommand || !strings.Contains(errStr(f.err), "no command or menu") || !p.edit.active {
		t.Fatalf("field %s, error %q, focused %v", f.name, errStr(f.err), p.edit.active)
	}
	u.takeSettingsEdits()
	u.focusList = true // for Ctrl+Shift+B below; nothing else takes it here
	d.settleFocus()
	if u.setPanel.show || u.toolbarsState.draft != nil || len(u.toolbarsState.bars[0].buttons) != 6 {
		t.Fatal("the draft stays")
	}
	d.openToolPanel()
	if slices.Contains(shownSigs(u), "1 Button X") || slices.Contains(shownSigs(u), "1 Button (new)") {
		t.Errorf("rows %q", shownSigs(u))
	}
	if toolFile(t, u) != panelToolbars {
		t.Error("the file changed")
	}
}
