package ui

import (
	"os"
	"path/filepath"
	"testing"

	"gioui.org/io/key"
)

// TestRenameUnchangedSpace: leaving the rename editor on "a " without a
// change is no rename to "a", with Enter as with ↓; taking the space away is
// one, refused with a hint at the editor as a exists.
func TestRenameUnchangedSpace(t *testing.T) {
	d := newFileDriver(t, "a", "z")
	d.useQueue(&fakeRecycle{})
	l, tv := d.u.lister(), d.tv()
	long := `\\?\` + l.Path
	t.Cleanup(func() { os.RemoveAll(long) }) // TempDir cannot remove the name
	if err := os.WriteFile(long+`\a `, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	l.Refresh()
	d.waitFor("a with a space", func() bool { return l.IndexOf("a ") >= 0 })
	edit := func() {
		t.Helper()
		d.settleFocus()
		d.u.startRename(d.u.pane(0), l.IndexOf("a "))
		d.frame()
		d.frame()
		if txt, _ := renameText(tv); !tv.list.Renaming() || txt != "a " {
			t.Fatalf("editing %v, text %q", tv.list.Renaming(), txt)
		}
	}
	for _, k := range []key.Name{key.NameReturn, key.NameDownArrow} {
		edit()
		d.key(k, 0)
		d.frame()
		if n := len(d.u.jobs.q.Snapshot()); n != 0 {
			t.Fatalf("%s: %d jobs started", k, n)
		}
		if tv.list.Renaming() {
			if tv.renaming == "a " {
				t.Fatalf("%s: still on the entry", k)
			}
			d.key(key.NameEscape, 0)
		}
	}
	edit()
	d.key(key.NameEnd, 0)
	d.key(key.NameDeleteBackward, 0)
	d.key(key.NameReturn, 0)
	d.waitFor("editor again", func() bool { return tv.list.Renaming() && tv.list.RenameError() != "" })
	if tv.renaming != "a " {
		t.Fatalf("editing %q", tv.renaming)
	}
}

// TestTreeRenameUnchangedSpace: the same for a folder of the tree.
func TestTreeRenameUnchangedSpace(t *testing.T) {
	d, root := newTreeDriver(t, "a")
	d.useQueue(&fakeRecycle{})
	long := `\\?\` + root
	t.Cleanup(func() { os.RemoveAll(long) })
	if err := os.Mkdir(long+`\a `, 0o755); err != nil {
		t.Fatal(err)
	}
	expandTreeRoot(d, root, "a ")
	m, v := d.u.tree.model, d.u.tree.view
	d.clickMods(d.treeLabelPoint(indexOfNode(m, treeNodeOf(m, filepath.Join(root, "a ")))), 0, false)
	d.settleFocus()
	d.key(key.NameF2, 0)
	d.settleFocus()
	if !v.Renaming() {
		t.Fatal("F2 did not start renaming")
	}
	d.key(key.NameReturn, 0)
	d.frame()
	if n := len(d.u.jobs.q.Snapshot()); n != 0 || v.Renaming() {
		t.Fatalf("%d jobs started, editing %v", n, v.Renaming())
	}
}
