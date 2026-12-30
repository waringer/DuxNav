package ui

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/config"
)

// toolCursorTo puts the cursor of the panel "Toolbars" on the row labelled
// label.
func (d *uiDriver) toolCursorTo(label string) {
	d.t.Helper()
	p := &d.u.toolPanel
	k := slices.IndexFunc(p.shown, func(i int) bool { return p.rows[i].label() == label })
	if k < 0 {
		d.t.Fatalf("no row %q", label)
	}
	p.setCursor(k)
	d.frame()
}

// toolEdit edits the cursor row with F2 and waits for the first field to
// have the focus.
func (d *uiDriver) toolEdit() {
	d.t.Helper()
	d.key(key.NameF2, 0)
	d.settleFocus()
	if ed := &d.u.toolPanel.edit; !ed.on || !ed.active {
		d.t.Fatalf("F2: editing %v, field focused %v (note %q)", ed.on, ed.active, errStr(d.u.toolPanel.note))
	}
}

// toolTab goes on to the next field.
func (d *uiDriver) toolTab() {
	d.t.Helper()
	d.key(key.NameTab, 0)
	d.settleFocus()
}

// toolField returns the field being edited.
func (d *uiDriver) toolField() *toolField {
	ed := &d.u.toolPanel.edit
	if !ed.on {
		d.t.Fatal("not editing")
	}
	return ed.fields[ed.cur]
}

// barButton returns the button of the first toolbar shown labelled label.
func barButton(u *Window, label string) (toolButton, bool) {
	if len(u.toolbars) == 0 {
		return toolButton{}, false
	}
	for _, b := range u.toolbars[0].def.Buttons {
		if b.label() == label {
			return b, true
		}
	}
	return toolButton{}, false
}

// savedToolbars waits for toolbars.json to be written and returns it.
func savedToolbars(t *testing.T, u *Window) map[string]json.RawMessage {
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
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	return m
}

// savedButtons returns the buttons of toolbar i of a saved toolbars.json.
func savedButtons(t *testing.T, m map[string]json.RawMessage, i int) []json.RawMessage {
	t.Helper()
	var bars []json.RawMessage
	if err := json.Unmarshal(m["toolbars"], &bars); err != nil {
		t.Fatal(err)
	}
	var tb struct{ Buttons []json.RawMessage }
	if err := json.Unmarshal(bars[i], &tb); err != nil {
		t.Fatal(err)
	}
	return tb.Buttons
}

// compactJSON returns s without white space.
func compactJSON(t *testing.T, s []byte) string {
	t.Helper()
	var b bytes.Buffer
	if err := json.Compact(&b, s); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// TestToolEditText: F2 edits the cursor row; Enter applies the text, the
// toolbar shows it at once, the file is saved, the cursor stays on the row
// and the table gets the focus. The unknown field, the toolbar and the
// button that cannot be read are saved as written.
func TestToolEditText(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	d.toolCursorTo("Copy")
	d.toolEdit()
	if f := d.toolField(); f.name != toolFieldText || f.editor.Text() != "Copy" {
		t.Fatalf("first field %s %q", f.name, f.editor.Text())
	}
	d.setText("Kopie")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if p.edit.on || !p.focused {
		t.Fatalf("Enter: editing %v, table focused %v", p.edit.on, p.focused)
	}
	if _, ok := barButton(u, "Kopie"); !ok {
		t.Fatal("the toolbar does not show the new text")
	}
	if r, _ := p.cursorRow(); r.label() != "Kopie" {
		t.Errorf("cursor on %q", r.label())
	}
	m := savedToolbars(t, u)
	bs := savedButtons(t, m, 0)
	if got := compactJSON(t, bs[0]); got != `{"text":"Kopie","icon":"tabler:copy","tip":"Copy it","command":"Copy"}` {
		t.Errorf("saved %s", got)
	}
	// Kept as written.
	if got := compactJSON(t, bs[5]); got != `{"text":"Odd","colour":1}` {
		t.Errorf("Odd saved as %s", got)
	}
	var bars []json.RawMessage
	if err := json.Unmarshal(m["toolbars"], &bars); err != nil || len(bars) != 2 || compactJSON(t, bars[1]) != `{"name":3}` {
		t.Errorf("toolbars %s (%v)", m["toolbars"], err)
	}
	if string(m["extra"]) != "1" || string(m["version"]) != "2" {
		t.Errorf("extra %s, version %s", m["extra"], m["version"])
	}
}

// TestToolEditCommand: Enter in Command makes a new line, Ctrl+Enter
// applies the lines without the blank ones; a bad line stays in the field
// with the reason and changes nothing.
func TestToolEditCommand(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	d.toolCursorTo("Split")
	d.toolEdit()
	for range 3 { // Text, Icon, Tip
		d.toolTab()
	}
	if f := d.toolField(); f.name != toolFieldCommand || f.editor.Text() != "Go UP\nGo BACK" {
		t.Fatalf("field %s %q", f.name, f.editor.Text())
	}
	d.setText("Go BACK")
	d.key(key.NameReturn, 0)
	d.key(key.NameReturn, 0)
	d.typeText("Keymap")
	if !p.edit.on || d.toolField().editor.Text() != "Go BACK\n\nKeymap" {
		t.Fatalf("Enter: editing %v, %q", p.edit.on, d.toolField().editor.Text())
	}
	d.key(key.NameReturn, key.ModShortcut)
	d.settleFocus()
	if p.edit.on {
		t.Fatal("Ctrl+Enter did not apply")
	}
	if b, _ := barButton(u, "Split"); !slices.Equal(b.Command, cmdLines{"Go BACK", "Keymap"}) {
		t.Fatalf("command %q", b.Command)
	}
	saved := savedButtons(t, savedToolbars(t, u), 0)[3]

	d.toolEdit()
	for range 3 {
		d.toolTab()
	}
	d.setText("Go UP\nFoo")
	d.key(key.NameReturn, key.ModShortcut)
	d.settleFocus()
	if f := d.toolField(); !strings.HasPrefix(errStr(f.err), "line 2: ") || !p.edit.on {
		t.Fatalf("bad line: editing %v, error %q", p.edit.on, errStr(f.err))
	}
	if b, _ := barButton(u, "Split"); !slices.Equal(b.Command, cmdLines{"Go BACK", "Keymap"}) {
		t.Fatalf("changed to %q", b.Command)
	}
	if got := savedButtons(t, savedToolbars(t, u), 0)[3]; !bytes.Equal(got, saved) {
		t.Errorf("saved %s", got)
	}
}

// A menu item with a command has a Tip field, which is saved; a submenu
// has none.
func TestToolEditItemTip(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	if got := toolFieldNames(p.rows[slices.IndexFunc(p.rows, func(r toolRow) bool { return r.label() == "More" })]); slices.Contains(got, toolFieldTip) {
		t.Fatalf("submenu fields %q", got)
	}
	d.toolCursorTo("Here")
	d.toolEdit()
	d.toolTab()
	d.toolTab()
	if f := d.toolField(); f.name != toolFieldTip {
		t.Fatalf("third field %s", f.name)
	}
	d.setText("Up one")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if p.edit.on {
		t.Fatalf("Enter did not apply: %q", errStr(d.toolField().err))
	}
	if b, _ := barButton(u, "Go"); b.Menu[0].Tip != "Up one" {
		t.Fatalf("Here %+v", b.Menu[0])
	}
	if got := compactJSON(t, savedButtons(t, savedToolbars(t, u), 0)[2]); !strings.Contains(got, `"tip":"Up one"`) {
		t.Errorf("saved %s", got)
	}
}

// TestToolEditReject: a change that would make a good button bad stays in
// the field; Esc drops it and the fields applied before stay.
func TestToolEditReject(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	d.toolCursorTo("Go") // no icon
	d.toolEdit()
	d.key("A", key.ModCtrl)
	d.key(key.NameDeleteBackward, 0)
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if f := d.toolField(); !p.edit.on || !strings.Contains(errStr(f.err), "needs a text or an icon") {
		t.Fatalf("editing %v, error %q", p.edit.on, errStr(f.err))
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.edit.on || !p.focused {
		t.Fatalf("Esc: editing %v, table focused %v", p.edit.on, p.focused)
	}
	if _, ok := barButton(u, "Go"); !ok {
		t.Fatal("Go changed")
	}

	// Tab applies Text; Esc in Tip drops only the Tip.
	d.toolCursorTo("Copy")
	d.toolEdit()
	d.setText("C2")
	d.toolTab() // Icon
	d.toolTab() // Tip
	d.setText("new tip")
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if b, ok := barButton(u, "C2"); !ok || b.Tip != "Copy it" {
		t.Fatalf("after Esc: %+v %v", b, ok)
	}
}

// TestToolEditRepair: a button that is left out because of an item gets
// fixed there; it shows on the toolbar, and no row of it is an error.
func TestToolEditRepair(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	d.toolCursorTo("C")
	d.toolEdit()
	d.toolTab() // Icon
	d.toolTab() // Tip
	d.toolTab() // Command
	d.setText("Keymap")
	d.key(key.NameReturn, key.ModShortcut)
	d.settleFocus()
	if p.edit.on {
		t.Fatalf("not applied: %q", errStr(d.toolField().err))
	}
	if _, ok := barButton(u, "Bad"); !ok {
		t.Fatal("Bad is not on the toolbar")
	}
	for _, r := range p.rows {
		if (r.label() == "Bad" || r.label() == "C") && r.err != nil {
			t.Errorf("%s: %v", rowSig(r), r.err)
		}
	}
	if n := u.toolbarsState.errCount(); n != 3 {
		t.Errorf("%d errors", n)
	}
}

// TestToolEditReadOnly: an entry that cannot be read and a separator have
// no fields; with a file that cannot be read editing is off.
func TestToolEditReadOnly(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	p := &d.u.toolPanel
	d.openToolPanel()
	d.toolCursorTo("Odd")
	d.key(key.NameF2, 0)
	if p.edit.on || !strings.Contains(errStr(p.note), "cannot be read") {
		t.Errorf("Odd: editing %v, note %q", p.edit.on, errStr(p.note))
	}
	d.key(key.NameDownArrow, 0)
	if errStr(p.note) != "" {
		t.Errorf("note stays: %q", errStr(p.note))
	}
	d.toolCursorTo("") // the separator
	d.key(key.NameF2, 0)
	if p.edit.on || errStr(p.note) != "A separator has no fields." {
		t.Errorf("separator: editing %v, note %q", p.edit.on, errStr(p.note))
	}

	d = toolPanelDriver(t, `{"version": 1,`)
	p = &d.u.toolPanel
	d.openToolPanel()
	d.toolCursorTo("Copy")
	d.key(key.NameF2, 0)
	if p.edit.on || !strings.Contains(errStr(p.note), "editing is off") {
		t.Errorf("unreadable: editing %v, note %q", p.edit.on, errStr(p.note))
	}
}

// TestToolEditNoFile: without toolbars.json the first change writes the
// default toolbar with the change.
func TestToolEditNoFile(t *testing.T) {
	d := toolPanelDriver(t, "")
	u := d.u
	d.openToolPanel()
	d.toolCursorTo("Move")
	d.toolEdit()
	d.setText("Shift")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	bs := savedButtons(t, savedToolbars(t, u), 0)
	if len(bs) != len(defaultToolbars()[0].Buttons) || !strings.Contains(string(bs[1]), `"Shift"`) || !strings.Contains(string(bs[0]), `"Copy"`) {
		t.Fatalf("saved %s", bs)
	}
	if got := u.toolPanelPath(); !strings.HasSuffix(got, toolbarsFile) {
		t.Errorf("path %q", got)
	}
}

// toolRowPoint returns the window position of shown row i of the panel
// "Toolbars"; title, hint and filter rows are above the table.
func (d *uiDriver) toolRowPoint(i int) f32.Point {
	d.t.Helper()
	u, p := d.u, d.shownPage()
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	top, ok := p.list.RowTop(i, u.th, gtx)
	if !ok {
		d.t.Fatalf("row %d not visible", i)
	}
	pad := float32(u.th.Pad)
	table := float32(p.origin.Y + p.tableY)
	return f32.Pt(float32(p.origin.X)+pad+60, table+float32(top)+float32(u.th.RowHeight)/2)
}

// toolFieldPoint returns the window position of field k of a button being
// edited (Text, Icon, Tip, Command): they are at the bottom of the panel,
// Command three lines high, without error rows.
func (d *uiDriver) toolFieldPoint(k int) f32.Point {
	u := d.u
	pad, rowH := float32(u.th.Pad), float32(u.th.BarHeight)
	bottom := 600 - pad
	y := bottom - (3*rowH + 2) - float32(3-k)*(rowH+2) + rowH/2
	return f32.Pt(float32(u.toolPanel.origin.X)+pad+90+40, y)
}

// TestToolEditMouse: a double click edits a row; a click into another
// field applies the one left; a click into the table applies the field
// and ends editing, unless the field cannot be applied.
func TestToolEditMouse(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	copyRow := slices.IndexFunc(p.shown, func(i int) bool { return p.rows[i].label() == "Copy" })
	d.doubleClick(d.toolRowPoint(copyRow), 0)
	d.settleFocus()
	if !p.edit.on || !p.edit.active {
		t.Fatalf("double click: editing %v, focused %v; cursor %d", p.edit.on, p.edit.active, p.cursor)
	}
	if r, _ := p.cursorRow(); r.label() != "Copy" {
		t.Fatalf("editing %q", r.label())
	}
	d.setText("C3")
	d.click(d.toolFieldPoint(2)) // Tip
	d.settleFocus()
	if p.edit.cur != 2 {
		t.Fatalf("click on Tip: field %d", p.edit.cur)
	}
	if _, ok := barButton(u, "C3"); !ok {
		t.Fatal("Text not applied by the click")
	}
	d.setText("T3")
	d.click(d.toolFieldPoint(1)) // Icon
	d.settleFocus()
	if b, _ := barButton(u, "C3"); p.edit.cur != 1 || b.Tip != "T3" {
		t.Fatalf("click on Icon: field %d, tip %q", p.edit.cur, b.Tip)
	}

	// A bad icon stays when the table is clicked; a good one is applied.
	d.setText("tabler:no-such-icon")
	goRow := slices.IndexFunc(p.shown, func(i int) bool { return p.rows[i].label() == "Go" })
	d.click(d.toolRowPoint(goRow))
	d.settleFocus()
	if !p.edit.on || p.edit.cur != 1 || errStr(d.toolField().err) == "" {
		t.Fatalf("bad icon: editing %v, field %d", p.edit.on, p.edit.cur)
	}
	if r, _ := p.cursorRow(); r.label() != "C3" {
		t.Errorf("cursor moved to %q", r.label())
	}
	d.setText("tabler:pencil")
	d.clickMods(d.toolRowPoint(goRow), 0, false) // not a double click
	d.settleFocus()
	if p.edit.on || !p.focused {
		t.Fatalf("good icon: editing %v, table focused %v", p.edit.on, p.focused)
	}
	if b, _ := barButton(u, "C3"); b.Icon != "tabler:pencil" {
		t.Errorf("icon %q", b.Icon)
	}
	if r, _ := p.cursorRow(); r.label() != "Go" {
		t.Errorf("cursor on %q", r.label())
	}
}

// TestToolEditClickBehindText: a field takes clicks over its whole width,
// not only on its text; the caret goes to the end.
func TestToolEditClickBehindText(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	p := &d.u.toolPanel
	d.openToolPanel()
	d.toolCursorTo("Copy")
	d.toolEdit()
	d.setText("C")
	d.toolTab() // Icon
	d.toolTab() // Tip
	if p.edit.cur != 2 {
		t.Fatalf("field %d after two Tabs", p.edit.cur)
	}
	pt := d.toolFieldPoint(0)
	pt.X = 1000 - float32(d.u.th.Pad) - 10
	d.click(pt)
	d.settleFocus()
	if p.edit.cur != 0 {
		t.Fatalf("click behind the text: field %d, want 0 (Text)", p.edit.cur)
	}
	if _, col := d.toolField().editor.CaretPos(); col != 1 {
		t.Errorf("caret at column %d, want 1", col)
	}

	// Command is three lines high with one line of text: a click below it.
	pt.Y = 600 - float32(d.u.th.Pad) - 4
	d.clickMods(pt, 0, false) // not a double click
	d.settleFocus()
	if p.edit.cur != 3 {
		t.Fatalf("click below the command: field %d, want 3 (Command)", p.edit.cur)
	}
	if _, ok := barButton(d.u, "C"); !ok {
		t.Error("Text not applied by the click")
	}
}

// TestToolEditComments: a file with comments says that they are lost; once
// saved, it has none.
func TestToolEditComments(t *testing.T) {
	d := toolPanelDriver(t, "// mine\n"+panelToolbars)
	u := d.u
	d.openToolPanel()
	if !strings.Contains(u.toolPanelNote(), "comments") {
		t.Fatalf("note %q", u.toolPanelNote())
	}
	d.toolCursorTo("Copy")
	d.toolEdit()
	d.setText("K")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	savedToolbars(t, u)
	if n := u.toolPanelNote(); n != "" {
		t.Errorf("note %q", n)
	}
}
