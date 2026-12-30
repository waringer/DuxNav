package ui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/platform/dnd"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// toolIconField edits the row labelled label and goes on to field Icon.
func (d *uiDriver) toolIconField(label string) *toolField {
	d.t.Helper()
	d.toolCursorTo(label)
	d.toolEdit()
	d.toolTab()
	f := d.toolField()
	if f.name != toolFieldIcon {
		d.t.Fatalf("field %s, want Icon", f.name)
	}
	return f
}

// focusIconGrid gives the grid of the icon panel the focus.
func (d *uiDriver) focusIconGrid() {
	d.t.Helper()
	d.u.iconPanel.focusReq = true
	d.settleFocus()
	if !d.u.iconPanel.grid.Focused() {
		d.t.Fatal("the grid has no focus")
	}
}

// savedIcon returns the saved field icon of button i of the first toolbar.
func savedIcon(t *testing.T, u *Window, i int) string {
	t.Helper()
	return compactJSON(t, savedButtons(t, savedToolbars(t, u), 0)[i])
}

// TestToolIconPanel: Ctrl+Space in field Icon opens the icon panel at the
// right of the panel "Toolbars" with the focus; a choice applies at once
// (field, toolbar, file), Undo restores the icon, Esc gives the focus back
// to field Icon.
func TestToolIconPanel(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	ip := &u.iconPanel
	d.openToolPanel()
	f := d.toolIconField("Copy")
	d.key(key.NameSpace, key.ModShortcut)
	d.settleFocus()
	if !ip.show || ip.kind != iconForToolbar || !ip.drawn || !ip.grid.Focused() {
		t.Fatalf("Ctrl+Space: show %v kind %v drawn %v grid focused %v", ip.show, ip.kind, ip.drawn, ip.grid.Focused())
	}
	if ip.origin.X <= 500 || ip.origin.X+ip.size.X != 1000-int(u.th.Pad) {
		t.Fatalf("panel at %d, %d wide: not at the right", ip.origin.X, ip.size.X)
	}
	if name, ok := u.iconTargetName(); !ok || name != "Copy" || ip.grid.Dim || ip.undo != "tabler:copy" {
		t.Fatalf("target %q %v dim %v undo %q", name, ok, ip.grid.Dim, ip.undo)
	}

	d.key(key.NameRightArrow, 0)
	d.key(key.NameRightArrow, 0)
	c := ip.grid.Cursor
	d.key(key.NameReturn, 0)
	d.frame()
	want := "tabler:" + uiicons.FavoriteIcons[c]
	if want == "tabler:copy" || f.editor.Text() != want || errStr(f.err) != "" {
		t.Fatalf("choice: field %q (%s), want %q", f.editor.Text(), errStr(f.err), want)
	}
	if b, _ := barButton(u, "Copy"); b.Icon != want {
		t.Fatalf("toolbar icon %q", b.Icon)
	}
	if got := savedIcon(t, u, 0); !strings.Contains(got, `"icon":"`+want+`"`) {
		t.Fatalf("saved %s", got)
	}
	if !ip.grid.Focused() || ip.grid.Sel != c {
		t.Fatalf("after the choice: grid focused %v sel %d", ip.grid.Focused(), ip.grid.Sel)
	}

	ip.undoBtn.Click()
	d.frame()
	if b, _ := barButton(u, "Copy"); f.editor.Text() != "tabler:copy" || b.Icon != "tabler:copy" {
		t.Fatalf("undo: field %q toolbar %q", f.editor.Text(), b.Icon)
	}

	d.key(key.NameEscape, 0)
	d.settleFocus()
	if !ip.show || ip.grid.Focused() || !d.router.Source().Focused(&f.editor) || !u.toolPanel.edit.on {
		t.Fatalf("esc: show %v grid %v field %v editing %v", ip.show, ip.grid.Focused(), d.router.Source().Focused(&f.editor), u.toolPanel.edit.on)
	}
}

// TestToolIconFollow: without an entry being edited the grid is dim; the
// next entry edited becomes the target, with its own Undo.
func TestToolIconFollow(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	ip := &u.iconPanel
	d.openToolPanel()
	d.toolIconField("Copy")
	d.key(key.NameSpace, key.ModShortcut)
	d.settleFocus()

	// Back to the field, Enter ends editing.
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if u.toolPanel.edit.on || !u.toolPanel.focused {
		t.Fatalf("Enter: editing %v table focused %v", u.toolPanel.edit.on, u.toolPanel.focused)
	}
	if _, ok := u.iconTargetName(); ok || !ip.grid.Dim || u.iconPanelStatus(-1) != "Edit an entry with an icon (F2)." || !ip.show {
		t.Fatalf("no target: ok %v dim %v show %v", ok, ip.grid.Dim, ip.show)
	}
	d.toolCursorTo("Split")
	d.toolEdit()
	if name, ok := u.iconTargetName(); !ok || name != "Split" || ip.undo != "" || ip.grid.Dim {
		t.Fatalf("Split: %q %v undo %q dim %v", name, ok, ip.undo, ip.grid.Dim)
	}
	d.focusIconGrid()
	d.key(key.NameRightArrow, 0)
	d.key(key.NameReturn, 0)
	d.frame()
	want := "tabler:" + uiicons.FavoriteIcons[ip.grid.Cursor]
	if b, _ := barButton(u, "Split"); b.Icon != want {
		t.Fatalf("Split icon %q, want %q", b.Icon, want)
	}
	if b, _ := barButton(u, "Copy"); b.Icon != "tabler:copy" {
		t.Fatalf("Copy changed: %q", b.Icon)
	}
}

// TestToolIconDefault: Default on a button without text is rejected with
// the reason below field Icon; the toolbar keeps the icon, Undo makes the
// field good again.
func TestToolIconDefault(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	ip := &u.iconPanel
	d.openToolPanel()
	d.toolCursorTo("Copy")
	d.toolEdit()
	d.setText("")
	d.toolTab() // applies the empty text: the icon remains
	f := d.toolField()
	if f.name != toolFieldIcon {
		t.Fatalf("field %s", f.name)
	}
	if b, _ := barButton(u, "Copy it"); b.Icon != "tabler:copy" || b.Text != "" { // labelled by its tip
		t.Fatalf("text not applied: %+v", b)
	}
	d.key(key.NameSpace, key.ModShortcut)
	d.settleFocus()
	ip.defaultBtn.Click()
	d.frame()
	if errStr(f.err) == "" || f.editor.Text() != "" {
		t.Fatalf("default accepted: field %q err %q", f.editor.Text(), errStr(f.err))
	}
	if b, _ := barButton(u, "Copy it"); b.Icon != "tabler:copy" {
		t.Fatalf("toolbar changed: %q", b.Icon)
	}
	if !u.toolIconPending() {
		t.Fatal("Undo not offered for the rejected text")
	}
	ip.undoBtn.Click()
	d.frame()
	if errStr(f.err) != "" || f.editor.Text() != "tabler:copy" {
		t.Fatalf("undo: field %q err %q", f.editor.Text(), errStr(f.err))
	}
}

// TestToolIconButton: a click on "..." at field Icon opens the panel.
func TestToolIconButton(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	d.openToolPanel()
	d.toolCursorTo("Copy")
	d.toolEdit()
	y := d.toolFieldPoint(1).Y
	x := float32(1000 - u.th.Pad - 18)
	d.click(f32.Pt(x, y))
	d.settleFocus()
	if ip := &u.iconPanel; !ip.show || ip.kind != iconForToolbar || !ip.grid.Focused() {
		t.Fatalf("click: show %v kind %v grid %v", ip.show, ip.kind, ip.grid.Focused())
	}
}

// TestToolIconClose: closing the panel "Toolbars" closes its icon panel;
// Favorite ICON shows it again for a favorite, beside the panes.
func TestToolIconClose(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	ip := &u.iconPanel
	d.openToolPanel()
	d.toolIconField("Copy")
	d.key(key.NameSpace, key.ModShortcut)
	d.settleFocus()
	u.closeSettingsPanel(layout.Context{})
	d.settleFocus()
	if u.toolPanel.show || ip.show {
		t.Fatalf("close: tool panel %v icon panel %v", u.toolPanel.show, ip.show)
	}

	dir := t.TempDir()
	u.favorites.Add(dir)
	u.openIconPanel(dir)
	d.settleFocus()
	if !ip.show || ip.kind != iconForFavorite || ip.target != dir || !ip.drawn || ip.origin.X >= 500 || ip.grid.Dim {
		t.Fatalf("favorite: show %v kind %v target %q drawn %v at %d dim %v", ip.show, ip.kind, ip.target, ip.drawn, ip.origin.X, ip.grid.Dim)
	}
}

// TestIconPanelDropZoneHidden: an icon panel hidden by the panel
// "Toolbars" takes no drops; the one at its right does.
func TestIconPanelDropZoneHidden(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	ip := &u.iconPanel
	dir := t.TempDir()
	u.favorites.Add(dir)
	u.openIconPanel(dir)
	d.settleFocus()
	old := ip.origin.Add(image.Pt(20, ip.size.Y/2))
	tg := newDropTarget(u)
	tg.vol = fakeVolumes
	if _, l := tg.Over([]string{dir}, 0, old); l.Text != "Use icons" {
		t.Fatalf("favorite panel: %+v", l)
	}
	tg.Leave()
	u.openToolPage(d.gtx()) // the grid has the focus, Ctrl+Shift+B is the lister's
	d.settleFocus()
	if _, l := tg.Over([]string{dir}, 0, old); l.Text == "Use icons" {
		t.Fatal("the hidden panel takes drops")
	}
	tg.Leave()

	d.toolIconField("Copy")
	d.key(key.NameSpace, key.ModShortcut)
	d.settleFocus()
	in := ip.origin.Add(image.Pt(20, ip.size.Y/2))
	if e, l := tg.Over([]string{dir}, 0, in); e != dnd.Link || l.Text != "Use icons" || in.X <= 500 {
		t.Fatalf("toolbar panel at %v: %v %+v", in, e, l)
	}
	tg.Leave()
}
