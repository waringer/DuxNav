//go:build windows

package ui

import (
	"cmp"
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/platform/shell"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// shellMenuBuilt reports whether u has built the shell menu.
func shellMenuBuilt(u *Window) bool { return u.native.menus != nil }

// quietShell gives u a shell whose menus are empty: the real one asks the
// extensions of the machine and may take long. Tests of it call realShell.
func (u *Window) quietShell() { u.native.fake = emptyShell{} }

// realShell gives u the shell of the machine.
func (u *Window) realShell() { u.native.fake = nil }

type emptyShell struct{}

func (emptyShell) Invoking(string) bool { return false }

func (emptyShell) Query(_ context.Context, _ shell.Request, base func(shellMenu, []shell.Item, []shell.Extension, error), _ func(shell.Extension, shellMenu, []shell.Item, error)) {
	base(&fakeMenu{}, nil, nil, nil)
}

// waitShell renders frames until the shell part of m is there. A shell that
// does not answer (an extension hangs on this machine) skips the test once
// the menu says so for long enough.
func (d *uiDriver) waitShell(what string, m *widget.Menu) {
	d.t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		d.frame()
		if !loading(m) {
			return
		}
		select {
		case <-d.dirty:
		case <-time.After(20 * time.Millisecond):
		case <-deadline:
			if hint(m) == shellSilent {
				d.t.Skipf("%s: the shell does not answer", what)
			}
			d.t.Fatalf("timeout waiting for %s, menu says %q", what, hint(m))
		}
	}
}

// hint is what stands in m while the shell has not answered, else empty.
func hint(m *widget.Menu) string {
	if m.Loading {
		return cmp.Or(m.Wait, shellLoading)
	}
	for _, it := range m.Items {
		if it.Label == shellLoading || it.Label == shellSilent || it.Label == shellBusy {
			return it.Label
		}
	}
	return ""
}

func loading(m *widget.Menu) bool { return hint(m) != "" }

func TestShellEntriesInMenu(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	u := d.u
	u.realShell()
	defer u.closeWork()
	l := u.lister()
	pos := image.Pt(100, 100)

	var b menuBuilder
	b.add(widget.MenuItem{Label: "Own"}, func(layout.Context) {})
	m := u.openMenu(&b, pos)
	u.addShellMenu(m, l, []string{filepath.Join(l.Path, "a.txt")}, false, false, pos)
	if !loading(m) {
		t.Fatal("placeholder missing")
	}
	d.waitShell("shell entries", m)
	if len(m.Items) < 5 || m.Items[0].Label != "Own" || !m.Items[1].Separator {
		t.Fatalf("items %+v", m.Items)
	}
	var sub *widget.Menu
	for _, it := range m.Items {
		if it.ID >= len(u.menuActs) {
			t.Fatalf("item %q has no action (ID %d)", it.Label, it.ID)
		}
		if it.Sub != nil && sub == nil {
			sub = it.Sub
		}
	}
	if len(u.native.menus) == 0 || sub == nil {
		t.Fatal("no shell menu or submenu")
	}
	sub.Load(sub)
	d.waitShell("submenu", sub)
	if len(sub.Items) == 0 {
		t.Fatal("empty submenu")
	}

	// Closing the menu releases the shell menu.
	u.menu.Close()
	d.frame()
	if u.native.menus != nil {
		t.Fatal("shell menu not released")
	}
}

// TestShellEntriesOnRightClick goes the way of the user: right click on a
// file, a folder and the free area.
func TestShellEntriesOnRightClick(t *testing.T) {
	d := newFileDriver(t, "file.txt")
	u := d.u
	u.realShell()
	defer u.closeWork()
	if err := os.Mkdir(filepath.Join(u.lister().Path, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	d.settle()
	for _, c := range []struct {
		what string
		at   f32.Point
	}{{"folder", d.rowPoint(0)}, {"file", d.rowPoint(1)}, {"free area", d.rowPoint(10)}} {
		d.clickMods(c.at, 0, true)
		m := u.menu.Menu(0)
		if m == nil {
			t.Fatalf("%s: no menu", c.what)
		}
		own := len(m.Items)
		d.waitShell(c.what+" shell entries", m)
		if len(m.Items) <= own {
			t.Fatalf("%s: no shell entries (%d items)", c.what, len(m.Items))
		}
		d.key(key.NameEscape, 0)
		d.frame()
	}
}

// TestOwnVerb checks which shell verbs DuxNav runs itself: Paste shortcut,
// as a command that takes any folder name. It is not run here: it reads
// the clipboard.
func TestOwnVerb(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	l := d.u.lister()
	odd := l.Join("a {x}")
	for _, v := range []string{"copy", "cut", "paste", "delete", "rename", "properties", "open"} {
		if line := ownVerb(v, l, []string{odd}); line != "" {
			t.Errorf("%s runs %q", v, line)
		}
	}
	for _, c := range []struct {
		paths []string
		want  string
	}{{nil, l.Path}, {[]string{odd}, odd}} {
		line := ownVerb("pastelink", l, c.paths)
		if line != "Clipboard PASTELINK TO="+command.Quote(c.want) {
			t.Errorf("on %q: %q", c.paths, line)
		}
		if err := commands.Validate(line); err != nil {
			t.Errorf("%s: %v", line, err)
		}
	}
	p := &shellPart{u: d.u, l: l, gen: d.u.menuGen}
	n := len(d.u.menuActs)
	if got := p.convert(nil, shell.Extension{}, []shell.Item{{Label: "Paste shortcut", Verb: "PasteLink", Cmd: 1}}); len(got) != 1 || len(d.u.menuActs) != n+1 {
		t.Fatalf("items %+v, %d actions", got, len(d.u.menuActs)-n)
	}
}

// Shell items with a bitmap get it as menu picture (faded when disabled);
// items without keep the column empty.
func TestShellItemImages(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	l := d.u.lister()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	items := []shell.Item{
		{Label: "With", Cmd: 1, Icon: img},
		{Label: "Off", Cmd: 2, Icon: img, Disabled: true},
		{Label: "Without", Cmd: 3},
	}
	p := &shellPart{u: d.u, l: l, gen: d.u.menuGen}
	got := p.convert(nil, shell.Extension{}, items)
	if len(got) != 3 {
		t.Fatalf("%d items", len(got))
	}
	for i, want := range []struct{ image, faded bool }{{true, false}, {true, true}, {false, false}} {
		f := got[i].Image
		if (f != nil) != want.image {
			t.Errorf("%s: image %v", got[i].Label, f != nil)
			continue
		}
		if f == nil {
			continue
		}
		ic := f(16)
		if !ic.Ok || ic.Faded != want.faded || ic.Op.Size() != image.Pt(16, 16) {
			t.Errorf("%s: %+v", got[i].Label, ic)
		}
	}
}

// Once menus and the recycle bin are stopped, only the worker of file
// operations starts: a job still running may need it.
func TestStopMenus(t *testing.T) {
	u := newDriver(t).u
	u.realShell()
	if _, err := u.binLane(); err != nil {
		t.Fatal(err)
	}
	ws := u.stopMenus()
	for _, w := range ws {
		w.Stop()
		defer w.Wait(5 * time.Second)
	}
	if len(ws) != 1 {
		t.Errorf("%d workers to end, want 1", len(ws))
	}
	if _, err := u.binLane(); !errors.Is(err, shell.ErrClosed) {
		t.Errorf("recycle bin: %v, want ErrClosed", err)
	}
	if _, err := u.menuSet(); !errors.Is(err, shell.ErrClosed) {
		t.Errorf("menus: %v, want ErrClosed", err)
	}
	if _, err := u.opsLane(); err != nil {
		t.Errorf("file operations: %v", err)
	}
	ws = u.stopOps()
	for _, w := range ws {
		w.Stop()
		defer w.Wait(5 * time.Second)
	}
	if len(ws) != 1 {
		t.Errorf("%d workers to end after the jobs, want 1", len(ws))
	}
}

// After closeWork the recycler starts no worker and gives up at once (a job
// that is still running when the window ends must not open a new thread).
func TestRecyclerAfterCloseWork(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	u := d.u
	rec := u.recycler()
	// A path that is not there: were a worker started, nothing would reach the
	// recycle bin of the developer.
	missing := filepath.Join(u.lister().Path, "duxnav-not-there")
	u.closeWork()
	done := make(chan error, 1)
	go func() { done <- rec(context.Background(), []string{missing}, nil) }()
	select {
	case err := <-done:
		if !errors.Is(err, shell.ErrClosed) {
			t.Fatalf("recycler after closeWork:%v, want ErrClosed", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("recycler blocks after closeWork")
	}
	u.native.opsMu.Lock()
	defer u.native.opsMu.Unlock()
	if u.native.ops != nil {
		t.Error("a worker was started after closeWork")
	}
}
