package ui

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform/dnd"
	"github.com/waringer/DuxNav/internal/testtemp"
)

// binOther is a window with the fake recycle bin (originals) in the active
// lister and a new folder in the other one, with a subfolder "sub".
func binOther(t *testing.T, originals ...string) (d *uiDriver, items []string, other *app.Lister, dst string) {
	t.Helper()
	d, items = binDriver(t, originals...)
	dst = t.TempDir()
	if err := os.Mkdir(filepath.Join(dst, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	other = d.u.ws.Panes[1-d.u.ws.Active].Lister()
	other.Navigate(dst)
	d.settle()
	d.waitFor("other lister in the folder", func() bool { return other.Path == dst && !other.Loading })
	d.useQueue(&fakeRecycle{bin: t.TempDir()})
	return d, items, other, dst
}

// binRecord is the $I record of recycle bin item p.
func binRecord(p string) string {
	return filepath.Join(filepath.Dir(p), "$I"+filepath.Base(p)[2:])
}

// runOn runs line in the active pane, on target items if given; a command
// that finishes later is fine.
func (d *uiDriver) runOn(line string, items ...string) error {
	d.t.Helper()
	err := d.u.runCommandOn(d.gtx(), cmdTarget{p: d.u.pane(d.u.ws.Active), items: items}, line, nil)
	if errors.Is(err, errPending) {
		return nil
	}
	return err
}

// Restore OTHER puts the items into the folder of the other lister, by
// their names, selected there; Ctrl+Z recycles them from there.
func TestRecycleBinRestoreOther(t *testing.T) {
	src := t.TempDir()
	d, items, other, dst := binOther(t, filepath.Join(src, "a.txt"), filepath.Join(src, "b.txt"))
	u, l := d.u, d.u.lister()

	got := d.ctxMenuOn(items[0])
	if i := slices.Index(got, "Restore to other lister"); i != 1 {
		t.Fatalf("entry menu %q", got)
	}
	d.choose(0, "Restore to other lister")
	a := filepath.Join(dst, "a.txt")
	d.waitFor("a.txt restored there", func() bool { return exists(a) && !exists(items[0]) && !exists(binRecord(items[0])) })
	d.waitFor("a.txt selected there", func() bool {
		k := other.IndexOf("a.txt")
		return k >= 0 && other.IsSelected(k)
	})
	if exists(filepath.Join(src, "a.txt")) {
		t.Fatal("restored to the original place too")
	}
	if n := len(u.jobs.undo); n != 1 || !slices.Equal(unstampedUI(u.jobs.undo[0]), []job.UndoStep{{Op: job.UndoRecycle, To: a}}) {
		t.Fatalf("undo %+v", u.jobs.undo)
	}

	// Without its record an item goes too, by its $R name.
	if err := testtemp.Remove(binRecord(items[1])); err != nil {
		t.Fatal(err)
	}
	d.runLine("Go REFRESH")
	d.waitFor("read again", func() bool {
		i := l.IndexOf(items[1])
		return i >= 0 && l.Entry(i).Ext != nil && l.Entry(i).Ext.Origin == ""
	})
	if err := d.runOn("Restore OTHER", items[1]); err != nil {
		t.Fatal(err)
	}
	d.waitFor("b restored by its $R name", func() bool { return exists(filepath.Join(dst, filepath.Base(items[1]))) })
}

// Restore OTHER needs a second lister in a real folder.
func TestRecycleBinRestoreOtherDisabled(t *testing.T) {
	d, items, other, _ := binOther(t, `C:\docs\a.txt`)
	u := d.u
	u.ws.Dual = false
	d.settle()
	if got := d.ctxMenuOn(items[0]); slices.Contains(got, "Restore to other lister") {
		t.Errorf("menu with one lister %q", got)
	}
	if err := d.runOn("Restore OTHER", items[0]); !errors.Is(err, errNoOther) {
		t.Errorf("Restore OTHER with one lister: %v", err)
	}
	u.ws.Dual = true
	other.Navigate(app.RecycleBin)
	d.settle()
	if got := d.ctxMenuOn(items[0]); slices.Contains(got, "Restore to other lister") {
		t.Errorf("menu with the bin beside %q", got)
	}
	if err := d.runOn("Restore OTHER", items[0]); !errors.Is(err, command.ErrDisabled) {
		t.Errorf("Restore OTHER into the bin: %v", err)
	}
}

// Restore TO= takes a folder, a new name for one item, or a path relative
// to the other lister; OTHER and TO exclude each other.
func TestRecycleBinRestoreTo(t *testing.T) {
	src := t.TempDir()
	d, items, _, dst := binOther(t, filepath.Join(src, "a.txt"), filepath.Join(src, "b.txt"), filepath.Join(src, "c.txt"))
	into := t.TempDir()
	for _, c := range []struct{ item, to, want string }{
		{items[0], into, filepath.Join(into, "a.txt")},
		{items[1], filepath.Join(dst, "new.txt"), filepath.Join(dst, "new.txt")},
		{items[2], "sub", filepath.Join(dst, "sub", "c.txt")},
	} {
		if err := d.runOn("Restore TO="+command.Quote(c.to), c.item); err != nil {
			t.Fatalf("TO=%s: %v", c.to, err)
		}
		d.waitFor(c.want, func() bool { return exists(c.want) && !exists(c.item) })
		if fi, err := os.Stat(c.want); err != nil || fi.IsDir() {
			t.Fatalf("%s is no file: %v", c.want, err)
		}
	}
	err := d.runOn("Restore OTHER TO=x")
	if err == nil || !strings.Contains(err.Error(), "exclude") {
		t.Errorf("OTHER and TO: %v", err)
	}
}

// zoneOf returns the middle of the largest drop zone onto folder dir.
func zoneOf(d *uiDriver, dir string) image.Point {
	d.t.Helper()
	var best image.Rectangle
	for _, z := range d.u.drop.zones.Load().zones {
		if z.accept == nil && app.SamePath(z.dir, dir) && z.r.Dx()*z.r.Dy() > best.Dx()*best.Dy() {
			best = z.r
		}
	}
	if best.Empty() {
		d.t.Fatalf("no drop zone for %s", dir)
	}
	return best.Min.Add(best.Size().Div(2))
}

// Entries of the recycle bin are dragged with the left button only, so
// that only this window takes them; dropped on a folder there, they are
// restored into it, whatever the keys.
func TestRecycleBinDrag(t *testing.T) {
	src := t.TempDir()
	d, items, _, dst := binOther(t, filepath.Join(src, "a.txt"), filepath.Join(src, "b.txt"))
	l := d.u.lister()
	plain := d.recordDrags()
	var own [][]string
	var ownAllowed dnd.Effect
	d.u.drop.dragOwn = func(paths []string, allowed dnd.Effect) {
		own = append(own, paths)
		ownAllowed = allowed
	}

	d.u.dragRow(l, l.IndexOf(items[0]), true)
	if len(own) != 0 || len(*plain) != 0 || d.u.drop.bin.Load() != nil {
		t.Fatalf("a right drag started: %v %v", own, *plain)
	}
	d.u.dragRow(l, l.IndexOf(items[0]), false)
	if len(*plain) != 0 || len(own) != 1 || !slices.Equal(own[0], items[:1]) || ownAllowed != dnd.Move {
		t.Fatalf("drags %v %v, allowed %v", *plain, own, ownAllowed)
	}
	b := d.u.drop.bin.Load()
	if !b.is(items[:1]) || b.is(items[1:]) {
		t.Fatalf("bin drag %+v", b)
	}

	d.frame()
	tg := newDropTarget(d.u)
	tg.vol = fakeVolumes
	list, sub := zoneOf(d, dst), zoneOf(d, filepath.Join(dst, "sub"))
	for _, k := range []dnd.Keys{0, dnd.Ctrl, dnd.Alt} {
		if e, _ := tg.Over(items[:1], k, list); e != dnd.Move {
			t.Errorf("over the other lister with %v: %v", k, e)
		}
	}
	if e, _ := tg.Over(items[:1], 0, pt(d.rowPoint(0))); e != dnd.None {
		t.Errorf("over the bin itself: %v", e)
	}
	tg.Leave()

	tg.Drop(items[:1], dnd.Ctrl, sub, dnd.Move, dnd.Move)
	a := filepath.Join(dst, "sub", "a.txt")
	d.waitFor("restored into sub", func() bool { return exists(a) && !exists(items[0]) && !exists(binRecord(items[0])) })
	if exists(filepath.Join(src, "a.txt")) {
		t.Fatal("restored to the original place too")
	}
}
