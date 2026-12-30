package ui

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/command"
)

// resetToolbarsJSON returns toolbars.json with the default toolbars and,
// after them, own toolbars named names (one button each).
func resetToolbarsJSON(t *testing.T, names ...string) string {
	t.Helper()
	tbs := defaultToolbars()
	for _, n := range names {
		tbs = append(tbs, toolbarDef{Name: n, Buttons: []toolButton{{Text: n, Command: cmdLines{"Go UP"}}}})
	}
	data, err := json.Marshal(map[string]any{"version": 1, "toolbars": tbs})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// toolBarNames returns the names of the toolbars of u.
func toolBarNames(u *Window) []string {
	var out []string
	for _, tb := range u.toolbarsState.defs() {
		out = append(out, tb.Name)
	}
	return out
}

// runToolbars runs the Toolbars line on the page.
func (d *uiDriver) runToolbars(line string) error {
	d.t.Helper()
	err := d.u.runCommandOn(d.gtx(), cmdTarget{p: d.u.pane(d.u.ws.Active)}, line, nil)
	d.frame()
	return err
}

// TestToolbarReset: Toolbars RESET and "Reset to default" give a default
// toolbar its buttons again; its name, place and that it is hidden stay (U6b).
// Own toolbars cannot be reset.
func TestToolbarReset(t *testing.T) {
	d := toolPanelDriver(t, resetToolbarsJSON(t, "Mine"))
	u, p := d.u, &d.u.toolPanel
	st := &u.toolbarsState
	d.openToolPanel()
	// View changed: a button less, at the bottom, hidden, right-aligned, own
	// row, with an offset (U1f2).
	v := &st.bars[1]
	v.name = "view"
	v.buttons = v.buttons[1:]
	v.bottom, v.hidden, v.right, v.sameRow, v.placed, v.offset = true, true, true, false, true, 40
	u.toolStructChanged()
	d.frame()
	mine, want := st.defs()[3], st.defs()[1]
	want.Buttons = defaultToolbars()[1].Buttons

	p.cursorTo(toolRow{bar: 1, button: 2})
	d.frame()
	if err := d.runToolbars("Toolbars RESET"); err != nil {
		t.Fatal(err)
	}
	defs := st.defs()
	if !reflect.DeepEqual(defs[1], want) {
		t.Errorf("View after RESET: name %q, hidden %v, position %q, align %q, offset %v, %d buttons", defs[1].Name, defs[1].Hidden, defs[1].Position, defs[1].Align, defs[1].Offset, len(defs[1].Buttons))
	}
	if !reflect.DeepEqual(defs[3], mine) || !slices.Equal(toolBarNames(u), []string{"Files", "view", "Tools", "Mine"}) {
		t.Errorf("toolbars after RESET %q", toolBarNames(u))
	}
	if s := cursorSig(u); s != "0 Toolbar view" {
		t.Errorf("cursor %q", s)
	}
	if bars := savedBars(t, u); len(bars) != 4 || !refersTo(bars[1], "view") || string(bars[1]["position"]) != `"bottom"` || string(bars[1]["offset"]) != "40" {
		t.Errorf("saved %v", bars)
	}

	// Own toolbar: off, greyed in the menu, the reason in the panel note.
	p.cursorTo(toolRow{bar: 3, button: -1})
	d.frame()
	if err := d.runToolbars("Toolbars RESET"); !errors.Is(err, command.ErrDisabled) {
		t.Errorf("RESET on Mine: %v", err)
	}
	d.key(key.NameF10, key.ModShift)
	d.frame()
	if !d.menuItem(0, "Reset to default").Disabled || d.menuItem(0, "Reset all toolbars…").Disabled {
		t.Error("menu of Mine")
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	u.resetToolbar()
	if errStr(p.note) != errToolNotDefault.Error() {
		t.Errorf("note %q", errStr(p.note))
	}
}

// TestToolbarFollowDetails: the details of a toolbar say whether it follows
// a default toolbar, also a renamed one and without a file; changed buttons
// are named until Reset to default, own toolbars say nothing.
func TestToolbarFollowDetails(t *testing.T) {
	const follows = "default (View), follows updates of DuxNav"
	d := toolPanelDriver(t, resetToolbarsJSON(t, "Mine"))
	u, p := d.u, &d.u.toolPanel
	st := &u.toolbarsState
	d.openToolPanel()
	check := func(name, want string) {
		t.Helper()
		if got := detailOf(u, name, "Buttons"); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	check("View", follows)
	check("Mine", "")
	st.bars[1].placed, st.bars[1].offset = true, 40
	check("View", follows)
	st.bars[1].name = "Renamed"
	check("Renamed", follows)

	st.bars[1].buttons = st.bars[1].buttons[1:]
	check("Renamed", "")
	st.bars[1].name = "View"
	u.toolStructChanged()
	d.frame()
	check("View", "changed; Reset to default brings back the default buttons")
	p.cursorTo(toolRow{bar: 1, button: -1})
	d.frame()
	if err := d.runToolbars("Toolbars RESET"); err != nil {
		t.Fatal(err)
	}
	check("View", follows)

	st.bars, st.exists = nil, false
	check("View", follows)
}

// TestToolbarResetAll: Toolbars RESETALL asks; Cancel keeps all, Reset
// makes the default toolbars, also from a file that cannot be read.
func TestToolbarResetAll(t *testing.T) {
	d := toolPanelDriver(t, resetToolbarsJSON(t, "Mine"))
	u := d.u
	st := &u.toolbarsState
	d.openToolPanel()
	st.bars = slices.Delete(st.bars, 0, 1) // Files gone
	u.toolStructChanged()
	d.frame()

	if err := d.runToolbars("Toolbars RESETALL"); err != nil {
		t.Fatal(err)
	}
	d.answer("Reset toolbars", "", 0) // Cancel is the default
	if got := toolBarNames(u); !slices.Equal(got, []string{"View", "Tools", "Mine"}) {
		t.Fatalf("after Cancel %q", got)
	}
	d.runToolbars("Toolbars RESETALL")
	d.dialogIs("Reset toolbars")
	if strings.Contains(u.dlg.Text, "cannot be read") {
		t.Errorf("text %q", u.dlg.Text)
	}
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.settle()
	if !reflect.DeepEqual(st.defs(), defaultToolbars()) {
		t.Fatalf("after Reset %q", toolBarNames(u))
	}
	if m := savedToolbars(t, u); len(m) != 3 { // $schema, version, toolbars
		var bars []toolbarDef
		json.Unmarshal(m["toolbars"], &bars)
		t.Errorf("saved %d fields, %d toolbars", len(m), len(bars))
	}
}

// TestToolbarResetAllUnreadable: with a toolbars.json that cannot be read
// only RESETALL is on; it says so and the file is overwritten.
func TestToolbarResetAllUnreadable(t *testing.T) {
	d := toolPanelDriver(t, `{"version": 1, "toolbars": `)
	u := d.u
	st := &u.toolbarsState
	d.openToolPanel()
	if st.readErr == nil {
		t.Fatal("file read")
	}
	d.u.toolPanel.cursorTo(toolRow{bar: 0, button: -1})
	d.frame()
	if err := d.runToolbars("Toolbars RESET"); !errors.Is(err, command.ErrDisabled) {
		t.Errorf("RESET: %v", err)
	}
	d.runToolbars("Toolbars RESETALL")
	d.dialogIs("Reset toolbars")
	if !strings.Contains(u.dlg.Text, toolbarsFile+" cannot be read; it is overwritten.") {
		t.Errorf("text %q", u.dlg.Text)
	}
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.settle()
	if st.readErr != nil || st.kept || (toolbarsDoc{u}).locked() != nil {
		t.Fatalf("still unreadable: %v", st.readErr)
	}
	var bars []toolbarDef
	if err := json.Unmarshal(savedToolbars(t, u)["toolbars"], &bars); err != nil || len(bars) != len(defaultToolbars()) {
		t.Errorf("saved %v %d", err, len(bars))
	}
}

// TestToolbarRestore: New ▸ Default toolbar and Toolbars RESTORE add a
// default toolbar that is not there; one that is there is greyed.
func TestToolbarRestore(t *testing.T) {
	d := toolPanelDriver(t, resetToolbarsJSON(t))
	u, p := d.u, &d.u.toolPanel
	st := &u.toolbarsState
	d.openToolPanel()
	st.bars = slices.Delete(st.bars, 2, 3) // Tools gone
	u.toolStructChanged()
	p.cursorTo(toolRow{bar: 0, button: -1})
	d.frame()

	d.key(key.NameInsert, 0)
	d.frame()
	d.choose(0, "Default toolbar")
	d.waitFor("submenu", func() bool { return u.menu.Levels() == 2 })
	for _, it := range u.menu.Menu(1).Items {
		if dis := it.Label != "Tools"; it.Disabled != dis {
			t.Errorf("%s disabled %v", it.Label, it.Disabled)
		}
	}
	d.key(key.NameEscape, 0)
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if err := d.runToolbars("Toolbars RESTORE=view"); !errors.Is(err, command.ErrDisabled) {
		t.Errorf("RESTORE=view: %v", err)
	}
	if err := d.runToolbars("Toolbars RESTORE=tools"); err != nil {
		t.Fatal(err)
	}
	if got := toolBarNames(u); !slices.Equal(got, []string{"Files", "Tools", "View"}) {
		t.Fatalf("toolbars %q", got)
	}
	if !reflect.DeepEqual(st.defs()[1], defaultToolbars()[2]) {
		t.Errorf("Tools %q differs from its default", st.defs()[1].Name)
	}
	if s := cursorSig(u); s != "0 Toolbar Tools" {
		t.Errorf("cursor %q", s)
	}
}

// TestCtxMenuNoReset: the page "Context menu" has no resets.
func TestCtxMenuNoReset(t *testing.T) {
	d := toolPanelDriver(t, resetToolbarsJSON(t))
	u := d.u
	d.runLine("Settings PAGE=contextmenu")
	d.settleFocus()
	if u.menuPage != &u.ctxPanel || !u.ctxPanel.show {
		t.Fatal("page Context menu not shown")
	}
	mp := u.menuPage
	var b menuBuilder
	mp.doc.rowMenu(&b)
	mp.doc.newMenu(&b, false)
	mp.doc.freeMenu(&b)
	if len(b.items) != 0 {
		t.Errorf("items %v", b.items)
	}
	if err := d.runToolbars("Toolbars RESETALL"); !errors.Is(err, command.ErrDisabled) {
		t.Errorf("RESETALL on Context menu: %v", err)
	}
}
