package ui

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

func strp(s string) *string { return &s }

// TestKeyEntryOps: putEntry replaces other spellings of the key, Enter
// covers both Enter keys; freeKey writes null only over a default key;
// resetKey removes the entries of a key.
func TestKeyEntryOps(t *testing.T) {
	e := map[string]*string{"ctrl+e": strp("Go UP"), "F5": strp("Go REFRESH"), "Enter": nil}
	putEntry(e, keyCombo{"E", key.ModCtrl}, strp("Set TREE=toggle"))
	if _, ok := e["ctrl+e"]; ok || e["Ctrl+E"] == nil || *e["Ctrl+E"] != "Set TREE=toggle" {
		t.Errorf("putEntry Ctrl+E: %v", slices.Sorted(maps.Keys(e)))
	}
	putEntry(e, keyCombo{key.NameEnter, 0}, strp("Go UP")) // keypad Enter
	if len(e) != 3 || e["Enter"] == nil || *e["Enter"] != "Go UP" {
		t.Errorf("putEntry keypad Enter: %v", slices.Sorted(maps.Keys(e)))
	}

	freeKey(e, defaultListBindings, keyCombo{key.NameF5, 0}) // F5 has a default
	if v, ok := e["F5"]; !ok || v != nil {
		t.Errorf("freeKey F5: %v %v", v, ok)
	}
	freeKey(e, defaultListBindings, keyCombo{"E", key.ModCtrl}) // no default
	if _, ok := e["Ctrl+E"]; ok {
		t.Error("freeKey Ctrl+E kept the entry")
	}
	resetKey(e, keyCombo{key.NameReturn, 0})
	if _, ok := e["Enter"]; ok {
		t.Error("resetKey Enter kept the entry")
	}
	if len(e) != 1 {
		t.Errorf("left: %v", slices.Sorted(maps.Keys(e)))
	}
}

// cursorTo puts the cursor of the key panel on the row of key in area
// with the source src.
func (d *uiDriver) cursorTo(area, k string, src keySource) {
	d.t.Helper()
	p := &d.u.keyPanel
	for i, j := range p.shown {
		if r := p.rows[j]; r.area == area && r.key == k && r.source == src {
			p.setCursor(i)
			d.frame()
			return
		}
	}
	d.t.Fatalf("no row %s %s (%d)", area, k, src)
}

// savedKeymap waits for keymap.json to be written and returns it.
func savedKeymap(t *testing.T, u *Window) map[string]json.RawMessage {
	t.Helper()
	u.keymapSaver.wait()
	data, err := os.ReadFile(u.keymapState.path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("%v: %s", err, data)
	}
	return m
}

// savedSection returns a section of the saved keymap.json.
func savedSection(t *testing.T, u *Window, sec string) map[string]*string {
	t.Helper()
	var e map[string]*string
	if raw, ok := savedKeymap(t, u)[sec]; ok {
		if err := json.Unmarshal(raw, &e); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

// editLine replaces the text of the open editor with s and submits it.
func (d *uiDriver) editLine(s string) {
	d.key("A", key.ModCtrl)
	d.typeText(s)
	d.key(key.NameReturn, 0)
	d.frame()
}

// TestKeyPanelEdit: F2 edits the command line in the cell; a bad line
// stays in the editor with the reason, a good one applies at once and is
// saved.
func TestKeyPanelEdit(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	d.openPanel()
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameF2, 0)
	d.settleFocus()
	if !u.keyPanel.list.Renaming() {
		t.Fatal("F2 opened no editor")
	}
	// The editor is in the Command column: a click there stays in it.
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	top, ok := u.keyPanel.list.RowTop(u.keyPanel.cursor, u.th, gtx)
	if !ok {
		t.Fatal("the cursor row is not visible")
	}
	y := tableTop(u, 0) + float32(top) + float32(u.th.RowHeight)/2
	d.click(f32.Pt(tableLeft(u)+60+150+100, y))
	d.frame() // the list sees the press in the next frame
	if !u.keyPanel.list.Renaming() {
		t.Fatal("a click into the editor closed it")
	}
	d.editLine("Foo")
	if !u.keyPanel.list.Renaming() || !strings.Contains(u.keyPanel.list.RenameError(), "Foo") {
		t.Fatalf("bad line: renaming %v, error %q", u.keyPanel.list.Renaming(), u.keyPanel.list.RenameError())
	}
	if lineOf(u.keys.list, key.NameF8, 0) != "Set TREE=toggle" {
		t.Fatal("a bad line was applied")
	}
	// Arguments that exclude each other are refused as well.
	d.editLine(`Go UP c:\`)
	if !u.keyPanel.list.Renaming() || !strings.Contains(u.keyPanel.list.RenameError(), "UP and PATH exclude each other") {
		t.Fatalf("bad arguments: renaming %v, error %q", u.keyPanel.list.Renaming(), u.keyPanel.list.RenameError())
	}
	if lineOf(u.keys.list, key.NameF8, 0) != "Set TREE=toggle" {
		t.Fatal("a line with bad arguments was applied")
	}
	d.editLine("Go UP")
	if u.keyPanel.list.Renaming() {
		t.Fatalf("still editing: %q", u.keyPanel.list.RenameError())
	}
	if l := lineOf(u.keys.list, key.NameF8, 0); l != "Go UP" {
		t.Fatalf("F8 runs %q", l)
	}
	if !hasRow(panelRows(u), "List", "F8", "Go UP", keySrcFile) {
		t.Error("no keymap.json row for F8")
	}
	if l := savedSection(t, u, "list")["F8"]; l == nil || *l != "Go UP" {
		t.Errorf("saved F8: %v", l)
	}
	// The key works in the lister at once.
	u.closeSettingsPanel(layout.Context{})
	d.settleFocus()
	show := u.tree.show
	d.key(key.NameF8, 0)
	d.settle()
	if u.tree.show != show {
		t.Error("F8 still toggles the tree")
	}
}

// TestKeyPanelChangeKey: Enter records a key; a key that types text is
// refused, a modifier alone waits; the old key becomes free. A key in use
// asks: Esc cancels, Enter replaces. Tab can be recorded.
func TestKeyPanelChangeKey(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	p := &u.keyPanel
	d.openPanel()
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameReturn, 0)
	if p.mode != keyCapture {
		t.Fatal("Enter does not record a key")
	}
	d.key("J", 0)
	if p.mode != keyCapture || !strings.Contains(u.keyPanelHint(), "needs Ctrl") {
		t.Fatalf("J: mode %d, hint %q", p.mode, u.keyPanelHint())
	}
	d.key(key.NameCtrl, key.ModCtrl)
	if p.mode != keyCapture || lineOf(u.keys.list, key.NameF8, 0) != "Set TREE=toggle" {
		t.Fatal("Ctrl alone ended recording")
	}
	d.key("J", key.ModCtrl|key.ModAlt)
	if p.mode != keyView {
		t.Fatalf("mode %d after Ctrl+Alt+J", p.mode)
	}
	if l := lineOf(u.keys.list, key.NameF8, 0); l != "" {
		t.Errorf("F8 still runs %q", l)
	}
	if l := lineOf(u.keys.list, "J", key.ModCtrl|key.ModAlt); l != "Set TREE=toggle" {
		t.Errorf("Ctrl+Alt+J runs %q", l)
	}
	if r, _ := p.cursorRow(); r.key != "Ctrl+Alt+J" {
		t.Errorf("cursor on %q", r.key)
	}
	saved := savedSection(t, u, "list")
	if v, ok := saved["F8"]; !ok || v != nil || saved["Ctrl+Alt+J"] == nil {
		t.Errorf("saved %v", slices.Sorted(maps.Keys(saved)))
	}

	// Ctrl+C is in use: Esc cancels, nothing changes.
	d.key(key.NameReturn, 0)
	d.key("C", key.ModCtrl)
	if p.mode != keyConflict || !strings.Contains(u.keyPanelHint(), `Ctrl+C runs "Clipboard COPY"`) {
		t.Fatalf("Ctrl+C: mode %d, hint %q", p.mode, u.keyPanelHint())
	}
	d.key(key.NameEscape, 0)
	if p.mode != keyView || lineOf(u.keys.list, "C", key.ModCtrl) != "Clipboard COPY" || !p.show {
		t.Fatalf("Esc: mode %d, Ctrl+C %q", p.mode, lineOf(u.keys.list, "C", key.ModCtrl))
	}
	// Enter replaces; Ctrl+Alt+J has no default and goes.
	d.key(key.NameReturn, 0)
	d.key("C", key.ModCtrl)
	d.key(key.NameReturn, 0)
	if l := lineOf(u.keys.list, "C", key.ModCtrl); l != "Set TREE=toggle" {
		t.Errorf("Ctrl+C runs %q", l)
	}
	if l := lineOf(u.keys.list, "J", key.ModCtrl|key.ModAlt); l != "" {
		t.Errorf("Ctrl+Alt+J still runs %q", l)
	}

	// Tab reaches the recording (it is in use: the conflict shows). The
	// window sends it as a system event: it moves the focus unless a
	// filter names it.
	d.key(key.NameReturn, 0)
	d.router.Queue(
		input.SystemEvent{Event: key.Event{Name: key.NameTab, State: key.Press}},
		input.SystemEvent{Event: key.Event{Name: key.NameTab, State: key.Release}},
	)
	d.frame()
	if p.mode != keyConflict || p.cand.name != key.NameTab {
		t.Fatalf("Tab: mode %d, %v", p.mode, p.cand)
	}
	d.key(key.NameEscape, 0)
}

// TestKeyPanelAddRemoveReset: Ins adds a key in the area of the cursor
// row (Esc in the editor adds nothing), Del removes a key, Ctrl+R gives
// back the default.
func TestKeyPanelAddRemoveReset(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	p := &u.keyPanel
	d.openPanel()
	d.cursorTo("Tree", "F5", keySrcDefault)
	d.key(key.NameInsert, 0)
	d.key("J", key.ModCtrl|key.ModAlt)
	d.settleFocus()
	if !p.list.Renaming() || !hasRow(panelRows(u), "Tree", "Ctrl+Alt+J", "", keySrcNew) {
		t.Fatal("Ins: no editor on a new row")
	}
	d.editLine("Set TREE=toggle")
	if l := lineOf(u.keys.tree, "J", key.ModCtrl|key.ModAlt); l != "Set TREE=toggle" {
		t.Fatalf("tree Ctrl+Alt+J runs %q", l)
	}
	if lineOf(u.keys.list, "J", key.ModCtrl|key.ModAlt) != "" {
		t.Error("added to the list")
	}
	// Texts naming keys follow at once.
	if tip := u.treeHeaderItems()[2].Tip; tip != "Hide folder tree (Ctrl+Alt+J)" {
		t.Errorf("hide button: %q", tip)
	}

	d.key(key.NameInsert, 0)
	d.key("K", key.ModCtrl|key.ModAlt)
	d.settleFocus()
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.list.Renaming() || lineOf(u.keys.tree, "K", key.ModCtrl|key.ModAlt) != "" || hasRow(panelRows(u), "Tree", "Ctrl+Alt+K", "", keySrcNew) {
		t.Fatal("Esc in the editor added a key")
	}

	// Del on a default key: null; Ctrl+R: the default again.
	d.cursorTo("List", "Ctrl+X", keySrcDefault)
	d.key(key.NameDeleteForward, 0)
	if lineOf(u.keys.list, "X", key.ModCtrl) != "" || !hasRow(panelRows(u), "List", "Ctrl+X", "Clipboard CUT", keySrcRemoved) {
		t.Fatal("Del: Ctrl+X not removed")
	}
	if v, ok := savedSection(t, u, "list")["Ctrl+X"]; !ok || v != nil {
		t.Errorf("saved Ctrl+X: %v %v", v, ok)
	}
	d.cursorTo("List", "Ctrl+X", keySrcRemoved)
	d.key("R", key.ModCtrl)
	if lineOf(u.keys.list, "X", key.ModCtrl) != "Clipboard CUT" {
		t.Fatal("Ctrl+R: no default")
	}
	if _, ok := savedSection(t, u, "list")["Ctrl+X"]; ok {
		t.Error("Ctrl+R: entry saved")
	}
	// Del on an own key without a default: the entry goes.
	d.cursorTo("Tree", "Ctrl+Alt+J", keySrcFile)
	d.key(key.NameDeleteForward, 0)
	if lineOf(u.keys.tree, "J", key.ModCtrl|key.ModAlt) != "" {
		t.Error("Del: Ctrl+Alt+J still bound")
	}
	if _, ok := savedSection(t, u, "tree")["Ctrl+Alt+J"]; ok {
		t.Error("Del: entry still saved")
	}
}

// TestKeyPanelPreserve: entries with errors and unknown sections stay in
// the file; the hint about comments shows until the file is saved.
func TestKeyPanelPreserve(t *testing.T) {
	d := keyPanelDriver(t, `{
		"version": 1,
		// a comment
		"list": {"Q": "Go UP", "Ctrl+E": "Set TREE=toggle"},
		"wheel": {"x": 1},
	}`)
	u := d.u
	d.key(key.NameReturn, 0) // the Configuration dialog
	d.settleFocus()
	d.openPanel()
	if h := u.keyPanelHint(); !strings.Contains(h, "comments") {
		t.Fatalf("hint %q", h)
	}
	d.cursorTo("List", "Ctrl+E", keySrcFile)
	d.key(key.NameDeleteForward, 0)
	if h := u.keyPanelHint(); strings.Contains(h, "comments") {
		t.Errorf("hint after saving %q", h)
	}
	m := savedKeymap(t, u)
	if !bytes.Equal(bytes.Join(bytes.Fields(m["wheel"]), nil), []byte(`{"x":1}`)) {
		t.Errorf("wheel: %s", m["wheel"])
	}
	list := savedSection(t, u, "list")
	if l := list["Q"]; l == nil || *l != "Go UP" {
		t.Errorf("Q: %v", l)
	}
	if _, ok := list["Ctrl+E"]; ok {
		t.Error("Ctrl+E still saved")
	}
}

// TestKeyPanelLocked: with a file that cannot be read, or a section that
// is no list of keys, the keys cannot be changed and the file stays.
func TestKeyPanelLocked(t *testing.T) {
	for _, data := range []string{`{"version": 1, "list": {`, `{"version": 1, "list": ["F5"]}`} {
		d := keyPanelDriver(t, data)
		u := d.u
		d.key(key.NameReturn, 0)
		d.settleFocus()
		d.openPanel()
		if h := u.keyPanelHint(); !strings.Contains(h, "editing is off") {
			t.Errorf("%s: hint %q", data, h)
		}
		d.cursorTo("List", "F5", keySrcDefault)
		for _, k := range []key.Name{key.NameDeleteForward, key.NameF2, key.NameReturn, key.NameInsert} {
			d.key(k, 0)
			d.settleFocus()
		}
		d.key("R", key.ModCtrl)
		if u.keyPanel.mode != keyView || u.keyPanel.list.Renaming() || lineOf(u.keys.list, key.NameF5, 0) == "" {
			t.Errorf("%s: mode %d, renaming %v", data, u.keyPanel.mode, u.keyPanel.list.Renaming())
		}
		u.keymapSaver.wait()
		got, err := os.ReadFile(u.keymapState.path)
		if err != nil || string(got) != data {
			t.Errorf("%s: file %q %v", data, got, err)
		}
	}
}

// fakeKeymapSave replaces configSave for keymap.json by save.
func fakeKeymapSave(t *testing.T, save func(file string, v any) error) {
	old := configSave
	configSave = func(file string, v any) error {
		if file == keymapFile {
			return save(file, v)
		}
		return old(file, v)
	}
	t.Cleanup(func() { configSave = old })
}

// TestKeyPanelSaveError: a failed save is reported in a dialog.
func TestKeyPanelSaveError(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	fakeKeymapSave(t, func(string, any) error { return errors.New("disk full") })
	d.openPanel()
	d.cursorTo("List", "Ctrl+X", keySrcDefault)
	d.key(key.NameDeleteForward, 0)
	d.u.keymapSaver.wait()
	d.dialogIs("Keys")
	if !strings.Contains(d.u.dlg.Text, "disk full") {
		t.Fatalf("dialog %q", d.u.dlg.Text)
	}
}

// TestKeyPanelSavedInBackground: changing a key does not wait for the
// disk; the key applies at once and reaches the file later.
func TestKeyPanelSavedInBackground(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	d.openPanel()
	g := newGate(t)
	fakeKeymapSave(t, func(file string, v any) error {
		g.wait()
		return config.Save(file, v)
	})
	returnsWhile(t, "changing keys", g, func() {
		d.cursorTo("List", "Ctrl+X", keySrcDefault)
		d.key(key.NameDeleteForward, 0)
		d.cursorTo("List", "F8", keySrcDefault)
		d.key(key.NameF2, 0)
		d.settleFocus()
		d.editLine("Go UP")
	})
	if lineOf(u.keys.list, "X", key.ModCtrl) != "" || lineOf(u.keys.list, key.NameF8, 0) != "Go UP" {
		t.Fatal("not applied in memory")
	}
	g.open()
	saved := savedSection(t, u, "list")
	if l := saved["F8"]; l == nil || *l != "Go UP" {
		t.Errorf("saved F8: %v", l)
	}
}

// shownIndex returns the index of a row in the panel, -1 if not shown.
func shownIndex(u *Window, area, k string) int {
	return slices.IndexFunc(panelRows(u), func(r keyRow) bool { return r.area == area && r.key == k })
}

// setText replaces the text of the open editor with s.
func (d *uiDriver) setText(s string) {
	d.key("A", key.ModCtrl)
	d.typeText(s)
}

// TestKeyPanelEditMove: ↓ and ↑ in the editor take the row and edit the
// same cell of the next or previous row; a bad row stays.
func TestKeyPanelEditMove(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	p := &u.keyPanel
	d.openPanel()
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.setText("Go UP")
	d.key(key.NameDownArrow, 0)
	d.settleFocus()
	if l := lineOf(u.keys.list, key.NameF8, 0); l != "Go UP" {
		t.Fatalf("F8 runs %q", l)
	}
	if i := shownIndex(u, "List", "F8"); p.cursor != i+1 || !p.edit.on || p.edit.cell != keyColCommand || !p.list.Renaming() {
		t.Fatalf("↓: cursor %d (F8 at %d), editing %v cell %d", p.cursor, i, p.edit.on, p.edit.cell)
	}
	d.key(key.NameUpArrow, 0)
	d.settleFocus()
	if r, _ := p.cursorRow(); r.key != "F8" || !p.list.Renaming() {
		t.Fatalf("↑: on %q, renaming %v", r.key, p.list.Renaming())
	}
	d.setText("Foo")
	d.key(key.NameDownArrow, 0)
	d.frame()
	if r, _ := p.cursorRow(); r.key != "F8" || !p.list.Renaming() || !strings.Contains(p.list.RenameError(), "Foo") {
		t.Fatalf("bad line: on %q, renaming %v, error %q", r.key, p.list.Renaming(), p.list.RenameError())
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.edit.on || lineOf(u.keys.list, key.NameF8, 0) != "Go UP" {
		t.Fatalf("Esc: editing %v", p.edit.on)
	}
}

// toArea goes from the editor of a text cell to the area cell: Home, then
// ← from cell to cell.
func (d *uiDriver) toArea() {
	d.t.Helper()
	for range 2 {
		d.key(key.NameHome, 0)
		d.key(key.NameLeftArrow, 0)
		d.settleFocus()
	}
	if p := &d.u.keyPanel; !p.edit.on || p.edit.cell != keyColArea {
		d.t.Fatalf("not in the area cell: %+v", p.edit)
	}
}

// TestKeyPanelEditCells: ← → move the caret, at its ends to the next cell;
// the key and the area of a row can be changed; a bad key or a key in
// use is told at the key cell.
func TestKeyPanelEditCells(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	p := &u.keyPanel
	d.openPanel()
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.key(key.NameLeftArrow, 0) // ends the selection at the start
	if p.edit.cell != keyColCommand || !p.list.Renaming() {
		t.Fatalf("← with a selection left the cell: %d", p.edit.cell)
	}
	d.key(key.NameLeftArrow, 0)
	d.settleFocus()
	if txt, _ := p.list.RenameText(); p.edit.cell != keyColKey || p.list.EditCol != keyColKey || txt != "F8" {
		t.Fatalf("← at the start: cell %d, text %q", p.edit.cell, txt)
	}
	d.key(key.NameLeftArrow, 0) // the caret is at the end: it moves
	if p.edit.cell != keyColKey {
		t.Fatal("← in the text left the cell")
	}
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameLeftArrow, 0)
	d.settleFocus()
	if p.edit.cell != keyColArea || p.list.Renaming() {
		t.Fatalf("not in the area cell: %d", p.edit.cell)
	}
	d.key(key.NameRightArrow, 0)
	d.settleFocus()
	if p.edit.cell != keyColKey {
		t.Fatalf("→ in the area cell: %d", p.edit.cell)
	}
	d.setText("Ctrl+Alt+J")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if lineOf(u.keys.list, key.NameF8, 0) != "" || lineOf(u.keys.list, "J", key.ModCtrl|key.ModAlt) != "Set TREE=toggle" {
		t.Fatalf("key not moved: F8 %q", lineOf(u.keys.list, key.NameF8, 0))
	}

	// A bad key and a key in use are told at the key cell.
	d.cursorTo("List", "Ctrl+Alt+J", keySrcFile)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.key(key.NameHome, 0)
	d.key(key.NameLeftArrow, 0)
	d.settleFocus()
	d.setText("Foo")
	d.key(key.NameReturn, 0)
	d.frame()
	if p.edit.cell != keyColKey || !p.list.Renaming() || !strings.Contains(p.list.RenameError(), "Foo") {
		t.Fatalf("bad key: cell %d, error %q", p.edit.cell, p.list.RenameError())
	}
	d.setText("Ctrl+C")
	d.key(key.NameReturn, 0)
	d.frame()
	if !strings.Contains(p.list.RenameError(), `Ctrl+C runs "Clipboard COPY"`) || lineOf(u.keys.list, "C", key.ModCtrl) != "Clipboard COPY" {
		t.Fatalf("key in use: error %q", p.list.RenameError())
	}
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if lineOf(u.keys.list, "C", key.ModCtrl) != "Set TREE=toggle" || lineOf(u.keys.list, "J", key.ModCtrl|key.ModAlt) != "" {
		t.Fatalf("Enter again: Ctrl+C %q", lineOf(u.keys.list, "C", key.ModCtrl))
	}

	// T moves the key to the tree; the list's Ctrl+C is free.
	d.cursorTo("List", "Ctrl+C", keySrcFile)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.toArea()
	d.key("T", 0)
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if lineOf(u.keys.tree, "C", key.ModCtrl) != "Set TREE=toggle" || lineOf(u.keys.list, "C", key.ModCtrl) != "" {
		t.Fatalf("T: tree %q, list %q", lineOf(u.keys.tree, "C", key.ModCtrl), lineOf(u.keys.list, "C", key.ModCtrl))
	}
	if v, ok := savedSection(t, u, "list")["Ctrl+C"]; !ok || v != nil {
		t.Errorf("list Ctrl+C saved as %v %v", v, ok)
	}

	// The menu of the area cell: Space, and a click on the cell.
	d.cursorTo("Tree", "Ctrl+C", keySrcFile)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.toArea()
	d.key(key.NameSpace, 0)
	d.settleFocus() // the menu takes the focus
	if !u.menu.IsOpen() || !p.edit.on {
		t.Fatalf("Space: menu %v, editing %v", u.menu.IsOpen(), p.edit.on)
	}
	u.menu.Close()
	d.settleFocus()
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	top, _ := p.list.RowTop(p.edit.idx, u.th, gtx)
	d.click(f32.Pt(tableLeft(u)+20, tableTop(u, 0)+float32(top)+float32(u.th.RowHeight)/2))
	if !u.menu.IsOpen() || !p.edit.on {
		t.Fatalf("click on the area cell: menu %v, editing %v", u.menu.IsOpen(), p.edit.on)
	}
	items := u.menu.Menu(0).Items
	if len(items) != 4 || items[0].Label != "List" || !items[1].Checked || items[2].Label != "Keys" || items[3].Label != "Menus" {
		t.Fatalf("menu %v", items)
	}
	u.menuActs[items[0].ID](layout.Context{})
	u.menu.Close()
	d.settleFocus()
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if lineOf(u.keys.list, "C", key.ModCtrl) != "Set TREE=toggle" || lineOf(u.keys.tree, "C", key.ModCtrl) != "" {
		t.Fatalf("List from the menu: list %q", lineOf(u.keys.list, "C", key.ModCtrl))
	}
}

// TestKeyPanelActionsEnabled: Remove not on a removed key, Reset only
// where a default key comes back; keys of disabled actions do nothing.
func TestKeyPanelActionsEnabled(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1, "list": {"Alt+T": "Go UP", "F5": "Go UP", "Ctrl+X": null, "Q": "Go UP"}}`)
	u := d.u
	d.key(key.NameReturn, 0) // the Configuration dialog
	d.settleFocus()
	d.openPanel()
	for _, c := range []struct {
		key           string
		src           keySource
		remove, reset bool
	}{
		{"F8", keySrcDefault, true, false},
		{"F5", keySrcFile, true, true},
		{"Alt+T", keySrcFile, true, false},
		{"Ctrl+X", keySrcRemoved, false, true},
		{"Q", keySrcError, true, false},
	} {
		d.cursorTo("List", c.key, c.src)
		if !u.keyActionEnabled(keyActChange) || !u.keyActionEnabled(keyActEdit) || !u.keyActionEnabled(keyActAdd) {
			t.Errorf("%s: change, edit or add disabled", c.key)
		}
		if u.keyActionEnabled(keyActRemove) != c.remove || u.keyActionEnabled(keyActReset) != c.reset {
			t.Errorf("%s: remove %v, reset %v", c.key, u.keyActionEnabled(keyActRemove), u.keyActionEnabled(keyActReset))
		}
	}
	d.cursorTo("List", "Alt+T", keySrcFile)
	d.key("R", key.ModCtrl)
	if lineOf(u.keys.list, "T", key.ModAlt) != "Go UP" {
		t.Error("Ctrl+R removed Alt+T")
	}
	d.cursorTo("List", "Ctrl+X", keySrcRemoved)
	d.key(key.NameDeleteForward, 0)
	if v, ok := u.keymapState.entries["list"]["Ctrl+X"]; !ok || v != nil {
		t.Errorf("Del on a removed key: %v %v", v, ok)
	}
}

// TestKeyPanelContextMenu: Shift+F10 and a right click open the menu of
// the row with the keys of the actions and their state; an item runs.
func TestKeyPanelContextMenu(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	p := &u.keyPanel
	d.openPanel()
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameF10, key.ModShift)
	if !u.menu.IsOpen() {
		t.Fatal("Shift+F10 opened no menu")
	}
	items := u.menu.Menu(0).Items
	var got []string
	for _, it := range items {
		got = append(got, it.Label+" "+it.Shortcut+map[bool]string{true: " off"}[it.Disabled])
	}
	want := []string{"Change key Enter", "Edit F2", "Add Ins", "Remove Del", "Reset Ctrl+R off"}
	if !slices.Equal(got, want) {
		t.Fatalf("menu %q", got)
	}
	u.menuActs[items[keyActRemove].ID](layout.Context{})
	u.menu.Close()
	d.settleFocus()
	if lineOf(u.keys.list, key.NameF8, 0) != "" {
		t.Fatal("Remove from the menu did nothing")
	}

	// A right click puts the cursor on the row.
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	i := max(p.cursor-1, 0)
	top, ok := p.list.RowTop(i, u.th, gtx)
	if !ok {
		t.Fatal("row not visible")
	}
	d.clickMods(f32.Pt(tableLeft(u)+100, tableTop(u, 0)+float32(top)+float32(u.th.RowHeight)/2), 0, true)
	if !u.menu.IsOpen() || p.cursor != i {
		t.Fatalf("right click: menu %v, cursor %d, want %d", u.menu.IsOpen(), p.cursor, i)
	}
}

// cellAt returns the window position of the middle of cell col (0 Area,
// 1 Key, 2 Command, 3 Source) in shown row i of the key table.
func (d *uiDriver) cellAt(i, col int) f32.Point {
	d.t.Helper()
	u, p := d.u, &d.u.keyPanel
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	top, ok := p.list.RowTop(i, u.th, gtx)
	if !ok {
		d.t.Fatalf("row %d not visible", i)
	}
	x := tableLeft(u)
	for _, c := range p.list.Columns[:col] {
		x += float32(c.Width)
	}
	x += float32(p.list.Columns[col].Width) / 2
	return f32.Pt(x, tableTop(u, 0)+float32(top)+float32(u.th.RowHeight)/2)
}

// tab sends Tab (Shift+Tab if back) the way the window gets it: as a
// system key.
func (d *uiDriver) tab(back bool) {
	var m key.Modifiers
	if back {
		m = key.ModShift
	}
	d.router.Queue(
		input.SystemEvent{Event: key.Event{Name: key.NameTab, Modifiers: m, State: key.Press}},
		input.SystemEvent{Event: key.Event{Name: key.NameTab, Modifiers: m, State: key.Release}},
	)
	d.frame()
	d.settleFocus()
}

// TestKeyPanelMouseEdit: a double click edits the row in the clicked cell;
// while editing, a click on another cell of the row goes there, a click on
// Source takes the row; a slow click on the cursor row edits it too.
func TestKeyPanelMouseEdit(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	p := &u.keyPanel
	d.openPanel()
	d.cursorTo("List", "F8", keySrcDefault)
	i := p.cursor

	d.click(d.cellAt(i, keyColKey))
	d.click(d.cellAt(i, keyColKey))
	d.settleFocus()
	if txt, _ := p.list.RenameText(); !p.edit.on || p.edit.cell != keyColKey || p.list.EditCol != keyColKey || txt != "F8" {
		t.Fatalf("double click: editing %v cell %d (EditCol %d), text %q, mode %d", p.edit.on, p.edit.cell, p.list.EditCol, txt, p.mode)
	}

	d.clickMods(d.cellAt(i, keyColCommand), 0, false)
	d.settleFocus()
	if txt, sel := p.list.RenameText(); !p.edit.on || p.edit.cell != keyColCommand || txt != "Set TREE=toggle" || sel != txt {
		t.Fatalf("click on Command: editing %v cell %d, text %q selected %q", p.edit.on, p.edit.cell, txt, sel)
	}
	d.setText("Go UP")
	d.clickMods(d.cellAt(i, keyColArea), 0, false)
	d.settleFocus()
	if !p.edit.on || p.edit.cell != keyColArea || p.list.Renaming() || !u.menu.IsOpen() {
		t.Fatalf("click on Area: editing %v cell %d, menu %v", p.edit.on, p.edit.cell, u.menu.IsOpen())
	}
	u.menu.Close()
	d.settleFocus()
	if !p.edit.on || p.edit.cell != keyColArea {
		t.Fatalf("menu closed: editing %v cell %d", p.edit.on, p.edit.cell)
	}
	d.clickMods(d.cellAt(i, keyColKey), 0, false)
	d.settleFocus()
	if !p.edit.on || p.edit.cell != keyColKey || !p.list.Renaming() {
		t.Fatalf("click on Key from Area: editing %v cell %d", p.edit.on, p.edit.cell)
	}
	if lineOf(u.keys.list, key.NameF8, 0) != "Set TREE=toggle" {
		t.Fatal("changing cells applied the row")
	}
	d.clickMods(d.cellAt(i, 3), 0, false)
	d.settleFocus()
	if p.edit.on || p.list.Renaming() {
		t.Fatalf("click on Source: still editing cell %d", p.edit.cell)
	}
	if l := lineOf(u.keys.list, key.NameF8, 0); l != "Go UP" {
		t.Fatalf("click on Source: F8 runs %q", l)
	}

	// A slow click on the cursor row edits the clicked cell.
	old := widget.DoubleClickTime
	widget.DoubleClickTime = 40 * time.Millisecond
	t.Cleanup(func() { widget.DoubleClickTime = old })
	i = shownIndex(u, "List", "F8")
	p.cursor = i
	d.clock = time.Now()
	d.frame()
	d.click(d.cellAt(i, keyColCommand))
	d.frame()
	if p.edit.on {
		t.Fatal("editing before the double click time passed")
	}
	d.clock = d.clock.Add(80 * time.Millisecond)
	d.frame()
	d.settleFocus()
	if txt, _ := p.list.RenameText(); !p.edit.on || p.edit.cell != keyColCommand || txt != "Go UP" {
		t.Fatalf("slow click: editing %v cell %d, text %q", p.edit.on, p.edit.cell, txt)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()

	// Not on another row than the cursor's.
	// (The row above: below the cursor row the horizontal scrollbar of the
	// narrower table covers the next one.)
	d.click(d.cellAt(i-1, keyColCommand))
	d.clock = d.clock.Add(80 * time.Millisecond)
	d.frame()
	d.settleFocus()
	if p.edit.on || p.cursor != i-1 {
		t.Fatalf("a click on another row: editing %v, cursor %d", p.edit.on, p.cursor)
	}

	// Slow clicks off (lister.slowClick 0): the cursor row is not edited.
	off := 0
	u.settings.Lister.SlowClick = &off
	d.click(d.cellAt(i-1, keyColCommand))
	d.clock = d.clock.Add(80 * time.Millisecond)
	d.frame()
	d.settleFocus()
	if p.edit.on {
		t.Fatal("slow click off: editing")
	}
}

// TestKeyPanelTabCells: Tab and Shift+Tab go from cell to cell of the row,
// round, with the text selected; the row stays open and keeps its drafts.
func TestKeyPanelTabCells(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	p := &u.keyPanel
	d.openPanel()
	d.cursorTo("List", "F8", keySrcDefault)
	i := p.cursor
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.setText("Go UP")

	d.tab(false)
	if !p.edit.on || p.edit.cell != keyColArea || p.list.Renaming() || p.cursor != i {
		t.Fatalf("Tab in Command: editing %v cell %d, cursor %d", p.edit.on, p.edit.cell, p.cursor)
	}
	d.tab(false)
	if txt, sel := p.list.RenameText(); p.edit.cell != keyColKey || txt != "F8" || sel != txt {
		t.Fatalf("Tab in Area: cell %d, text %q selected %q", p.edit.cell, txt, sel)
	}
	d.tab(false)
	if txt, sel := p.list.RenameText(); p.edit.cell != keyColCommand || txt != "Go UP" || sel != txt {
		t.Fatalf("Tab in Key: cell %d, text %q selected %q", p.edit.cell, txt, sel)
	}
	d.tab(true)
	if p.edit.cell != keyColKey || p.cursor != i {
		t.Fatalf("Shift+Tab in Command: cell %d, cursor %d", p.edit.cell, p.cursor)
	}
	d.tab(true)
	d.tab(true)
	if txt, _ := p.list.RenameText(); p.edit.cell != keyColCommand || txt != "Go UP" {
		t.Fatalf("Shift+Tab round: cell %d, text %q", p.edit.cell, txt)
	}
	if lineOf(u.keys.list, key.NameF8, 0) != "Set TREE=toggle" {
		t.Fatal("Tab applied the row")
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.edit.on || lineOf(u.keys.list, key.NameF8, 0) != "Set TREE=toggle" {
		t.Fatalf("Esc: editing %v", p.edit.on)
	}
}

// TestKeyPanelClickBehindText: a click into the editor behind the text
// ends the selection and puts the caret at the end.
func TestKeyPanelClickBehindText(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	p := &u.keyPanel
	d.openPanel()
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameF2, 0)
	d.settleFocus()
	if txt, sel := p.list.RenameText(); sel != txt {
		t.Fatalf("F2: text %q selected %q", txt, sel)
	}
	pt := d.cellAt(p.cursor, keyColCommand)
	pt.X += float32(p.list.Columns[keyColCommand].Width)/2 - 20
	d.clickMods(pt, 0, false)
	d.frame()
	if txt, sel := p.list.RenameText(); !p.list.Renaming() || sel != "" || txt != "Set TREE=toggle" {
		t.Fatalf("click behind the text: renaming %v, text %q selected %q", p.list.Renaming(), txt, sel)
	}
	d.typeText("X")
	if txt, _ := p.list.RenameText(); txt != "Set TREE=toggleX" {
		t.Fatalf("typed at the caret: %q", txt)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
}

// TestKeyPanelOwnKeys: the keys of the panel come from section "keys": a
// removed key does nothing, an own key runs its action, the menu shows
// it; the panel changes its own keys, with the fixed keys and Keymap only.
func TestKeyPanelOwnKeys(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1, "keys": {"F2": null, "Ctrl+E": "Keymap EDIT"}}`)
	u := d.u
	p := &u.keyPanel
	d.openPanel()
	rows := panelRows(u)
	if !hasRow(rows, "Keys", "Ctrl+E", "Keymap EDIT", keySrcFile) || !hasRow(rows, "Keys", "F2", "Keymap EDIT", keySrcRemoved) || !hasRow(rows, "Keys", "Ins", "Keymap ADD", keySrcDefault) {
		t.Fatal("no Keys rows")
	}
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameF2, 0)
	d.settleFocus()
	if p.edit.on {
		t.Fatal("the removed F2 edits")
	}
	d.key("E", key.ModShortcut)
	d.settleFocus()
	if !p.edit.on || !p.list.Renaming() {
		t.Fatal("Ctrl+E does not edit")
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()

	d.key(key.NameF10, key.ModShift)
	d.settleFocus()
	if !u.menu.IsOpen() {
		t.Fatal("Shift+F10: no menu")
	}
	if items := u.menu.Menu(0).Items; items[0].Shortcut != "Enter" || items[1].Shortcut != "Ctrl+E" || items[4].Shortcut != "Ctrl+R" {
		t.Fatalf("menu keys %q %q %q", items[0].Shortcut, items[1].Shortcut, items[4].Shortcut)
	}
	u.menu.Close()
	d.settleFocus()

	// Reset moves from Ctrl+R to Ctrl+Shift+R in the panel itself.
	d.cursorTo("Keys", "Ctrl+R", keySrcDefault)
	d.key("E", key.ModShortcut)
	d.settleFocus()
	d.key(key.NameHome, 0)
	d.key(key.NameLeftArrow, 0)
	d.settleFocus()
	d.setText("Ctrl+Shift+R")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if p.edit.on || lineOf(u.keys.keys, "R", key.ModShortcut) != "" || lineOf(u.keys.keys, "R", key.ModShortcut|key.ModShift) != "Keymap RESET" {
		t.Fatalf("Reset not moved: editing %v, error %q", p.edit.on, p.list.RenameError())
	}
	d.cursorTo("Keys", "F2", keySrcRemoved)
	d.key("R", key.ModShortcut)
	d.settleFocus()
	if lineOf(u.keys.keys, key.NameF2, 0) != "" {
		t.Fatal("the old Ctrl+R still resets")
	}
	d.key("R", key.ModShortcut|key.ModShift)
	d.settleFocus()
	if lineOf(u.keys.keys, key.NameF2, 0) != "Keymap EDIT" {
		t.Fatal("Ctrl+Shift+R did not reset F2")
	}
	if v, ok := savedSection(t, u, "keys")["Ctrl+Shift+R"]; !ok || v == nil || *v != "Keymap RESET" {
		t.Errorf("saved keys: %v %v", v, ok)
	}

	// A fixed key, and a command other than Keymap.
	d.cursorTo("Keys", "Ctrl+E", keySrcFile)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.key(key.NameHome, 0)
	d.key(key.NameLeftArrow, 0)
	d.settleFocus()
	d.setText("Down")
	d.key(key.NameReturn, 0)
	d.frame()
	if p.edit.cell != keyColKey || !strings.Contains(p.list.RenameError(), "fixed in the key panel") {
		t.Fatalf("Down: cell %d, error %q", p.edit.cell, p.list.RenameError())
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.toArea()
	d.key("K", 0)
	d.key(key.NameReturn, 0)
	d.frame()
	if p.edit.cell != keyColCommand || !strings.Contains(p.list.RenameError(), "only Keymap, Toolbars and Settings commands") {
		t.Fatalf("to Keys: cell %d, error %q", p.edit.cell, p.list.RenameError())
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if lineOf(u.keys.list, key.NameF8, 0) != "Set TREE=toggle" {
		t.Fatal("F8 moved")
	}

	// Without the panel the actions have nothing to do.
	u.closeSettingsPanel(layout.Context{})
	d.settleFocus()
	x := cmdTarget{p: u.pane(u.ws.Active)}
	if !u.commandDisabled(x, "Keymap EDIT") || !u.commandDisabled(x, "Keymap MENU") || u.commandDisabled(x, "Keymap") {
		t.Fatal("Keymap EDIT, MENU without the panel")
	}
	u.runReported(layout.Context{}, x, "Keymap EDIT")
	d.frame()
	if u.dlg.IsOpen() || p.edit.on {
		t.Fatalf("Keymap EDIT without the panel: dialog %q", u.dlg.Text)
	}
}

// TestKeyPanelCaptureLocked: while a key is recorded the panel takes no
// clicks (rows, header, right click) and the key still reaches the
// recorder; a click outside the panel cancels the recording.
func TestKeyPanelCaptureLocked(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	p := &u.keyPanel
	d.openPanel()
	d.cursorTo("List", "F8", keySrcDefault)
	i, sortCol, sortDesc := p.cursor, p.sortCol, p.sortDesc
	// Where the row above, its cells and the header were before (the
	// table scrolls to the cursor, so that row is in view).
	j := i - 1
	keyCell, cmdCell := d.cellAt(j, keyColKey), d.cellAt(j, keyColCommand)
	header := f32.Pt(tableLeft(u)+100, tableTop(u, 0)+float32(u.th.RowHeight)/2)
	d.key(key.NameReturn, 0)
	if p.mode != keyCapture {
		t.Fatal("Enter does not record")
	}
	// The capture view: what to press, the key now, how to cancel.
	if hs := u.keyPanelHints(); len(hs) != 3 || hs[0].text != `Press the new key for "Set TREE=toggle" (List).` || hs[1].text != "Now: F8" || hs[2].text != "Esc cancels." {
		t.Fatalf("capture lines %v", hs)
	}

	d.clickMods(keyCell, 0, false)
	d.click(cmdCell)
	d.click(cmdCell)
	d.clickMods(keyCell, 0, true)
	d.clickMods(header, 0, false)
	d.settleFocus()
	if p.mode != keyCapture || p.cursor != i || p.edit.on || u.menu.IsOpen() || p.sortCol != sortCol || p.sortDesc != sortDesc {
		t.Fatalf("clicks while recording: mode %d, cursor %d (want %d), editing %v, menu %v, sort %d %v",
			p.mode, p.cursor, i, p.edit.on, u.menu.IsOpen(), p.sortCol, p.sortDesc)
	}
	d.key("J", key.ModCtrl|key.ModAlt)
	d.settleFocus()
	if p.mode != keyView || lineOf(u.keys.list, "J", key.ModCtrl|key.ModAlt) != "Set TREE=toggle" {
		t.Fatalf("the key after the clicks: mode %d", p.mode)
	}

	// The tree is away while the panel is open (M7d4d): showing it does
	// not end the recording, and nothing beside the panel takes a click.
	d.cursorTo("List", "Ctrl+Alt+J", keySrcFile)
	d.key(key.NameReturn, 0)
	if p.mode != keyCapture {
		t.Fatal("Enter does not record")
	}
	u.tree.show = true
	d.settleFocus()
	if p.mode != keyCapture || u.treeVisible() {
		t.Fatalf("showing the tree: mode %d, tree visible %v", p.mode, u.treeVisible())
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.mode != keyView || lineOf(u.keys.list, "J", key.ModCtrl|key.ModAlt) != "Set TREE=toggle" {
		t.Fatalf("Esc: mode %d", p.mode)
	}

	// × is the one thing to click: it closes the panel, which cancels.
	d.openPanel()
	d.cursorTo("List", "Ctrl+Alt+J", keySrcFile)
	d.key(key.NameReturn, 0)
	if p.mode != keyCapture {
		t.Fatal("Enter does not record")
	}
	pad, bar := float32(u.th.Pad), float32(u.th.BarHeight)
	d.click(f32.Pt(1000-pad-bar/2, pad+bar/2))
	d.settleFocus()
	if p.show || p.mode != keyView {
		t.Fatalf("×: shown %v, mode %d", p.show, p.mode)
	}
}

// TestKeyPanelBackToDefault: a key changed back to its default line, or
// moved onto a key whose default runs its line, leaves no entry in
// keymap.json; the row is a default row again.
func TestKeyPanelBackToDefault(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1, "list": {"Ctrl+Q": "Go UP", "Backspace": null}}`)
	u := d.u
	d.openPanel()
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.editLine("Go UP")
	if l := savedSection(t, u, "list")["F8"]; l == nil || *l != "Go UP" {
		t.Fatalf("saved F8: %v", l)
	}
	d.cursorTo("List", "F8", keySrcFile)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.editLine("set  tree=TOGGLE") // the default, spelled otherwise
	if _, ok := savedSection(t, u, "list")["F8"]; ok {
		t.Error("F8 back to its default stays in the file")
	}
	if !hasRow(panelRows(u), "List", "F8", "Set TREE=toggle", keySrcDefault) {
		t.Error("F8 is no default row")
	}

	// Ctrl+Q (Go UP) moved onto Backspace, whose default is Go UP.
	d.cursorTo("List", "Ctrl+Q", keySrcFile)
	d.key(key.NameReturn, 0)
	d.key(key.NameDeleteBackward, 0)
	d.settleFocus()
	s := savedSection(t, u, "list")
	if _, ok := s["Backspace"]; ok {
		t.Errorf("Backspace stays in the file: %v", s)
	}
	if _, ok := s["Ctrl+Q"]; ok {
		t.Errorf("Ctrl+Q stays in the file: %v", s)
	}
	if lineOf(u.keys.list, key.NameDeleteBackward, 0) != "Go UP" || !hasRow(panelRows(u), "List", "Backspace", "Go UP", keySrcDefault) {
		t.Error("Backspace is not its default")
	}
}
