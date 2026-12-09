package ui

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

// posToolbars has toolbars at the top (A, D) and at the bottom (B, C), a
// hidden one between them; D says "top", the others nothing.
const posToolbars = `{"version": 1, "toolbars": [
	{"name": "A", "buttons": [{"text": "One", "command": "CreateFolder NAME=one"}]},
	{"name": "B", "position": "bottom", "buttons": [
		{"text": "Two", "command": "CreateFolder NAME=two"},
		{"text": "Go", "menu": [
			{"text": "X", "command": "CreateFolder NAME=x"},
			{"text": "Y", "command": "CreateFolder NAME=y"}
		]}
	]},
	{"name": "H", "hidden": true, "buttons": [{"text": "Hid", "command": "CreateFolder NAME=h"}]},
	{"name": "C", "position": "bottom", "buttons": [{"text": "Three", "command": "CreateFolder NAME=three"}]},
	{"name": "D", "position": "top", "buttons": [{"text": "Four", "command": "CreateFolder NAME=four"}]}
]}`

// savedPositions returns the field position of each toolbar of the saved
// file; "-" where there is none.
func savedPositions(t *testing.T, u *Window) []string {
	t.Helper()
	var bars []map[string]json.RawMessage
	if err := json.Unmarshal(savedToolbars(t, u)["toolbars"], &bars); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, b := range bars {
		p := "-"
		if raw, ok := b["position"]; ok {
			if err := json.Unmarshal(raw, &p); err != nil {
				t.Fatal(err)
			}
		}
		out = append(out, p)
	}
	return out
}

// barTops returns the top of each toolbar in the window.
func barTops(u *Window) []int {
	var out []int
	for _, r := range u.barRects {
		out = append(out, r.Min.Y)
	}
	return out
}

// TestToolbarBottom: toolbars at the bottom stand at the bottom edge in the
// order of the file, each with a line above; the panes lie between; saving
// keeps "bottom" and writes no "top"; another value is an error.
func TestToolbarBottom(t *testing.T) {
	d := toolPanelDriver(t, posToolbars)
	u := d.u
	const H = 600                                    // the window of uiDriver.frame
	h := u.toolbars[0].bar.Height(d.gtx(), u.th) + 1 // with its line
	if got := shownBarNames(u); !slices.Equal(got, []string{"One", "Two", "Three", "Four"}) {
		t.Fatalf("shown %q", got)
	}
	if got, want := barTops(u), []int{0, H - 2*h + 1, H - h + 1, h}; !slices.Equal(got, want) {
		t.Fatalf("tops %v, want %v", got, want)
	}
	if u.barTop != 2*h || u.barBottom != 2*h {
		t.Fatalf("top %d, bottom %d, want %d", u.barTop, u.barBottom, 2*h)
	}
	list := u.panes[0].listRect.Add(u.paneOrigin[0])
	if u.paneOrigin[0].Y != u.barTop || list.Max.Y > H-u.barBottom {
		t.Fatalf("pane at %v, list %v, window %d", u.paneOrigin[0], list, H)
	}

	// Saving: B and C stay at the bottom, D's "top" is written as nothing.
	d.run("Toolbar NAME=H SHOW=on")
	if got := savedPositions(t, u); !slices.Equal(got, []string{"-", "bottom", "-", "bottom", "-"}) {
		t.Errorf("saved %q", got)
	}
	rows := u.toolPanelRows()
	k := slices.IndexFunc(rows, func(r toolRow) bool { return r.kind == toolKindToolbar && r.name == "B" })
	if k < 0 || rows[k].cell(toolColKind) != "Toolbar (bottom)" {
		t.Fatalf("panel row B %+v", rows[k])
	}
	if !slices.ContainsFunc(toolDetails(rows[k]), func(td toolDetail) bool { return td.label == "Position" }) {
		t.Error("no Position in the details")
	}

	// Another value: the toolbar is an error.
	d = toolPanelDriver(t, `{"version": 1, "toolbars": [
		{"name": "L", "position": "left", "buttons": [{"text": "One", "command": "CreateFolder NAME=one"}]}
	]}`)
	st := &d.u.toolbarsState
	if len(st.bars) != 1 || st.bars[0].err == nil || !strings.Contains(st.bars[0].err.Error(), "position must be") {
		t.Fatalf("bars %+v", st.bars)
	}
}

// TestToolbarBottomClick: a button at the bottom runs its command; the menu
// of a menu button there opens above it.
func TestToolbarBottomClick(t *testing.T) {
	d := toolPanelDriver(t, posToolbars)
	d.useQueue(&fakeRecycle{})
	u := d.u
	root := u.lister().Path
	d.click(d.barPoint(1, "Two", 0.5))
	d.waitFor("folder two", func() bool { return isDir(filepath.Join(root, "two")) })

	d.click(d.barPoint(1, "Go", 0.5))
	d.settle()
	if !u.menu.IsOpen() {
		t.Fatal("no menu")
	}
	k := slices.IndexFunc(u.toolbars[1].def.Buttons, func(b toolButton) bool { return b.Text == "Go" })
	top := u.barRects[1].Min.Y + u.toolbars[1].bar.Rect(k).Min.Y
	if r := u.menu.Rect(0); r.Max.Y > top {
		t.Errorf("menu %v reaches below the top of its button %d", r, top)
	}
	d.choose(0, "X")
	d.waitFor("folder x", func() bool { return isDir(filepath.Join(root, "x")) })
}

// TestToolbarBottomDrag: a button dragged with Alt from the top to a
// toolbar at the bottom goes there.
func TestToolbarBottomDrag(t *testing.T) {
	d := toolPanelDriver(t, posToolbars)
	u := d.u
	d.altDrag(d.barPoint(0, "One", 0.5), d.barPoint(2, "Three", 0.8), key.ModAlt, true)
	if got := savedBarTexts(t, u, 3); !slices.Equal(got, []string{"Three", "One"}) {
		t.Fatalf("C %q", got)
	}
	if got := shownBarNames(u); !slices.Equal(got, []string{"Two", "Three", "Four"}) {
		t.Fatalf("shown %q", got)
	}
}

// TestToolbarPositionCommand: Toolbar NAME=… POSITION=… moves the toolbars
// without showing or hiding them; without SHOW and POSITION it still
// toggles; while the panel edits it is greyed.
func TestToolbarPositionCommand(t *testing.T) {
	d := toolPanelDriver(t, posToolbars)
	u := d.u
	d.run("Toolbar NAME=a POSITION=bottom")
	if got := savedPositions(t, u); !slices.Equal(got, []string{"bottom", "bottom", "-", "bottom", "-"}) {
		t.Fatalf("saved %q", got)
	}
	if got := shownBarNames(u); !slices.Equal(got, []string{"One", "Two", "Three", "Four"}) {
		t.Fatalf("shown %q", got)
	}
	if u.barTop != u.barRects[3].Dy()+1 {
		t.Errorf("top %d with only D there", u.barTop)
	}
	d.run("Toolbar NAME=H POSITION=bottom SHOW=on")
	if got := shownBarNames(u); !slices.Equal(got, []string{"One", "Two", "Hid", "Three", "Four"}) {
		t.Fatalf("H on %q", got)
	}
	d.run("Toolbar NAME=A")
	if got := shownBarNames(u); !slices.Equal(got, []string{"Two", "Hid", "Three", "Four"}) {
		t.Fatalf("A toggled %q", got)
	}

	d.openToolPanel()
	d.toolCursorTo("D")
	d.toolEdit()
	x := u.toolbarTarget()
	if !u.commandDisabled(x, "Toolbar NAME=D POSITION=bottom") {
		t.Error("not greyed while editing")
	}
}

// TestToolbarPositionMenu: Position in the menu of a right click moves the
// toolbar clicked on, also behind a hidden one; in the panel Position and
// Toolbars POSITION move the toolbar of the cursor row.
func TestToolbarPositionMenu(t *testing.T) {
	d := toolPanelDriver(t, posToolbars)
	u := d.u
	d.press(d.barPoint(2, "Three", 0.5), pointer.ButtonSecondary)
	d.choose(0, "Position")
	if !d.menuItem(1, "Bottom").Checked || d.menuItem(1, "Top").Checked {
		t.Error("checks of C")
	}
	d.choose(1, "Top")
	if got := savedPositions(t, u); !slices.Equal(got, []string{"-", "bottom", "-", "-", "-"}) {
		t.Fatalf("saved %q", got)
	}

	// The free part of A.
	r := u.barRects[0]
	d.press(f32.Pt(float32(r.Max.X-5), float32(r.Min.Y+r.Dy()/2)), pointer.ButtonSecondary)
	d.choose(0, "Position")
	d.choose(1, "Bottom")
	if got := savedPositions(t, u); !slices.Equal(got, []string{"bottom", "bottom", "-", "-", "-"}) {
		t.Fatalf("saved after A %q", got)
	}

	d.openToolPanel()
	d.toolCursorTo("Two")
	d.run("Toolbars POSITION=top")
	if got := savedPositions(t, u); !slices.Equal(got, []string{"bottom", "-", "-", "-", "-"}) {
		t.Fatalf("saved after Toolbars POSITION %q", got)
	}
	d.toolCursorTo("A")
	d.key(key.NameF10, key.ModShift)
	d.choose(0, "Position")
	if !d.menuItem(1, "Bottom").Checked {
		t.Error("A not checked at the bottom")
	}
	d.choose(1, "Top")
	if got := savedPositions(t, u); !slices.Equal(got, []string{"-", "-", "-", "-", "-"}) {
		t.Fatalf("saved after the panel menu %q", got)
	}
	if got := barTops(u); got[len(got)-1] >= u.barTop {
		t.Errorf("tops %v, top %d", got, u.barTop)
	}
}
