package ui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gioui.org/io/key"
	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/app"
)

// treeChildren returns the labels of the children of the tree's folder
// node of path, nil if it is not in the tree or not loaded.
func treeChildren(m *app.Tree, path string) []string {
	for i := range m.Len() {
		n := m.Node(i)
		if n.Kind != app.NodeDir || !app.SamePath(n.Path, path) || !n.Loaded || n.Loading {
			continue
		}
		out := []string{}
		for _, c := range n.Children {
			out = append(out, c.Label)
		}
		return out
	}
	return nil
}

// TestSettingsTree: the page "Tree" switches hidden and system folders in
// the tree at once and saves them; follow is one value, written by the
// panel, the tree header's command and a session from before M7d1b.
func TestSettingsTree(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1, "tree": {"follow": true, "showHidden": false}}`)
	u, p, m := d.u, &d.u.setPanel, d.u.tree.model
	root := u.lister().Path
	for _, n := range []string{"a", "hid"} {
		if err := os.Mkdir(filepath.Join(root, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	hp, _ := windows.UTF16PtrFromString(filepath.Join(root, "hid"))
	if err := windows.SetFileAttributes(hp, windows.FILE_ATTRIBUTE_HIDDEN); err != nil {
		t.Fatal(err)
	}
	u.setTreeShown(true)
	d.settle()
	d.waitFor("tree on root", d.treeOn(root))
	m.Expand(m.CursorNode())
	d.waitFor("root listed", func() bool { return slices.Equal(treeChildren(m, root), []string{"a"}) })

	// Ctrl+Shift+Tab from the first page goes round to the last ones.
	d.openSettings()
	d.toTreePage()
	d.frame() // the checks of the page shown take their values
	if p.pages.Value != setPageTree {
		t.Fatalf("page %d", p.pages.Value)
	}
	const follow, hidden, system = 4, 5, 6 // in settingDefs
	if !p.checks[follow].Checked || p.checks[hidden].Checked || p.checks[system].Checked {
		t.Fatalf("checks %v %v %v", p.checks[follow].Checked, p.checks[hidden].Checked, p.checks[system].Checked)
	}

	// Show hidden folders: the tree lists hid at once; system folders
	// follow as long as showSystem is not in the file.
	d.key(key.NameTab, 0)
	d.key(key.NameTab, 0)
	d.settleFocus()
	if !p.checks[hidden].Focused() {
		t.Fatalf("Tab: stop %d", p.focusedStop())
	}
	d.key(key.NameSpace, 0)
	d.waitFor("hid in the tree", func() bool { return slices.Equal(treeChildren(m, root), []string{"a", "hid"}) })
	d.frame()
	if !p.checks[system].Checked || !m.ShowSystem {
		t.Fatal("system folders do not follow hidden ones")
	}
	tree := func() map[string]any {
		tr, _ := savedSettings(t, u, file)["tree"].(map[string]any)
		return tr
	}
	if tr := tree(); tr["showHidden"] != true || tr["follow"] != true || tr["showSystem"] != nil {
		t.Fatalf("saved %v", tr)
	}
	d.key(key.NameTab, 0)
	d.key(key.NameSpace, 0)
	if m.ShowSystem || u.settings.Tree.ShowSystem == nil || tree()["showSystem"] != false {
		t.Fatalf("system: tree %v, saved %v", m.ShowSystem, tree())
	}

	// Follow off in the panel; the header's command on again.
	d.key(key.NameTab, key.ModShift)
	d.key(key.NameTab, key.ModShift)
	d.key(key.NameSpace, 0)
	if m.Follow || tree()["follow"] != false {
		t.Fatalf("follow: tree %v, saved %v", m.Follow, tree())
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.runBar("Tree FOLLOW=on")
	if !m.Follow || tree()["follow"] != true {
		t.Fatalf("Tree FOLLOW=on: tree %v, saved %v", m.Follow, tree())
	}
	if s := u.Snapshot(); s.Tree.Follow != nil {
		t.Fatal("the session keeps follow")
	}

	// A session from before M7d1b: its value goes into settings.json.
	s := u.Snapshot()
	off := false
	s.Tree.Follow = &off
	u.Restore(s)
	if m := u.tree.model; m.Follow || tree()["follow"] != false {
		t.Fatalf("old session: tree %v, saved %v", m.Follow, tree())
	}

	u.focusList = true // as after the start
	d.settleFocus()
	d.runBar("Settings PAGE=tree")
	if !p.show || p.pages.Value != setPageTree {
		t.Fatalf("Settings PAGE=tree: shown %v, page %d", p.show, p.pages.Value)
	}
}
