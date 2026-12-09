package ui

import (
	"encoding/json"
	"slices"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

// rowMenuToolbars has A and B at the top, a hidden H, C at the bottom
// behind it and D at the top behind C.
const rowMenuToolbars = `{"version": 1, "toolbars": [
	{"name": "A", "buttons": [{"text": "One", "command": "CreateFolder NAME=one"}]},
	{"name": "B", "buttons": [{"text": "Two", "command": "CreateFolder NAME=two"}]},
	{"name": "H", "hidden": true, "buttons": [{"text": "Hid", "command": "CreateFolder NAME=h"}]},
	{"name": "C", "position": "bottom", "buttons": [{"text": "Three", "command": "CreateFolder NAME=three"}]},
	{"name": "D", "buttons": [{"text": "Four", "command": "CreateFolder NAME=four"}]}
]}`

// savedField returns field of each toolbar of the saved file; "-" where
// there is none.
func savedField(t *testing.T, u *Window, field string) []string {
	t.Helper()
	var bars []map[string]json.RawMessage
	if err := json.Unmarshal(savedToolbars(t, u)["toolbars"], &bars); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, b := range bars {
		v := "-"
		if raw, ok := b[field]; ok {
			if err := json.Unmarshal(raw, &v); err != nil {
				t.Fatal(err)
			}
		}
		out = append(out, v)
	}
	return out
}

// TestToolbarRowMenu: "Same row" and "Align" in the menu of a right click
// put the toolbar clicked on into the row before it and at the right, and
// back; "Same row" is grey where it would change nothing, unless it is set.
func TestToolbarRowMenu(t *testing.T) {
	d := toolPanelDriver(t, rowMenuToolbars)
	u := d.u
	d.press(d.barPoint(1, "Two", 0.5), pointer.ButtonSecondary)
	if it := d.menuItem(0, "Same row"); it.Disabled || it.Checked {
		t.Fatalf("Same row of B %+v", it)
	}
	d.choose(0, "Same row")
	if got := savedField(t, u, "row"); !slices.Equal(got, []string{"-", "same", "-", "-", "-"}) {
		t.Fatalf("row %q", got)
	}
	if r0, r1 := u.barRects[0], u.barRects[1]; r0.Min.Y != r1.Min.Y || r1.Min.X <= r0.Min.X {
		t.Fatalf("A %v, B %v not in one row", r0, r1)
	}

	d.press(d.barPoint(1, "Two", 0.5), pointer.ButtonSecondary)
	if !d.menuItem(0, "Same row").Checked {
		t.Error("Same row of B not checked")
	}
	d.choose(0, "Align")
	if !d.menuItem(1, "Left").Checked || d.menuItem(1, "Right").Checked {
		t.Error("checks of Align")
	}
	d.choose(1, "Right")
	if got := savedField(t, u, "align"); !slices.Equal(got, []string{"-", "right", "-", "-", "-"}) {
		t.Fatalf("align %q", got)
	}
	// At the right the free space goes to A, the last at the left.
	if r0, r1 := u.barRects[0], u.barRects[1]; !u.toolbars[1].bar.End || r1.Max.X != 1000 || r1.Dx() >= r0.Dx() {
		t.Fatalf("A %v, B %v: B not at the right", r0, r1)
	}

	// Back: both fields are gone.
	d.press(d.barPoint(1, "Two", 0.5), pointer.ButtonSecondary)
	d.choose(0, "Same row")
	d.press(d.barPoint(1, "Two", 0.5), pointer.ButtonSecondary)
	d.choose(0, "Align")
	if !d.menuItem(1, "Right").Checked {
		t.Error("Right of B not checked")
	}
	d.choose(1, "Left")
	if got := append(savedField(t, u, "row"), savedField(t, u, "align")...); slices.ContainsFunc(got, func(s string) bool { return s != "-" }) {
		t.Fatalf("row and align %q", got)
	}
	if u.barRects[1].Min.Y == u.barRects[0].Min.Y {
		t.Fatal("B still beside A")
	}

	// Grey: A is the first, C follows H at the top, D follows C at the
	// bottom.
	for _, c := range []struct {
		bar  int
		text string
	}{{0, "One"}, {2, "Three"}, {3, "Four"}} {
		d.press(d.barPoint(c.bar, c.text, 0.5), pointer.ButtonSecondary)
		if it := d.menuItem(0, "Same row"); !it.Disabled {
			t.Errorf("Same row of %s not grey", c.text)
		}
		d.key(key.NameEscape, 0)
	}
	// Set anyway: it can be cleared.
	d.run("Toolbar NAME=D ROW=same")
	d.press(d.barPoint(3, "Four", 0.5), pointer.ButtonSecondary)
	if it := d.menuItem(0, "Same row"); it.Disabled || !it.Checked {
		t.Fatalf("Same row of D set %+v", it)
	}
	d.choose(0, "Same row")
	if got := savedField(t, u, "row"); !slices.Equal(got, []string{"-", "-", "-", "-", "-"}) {
		t.Fatalf("row after clearing D %q", got)
	}
}

// TestToolbarRowPanel: Toolbars ROW and ALIGN and the menu of the panel
// change the toolbar of the cursor row; the kind column and the details
// show both; ROW=same is greyed where it would change nothing.
func TestToolbarRowPanel(t *testing.T) {
	d := toolPanelDriver(t, rowMenuToolbars)
	u := d.u
	x := u.toolbarTarget()
	if !u.commandDisabled(x, "Toolbars ALIGN=right") {
		t.Error("ALIGN not greyed without the panel")
	}
	d.openToolPanel()
	d.toolCursorTo("B")
	d.run("Toolbars ROW=same")
	d.run("Toolbars ALIGN=right")
	if got := savedField(t, u, "row"); !slices.Equal(got, []string{"-", "same", "-", "-", "-"}) {
		t.Fatalf("row %q", got)
	}
	if got := savedField(t, u, "align"); !slices.Equal(got, []string{"-", "right", "-", "-", "-"}) {
		t.Fatalf("align %q", got)
	}
	row := func(name string) toolRow {
		rows := u.toolPanelRows()
		k := slices.IndexFunc(rows, func(r toolRow) bool { return r.kind == toolKindToolbar && r.name == name })
		if k < 0 {
			t.Fatalf("no row %s", name)
		}
		return rows[k]
	}
	detail := func(r toolRow, label string) string {
		for _, td := range toolDetails(r) {
			if td.label == label {
				return td.value
			}
		}
		return ""
	}
	if r := row("B"); r.cell(toolColKind) != "Toolbar (same row, right)" ||
		detail(r, "Row") != "same as the toolbar before" || detail(r, "Align") != "right of its row" {
		t.Fatalf("row B %q, details %+v", r.cell(toolColKind), toolDetails(r))
	}

	// The menu of the cursor row.
	d.key(key.NameF10, key.ModShift)
	if !d.menuItem(0, "Same row").Checked {
		t.Error("Same row of B not checked in the panel")
	}
	d.choose(0, "Align")
	d.choose(1, "Left")
	if got := savedField(t, u, "align"); !slices.Equal(got, []string{"-", "-", "-", "-", "-"}) {
		t.Fatalf("align after the panel menu %q", got)
	}
	d.key(key.NameF10, key.ModShift)
	d.choose(0, "Same row")
	if got := savedField(t, u, "row"); !slices.Equal(got, []string{"-", "-", "-", "-", "-"}) {
		t.Fatalf("row after the panel menu %q", got)
	}

	// C cannot join H's row at the top: greyed.
	d.toolCursorTo("C")
	x = u.toolbarTarget()
	if !u.commandDisabled(x, "Toolbars ROW=same") || u.commandDisabled(x, "Toolbars ROW=new") {
		t.Error("ROW at C")
	}
	d.key(key.NameF10, key.ModShift)
	if !d.menuItem(0, "Same row").Disabled {
		t.Error("Same row of C not grey in the panel")
	}
	d.key(key.NameEscape, 0)
	// Set by Toolbar anyway: the details say it changes nothing.
	d.run("Toolbar NAME=C ROW=same")
	if r := row("C"); r.cell(toolColKind) != "Toolbar (bottom)" || detail(r, "Row") == "same as the toolbar before" || detail(r, "Row") == "" {
		t.Fatalf("row C %q, details %+v", r.cell(toolColKind), toolDetails(r))
	}
}

// TestToolbarRowCommand: Toolbar NAME=… ROW=… ALIGN=… changes all toolbars
// of the name without showing or hiding them; without a switch it still
// toggles.
func TestToolbarRowCommand(t *testing.T) {
	d := toolPanelDriver(t, `{"version": 1, "toolbars": [
		{"name": "A", "buttons": [{"text": "One", "command": "CreateFolder NAME=one"}]},
		{"name": "X", "buttons": [{"text": "Two", "command": "CreateFolder NAME=two"}]},
		{"name": "x", "hidden": true, "buttons": [{"text": "Hid", "command": "CreateFolder NAME=h"}]}
	]}`)
	u := d.u
	d.run("Toolbar NAME=x ROW=same ALIGN=right")
	if got := savedField(t, u, "row"); !slices.Equal(got, []string{"-", "same", "same"}) {
		t.Fatalf("row %q", got)
	}
	if got := savedField(t, u, "align"); !slices.Equal(got, []string{"-", "right", "right"}) {
		t.Fatalf("align %q", got)
	}
	if got := shownBarNames(u); !slices.Equal(got, []string{"One", "Two"}) {
		t.Fatalf("shown %q", got)
	}
	d.run("Toolbar NAME=x ROW=new ALIGN=left")
	if got := append(savedField(t, u, "row"), savedField(t, u, "align")...); slices.ContainsFunc(got, func(s string) bool { return s != "-" }) {
		t.Fatalf("row and align %q", got)
	}
	d.run("Toolbar NAME=A")
	if got := shownBarNames(u); !slices.Equal(got, []string{"Two"}) {
		t.Fatalf("A toggled %q", got)
	}
}
