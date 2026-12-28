package ui

import (
	"os"
	"path/filepath"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// thereExact reports whether an entry has exactly the name of path.
func thereExact(path string) bool {
	_, err := winpath.Lstat(path)
	return err == nil
}

// renameAll presses F2, replaces the whole name by name and accepts it.
func (d *uiDriver) renameAll(name string) {
	d.t.Helper()
	d.settleFocus()
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.key("A", key.ModShortcut)
	d.typeText(name)
	d.key(key.NameReturn, 0)
}

// F2 gives an entry the name as typed, blanks at both ends and a dot at the
// end included, beside the entry "a"; Ctrl+Z gives the old name back.
func TestRenameAsTyped(t *testing.T) {
	d := newFileDriver(t, "a", "b")
	d.useQueue(&fakeRecycle{})
	l := d.u.lister()
	t.Cleanup(func() { os.RemoveAll(`\\?\` + l.Path) }) // TempDir cannot remove these names
	old := "b"
	for _, name := range []string{"a.", "a ", " a", "a..", "b"} {
		d.waitFor("list", func() bool { d.frame(); return l.IndexOf(old) >= 0 })
		l.MoveCursor(l.IndexOf(old), false, false)
		d.renameAll(name)
		d.waitFor(name, func() bool {
			d.frame()
			return thereExact(filepath.Join(l.Path, name)) && l.IndexOf(name) >= 0 && d.u.jobs.q.Active() == 0
		})
		if thereExact(filepath.Join(l.Path, old)) || !thereExact(filepath.Join(l.Path, "a")) {
			t.Fatalf("%q -> %q: old name left or a gone", old, name)
		}
		if cur, _ := l.CursorEntry(); cur.Name != name {
			t.Errorf("%q: cursor on %q", name, cur.Name)
		}
		old = name
	}
	d.settleFocus()
	d.key("Z", key.ModShortcut)
	d.waitFor("undone", func() bool { d.frame(); return thereExact(filepath.Join(l.Path, "a..")) })
}

// The same for a folder of the tree; a name of blanks only is empty.
func TestTreeRenameAsTyped(t *testing.T) {
	d, root := newTreeDriver(t, "a", "b")
	d.useQueue(&fakeRecycle{})
	t.Cleanup(func() { os.RemoveAll(`\\?\` + root) })
	expandTreeRoot(d, root, "b")
	m, v := d.u.tree.model, d.u.tree.view
	old := "b"
	for _, name := range []string{"a.", "a "} {
		n := treeNodeOf(m, filepath.Join(root, old))
		d.clickMods(d.treeLabelPoint(indexOfNode(m, n)), 0, false)
		d.renameAll(name)
		d.waitFor(name, func() bool {
			d.frame()
			d.enterWhileInUse()
			return thereExact(filepath.Join(root, name)) && treeNodeOf(m, filepath.Join(root, name)) != nil
		})
		if thereExact(filepath.Join(root, old)) || !thereExact(filepath.Join(root, "a")) {
			t.Fatalf("%q -> %q: old name left or a gone", old, name)
		}
		old = name
	}
	d.clickMods(d.treeLabelPoint(indexOfNode(m, treeNodeOf(m, filepath.Join(root, old)))), 0, false)
	last := d.u.jobs.q.LastID() // not the length: the job before may just leave
	d.renameAll("  ")
	d.frame()
	if id := d.u.jobs.q.LastID(); !v.Renaming() || id != last {
		t.Errorf("blanks only: editing %v, %d jobs", v.Renaming(), id-last)
	}
}

// CreateFolder and the new folders dialog make the folders as typed; lines
// of blanks are skipped.
func TestCreateFolderAsTyped(t *testing.T) {
	d := newFileDriver(t)
	d.useQueue(&fakeRecycle{})
	root := d.u.lister().Path
	t.Cleanup(func() { os.RemoveAll(`\\?\` + root) })
	for _, name := range []string{"new.", "new ", `sub.\in `} {
		if err := d.runOn("CreateFolder NAME=" + command.Quote(name)); err != nil {
			t.Fatalf("%q: %v", name, err)
		}
		d.waitFor(name, func() bool { d.frame(); return thereExact(filepath.Join(root, name)) })
	}
	if thereExact(filepath.Join(root, "new")) || thereExact(filepath.Join(root, "sub")) {
		t.Error("made a folder without the end of its name")
	}

	d2, root2 := openNewFolders(t, true)
	t.Cleanup(func() { os.RemoveAll(`\\?\` + root2) })
	d2.typeLines("x.", "  ", " y ")
	d2.key(key.NameReturn, key.ModShift)
	d2.waitFor("folders", func() bool {
		d2.frame()
		return thereExact(filepath.Join(root2, "x.")) && thereExact(filepath.Join(root2, " y "))
	})
	if es, err := os.ReadDir(`\\?\` + root2); err != nil || len(es) != 2 {
		t.Errorf("%d folders, %v", len(es), err)
	}
}

// Move TO= with a new name takes it as given.
func TestMoveToAsTyped(t *testing.T) {
	root := exactRoot(t)
	d := searchDriver(t, root)
	if err := d.runOn("Move TO=new.", filepath.Join(root, "bar")); err != nil {
		t.Fatal(err)
	}
	d.waitFor("moved", func() bool { d.frame(); return thereExact(filepath.Join(root, "new.")) })
	if thereExact(filepath.Join(root, "bar")) || thereExact(filepath.Join(root, "new")) {
		t.Error("bar left, or moved to new")
	}
}

// A line break pasted behind a name is no part of it.
func TestCutLineBreak(t *testing.T) {
	for in, want := range map[string]string{
		"a\r ": "a", "a\r": "a", "a \r ": "a ", "a\r \r ": "a", "a ": "a ", "a\rb": "a\rb", "\r ": "", "": "",
	} {
		if got := cutLineBreak(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if got := newFolderNames("a \r\n\r\n \r\nb.", true); len(got) != 2 || got[0] != "a " || got[1] != "b." {
		t.Errorf("names %q", got)
	}
	if !job.BlankName(" \t") || job.BlankName("\u00a0") || job.BlankName(" .") {
		t.Error("BlankName")
	}
}
