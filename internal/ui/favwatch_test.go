package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/config"
)

// favFile returns favorites.json with the folders names of root.
func favFile(t *testing.T, root string, names ...string) string {
	t.Helper()
	items := []app.Favorite{}
	for _, n := range names {
		items = append(items, app.Favorite{Name: n, Path: filepath.Join(root, n)})
	}
	data, err := json.Marshal(map[string]any{"version": 1, "items": items})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// configFile returns the path of file name in the configuration folder of
// the test.
func configFile(t *testing.T, name string) string {
	t.Helper()
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, name)
}

// writeConfigFile writes data as file name from outside of the window; ""
// deletes it.
func writeConfigFile(t *testing.T, name, data string) {
	t.Helper()
	var err error
	if p := configFile(t, name); data == "" {
		err = os.Remove(p)
	} else {
		err = os.WriteFile(p, []byte(data), 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// reloadFavFile writes favorites.json ("" deletes it) from outside of the
// window and gives it the result as the watcher would.
func reloadFavFile(t *testing.T, u *Window, data string) {
	t.Helper()
	writeConfigFile(t, app.FavoritesFile, data)
	u.reloadFavorites(app.ReadFavorites())
}

// favWatchDriver starts a window with favorites.json data read at the
// start as by DuxNav; root has the folders alpha, beta and gamma. data
// gets root.
func favWatchDriver(t *testing.T, data func(root string) string) (*uiDriver, string) {
	t.Helper()
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	root := t.TempDir()
	for _, n := range []string{"alpha", "beta", "gamma"} {
		if err := os.Mkdir(filepath.Join(root, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeConfigFile(t, app.FavoritesFile, data(root))
	d := newDriver(t)
	d.u.Start(nil, root)
	t.Cleanup(func() { d.u.favorites.Wait() }) // before SetDir("")
	d.settle()
	return d, root
}

// favTwo is favorites.json with alpha and beta.
func favTwo(t *testing.T) func(string) string {
	return func(root string) string { return favFile(t, root, "alpha", "beta") }
}

// treeFavs returns the labels of the favorites in the tree.
func treeFavs(u *Window) []string {
	var ls []string
	for _, n := range u.tree.model.Group(app.GroupFavorites).Children {
		ls = append(ls, n.Label)
	}
	return ls
}

// TestReloadFavorites: a favorites.json changed outside takes effect at
// once, in the tree too; files this window wrote change nothing, also an
// older one; a deleted file leaves no favorites and is not written again.
func TestReloadFavorites(t *testing.T) {
	d, root := favWatchDriver(t, favTwo(t))
	u := d.u
	reloadFavFile(t, u, favFile(t, root, "gamma", "alpha"))
	if got := favNames(d); !slices.Equal(got, []string{"gamma", "alpha"}) || !slices.Equal(treeFavs(u), got) {
		t.Fatalf("changed: %v, tree %v", got, treeFavs(u))
	}

	u.favorites.Rename(0, "One")
	u.favorites.Wait()
	first := app.ReadFavorites()
	u.favorites.Rename(0, "Two")
	u.reloadFavorites(first)
	if got := favNames(d); !slices.Equal(got, []string{"Two", "alpha"}) {
		t.Fatalf("own older write applied: %v", got)
	}
	u.favorites.Wait()

	// Changed outside and back to what was saved here: a change again.
	saved, err := os.ReadFile(configFile(t, app.FavoritesFile))
	if err != nil {
		t.Fatal(err)
	}
	reloadFavFile(t, u, favFile(t, root, "beta"))
	reloadFavFile(t, u, string(saved))
	if got := favNames(d); !slices.Equal(got, []string{"Two", "alpha"}) {
		t.Fatalf("undone outside: %v", got)
	}

	reloadFavFile(t, u, "")
	d.settle()
	u.favorites.Wait()
	if len(u.favorites.Items) != 0 || u.favorites.Err != nil || len(treeFavs(u)) != 0 {
		t.Fatalf("gone: %v %v, tree %v", favNames(d), u.favorites.Err, treeFavs(u))
	}
	if _, err := os.Stat(configFile(t, app.FavoritesFile)); err == nil {
		t.Fatal("favorites.json written again")
	}
}

// TestReloadFavoritesBroken: a file that cannot be read keeps the
// favorites, but they cannot be changed and the file stays as it is, with
// a dialog once; readable again, all is as before.
func TestReloadFavoritesBroken(t *testing.T) {
	d, root := favWatchDriver(t, favTwo(t))
	u := d.u
	x := cmdTarget{p: u.tabParts(0, u.lister())}
	alpha := " PATH=" + command.Quote(filepath.Join(root, "alpha"))
	lines := []string{"Favorite TOGGLE", "Favorite ADD", "Favorite REMOVE" + alpha, "Favorite MOVE=down" + alpha, "Favorite ICON" + alpha}
	for _, l := range lines {
		if u.commandDisabled(x, l) {
			t.Fatalf("%s is grey before", l)
		}
	}
	const broken = `{"version": 1, "itmes": []}`
	reloadFavFile(t, u, broken)
	d.settleFocus()
	if !u.dlg.IsOpen() || u.dlg.Title != "Favorites" || !strings.Contains(u.dlg.Text, `no "items"`) {
		t.Fatalf("dialog %v %q", u.dlg.IsOpen(), u.dlg.Text)
	}
	for _, l := range lines {
		if !u.commandDisabled(x, l) {
			t.Errorf("%s is not grey", l)
		}
	}
	xt := u.treeTarget(u.tree.model.Group(app.GroupFavorites).Children[0])
	for _, l := range []string{"Tree RENAME", "Tree DELETE"} {
		if !u.commandDisabled(xt, l) {
			t.Errorf("%s on a favorite is not grey", l)
		}
	}
	if u.commandDisabled(xt, "Tree OPEN") || u.commandDisabled(x, "Favorite MANAGE") {
		t.Error("opening or MANAGE is grey")
	}
	doc := favDoc{u}
	if doc.locked() == nil || !strings.Contains(doc.hint(), "stay as they were") {
		t.Errorf("page: locked %v, hint %q", doc.locked(), doc.hint())
	}
	// Nor by a way without a command.
	f := u.favorites
	f.Add(root)
	f.Remove(0)
	f.Rename(0, "x")
	f.SetIcon(0, app.IconTabler+"home")
	f.Move(0, 1)
	if f.SetPath(0, root) == nil || f.Insert(0, app.Favorite{Path: root}) == nil {
		t.Error("SetPath or Insert without an error")
	}
	f.Wait()
	if got := favNames(d); !slices.Equal(got, []string{"alpha", "beta"}) || f.Items[0].Icon != "" {
		t.Errorf("changed while locked: %v", f.Items)
	}
	if data, _ := os.ReadFile(configFile(t, app.FavoritesFile)); string(data) != broken {
		t.Errorf("file written: %s", data)
	}

	reloadFavFile(t, u, `{"version": 1, "items": [`)
	if len(u.dlgQueue) != 0 {
		t.Fatalf("second error: %d queued", len(u.dlgQueue))
	}
	reloadFavFile(t, u, favFile(t, root, "gamma"))
	if f.Err != nil || !slices.Equal(favNames(d), []string{"gamma"}) || u.dlg.IsOpen() || doc.locked() != nil || doc.hint() != "" {
		t.Fatalf("readable: %v %v, dialog %v", f.Err, favNames(d), u.dlg.IsOpen())
	}
	if u.commandDisabled(x, "Favorite ADD") {
		t.Fatal("adding still grey")
	}
}

// TestFavoritesBrokenStart: an error reported at the start locks the
// favorites, is not reported again, and goes once the file is good.
func TestFavoritesBrokenStart(t *testing.T) {
	d, root := favWatchDriver(t, func(string) string { return `{"version": 1, "items": [}` })
	u := d.u
	if u.dlg.Title != "Configuration" || !u.commandDisabled(cmdTarget{p: u.tabParts(0, u.lister())}, "Favorite ADD") {
		t.Fatalf("start: dialog %q, err %v", u.dlg.Title, u.favorites.Err)
	}
	if h := (favDoc{u}).hint(); !strings.Contains(h, "No favorites are shown") {
		t.Fatalf("hint %q", h)
	}
	reloadFavFile(t, u, `{"version": 1, "items": {}}`)
	if len(u.dlgQueue) != 0 {
		t.Fatalf("reported again: %d queued", len(u.dlgQueue))
	}
	reloadFavFile(t, u, favFile(t, root, "alpha"))
	if got := favNames(d); !slices.Equal(got, []string{"alpha"}) || !slices.Equal(treeFavs(u), got) {
		t.Fatalf("readable: %v", got)
	}
	u.favorites.Rename(0, "Mine") // saved again
	u.favorites.Wait()
	if data, _ := os.ReadFile(configFile(t, app.FavoritesFile)); !strings.Contains(string(data), "Mine") {
		t.Fatalf("not saved: %s", data)
	}
}

// TestFavPageReload: the open page follows; a folder new in the file is
// checked. While a row is edited, added, dragged or has its menu open, the
// change waits.
func TestFavPageReload(t *testing.T) {
	d, root := favWatchDriver(t, favTwo(t))
	u, p := d.u, &d.u.favPanel
	beta := command.Quote(filepath.Join(root, "beta"))
	d.runLine("Favorite MANAGE PATH=" + beta)
	reloadFavFile(t, u, favFile(t, root, "away", "alpha", "beta"))
	if len(p.rows) != 3 {
		t.Fatalf("%d rows", len(p.rows))
	}
	d.waitFor("away red", func() bool { return p.rows[0].err != nil })

	waits := func(what string, end func()) {
		t.Helper()
		before := favNames(d)
		reloadFavFile(t, u, favFile(t, root, "gamma", "beta", "alpha"))
		if u.favoritesPending == nil || !slices.Equal(favNames(d), before) {
			t.Fatalf("%s: pending %v, %v", what, u.favoritesPending != nil, favNames(d))
		}
		end()
		d.settleFocus()
		if u.favoritesPending != nil || !slices.Equal(favNames(d), []string{"gamma", "beta", "alpha"}) || len(p.rows) != 3 {
			t.Fatalf("after %s: pending %v, %v", what, u.favoritesPending != nil, favNames(d))
		}
		reloadFavFile(t, u, favFile(t, root, "alpha", "beta"))
		d.runLine("Favorite MANAGE PATH=" + beta)
	}
	esc := func() { d.key(key.NameEscape, 0) }
	reloadFavFile(t, u, favFile(t, root, "alpha", "beta"))
	d.runLine("Favorite MANAGE PATH=" + beta)
	d.favEdit(toolFieldName)
	waits("editing", esc)
	d.key(key.NameInsert, 0)
	d.settleFocus()
	if p.doc.draft() == nil {
		t.Fatal("no draft")
	}
	waits("a new favorite", esc)
	d.key(key.NameF10, key.ModShift)
	if !u.menu.IsOpen() {
		t.Fatal("no menu")
	}
	waits("the menu", d.closeMenu)
	p.drag.on = true
	waits("dragging", func() { p.drag = toolDrag{} })
}

// TestFavEditReplacesReload: a field applied while a change from outside
// waits wins, with a message; if the file cannot be read, it is locked and
// not written.
func TestFavEditReplacesReload(t *testing.T) {
	for _, broken := range []bool{false, true} {
		d, root := favWatchDriver(t, favTwo(t))
		u := d.u
		d.runLine("Favorite MANAGE PATH=" + command.Quote(filepath.Join(root, "beta")))
		d.favEdit(toolFieldName)
		outside, want := favFile(t, root, "gamma"), "replaces it"
		if broken {
			outside, want = `{"version": 1`, "cannot be read"
		}
		reloadFavFile(t, u, outside)
		d.setText("Mine")
		d.favApply()
		u.favorites.Wait()
		if !u.dlg.IsOpen() || u.dlg.Title != "Favorites" || !strings.Contains(u.dlg.Text, want) {
			t.Fatalf("broken %v: dialog %v %q", broken, u.dlg.IsOpen(), u.dlg.Text)
		}
		data, _ := os.ReadFile(configFile(t, app.FavoritesFile))
		if broken && string(data) != outside || !broken && !strings.Contains(string(data), "Mine") {
			t.Fatalf("broken %v: file %s", broken, data)
		}
		if got := favNames(d); !slices.Equal(got, []string{"alpha", "Mine"}) {
			t.Fatalf("broken %v: %v", broken, got)
		}
	}
}

// TestTreeRenameReloadWaits: a change from outside waits while the tree
// renames a favorite, which else would hit the one now in that row.
func TestTreeRenameReloadWaits(t *testing.T) {
	d, root := favWatchDriver(t, favTwo(t))
	u, m := d.u, d.u.tree.model
	u.setTreeShown(true)
	d.waitFor("tree follows the lister", d.treeOn(root))
	d.settleFocus()
	rename := func() {
		t.Helper()
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: d.router.Source()}
		if err := u.runCommandOn(gtx, u.treeTarget(m.Group(app.GroupFavorites).Children[0]), "Tree RENAME", nil); err != nil {
			t.Fatal(err)
		}
		d.settleFocus()
		if !u.tree.view.Renaming() {
			t.Fatal("not renaming")
		}
	}
	rename()
	reloadFavFile(t, u, favFile(t, root, "beta", "alpha"))
	if u.favoritesPending == nil || !slices.Equal(favNames(d), []string{"alpha", "beta"}) {
		t.Fatalf("while renaming: %v", favNames(d))
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if got := favNames(d); u.favoritesPending != nil || !slices.Equal(got, []string{"beta", "alpha"}) {
		t.Fatalf("after Esc: %v", got)
	}

	rename() // beta
	reloadFavFile(t, u, favFile(t, root, "alpha", "beta"))
	d.typeText("Bee")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if got := favNames(d); !slices.Equal(got, []string{"Bee", "alpha"}) || !strings.Contains(u.dlg.Text, "replaces it") {
		t.Fatalf("renamed: %v, dialog %q", got, u.dlg.Text)
	}
}

// TestFavNodeGone: a command with the tree node of a favorite that is gone
// does not remove the one now at its place.
func TestFavNodeGone(t *testing.T) {
	d, root := favWatchDriver(t, favTwo(t))
	u := d.u
	n := u.tree.model.Group(app.GroupFavorites).Children[0]
	reloadFavFile(t, u, favFile(t, root, "beta"))
	x := u.treeTarget(n)
	if !u.commandDisabled(x, "Favorite REMOVE") {
		t.Error("Favorite REMOVE is not grey")
	}
	u.favorites.Remove(n.Index)
	if got := favNames(d); !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("left %v", got)
	}
}

// TestWatchConfigFavorites: the watcher brings changes of favorites.json to
// the window.
func TestWatchConfigFavorites(t *testing.T) {
	d, root := favWatchDriver(t, favTwo(t))
	t.Cleanup(d.u.watchConfig())
	time.Sleep(100 * time.Millisecond) // the watcher is up
	writeConfigFile(t, app.FavoritesFile, favFile(t, root, "gamma"))
	d.waitFor("gamma", func() bool { return slices.Equal(favNames(d), []string{"gamma"}) })
}
