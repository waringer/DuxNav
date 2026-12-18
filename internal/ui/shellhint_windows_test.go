//go:build windows

package ui

import (
	"context"
	"image"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/platform/shell"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// fakeShell keeps the queries for shell menus until the test answers them.
type fakeShell struct {
	busy    atomic.Bool
	busyExt atomic.Value // ID of the extension that runs a command
	got     chan fakeQuery
}

type fakeQuery struct {
	ctx  context.Context
	req  shell.Request
	base func(shellMenu, []shell.Item, []shell.Extension, error)
	part func(shell.Extension, shellMenu, []shell.Item, error)
}

// done answers without extensions.
func (q fakeQuery) done(m shellMenu, items []shell.Item, err error) { q.base(m, items, nil, err) }

func (f *fakeShell) Invoking(ext string) bool {
	if ext == "" {
		return f.busy.Load()
	}
	return f.busyExt.Load() == ext
}

func (f *fakeShell) Query(ctx context.Context, r shell.Request, base func(shellMenu, []shell.Item, []shell.Extension, error), part func(shell.Extension, shellMenu, []shell.Item, error)) {
	f.got <- fakeQuery{ctx, r, base, part}
}

// next returns the next query.
func (f *fakeShell) next(t *testing.T) fakeQuery {
	t.Helper()
	select {
	case q := <-f.got:
		return q
	case <-time.After(5 * time.Second):
		t.Fatal("no query")
	}
	return fakeQuery{}
}

// fakeMenu is a shell menu whose submenus the test answers.
type fakeMenu struct {
	mu     sync.Mutex
	expand func([]shell.Item)
	closed bool
	ran    []int // invoked commands
}

func (m *fakeMenu) Expand(_ uintptr, done func([]shell.Item)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.expand = done
}
func (m *fakeMenu) Invoke(cmd int, _ shell.InvokeOptions, _ func(error)) { m.ran = append(m.ran, cmd) }
func (m *fakeMenu) Close()                                               { m.closed = true }

// fakeShellDriver is a driver with a fake shell and short waits.
func fakeShellDriver(t *testing.T) (*uiDriver, *fakeShell) {
	d := newFileDriver(t, "a.txt")
	return d, d.fakeShell()
}

func (d *uiDriver) fakeShell() *fakeShell {
	f := &fakeShell{got: make(chan fakeQuery, 10)}
	d.u.native.fake = f
	wait, poll, gather := shellWait, shellPoll, shellGather
	shellWait, shellPoll = 300*time.Millisecond, 10*time.Millisecond
	d.t.Cleanup(func() {
		// Ends the watches before the waits are restored.
		d.u.menu.Close()
		d.frame()
		shellWait, shellPoll, shellGather = wait, poll, gather
	})
	return f
}

// ownMenu opens a menu with one entry and asks for its shell part.
func (d *uiDriver) ownMenu() *widget.Menu { return d.ownMenuAt(image.Pt(100, 100)) }

func (d *uiDriver) ownMenuAt(pos image.Point) *widget.Menu {
	var b menuBuilder
	b.add(widget.MenuItem{Label: "Own"}, func(layout.Context) {})
	m := d.u.openMenu(&b, pos)
	l := d.u.lister()
	d.u.addShellMenu(m, l, []string{filepath.Join(l.Path, "a.txt")}, false, false, pos)
	return m
}

var fakeItems = []shell.Item{{Label: "From shell", Cmd: 1}, {Label: "More", Cmd: -1, Sub: 7}}

// A shell that does not answer is named after a while; a late answer
// replaces the hint.
func TestShellHint(t *testing.T) {
	d, f := fakeShellDriver(t)
	m := d.ownMenu()
	q := f.next(t)
	if got := d.menuLabels(0); !slices.Equal(got, []string{"Own", "-", shellLoading}) {
		t.Fatalf("at first %q", got)
	}
	d.waitFor("the hint", func() bool { return hint(m) == shellSilent })
	if it := m.Items[2]; len(m.Items) != 3 || !it.Disabled || it.ID != -1 {
		t.Fatalf("items %+v", m.Items)
	}
	q.done(&fakeMenu{}, fakeItems, nil)
	d.waitFor("the late answer", func() bool { return !loading(m) })
	want := []string{"Own", "-", "From shell", "More"}
	if got := d.menuLabels(0); !slices.Equal(got, want) {
		t.Fatalf("late %q", got)
	}
	time.Sleep(3 * shellPoll) // no hint over the entries afterwards
	d.frame()
	if got := d.menuLabels(0); !slices.Equal(got, want) {
		t.Fatalf("after the answer %q", got)
	}
}

// Behind a running command the menu says so; once the command ended, the
// shell has the full wait again before it counts as silent.
func TestShellHintCommand(t *testing.T) {
	d, f := fakeShellDriver(t)
	f.busy.Store(true)
	m := d.ownMenu()
	d.waitFor("the command", func() bool { return hint(m) == shellBusy })
	f.busy.Store(false)
	d.waitFor("the end of the command", func() bool { return hint(m) != shellBusy })
	t0 := time.Now()
	if got := hint(m); got != shellLoading {
		t.Fatalf("after the command %q", got)
	}
	d.waitFor("the hint", func() bool { return hint(m) != shellLoading })
	if got := hint(m); got != shellSilent || time.Since(t0) < shellWait/2 {
		t.Fatalf("%q after %v", got, time.Since(t0))
	}
}

// A submenu that is not filled says so, too.
func TestShellHintSubmenu(t *testing.T) {
	d, f := fakeShellDriver(t)
	m := d.ownMenu()
	fm := &fakeMenu{}
	f.next(t).done(fm, fakeItems, nil)
	d.waitFor("the answer", func() bool { return !loading(m) })
	sub := m.Items[3].Sub
	sub.Load(sub)
	if got := hint(sub); got != shellLoading {
		t.Fatalf("at first %q", got)
	}
	d.waitFor("the hint", func() bool { return hint(sub) == shellSilent })
	fm.expand([]shell.Item{{Label: "In it", Cmd: 2}})
	d.waitFor("the entries", func() bool { return !loading(sub) })
	if len(sub.Items) != 1 || sub.Items[0].Label != "In it" {
		t.Fatalf("items %+v", sub.Items)
	}
}

// Closing a menu, or opening another one, skips its query; a late answer is
// released and changes no menu.
func TestShellMenuSkipped(t *testing.T) {
	d, f := fakeShellDriver(t)
	m1 := d.ownMenu()
	q1 := f.next(t)
	m2 := d.ownMenu()
	q2 := f.next(t)
	if q1.ctx.Err() == nil || q2.ctx.Err() != nil {
		t.Fatalf("replaced menu: %v, open menu: %v", q1.ctx.Err(), q2.ctx.Err())
	}
	d.u.menu.Close()
	d.frame()
	if q2.ctx.Err() == nil {
		t.Fatal("query of the closed menu goes on")
	}
	late := &fakeMenu{}
	q1.done(late, fakeItems, nil)
	d.frame()
	if !late.closed {
		t.Error("late menu not released")
	}
	for _, m := range []*widget.Menu{m1, m2} {
		if len(m.Items) != 3 {
			t.Errorf("late answer applied: %+v", m.Items)
		}
	}
	if d.u.native.menus != nil {
		t.Error("late menu kept")
	}
}

// Opening a menu does not wait for the worker to start.
func TestShellMenuStart(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.u.native.opsMu.Lock() // a start that takes its time
	opened := make(chan struct{})
	go func() {
		d.ownMenu()
		close(opened)
	}()
	select {
	case <-opened:
	case <-time.After(5 * time.Second):
		d.u.native.opsMu.Unlock()
		t.Fatal("the menu waits for the worker")
	}
	// Nothing starts any more: the shell is not asked.
	d.u.native.closing = true
	d.u.native.opsMu.Unlock()
	m := d.u.menu.Menu(0)
	d.waitFor("no shell part", func() bool { return !loading(m) })
	if len(m.Items) != 1 {
		t.Fatalf("items %+v", m.Items)
	}
}

// The menu of a favorite asks the shell for its folder.
func TestTreeFavoriteShellEntries(t *testing.T) {
	d, root := newTreeDriver(t, "a")
	f := d.fakeShell()
	dir := filepath.Join(root, "a")
	d.u.favorites.Add(dir)
	d.frame()
	d.clickMods(d.treePoint(1, 100), 0, true)
	q := f.next(t)
	if !slices.Equal(q.req.Paths, []string{dir}) {
		t.Fatalf("asked for %+v", q.req)
	}
	q.done(&fakeMenu{}, fakeItems, nil)
	d.waitFor("shell entries", func() bool { return slices.Contains(d.menuLabels(0), "From shell") })
}

// With too many workers hanging the shell answers at once that it does not
// respond: the menu keeps its own entries and says so, without waiting.
func TestShellMenuNotResponding(t *testing.T) {
	d, f := fakeShellDriver(t)
	d.ownMenu()
	f.next(t).done(nil, nil, shell.ErrNotResponding)
	want := []string{"Own", "-", shellSilent}
	d.waitFor("the hint", func() bool { return slices.Equal(d.menuLabels(0), want) })
	time.Sleep(3 * shellPoll) // the hint stays
	d.frame()
	if got := d.menuLabels(0); !slices.Equal(got, want) {
		t.Fatalf("later %q", got)
	}
}
