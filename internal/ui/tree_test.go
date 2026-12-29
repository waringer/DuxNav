package ui

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// waitFor renders frames until cond holds.
func (d *uiDriver) waitFor(what string, cond func() bool) {
	d.t.Helper()
	deadline := time.After(20 * time.Second)
	for {
		d.frame()
		if cond() {
			return
		}
		select {
		case <-d.dirty:
		case <-time.After(20 * time.Millisecond):
		case <-deadline:
			if d.u.jobs.q != nil {
				for _, i := range d.u.jobs.q.Snapshot() {
					if i.Failure != nil || len(i.Errors) > 0 {
						d.t.Logf("job %d: asks %+v, errors %v", i.ID, i.Failure, i.Errors)
					}
				}
			}
			d.t.Fatalf("timeout waiting for %s", what)
		}
	}
}

// treePoint is a window position in row i of the tree, x from its left.
// It scrolls the row into view first.
func (d *uiDriver) treePoint(i int, x float32) f32.Point {
	v := d.u.tree.view
	v.EnsureVisible(i) // also a partly visible last row
	d.frame()
	y, _ := d.u.treeRowTop(i)
	h := float32(d.u.th.RowHeight)
	return f32.Pt(x, float32(y)+h/2)
}

// treeLabelPoint is a point on row i right of its expander: a fixed x lies
// on the expander of a deep row (a deep temp folder).
func (d *uiDriver) treeLabelPoint(i int) f32.Point {
	indent := float32(d.gtx().Dp(widget.TreeIndent))
	return d.treePoint(i, float32(d.u.tree.model.Node(i).Depth+2)*indent)
}

// treeOn reports whether the tree cursor is on path.
func (d *uiDriver) treeOn(path string) func() bool {
	return func() bool {
		n := d.u.tree.model.CursorNode()
		return n != nil && n.Kind != app.NodeGroup && app.SamePath(n.Path, path)
	}
}

func newTreeDriver(t *testing.T, dirs ...string) (*uiDriver, string) {
	t.Helper()
	root := t.TempDir()
	for _, p := range dirs {
		if err := os.MkdirAll(filepath.Join(root, p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t)
	d.u.Open(root)
	d.u.setTreeShown(true)
	d.settle()
	d.waitFor("tree follows the lister", d.treeOn(root))
	return d, root
}

func TestTreeFollowsAndNavigates(t *testing.T) {
	d, root := newTreeDriver(t, "sub/inner", "other")
	u := d.u
	m := u.tree.model
	row := m.Cursor
	n := m.Node(row)
	if !u.tree.view.Renaming() && m.Node(row).Expanded {
		t.Fatal("the revealed folder itself should not be expanded")
	}

	// Click on the expander loads and shows the subfolders.
	d.clickMods(d.treePoint(row, float32(n.Depth*14)+4), 0, false)
	d.waitFor("children", func() bool { return n.Expanded && n.Loaded && !n.Loading })
	if got := []string{m.Node(row + 1).Label, m.Node(row + 2).Label}; !slices.Equal(got, []string{"other", "sub"}) {
		t.Fatalf("children %v", got)
	}
	if u.lister().Path != root {
		t.Fatal("expander click navigated")
	}

	// Click on a row navigates the active lister once the double click
	// time passed, woken by one timer (not InvalidateCmd{At}); the tree
	// follows.
	var wakes atomic.Int32
	u.tree.view.Wake = func(dd time.Duration) { wakes.Add(1); u.wakeAfter(dd) }
	sub := filepath.Join(root, "sub")
	d.clickMods(d.treeLabelPoint(row+2), 0, false)
	d.waitFor("navigation", func() bool { return app.SamePath(u.lister().Path, sub) && !u.lister().Loading })
	if n := wakes.Load(); n != 1 {
		t.Fatalf("%d wakes for one click", n)
	}
	d.waitFor("follow", d.treeOn(sub))
	d.settleFocus()
	if !u.tree.focused {
		t.Fatal("click should focus the tree")
	}

	// Keyboard: up and Enter.
	d.key(key.NameUpArrow, 0)
	d.key(key.NameReturn, 0)
	other := filepath.Join(root, "other")
	d.waitFor("enter", func() bool { return app.SamePath(u.lister().Path, other) })

	// Esc returns to the list, Ctrl+Shift+E back to the tree.
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if u.tree.focused || !d.tv().listFocused {
		t.Fatal("Esc should focus the list")
	}
	d.key("E", key.ModShortcut|key.ModShift)
	d.settleFocus()
	if !u.tree.focused {
		t.Fatal("Ctrl+Shift+E should focus the tree")
	}

	// F8 hides the tree (focus goes to the list) and shows it again.
	d.key(key.NameF8, 0)
	d.settleFocus()
	if u.tree.show || !d.tv().listFocused {
		t.Fatal("F8 in the tree")
	}
	d.key(key.NameF8, 0)
	if !u.tree.show {
		t.Fatal("F8 in the list")
	}
}

func TestTreeFavorites(t *testing.T) {
	d, root := newTreeDriver(t, "a", "b")
	u := d.u
	m := u.tree.model
	fav := m.Group(app.GroupFavorites)

	// Ctrl+D in the list adds the folder, a second time removes it.
	d.key("D", key.ModShortcut)
	if len(fav.Children) != 1 || fav.Children[0].Path != root {
		t.Fatalf("favorites %v", u.favorites.Items)
	}
	d.key("D", key.ModShortcut)
	if len(fav.Children) != 0 {
		t.Fatal("Ctrl+D did not remove")
	}
	u.favorites.Add(filepath.Join(root, "a"))
	u.favorites.Add(filepath.Join(root, "b"))
	d.frame()
	if !fav.Expanded || m.Node(1) != fav.Children[0] {
		t.Fatal("favorites not shown at the top")
	}

	// F2 renames, Del removes.
	d.clickMods(d.treePoint(2, 100), 0, false) // the favorite "b"; focuses the tree
	d.settleFocus()
	d.key(key.NameF2, 0)
	d.settleFocus()
	if !u.tree.view.Renaming() {
		t.Fatal("F2 did not start renaming")
	}
	d.typeText("Bee") // replaces the selected name
	d.key(key.NameReturn, 0)
	if got := u.favorites.Items[1].Name; got != "Bee" {
		t.Fatalf("renamed to %q", got)
	}
	d.settleFocus()
	d.key(key.NameDeleteForward, 0)
	if len(u.favorites.Items) != 1 || u.favorites.Items[0].Name != "a" {
		t.Fatalf("after Del %v", u.favorites.Items)
	}

	// Right click: own entries (the shell's: TestTreeFavoriteShellEntries).
	d.clickMods(d.treePoint(1, 100), 0, true)
	mm := u.menu.Menu(0)
	if mm == nil {
		t.Fatal("no menu")
	}
	hasLabel := func(s string) bool {
		return slices.ContainsFunc(mm.Items, func(it widget.MenuItem) bool { return it.Label == s })
	}
	if !hasLabel("Remove from favorites") || !hasLabel("Rename") {
		t.Fatalf("items %+v", mm.Items)
	}
	d.key(key.NameEscape, 0)
}

func TestTreeSplitter(t *testing.T) {
	d, _ := newTreeDriver(t)
	u := d.u
	x := float32(u.tree.split.BarPos()) + 2
	d.now += time.Second
	d.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, 300), Time: d.now},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x+100, 300), Time: d.now},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(x+100, 300), Time: d.now},
	)
	d.frame()
	if w := u.tree.split.Size; w < 315 || w > 325 {
		t.Fatalf("tree width %v", w)
	}
	// The panes moved: a click on the first row of the list still hits it.
	if o := u.paneOrigin[0].X; o != u.tree.split.BarPos()+4 {
		t.Fatalf("pane origin %d", o)
	}
	s := u.Snapshot()
	if s.Tree == nil || !s.Tree.Show || s.Tree.Width != float32(u.tree.split.Size) {
		t.Fatalf("session %+v", s.Tree)
	}
}

func TestFavoriteButton(t *testing.T) {
	d := newFileDriver(t, "a")
	u := d.u
	l := u.lister()
	h := float32(u.th.BarHeight)
	star := f32.Pt(float32(widget.NavFavorite)*h+h/2, markerHeight+h/2)
	d.clickMods(star, 0, true) // right click adds
	if u.favorites.Index(l.Path) != 0 {
		t.Fatalf("right click on ★ did not add: %v", u.favorites.Items)
	}
	d.frame()
	if !u.panes[0].nav.Favorite {
		t.Fatal("★ not filled")
	}

	// The menu jumps to a favorite and opens the tree on request. Its name
	// shows as it is: "&" marks no access key.
	other := filepath.Join(t.TempDir(), "Tom & Jerry")
	u.favorites.Add(other)
	d.clickMods(star, 0, false) // left click: menu
	m := u.menu.Menu(0)
	if m == nil || len(m.Items) < 4 || m.Items[1].Shortcut != other || m.Items[1].Label != "Tom & Jerry" {
		t.Fatalf("favorites menu %+v", m)
	}
	d.menuPick("Manage favorites…")
	d.settleFocus()
	if sp := &u.setPanel; !sp.show || sp.pages.Value != setPageFavorites || !u.favPanel.focused {
		t.Fatalf("manage: page %d, focused %v", sp.pages.Value, u.favPanel.focused)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.clickMods(star, 0, true) // removes
	if u.favorites.Index(l.Path) >= 0 {
		t.Fatal("★ did not remove")
	}
}

// TestTreeDoubleClick: a double click only toggles; a single click opens
// after the double click time.
func TestTreeDoubleClick(t *testing.T) {
	old := widget.DoubleClickTime
	widget.DoubleClickTime = 100 * time.Millisecond
	t.Cleanup(func() { widget.DoubleClickTime = old })
	d, root := newTreeDriver(t, "sub/inner")
	u := d.u
	m := u.tree.model
	row := m.Cursor
	n := m.Node(row)
	p := d.treeLabelPoint(row)
	d.now += time.Second
	for range 2 {
		d.now += 10 * time.Millisecond
		d.router.Queue(
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p, Time: d.now},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p, Time: d.now},
		)
		d.frame()
	}
	d.waitFor("expand", func() bool { return n.Expanded && n.Loaded && !n.Loading })
	time.Sleep(2 * widget.DoubleClickTime)
	d.frame()
	if !app.SamePath(u.lister().Path, root) || u.lister().Loading {
		t.Fatal("double click navigated")
	}

	sub := filepath.Join(root, "sub")
	start := time.Now()
	d.clickMods(d.treeLabelPoint(row+1), 0, false)
	if app.SamePath(u.lister().Path, sub) || u.lister().Loading {
		t.Fatal("single click opened before the double click time")
	}
	d.waitFor("single click", func() bool { return app.SamePath(u.lister().Path, sub) })
	if time.Since(start) < widget.DoubleClickTime {
		t.Fatal("opened too early")
	}
}

func TestTreeClipboardItems(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.settleFocus()
	dir := t.TempDir()
	items := func(n *app.Node) []string {
		var b menuBuilder
		d.u.treeClipboardItems(&b, d.u.treeTarget(n))
		var out []string
		for _, it := range b.items {
			if !it.Separator {
				out = append(out, it.Label)
			}
		}
		return out
	}
	folder := &app.Node{Kind: app.NodeDir, Path: dir, Label: "x"}
	got := items(folder)
	for _, want := range []string{"Cut", "Copy", "Copy path"} {
		if !slices.Contains(got, want) {
			t.Fatalf("folder menu %v lacks %q", got, want)
		}
	}
	if got := items(&app.Node{Kind: app.NodeDrive, Path: `C:\`}); slices.Contains(got, "Cut") || !slices.Contains(got, "Copy") {
		t.Fatalf("drive menu %v", got)
	}
	if got := items(&app.Node{Kind: app.NodeKnown, Path: dir}); slices.Contains(got, "Cut") {
		t.Fatalf("known folder menu %v", got)
	}
	for _, n := range []*app.Node{
		{Kind: app.NodeGroup, Group: app.GroupFavorites},
		{Kind: app.NodeServer, Path: `\srv`},
		{Kind: app.NodeFavorite, Path: dir, Err: "Not found"},
	} {
		if got := items(n); len(got) != 0 {
			t.Fatalf("%v: menu %v", n.Kind, got)
		}
	}

	// Paste goes into the folder of the node.
	file := filepath.Join(t.TempDir(), "p.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := osClip.WriteFiles([]string{file}, false); err != nil {
		t.Fatal(err)
	}
	var b menuBuilder
	d.u.treeClipboardItems(&b, d.u.treeTarget(folder))
	for i, it := range b.items {
		if it.Label == "Paste into folder" {
			b.acts[it.ID](layout.Context{})
			_ = i
		}
	}
	d.waitFor("the pasted file", func() bool {
		_, err := os.Stat(filepath.Join(dir, "p.txt"))
		return err == nil
	})
}

// TestListersFollowMovedFolder: both listers show a; cut in the tree and
// pasted into b, they show b\a afterwards.
func TestListersFollowMovedFolder(t *testing.T) {
	d, root := newTreeDriver(t, "a/inner", "b")
	u := d.u
	m := u.tree.model
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	if !u.ws.Dual {
		u.ws.ToggleDual()
	}
	for _, i := range []int{0, 1} {
		u.ws.Panes[i].Lister().Navigate(a)
	}
	d.settle()
	// The tree follows the lister to a: root is expanded.
	d.waitFor("a and b in the tree", func() bool { return treeNodeOf(m, a) != nil && treeNodeOf(m, b) != nil })
	// run chooses label in the tree menu of n once it is offered (the
	// clipboard is written in the background).
	run := func(n *app.Node, label string) {
		t.Helper()
		d.waitFor(label, func() bool {
			var mb menuBuilder
			u.treeClipboardItems(&mb, u.treeTarget(n))
			for _, it := range mb.items {
				if it.Label == label {
					mb.acts[it.ID](layout.Context{})
					return true
				}
			}
			return false
		})
	}
	run(treeNodeOf(m, a), "Cut")
	run(treeNodeOf(m, b), "Paste into folder")
	na := filepath.Join(b, "a")
	d.waitFor("the folder moved", func() bool {
		_, err := os.Stat(filepath.Join(na, "inner"))
		return err == nil
	})
	d.waitFor("both listers in b\\a", func() bool {
		return app.SamePath(u.ws.Panes[0].Lister().Path, na) && app.SamePath(u.ws.Panes[1].Lister().Path, na)
	})
	d.waitFor("the folder listed", func() bool {
		l := u.ws.Panes[1].Lister()
		return !l.Loading && l.Message == "" && l.Len() == 1
	})
}

// TestListersLeaveDeletedFolder: both listers show a; after a delete job
// on a both show its parent, and the tree drops a.
func TestListersLeaveDeletedFolder(t *testing.T) {
	d, root := newTreeDriver(t, "a/inner", "b")
	u := d.u
	a := filepath.Join(root, "a")
	if !u.ws.Dual {
		u.ws.ToggleDual()
	}
	for _, i := range []int{0, 1} {
		u.ws.Panes[i].Lister().Navigate(a)
	}
	d.settle()
	u.addJob(job.Spec{Kind: job.Delete, Sources: []string{a}}, jobFollow{})
	d.waitFor("both listers in the parent", func() bool {
		for _, i := range []int{0, 1} {
			l := u.ws.Panes[i].Lister()
			if !app.SamePath(l.Path, root) || l.Loading || l.Message != "" {
				return false
			}
		}
		return true
	})
	if _, err := os.Stat(a); err == nil {
		t.Fatal("a was not deleted")
	}
	d.waitFor("a gone from the tree", func() bool { return treeNodeOf(u.tree.model, a) == nil })
}

func TestRemovedPaths(t *testing.T) {
	for _, c := range []struct {
		s    job.Spec
		want []string
	}{
		{job.Spec{Kind: job.Delete, Sources: []string{`C:\a`}}, []string{`C:\a`}},
		{job.Spec{Kind: job.Recycle, Sources: []string{`C:\b`}}, []string{`C:\b`}},
		{job.Spec{Kind: job.Undo, Undo: []job.UndoStep{
			{Op: job.UndoRecycle, To: `C:\new`},
			{Op: job.UndoMove, From: `C:\x`, To: `C:\y`},
			{Op: job.UndoRmdir, To: `C:\dir`},
		}}, []string{`C:\new`, `C:\dir`}},
		{job.Spec{Kind: job.Move, Sources: []string{`C:\a`}}, nil},
	} {
		if got := removedPaths(c.s); !slices.Equal(got, c.want) {
			t.Errorf("%v: %v, want %v", c.s.Kind, got, c.want)
		}
	}
}

// TestTreeAfterPaste: a folder pasted through the tree into a folder no
// lister shows appears in the tree (the finished job reports it).
func TestTreeAfterPaste(t *testing.T) {
	d, root := newTreeDriver(t, "a/inner")
	m := d.u.tree.model
	a := filepath.Join(root, "a")
	expandTreeRoot(d, root, "a")
	na := treeNodeOf(m, a)
	m.Toggle(na)
	d.waitFor("a loaded", func() bool { return na.Loaded && !na.Loading && len(na.Children) == 1 })

	src := filepath.Join(t.TempDir(), "new")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := osClip.WriteFiles([]string{src}, false); err != nil {
		t.Fatal(err)
	}
	var b menuBuilder
	d.u.treeClipboardItems(&b, d.u.treeTarget(na))
	pasted := false
	for _, it := range b.items {
		if it.Label == "Paste into folder" {
			b.acts[it.ID](layout.Context{})
			pasted = true
		}
	}
	if !pasted {
		t.Fatal("no paste item")
	}
	d.waitFor("the pasted folder in the tree", func() bool {
		return treeNodeOf(m, filepath.Join(a, "new")) != nil
	})
}

// retryInUse answers Retry for a job of q that failed because something
// has its file open for a moment, as the user would. Seen locally and on
// the runners for folders the test had just made; at that moment no code
// of DuxNav had the folder open (no goroutine in a file call, the tree's
// probe long done, only the parent watched), so it is likely a scanner or
// indexer.
func retryInUse(q *job.Queue) {
	for _, i := range q.Snapshot() {
		if f := i.Failure; f != nil && f.CanRetry && testtemp.Held(f.Err) {
			q.Answer(i.ID, job.Retry)
		}
	}
}

// TestTreeRenameFolder: F2 on a folder of the tree renames the folder; a
// name that cannot be used, or that fails in the job, brings the editor back
// with the reason; drives and the like cannot be renamed.
func TestTreeRenameFolder(t *testing.T) {
	d, root := newTreeDriver(t, "a/inner", "b")
	u := d.u
	m := u.tree.model
	d.useQueue(&fakeRecycle{})
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	if n := treeNodeOf(m, root); n != nil && !n.Expanded {
		m.Toggle(n)
	}
	d.waitFor("a and b in the tree", func() bool { return treeNodeOf(m, a) != nil && treeNodeOf(m, b) != nil })
	rename := func(name string) {
		t.Helper()
		d.settleFocus()
		d.key(key.NameF2, 0)
		d.settleFocus()
		if !u.tree.view.Renaming() {
			t.Fatal("F2 did not start renaming")
		}
		d.typeText(name) // replaces the selected name
		d.key(key.NameReturn, 0)
	}
	focus := func(path string) {
		t.Helper()
		d.clickMods(d.treeLabelPoint(indexOfNode(m, treeNodeOf(m, path))), 0, false)
		d.settleFocus()
	}

	focus(a)
	rename("c")
	c := filepath.Join(root, "c")
	d.waitFor("renamed", func() bool {
		// Something may have the folder open for a moment (see retryInUse):
		// the editor is back with the reason, try again.
		if u.tree.view.Renaming() && inUseHint(u.tree.view.RenameError()) {
			d.key(key.NameReturn, 0)
		}
		return exists(filepath.Join(c, "inner")) && !exists(a)
	})
	d.waitFor("c in the tree", func() bool { return treeNodeOf(m, c) != nil && treeNodeOf(m, a) == nil })

	// A name that cannot be used: the editor stays with the reason.
	focus(c)
	rename("x/y")
	if !u.tree.view.Renaming() || u.tree.view.RenameError() == "" {
		t.Fatalf("invalid name: editing %v, hint %q", u.tree.view.Renaming(), u.tree.view.RenameError())
	}
	d.settleFocus() // the editor takes the focus
	d.key(key.NameEscape, 0)
	if u.tree.view.Renaming() || !exists(c) {
		t.Fatal("Esc did not cancel")
	}

	// A name that exists: the job fails, the editor comes back with the reason.
	focus(c)
	rename("b")
	d.waitFor("editor again", func() bool { return u.tree.view.Renaming() && u.tree.view.RenameError() != "" })
	if !exists(c) || !exists(b) {
		t.Fatal("a folder vanished")
	}
	d.settleFocus()
	d.key(key.NameEscape, 0)

	// The context menu of a folder has Rename.
	u.treeMenu(treeNodeOf(m, c), image.Pt(50, 50), false)
	mm := u.menu.Menu(0)
	if mm == nil || !slices.ContainsFunc(mm.Items, func(it widget.MenuItem) bool { return it.Label == "Rename" }) {
		t.Fatal("no Rename in the menu of a folder")
	}
	d.key(key.NameEscape, 0)
}

// TestTreeDeleteFolder: Del on a folder of the tree moves it to the (fake)
// recycle bin, Shift+Del asks and deletes it for good; on a favorite Del
// removes the favorite, never its folder, and Shift+Del does nothing.
func TestTreeDeleteFolder(t *testing.T) {
	d, root := newTreeDriver(t, "a", "b", "c")
	u := d.u
	m := u.tree.model
	rec := &fakeRecycle{}
	d.useQueue(rec)
	a, b, c := filepath.Join(root, "a"), filepath.Join(root, "b"), filepath.Join(root, "c")
	if n := treeNodeOf(m, root); n != nil && !n.Expanded {
		m.Toggle(n)
	}
	d.waitFor("the folders in the tree", func() bool {
		return treeNodeOf(m, a) != nil && treeNodeOf(m, b) != nil && treeNodeOf(m, c) != nil
	})
	focus := func(n *app.Node) {
		t.Helper()
		d.clickMods(d.treeLabelPoint(indexOfNode(m, n)), 0, false)
		d.settleFocus()
	}

	focus(treeNodeOf(m, a))
	d.key(key.NameDeleteForward, 0)
	d.waitFor("a recycled", func() bool {
		retryInUse(d.u.queue())
		return !exists(a) && d.u.queue().Active() == 0
	})
	if len(rec.paths) != 1 || !app.SamePath(rec.paths[0], a) {
		t.Fatalf("recycled %v", rec.paths)
	}
	d.waitFor("a gone from the tree", func() bool { return treeNodeOf(m, a) == nil })

	// Shift+Del asks first; Cancel keeps the folder, Delete removes it.
	focus(treeNodeOf(m, b))
	d.key(key.NameDeleteForward, key.ModShift)
	d.dialogIs("Delete permanently")
	d.frame()
	d.key(key.NameEscape, 0)
	if !exists(b) || u.dlg.IsOpen() {
		t.Fatal("Cancel deleted the folder or kept the dialog")
	}
	focus(treeNodeOf(m, b)) // the focus went back to the list
	d.key(key.NameDeleteForward, key.ModShift)
	d.dialogIs("Delete permanently")
	d.frame() // the dialog takes the focus
	d.key(key.NameReturn, 0)
	d.waitFor("b deleted", func() bool {
		retryInUse(d.u.queue())
		return !exists(b) && d.u.queue().Active() == 0
	})
	if len(rec.paths) != 1 {
		t.Fatalf("a permanent delete went to the recycle bin: %v", rec.paths)
	}

	// A favorite: Del removes the favorite, the folder stays.
	u.favorites.Add(c)
	d.frame()
	fav := m.Group(app.GroupFavorites).Children[0]
	focus(fav)
	d.key(key.NameDeleteForward, key.ModShift)
	if len(u.favorites.Items) != 1 || u.dlg.IsOpen() || !exists(c) {
		t.Fatalf("Shift+Del on a favorite: %d favorites, dialog %v", len(u.favorites.Items), u.dlg.IsOpen())
	}
	d.key(key.NameDeleteForward, 0)
	if len(u.favorites.Items) != 0 || !exists(c) || len(rec.paths) != 1 {
		t.Fatalf("Del on a favorite: %d favorites, c exists %v, recycled %v", len(u.favorites.Items), exists(c), rec.paths)
	}
}

// TestRenameEndsOnTreeClick: a click into the folder tree ends renaming
// in the list (the name is kept) and the tree keeps the focus: the list
// takes it back only if no one has it (F9k).
func TestRenameEndsOnTreeClick(t *testing.T) {
	d, root := newTreeDriver(t, "a", "b")
	u := d.u
	m := u.tree.model
	d.useQueue(&fakeRecycle{})
	d.waitFor("root in the tree", func() bool { return treeNodeOf(m, root) != nil })
	d.settleFocus()
	l := u.lister()
	d.waitFor("a in the list", func() bool { return l.IndexOf("a") >= 0 })
	u.startRename(u.pane(u.ws.Active), l.IndexOf("a"))
	d.frame()
	d.frame()
	d.typeText("x")
	d.click(d.treeLabelPoint(indexOfNode(m, treeNodeOf(m, root))))
	for range 4 {
		d.frame() // the rows would take the focus back in a later frame
	}
	d.waitFor("x renamed", func() bool { return exists(filepath.Join(root, "x")) })
	d.settleFocus()
	if !u.tree.focused || d.tv().listFocused {
		t.Fatalf("tree focused %v, list focused %v", u.tree.focused, d.tv().listFocused)
	}
}
