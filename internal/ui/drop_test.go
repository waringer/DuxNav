package ui

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/dnd"
	"github.com/waringer/DuxNav/internal/stage"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// dropDriver shows root (a folder "sub" and a file "f.txt") in the active
// lister and has a second folder src with "x.txt" to drop.
func dropDriver(t *testing.T) (d *uiDriver, root, src string) {
	root, src = t.TempDir(), t.TempDir()
	// src lies in the temp folder, so copies are staged; a test may end
	// with a drop menu open (staged, never taken).
	t.Cleanup(func() { os.RemoveAll(stagingRoot()) })
	os.Mkdir(filepath.Join(root, "sub"), 0o755)
	os.WriteFile(filepath.Join(root, "f.txt"), nil, 0o644)
	os.WriteFile(filepath.Join(src, "x.txt"), []byte("x"), 0o644)
	d = newDriver(t)
	d.u.Open(root)
	d.settle()
	d.frame()
	return d, root, src
}

func pt(p interface{ Round() image.Point }) image.Point { return p.Round() }

func TestDropMap(t *testing.T) {
	d, root, _ := dropDriver(t)
	l := d.u.lister()
	m := d.u.drop.zones.Load()
	dirAt := func(p image.Point) string {
		z, ok := m.at(p)
		if !ok {
			return ""
		}
		return z.dir
	}
	if got := dirAt(pt(d.rowPoint(l.IndexOf("sub")))); got != filepath.Join(root, "sub") {
		t.Errorf("folder row: %q", got)
	}
	if got := dirAt(pt(d.rowPoint(l.IndexOf("f.txt")))); got != root {
		t.Errorf("file row: %q", got)
	}
	if got := dirAt(pt(d.rowPoint(10))); got != root {
		t.Errorf("free area: %q", got)
	}
	tab := d.u.panes[0].tabs.TabRect(0).Add(d.u.panes[0].tabsRect.Min)
	if got := dirAt(widget.Center(tab).Round()); got != root {
		t.Errorf("tab: %q", got)
	}
	if got := dirAt(image.Pt(50, 1)); got != "" { // the marker above the top bar
		t.Errorf("marker: %q", got)
	}

	// In the list view the folder's name is its zone, beside it the list.
	l.SetView(app.ViewList)
	d.frame()
	d.frame()
	m = d.u.drop.zones.Load()
	if got := dirAt(pt(d.itemPoint(l.IndexOf("sub")))); got != filepath.Join(root, "sub") {
		t.Errorf("list view folder: %q", got)
	}
	if p := d.itemPoint(l.IndexOf("sub")); dirAt(image.Pt(int(p.X)+300, int(p.Y))) != root {
		t.Errorf("list view beside the folder: %q", dirAt(image.Pt(int(p.X)+300, int(p.Y))))
	}
	l.SetView(app.ViewDetails)
	d.frame()

	// The segments of the path bar: their folder; This PC is none.
	pv := d.u.panes[0]
	segs := d.tv().crumb.Segments()
	if len(segs) < 2 || segs[len(segs)-1].Path != root {
		t.Fatalf("segments %+v", segs)
	}
	for _, s := range segs {
		if got := dirAt(widget.Center(s.Rect.Add(pv.crumbRect.Min)).Round()); got != s.Path {
			t.Errorf("segment %q: %q", s.Path, got)
		}
	}

	// The tree: every navigable row but This PC and virtual locations (the
	// Recycle Bin, visible when the temp folder is near the top) is a
	// zone. More rows than
	// fit: the last one is cut off by the window, its zone is the visible
	// part (how many rows the tree has depends on the drives and network).
	for i := range 30 {
		os.Mkdir(filepath.Join(root, "t"+strconv.Itoa(i)), 0o755)
	}
	d.u.setTreeShown(true)
	d.settle()
	d.waitFor("tree follows the lister", d.treeOn(root))
	tm := d.u.tree.model
	if n := treeNodeOf(tm, root); !n.Expanded {
		tm.Toggle(n)
	}
	d.waitFor("tree children", func() bool { return treeNodeOf(tm, filepath.Join(root, "t29")) != nil })
	d.frame()
	d.frame()
	m = d.u.drop.zones.Load()
	const winH = 600 // the height of the frames of uiDriver
	rowH := int(d.u.th.RowHeight)
	found, partial := false, false
	for i := range tm.Len() {
		n := tm.Node(i)
		top, ok := d.u.treeRowTop(i)
		if !ok || !n.Navigable() || app.IsPseudo(n.Path) || top >= winH {
			continue
		}
		bottom := min(top+rowH, winH)
		partial = partial || bottom < top+rowH
		got := dirAt(image.Pt(20, (max(top, d.u.tree.top)+bottom)/2))
		if got != n.Path {
			t.Errorf("tree row %d (%s): %q, want %q (top %d of %d)", i, n.Label, got, n.Path, top, winH)
		}
		found = true
	}
	if !found {
		t.Error("no tree zone")
	}
	if !partial {
		t.Error("no row cut off at the bottom of the tree")
	}
}

// TestDropMapNameOnly: with "only the icon and the name" a folder row takes
// a drop on its icon and name only; beside them the list is the target.
func TestDropMapNameOnly(t *testing.T) {
	d, root, _ := dropDriver(t)
	l := d.u.lister()
	sub := filepath.Join(root, "sub")
	p := d.u.pane(d.u.ws.Active)
	dirAt := func(x int) string {
		d.frame()
		pos := d.rowPoint(l.IndexOf("sub"))
		z, ok := d.u.drop.zones.Load().at(image.Pt(x, int(pos.Y)))
		if !ok {
			return ""
		}
		return z.dir
	}
	beside := p.pv.listRect.Add(d.u.paneOrigin[p.idx]).Max.X - 40 // far right of the name
	if got := dirAt(beside); got != sub {
		t.Errorf("whole row: beside the name %q, want %q", got, sub)
	}
	off := false
	d.u.settings.Lister.FullRowSelect = &off
	if got := dirAt(beside); got != root {
		t.Errorf("name only: beside the name %q, want %q", got, root)
	}
	if got := dirAt(int(d.rowPoint(0).X)); got != sub {
		t.Errorf("name only: on the name %q, want %q", got, sub)
	}
}

func TestDropEffect(t *testing.T) {
	same := func(a, b string) bool { return a[:1] == b[:1] } // the drive letter
	files := []string{`C:\a\x.txt`, `C:\a\dir`}
	for _, c := range []struct {
		name  string
		paths []string
		k     dnd.Keys
		dir   string
		want  dnd.Effect
	}{
		{"same volume", files, 0, `C:\b`, dnd.Move},
		{"other volume", files, 0, `D:\b`, dnd.Copy},
		{"shift", files, dnd.Shift, `D:\b`, dnd.Move},
		{"ctrl", files, dnd.Ctrl, `C:\b`, dnd.Copy},
		{"ctrl+shift", files, dnd.Ctrl | dnd.Shift, `C:\b`, dnd.Link},
		{"alt", files, dnd.Alt, `C:\b`, dnd.Link},
		{"right keeps the default", files, dnd.Right, `D:\b`, dnd.Copy},
		{"own folder", files, 0, `c:\A`, dnd.None},
		{"own folder, shift", files, dnd.Shift, `c:\A`, dnd.None},
		{"own folder, ctrl copies", files, dnd.Ctrl, `c:\A`, dnd.Copy},
		{"own folder, ctrl+shift links", files, dnd.Ctrl | dnd.Shift, `c:\A`, dnd.Link},
		{"own folder, alt links", files, dnd.Alt, `c:\A`, dnd.Link},
		{"own folder, right asks", files, dnd.Right, `c:\A`, dnd.Copy},
		{"into itself", files, 0, `C:\a\dir\sub`, dnd.None},
		{"onto itself", files, 0, `C:\a\dir`, dnd.None},
		{"this pc", files, 0, app.ThisPC, dnd.None},
		{"nothing", nil, 0, `C:\b`, dnd.None},
	} {
		if got := dropEffect(c.paths, c.k, c.dir, same); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestFolderName(t *testing.T) {
	for dir, want := range map[string]string{
		`C:\Users\me\Docs`:   "Docs",
		`C:\`:                "C:",
		`\\server\share\sub`: "sub",
	} {
		if got := folderName(dir); got != want {
			t.Errorf("folderName(%q) = %q, want %q", dir, got, want)
		}
	}
}

// fakeVolumes puts everything on one volume.
func fakeVolumes(string) (platform.Volume, error) { return platform.Volume{ID: "v"}, nil }

func TestDropFiles(t *testing.T) {
	d, root, src := dropDriver(t)
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	l := d.u.lister()
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	x := filepath.Join(src, "x.txt")
	free, sub := pt(d.rowPoint(10)), pt(d.rowPoint(l.IndexOf("sub")))

	// Hovering frames the zone; leaving clears it.
	if e, name := tg.Over([]string{x}, 0, sub); e != dnd.Move || name.Name != "sub" {
		t.Fatalf("over the folder: %v %q", e, name)
	}
	d.frame()
	if z, _ := d.u.drop.zones.Load().at(sub); d.u.drop.hover != z.r || z.r.Empty() {
		t.Fatalf("hover %v, zone %v", d.u.drop.hover, z.r)
	}
	tg.Leave()
	d.frame()
	if !d.u.drop.hover.Empty() {
		t.Fatal("hover after leave")
	}

	// A copy into the list, selected there; Ctrl+Z takes it back.
	tg.Drop([]string{x}, dnd.Ctrl, free, dnd.Copy, dnd.Copy|dnd.Move|dnd.Link)
	d.waitFor("copied", func() bool { return exists(filepath.Join(root, "x.txt")) && len(d.u.jobs.follow) == 0 })
	d.waitFor("x.txt selected", func() bool {
		k := l.IndexOf("x.txt")
		return k >= 0 && l.IsSelected(k)
	})
	if !exists(x) {
		t.Fatal("the source of the copy is gone")
	}
	d.settleFocus()
	d.key("Z", key.ModShortcut)
	d.waitFor("copy taken back", func() bool { return !exists(filepath.Join(root, "x.txt")) && len(d.u.jobs.follow) == 0 })

	// A move onto the folder row.
	tg.Drop([]string{x}, 0, sub, dnd.Move, dnd.Copy|dnd.Move|dnd.Link)
	d.waitFor("moved", func() bool { return exists(filepath.Join(root, "sub", "x.txt")) && !exists(x) })
}

func TestDropMenu(t *testing.T) {
	d, root, src := dropDriver(t)
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	x := filepath.Join(src, "x.txt")
	free := pt(d.rowPoint(10))
	m := &d.u.menu

	tg.Drop([]string{x}, dnd.Right, free, dnd.Move, dnd.Copy|dnd.Move|dnd.Link)
	d.frame()
	if !m.IsOpen() {
		t.Fatal("no menu")
	}
	items := m.Menu(0).Items
	if len(items) != 5 || !items[1].Default || items[0].Default {
		t.Fatalf("items %+v", items)
	}
	d.clickMods(widget.Center(m.ItemRect(0, 4)), 0, false) // Cancel
	d.frame()
	if m.IsOpen() || exists(filepath.Join(root, "x.txt")) {
		t.Fatal("cancel did something")
	}

	tg.Drop([]string{x}, dnd.Right, free, dnd.Move, dnd.Copy|dnd.Move|dnd.Link)
	d.frame()
	d.clickMods(widget.Center(m.ItemRect(0, 0)), 0, false) // Copy here
	d.waitFor("copied", func() bool { return exists(filepath.Join(root, "x.txt")) && exists(x) })
}

// TestDropStageError: when the copy of a volatile drop into the staging
// folder fails, no job starts (the originals may be gone in a moment) and a
// dialog says why, for a right drag instead of the menu; a link needs no
// staging and still works.
func TestDropStageError(t *testing.T) {
	d, root, src := dropDriver(t)
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	x := filepath.Join(src, "x.txt")
	free := pt(d.rowPoint(10))
	stageFiles = func([]string) ([]string, []stage.Marks, string, error) { return nil, nil, "", errors.New("disk full") }
	t.Cleanup(func() { stageFiles = stage.Stage })

	refused := func(what string) {
		t.Helper()
		d.tabDialogIs("Cannot drop")
		if !strings.HasSuffix(d.tq().Text, "\n\ndisk full") || d.u.menu.IsOpen() {
			t.Fatalf("%s: text %q, menu %v", what, d.tq().Text, d.u.menu.IsOpen())
		}
		d.key(key.NameReturn, 0)
		d.settle()
		if jobs := d.u.jobs.q.Snapshot(); len(jobs) != 0 || exists(filepath.Join(root, "x.txt")) || exists(stagingRoot()) {
			t.Fatalf("%s: %d jobs", what, len(jobs))
		}
	}
	tg.Drop([]string{x}, 0, free, dnd.Copy, dnd.Copy|dnd.Move|dnd.Link)
	refused("copy")
	tg.Drop([]string{x}, dnd.Right, free, dnd.Move, dnd.Copy|dnd.Move|dnd.Link)
	refused("right drag")

	tg.Drop([]string{x}, dnd.Alt, free, dnd.Link, dnd.Copy|dnd.Move|dnd.Link)
	d.waitFor("link job", func() bool {
		jobs := d.allJobs()
		return len(jobs) == 1 && jobs[0].Spec.Kind == job.Link
	})
	if d.u.dlg.IsOpen() {
		t.Fatalf("dialog %q after a link", d.u.dlg.Title)
	}
}

func TestDropMenuAllowed(t *testing.T) {
	d, _, src := dropDriver(t)
	d.settleFocus()
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	x := filepath.Join(src, "x.txt")
	free := pt(d.rowPoint(10))

	// A source that only links (a drive) gets only the link entry.
	tg.Drop([]string{x}, dnd.Right, free, dnd.Link, dnd.Link)
	d.frame()
	m := &d.u.menu
	if !m.IsOpen() {
		t.Fatal("no menu")
	}
	items := m.Menu(0).Items
	if len(items) != 3 || items[0].Label != "Create links here" || !items[0].Default {
		t.Fatalf("items %+v", items)
	}
	if sub := items[0].Sub.Items; len(sub) != 1 || sub[0].Label != "Shortcuts" || !sub[0].Default {
		t.Fatalf("links %+v", sub) // staged: no other links
	}
}

// Dropping a file onto its own folder: nothing without a key, a copy with a
// new name with Ctrl; the right-button menu has no "Move here".
func TestDropIntoOwnFolder(t *testing.T) {
	d, root, _ := dropDriver(t)
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	f := filepath.Join(root, "f.txt")
	free := pt(d.rowPoint(10))

	if e, _ := tg.Over([]string{f}, 0, free); e != dnd.None {
		t.Fatalf("plain drop into the own folder: %v", e)
	}
	if e, _ := tg.Over([]string{f}, dnd.Ctrl, free); e != dnd.Copy {
		t.Fatalf("Ctrl drop into the own folder: %v", e)
	}
	tg.Drop([]string{f}, dnd.Ctrl, free, dnd.Copy, dnd.Copy|dnd.Move|dnd.Link)
	d.waitFor("the copy", func() bool { return exists(filepath.Join(root, "f - Copy.txt")) && len(d.u.jobs.follow) == 0 })
	if !exists(f) {
		t.Fatal("the original is gone")
	}

	tg.Drop([]string{f}, dnd.Right, free, dnd.Copy, dnd.Copy|dnd.Move|dnd.Link)
	d.frame()
	m := &d.u.menu
	if !m.IsOpen() {
		t.Fatal("no menu")
	}
	var labels []string
	for _, it := range m.Menu(0).Items {
		if !it.Separator {
			labels = append(labels, it.Label)
		}
	}
	if want := []string{"Copy here", "Create links here", "Cancel"}; !slices.Equal(labels, want) {
		t.Fatalf("menu %v, want %v", labels, want)
	}
	if got, want := dropLinkLabels(d), []string{"Shortcuts", "Hard links", "Symbolic links"}; !slices.Equal(got, want) {
		t.Fatalf("links %v, want %v", got, want)
	}
}

// stagingRoot is the staging folder of this process (see package stage).
func stagingRoot() string {
	return filepath.Join(os.TempDir(), "DuxNav-drop-"+strconv.Itoa(os.Getpid()))
}

// TestDropFromArchiver: an archiver offers files in the temp folder and
// deletes them as soon as the drop returns (R5, 7-Zip). The copy still
// arrives; the staging folder goes with the job, and with a cancelled menu.
func TestDropFromArchiver(t *testing.T) {
	d, root, src := dropDriver(t) // src lies in the temp folder
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	x := filepath.Join(src, "x.txt")
	if err := os.MkdirAll(filepath.Join(src, "dir", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(src, "dir", "deep", "y.txt"), []byte("y"), 0o644)
	free := pt(d.rowPoint(10))

	tg.Drop([]string{x, filepath.Join(src, "dir")}, dnd.Ctrl, free, dnd.Copy, dnd.Copy|dnd.Move|dnd.Link)
	if err := testtemp.RemoveAll(src); err != nil { // the archiver cleans up
		t.Fatal(err)
	}
	d.waitFor("copied", func() bool { return len(d.u.jobs.follow) == 0 && exists(filepath.Join(root, "dir", "deep", "y.txt")) })
	for p, want := range map[string]string{"x.txt": "x", filepath.Join("dir", "deep", "y.txt"): "y"} {
		if got, err := os.ReadFile(filepath.Join(root, p)); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v", p, got, err)
		}
	}
	for _, i := range d.u.jobs.q.Snapshot() {
		if len(i.Errors) > 0 {
			t.Fatalf("job errors %v", i.Errors)
		}
	}
	d.waitFor("staging folder removed", func() bool { return !exists(stagingRoot()) })

	// A move from the archiver arrives too.
	os.MkdirAll(src, 0o755)
	m1 := filepath.Join(src, "m1.txt")
	os.WriteFile(m1, []byte("m1"), 0o644)
	// The new folder "dir" moves the row of "sub" down.
	d.waitFor("dir listed", func() bool { return d.u.lister().IndexOf("dir") >= 0 })
	sub := pt(d.rowPoint(d.u.lister().IndexOf("sub")))
	tg.Drop([]string{m1}, 0, sub, dnd.Move, dnd.Copy|dnd.Move|dnd.Link)
	if err := testtemp.RemoveAll(src); err != nil {
		t.Fatal(err)
	}
	d.waitFor("moved", func() bool { return len(d.u.jobs.follow) == 0 && exists(filepath.Join(root, "sub", "m1.txt")) })
	if got, err := os.ReadFile(filepath.Join(root, "sub", "m1.txt")); err != nil || string(got) != "m1" {
		t.Errorf("moved %q, %v", got, err)
	}
	d.waitFor("staging folder removed after the move", func() bool { return !exists(stagingRoot()) })

	// A move of own files from the temp folder removes them there.
	os.MkdirAll(src, 0o755)
	m2 := filepath.Join(src, "m2.txt")
	os.WriteFile(m2, []byte("m2"), 0o644)
	tg.Drop([]string{m2}, 0, sub, dnd.Move, dnd.Copy|dnd.Move|dnd.Link)
	d.waitFor("moved own file", func() bool {
		return len(d.u.jobs.follow) == 0 && exists(filepath.Join(root, "sub", "m2.txt")) && !exists(m2)
	})

	// A right drag stages too; Cancel removes it.
	os.MkdirAll(src, 0o755)
	os.WriteFile(x, []byte("x2"), 0o644)
	tg.Drop([]string{x}, dnd.Right, free, dnd.Copy, dnd.Copy|dnd.Move|dnd.Link)
	if !exists(stagingRoot()) {
		t.Fatal("right drag not staged")
	}
	d.frame()
	m := &d.u.menu
	d.clickMods(widget.Center(m.ItemRect(0, 4)), 0, false) // Cancel
	d.frame()
	d.waitFor("staging folder removed after Cancel", func() bool { return !exists(stagingRoot()) })
}
