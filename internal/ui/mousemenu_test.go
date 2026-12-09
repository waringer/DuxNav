package ui

import (
	"image"
	"path/filepath"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// menuHas reports whether the open menu has an item labelled label.
func (d *uiDriver) menuHas(label string) bool {
	m := d.u.menu
	return m.IsOpen() && slices.ContainsFunc(m.Menu(0).Items, func(it widget.MenuItem) bool { return it.Label == label })
}

// menuPick chooses the item label of the open top menu with the keyboard
// (Home, Down, Enter), since menus have no mnemonics.
func (d *uiDriver) menuPick(label string) {
	d.t.Helper()
	m := d.u.menu
	if !m.IsOpen() {
		d.t.Fatalf("no menu open to pick %q", label)
	}
	steps := -1
	for _, it := range m.Menu(0).Items {
		if it.Separator || it.Disabled {
			continue
		}
		steps++
		if it.Label == label {
			d.key(key.NameHome, 0)
			for range steps {
				d.key(key.NameDownArrow, 0)
			}
			d.key(key.NameReturn, 0)
			return
		}
	}
	d.t.Fatalf("no item %q in the menu", label)
}

// menuAt reports whether the open menu has a corner at p: it opened
// there (flipped near the window edge).
func (d *uiDriver) menuAt(p image.Point) bool {
	d.frame()
	r := d.u.menu.Rect(0)
	near := func(a, b int) bool { return a-b <= 1 && b-a <= 1 }
	return (near(r.Min.X, p.X) || near(r.Max.X, p.X)) && (near(r.Min.Y, p.Y) || near(r.Max.Y, p.Y))
}

// closeMenu closes the open menu.
func (d *uiDriver) closeMenu() {
	d.u.menu.Close()
	d.settle()
}

// gtx is a context for the window's positions (1 px per dp, as the
// driver).
func (d *uiDriver) gtx() layout.Context {
	return layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: d.router.Source()}
}

// TestRightClickDefaults: by default the right click opens the context
// menu with any modifiers, with Shift the extended one.
func TestRightClickDefaults(t *testing.T) {
	for _, target := range []string{"ListEntry", "ListBackground", "TreeFolder", "TreeBackground"} {
		for mods, want := range map[key.Modifiers]string{
			0:                           "ContextMenu",
			key.ModCtrl:                 "ContextMenu",
			key.ModShift:                "ContextMenu EXTENDED",
			key.ModShift | key.ModCtrl:  "ContextMenu EXTENDED",
			key.ModAlt | key.ModCommand: "ContextMenu",
		} {
			if l := mouseLine(defaultMouseBindings, target, "RightClick", mods); l != want {
				t.Errorf("%v+%s RightClick: %q, want %q", mods, target, l, want)
			}
		}
	}
	for _, target := range []string{"Tab", "TabBar"} {
		if l := mouseLine(defaultMouseBindings, target, "RightClick", key.ModShift); l != "ContextMenu TAB" {
			t.Errorf("Shift+%s RightClick: %q", target, l)
		}
	}
}

// TestContextMenuCommand: ContextMenu opens below the cursor from a key,
// ContextMenu TAB the menu of the current tab below it.
func TestContextMenuCommand(t *testing.T) {
	d, _ := newDirDriver(t, "dir")
	u := d.u
	d.key(key.NameDownArrow, 0)
	d.key(key.NameF10, key.ModShift)
	d.frame()
	if !d.menuHas("Open") || !d.menuAt(u.cursorMenuPos(d.gtx(), u.pane(0))) {
		t.Fatalf("Shift+F10: menu %v at %v", u.menu.IsOpen(), u.menu.Rect(0))
	}
	d.closeMenu()
	d.runBar("ContextMenu TAB")
	d.frame()
	if !d.menuHas("Duplicate") || !d.menuAt(u.tabMenuPos(d.gtx(), 0, 0)) {
		t.Fatalf("ContextMenu TAB: menu %v at %v, want %v", u.menu.IsOpen(), u.menu.Rect(0), u.tabMenuPos(d.gtx(), 0, 0))
	}
	d.closeMenu()

	// FOLDER: the folder's menu below the cursor, the selection untouched.
	l := u.lister()
	l.ClearSelection()
	d.runBar("ContextMenu FOLDER")
	d.frame()
	if !d.menuHas("Refresh") || d.menuHas("Open") || !d.menuAt(u.cursorMenuPos(d.gtx(), u.pane(0))) {
		t.Fatalf("ContextMenu FOLDER: menu %v at %v", u.menu.IsOpen(), u.menu.Rect(0))
	}
	if n := len(l.SelectedNames()); n != 0 {
		t.Fatalf("ContextMenu FOLDER: %d selected", n)
	}
}

// TestMouseMenus: by default a right click opens the menu of what was
// clicked at the pointer; bound otherwise, it runs that instead.
func TestMouseMenus(t *testing.T) {
	d, root := newDirDriver(t, "dir")
	u := d.u
	l := u.lister()
	pane := u.ws.Panes[0]
	tabs := &u.panes[0].tabs
	tabPt := func() f32.Point { return f32.Pt(float32(tabs.TabRect(0).Min.X+10), d.tabBarY()) }
	barPt := func() f32.Point { return f32.Pt(float32(tabs.PlusRect().Max.X+40), d.tabBarY()) }

	d.clickMods(d.rowPoint(0), 0, true)
	d.frame()
	if !d.menuHas("Open") || !d.menuAt(pt(d.rowPoint(0))) || !l.IsSelected(0) {
		t.Fatalf("right click on an entry: menu %v at %v, selected %v", u.menu.IsOpen(), u.menu.Rect(0), l.IsSelected(0))
	}
	d.closeMenu()
	d.clickMods(tabPt(), 0, true)
	if !d.menuHas("Duplicate") || !d.menuAt(pt(tabPt())) {
		t.Fatal("right click on a tab: no tab menu at the pointer")
	}
	d.closeMenu()
	d.clickMods(barPt(), 0, true)
	if !d.menuHas("New tab") || d.menuHas("Duplicate") {
		t.Fatal("right click on the tab bar: no bar menu")
	}
	d.closeMenu()

	setMouse(t, u, map[string]*string{
		"ListEntry RightClick": ptr("Open"),
		"Tab RightClick":       ptr("Tab NEW"),
		"TabBar RightClick":    nil,
	})
	d.clickMods(d.rowPoint(0), 0, true)
	d.settle()
	if u.menu.IsOpen() || !app.SamePath(l.Path, filepath.Join(root, "dir")) {
		t.Fatalf("right click bound to Open: menu %v, %q", u.menu.IsOpen(), l.Path)
	}
	d.clickMods(tabPt(), 0, true)
	d.settle()
	if u.menu.IsOpen() || len(pane.Tabs) != 2 {
		t.Fatalf("right click on a tab bound to Tab NEW: menu %v, %d tabs", u.menu.IsOpen(), len(pane.Tabs))
	}
	d.clickMods(barPt(), 0, true)
	d.frame()
	if u.menu.IsOpen() {
		t.Fatal("right click on the tab bar removed: a menu")
	}
}

// TestTreeMouseMenus: the right click on a tree folder and on the free
// tree opens their menus, or runs its binding.
func TestTreeMouseMenus(t *testing.T) {
	d, root := newTreeDriver(t, "sub")
	u := d.u
	m := u.tree.model
	expandTreeRoot(d, root, "sub")
	sub := filepath.Join(root, "sub")
	row := -1
	for i := range m.Len() {
		if m.Node(i) == treeNodeOf(m, sub) {
			row = i
		}
	}
	folder := d.treeLabelPoint(row)

	d.clickMods(folder, 0, true)
	d.frame()
	if !d.menuHas("Open") || !d.menuAt(pt(folder)) || m.Node(m.Cursor) != treeNodeOf(m, sub) {
		t.Fatalf("right click on a folder: menu %v at %v", u.menu.IsOpen(), u.menu.Rect(0))
	}
	d.closeMenu()
	// FOLDER from a key on a folder: the menu of the free tree.
	x := cmdTarget{p: u.pane(u.ws.Active), tree: true, node: treeNodeOf(m, sub)}
	if err := u.runCommandOn(d.gtx(), x, "ContextMenu FOLDER", nil); err != nil {
		t.Fatal(err)
	}
	d.frame()
	if !u.menu.IsOpen() || d.menuHas("Open") {
		t.Fatal("ContextMenu FOLDER in the tree: not the menu without a node")
	}
	d.closeMenu()
	setMouse(t, u, map[string]*string{"TreeFolder RightClick": ptr("Tree OPEN")})
	d.clickMods(folder, 0, true)
	d.settle()
	if u.menu.IsOpen() || !app.SamePath(u.lister().Path, sub) {
		t.Fatalf("right click bound to Tree OPEN: menu %v, %q", u.menu.IsOpen(), u.lister().Path)
	}

	// The free area: below the groups, all collapsed.
	for i := m.Len() - 1; i >= 0; i-- {
		if n := m.Node(i); n.Expanded {
			m.Toggle(n)
		}
	}
	d.settle()
	last, _ := u.treeRowTop(m.Len() - 1)
	free := f32.Pt(150, float32(last)+4*float32(u.th.RowHeight))
	if last+4*int(u.th.RowHeight) > 500 {
		t.Fatalf("no free area: %d rows", m.Len())
	}
	setMouse(t, u, nil)
	d.clickMods(free, 0, true)
	d.frame()
	if !u.menu.IsOpen() || d.menuHas("Open") || !d.menuAt(pt(free)) {
		t.Fatal("right click on the free tree: no menu without a node")
	}
	d.closeMenu()
	setMouse(t, u, map[string]*string{"TreeBackground MiddleClick": ptr("Set TREE=toggle")})
	d.press(free, pointer.ButtonTertiary)
	d.settle()
	if u.tree.show {
		t.Fatal("middle click on the free tree: not run")
	}
}

// TestListBackground: the free area of the list is a target of its own:
// a double click, the middle button, the right click (the folder's menu)
// and the buttons 4/5, which go to the lister unbound.
func TestListBackground(t *testing.T) {
	d, root := newDirDriver(t, "dir")
	u := d.u
	l := u.lister()
	dir := filepath.Join(root, "dir")
	l.Navigate(dir)
	d.settle()
	free := d.rowPoint(3)

	d.doubleClick(free, 0)
	d.settle()
	if !app.SamePath(l.Path, dir) {
		t.Fatalf("double click on the free list without a binding: %q", l.Path)
	}
	d.clickMods(free, 0, true)
	d.frame()
	if !d.menuHas("Refresh") || d.menuHas("Open") || !d.menuAt(pt(free)) {
		t.Fatal("right click on the free list: no folder menu at the pointer")
	}
	d.closeMenu()

	setMouse(t, u, map[string]*string{
		"ListBackground DoubleClick": ptr("Go UP"),
		"ListBackground MiddleClick": ptr("Tab NEW"),
	})
	d.doubleClick(free, 0)
	d.settle()
	if !app.SamePath(l.Path, root) {
		t.Fatalf("double click on the free list: %q", l.Path)
	}
	l = u.lister()
	l.Navigate(dir)
	d.settle()
	d.press(free, pointer.ButtonTertiary)
	d.settle()
	if n := len(u.ws.Panes[0].Tabs); n != 2 {
		t.Fatalf("middle click on the free list: %d tabs", n)
	}
	l = u.lister() // the new tab: something to go back to
	l.Navigate(root)
	d.settle()
	l.Navigate(dir)
	d.settle()
	d.press(free, pointer.ButtonQuaternary)
	d.settle()
	if !app.SamePath(l.Path, root) {
		t.Fatalf("button 4 on the free list: %q", l.Path)
	}
}
