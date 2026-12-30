package ui

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/config"
)

// useToolbarsFile points the configuration at a temporary directory with
// toolbars.json holding data ("": no file).
func useToolbarsFile(t *testing.T, data string) {
	t.Helper()
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	if data == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(dir, toolbarsFile), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// toolbarDriver starts a window (with toolbars.json holding data, "" for
// none) on a folder with files names.
func toolbarDriver(t *testing.T, data string, names ...string) *uiDriver {
	t.Helper()
	useToolbarsFile(t, data)
	root := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(root, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t)
	d.u.Start(nil, root)
	d.u.setTreeShown(false)
	d.settle()
	return d
}

// run runs command line in the active lister and settles.
func (d *uiDriver) run(line string) {
	d.t.Helper()
	if err := d.u.runCommandOn(d.gtx(), d.u.toolbarTarget(), line, nil); err != nil {
		d.t.Fatalf("%s: %v", line, err)
	}
	d.settle()
}

// toolAt returns the toolbar and the index of the button with text, or of
// the one without a text with that tip.
func (d *uiDriver) toolAt(text string) (bar, button int) {
	d.t.Helper()
	for j := range d.u.toolbars {
		for k, b := range d.u.toolbars[j].def.Buttons {
			if !b.Separator && b.label() == text {
				return j, k
			}
		}
	}
	d.t.Fatalf("no button %q", text)
	return 0, 0
}

// toolIndex returns the index of the button with text in its toolbar.
func (d *uiDriver) toolIndex(text string) int {
	d.t.Helper()
	_, k := d.toolAt(text)
	return k
}

// toolPoint returns the window position of the button with text.
func (d *uiDriver) toolPoint(text string) f32.Point {
	d.t.Helper()
	j, k := d.toolAt(text)
	r := d.u.toolbars[j].bar.Rect(k)
	if r.Empty() {
		d.t.Fatalf("button %q not shown", text)
	}
	r = r.Add(d.u.barRects[j].Min)
	return f32.Pt(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
}

// greyed reports whether the button with text was drawn greyed.
func (d *uiDriver) greyed(text string) bool {
	d.t.Helper()
	j, k := d.toolAt(text)
	return d.u.toolbars[j].greyed[k]
}

// Without toolbars.json the default toolbars show above the panes in one
// row; the buttons are greyed when their command has nothing to do.
func TestToolbarDefault(t *testing.T) {
	d := toolbarDriver(t, "", "a.txt", "b.txt")
	if d.u.dlg.IsOpen() {
		t.Fatalf("dialog %q: %s", d.u.dlg.Title, d.u.dlg.Text)
	}
	defs := defaultToolbars()
	if len(d.u.toolbars) != len(defs) {
		t.Fatalf("%d toolbars", len(d.u.toolbars))
	}
	for j, def := range defs {
		if tv := d.u.toolbars[j]; tv.def.Name != def.Name || !slices.Equal(labels(tv.def.Buttons), labels(def.Buttons)) {
			t.Fatalf("toolbar %d: %s %q", j, tv.def.Name, labels(tv.def.Buttons))
		}
	}
	if want := int(d.u.th.BarHeight) + 1; d.u.barTop != want {
		t.Fatalf("barTop %d, want %d", d.u.barTop, want)
	}
	for _, b := range []string{"Copy", "Move", "Rename", "New Folder", "Delete", "Cut", "Search this folder and below", "Select", "Command line", "Settings"} {
		if d.greyed(b) {
			t.Errorf("%s greyed", b)
		}
	}
	if !d.greyed("Undo") {
		t.Error("Undo not greyed without a job")
	}
	// Single lister: nothing to copy or move to.
	d.run("Set DUAL=off")
	for _, b := range []string{"Copy", "Move"} {
		if !d.greyed(b) {
			t.Errorf("%s not greyed with one lister", b)
		}
	}
	// An empty folder: nothing to delete, rename or cut.
	d.run("Go PATH=" + mkdir(t, filepath.Join(d.u.lister().Path, "empty")))
	for _, b := range []string{"Delete", "Rename", "Cut"} {
		if !d.greyed(b) {
			t.Errorf("%s not greyed in an empty folder", b)
		}
	}
}

// labels returns the texts of buttons bs ("-" for a separator).
func labels(bs []toolButton) []string {
	var out []string
	for _, b := range bs {
		s := b.Text
		if b.Separator {
			s = "-"
		}
		out = append(out, s)
	}
	return out
}

func mkdir(t *testing.T, p string) string {
	t.Helper()
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// A click runs the command in the active lister, the other one too; a
// greyed button does nothing.
func TestToolbarClick(t *testing.T) {
	d := toolbarDriver(t, "", "a.txt")
	d.useQueue(&fakeRecycle{})
	root := d.u.lister().Path
	other := mkdir(t, filepath.Join(root, "other"))
	d.run("Set DUAL=on")
	d.u.ws.Active = 1
	d.run("Go PATH=" + other)

	d.click(d.toolPoint("New Folder"))
	d.settleFocus()
	if !d.u.dlg.IsOpen() || d.u.dlg.Title != "New folders" {
		t.Fatalf("dialog %q open %v", d.u.dlg.Title, d.u.dlg.IsOpen())
	}
	d.typeText("x")
	d.key(key.NameReturn, 0)
	d.frame()
	if d.u.dlg.IsOpen() {
		t.Fatalf("dialog still open: %q", d.u.dlg.Text)
	}
	d.waitFor("folder", func() bool { return isDir(filepath.Join(other, "x")) })
	if isDir(filepath.Join(root, "x")) {
		t.Fatal("created in the inactive lister")
	}

	// Undo is greyed in a fresh window: a click does nothing.
	d2 := toolbarDriver(t, "", "a.txt")
	d2.wider = 200
	d2.frame()
	d2.click(d2.toolPoint("Undo"))
	d2.frame()
	if d2.u.dlg.IsOpen() || d2.u.menu.IsOpen() {
		t.Fatalf("greyed Undo opened %q", d2.u.dlg.Title)
	}
}

// A button whose command opens an input leaves the focus there: the
// command bar and the rename editor stay open.
func TestToolbarClickKeepsInput(t *testing.T) {
	d := toolbarDriver(t, "", "a.txt")
	d.wider = 200
	d.frame()
	tv := d.u.view(d.u.lister())

	d.click(d.toolPoint("Command line"))
	d.settleFocus()
	d.frame()
	if !tv.cmdBar.Open {
		t.Fatal("command bar closed after the click")
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if tv.cmdBar.Open {
		t.Fatal("Esc did not close the command bar")
	}

	d.click(d.toolPoint("Rename"))
	d.settleFocus()
	d.frame()
	if !tv.list.Renaming() {
		t.Fatal("rename editor closed after the click")
	}
}

// The tooltip names the key bound to the command.
func TestToolbarTip(t *testing.T) {
	d := toolbarDriver(t, "", "a.txt")
	d.wider = 200
	d.frame()
	tip := func(text string) string {
		p := d.toolPoint(text)
		d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p})
		d.frame()
		d.skew += time.Second
		d.frame()
		j, _ := d.toolAt(text)
		return d.u.toolbars[j].bar.TipShown()
	}
	for text, want := range map[string]string{
		"Rename":       "Rename (F2)",
		"Delete":       "Delete to the recycle bin (Del)",
		"Command line": "Command line (Ctrl+Shift+P)",
	} {
		if got := tip(text); got != want {
			t.Errorf("tip of %s: %q, want %q", text, got, want)
		}
	}
}

// Set TOOLBAR hides and shows the toolbars; the session keeps it.
func TestToolbarHide(t *testing.T) {
	d := toolbarDriver(t, "", "a.txt")
	d.run("Set TOOLBAR=off")
	d.frame()
	if d.u.barTop != 0 || d.u.paneOrigin[0].Y != 0 {
		t.Fatalf("hidden: barTop %d, pane at %v", d.u.barTop, d.u.paneOrigin[0])
	}
	s := d.u.Snapshot()
	if !s.ToolbarHidden {
		t.Fatal("session does not keep it hidden")
	}
	d2 := toolbarDriver(t, "", "a.txt")
	d2.u.Restore(s)
	d2.frame()
	if d2.u.barTop != 0 {
		t.Fatal("restored session shows the toolbar")
	}
	d2.run("Set TOOLBAR=toggle")
	d2.frame()
	if d2.u.barTop == 0 || d2.u.Snapshot().ToolbarHidden {
		t.Fatalf("toggled: barTop %d", d2.u.barTop)
	}
}

// Menus opened by key sit below the toolbars: the panes and the tree
// start there in window coordinates.
func TestToolbarOrigins(t *testing.T) {
	d := toolbarDriver(t, "", "a.txt")
	top := d.u.barTop
	if top == 0 || d.u.paneOrigin[0].Y != top {
		t.Fatalf("barTop %d, pane at %v", top, d.u.paneOrigin[0])
	}
	root := d.u.lister().Path
	d.run("Go PATH=" + mkdir(t, filepath.Join(root, "sub")))
	d.run("Go BACK MENU")
	nav := d.u.panes[0].navRect
	if !d.u.menu.IsOpen() || !d.menuAt(image.Pt(nav.Min.X, top+nav.Max.Y)) {
		t.Fatalf("history menu at %v, want below the back button at y %d", d.u.menu.Rect(0), top+nav.Max.Y)
	}
	d.closeMenu()

	d.u.setTreeShown(true)
	d.settle()
	if y, _ := d.u.treeRowTop(0); y != top+d.u.tree.top {
		t.Fatalf("tree row 0 at %d, want %d", y, top+d.u.tree.top)
	}
}

// Buttons that do not fit are in the menu of the more button.
func TestToolbarMore(t *testing.T) {
	var bs []string
	for i := range 20 {
		bs = append(bs, `{"text": "Select all `+strings.Repeat("x", i)+`", "command": "Select ALL"}`)
	}
	d := toolbarDriver(t, `{"version": 1, "toolbars": [{"buttons": [`+strings.Join(bs, ",")+`]}]}`, "a.txt")
	tv := &d.u.toolbars[0]
	hidden := tv.bar.Hidden()
	if hidden == 0 || hidden == 20 {
		t.Fatalf("first hidden %d", hidden)
	}
	r := tv.bar.MoreRect()
	d.click(f32.Pt(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2)))
	d.frame()
	if !d.u.menu.IsOpen() || len(d.u.menu.Menu(0).Items) != 20-hidden || !d.menuHas(tv.def.Buttons[19].Text) {
		t.Fatalf("more menu open %v", d.u.menu.IsOpen())
	}
	if !d.menuAt(image.Pt(r.Min.X, r.Max.Y)) && !d.menuAt(image.Pt(r.Max.X, r.Max.Y)) {
		t.Errorf("menu at %v, want below %v", d.u.menu.Rect(0), r)
	}
}

// toolbars.json: JSONC is read; bad toolbars, buttons and fields are left
// out one by one and reported.
func TestLoadToolbars(t *testing.T) {
	useToolbarsFile(t, `{
		"version": 1,
		// JSONC
		"toolbars": [
			{"name": "Main", "buttons": [
				{"text": "Good", "icon": "tabler:copy", "command": "Copy"},
				{"text": "Bad", "command": "Foo"},
				{"text": "Icon", "icon": "tabler:no-such", "command": "Copy"},
				{"text": "Format", "icon": "nonsense", "command": "Copy"},
				{"separator": true},
				{"separator": true, "command": "Copy"},
				{"txt": "Typo", "command": "Copy"},
				{"command": "Copy"},
				{"text": "Lines", "command": "Copy\nMove"},
				{"text": "File", "icon": "C:\\x.dll,3", "command": "Undo"},
				{"text": "List", "command": ["Go UP", "Go BACK"]},
				{"text": "Empty", "command": []},
				{"text": "Blank", "command": ["Go UP", " "]},
				{"text": "Second", "command": ["Go UP", "Foo"]},
				{"text": "Num", "command": 3},
			]},
			{"name": "Second", "bottons": []},
			{"buttons": [{"text": "Keys", "command": "Keymap"}]},
		],
		"extra": 1,
	}`)
	tbs, _, ps := loadToolbars()
	if len(tbs) != 2 || !slices.Equal(labels(tbs[0].Buttons), []string{"Good", "-", "File", "List"}) || len(tbs[0].Buttons[3].Command) != 2 || tbs[1].Buttons[0].Text != "Keys" {
		t.Fatalf("toolbars %+v", tbs)
	}
	if len(ps) != 1 {
		t.Fatalf("messages %q", ps)
	}
	for _, want := range []string{
		toolbarsFile + " has errors",
		`toolbar "Main", button 2 (Bad): unknown command "Foo"`,
		`button 3 (Icon): unknown icon "tabler:no-such"`,
		`button 4 (Format): icon "nonsense" is neither`,
		`button 6 (Copy): a separator has no other fields`,
		`button 7 (Copy): json: unknown field "txt"`,
		`button 8 (Copy): needs a text or an icon`,
		`button 9 (Lines): only one command line; use a list for several`,
		`button 12 (Empty): no command`,
		`button 13 (Blank): line 2: empty`,
		`button 14 (Second): line 2: unknown command "Foo"`,
		`button 15 (Num): command is neither a string nor a list of strings`,
		`toolbar 2: json: unknown field "bottons"`,
		`unknown field "extra"`,
	} {
		if !strings.Contains(errText(ps[0]), want) {
			t.Errorf("message lacks %q:\n%s", want, ps[0])
		}
	}
}

// A toolbars.json that cannot be read gives the default toolbars and a
// message at the start; the file stays.
func TestLoadToolbarsBroken(t *testing.T) {
	for _, data := range []string{`{"version": 1, "toolbars": [`, `{"version": 1}`, `{"version": 1, "toolbars": {}}`, `{"version": 3, "toolbars": []}`} {
		d := toolbarDriver(t, data)
		if !d.u.dlg.IsOpen() || d.u.dlg.Title != "Configuration" || !strings.Contains(d.u.dlg.Text, toolbarsFile+" cannot be read") {
			t.Fatalf("%s: dialog %q open %v: %s", data, d.u.dlg.Title, d.u.dlg.IsOpen(), d.u.dlg.Text)
		}
		if len(d.u.toolbars) != len(defaultToolbars()) || len(d.u.toolbars[0].def.Buttons) != len(defaultToolbars()[0].Buttons) {
			t.Fatalf("%s: not the default toolbars", data)
		}
		dir, _ := config.Dir()
		if got, _ := os.ReadFile(filepath.Join(dir, toolbarsFile)); string(got) != data {
			t.Fatalf("%s: file changed to %q", data, got)
		}
	}
}

// An empty list hides the toolbar: nothing above the panes.
func TestToolbarsEmpty(t *testing.T) {
	d := toolbarDriver(t, `{"version": 1, "toolbars": []}`)
	if d.u.dlg.IsOpen() || d.u.barTop != 0 {
		t.Fatalf("dialog %v, barTop %d", d.u.dlg.IsOpen(), d.u.barTop)
	}
}

// appearance.toolbarIcons=large makes the toolbar icons 24 and the toolbar
// row higher from the next frame on, the panes moving down by as much;
// small makes it as before.
func TestToolbarLargeIcons(t *testing.T) {
	d := toolbarDriver(t, "", "a.txt")
	t.Cleanup(d.u.settingsSaver.wait)
	top, paneY := d.u.barTop, d.u.paneOrigin[0].Y
	if top != int(d.u.th.BarHeight)+1 {
		t.Fatalf("small: barTop %d", top)
	}
	d.run("Settings appearance.toolbarIcons=large")
	grow := max(int(d.u.th.BarHeight), int(largeToolbarIcon)+8) - int(d.u.th.BarHeight)
	if grow == 0 {
		t.Fatal("the bar height leaves no room to grow")
	}
	if d.u.toolbars[0].bar.Icon != largeToolbarIcon || d.u.barTop != top+grow || d.u.paneOrigin[0].Y != paneY+grow {
		t.Fatalf("large: icon %v, barTop %d (was %d), pane at %d (was %d)", d.u.toolbars[0].bar.Icon, d.u.barTop, top, d.u.paneOrigin[0].Y, paneY)
	}
	if r := d.u.toolbars[0].bar.Rect(0); r.Dy() != top+grow-1 {
		t.Fatalf("large: first button %v", r)
	}
	d.run("Settings appearance.toolbarIcons=small")
	if d.u.toolbars[0].bar.Icon != d.u.th.UIIcon || d.u.barTop != top || d.u.paneOrigin[0].Y != paneY {
		t.Fatalf("small again: icon %v, barTop %d, pane at %d", d.u.toolbars[0].bar.Icon, d.u.barTop, d.u.paneOrigin[0].Y)
	}
}
