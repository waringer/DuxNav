package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// press sends a press and release of buttons at window position p.
func (d *uiDriver) press(p f32.Point, buttons pointer.Buttons) {
	d.now += time.Second // never a double click
	d.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p, Time: d.now},
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: buttons, Position: p, Time: d.now},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p, Time: d.now},
	)
	d.frame()
}

// newDirDriver opens a new folder with the subfolders dirs, tree hidden.
func newDirDriver(t *testing.T, dirs ...string) (*uiDriver, string) {
	t.Helper()
	root := t.TempDir()
	for _, n := range dirs {
		if err := os.Mkdir(filepath.Join(root, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	return d, root
}

// navPoint is the window position of navigation button a of pane 0.
func (d *uiDriver) navPoint(a widget.NavAction) f32.Point {
	bh := float32(d.u.th.BarHeight)
	o := d.u.paneOrigin[0]
	return f32.Pt(float32(o.X)+(float32(a)+0.5)*bh, float32(o.Y)+markerHeight+bh/2)
}

// TestNavButtonCommands: the navigation buttons, the right click on ★ and
// the mouse buttons 4/5 run commands; Up is not available in This PC.
func TestNavButtonCommands(t *testing.T) {
	d, root := newDirDriver(t, "sub")
	u := d.u
	l := u.lister()
	sub := filepath.Join(root, "sub")
	l.Navigate(sub)
	d.settle()
	step := func(what string, p f32.Point, b pointer.Buttons, want string) {
		t.Helper()
		d.press(p, b)
		d.settle()
		if !app.SamePath(l.Path, want) {
			t.Fatalf("%s: %q, want %q", what, l.Path, want)
		}
	}
	step("Back", d.navPoint(widget.NavBack), pointer.ButtonPrimary, root)
	step("Forward", d.navPoint(widget.NavForward), pointer.ButtonPrimary, sub)
	step("Up", d.navPoint(widget.NavUp), pointer.ButtonPrimary, root)
	in := d.rowPoint(0)
	step("button 4", in, pointer.ButtonQuaternary, sub)
	step("button 5", in, pointer.ButtonQuinary, root)

	if u.favorites.Index(root) >= 0 {
		t.Fatal("root is a favorite already")
	}
	d.press(d.navPoint(widget.NavFavorite), pointer.ButtonSecondary)
	if u.favorites.Index(root) < 0 {
		t.Fatal("right click on ★ did not add the folder")
	}
	d.press(d.navPoint(widget.NavFavorite), pointer.ButtonSecondary)
	if u.favorites.Index(root) >= 0 {
		t.Fatal("right click on ★ did not remove the folder")
	}

	x := cmdTarget{p: u.pane(0)}
	if u.commandDisabled(x, "Go UP") {
		t.Fatal("Go UP disabled in a folder")
	}
	l.Navigate(app.ThisPC)
	d.settle()
	if !u.commandDisabled(x, "Go UP") {
		t.Fatal("Go UP available in This PC")
	}
}

// TestTabBarCommands: a click on a tab runs Tab SELECT on it (on the
// current, soft locked tab it returns), the middle button Tab CLOSE on the
// clicked tab, + Tab NEW; Tab SELECT from the command bar returns too.
func TestTabBarCommands(t *testing.T) {
	d, root := newDirDriver(t, "alpha", "beta")
	u := d.u
	pane := u.ws.Panes[0]
	alpha, beta := filepath.Join(root, "alpha"), filepath.Join(root, "beta")
	u.addTab(0, alpha, 0, false, u.lister())
	d.settle()
	l := pane.Tabs[0]
	l.SetLock(app.LockSoft)
	l.Navigate(beta)
	d.settle()
	tabPoint := func(i int) f32.Point {
		r := u.panes[0].tabs.TabRect(i)
		return f32.Pt(float32(r.Min.X+10), d.tabBarY())
	}

	d.press(tabPoint(0), pointer.ButtonPrimary) // the current tab
	d.settle()
	if pane.Current != 0 || !app.SamePath(l.Path, root) {
		t.Fatalf("click on the current soft locked tab: current %d path %q", pane.Current, l.Path)
	}
	l.Navigate(beta)
	d.settle()
	d.runBar("Tab SELECT")
	d.settle()
	if !app.SamePath(l.Path, root) {
		t.Fatalf("Tab SELECT: path %q", l.Path)
	}

	d.press(tabPoint(1), pointer.ButtonPrimary)
	d.settle()
	if pane.Current != 1 || !app.SamePath(u.lister().Path, alpha) {
		t.Fatalf("click on tab 1: current %d", pane.Current)
	}

	// The middle button closes the clicked tab, not the current one.
	d.press(tabPoint(0), pointer.ButtonTertiary)
	d.settle()
	if len(pane.Tabs) != 1 || !app.SamePath(pane.Tabs[0].Path, alpha) {
		t.Fatalf("middle click on tab 0: %d tabs, left %q", len(pane.Tabs), pane.Tabs[0].Path)
	}
	// The last tab is not closed, without a dialog.
	d.press(tabPoint(0), pointer.ButtonTertiary)
	if len(pane.Tabs) != 1 || u.dlg.IsOpen() {
		t.Fatalf("last tab: %d tabs, dialog %v", len(pane.Tabs), u.dlg.IsOpen())
	}

	r := u.panes[0].tabs.PlusRect()
	d.press(f32.Pt(float32(r.Min.X+r.Dx()/2), d.tabBarY()), pointer.ButtonPrimary)
	d.settle()
	if len(pane.Tabs) != 2 || pane.Current != 1 {
		t.Fatalf("+: %d tabs, current %d", len(pane.Tabs), pane.Current)
	}
}

// TestListClickCommands: a double click runs Open on the entry, the middle
// button Open NEWTAB: a folder opens in a tab behind, a file does nothing
// (no dialog); Open NEWTAB on a file is not available.
func TestListClickCommands(t *testing.T) {
	d, root := newDirDriver(t, "dir")
	if err := os.WriteFile(filepath.Join(root, "file.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	u := d.u
	l := u.lister()
	l.Refresh()
	d.settle()
	pane := u.ws.Panes[0]
	if l.Len() != 2 || l.Entry(1).Name != "file.txt" {
		t.Fatalf("entries: %d", l.Len())
	}

	d.press(d.rowPoint(1), pointer.ButtonTertiary) // the file
	if len(pane.Tabs) != 1 || u.dlg.IsOpen() {
		t.Fatalf("middle click on a file: %d tabs, dialog %v", len(pane.Tabs), u.dlg.IsOpen())
	}
	if err := commands.Check(&cmdCtx{cmdTarget: entryTarget(u.pane(0), 1), u: u}, "Open NEWTAB"); !isDisabled(err) {
		t.Fatalf("Open NEWTAB on a file: %v", err)
	}
	if err := commands.Check(&cmdCtx{cmdTarget: entryTarget(u.pane(0), 1), u: u}, "Open OTHER"); !isDisabled(err) {
		t.Fatalf("Open OTHER on a file: %v", err)
	}
	d.press(d.rowPoint(0), pointer.ButtonTertiary) // the folder
	if len(pane.Tabs) != 2 || pane.Current != 0 || !app.SamePath(pane.Tabs[1].Path, filepath.Join(root, "dir")) {
		t.Fatalf("middle click on a folder: %d tabs, current %d", len(pane.Tabs), pane.Current)
	}

	// Double click on the folder in row 0.
	p := d.rowPoint(0)
	d.now += time.Second
	for range 2 {
		d.router.Queue(
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p, Time: d.now},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p, Time: d.now},
		)
	}
	d.frame()
	d.settle()
	if !app.SamePath(l.Path, filepath.Join(root, "dir")) {
		t.Fatalf("double click: %q", l.Path)
	}
}

// TestTreeClickCommands: the middle button runs Tree OPEN NEWTAB
// BACKGROUND on its node; on a group without a location nothing happens.
func TestTreeClickCommands(t *testing.T) {
	d, root := newTreeDriver(t, "a")
	u := d.u
	m := u.tree.model
	pane := u.ws.Panes[0]
	expandTreeRoot(d, root, "a")
	a := filepath.Join(root, "a")
	row := -1
	for i := range m.Len() {
		if m.Node(i) == treeNodeOf(m, a) {
			row = i
		}
	}
	d.press(d.treePoint(row, 150), pointer.ButtonTertiary)
	d.settle()
	if len(pane.Tabs) != 2 || pane.Current != 0 || !app.SamePath(pane.Tabs[1].Path, a) {
		t.Fatalf("middle click: %d tabs, current %d", len(pane.Tabs), pane.Current)
	}
	// Row 0 is the first group header.
	if n := m.Node(0); n.Kind != app.NodeGroup || n.Navigable() {
		t.Fatalf("row 0: %v", n.Kind)
	}
	d.press(d.treePoint(0, 150), pointer.ButtonTertiary)
	if len(pane.Tabs) != 2 || u.dlg.IsOpen() {
		t.Fatalf("middle click on a group: %d tabs, dialog %v", len(pane.Tabs), u.dlg.IsOpen())
	}
	d.key(key.NameEscape, 0) // the clicks focused the tree: back to the list
	d.settleFocus()
	d.runBar("Tree OPEN BACKGROUND")
	if h := d.tv().cmdBar.Hint; !strings.Contains(h, "BACKGROUND needs NEWTAB") {
		t.Fatalf("BACKGROUND without NEWTAB: hint %q", h)
	}
	d.closeBar()
	if err := commands.Check(&cmdCtx{cmdTarget: u.treeTarget(treeNodeOf(m, a)), u: u}, "Tree OPEN NEWTAB BACKGROUND"); err != nil {
		t.Fatalf("Tree OPEN NEWTAB BACKGROUND: %v", err)
	}
}
