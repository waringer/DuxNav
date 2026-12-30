package ui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
)

// savedText returns the buttons of toolbar i of the saved file, each
// without white space.
func savedText(t *testing.T, u *Window, i int) []string {
	t.Helper()
	var out []string
	for _, b := range savedButtons(t, savedToolbars(t, u), i) {
		out = append(out, compactJSON(t, b))
	}
	return out
}

// cursorSig returns the cursor row as "depth kind label".
func cursorSig(u *Window) string {
	r, ok := u.toolPanel.cursorRow()
	if !ok {
		return ""
	}
	return rowSig(r)
}

// TestToolRemove: Del removes the cursor row from the panel, the toolbar
// and the file; the cursor stays at its position. An entry that cannot be
// read goes too; the unknown field and the other entries stay.
func TestToolRemove(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	d.openToolPanel()
	d.toolCursorTo("Copy")
	d.key(key.NameDeleteForward, 0)
	d.frame()
	if u.dlg.IsOpen() {
		t.Fatal("removing a button asks")
	}
	if _, ok := barButton(u, "Copy"); ok {
		t.Fatal("Copy still on the toolbar")
	}
	if s := cursorSig(u); s != "1 Separator " {
		t.Errorf("cursor on %q", s)
	}
	bs := savedText(t, u, 0)
	if len(bs) != 5 || bs[0] != `{"separator":true}` {
		t.Fatalf("saved %q", bs)
	}

	d.toolCursorTo("Odd")
	d.key(key.NameDeleteForward, 0)
	d.frame()
	m := savedToolbars(t, u)
	if _, ok := m["extra"]; !ok {
		t.Error("the unknown field is gone")
	}
	bs = savedText(t, u, 0)
	if len(bs) != 4 || slices.ContainsFunc(bs, func(s string) bool { return strings.Contains(s, "colour") }) ||
		!strings.Contains(bs[3], `"Bad"`) {
		t.Fatalf("saved %q", bs)
	}
	var bars []json.RawMessage
	if err := json.Unmarshal(m["toolbars"], &bars); err != nil || len(bars) != 2 || compactJSON(t, bars[1]) != `{"name":3}` {
		t.Fatalf("toolbars %s, %v", m["toolbars"], err)
	}

	// The unknown field cannot be removed.
	d.toolCursorTo(`unknown field "extra"`)
	d.key(key.NameDeleteForward, 0)
	d.frame()
	if errStr(u.toolPanel.note) != errToolOutside.Error() || len(u.toolPanel.rows) != 15 {
		t.Errorf("unknown field: note %q, %d rows", errStr(u.toolPanel.note), len(u.toolPanel.rows))
	}
}

// TestToolRemoveAsk: removing a toolbar with buttons or a menu with items
// asks first; Cancel keeps it, Remove removes it with all below it.
func TestToolRemoveAsk(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	d.openToolPanel()
	d.toolCursorTo("Go")
	d.key(key.NameDeleteForward, 0)
	d.dialogIs("Toolbars")
	if want := `Remove menu "Go" and its 3 items?`; u.dlg.Text != want {
		t.Errorf("text %q", u.dlg.Text)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if _, ok := barButton(u, "Go"); !ok || u.dlg.IsOpen() {
		t.Fatal("Cancel removed Go")
	}
	d.key(key.NameDeleteForward, 0)
	d.dialogIs("Toolbars")
	d.key(key.NameLeftArrow, 0) // from Cancel to Remove
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if _, ok := barButton(u, "Go"); ok {
		t.Fatal("Remove kept Go")
	}
	if slices.Contains(shownSigs(u), "2 Item Here") {
		t.Error("Here is still shown")
	}

	// A single item goes at once.
	d.toolCursorTo("A")
	d.key(key.NameDeleteForward, 0)
	d.frame()
	if u.dlg.IsOpen() || slices.Contains(shownSigs(u), "2 Item A") {
		t.Fatalf("A: dialog %v", u.dlg.IsOpen())
	}

	d.toolCursorTo("Main")
	d.key(key.NameDeleteForward, 0)
	d.dialogIs("Toolbars")
	if want := `Remove toolbar "Main" and its 5 buttons?`; u.dlg.Text != want {
		t.Errorf("text %q", u.dlg.Text)
	}
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if len(u.toolbars) != 0 || slices.Contains(shownSigs(u), "0 Toolbar Main") {
		t.Fatalf("Main stays: %q", shownSigs(u))
	}
}

// TestToolRemoveLastItem: the last item of a split button takes the menu
// with it; that of another menu cannot go, unless the button is bad
// already.
func TestToolRemoveLastItem(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	d.openToolPanel()
	d.toolCursorTo("Var")
	d.key(key.NameDeleteForward, 0)
	d.frame()
	if b, ok := barButton(u, "Split"); !ok || b.Menu != nil || len(b.Command) != 2 {
		t.Fatalf("Split: %v %+v", ok, b)
	}
	if !slices.Contains(shownSigs(u), "1 Button Split") {
		t.Errorf("rows %q", shownSigs(u))
	}

	d.toolCursorTo("Deep")
	d.key(key.NameDeleteForward, 0)
	d.frame()
	if errStr(u.toolPanel.note) != errToolLastItem.Error() || !slices.Contains(shownSigs(u), "3 Item Deep") {
		t.Fatalf("Deep: note %q", errStr(u.toolPanel.note))
	}

	// Bad may stay bad: its C goes, B is left with an empty menu.
	d.toolCursorTo("C")
	d.key(key.NameDeleteForward, 0)
	d.frame()
	if slices.Contains(shownSigs(u), "3 Item C") || errStr(u.toolPanel.note) != "" {
		t.Fatalf("C: note %q, rows %q", errStr(u.toolPanel.note), shownSigs(u))
	}
}

// twoToolbars has two toolbars that can be read around one that cannot.
const twoToolbars = `{"version": 1, "toolbars": [
	{"name": "A", "buttons": [
		{"text": "A1", "command": "Copy"},
		{"text": "A2", "command": "Copy"}
	]},
	{"name": 3},
	{"name": "B", "buttons": [{"text": "B1", "command": "Copy"}]}
]}`

// TestToolMove: Alt+↑ and Alt+↓ swap the cursor row with its sibling, the
// cursor follows; a menu item stays in its menu.
func TestToolMove(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	d.openToolPanel()
	d.toolCursorTo("Copy")
	d.key(key.NameDownArrow, key.ModAlt)
	d.frame()
	if bs := savedText(t, u, 0); len(bs) != 6 || bs[0] != `{"separator":true}` || !strings.Contains(bs[1], `"Copy"`) {
		t.Fatalf("saved %q", bs)
	}
	if b := u.toolbars[0].def.Buttons; !b[0].Separator || b[1].Text != "Copy" {
		t.Errorf("toolbar %+v", b[:2])
	}
	if s := cursorSig(u); s != "1 Button Copy" {
		t.Errorf("cursor on %q", s)
	}

	d.toolCursorTo("Here")
	d.key(key.NameUpArrow, key.ModAlt)
	d.frame()
	if errStr(u.toolPanel.note) != errToolTop.Error() {
		t.Errorf("note %q", errStr(u.toolPanel.note))
	}
	d.key(key.NameDownArrow, key.ModAlt)
	d.frame()
	if b, _ := barButton(u, "Go"); !b.Menu[0].Separator || b.Menu[1].Text != "Here" {
		t.Fatalf("Go %+v", b.Menu)
	}
	if s := cursorSig(u); s != "2 Item Here" {
		t.Errorf("cursor on %q", s)
	}
	d.key(key.NameDownArrow, key.ModAlt)
	d.frame()
	if b, _ := barButton(u, "Go"); b.Menu[2].Text != "Here" || errStr(u.toolPanel.note) != "" {
		t.Fatalf("Go %+v, note %q", b.Menu, errStr(u.toolPanel.note))
	}
	d.key(key.NameDownArrow, key.ModAlt)
	d.frame()
	if errStr(u.toolPanel.note) != errToolBottom.Error() {
		t.Errorf("note %q", errStr(u.toolPanel.note))
	}

}

// TestToolMoveAcross: a button at the edge of its toolbar goes to the next
// one that can be read; toolbars swap.
func TestToolMoveAcross(t *testing.T) {
	d := toolPanelDriver(t, twoToolbars)
	u := d.u
	d.openToolPanel()
	d.toolCursorTo("A2")
	d.key(key.NameDownArrow, key.ModAlt)
	d.frame()
	if bs := savedText(t, u, 2); len(bs) != 2 || !strings.Contains(bs[0], `"A2"`) {
		t.Fatalf("B saved %q", bs)
	}
	if len(savedText(t, u, 0)) != 1 || len(u.toolbars) != 2 || u.toolbars[1].def.Buttons[0].Text != "A2" {
		t.Fatal("A2 not moved on the toolbars")
	}
	if s := cursorSig(u); s != "1 Button A2" {
		t.Errorf("cursor on %q", s)
	}
	d.key(key.NameUpArrow, key.ModAlt)
	d.frame()
	if bs := savedText(t, u, 0); len(bs) != 2 || !strings.Contains(bs[1], `"A2"`) {
		t.Fatalf("A saved %q", bs)
	}

	// Toolbars swap.
	d.toolCursorTo("B")
	d.key(key.NameUpArrow, key.ModAlt)
	d.frame()
	var bars []json.RawMessage
	if err := json.Unmarshal(savedToolbars(t, u)["toolbars"], &bars); err != nil || compactJSON(t, bars[2]) != `{"name":3}` {
		t.Fatalf("toolbars %s", bars)
	}
	if s := cursorSig(u); s != "0 Toolbar B" {
		t.Errorf("cursor on %q", s)
	}
}

// TestToolMoveFiltered: with a filter the real siblings count, not those
// shown; Alt+↑ works from the filter field.
func TestToolMoveFiltered(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	d.openToolPanel()
	d.typeText("split")
	d.toolCursorTo("Split")
	d.key(key.NameUpArrow, key.ModAlt)
	d.frame()
	bs := savedText(t, u, 0)
	if !strings.Contains(bs[2], `"Split"`) || !strings.Contains(bs[3], `"Go"`) {
		t.Fatalf("saved %q", bs)
	}
	if s := cursorSig(u); s != "1 Split button Split" {
		t.Errorf("cursor on %q", s)
	}
}

// TestToolStructMenu: a right click on a row moves the cursor there and
// opens its menu, what cannot be done is greyed; Shift+F10 opens it too.
// While a row is being edited the commands are off.
func TestToolStructMenu(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	d.openToolPanel()
	i := slices.Index(shownSigs(u), "0 Toolbar Main")
	d.clickMods(d.toolRowPoint(i), 0, true)
	d.frame()
	if u.toolPanel.cursor != i || !u.menu.IsOpen() {
		t.Fatalf("right click: cursor %d, menu %v", u.toolPanel.cursor, u.menu.IsOpen())
	}
	items := u.menu.Menu(0).Items
	var got []string
	for _, it := range items {
		got = append(got, it.Label)
		// Main is the first toolbar: there is no row before it to join.
		// All is expanded (foldOnOpen off): Expand all has nothing to do.
		if dis := it.Label == "Move up" || it.Label == "Same row" || it.Label == "Duplicate" || it.Label == "Reset to default" || it.Label == "Expand all"; it.Disabled != dis { // a toolbar has no copy
			t.Errorf("%s disabled %v", it.Label, it.Disabled)
		}
	}
	if !slices.Equal(got, []string{"New", "", "Edit", "Move up", "Move down", "Duplicate", "Remove", "Shown", "Position", "Same row", "Align", "", "Reset to default", "Reset all toolbars…", "", "Collapse", "Collapse all", "Expand all", "", "Commands"}) {
		t.Fatalf("items %q", got)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()

	d.toolCursorTo("Copy")
	d.key(key.NameF10, key.ModShift)
	d.frame()
	if !d.menuHas("Remove") {
		t.Fatal("Shift+F10 opened no menu")
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()

	x := cmdTarget{p: u.pane(u.ws.Active)}
	if u.commandDisabled(x, "Toolbars REMOVE") {
		t.Fatal("Toolbars REMOVE off")
	}
	d.toolEdit()
	for _, l := range []string{"Toolbars REMOVE", "Toolbars UP", "Toolbars DOWN", "Toolbars DUPLICATE"} {
		if !u.commandDisabled(x, l) {
			t.Errorf("%s while editing", l)
		}
	}
	if err := u.runCommandOn(d.gtx(), x, "Toolbars REMOVE UP", nil); err == nil || !strings.Contains(err.Error(), "exclude") {
		t.Errorf("REMOVE and UP together: %v", err)
	}
}

// TestToolStructEditing: while a row is edited Del is the field's.
func TestToolStructEditing(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	d.openToolPanel()
	d.toolCursorTo("Copy")
	d.toolEdit()
	d.key(key.NameHome, 0)
	d.key(key.NameDeleteForward, 0)
	d.frame()
	if !u.toolPanel.edit.on || d.toolField().editor.Text() != "opy" {
		t.Fatalf("editing %v", u.toolPanel.edit.on)
	}
	if _, ok := barButton(u, "Copy"); !ok {
		t.Fatal("Del removed Copy")
	}
}

// TestToolDuplicate: Toolbars DUPLICATE puts a deep copy of the cursor row
// right behind it, in the panel, on the toolbar and in the file; the cursor
// goes to the copy. A menu item stays in its menu; a toolbar has no copy.
func TestToolDuplicate(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	d.openToolPanel()
	gtx := layout.Context{Ops: new(op.Ops)}
	before := len(savedText(t, u, 0))

	d.toolCursorTo("Copy")
	u.toolStructAction(gtx, &u.toolPanel, toolActDuplicate)
	d.frame()
	bs := u.toolbars[0].def.Buttons
	k := slices.IndexFunc(bs, func(b toolButton) bool { return b.label() == "Copy" })
	if k < 0 || k+1 >= len(bs) || bs[k+1].label() != "Copy" {
		t.Fatalf("toolbar %+v", bs)
	}
	if saved := savedText(t, u, 0); len(saved) != before+1 || saved[k] != saved[k+1] {
		t.Fatalf("saved %q", saved)
	}
	// The cursor is on the copy: the second row "Copy" of the panel.
	p := &u.toolPanel
	if i := slices.IndexFunc(p.shown, func(i int) bool { return p.rows[i].label() == "Copy" && p.rows[i].button == k+1 }); i != p.cursor {
		t.Errorf("cursor %d, the copy is row %d", p.cursor, i)
	}
	// A deep copy: changing it leaves the original.
	st := &u.toolbarsState
	st.bars[0].buttons[k+1].def.Command[0] = "Other"
	if st.bars[0].buttons[k].def.Command[0] == "Other" {
		t.Error("the copy shares its command with the original")
	}

	// A menu item goes behind itself in its menu.
	d.toolCursorTo("Here")
	n := len(st.bars[0].buttons)
	u.toolStructAction(gtx, p, toolActDuplicate)
	d.frame()
	if b, _ := barButton(u, "Go"); len(b.Menu) < 2 || b.Menu[0].Text != "Here" && b.Menu[1].Text != "Here" || len(st.bars[0].buttons) != n {
		t.Fatalf("Go %+v", b.Menu)
	}
	count := 0
	b, _ := barButton(u, "Go")
	for _, it := range b.Menu {
		if it.Text == "Here" {
			count++
		}
	}
	if count != 2 {
		t.Errorf("%d items Here, want 2", count)
	}

	// A toolbar has none.
	d.toolCursorTo("Main")
	if err := u.toolStructEnabled(p, toolActDuplicate); err != errToolDupBar {
		t.Errorf("toolbar: %v", err)
	}
	u.toolStructAction(gtx, p, toolActDuplicate)
	if errStr(p.note) != errToolDupBar.Error() {
		t.Errorf("note %q", errStr(p.note))
	}
}

// The menu of a button on the toolbar has "Duplicate" too.
func TestToolDuplicateButtonMenu(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	n := len(u.toolbars[0].def.Buttons)
	place, ok := u.toolbarsState.viewPlace(0, 0)
	if !ok {
		t.Fatal("no place of the first button")
	}
	u.duplicateToolButton(place)
	d.frame()
	bs := u.toolbars[0].def.Buttons
	if len(bs) != n+1 || bs[0].label() != bs[1].label() {
		t.Fatalf("buttons %d (was %d): %q, %q", len(bs), n, bs[0].label(), bs[1].label())
	}
}
