package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
)

// treeRename opens the tree's rename editor on n, as F2 there does.
func (d *uiDriver) treeRename(n *app.Node) {
	d.t.Helper()
	if err := d.u.runCommandOn(d.gtx(), d.u.treeTarget(n), "Tree RENAME", nil); err != nil {
		d.t.Fatal(err)
	}
	d.settleFocus()
	if !d.u.tree.view.Renaming() {
		d.t.Fatal("not renaming")
	}
}

// retryWhileInUse runs f again for up to 5 s while something has its file
// open for a moment (see retryInUse; the tree's probe may, too).
func retryWhileInUse(t *testing.T, f func() error) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		err := f()
		if err == nil {
			return
		}
		if !inUse(err) || time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// enterWhileInUse presses Enter again if the tree's rename editor is back
// because something had the folder open for a moment (see retryInUse).
func (d *uiDriver) enterWhileInUse() {
	if v := d.u.tree.view; v.Renaming() && strings.Contains(v.RenameError(), inUseText()) {
		d.key(key.NameReturn, 0)
	}
}

// rowShown reports whether row i of the tree is fully on screen.
func rowShown(u *Window, i int) bool {
	v := u.tree.view
	top, ok := v.RowTop(i)
	first, n := v.VisibleRows()
	return ok && top >= 0 && i < first+n-1
}

// TestTreeRenameRowsMove: folders that appear or vanish above the one being
// renamed in the tree do not hand the typed name to another folder.
func TestTreeRenameRowsMove(t *testing.T) {
	for _, appear := range []bool{true, false} {
		t.Run(fmt.Sprintf("appear=%v", appear), func(t *testing.T) {
			dirs := []string{"m", "z"}
			if !appear {
				dirs = append(dirs, "a")
			}
			d, root := newTreeDriver(t, dirs...)
			u, m := d.u, d.u.tree.model
			d.useQueue(&fakeRecycle{})
			p := func(n string) string { return filepath.Join(root, n) }
			expandTreeRoot(d, root, "m")
			d.treeRename(treeNodeOf(m, p("m")))
			if appear {
				if err := os.Mkdir(p("a"), 0o755); err != nil {
					t.Fatal(err)
				}
			} else {
				retryWhileInUse(t, func() error { return os.Remove(p("a")) })
			}
			m.ReloadPath(root)
			d.waitFor("the tree has it", func() bool { return (treeNodeOf(m, p("a")) != nil) == appear })
			d.settleFocus()
			if got, want := u.tree.view.RenameRow(), indexOfNode(m, treeNodeOf(m, p("m"))); got != want {
				t.Fatalf("editor on row %d, m is on %d", got, want)
			}
			d.typeText("new")
			d.key(key.NameReturn, 0)
			d.waitFor("renamed", func() bool {
				d.enterWhileInUse()
				return exists(p("new"))
			})
			if exists(p("m")) || !exists(p("z")) || exists(p("a")) != appear {
				t.Fatalf("another folder was renamed: m %v, z %v, a %v", exists(p("m")), exists(p("z")), exists(p("a")))
			}
		})
	}
}

// longTreeDriver has the tree with two favorites at the top and more
// folders below than fit on screen.
func longTreeDriver(t *testing.T) (*uiDriver, *app.Node) {
	t.Helper()
	var dirs []string
	for i := range 60 {
		dirs = append(dirs, fmt.Sprintf("d%02d", i))
	}
	d, root := newTreeDriver(t, dirs...)
	d.u.favorites.Add(filepath.Join(root, "d00"))
	d.u.favorites.Add(filepath.Join(root, "d01"))
	expandTreeRoot(d, root, "d59")
	d.settleFocus()
	return d, d.u.tree.model.Group(app.GroupFavorites).Children[0]
}

// TestTreeRenameScrollWaits: the tree reaching the folder of the lister, far
// below, does not scroll the rename editor away; it scrolls there after.
func TestTreeRenameScrollWaits(t *testing.T) {
	d, fav := longTreeDriver(t)
	u, m := d.u, d.u.tree.model
	row := indexOfNode(m, fav)
	u.tree.view.EnsureVisible(row)
	d.frame()
	d.treeRename(fav)
	m.SetCursor(m.Len() - 1) // as the end of Tree.Reveal
	d.settleFocus()
	if !u.tree.view.Renaming() || !rowShown(u, row) {
		t.Fatalf("while renaming: open %v, shown %v", u.tree.view.Renaming(), rowShown(u, row))
	}
	d.typeText("Mine")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if got := u.favorites.Items[0].Name; got != "Mine" {
		t.Fatalf("renamed to %q", got)
	}
	if _, ok := u.tree.view.RowTop(m.Cursor); !ok {
		t.Fatal("the tree did not scroll to its cursor afterwards")
	}
}

// TestTreeRenameOffScreen: renaming a row that is not on screen brings it
// there, so that its editor gets the focus.
func TestTreeRenameOffScreen(t *testing.T) {
	d, fav := longTreeDriver(t)
	u, m := d.u, d.u.tree.model
	m.SetCursor(m.Len() - 1)
	d.settleFocus()
	if _, ok := u.tree.view.RowTop(indexOfNode(m, fav)); ok {
		t.Fatal("the favorite is on screen")
	}
	d.treeRename(fav)
	d.typeText("Mine")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if got := u.favorites.Items[0].Name; got != "Mine" || u.tree.view.Renaming() {
		t.Fatalf("renamed to %q, still open %v", got, u.tree.view.Renaming())
	}
}

// TestTreeRenameSameFrame: a name entered in the frame in which the rows
// moved, after the editor was put on its row, goes to the node it was typed
// for.
func TestTreeRenameSameFrame(t *testing.T) {
	d, _ := longTreeDriver(t)
	u := d.u
	d.treeRename(u.tree.model.Group(app.GroupFavorites).Children[1])
	d.typeText("Mine")
	u.favorites.Move(1, 0)
	d.router.Queue(key.Event{Name: key.NameReturn, State: key.Press})
	u.treeEvents(d.gtx())
	if got := favNames(d); len(got) != 2 || got[0] != "Mine" || got[1] != "d00" {
		t.Fatalf("favorites %v", got)
	}
}

// TestTreeRenameGone: renaming ends when the folder vanishes; the next one
// does not take the editor over, the tree gets the focus.
func TestTreeRenameGone(t *testing.T) {
	d, root := newTreeDriver(t, "m", "z")
	u, m := d.u, d.u.tree.model
	expandTreeRoot(d, root, "m")
	gone := filepath.Join(root, "m")
	d.treeRename(treeNodeOf(m, gone))
	retryWhileInUse(t, func() error { return os.Remove(gone) })
	m.ReloadPath(root)
	d.waitFor("m gone", func() bool { return treeNodeOf(m, gone) == nil })
	d.settleFocus()
	if u.tree.view.Renaming() || !u.tree.focused {
		t.Fatalf("renaming %v, tree focused %v", u.tree.view.Renaming(), u.tree.focused)
	}
}
