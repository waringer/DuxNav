package ui

import (
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
)

// closeX clicks × of the panel "Settings".
func (d *uiDriver) closeX() {
	d.t.Helper()
	u := d.u
	pad, rowH := float32(u.th.Pad), float32(u.th.BarHeight)
	o := u.setPanel.origin // below the toolbar
	d.click(f32.Pt(1000-pad-rowH/2, float32(o.Y)+pad+rowH/2))
	d.settleFocus()
}

// × applies a field of the page Toolbars being edited.
func TestCloseTakesToolField(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	d.openToolPanel()
	d.toolCursorTo("Copy")
	d.toolEdit()
	d.setText("Copy2")
	d.closeX()
	if u.setPanel.show || u.toolPanel.edit.on {
		t.Fatalf("×: shown %v, editing %v", u.setPanel.show, u.toolPanel.edit.on)
	}
	if _, ok := barButton(u, "Copy2"); !ok {
		t.Fatal("the text is not on the toolbar")
	}
	if bs := savedText(t, u, 0); !slices.Contains(bs, `{"text":"Copy2","icon":"tabler:copy","tip":"Copy it","command":"Copy"}`) {
		t.Fatalf("saved %q", bs)
	}
}

// Settings CLOSE applies a new entry that is good.
func TestCloseTakesToolDraft(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	d.openToolPanel()
	d.toolCursorTo("Copy")
	d.toolNew("Button")
	d.setText("X")
	for range 3 { // Icon, Tip, Command
		d.toolTab()
	}
	d.setText("Copy")
	d.runLine("Settings CLOSE")
	if u.setPanel.show || u.toolbarsState.draft != nil {
		t.Fatalf("Settings CLOSE: shown %v, draft %v", u.setPanel.show, u.toolbarsState.draft != nil)
	}
	if bs := savedText(t, u, 0); len(bs) != 7 || bs[1] != `{"text":"X","command":"Copy"}` {
		t.Fatalf("saved %q", bs)
	}
}

// Closing applies a field of the page Context menu being edited.
func TestCloseTakesCtxField(t *testing.T) {
	d := ctxPageDriver(t, `{"version": 1, "entries": [{"text": "One", "command": "Copy"}]}`)
	u := d.u
	d.ctxToTable("One")
	d.ctxEdit()
	d.setText("Uno")
	d.runLine("Settings CLOSE")
	if u.setPanel.show || u.ctxPanel.edit.on {
		t.Fatalf("Settings CLOSE: shown %v, editing %v", u.setPanel.show, u.ctxPanel.edit.on)
	}
	if _, es := savedCtxEntries(t, u); len(es) != 1 || es[0]["text"] != "Uno" {
		t.Fatalf("saved %v", es)
	}
}

// × applies the command line of a key being edited; a line that is not
// good, or a key in use that asks, keeps the panel with the reason.
func TestCloseTakesKeyRow(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1, "list": {"F9": "Go UP"}}`)
	u, p := d.u, &d.u.keyPanel
	d.openPanel()
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.setText("Foo")
	d.closeX()
	if !u.setPanel.show || !p.edit.on || !strings.Contains(p.list.RenameError(), "Foo") {
		t.Fatalf("bad line: shown %v, editing %v, error %q", u.setPanel.show, p.edit.on, p.list.RenameError())
	}
	d.setText("Go UP")
	d.closeX()
	if u.setPanel.show || p.edit.on {
		t.Fatalf("×: shown %v, editing %v (%q)", u.setPanel.show, p.edit.on, p.list.RenameError())
	}
	if l := lineOf(u.keys.list, key.NameF8, 0); l != "Go UP" {
		t.Fatalf("F8 runs %q", l)
	}
	if l := savedSection(t, u, "list")["F8"]; l == nil || *l != "Go UP" {
		t.Errorf("saved F8: %v", l)
	}

	// F9 to F8, which runs Go UP: it asks.
	d.openPanel()
	d.cursorTo("List", "F9", keySrcFile)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.key(key.NameTab, key.ModShift) // the key cell
	d.settleFocus()
	if p.edit.cell != keyColKey {
		t.Fatalf("cell %d", p.edit.cell)
	}
	d.setText("F8")
	d.closeX()
	if !u.setPanel.show || !p.edit.on || !strings.Contains(p.list.RenameError(), "Enter again replaces it") {
		t.Fatalf("key in use: shown %v, editing %v, error %q", u.setPanel.show, p.edit.on, p.list.RenameError())
	}
	d.key(key.NameReturn, 0) // Enter answers it
	d.settleFocus()
	if p.edit.on || lineOf(u.keys.list, key.NameF9, 0) != "" {
		t.Fatalf("Enter: editing %v (%q), F9 runs %q", p.edit.on, p.list.RenameError(), lineOf(u.keys.list, key.NameF9, 0))
	}
}

// × drops a key being recorded.
func TestCloseDropsCapture(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u, p := d.u, &d.u.keyPanel
	d.openPanel()
	u.keyAddFree(image.Point{})
	d.frame()
	if p.mode != keyCapture {
		t.Fatalf("mode %v", p.mode)
	}
	d.closeX()
	if u.setPanel.show || p.mode != keyView {
		t.Fatalf("×: shown %v, mode %v", u.setPanel.show, p.mode)
	}
}

// The rename panel and the end of the program apply what is good and drop
// the rest (TestToolNewClose).
func TestTakeSettingsEdits(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	d.openToolPanel()
	d.toolCursorTo("Copy")
	d.toolEdit()
	d.setText("Copy2")
	u.openRenamePanel(u.pane(u.ws.Active).l, nil, nil, nil, false)
	d.settleFocus()
	if u.setPanel.show || !u.renamePanel.show {
		t.Fatalf("rename: settings %v, rename %v", u.setPanel.show, u.renamePanel.show)
	}
	if _, ok := barButton(u, "Copy2"); !ok {
		t.Fatal("rename: the text is not on the toolbar")
	}
	d.key(key.NameEscape, 0) // the rename panel closes
	d.settleFocus()

	d.openToolPanel()
	d.toolCursorTo("Copy2")
	d.toolEdit()
	d.setText("Copy3")
	u.takeSettingsEdits()
	if _, ok := barButton(u, "Copy3"); !ok || u.setPanel.show {
		t.Fatalf("end: taken %v, shown %v", ok, u.setPanel.show)
	}
	if bs := savedText(t, u, 0); !slices.Contains(bs, `{"text":"Copy3","icon":"tabler:copy","tip":"Copy it","command":"Copy"}`) {
		t.Fatalf("saved %q", bs)
	}
}

// At the end of the program, the text typed into a cell of a key counts,
// though no event stored it.
func TestTakeKeyEdits(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	d.openPanel()
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.setText("Go UP")
	u.takeSettingsEdits()
	if l := lineOf(u.keys.list, key.NameF8, 0); l != "Go UP" || u.setPanel.show {
		t.Fatalf("F8 runs %q, shown %v", l, u.setPanel.show)
	}
	if l := savedSection(t, u, "list")["F8"]; l == nil || *l != "Go UP" {
		t.Errorf("saved F8: %v", l)
	}
}
