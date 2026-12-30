package ui

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/dnd"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// programDriver is dropDriver with the programs "app.exe" and "run.CMD"
// in root (never started: the tests replace startProgram). paths are not
// from an archiver unless archive is set.
func programDriver(t *testing.T, archive bool) (d *uiDriver, root, src string) {
	d, root, src = dropDriver(t)
	for _, n := range []string{"app.exe", "run.CMD"} {
		if err := os.WriteFile(filepath.Join(root, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if !archive {
		old := fromArchiver
		fromArchiver = func([]string) bool { return false }
		t.Cleanup(func() { fromArchiver = old })
	}
	l := d.u.lister()
	l.Navigate(root)
	d.waitFor("programs listed", func() bool { return l.IndexOf("app.exe") >= 0 && l.IndexOf("run.CMD") >= 0 })
	d.frame()
	d.frame()
	return d, root, src
}

// dropMenuItems are the labels of the open menu, without separators; def is
// the default item ("" if none).
func dropMenuItems(d *uiDriver) (labels []string, def string) {
	for _, it := range d.u.menu.Menu(0).Items {
		if it.Separator {
			continue
		}
		labels = append(labels, it.Label)
		if it.Default {
			def = it.Label
		}
	}
	return labels, def
}

// TestDropMapProgram: a program row is a zone of its own that knows the
// program and the folder; another file row is the list.
func TestDropMapProgram(t *testing.T) {
	d, root, src := programDriver(t, false)
	l := d.u.lister()
	m := d.u.drop.zones.Load()
	for _, n := range []string{"app.exe", "run.CMD"} {
		z, ok := m.at(pt(d.rowPoint(l.IndexOf(n))))
		if !ok || z.program == nil || z.program.path != filepath.Join(root, n) || z.program.dir != root || z.dir != root || z.l != l {
			t.Errorf("%s: %+v", n, z)
		}
	}
	if z, _ := m.at(pt(d.rowPoint(l.IndexOf("f.txt")))); z.program != nil || z.dir != root {
		t.Errorf("f.txt: %+v", z)
	}

	// In a virtual folder (a search) Ctrl and Shift go nowhere.
	z := programZone(image.Rect(0, 0, 9, 9), programAt(filepath.Join(root, "app.exe")), &app.Lister{Path: app.RecycleBin})
	if z.dir != "" {
		t.Errorf("zone in a virtual folder: dir %q", z.dir)
	}
	d.u.drop.zones.Store(&dropMap{zones: []dropZone{z}}) // until the next frame
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	x := filepath.Join(src, "x.txt")
	for _, k := range []dnd.Keys{dnd.Ctrl, dnd.Shift, dnd.Right | dnd.Ctrl} {
		if e, _ := tg.Over([]string{x}, k, image.Pt(1, 1)); e != dnd.None {
			t.Errorf("keys %v over a program in a virtual folder: %v", k, e)
		}
	}
	if e, label := tg.Over([]string{x}, 0, image.Pt(1, 1)); e != dnd.Link || label.Text != "Open with app.exe" {
		t.Errorf("over a program in a virtual folder: %v %+v", e, label)
	}
}

// TestDropOnProgram: a plain drop starts the program with the paths in
// the program's folder; Ctrl and Shift copy or move into the folder; the
// program on itself does nothing.
func TestDropOnProgram(t *testing.T) {
	d, root, src := programDriver(t, false)
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	calls := holdStart(t, nil)
	l := d.u.lister()
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	prog := filepath.Join(root, "app.exe")
	at := pt(d.rowPoint(l.IndexOf("app.exe")))
	x, y := filepath.Join(src, "x.txt"), filepath.Join(src, "y.txt")
	os.WriteFile(y, nil, 0o644)
	all := dnd.Copy | dnd.Move | dnd.Link

	if e, label := tg.Over([]string{x, y}, 0, at); e != dnd.Link || label.Text != "Open with app.exe" {
		t.Fatalf("over the program: %v %+v", e, label)
	}
	d.frame()
	if z, _ := d.u.drop.zones.Load().at(at); d.u.drop.hover != z.r || z.r.Empty() {
		t.Fatalf("hover %v, zone %v", d.u.drop.hover, z.r)
	}
	if e, _ := tg.Over([]string{prog}, 0, at); e != dnd.None {
		t.Fatalf("the program on itself: %v", e)
	}
	if e, label := tg.Over([]string{x}, dnd.Ctrl, at); e != dnd.Copy || label.Name != filepath.Base(root) {
		t.Fatalf("Ctrl over the program: %v %+v", e, label)
	}
	tg.Leave()

	tg.Drop([]string{x, y}, 0, at, dnd.Link, all)
	d.waitFor("started", func() bool { return len(calls()) == 1 })
	if c := calls()[0]; c.file != prog || c.params != platform.JoinArgs([]string{x, y}) || c.dir != root || c.admin {
		t.Fatalf("started %+v", c)
	}
	tg.Drop([]string{prog}, 0, at, dnd.Link, all)
	d.settle()
	if n := len(calls()); n != 1 || len(d.u.jobs.q.Snapshot()) != 0 || d.u.dlg.IsOpen() {
		t.Fatalf("after the program on itself: %d starts, %d jobs", n, len(d.u.jobs.q.Snapshot()))
	}

	tg.Drop([]string{x}, dnd.Shift, at, dnd.Move, all)
	d.waitFor("moved", func() bool { return exists(filepath.Join(root, "x.txt")) && !exists(x) })
	if n := len(calls()); n != 1 {
		t.Fatalf("Shift started the program (%d starts)", n)
	}
}

// TestDropOnProgramMenu: a right drop offers "Open with" first, the
// default; with Ctrl the copy is the default. Without a folder (a search)
// only "Open with" is left.
func TestDropOnProgramMenu(t *testing.T) {
	d, root, src := programDriver(t, false)
	d.settleFocus()
	calls := holdStart(t, nil)
	l := d.u.lister()
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	at := pt(d.rowPoint(l.IndexOf("app.exe")))
	x := filepath.Join(src, "x.txt")
	all := dnd.Copy | dnd.Move | dnd.Link
	m := &d.u.menu

	e, _ := tg.Over([]string{x}, dnd.Right, at)
	tg.Drop([]string{x}, dnd.Right, at, e, all)
	d.frame()
	if !m.IsOpen() {
		t.Fatal("no menu")
	}
	labels, def := dropMenuItems(d)
	want := []string{"Open with app.exe", "Copy here", "Move here", "Create links here", "Cancel"}
	if !slices.Equal(labels, want) || def != want[0] {
		t.Fatalf("menu %v (default %q), want %v", labels, def, want)
	}
	d.clickMods(widget.Center(m.ItemRect(0, 0)), 0, false)
	d.waitFor("started", func() bool { return len(calls()) == 1 })
	if c := calls()[0]; c.file != filepath.Join(root, "app.exe") || c.params != platform.JoinArgs([]string{x}) {
		t.Fatalf("started %+v", c)
	}
	d.frame()

	e, _ = tg.Over([]string{x}, dnd.Right|dnd.Ctrl, at)
	tg.Drop([]string{x}, dnd.Right|dnd.Ctrl, at, e, all)
	d.frame()
	if _, def := dropMenuItems(d); !m.IsOpen() || def != "Copy here" {
		t.Fatalf("menu with Ctrl: open %v, default %q", m.IsOpen(), def)
	}
	d.key(key.NameEscape, 0)
	d.frame()

	z := programZone(image.Rect(0, 0, 9, 9), programAt(filepath.Join(root, "app.exe")), &app.Lister{Path: app.RecycleBin})
	d.u.dropMenu(z, dropped{paths: []string{x}, orig: []string{x}}, dnd.None, all, image.Pt(50, 50))
	d.frame()
	if labels, def := dropMenuItems(d); !slices.Equal(labels, []string{"Open with app.exe", "Cancel"}) || def != "Open with app.exe" {
		t.Fatalf("menu without a folder: %v (default %q)", labels, def)
	}
}

// TestDropOnProgramArchive: files from an archiver are not passed to a
// program: the drag image says so, a drop (or "Open with" in the menu)
// shows a dialog and stages nothing.
func TestDropOnProgramArchive(t *testing.T) {
	d, _, src := programDriver(t, true) // src lies in the temp folder
	d.settleFocus()
	calls := holdStart(t, nil)
	l := d.u.lister()
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	at := pt(d.rowPoint(l.IndexOf("app.exe")))
	x := filepath.Join(src, "x.txt")
	all := dnd.Copy | dnd.Move | dnd.Link

	if e, label := tg.Over([]string{x}, 0, at); e != dnd.None || label.Text != "Extract first" {
		t.Fatalf("over the program: %v %+v", e, label)
	}
	refused := func(what string) {
		t.Helper()
		d.tabDialogIs("Cannot open with app.exe")
		if d.tq().Text != string(errVolatileOpen) {
			t.Fatalf("%s: text %q", what, d.tq().Text)
		}
		d.key(key.NameReturn, 0)
		d.settle()
		if n := len(calls()); n != 0 {
			t.Fatalf("%s: %d starts", what, n)
		}
		d.waitFor("no staging folder", func() bool { return !exists(stagingRoot()) })
	}
	tg.Drop([]string{x}, 0, at, dnd.Link, all)
	refused("drop")

	tg.Drop([]string{x}, dnd.Right|dnd.Ctrl, at, dnd.Copy, all)
	d.frame()
	if !d.u.menu.IsOpen() {
		t.Fatal("no menu")
	}
	d.clickMods(widget.Center(d.u.menu.ItemRect(0, 0)), 0, false) // Open with
	refused("menu")
}

// TestDropOnProgramError: a failed start is a dialog; a declined UAC
// prompt is none.
func TestDropOnProgramError(t *testing.T) {
	d, _, src := programDriver(t, false)
	d.settleFocus()
	var err error
	calls := holdStart(t, func() error { return err })
	l := d.u.lister()
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	at := pt(d.rowPoint(l.IndexOf("run.CMD")))
	x := filepath.Join(src, "x.txt")
	all := dnd.Copy | dnd.Move | dnd.Link

	err = errors.New("boom")
	tg.Drop([]string{x}, 0, at, dnd.Link, all)
	d.tabDialogIs("Cannot open with run.CMD")
	if d.tq().Text != "boom" {
		t.Fatalf("text %q", d.tq().Text)
	}
	d.key(key.NameReturn, 0)
	d.settle()

	err = platform.ErrDeclined
	tg.Drop([]string{x}, 0, at, dnd.Link, all)
	d.waitFor("second start", func() bool { return len(calls()) == 2 })
	d.settle()
	if d.tq().IsOpen() || d.u.dlg.IsOpen() {
		t.Fatalf("dialog %q after a declined prompt", d.u.dlg.Title)
	}
}

// startCall is one start through startProgram.
type startCall struct {
	file, params, dir string
	admin             bool
}

// holdStart replaces startProgram: it records the starts and returns what
// result gives (nil: success).
func holdStart(t *testing.T, result func() error) (calls func() []startCall) {
	t.Helper()
	var mu sync.Mutex
	var got []startCall
	old := startProgram
	t.Cleanup(func() { startProgram = old })
	startProgram = func(file, params, dir string, admin bool, _ uintptr) error {
		mu.Lock()
		got = append(got, startCall{file, params, dir, admin})
		mu.Unlock()
		if result != nil {
			return result()
		}
		return nil
	}
	return func() []startCall {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(got)
	}
}

// TestDropOnProgramShortcut: a shortcut to a program is a zone of that
// program once it is resolved (during a drag): a drop starts the program
// with the shortcut's parameters before the paths, in its working folder
// (none: the program's), elevated if the shortcut says so. Ctrl copies into
// the folder; the shortcut onto itself does nothing; a shortcut to a
// document stays a file.
func TestDropOnProgramShortcut(t *testing.T) {
	d, root, src := programDriver(t, false)
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	calls := holdStart(t, nil)
	work := filepath.Join(src, "work")
	tool, tool2 := filepath.Join(src, "tool.exe"), filepath.Join(src, "bin", "tool2.exe")
	lnkA, lnkB, lnkDoc := filepath.Join(root, "a.lnk"), filepath.Join(root, "b.lnk"), filepath.Join(root, "doc.lnk")
	for _, p := range []string{lnkA, lnkB, lnkDoc} {
		os.WriteFile(p, nil, 0o644)
	}
	old := resolveLink
	t.Cleanup(func() { resolveLink = old })
	resolveLink = func(lnk string) app.LinkedTo {
		switch lnk {
		case lnkA:
			return app.LinkedTo{Program: &platform.Link{Target: tool, Args: `--x "a b"`, Dir: work, Admin: true}}
		case lnkB:
			return app.LinkedTo{Program: &platform.Link{Target: tool2}}
		}
		return app.LinkedTo{}
	}
	l := d.u.lister()
	l.Reload()
	d.waitFor("shortcuts listed", func() bool { return l.IndexOf("a.lnk") >= 0 && l.IndexOf("doc.lnk") >= 0 })
	d.frame()
	zone := func(name string) dropZone {
		z, _ := d.u.drop.zones.Load().at(pt(d.rowPoint(l.IndexOf(name))))
		return z
	}
	if z := zone("a.lnk"); z.program != nil || z.dir != root {
		t.Fatalf("a.lnk without a drag: %+v", z)
	}
	// resolved starts a drag (again: a drop ends it) and waits for name.
	resolved := func(name string) dropZone {
		t.Helper()
		d.u.setDragOver(image.Pt(5, 5), true)
		d.waitFor(name+" resolved", func() bool {
			d.frame()
			return zone(name).program != nil
		})
		return zone(name)
	}
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	x := filepath.Join(src, "x.txt")
	all := dnd.Copy | dnd.Move | dnd.Link

	z := resolved("a.lnk")
	if p := z.program; p.path != tool || p.args != `--x "a b"` || p.dir != work || !p.admin || p.name != "a" || z.via != lnkA || z.dir != root {
		t.Fatalf("zone of a.lnk: %+v %+v", z, *p)
	}
	at := pt(d.rowPoint(l.IndexOf("a.lnk")))
	if e, label := tg.Over([]string{x}, 0, at); e != dnd.Link || label.Text != "Open with a" {
		t.Fatalf("over a.lnk: %v %+v", e, label)
	}
	if e, _ := tg.Over([]string{lnkA}, 0, at); e != dnd.None {
		t.Fatalf("a.lnk onto itself: %v", e)
	}
	if e, _ := tg.Over([]string{x}, dnd.Ctrl, at); e != dnd.Copy {
		t.Fatalf("Ctrl over a.lnk: %v", e)
	}
	if z := zone("doc.lnk"); z.program != nil || z.dir != root {
		t.Fatalf("doc.lnk: %+v", z)
	}
	tg.Drop([]string{lnkA}, 0, at, dnd.Link, all)
	tg.Drop([]string{x}, 0, at, dnd.Link, all)
	d.waitFor("a started", func() bool { return len(calls()) == 1 })
	if c, want := calls()[0], (startCall{tool, `--x "a b" ` + platform.JoinArgs([]string{x}), work, true}); c != want {
		t.Fatalf("started %+v, want %+v", c, want)
	}

	resolved("b.lnk")
	at = pt(d.rowPoint(l.IndexOf("b.lnk")))
	tg.Drop([]string{x}, 0, at, dnd.Link, all)
	d.waitFor("b started", func() bool { return len(calls()) == 2 })
	if c, want := calls()[1], (startCall{tool2, platform.JoinArgs([]string{x}), filepath.Dir(tool2), false}); c != want {
		t.Fatalf("started %+v, want %+v", c, want)
	}

	resolved("a.lnk")
	at = pt(d.rowPoint(l.IndexOf("a.lnk")))
	e, _ := tg.Over([]string{x}, dnd.Right, at)
	tg.Drop([]string{x}, dnd.Right, at, e, all)
	d.frame()
	if labels, def := dropMenuItems(d); !d.u.menu.IsOpen() || len(labels) == 0 || labels[0] != "Open with a" || def != "Open with a" {
		t.Fatalf("menu %v (default %q)", labels, def)
	}
	d.key(key.NameEscape, 0)
	d.frame()

	resolved("a.lnk")
	tg.Drop([]string{x}, dnd.Ctrl, at, dnd.Copy, all)
	d.waitFor("copied", func() bool { return exists(filepath.Join(root, "x.txt")) && len(d.u.jobs.follow) == 0 })
	if n := len(calls()); n != 2 {
		t.Fatalf("Ctrl started the program (%d starts)", n)
	}
}

// dropLinkItems returns the items of the submenu "Create links here" of the
// open drop menu, nil if there is none.
func dropLinkItems(d *uiDriver) []widget.MenuItem {
	for _, it := range d.u.menu.Menu(0).Items {
		if it.Label == "Create links here" && it.Sub != nil {
			return it.Sub.Items
		}
	}
	return nil
}

// dropLinkLabels returns the labels of dropLinkItems.
func dropLinkLabels(d *uiDriver) []string {
	var labels []string
	for _, it := range dropLinkItems(d) {
		labels = append(labels, it.Label)
	}
	return labels
}
