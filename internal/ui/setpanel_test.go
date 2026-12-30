package ui

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"golang.org/x/text/language"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// setPanelDriver starts a window with settings.json holding data (none if
// empty) on a folder with the files names.
func setPanelDriver(t *testing.T, data string, names ...string) (*uiDriver, string) {
	t.Helper()
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	file := filepath.Join(dir, app.SettingsFile)
	if data != "" {
		if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(root, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t)
	d.u.Start(nil, root)
	// The tests click at panel coordinates: no toolbar above the panel.
	d.u.toolbarOff = true
	d.settle()
	return d, file
}

// TestSettingsHidesTree: the panel "Settings" takes the place of the tree
// too; F8 and Focus TREE do nothing meanwhile; closed, the tree is back as
// it was, and the session keeps it.
func TestSettingsHidesTree(t *testing.T) {
	d, _ := setPanelDriver(t, `{"version": 1}`)
	u, p := d.u, &d.u.setPanel
	u.setTreeShown(true)
	d.settle()
	width := u.tree.split.BarPos()
	if !u.treeVisible() || width <= 0 {
		t.Fatalf("tree visible %v, width %d", u.treeVisible(), width)
	}
	d.openSettings()
	if u.treeVisible() || !u.tree.show || p.origin.X != 0 {
		t.Fatalf("open: tree visible %v, shown %v, panel at x %d", u.treeVisible(), u.tree.show, p.origin.X)
	}
	if s := u.Snapshot(); s.Tree == nil || !s.Tree.Show {
		t.Fatal("open: the session lost the tree")
	}
	d.key(key.NameF8, 0)
	d.settleFocus()
	d.key("E", key.ModShortcut|key.ModShift)
	d.settleFocus()
	if !u.tree.show || u.treeVisible() || u.tree.focused || !p.show {
		t.Fatalf("F8, Ctrl+Shift+E: tree shown %v, visible %v, focused %v, panel %v", u.tree.show, u.treeVisible(), u.tree.focused, p.show)
	}
	d.runLine("Set TREE=off")
	d.settleFocus()
	if !u.tree.show {
		t.Fatal("Set TREE=off hid the tree")
	}
	// Focus TREE leaves the focus in the panel.
	d.key(key.NameTab, 0) // from the field back to the pages
	d.settleFocus()
	focused := p.focusedStop()
	d.runLine("Focus TREE")
	d.settleFocus()
	if u.tree.focused || u.tree.focusReq || p.focusedStop() != focused {
		t.Fatalf("Focus TREE: tree focused %v, request %v, stop %d (was %d)", u.tree.focused, u.tree.focusReq, p.focusedStop(), focused)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.show || !u.treeVisible() || u.tree.split.BarPos() != width {
		t.Fatalf("close: panel %v, tree visible %v, width %d (was %d)", p.show, u.treeVisible(), u.tree.split.BarPos(), width)
	}

	// A hidden tree stays hidden.
	d.key(key.NameF8, 0)
	d.settleFocus()
	d.openSettings()
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if u.tree.show || u.treeVisible() {
		t.Fatalf("hidden tree: shown %v, visible %v", u.tree.show, u.treeVisible())
	}
}

// openSettings opens the panel with Ctrl+, and waits for its focus.
func (d *uiDriver) openSettings() {
	d.t.Helper()
	d.key(",", key.ModShortcut)
	d.settleFocus()
	if p := &d.u.setPanel; !p.show || !p.pages.Focused() {
		d.t.Fatalf("Ctrl+,: shown %v, pages focused %v", p.show, p.pages.Focused())
	}
}

// toTreePage goes from page Lister to page Tree with Ctrl+Shift+Tab: round
// to Favorites, then Context menu, Toolbars, Mouse, Keyboard, Backup, System,
// Updates, Diagnostics, Appearance and Tree.
func (d *uiDriver) toTreePage() {
	d.t.Helper()
	p := &d.u.setPanel
	for _, want := range []int{setPageFavorites, setPageContextMenu, setPageToolbars, setPageMouse, setPageKeyboard, setPageBackup, setPageSystem, setPageUpdates, setPageDiagnostics, setPageAppearance, setPageJobs, setPageTree} {
		d.key(key.NameTab, key.ModShortcut|key.ModShift)
		d.settleFocus()
		if p.pages.Value != want || !p.pages.Focused() {
			d.t.Fatalf("Ctrl+Shift+Tab: page %d, want %d, pages focused %v", p.pages.Value, want, p.pages.Focused())
		}
	}
}

// optionPoint returns the window position of option opt of setting def on
// its page, which is shown: the options are at the end of its stop, a row
// each. It scrolls the form if the option is not in view.
func (d *uiDriver) optionPoint(def, opt int) f32.Point {
	th := d.u.th
	pad, line := float32(th.Pad), float32(th.RowHeight)
	p := &d.u.setPanel
	d.frame() // the page as it is now
	r, ok := p.stopY[p.groups[def].Tag()]
	if !ok {
		d.t.Fatalf("%s is not in the form", settingDefs[def].path)
	}
	values, _ := settingDefs[def].choices(&d.u.settings)
	in := float32(r[1]) - float32(len(values)-opt)*line + line/2 // in the form
	top := pad + float32(th.BarHeight) + 6 + 1
	if d.u.settingsLocked != nil {
		top += float32(th.BarHeight) + 6
	}
	if view := float32(600+d.taller) - top - 3*line; in-float32(p.form.Position.Offset) > view || in < float32(p.form.Position.Offset) {
		p.form.Position = layout.Position{Offset: max(int(in-view/2), 0)}
		d.frame()
	}
	y := top + in - float32(p.form.Position.Offset)
	formX := pad + float32(d.u.setPanel.split.BarPos()) + float32(d.u.setPanel.split.Bar)
	return f32.Pt(formX+pad+float32(th.RowHeight)+20, y)
}

// TestSettingsSplitter: the bar between the pages and the form moves; the
// form keeps its minimum width; the session keeps the width.
func TestSettingsSplitter(t *testing.T) {
	d, _ := setPanelDriver(t, "")
	u, p := d.u, &d.u.setPanel
	d.openSettings()
	th := u.th
	pad := float32(th.Pad)
	drag := func(dx float32) {
		x := pad + float32(p.split.BarPos()) + 2
		d.now += time.Second
		d.router.Queue(
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, 300), Time: d.now},
			pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x+dx, 300), Time: d.now},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(x+dx, 300), Time: d.now},
		)
		d.frame()
		d.frame()
	}
	if p.split.BarPos() != setSideDefaultWidth {
		t.Fatalf("default width %d", p.split.BarPos())
	}
	drag(120)
	if p.split.Size != setSideDefaultWidth+120 || p.split.BarPos() != setSideDefaultWidth+120 {
		t.Fatalf("drag: size %v bar %d", p.split.Size, p.split.BarPos())
	}
	// The pages are wider: a click beyond the old width picks one.
	pageY := func(i int) float32 { // below the title row and the search field
		return pad + 2*(float32(th.BarHeight)+6) + float32(th.BarHeight)*(float32(i)+0.5)
	}
	d.click(f32.Pt(pad+250, pageY(setPageTabs)))
	if p.pages.Value != setPageTabs {
		t.Fatalf("click at 250: page %d", p.pages.Value)
	}
	// The form moved with the bar.
	d.click(f32.Pt(pad+250, pageY(setPageLister)))
	d.click(d.optionPoint(1, 1))
	if u.settings.Lister.FullRow() {
		t.Fatal("option in the moved form not hit")
	}
	if s := u.Snapshot(); s.SettingsPanel == nil || s.SettingsPanel.Width != float32(p.split.Size) {
		t.Fatalf("session %+v", s.SettingsPanel)
	}
	// Far to the right: the form keeps its minimum width.
	drag(900)
	total := 1000 - 2*th.Pad - unit.Dp(p.split.Bar)
	if form := total - unit.Dp(p.split.BarPos()); form != setFormMinWidth {
		t.Fatalf("form width %v", form)
	}
	if p.split.Size != total-setFormMinWidth {
		t.Fatalf("size %v after drag to the right", p.split.Size)
	}
	// Restored; a width below the minimum is raised.
	s := u.Snapshot()
	s.SettingsPanel.Width = 300
	p.split.Size = setSideDefaultWidth
	u.Restore(s)
	if p.split.Size != 300 {
		t.Fatalf("restore: %v", p.split.Size)
	}
	s.SettingsPanel.Width = 20
	u.Restore(s)
	if p.split.Size != setSideMinWidth {
		t.Fatalf("restore 20: %v", p.split.Size)
	}
}

// savedSettings returns settings.json as saved, nil if it is not there.
func savedSettings(t *testing.T, u *Window, file string) map[string]any {
	t.Helper()
	u.settingsSaver.wait()
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestSettingsPanel: Ctrl+, opens the panel on the pages; Ctrl+Tab and Tab
// move between pages and fields; a choice applies at once and is saved
// with the fields this version does not know; Esc closes.
func TestSettingsPanel(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1, "future": 7, "lister": {"extra": "x"}}`)
	u, p := d.u, &d.u.setPanel
	d.openSettings()
	if p.pages.Value != setPageLister {
		t.Fatalf("page %d", p.pages.Value)
	}
	d.key(key.NameTab, key.ModShortcut)
	if p.pages.Value != setPageTabs {
		t.Fatalf("Ctrl+Tab: page %d", p.pages.Value)
	}
	d.key(key.NameTab, key.ModShortcut|key.ModShift)
	d.settleFocus()
	if p.pages.Value != setPageLister || !p.pages.Focused() {
		t.Fatalf("Ctrl+Shift+Tab: page %d", p.pages.Value)
	}
	// Tab: pages → typeAhead → fullRowSelect → rowRightClick → slowClick → runEachAsk →
	// inexactNames → confirmRecycle → confirmNoBin → relativeDates → markBlanks → markExtBlanks → freeSpaceLocal → freeSpaceNetwork → adminCopies → the filter and the list of sortLanguage →
	// the thumbnails (show, cacheDir, cacheSize, Clear cache) → the viewer
	// (position, wrap, textLimit) → search → pages; Shift+Tab back.
	for _, want := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 0} {
		d.key(key.NameTab, 0)
		d.settleFocus()
		if got := p.focusedStop(); got != want {
			t.Fatalf("Tab: stop %d, want %d", got, want)
		}
	}
	for range 22 { // over the search, the viewer and the thumbnails back to rowRightClick
		d.key(key.NameTab, key.ModShift)
		d.settleFocus()
	}
	if got := p.focusedStop(); got != 3 {
		t.Fatalf("Shift+Tab: stop %d", got)
	}
	d.key(key.NameDownArrow, 0)
	if u.settings.Lister.RowRightClick != app.RightClickName {
		t.Fatalf("↓: %q", u.settings.Lister.RowRightClick)
	}
	m := savedSettings(t, u, file)
	l, _ := m["lister"].(map[string]any)
	if l["rowRightClick"] != app.RightClickName || l["extra"] != "x" || m["future"] != 7.0 {
		t.Fatalf("saved %v", m)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.show || !d.tv().listFocused {
		t.Fatalf("Esc: shown %v, list focused %v", p.show, d.tv().listFocused)
	}
	if !d.u.pane(0).tv.list.SecondaryNameOnly || !d.u.pane(1).tv.list.SecondaryNameOnly {
		t.Error("the lists right-click the row still")
	}

	// A click on an option chooses it; one on the chosen one saves nothing.
	d.openSettings()
	d.click(d.optionPoint(0, 1))
	d.settleFocus()
	if u.settings.Lister.TypeAhead != app.TypeAheadJump || !p.groups[0].Focused() {
		t.Fatalf("click: %q", u.settings.Lister.TypeAhead)
	}
	if m := savedSettings(t, u, file); m["lister"].(map[string]any)["typeAhead"] != app.TypeAheadJump {
		t.Fatalf("saved %v", m)
	}
	if err := testtemp.Remove(file); err != nil {
		t.Fatal(err)
	}
	d.click(d.optionPoint(0, 1))
	if m := savedSettings(t, u, file); m != nil {
		t.Fatalf("saved without a change: %v", m)
	}

	// Settings PAGE=tabs from the command bar of the lister.
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.runBar("Settings PAGE=tabs")
	if !p.show || p.pages.Value != setPageTabs {
		t.Fatalf("Settings PAGE=tabs: shown %v, page %d", p.show, p.pages.Value)
	}
	d.click(d.optionPoint(3, 1))
	if u.settings.Tabs.WheelDown != app.WheelDownRight {
		t.Fatalf("wheel: %q", u.settings.Tabs.WheelDown)
	}
	// Ctrl+K shows the page Keyboard of the panel; Ctrl+, there keeps it.
	d.key("K", key.ModShortcut)
	d.settleFocus()
	if !p.show || !u.keyPanel.show || p.pages.Value != setPageKeyboard || !u.keyPanel.focused {
		t.Fatalf("Ctrl+K: settings %v, keys %v, page %d, table focused %v", p.show, u.keyPanel.show, p.pages.Value, u.keyPanel.focused)
	}
	d.key(",", key.ModShortcut)
	d.settleFocus()
	if !p.show || !u.keyPanel.show || p.pages.Value != setPageKeyboard || !p.pages.Focused() {
		t.Fatalf("Ctrl+, on a key page: settings %v, keys %v, page %d, pages focused %v", p.show, u.keyPanel.show, p.pages.Value, p.pages.Focused())
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if !d.u.pane(0).pv.tabs.WheelDownRight {
		t.Error("the tab bar scrolls left still")
	}
}

// TestSettingsTypeAhead: typeAhead "jump" chosen in the panel works in the
// list at once.
func TestSettingsTypeAhead(t *testing.T) {
	d, _ := setPanelDriver(t, "", "alpha", "beta", "bravo")
	d.openSettings()
	d.key(key.NameTab, 0)
	d.key(key.NameDownArrow, 0)
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.typeText("b")
	l := d.u.lister()
	if l.Filter != "" || l.Entry(l.Cursor).Name != "beta" {
		t.Fatalf("typing b: filter %q, at %q", l.Filter, l.Entry(l.Cursor).Name)
	}
}

// TestSettingsLocked: a settings.json that cannot be read is not changed
// in the panel: a hint, the options greyed out, nothing saved.
func TestSettingsLocked(t *testing.T) {
	bad := `{"version": 1, "lister": 5}`
	d, file := setPanelDriver(t, bad)
	d.key(key.NameReturn, 0) // the Configuration dialog
	d.settleFocus()
	d.openSettings()
	u := d.u
	if u.settingsLocked == nil {
		t.Fatal("not locked")
	}
	d.key(key.NameTab, 0)
	d.key(key.NameDownArrow, 0)
	d.click(d.optionPoint(1, 1))
	if u.settings.Lister.TypeAhead != app.TypeAheadFilter || u.settings.Lister.RowRightClick != app.RightClickRow {
		t.Fatalf("changed: %+v", u.settings.Lister)
	}
	d.click(d.optionPoint(7, 0)) // slowClick off
	if u.settings.Lister.SlowClick != nil || u.slowWindow() != 0 {
		t.Fatalf("slowClick changed: %v", *u.settings.Lister.SlowClick)
	}
	// The tree's switches: greyed in the panel; the header's command works
	// until the end.
	d.toTreePage()
	d.key(key.NameTab, 0)
	d.key(key.NameSpace, 0)
	if !u.settings.Tree.Follow || !u.setPanel.checks[4].Checked {
		t.Fatal("follow switched in the panel")
	}
	// The tree groups: greyed, neither switched nor moved.
	groups := treeGroupIDs(u.tree.model)
	for range 4 { // past the switches and the Recycle Bin
		d.key(key.NameTab, 0)
	}
	d.settleFocus()
	if !u.setPanel.treeGroups.Focused() {
		t.Fatalf("groups: stop %d", u.setPanel.focusedStop())
	}
	d.key(key.NameSpace, 0)
	d.key(key.NameDownArrow, key.ModAlt)
	d.click(d.groupPoint(1, 5))
	d.click(d.groupPoint(-1, 0))
	if got := treeGroupIDs(u.tree.model); !slices.Equal(got, groups) || !slices.Equal(u.settings.Tree.Groups, app.DefaultSettings().Tree.Groups) {
		t.Fatalf("groups changed: tree %v, settings %v", got, u.settings.Tree.Groups)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.runBar("Tree FOLLOW=off")
	if u.tree.model.Follow {
		t.Fatal("Tree FOLLOW=off")
	}
	u.settingsSaver.wait()
	if data, _ := os.ReadFile(file); string(data) != bad {
		t.Fatalf("file %q", data)
	}
}

// groupPoint returns the window position of row row of the tree groups on
// page Tree (listPoint).
func (d *uiDriver) groupPoint(row int, x float32) f32.Point {
	return d.listPoint(listGroups, row, x)
}

// listPoint returns the window position of row row of the list k on page
// Tree (treeList), at x within the list (the boxes are the first row
// height), or of the move buttons for row -1 (up) and -2 (down): from the
// end of its stop, as scrolled, up to
// the list, indented by RowHeight, 260 wide with its frame of 1 and rows
// of RowHeight+6; the buttons 12 right of it, BarHeight high, 6 apart.
func (d *uiDriver) listPoint(k, row int, x float32) f32.Point {
	p := &d.u.setPanel
	list, _, _ := p.treeList(k)
	th := d.u.th
	pad, line := float32(th.Pad), float32(th.RowHeight)
	rows := float32(len(*d.u.treeListSettings(k)))
	height := max(rows*(line+6)+2, 2*float32(th.BarHeight)+6)
	y := pad + float32(th.BarHeight) + 6 + float32(p.stopY[list.Tag()][1]-p.form.Position.Offset) - height
	if d.u.settingsLocked != nil {
		y += float32(th.BarHeight) + 6 // the hint
	}
	x0 := pad + 160 + 6 + pad + line // indented by a row height
	if row < 0 {
		bar := float32(th.BarHeight)
		return f32.Pt(x0+260+12+20, y+float32(-row-1)*(bar+6)+bar/2)
	}
	rowH := line + 6
	return f32.Pt(x0+1+x, y+1+float32(row)*rowH+rowH/2)
}

// treeGroupIDs returns the ids of the groups the tree shows.
func treeGroupIDs(m *app.Tree) []string {
	var ids []string
	for _, g := range m.Groups {
		ids = append(ids, g.Group)
	}
	return ids
}

// savedGroups returns tree.groups of settings.json as saved, as "id" or
// "-id" for a hidden group.
func savedGroups(t *testing.T, u *Window, file string) []string {
	t.Helper()
	return savedTreeList(t, u, file, "groups")
}

// savedTreeList returns the list tree.<name> of settings.json as saved,
// as "id" or "-id" for a hidden entry.
func savedTreeList(t *testing.T, u *Window, file, name string) []string {
	t.Helper()
	tr, _ := savedSettings(t, u, file)["tree"].(map[string]any)
	gs, _ := tr[name].([]any)
	var out []string
	for _, g := range gs {
		m, _ := g.(map[string]any)
		id, _ := m["id"].(string)
		if m["show"] != true {
			id = "-" + id
		}
		out = append(out, id)
	}
	return out
}

// TestSettingsTreeGroups: the list of the tree groups on page Tree shows
// and hides groups and moves them, by keys, clicks and its buttons; the
// tree follows at once, the whole list is saved, unknown fields of the
// file stay.
func TestSettingsTreeGroups(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1, "future": 7, "tree": {"follow": true, "groups": [{"id": "known", "show": true}, {"id": "thispc", "show": false}]}}`)
	u, p, m := d.u, &d.u.setPanel, d.u.tree.model
	const fav, known, pc, net = app.GroupFavorites, app.GroupKnown, app.GroupThisPC, app.GroupNetwork
	if got := treeGroupIDs(m); !slices.Equal(got, []string{known, fav, net}) {
		t.Fatalf("start: %v", got)
	}
	d.openSettings()
	d.toTreePage()
	for range 5 { // past the three switches and the Recycle Bin
		d.key(key.NameTab, 0)
	}
	d.settleFocus()
	if !p.treeGroups.Focused() {
		t.Fatalf("Tab: stop %d", p.focusedStop())
	}
	check := func(what string, tree, saved []string) {
		t.Helper()
		if got := treeGroupIDs(m); !slices.Equal(got, tree) {
			t.Fatalf("%s: tree %v, want %v", what, got, tree)
		}
		if got := savedGroups(t, u, file); !slices.Equal(got, saved) {
			t.Fatalf("%s: saved %v, want %v", what, got, saved)
		}
	}
	d.key(key.NameSpace, 0)
	check("Space", []string{fav, net}, []string{"-" + known, "-" + pc, fav, net})
	d.key(key.NameDownArrow, 0)
	d.key(key.NameDownArrow, 0)
	d.key(key.NameUpArrow, key.ModAlt)
	check("Alt+Up", []string{fav, net}, []string{"-" + known, fav, "-" + pc, net})
	d.click(d.groupPoint(2, 30)) // the label of This PC: chosen
	d.key(key.NameTab, 0)        // the focus elsewhere; the button brings it back
	d.settleFocus()
	d.click(d.groupPoint(-1, 0)) // up
	d.settleFocus()
	check("button up", []string{fav, net}, []string{"-" + known, "-" + pc, fav, net})
	if !p.treeGroups.Focused() || p.treeGroups.Cursor != 1 {
		t.Fatalf("after the button: focused %v, row %d", p.treeGroups.Focused(), p.treeGroups.Cursor)
	}
	d.click(d.groupPoint(1, 5))  // the box of This PC
	d.click(d.groupPoint(-2, 0)) // down
	check("box and button down", []string{fav, pc, net}, []string{"-" + known, fav, pc, net})
	if savedSettings(t, u, file)["future"] != 7.0 {
		t.Fatal("unknown field lost")
	}
	// The panel shows the settings as they are.
	d.frame()
	if labels, shown := u.treeGroupRows(); !slices.Equal(labels, []string{"User Folders", "Favorites", "This PC", "Network"}) || shown[0] || !shown[2] {
		t.Fatalf("rows %v %v", labels, shown)
	}
}

// TestSettingsUserFolders: the list of the user folders on page Tree
// shows and hides them and moves them, by keys, clicks and its buttons;
// the tree follows at once, the whole list is saved.
func TestSettingsUserFolders(t *testing.T) {
	old := knownFolders
	knownFolders = func() []platform.KnownFolder {
		return []platform.KnownFolder{
			{ID: app.UserDesktop, Name: "Desktop", Path: `X:\Desk`},
			{ID: app.UserDocuments, Name: "Documents", Path: `X:\Docs`},
			{ID: app.UserDownloads, Name: "Downloads", Path: `X:\Down`},
		}
	}
	t.Cleanup(func() { knownFolders = old })
	d, file := setPanelDriver(t, `{"version": 1, "tree": {"userFolders": [{"id": "documents", "show": true}, {"id": "desktop", "show": false}]}}`)
	u, p := d.u, &d.u.setPanel
	folders := func() []string {
		var out []string
		for _, n := range u.tree.model.Group(app.GroupKnown).Children {
			if n.Path != app.RecycleBin {
				out = append(out, n.Label)
			}
		}
		return out
	}
	rest := []string{app.UserPictures, app.UserMusic, app.UserVideos, app.UserHome}
	check := func(what string, tree, saved []string) {
		t.Helper()
		if got := folders(); !slices.Equal(got, tree) {
			t.Fatalf("%s: tree %v, want %v", what, got, tree)
		}
		if got := savedTreeList(t, u, file, "userFolders"); !slices.Equal(got, append(saved, rest...)) {
			t.Fatalf("%s: saved %v, want %v", what, got, append(saved, rest...))
		}
	}
	if got := folders(); !slices.Equal(got, []string{"Documents", "Downloads"}) {
		t.Fatalf("start: %v", got)
	}
	d.openSettings()
	d.toTreePage()
	for range 6 { // past the switches, the Recycle Bin and the groups
		d.key(key.NameTab, 0)
	}
	d.settleFocus()
	if !p.userFolders.Focused() {
		t.Fatalf("Tab: stop %d", p.focusedStop())
	}
	d.key(key.NameSpace, 0)
	check("Space", []string{"Downloads"}, []string{"-documents", "-desktop", "downloads"})
	d.key(key.NameDownArrow, 0)
	d.key(key.NameUpArrow, key.ModAlt)
	check("Alt+Up", []string{"Downloads"}, []string{"-desktop", "-documents", "downloads"})
	d.click(d.listPoint(listUserFolders, 0, 5)) // the box of Desktop
	check("box", []string{"Desktop", "Downloads"}, []string{"desktop", "-documents", "downloads"})
	d.click(d.listPoint(listUserFolders, 2, 30)) // the label of Downloads: chosen
	d.click(d.listPoint(listUserFolders, -1, 0)) // up
	d.settleFocus()
	check("button up", []string{"Desktop", "Downloads"}, []string{"desktop", "downloads", "-documents"})
	if !p.userFolders.Focused() || p.userFolders.Cursor != 1 {
		t.Fatalf("after the button: focused %v, row %d", p.userFolders.Focused(), p.userFolders.Cursor)
	}
	d.click(d.listPoint(listUserFolders, -2, 0)) // down
	check("button down", []string{"Desktop", "Downloads"}, []string{"desktop", "-documents", "downloads"})
	// The panel shows the settings as they are.
	d.frame()
	if labels, _, shown := u.treeListRows(listUserFolders); !slices.Equal(labels[:3], []string{"Desktop", "Documents", "Downloads"}) || shown[1] || !shown[2] {
		t.Fatalf("rows %v %v", labels, shown)
	}
}

// TestSettingsSlowClick: lister.slowClick is the time window of a slow
// click after the previous click on the entry; renaming then waits only
// for the double click time. The panel shows a value of the file as an own
// option and saves 0 (off), the ms or null (no limit).
func TestSettingsSlowClick(t *testing.T) {
	old := widget.DoubleClickTime
	widget.DoubleClickTime = 40 * time.Millisecond
	t.Cleanup(func() { widget.DoubleClickTime = old })

	d, file := setPanelDriver(t, `{"version": 1, "lister": {"slowClick": 200}}`, "a.txt", "b.txt")
	u, p := d.u, &d.u.setPanel
	d.settleFocus()
	tv := d.tv()
	sleep := func(ms time.Duration) {
		time.Sleep(ms * time.Millisecond)
		d.now += ms * time.Millisecond // the time of the clicks
		d.frame()
		d.frame()
	}
	renamed := func() bool {
		r := tv.list.Renaming()
		if r {
			d.key(key.NameEscape, 0)
			d.settleFocus()
		}
		return r
	}

	// Within 200 ms of the selecting click: renaming after the double
	// click time, not after 200 ms.
	d.click(d.rowPoint(1))
	sleep(80)
	d.click(d.rowPoint(1))
	d.frame()
	if tv.list.Renaming() {
		t.Fatal("renaming before the double click time passed")
	}
	sleep(80)
	if !renamed() {
		t.Fatal("no rename after a click within slowClick")
	}
	// Later than 200 ms after the previous click: nothing; the next click
	// within the window renames.
	sleep(260)
	d.click(d.rowPoint(1))
	sleep(80)
	if renamed() {
		t.Fatal("renaming after a click outside slowClick")
	}
	d.click(d.rowPoint(1))
	sleep(80)
	if !renamed() {
		t.Fatal("no rename after the click within slowClick")
	}

	def := -1
	for i, s := range settingDefs {
		if s.path == "lister.slowClick" {
			def = i
		}
	}
	panel := func() {
		d.openSettings()
		for range 4 {
			d.key(key.NameTab, 0)
			d.settleFocus()
		}
		if !p.groups[def].Focused() {
			t.Fatalf("Tab: stop %d", p.focusedStop())
		}
	}
	panel()
	values, labels := settingDefs[def].choices(&u.settings)
	if len(values) != 6 || labels[5] != "Within 200 ms (settings.json)" || p.groups[def].Value != 5 {
		t.Fatalf("options %q, chosen %d", labels, p.groups[def].Value)
	}
	slowClick := func() (any, bool) {
		v, ok := savedSettings(t, u, file)["lister"].(map[string]any)["slowClick"]
		return v, ok
	}
	d.key(key.NameHome, 0)
	if v, _ := slowClick(); v != 0.0 || u.slowWindow() >= 0 {
		t.Fatalf("Off: saved %v, window %v", v, u.slowWindow())
	}
	d.key(key.NameEnd, 0)
	if v, ok := slowClick(); v != nil || !ok || u.slowWindow() != 0 {
		t.Fatalf("no limit: saved %v (%v), window %v", v, ok, u.slowWindow())
	}
	d.key(key.NameUpArrow, 0)
	if v, _ := slowClick(); v != 5000.0 || u.slowWindow() != 5*time.Second {
		t.Fatalf("5 s: saved %v, window %v", v, u.slowWindow())
	}

	// No limit: a click on the name of an entry selected long ago renames.
	d.key(key.NameEnd, 0)
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.click(d.rowPoint(0))
	sleep(260)
	d.click(d.rowPoint(0))
	sleep(80)
	if !renamed() {
		t.Fatal("no limit: no rename")
	}

	// Off: a slow click does not rename.
	panel()
	d.key(key.NameHome, 0)
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.click(d.rowPoint(0))
	sleep(80)
	d.click(d.rowPoint(0))
	sleep(80)
	if renamed() {
		t.Fatal("slow click off: renaming")
	}
}

// listedNames returns the names pane i lists, in order.
func (d *uiDriver) listedNames(i int) []string {
	l := d.u.ws.Panes[i].Lister()
	var out []string
	for k := range l.Len() {
		out = append(out, l.Entry(k).Name)
	}
	return out
}

// langRowPoint returns the window position of the k-th visible row of the
// list of setting def, from where the form put it (stopY) and how far the
// form is scrolled: the title row and gap, the form's frame, the end of the
// stop up to the filter field and a gap, the list's header (RowHeight+4).
func (d *uiDriver) langRowPoint(def, k int) f32.Point {
	th, p := d.u.th, &d.u.setPanel
	pad, line := float32(th.Pad), float32(th.RowHeight)
	top := float32(p.stopY[p.lists[def].list.Tag()][1] - setListHeight(d.gtx(), th) - p.form.Position.Offset)
	y := pad + float32(th.BarHeight) + 6 + 1 + top + float32(th.BarHeight) + 6 + line + 4 + float32(k)*line + line/2
	return f32.Pt(pad+160+6+1+pad+line+40, y)
}

// TestSettingsSortLanguage: the sort language is a filter field above a
// list, as in the panel "Toolbars". Tab reaches the field and scrolls the
// form to it; typing filters, Backspace and Ctrl+A edit as in any field;
// the arrows move the list's cursor without choosing, Enter or a click
// chooses: all listers list again in the new order and the tag is saved
// (the system language as null). Esc empties the filter before it closes
// the panel; the wheel scrolls the form.
func TestSettingsSortLanguage(t *testing.T) {
	t.Cleanup(func() { app.SetSortLanguage("") })
	d, file := setPanelDriver(t, `{"version": 1, "lister": {"sortLanguage": "de"}}`, "äb.txt", "zz.txt")
	u, p := d.u, &d.u.setPanel
	root := u.ws.Panes[0].Lister().Path
	u.ws.Panes[1].Lister().Navigate(root)
	d.settle()
	for i := range 2 {
		if got := d.listedNames(i); !slices.Equal(got, []string{"äb.txt", "zz.txt"}) {
			t.Fatalf("de, pane %d: %v", i, got)
		}
	}
	def := -1
	for i, s := range settingDefs {
		if s.path == "lister.sortLanguage" {
			def = i
		}
	}
	d.openSettings()
	l := &p.lists[def]
	if p.form.Position.Offset != 0 {
		t.Fatalf("form scrolled at open: %d", p.form.Position.Offset)
	}
	for range 15 {
		d.key(key.NameTab, 0)
		d.settleFocus()
	}
	if p.focusedStop() != 15 || !l.filterFocused {
		t.Fatalf("Tab: stop %d", p.focusedStop())
	}
	d.frame()
	if p.form.Position.Offset <= 0 {
		t.Fatal("the form did not scroll to the list")
	}
	values, labels := settingDefs[def].choices(&u.settings)
	if !strings.HasPrefix(labels[0], "System language (") || values[1] != "und" || values[l.value] != "de" || values[l.Current()] != "de" {
		t.Fatalf("options %q…, chosen %d, current %d", labels[:3], l.value, l.Current())
	}
	sortLanguage := func() (any, bool) {
		v, ok := savedSettings(t, u, file)["lister"].(map[string]any)["sortLanguage"]
		return v, ok
	}

	// Typing filters, moving does not choose; Enter does.
	d.typeText("swed")
	if l.Filter() != "swed" || values[l.Current()] != "sv" {
		t.Fatalf("filter %q, current %d", l.Filter(), l.Current())
	}
	d.key(key.NameDownArrow, 0)
	if app.SortLanguage().String() != "de" || values[l.Current()] == "sv" {
		t.Fatalf("↓: chose %v, current %d", app.SortLanguage(), l.Current())
	}
	d.key(key.NameUpArrow, 0)
	d.key(key.NameReturn, 0)
	d.settle()
	if v, _ := sortLanguage(); v != "sv" || app.SortLanguage().String() != "sv" {
		t.Fatalf("sv: saved %v, language %v", v, app.SortLanguage())
	}
	for i := range 2 {
		if got := d.listedNames(i); !slices.Equal(got, []string{"zz.txt", "äb.txt"}) {
			t.Fatalf("sv, pane %d: %v", i, got)
		}
	}

	// The field edits as any: Backspace, Ctrl+A and typing over it.
	d.key(key.NameDeleteBackward, 0)
	if l.Filter() != "swe" {
		t.Fatalf("Backspace: %q", l.Filter())
	}
	d.key("A", key.ModShortcut)
	d.typeText("phone")
	if l.Filter() != "phone" || values[l.Current()] != "de-u-co-phonebk" {
		t.Fatalf("Ctrl+A, phone: %q, current %d", l.Filter(), l.Current())
	}

	// Esc: first the filter, then the panel.
	d.key(key.NameEscape, 0)
	if !p.show || l.Filter() != "" {
		t.Fatalf("Esc: shown %v, filter %q", p.show, l.Filter())
	}

	// Tab to the list; typing there goes on in the field; a click chooses.
	d.key(key.NameTab, 0)
	d.settleFocus()
	if p.focusedStop() != 16 || !l.focused {
		t.Fatalf("Tab: stop %d", p.focusedStop())
	}
	d.typeText("neutral")
	if l.Filter() != "neutral" || len(l.shown) != 1 {
		t.Fatalf("typing in the list: %q, %d shown", l.Filter(), len(l.shown))
	}
	d.click(d.langRowPoint(def, 0))
	d.settle()
	if v, _ := sortLanguage(); v != "und" || app.SortLanguage() != language.Und {
		t.Fatalf("click: saved %v, language %v", v, app.SortLanguage())
	}
	d.key(key.NameEscape, 0)
	d.key(key.NameHome, 0)
	d.key(key.NameReturn, 0)
	d.settle()
	if v, ok := sortLanguage(); v != nil || !ok || app.SortLanguage() != app.SystemSortLanguage() {
		t.Fatalf("system: saved %v (%v), language %v", v, ok, app.SortLanguage())
	}

	// The wheel over the form scrolls it back up.
	th := u.th
	d.wheel(f32.Pt(float32(th.Pad)+160+6+40, float32(th.Pad+th.BarHeight)+6+20), -2000, 0)
	if p.form.Position.Offset != 0 {
		t.Fatalf("wheel: offset %d", p.form.Position.Offset)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.show {
		t.Fatal("Esc did not close")
	}
}

// TestSettingsSortLanguageUnknown: an unknown tag of the file is reported
// at start, sorts by the language of the system and is an option of its
// own until another is chosen.
func TestSettingsSortLanguageUnknown(t *testing.T) {
	t.Cleanup(func() { app.SetSortLanguage("") })
	app.SetSortLanguage("sv")
	d, _ := setPanelDriver(t, `{"version": 1, "lister": {"sortLanguage": "qaa"}}`)
	d.dialogIs("Configuration")
	if !strings.Contains(d.u.dlg.Text, "lister.sortLanguage") {
		t.Fatalf("dialog %q", d.u.dlg.Text)
	}
	if app.SortLanguage() != app.SystemSortLanguage() {
		t.Fatalf("language %v", app.SortLanguage())
	}
	values, labels := settingDefs[defIndex(t, "lister.sortLanguage")].choices(&d.u.settings)
	if values[len(values)-1] != "qaa" || !strings.Contains(labels[len(labels)-1], "unknown") {
		t.Fatalf("last option %q %q", values[len(values)-1], labels[len(labels)-1])
	}
}

// TestSettingsSortLanguageLocked: with settings.json unreadable the list
// filters and moves, but Enter chooses nothing.
func TestSettingsSortLanguageLocked(t *testing.T) {
	t.Cleanup(func() { app.SetSortLanguage("") })
	bad := `{"version": 1, "lister": 5}`
	d, file := setPanelDriver(t, bad)
	d.key(key.NameReturn, 0) // the Configuration dialog
	d.settleFocus()
	d.openSettings()
	for range 15 {
		d.key(key.NameTab, 0)
		d.settleFocus()
	}
	d.typeText("swed")
	d.key(key.NameReturn, 0)
	if d.u.settings.Lister.SortLanguage != "" || app.SortLanguage() != app.SystemSortLanguage() || d.u.setPanel.lists[defIndex(t, "lister.sortLanguage")].Filter() != "swed" {
		t.Fatalf("locked: %q, language %v", d.u.settings.Lister.SortLanguage, app.SortLanguage())
	}
	d.u.settingsSaver.wait()
	if data, _ := os.ReadFile(file); string(data) != bad {
		t.Fatalf("file %q", data)
	}
}

// TestSettingsFullRow: "Selection in Details view" switches NameOnly in
// both lists at once and saves false; "Right click in Details view" is
// grey meanwhile and changes nothing.
func TestSettingsFullRow(t *testing.T) {
	d, file := setPanelDriver(t, "")
	u, p := d.u, &d.u.setPanel
	d.openSettings()
	d.key(key.NameTab, 0)
	d.key(key.NameTab, 0)
	d.settleFocus()
	if p.focusedStop() != 2 {
		t.Fatalf("Tab: stop %d", p.focusedStop())
	}
	d.key(key.NameDownArrow, 0)
	if u.settings.Lister.FullRow() {
		t.Fatal("↓: whole row still")
	}
	if l, _ := savedSettings(t, u, file)["lister"].(map[string]any); l["fullRowSelect"] != false {
		t.Fatalf("saved %v", l)
	}
	d.key(key.NameTab, 0)
	d.settleFocus()
	d.key(key.NameDownArrow, 0)
	d.click(d.optionPoint(2, 1))
	if u.settings.Lister.RowRightClick != app.RightClickRow {
		t.Fatalf("grey rowRightClick changed to %q", u.settings.Lister.RowRightClick)
	}
	// The panel is shown in place of the lists: they take it on closing.
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if !u.pane(0).tv.list.NameOnly || !u.pane(1).tv.list.NameOnly {
		t.Fatal("the lists select whole rows still")
	}
	d.openSettings()
	// Back to the whole row: the right click setting works again.
	d.click(d.optionPoint(1, 0))
	d.click(d.optionPoint(2, 1))
	if !u.settings.Lister.FullRow() || u.settings.Lister.RowRightClick != app.RightClickName {
		t.Fatalf("whole row %v, right click %q", u.settings.Lister.FullRow(), u.settings.Lister.RowRightClick)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if u.pane(0).tv.list.NameOnly {
		t.Fatal("the list selects the name only still")
	}
}
