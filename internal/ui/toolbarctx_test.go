package ui

import (
	"encoding/json"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

// hideToolbars has a hidden toolbar between two shown ones, one without a
// name and one that cannot be read; the buttons make folders.
const hideToolbars = `{"version": 1, "toolbars": [
	{"name": "A", "buttons": [{"text": "One", "command": "CreateFolder NAME=one"}]},
	{"name": "B", "hidden": true, "buttons": [{"text": "Two", "command": "CreateFolder NAME=two"}]},
	{"name": 3},
	{"buttons": [
		{"text": "Three", "command": "CreateFolder NAME=three"},
		{"text": "Four", "command": "CreateFolder NAME=four"}
	]}
]}`

// shownBarNames returns the first button of each toolbar in the window.
func shownBarNames(u *Window) []string {
	var out []string
	for _, tv := range u.toolbars {
		out = append(out, tv.def.Buttons[0].Text)
	}
	return out
}

// savedHidden returns the field hidden of each toolbar of the saved file.
func savedHidden(t *testing.T, u *Window) []bool {
	t.Helper()
	var bars []struct {
		Hidden bool `json:"hidden"`
	}
	if err := json.Unmarshal(savedToolbars(t, u)["toolbars"], &bars); err != nil {
		t.Fatal(err)
	}
	var out []bool
	for _, b := range bars {
		out = append(out, b.Hidden)
	}
	return out
}

// TestToolbarHidden: a hidden toolbar stays out of the window but in the
// panel, marked; saving keeps it hidden; an Alt-drag onto the toolbar
// after it lands there, not in the hidden one.
func TestToolbarHidden(t *testing.T) {
	d := toolPanelDriver(t, hideToolbars)
	u := d.u
	if got := shownBarNames(u); !slices.Equal(got, []string{"One", "Three"}) {
		t.Fatalf("shown %q", got)
	}
	rows := u.toolPanelRows()
	k := slices.IndexFunc(rows, func(r toolRow) bool { return r.kind == toolKindToolbar && r.name == "B" })
	if k < 0 || !rows[k].hidden || rows[k].cell(toolColKind) != "Toolbar (hidden)" {
		t.Fatalf("panel row B %+v", rows[k])
	}
	if !slices.ContainsFunc(toolDetails(rows[k]), func(td toolDetail) bool { return td.label == "Hidden" }) {
		t.Error("no Hidden in the details")
	}

	d.altDrag(d.barPoint(0, "One", 0.5), d.barPoint(1, "Four", 0.8), key.ModAlt, true)
	// A is empty now and leaves the window.
	if got := shownBarNames(u); len(got) != 1 || !slices.Equal(barLabelsOf(u, 0), []string{"Three", "Four", "One"}) {
		t.Fatalf("shown %q, toolbar 4 %q", got, barLabelsOf(u, 0))
	}
	if got := savedBarTexts(t, u, 1); !slices.Equal(got, []string{"Two"}) {
		t.Errorf("hidden toolbar %q", got)
	}
	if got := savedHidden(t, u); !slices.Equal(got, []bool{false, true, false, false}) {
		t.Errorf("saved hidden %v", got)
	}
}

// TestToolbarCommand: Toolbar NAME=… toggles or sets the toolbars of that
// name, in any case, and saves them; an unknown name is greyed and an
// error; while the panel edits it is greyed.
func TestToolbarCommand(t *testing.T) {
	d := toolPanelDriver(t, hideToolbars)
	u := d.u
	d.run("Toolbar NAME=b")
	if got := shownBarNames(u); !slices.Equal(got, []string{"One", "Two", "Three"}) {
		t.Fatalf("after toggle B %q", got)
	}
	d.run("Toolbar NAME=A SHOW=off")
	d.run("Toolbar NAME=A SHOW=off")
	if got := shownBarNames(u); !slices.Equal(got, []string{"Two", "Three"}) {
		t.Fatalf("after A off %q", got)
	}
	if got := savedHidden(t, u); !slices.Equal(got, []bool{true, false, false, false}) {
		t.Errorf("saved hidden %v", got)
	}
	d.run("Toolbar NAME=A SHOW=on")
	if got := shownBarNames(u); !slices.Equal(got, []string{"One", "Two", "Three"}) {
		t.Fatalf("after A on %q", got)
	}

	x := u.toolbarTarget()
	if !u.commandDisabled(x, "Toolbar NAME=nope") {
		t.Error("unknown name not greyed")
	}
	if err := u.runCommandOn(d.gtx(), x, "Toolbar NAME=nope", nil); err == nil {
		t.Error("unknown name ran")
	}

	d.openToolPanel()
	d.toolCursorTo("A")
	d.click(d.toolRowAt("One", 0.5))
	d.toolEdit()
	if !u.commandDisabled(x, "Toolbar NAME=A") {
		t.Error("not greyed while editing")
	}
	if err := u.runCommandOn(d.gtx(), x, "Toolbar NAME=A", nil); err == nil {
		t.Error("ran while editing")
	}
	if got := shownBarNames(u); !slices.Equal(got, []string{"One", "Two", "Three"}) {
		t.Fatalf("changed while editing %q", got)
	}
}

// TestToolbarContextMenu: a right click on a button or on the free part of
// a toolbar opens the list of the toolbars with checks; a click hides or
// shows one; "Toolbars..." opens the panel. With a file that cannot be read
// the checks are greyed.
func TestToolbarContextMenu(t *testing.T) {
	d := toolPanelDriver(t, hideToolbars)
	u := d.u
	d.press(d.barPoint(0, "One", 0.5), pointer.ButtonSecondary)
	if got := d.menuLabels(0); !slices.Equal(got, []string{"Edit...", "Duplicate", "Remove", "-", "A", "B", "Toolbar 4", "-", "Position", "Same row", "Align", "Toolbars..."}) {
		t.Fatalf("menu %q", got)
	}
	if !d.menuItem(0, "A").Checked || d.menuItem(0, "B").Checked || !d.menuItem(0, "Toolbar 4").Checked {
		t.Error("checks")
	}
	d.choose(0, "B")
	if got := shownBarNames(u); !slices.Equal(got, []string{"One", "Two", "Three"}) {
		t.Fatalf("after B %q", got)
	}

	// The free part right of the buttons.
	r := u.barRects[2]
	d.press(f32.Pt(float32(r.Max.X-5), float32(r.Min.Y+r.Dy()/2)), pointer.ButtonSecondary)
	if got := d.menuLabels(0); !slices.Equal(got, []string{"A", "B", "Toolbar 4", "-", "Position", "Same row", "Align", "Toolbars..."}) {
		t.Fatalf("menu of the free part %q", got)
	}
	d.choose(0, "Toolbar 4")
	if got := shownBarNames(u); !slices.Equal(got, []string{"One", "Two"}) {
		t.Fatalf("after Toolbar 4 %q", got)
	}
	if got := savedHidden(t, u); !slices.Equal(got, []bool{false, false, false, true}) {
		t.Errorf("saved hidden %v", got)
	}

	d.press(d.barPoint(0, "One", 0.5), pointer.ButtonSecondary)
	d.choose(0, "Toolbars...")
	if !u.toolPanel.show {
		t.Error("the panel did not open")
	}

	// A file that cannot be read: the default toolbars, checks greyed.
	d = toolPanelDriver(t, `{"version": 1,`)
	d.press(d.barPoint(0, d.u.toolbars[0].def.Buttons[0].Text, 0.5), pointer.ButtonSecondary)
	if it := d.menuItem(0, "Files"); !it.Disabled {
		t.Error("check not greyed")
	}
	if !d.menuItem(0, "Edit...").Disabled || !d.menuItem(0, "Remove").Disabled {
		t.Error("Edit or Remove not greyed")
	}
}

// buttonToolbars has a bad button before the good ones of A, a menu and a
// split button, and a hidden toolbar before C.
const buttonToolbars = `{"version": 1, "toolbars": [
	{"name": "A", "buttons": [
		{"text": "Bad", "command": "Foo"},
		{"text": "One", "command": "CreateFolder NAME=one"},
		{"text": "Go", "menu": [
			{"text": "X", "command": "CreateFolder NAME=x"},
			{"text": "Y", "command": "CreateFolder NAME=y"}
		]},
		{"text": "Split", "command": "CreateFolder NAME=s", "menu": [{"text": "Z", "command": "CreateFolder NAME=z"}]}
	]},
	{"name": "B", "hidden": true, "buttons": [{"text": "Two", "command": "CreateFolder NAME=two"}]},
	{"name": "C", "buttons": [
		{"text": "Three", "command": "CreateFolder NAME=three"},
		{"text": "Four", "command": "CreateFolder NAME=four"}
	]}
]}`

// rightClickButton opens the menu of a right click on button text of shown
// toolbar j.
func (d *uiDriver) rightClickButton(j int, text string) {
	d.t.Helper()
	d.press(d.barPoint(j, text, 0.5), pointer.ButtonSecondary)
	if got := d.menuLabels(0); len(got) < 3 || got[0] != "Edit..." || got[1] != "Duplicate" || got[2] != "Remove" {
		d.t.Fatalf("menu of %q: %q", text, got)
	}
}

// confirmRemove answers the open question with Remove (left of Cancel).
func (d *uiDriver) confirmRemove() {
	d.t.Helper()
	d.dialogIs("Toolbars")
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.settleFocus()
}

// TestToolbarButtonEdit:"Edit..." on a button opens the panel with the
// cursor on it, editing; a filter that hides it is cleared; Esc leaves the
// cursor there. A right click on the arrow of a split button is one on it.
func TestToolbarButtonEdit(t *testing.T) {
	d := toolPanelDriver(t, buttonToolbars)
	u := d.u
	p := &u.toolPanel
	d.rightClickButton(1, "Three")
	d.choose(0, "Edit...")
	d.settleFocus()
	if r, _ := p.cursorRow(); !p.show || r.label() != "Three" || !p.edit.on || !p.edit.active {
		t.Fatalf("shown %v, cursor %q, editing %v, focused %v (note %q)", p.show, r.label(), p.edit.on, p.edit.active, errStr(p.note))
	}
	d.setText("Three3")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if got := barLabelsOf(u, 1); !slices.Equal(got, []string{"Three3", "Four"}) {
		t.Fatalf("after editing %q", got)
	}

	// With a filter that hides the button; Esc keeps the cursor on it.
	p.filter.Set("Four")
	p.refilter()
	d.frame()
	a := u.toolbars[0].bar.ArrowRect(slices.IndexFunc(u.toolbars[0].def.Buttons, func(b toolButton) bool { return b.Text == "Split" }))
	d.press(f32.Pt(float32((a.Min.X+a.Max.X)/2), float32(a.Dy()/2)), pointer.ButtonSecondary)
	d.choose(0, "Edit...")
	d.settleFocus()
	if r, _ := p.cursorRow(); r.label() != "Split" || !p.edit.on || p.filter.Text() != "" {
		t.Fatalf("cursor %q, editing %v, filter %q", r.label(), p.edit.on, p.filter.Text())
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if r, _ := p.cursorRow(); r.label() != "Split" || p.edit.on {
		t.Fatalf("after Esc cursor %q, editing %v", r.label(), p.edit.on)
	}

	// While the panel edits, Edit and Remove are greyed.
	d.toolEdit()
	d.rightClickButton(0, "One")
	if !d.menuItem(0, "Edit...").Disabled || !d.menuItem(0, "Remove").Disabled {
		t.Error("not greyed while editing")
	}
}

// TestToolbarButtonRemove: "Remove" asks; Cancel keeps the button, Remove
// removes the right one, past a bad button the toolbar does not show; a
// menu is asked with its items; while a sequence runs it is greyed, and a
// sequence started while asking keeps the button.
func TestToolbarButtonRemove(t *testing.T) {
	d := toolPanelDriver(t, buttonToolbars)
	u := d.u
	d.rightClickButton(0, "One")
	d.choose(0, "Remove")
	d.dialogIs("Toolbars")
	if want := `Remove button "One"?`; u.dlg.Text != want {
		t.Errorf("text %q", u.dlg.Text)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if got := barLabelsOf(u, 0); u.dlg.IsOpen() || !slices.Equal(got, []string{"One", "Go", "Split"}) {
		t.Fatalf("Cancel: %q", got)
	}
	d.rightClickButton(0, "One")
	d.choose(0, "Remove")
	d.confirmRemove()
	if got := savedBarTexts(t, u, 0); !slices.Equal(got, []string{"Bad", "Go", "Split"}) {
		t.Fatalf("after Remove %q", got)
	}
	if got := barLabelsOf(u, 0); !slices.Equal(got, []string{"Go", "Split"}) {
		t.Fatalf("toolbar after Remove %q", got)
	}

	d.rightClickButton(0, "Go")
	d.choose(0, "Remove")
	d.dialogIs("Toolbars")
	if want := `Remove menu "Go" and its 2 items?`; u.dlg.Text != want {
		t.Errorf("text %q", u.dlg.Text)
	}
	// A sequence starts while asking: nothing is removed.
	u.seqs = append(u.seqs, &cmdSeq{state: seqRunning}) // stays put in frames
	d.confirmRemove()
	if got := savedBarTexts(t, u, 0); !slices.Equal(got, []string{"Bad", "Go", "Split"}) {
		t.Fatalf("removed while a sequence runs %q", got)
	}
	d.rightClickButton(0, "Go")
	if !d.menuItem(0, "Remove").Disabled || d.menuItem(0, "Edit...").Disabled {
		t.Error("while a sequence runs: Remove not greyed or Edit greyed")
	}
	d.key(key.NameEscape, 0)
	u.seqs = nil
	d.frame()

	// C behind the hidden toolbar B.
	d.rightClickButton(1, "Four")
	d.choose(0, "Remove")
	d.confirmRemove()
	if got := savedBarTexts(t, u, 2); !slices.Equal(got, []string{"Three"}) {
		t.Fatalf("C after Remove %q", got)
	}
	if got := savedBarTexts(t, u, 1); !slices.Equal(got, []string{"Two"}) {
		t.Errorf("hidden B %q", got)
	}
}

// TestToolPanelShown: in the panel "Shown" in the menu of a row and
// Toolbars SHOW show or hide the toolbar of the cursor row.
func TestToolPanelShown(t *testing.T) {
	d := toolPanelDriver(t, hideToolbars)
	u := d.u
	d.openToolPanel()
	d.toolCursorTo("Two")
	d.run("Toolbars SHOW")
	if got := shownBarNames(u); !slices.Equal(got, []string{"One", "Two", "Three"}) {
		t.Fatalf("after SHOW on Two %q", got)
	}
	d.toolCursorTo("A")
	d.key(key.NameF10, key.ModShift)
	if !d.menuItem(0, "Shown").Checked {
		t.Error("A not checked")
	}
	d.choose(0, "Shown")
	if got := shownBarNames(u); !slices.Equal(got, []string{"Two", "Three"}) {
		t.Fatalf("after Shown on A %q", got)
	}
	if r, _ := u.toolPanel.cursorRow(); r.name != "A" || !r.hidden {
		t.Errorf("cursor on %q hidden %v", r.name, r.hidden)
	}
	// A problem outside the toolbars has no toolbar.
	d.toolCursorTo("Toolbar 3")
	if _, err := u.toolCursorBar("SHOW"); err != errToolOutside {
		t.Errorf("unreadable toolbar: %v", err)
	}
}
