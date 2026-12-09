package ui

import (
	"errors"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// treeNodeOf returns the folder node of path in the tree, nil if none is
// shown.
func treeNodeOf(m *app.Tree, path string) *app.Node {
	for i := range m.Len() {
		if n := m.Node(i); n.Kind == app.NodeDir && app.SamePath(n.Path, path) {
			return n
		}
	}
	return nil
}

// expandTreeRoot expands the folder node of root and waits for its
// children.
func expandTreeRoot(d *uiDriver, root, child string) {
	d.t.Helper()
	m := d.u.tree.model
	m.Toggle(treeNodeOf(m, root))
	d.waitFor("children", func() bool { return treeNodeOf(m, filepath.Join(root, child)) != nil })
}

// treeMenuItems opens the tree menu of n and returns its own items.
func treeMenuItems(d *uiDriver, n *app.Node) []widget.MenuItem {
	d.u.treeMenu(n, image.Pt(50, 50), false)
	d.frame()
	return d.u.menu.Menu(0).Items
}

// TestTreeKeysCommands: Ctrl+D in the tree adds and removes the cursor
// node; Del removes only favorite nodes, not a folder that is a favorite.
func TestTreeKeysCommands(t *testing.T) {
	d, root := newTreeDriver(t, "a")
	u := d.u
	d.key("E", key.ModShortcut|key.ModShift)
	d.settleFocus()
	if !u.tree.focused || !d.treeOn(root)() {
		t.Fatal("tree not focused on root")
	}
	d.key("D", key.ModShortcut)
	if u.favorites.Index(root) < 0 {
		t.Fatal("Ctrl+D did not add the cursor node")
	}
	d.settleFocus()
	d.waitFor("cursor on the folder node", d.treeOn(root))
	d.key(key.NameDeleteForward, 0)
	if u.favorites.Index(root) < 0 {
		t.Fatal("Del on a plain folder removed its favorite")
	}
	d.key("D", key.ModShortcut)
	if u.favorites.Index(root) >= 0 {
		t.Fatal("Ctrl+D did not remove")
	}
}

// TestTreeMenuExplicitNode: the tree menu works on its node, even if the
// cursor moves meanwhile.
func TestTreeMenuExplicitNode(t *testing.T) {
	d, root := newTreeDriver(t, "a", "b")
	m := d.u.tree.model
	expandTreeRoot(d, root, "a")
	// The lister's cursor is on a (its first entry): node b differs from
	// both cursors.
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	nb := treeNodeOf(m, b)
	if e, ok := d.u.lister().CursorEntry(); !ok || e.Name != "a" {
		t.Fatalf("lister cursor %v %v", e, ok)
	}

	treeMenuItems(d, nb)
	m.SetCursor(indexOfNode(m, treeNodeOf(m, a)))
	clickMenuItem(d, "Copy path")
	d.frame()
	if _, data, ok := d.router.WriteClipboard(); !ok || !app.SamePath(string(data), b) {
		t.Fatalf("Copy path: %q %v", data, ok)
	}

	treeMenuItems(d, nb)
	m.SetCursor(indexOfNode(m, treeNodeOf(m, a)))
	clickMenuItem(d, "Open")
	d.waitFor("open", func() bool { return app.SamePath(d.u.lister().Path, b) && !d.u.lister().Loading })
}

// TestTreeMenuShortcuts: the key texts come from the tree's bindings;
// Move up is greyed out for the first favorite.
func TestTreeMenuShortcuts(t *testing.T) {
	d, root := newTreeDriver(t, "a", "b")
	u, m := d.u, d.u.tree.model
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	u.favorites.Add(a)
	u.favorites.Add(b)
	d.frame()
	fav := m.Group(app.GroupFavorites)

	check := func(what string, items []widget.MenuItem, want map[string]string) {
		t.Helper()
		got := menuShortcuts(items, nil)
		for label, k := range want {
			if s, ok := got[label]; !ok || s != k {
				t.Errorf("%s: %q shows %q (%v), want %q", what, label, s, ok, k)
			}
		}
	}
	items := treeMenuItems(d, fav.Children[0])
	check("favorite", items, map[string]string{
		"Open": "Enter", "Open in new tab": "", "Rename": "F2",
		"Remove from favorites": "Del", "Refresh": "F5", "Hide folder tree": "F8",
		"Collapse all": "", "Copy": "",
	})
	for _, it := range items {
		if it.Label == "Move up" && !it.Disabled || it.Label == "Move down" && it.Disabled {
			t.Errorf("first favorite: %q disabled %v", it.Label, it.Disabled)
		}
	}
	u.menu.Close()
	check("folder", treeMenuItems(d, treeNodeOf(m, root)), map[string]string{
		"Add to favorites": "Ctrl+D", "Open": "Enter",
	})
	u.menu.Close()
}

// TestTreeCommands: Tree and Favorite MOVE from the command bar.
func TestTreeCommands(t *testing.T) {
	d, root := newTreeDriver(t, "a", "b")
	u, m := d.u, d.u.tree.model
	tv := d.tv()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	u.favorites.Add(a)
	u.favorites.Add(b)
	d.frame()

	d.runBar("Favorite MOVE=down PATH=" + command.Quote(a))
	if u.favorites.Items[0].Path != b || u.favorites.Items[1].Path != a {
		t.Fatalf("MOVE=down: %v", u.favorites.Items)
	}
	for _, line := range []string{
		"Favorite MOVE=down PATH=" + command.Quote(a),  // already last
		"Favorite MOVE=up PATH=" + command.Quote(root), // no favorite
	} {
		d.runBar(line)
		if !strings.Contains(tv.cmdBar.Hint, "not available here") {
			t.Fatalf("%s: hint %q", line, tv.cmdBar.Hint)
		}
		d.closeBar()
	}
	// Only favorites and plain folders are renamed, not a group header.
	m.SetCursor(indexOfNode(m, m.Group(app.GroupFavorites)))
	d.runBar("Tree RENAME")
	if !strings.Contains(tv.cmdBar.Hint, "not available here") {
		t.Fatalf("Tree RENAME on a group: hint %q", tv.cmdBar.Hint)
	}
	d.closeBar()

	expandTreeRoot(d, root, "a")
	r := treeNodeOf(m, root)
	d.runBar("Tree COLLAPSEALL")
	if r.Expanded {
		t.Fatal("COLLAPSEALL")
	}
	d.runBar("Tree FOLLOW=off")
	if m.Follow {
		t.Fatal("FOLLOW=off")
	}
	d.runBar("Tree FOLLOW=toggle")
	if !m.Follow {
		t.Fatal("FOLLOW=toggle")
	}
	d.runBar("Tree FOLLOW=on")
	if !m.Follow {
		t.Fatal("FOLLOW=on switched it off")
	}
}

// serverNode returns the node of server under Network, nil if none.
func serverNode(m *app.Tree, server string) *app.Node {
	for _, n := range m.Group(app.GroupNetwork).Children {
		if app.SamePath(n.Path, server) {
			return n
		}
	}
	return nil
}

// TestTreeForgetServers: a visited server is removed from Network by its
// menu, Tree DELETE and Del; one with a favorite on it stays and has no
// entry. "Clear recent servers" at the group forgets the rest.
func TestTreeForgetServers(t *testing.T) {
	d, _ := newTreeDriver(t)
	u, m := d.u, d.u.tree.model
	a, b, c, f := `\\f2c-a`, `\\f2c-b`, `\\f2c-c`, `\\f2c-fav`
	m.SetRecentServers([]string{a, b, c, f})
	u.favorites.Add(f + `\share`)
	d.frame()
	has := func(items []widget.MenuItem, label string) bool {
		return slices.ContainsFunc(items, func(it widget.MenuItem) bool { return it.Label == label })
	}

	if !has(treeMenuItems(d, serverNode(m, a)), "Remove from list") {
		t.Fatal("visited server: no Remove from list")
	}
	clickMenuItem(d, "Remove from list")
	d.frame()
	if serverNode(m, a) != nil || m.IsRecentServer(a) {
		t.Fatal("menu did not remove the server")
	}
	if has(treeMenuItems(d, serverNode(m, f)), "Remove from list") {
		t.Fatal("server of a favorite offers Remove from list")
	}
	u.menu.Close()
	if err := u.runCommandOn(d.gtx(), u.treeTarget(serverNode(m, f)), "Tree DELETE", nil); !errors.Is(err, command.ErrDisabled) {
		t.Fatalf("Tree DELETE on the server of a favorite: %v", err)
	}

	// Del with the cursor on b.
	if err := d.runOn("Focus TREE"); err != nil {
		t.Fatal(err)
	}
	d.settleFocus()
	m.SetCursor(indexOfNode(m, serverNode(m, b)))
	d.frame()
	// Never Del on another node: a folder would go to the recycle bin.
	if n := m.CursorNode(); !u.tree.focused || n == nil || n.Kind != app.NodeServer {
		t.Fatalf("before Del: tree focused %v, cursor %v", u.tree.focused, n)
	}
	d.key(key.NameDeleteForward, 0)
	d.frame()
	if serverNode(m, b) != nil {
		t.Fatal("Del did not remove the server")
	}
	if n := m.CursorNode(); n == nil {
		t.Fatal("no cursor node after Del")
	}

	group := m.Group(app.GroupNetwork)
	if !has(treeMenuItems(d, group), "Clear recent servers") {
		t.Fatal("Network: no Clear recent servers")
	}
	clickMenuItem(d, "Clear recent servers")
	d.frame()
	if len(m.RecentServers) != 0 || serverNode(m, c) != nil || serverNode(m, f) == nil {
		t.Fatalf("clear: recent %v, servers %v", m.RecentServers, len(group.Children))
	}
	if has(treeMenuItems(d, group), "Clear recent servers") {
		t.Fatal("Clear recent servers without servers")
	}
	u.menu.Close()
	if err := d.runOn("Tree CLEARSERVERS"); !errors.Is(err, command.ErrDisabled) {
		t.Fatalf("CLEARSERVERS without servers: %v", err)
	}
}
