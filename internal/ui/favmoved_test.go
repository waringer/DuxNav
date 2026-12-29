package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/testtemp"
)

// favPaths returns the paths of the favorites relative to root.
func favPaths(d *uiDriver, root string) []string {
	var ps []string
	for _, f := range d.u.favorites.Items {
		rel, err := filepath.Rel(root, f.Path)
		if err != nil {
			rel = f.Path
		}
		ps = append(ps, filepath.ToSlash(rel))
	}
	return ps
}

// favMoveDriver is favWatchDriver with alpha and beta and a job queue.
func favMoveDriver(t *testing.T) (*uiDriver, string) {
	t.Helper()
	d, root := favWatchDriver(t, favTwo(t))
	d.useQueue(&fakeRecycle{})
	return d, root
}

// moveFolder renames from to to (relative to root) and ends the job that
// did so.
func moveFolder(t *testing.T, d *uiDriver, root, from, to string) {
	t.Helper()
	from, to = filepath.Join(root, from), filepath.Join(root, to)
	if err := testtemp.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	d.u.jobDone(job.Info{ID: 1, State: job.Done,
		Undo:  []job.UndoStep{{Op: job.UndoMove, From: from, To: to}},
		Moved: []job.Item{{Src: from, Dst: to}}})
}

// TestFavoritesFollowJobs: favorites follow a rename in the list, a bulk
// rename and their Undo, in the tree and in the file.
func TestFavoritesFollowJobs(t *testing.T) {
	d, root := favMoveDriver(t)
	u := d.u
	want := func(what string, paths ...string) {
		t.Helper()
		d.waitFor(what, func() bool { retryInUse(u.jobs.q); return slices.Equal(favPaths(d, root), paths) })
		if !slices.Equal(favNames(d), paths) || !slices.Equal(treeFavs(u), paths) {
			t.Fatalf("%s: names %v, tree %v", what, favNames(d), treeFavs(u))
		}
		u.favorites.Wait()
		if data, _ := os.ReadFile(configFile(t, app.FavoritesFile)); !strings.Contains(string(data), `"`+paths[0]+`"`) {
			t.Fatalf("%s: file %s", what, data)
		}
	}
	p := func(n string) string { return filepath.Join(root, n) }
	node := func() *app.Node { return u.tree.model.Group(app.GroupFavorites).Children[0] }
	was := node()
	// AskErrors, so that retryInUse can answer: a rename does not ask by
	// itself, and the tree's probe may still have the folder open.
	u.addJob(job.Spec{Kind: job.Rename, AskErrors: true, Sources: []string{p("alpha")}, Names: []string{"new"}}, jobFollow{})
	want("rename", "new", "beta")
	if node() != was {
		t.Error("the node in the tree is another one")
	}
	d.runLine("Undo")
	want("undo", "alpha", "beta")
	u.addJob(job.Spec{Kind: job.BulkRename, Dest: root, Sources: []string{p("alpha"), p("beta")}, Names: []string{"beta", "alpha"}}, jobFollow{})
	want("swap", "beta", "alpha")
}

// TestFavoritesFollowOnlyGone: a folder whose source stayed (only Undo has
// it) takes no favorite along.
func TestFavoritesFollowOnlyGone(t *testing.T) {
	d, root := favMoveDriver(t)
	d.u.jobDone(job.Info{ID: 1, State: job.Done,
		Undo: []job.UndoStep{{Op: job.UndoMove, From: filepath.Join(root, "alpha"), To: filepath.Join(root, "x")}}})
	if got := favPaths(d, root); !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("favorites %v", got)
	}
}

// TestFavoritesFollowWaits: following waits while the page edits a
// favorite; a change from outside that waits too comes first and is not
// replaced.
func TestFavoritesFollowWaits(t *testing.T) {
	d, root := favMoveDriver(t)
	u := d.u
	d.runLine("Favorite MANAGE PATH=" + command.Quote(filepath.Join(root, "beta")))
	d.favEdit(toolFieldName)
	moveFolder(t, d, root, "alpha", "new")
	reloadFavFile(t, u, favFile(t, root, "gamma", "alpha", "beta"))
	d.settleFocus()
	if got := favPaths(d, root); !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("while editing: %v", got)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if got := favPaths(d, root); !slices.Equal(got, []string{"gamma", "new", "beta"}) || u.dlg.IsOpen() {
		t.Fatalf("after Esc: %v, dialog %q", got, u.dlg.Text)
	}
	// The page checks the new place.
	d.waitFor("no row red", func() bool {
		return len(u.favState.checking) == 0 && !slices.ContainsFunc(u.favPanel.rows, func(r toolRow) bool { return r.err != nil })
	})
}

// TestFavoritesFollowAfterReload: a job that ends just after the editing,
// before the change from outside that waited is applied, does not replace
// that change.
func TestFavoritesFollowAfterReload(t *testing.T) {
	d, root := favMoveDriver(t)
	u := d.u
	u.favPanel.drag.on = true
	reloadFavFile(t, u, favFile(t, root, "gamma", "alpha"))
	u.favPanel.drag = toolDrag{}
	moveFolder(t, d, root, "alpha", "new")
	d.settle()
	if got := favPaths(d, root); !slices.Equal(got, []string{"gamma", "new"}) || u.dlg.IsOpen() {
		t.Fatalf("favorites %v, dialog %q", got, u.dlg.Text)
	}
}

// TestFavoritesFollowPage: a favorite shown red as missing turns normal
// when its folder comes to the place, and red ones are checked again.
func TestFavoritesFollowPage(t *testing.T) {
	d, root := favMoveDriver(t)
	u := d.u
	d.runLine("Favorite MANAGE")
	d.waitFor("checked", func() bool { return len(u.favState.checking) == 0 })
	// The job says so, but the new place is not there.
	from, to := filepath.Join(root, "alpha"), filepath.Join(root, "nowhere")
	u.jobDone(job.Info{ID: 1, State: job.Done, Moved: []job.Item{{Src: from, Dst: to}}})
	d.waitFor("red", func() bool { return u.favPanel.rows[0].err != nil })
}

// TestFavoritesFollowTreeRename: following waits while the tree renames a
// favorite; the name typed goes to the same one.
func TestFavoritesFollowTreeRename(t *testing.T) {
	d, root := favMoveDriver(t)
	u := d.u
	u.setTreeShown(true)
	d.waitFor("tree follows the lister", d.treeOn(root))
	d.settleFocus()
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: d.router.Source()}
	if err := u.runCommandOn(gtx, u.treeTarget(u.tree.model.Group(app.GroupFavorites).Children[0]), "Tree RENAME", nil); err != nil {
		t.Fatal(err)
	}
	d.settleFocus()
	moveFolder(t, d, root, "alpha", "new")
	d.settleFocus()
	if !u.tree.view.Renaming() || !slices.Equal(favPaths(d, root), []string{"alpha", "beta"}) {
		t.Fatalf("while renaming: %v", favPaths(d, root))
	}
	d.typeText("Mine")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if !slices.Equal(favPaths(d, root), []string{"new", "beta"}) || !slices.Equal(favNames(d), []string{"Mine", "beta"}) {
		t.Fatalf("after: %v %v", favPaths(d, root), favNames(d))
	}
}

// TestFavoritesFollowUnreadable: while favorites.json cannot be read,
// following waits; repaired, the favorites follow.
func TestFavoritesFollowUnreadable(t *testing.T) {
	d, root := favMoveDriver(t)
	u := d.u
	const broken = `{"version": 1`
	reloadFavFile(t, u, broken)
	moveFolder(t, d, root, "alpha", "new")
	d.settle()
	if data, _ := os.ReadFile(configFile(t, app.FavoritesFile)); string(data) != broken || favPaths(d, root)[0] != "alpha" {
		t.Fatalf("locked: %v, file %s", favPaths(d, root), data)
	}
	reloadFavFile(t, u, favFile(t, root, "beta", "alpha"))
	d.settle()
	if got := favPaths(d, root); !slices.Equal(got, []string{"beta", "new"}) {
		t.Fatalf("repaired: %v", got)
	}
}

// TestFavoritesFollowIconPanel: the icon panel keeps its favorite and the
// icon of Undo.
func TestFavoritesFollowIconPanel(t *testing.T) {
	d, root := favMoveDriver(t)
	u, p := d.u, &d.u.iconPanel
	u.setTreeShown(true)
	d.settle()
	u.openIconPanel(filepath.Join(root, "alpha"))
	d.settleFocus()
	u.favorites.SetIcon(0, app.IconTabler+"star")
	p.undo = "before"
	moveFolder(t, d, root, "alpha", "new")
	d.settleFocus()
	if p.target != filepath.Join(root, "new") || u.iconTarget() != 0 || p.undo != "before" {
		t.Fatalf("target %q, undo %q", p.target, p.undo)
	}
}
