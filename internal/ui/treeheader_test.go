package ui

import (
	"path/filepath"
	"testing"

	"gioui.org/f32"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
)

// headerButton is the window position of button i of the tree header.
func (d *uiDriver) headerButton(i int) f32.Point {
	h := d.u.tree.top // the header's height
	x := d.u.tree.split.BarPos() - (3-i)*h + h/2
	return f32.Pt(float32(x), float32(h/2))
}

// The tree header collapses all folders, switches following the lister
// (tree.follow of the settings) and hides the tree (Rk).
func TestTreeHeader(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	d, root := newTreeDriver(t, filepath.Join("sub", "inner"), "other")
	u, m := d.u, d.u.tree.model
	if u.tree.top <= 0 {
		t.Fatal("no header above the tree")
	}

	// Expand the revealed folder and sub below it.
	node := func(path string) *app.Node {
		for i := range m.Len() {
			if n := m.Node(i); app.SamePath(n.Path, path) && n.Kind == app.NodeDir {
				return n
			}
		}
		return nil
	}
	r := node(root)
	m.Toggle(r)
	d.waitFor("sub listed", func() bool { return node(filepath.Join(root, "sub")) != nil })
	m.Toggle(node(filepath.Join(root, "sub")))
	d.waitFor("inner listed", func() bool { return node(filepath.Join(root, "sub", "inner")) != nil })
	groups := m.CollapsedGroups()

	d.clickMods(d.headerButton(0), 0, false) // collapse all
	d.frame()
	if r.Expanded || node(filepath.Join(root, "sub")) != nil {
		t.Fatal("collapse all left the folders open")
	}
	if n := m.Node(m.Cursor); !app.SamePath(n.Path, root) {
		t.Fatalf("cursor moved to %q", n.Path)
	}
	for p := r.Parent; p != nil; p = p.Parent {
		if !p.Expanded {
			t.Fatalf("the way to the cursor was collapsed at %q", p.Label)
		}
	}
	if got := m.CollapsedGroups(); len(got) != len(groups) {
		t.Fatalf("groups changed: %v, were %v", got, groups)
	}

	// Follow off: navigating does not move the tree; on again: it does.
	d.clickMods(d.headerButton(1), 0, false)
	if m.Follow {
		t.Fatal("follow still on")
	}
	// One value, in the settings; the session no longer keeps it.
	if s := u.Snapshot(); s.Tree.Follow != nil || u.settings.Tree.Follow {
		t.Fatalf("session follow %v, settings %v", s.Tree.Follow, u.settings.Tree.Follow)
	}
	other := filepath.Join(root, "other")
	u.lister().Navigate(other)
	d.settle()
	if d.treeOn(other)() {
		t.Fatal("the tree followed with follow off")
	}
	d.clickMods(d.headerButton(1), 0, false)
	d.waitFor("tree follows again", d.treeOn(other))

	// A session from before M7d1b restores follow off.
	off := false
	s := u.Snapshot()
	s.Tree.Follow = &off
	d2 := newDriver(t)
	d2.u.Restore(s)
	if d2.u.tree.model.Follow {
		t.Fatal("follow off not restored")
	}

	// Hide.
	d.clickMods(d.headerButton(2), 0, false)
	if u.tree.show {
		t.Fatal("tree still shown")
	}
}
