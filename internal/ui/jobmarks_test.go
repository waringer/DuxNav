package ui

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
)

// markDriver shows a folder with names and gives the window a queue whose
// copies wait for fsys.open; paths in other lie on another volume, so a
// move from there copies.
func markDriver(t *testing.T, names ...string) (d *uiDriver, other string, fsys *heldFS) {
	d = newFileDriver(t, names...)
	other, fsys = markQueue(t, d.u)
	return d, other, fsys
}

// markQueue gives u the queue of markDriver.
func markQueue(t *testing.T, u *Window) (other string, fsys *heldFS) {
	other = t.TempDir()
	fsys = &heldFS{open: make(chan struct{})}
	u.jobs.follow = map[int]jobFollow{}
	u.jobs.q = job.New(job.Config{
		FS: fsys,
		Volume: func(p string) (platform.Volume, error) {
			id := "list"
			if strings.HasPrefix(strings.ToLower(p), strings.ToLower(other)) {
				id = "other"
			}
			return platform.Volume{ID: id, Kind: platform.VolumeSSD}, nil
		},
		Recycle:  (&fakeRecycle{}).recycle,
		OnChange: func() { u.post(u.jobsChanged) },
		OnDone:   func(i job.Info) { u.post(func() { u.jobDone(i) }) },
	})
	t.Cleanup(func() { u.jobs.q.Close(5 * time.Second) })
	return other, fsys
}

// rowBadge tells whether the icon of row name of the active list has the
// copy badge.
func rowBadge(u *Window, name string) bool {
	l := u.lister()
	i := l.IndexOf(name)
	return i >= 0 && u.rowIcon(l, i, 16).Badge.Size() != image.Point{}
}

// nodeMarks tells for the tree node of path "icon text badge", each + if
// dimmed or badged, - if not.
func nodeMarks(u *Window, path string) string {
	m := u.tree.model
	for i := range m.Len() {
		n := m.Node(i)
		if n.Kind != app.NodeDir || !app.SamePath(n.Path, path) {
			continue
		}
		r := u.treeRows().Row(i)
		ic := r.Icon(16)
		s := map[bool]string{true: "+", false: "-"}
		return s[ic.Faded] + " " + s[r.Dim] + " " + s[ic.Badge.Size() != image.Point{}]
	}
	return "missing"
}

// rowDimmed tells for row name of the active list "icon text", each + if
// dimmed, - if not.
func rowDimmed(u *Window, name string) string {
	l := u.lister()
	cs := []widget.Column{{ID: idName}, {ID: idSize}}
	i := l.IndexOf(name)
	if i < 0 {
		return "missing"
	}
	s := "-"
	if u.rowIcon(l, i, 16).Faded {
		s = "+"
	}
	for j := range cs {
		if c := u.cell(l, cs, i, j); c.Color != u.th.FgDim {
			return s + " -"
		}
	}
	return s + " +"
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestJobMarksDimRows: while copies and moves wait or run, the lister
// dims (icon and text) the source of a move and an existing target, not
// the source of a copy; all are normal again once the jobs are done.
func TestJobMarksDimRows(t *testing.T) {
	d, other, fsys := markDriver(t, "a.txt", "b.txt", "x.txt", "n.txt")
	u := d.u
	l := u.lister()
	writeFile(t, filepath.Join(other, "x.txt"), "new")
	q := u.jobs.q
	q.Add(job.Spec{Kind: job.Move, Sources: []string{l.Join("a.txt")}, Dest: other})
	q.Add(job.Spec{Kind: job.Copy, Sources: []string{l.Join("b.txt")}, Dest: other})
	q.Add(job.Spec{Kind: job.Copy, Sources: []string{filepath.Join(other, "x.txt")}, Dest: l.Path, Policy: job.Overwrite})
	// Each job marks once its scan is done, in no fixed order.
	d.waitFor("marks", func() bool {
		return rowDimmed(u, "x.txt") == "+ +" && rowDimmed(u, "a.txt") == "+ +" && rowBadge(u, "b.txt")
	})
	for name, want := range map[string]string{"a.txt": "+ +", "b.txt": "- -", "n.txt": "- -"} {
		if got := rowDimmed(u, name); got != want {
			t.Errorf("%s: icon, text dimmed %q, want %q", name, got, want)
		}
	}
	for name, want := range map[string]bool{"a.txt": false, "b.txt": true, "x.txt": false, "n.txt": false} {
		if got := rowBadge(u, name); got != want {
			t.Errorf("%s: badge %v, want %v", name, got, want)
		}
	}

	close(fsys.open)
	// All three: they end in no fixed order.
	d.waitFor("jobs done", func() bool {
		return l.IndexOf("a.txt") < 0 && rowDimmed(u, "x.txt") == "- -" && !rowBadge(u, "b.txt")
	})
	if got := rowDimmed(u, "b.txt"); got != "- -" {
		t.Errorf("b.txt after the copy: %q", got)
	}
}

// ghostRow tells for row name of the active list "italic dim size
// modified" of a placeholder; "real" for an entry, "missing" without one,
// "twice" if the name is shown twice.
func ghostRow(u *Window, name string) string {
	l := u.lister()
	n := 0
	for i := range l.Len() {
		if l.Entry(i).Name == name {
			n++
		}
	}
	i := l.IndexOf(name)
	switch {
	case n > 1:
		return "twice"
	case i < 0:
		return "missing"
	case !l.IsPlaceholder(i):
		return "real"
	}
	cs := []widget.Column{{ID: idName}, {ID: idSize}, {ID: idModified}}
	c := u.cell(l, cs, i, 0)
	s := map[bool]string{true: "+", false: "-"}
	return s[c.Italic] + " " + s[c.Color == u.th.FgDim && u.rowIcon(l, i, 16).Faded] + " " + u.cell(l, cs, i, 1).Text + " " + s[u.cell(l, cs, i, 2).Text != ""]
}

// TestJobMarksPlaceholders: while a copy waits, the files it has still to
// create in the shown folder are placeholders (italic, dimmed, the size of
// the source, no time); each becomes the real entry once copied, without a
// second row; cancelling removes the rest.
func TestJobMarksPlaceholders(t *testing.T) {
	d, other, fsys := markDriver(t, "a.txt")
	u := d.u
	l := u.lister()
	writeFile(t, filepath.Join(other, "x.txt"), "abc")
	writeFile(t, filepath.Join(other, "y.txt"), "y")
	q := u.jobs.q
	q.Add(job.Spec{Kind: job.Copy, Sources: []string{filepath.Join(other, "x.txt"), filepath.Join(other, "y.txt")}, Dest: l.Path})
	size := app.FormatSize(3)
	d.waitFor("placeholders", func() bool { return ghostRow(u, "x.txt") == "+ + "+size+" -" && ghostRow(u, "y.txt") != "missing" })
	if got := ghostRow(u, "a.txt"); got != "real" {
		t.Errorf("a.txt: %q", got)
	}
	if l.Files != 1 {
		t.Errorf("%d files counted", l.Files)
	}
	close(fsys.open)
	gone := false // a row vanished meanwhile (flicker)
	d.waitFor("copied", func() bool {
		x, y := ghostRow(u, "x.txt"), ghostRow(u, "y.txt")
		gone = gone || x == "missing" || y == "missing" || x == "twice" || y == "twice"
		return x == "real" && y == "real" && !q.HasMarks()
	})
	d.settle()
	if gone {
		t.Error("a row vanished or was shown twice while it was copied")
	}
	for _, n := range []string{"x.txt", "y.txt"} {
		if got := ghostRow(u, n); got != "real" {
			t.Errorf("%s after the copy: %q", n, got)
		}
	}

	_, fsys = markQueue(t, u)
	writeFile(t, filepath.Join(other, "z.txt"), "z")
	q = u.jobs.q
	id := q.Add(job.Spec{Kind: job.Copy, Sources: []string{filepath.Join(other, "z.txt")}, Dest: l.Path})
	d.waitFor("placeholder z.txt", func() bool { return ghostRow(u, "z.txt") != "missing" })
	q.Cancel(id)
	d.waitFor("cancelled", func() bool { return ghostRow(u, "z.txt") == "missing" })
	close(fsys.open)

	// A placeholder no job marks any more (until it is resolved) is dimmed
	// all the same.
	l.SetPlaceholders(l.PlaceholderKey()+1, []vfs.Entry{{Name: "w.txt"}})
	if i := l.IndexOf("w.txt"); i < 0 || !u.rowIcon(l, i, 16).Faded {
		t.Error("placeholder w.txt without a job: not faded")
	}
}

// TestJobMarksBusyRows: rows a job uses and placeholders cannot be
// selected, renamed, dragged, deleted or dropped on, and their right click
// shows the folder's menu; a busy folder opens, a placeholder not; the
// selected source of a move stays selected but is no target of commands.
// Once the jobs are done the rows are normal again.
func TestJobMarksBusyRows(t *testing.T) {
	d, other, fsys := markDriver(t, "a.txt", "m.txt", "z.txt")
	u := d.u
	l := u.lister()
	root := l.Path
	writeFile(t, filepath.Join(root, "d", "old.txt"), "o")
	writeFile(t, filepath.Join(other, "a.txt"), "new")
	writeFile(t, filepath.Join(other, "d", "x.txt"), "x")
	writeFile(t, filepath.Join(other, "n.txt"), "n")
	l.Refresh() // lists d
	d.waitFor("d listed", func() bool { return l.IndexOf("d") >= 0 })
	got := d.recordDrags()
	free := d.ctxFolderMenu()
	d.closeCtxMenu()
	var opened atomic.Int32 // files opened with their application (fake)
	app.SetFileOpener(func(string) error { opened.Add(1); return nil })
	t.Cleanup(func() { app.SetFileOpener(func(string) error { return nil }) })

	l.SelectNames(map[string]bool{"m.txt": true, "z.txt": true})
	q := u.jobs.q
	q.Add(job.Spec{Kind: job.Move, Sources: []string{l.Join("m.txt")}, Dest: other})
	q.Add(job.Spec{Kind: job.Copy, Sources: []string{filepath.Join(other, "a.txt"), filepath.Join(other, "d"), filepath.Join(other, "n.txt")}, Dest: root, Policy: job.Overwrite})
	d.waitFor("busy", func() bool {
		return rowDimmed(u, "a.txt") == "+ +" && u.jobMarks.dimmed(l.Join("d")) && rowDimmed(u, "m.txt") == "+ +" && ghostRow(u, "n.txt") != "missing"
	})
	jobs := len(q.Snapshot())
	if i := l.IndexOf("m.txt"); !l.IsSelected(i) || !slices.Equal(targets(l), []string{l.Join("z.txt")}) {
		t.Errorf("move source: selected %v, targets %v", l.IsSelected(i), targets(l))
	}
	d.pressMove(d.rowPoint(l.IndexOf("m.txt")), 40, false, true, 0)
	if len(*got) != 0 {
		t.Errorf("drag of the busy, selected m.txt: %v", *got)
	}
	if n := u.renameNext(l, "z.txt", -1); n != "" { // all rows above are busy
		t.Errorf("rename after z.txt goes on to %q", n)
	}

	a := l.IndexOf("a.txt")
	d.now += time.Second // the clicks on a.txt are never a double click
	d.click(d.rowPoint(a))
	if l.IsSelected(a) || l.Cursor != a || len(targets(l)) != 0 {
		t.Fatalf("click on a busy row: selected %v cursor %d (at %d) targets %v", l.IsSelected(a), l.Cursor, a, targets(l))
	}
	d.key(key.NameDeleteForward, 0)
	d.key(key.NameF2, 0)
	if n := len(q.Snapshot()); n != jobs || u.dlg.IsOpen() || d.tv().list.Renaming() {
		t.Errorf("Del, F2 on a busy row: %d jobs (was %d), dialog %v, renaming %v", n, jobs, u.dlg.IsOpen(), d.tv().list.Renaming())
	}
	if !l.Busy(a) || !entryTargetEmpty(u, a) {
		t.Error("entryTarget of a busy row has items")
	}
	d.now += time.Second
	d.clickMods(d.rowPoint(a), 0, true)
	if menu := d.menuLabels(0); !slices.Equal(menu, free) {
		t.Errorf("right click on a busy row: %v, want the folder's menu %v", menu, free)
	}
	d.closeCtxMenu()
	d.pressMove(d.rowPoint(a), 40, false, true, 0)
	if len(*got) != 0 {
		t.Errorf("drag of a busy row: %v", *got)
	}
	di := l.IndexOf("d")
	if z, ok := u.drop.zones.Load().at(d.rowPoint(di).Round()); !ok || z.dir != root {
		t.Errorf("drop on busy folder d: zone %q", z.dir)
	}

	l.MoveCursor(l.IndexOf("a.txt"), false, false) // being written
	d.key(key.NameReturn, 0)
	d.settle()
	time.Sleep(50 * time.Millisecond) // Activate opens in the background
	if n := opened.Load(); n != 0 {
		t.Errorf("Enter on the busy a.txt opened it (%d)", n)
	}

	// A placeholder folder does not open (the job may create e any time, so
	// one of its own).
	l.SetPlaceholders(l.PlaceholderKey()+1, append(q.Pending(root), vfs.Entry{Name: "g", Attr: vfs.AttrDir}))
	if g := l.IndexOf("g"); g < 0 || openable(l, g) {
		t.Errorf("placeholder folder g at %d openable", g)
	}
	l.MoveCursor(l.IndexOf("d"), false, false)
	d.key(key.NameReturn, 0)
	d.settle()
	d.waitFor("busy folder opened", func() bool { return app.SamePath(l.Path, filepath.Join(root, "d")) })

	close(fsys.open)
	l.Navigate(root)
	d.waitFor("jobs done", func() bool { return !q.HasMarks() && l.IndexOf("a.txt") >= 0 && !l.Busy(l.IndexOf("a.txt")) })
	a = l.IndexOf("a.txt")
	d.now += time.Second
	d.click(d.rowPoint(a))
	if !l.IsSelected(a) {
		t.Error("a.txt not selectable after the jobs")
	}
}

// entryTargetEmpty reports whether a command on row i of the active list
// has no items.
func entryTargetEmpty(u *Window, i int) bool {
	x := entryTarget(u.pane(u.ws.Active), i)
	return x.items != nil && len(x.items) == 0
}

// TestJobMarksInTree: the tree marks like the lists: the source of a copy
// gets the badge, its existing target and the source of a move are dimmed
// (icon and text); all are normal again once the jobs are done.
func TestJobMarksInTree(t *testing.T) {
	d, root := newTreeDriver(t, "src", "dst/src", "mv", "plain")
	u := d.u
	other, fsys := markQueue(t, u)
	writeFile(t, filepath.Join(root, "src", "f.txt"), "f")
	writeFile(t, filepath.Join(root, "mv", "g.txt"), "g")
	u.Open(filepath.Join(root, "dst", "src")) // the tree reveals it and its ancestors' folders
	d.settle()
	d.waitFor("tree shows dst\\src", func() bool {
		return nodeMarks(u, filepath.Join(root, "dst", "src")) != "missing" && nodeMarks(u, filepath.Join(root, "plain")) != "missing"
	})
	q := u.jobs.q
	q.Add(job.Spec{Kind: job.Copy, Sources: []string{filepath.Join(root, "src")}, Dest: filepath.Join(root, "dst"), Policy: job.Overwrite})
	q.Add(job.Spec{Kind: job.Move, Sources: []string{filepath.Join(root, "mv")}, Dest: other})
	want := map[string]string{"src": "- - +", `dst\src`: "+ + -", "mv": "+ + -", "plain": "- - -", "dst": "- - -"}
	d.waitFor("marks", func() bool {
		for p, w := range want {
			if nodeMarks(u, filepath.Join(root, p)) != w {
				return false
			}
		}
		return true
	})

	close(fsys.open)
	d.waitFor("jobs done", func() bool {
		return !q.HasMarks() && nodeMarks(u, filepath.Join(root, "src")) == "- - -" && nodeMarks(u, filepath.Join(root, "dst", "src")) == "- - -"
	})
}

// TestJobMarksInFolder: inside a folder that is copied into an existing
// one, the files still to overwrite are dimmed, one only in the target
// not; inside the source folder of a move the pending files are dimmed.
func TestJobMarksInFolder(t *testing.T) {
	d, other, fsys := markDriver(t)
	u := d.u
	root := u.lister().Path
	writeFile(t, filepath.Join(root, "d", "x.txt"), "old")
	writeFile(t, filepath.Join(root, "d", "only.txt"), "o")
	writeFile(t, filepath.Join(other, "d", "x.txt"), "new")
	writeFile(t, filepath.Join(other, "m", "y.txt"), "y")
	q := u.jobs.q
	q.Add(job.Spec{Kind: job.Copy, Sources: []string{filepath.Join(other, "d")}, Dest: root, Policy: job.Overwrite})

	u.Open(filepath.Join(root, "d"))
	d.settle()
	d.waitFor("target marked", func() bool { return rowDimmed(u, "x.txt") == "+ +" })
	if got := rowDimmed(u, "only.txt"); got != "- -" {
		t.Errorf("only.txt in the target: %q", got)
	}
	// Behind the copy on its lane: a source folder not listed yet is
	// pending as a whole.
	q.Add(job.Spec{Kind: job.Move, Sources: []string{filepath.Join(other, "m")}, Dest: root})
	u.Open(filepath.Join(other, "m"))
	d.settle()
	d.waitFor("move source marked", func() bool { return rowDimmed(u, "y.txt") == "+ +" })

	close(fsys.open)
	u.Open(filepath.Join(root, "d"))
	d.settle()
	d.waitFor("jobs done", func() bool { return !u.jobs.q.HasMarks() && rowDimmed(u, "x.txt") == "- -" })
}

// TestJobMarkSet: targets are dimmed, sources of a copy not; paths compare
// like cut ones; answers are kept until the marks change.
func TestJobMarkSet(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "a", "f.txt")
	writeFile(t, src, "x")
	writeFile(t, filepath.Join(root, "a", "g.txt"), "x")
	fsys := &heldFS{open: make(chan struct{})}
	q := job.New(job.Config{
		FS: fsys,
		Volume: func(string) (platform.Volume, error) {
			return platform.Volume{ID: "v", Kind: platform.VolumeSSD}, nil
		},
		Slots: func(platform.VolumeKind) int { return 1 }, // f.txt first
	})
	t.Cleanup(func() { q.Close(5 * time.Second) })
	var s jobMarkSet
	s.sync(q)
	dst := filepath.Join(root, "b", "f.txt")
	if s.dimmed(dst) || s.cache != nil {
		t.Fatal("without jobs: dimmed or asked")
	}
	q.Add(job.Spec{Kind: job.Copy, Sources: []string{src, filepath.Join(root, "a", "g.txt")}, Dest: filepath.Join(root, "b")})
	for deadline := time.Now().Add(5 * time.Second); !s.dimmed(dst); s.sync(q) { // planned by the job
		if time.Now().After(deadline) {
			t.Fatal("no new answer after Add")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if s.dimmed(src) {
		t.Error("copy source dimmed")
	}
	if !s.dimmed(filepath.Join(root, "B", ".", "f.txt")) {
		t.Error("copy target not dimmed")
	}
	fsys.open <- struct{}{} // f.txt is copied, g.txt waits
	for deadline := time.Now().Add(5 * time.Second); q.MarkOf(dst) != 0; {
		if time.Now().After(deadline) {
			t.Fatal("f.txt not done")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !s.dimmed(dst) {
		t.Error("the answer changed before sync")
	}
	s.sync(q)
	if s.dimmed(dst) || !s.dimmed(filepath.Join(root, "b", "g.txt")) {
		t.Error("after sync: f.txt still dimmed or g.txt not")
	}
	close(fsys.open)
}

// TestPlaceholdersHiddenTab: a tab not visible gets no placeholders; shown
// again it has those still to create.
func TestPlaceholdersHiddenTab(t *testing.T) {
	d, other, fsys := markDriver(t, "a.txt")
	u := d.u
	defer close(fsys.open)
	l := u.lister()
	writeFile(t, filepath.Join(other, "x.txt"), "x")
	u.ws.Panes[0].Tabs = append(u.ws.Panes[0].Tabs, app.NewLister(nil, u.invalidate))
	u.ws.SelectTab(0, 1)
	d.settle()
	u.jobs.q.Add(job.Spec{Kind: job.Copy, Sources: []string{filepath.Join(other, "x.txt")}, Dest: l.Path})
	d.waitFor("marks", u.jobs.q.HasMarks)
	for range 10 {
		time.Sleep(5 * time.Millisecond)
		d.frame()
	}
	if l.IndexOf("x.txt") >= 0 {
		t.Error("the hidden tab got a placeholder")
	}
	u.ws.SelectTab(0, 0)
	d.waitFor("placeholder", func() bool { return ghostRow(u, "x.txt") != "missing" && ghostRow(u, "x.txt") != "real" })
}
