package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
)

// The lock submenu of the tab menu sets the three modes.
func TestLockMenu(t *testing.T) {
	d := newFileDriver(t, "a")
	l := d.u.lister()
	var b menuBuilder
	d.u.lockMenu(&b, cmdTarget{p: d.u.pane(0)})
	if len(b.items) != 1 || b.items[0].Sub == nil || len(b.items[0].Sub.Items) != 3 {
		t.Fatalf("lock menu: %+v", b.items)
	}
	for k, want := range []app.LockMode{app.LockOff, app.LockHard, app.LockSoft} {
		b.acts[b.items[0].Sub.Items[k].ID](layout.Context{})
		if l.Lock != want || (want != app.LockOff) != (l.LockPath == l.Path) {
			t.Fatalf("item %d: lock %v path %q", k, l.Lock, l.LockPath)
		}
	}
}

// A click on the current, soft locked tab takes it back to its folder.
func TestSoftLockClickOwnTab(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	l := d.u.lister()
	l.SetLock(app.LockSoft)
	l.Navigate(sub)
	d.settle()
	if l.Path != sub {
		t.Fatalf("navigate: %q", l.Path)
	}
	r := d.u.panes[0].tabs.TabRect(0)
	d.clickMods(f32.Pt(float32(r.Min.X+10), d.tabBarY()), 0, false)
	d.settle()
	if l.Path != root || d.u.ws.Panes[0].Lister() != l {
		t.Fatalf("click on own tab: %q", l.Path)
	}
}

// The lock mode and folder go through the session; "locked" of older
// sessions is a hard lock.
func TestSessionLock(t *testing.T) {
	root := t.TempDir()
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	l := d.u.lister()
	l.SetLock(app.LockSoft)
	s := d.u.Snapshot()
	ts := s.Panes[0].Tabs[0]
	if ts.Lock != "soft" || ts.LockPath == nil || *ts.LockPath != root || ts.Locked {
		t.Fatalf("snapshot: %+v", ts)
	}
	d2 := newDriver(t)
	d2.u.Restore(s)
	if l2 := d2.u.ws.Panes[0].Tabs[0]; l2.Lock != app.LockSoft || l2.LockPath != root {
		t.Fatalf("restored: %v %q", l2.Lock, l2.LockPath)
	}

	var old TabState
	if err := json.Unmarshal([]byte(`{"path": "C:\\x", "locked": true}`), &old); err != nil {
		t.Fatal(err)
	}
	if tabLock(old) != app.LockHard || tabLockPath(old) != `C:\x` {
		t.Fatalf("old session: %v %q", tabLock(old), tabLockPath(old))
	}

	// Locked to This PC (path ""), saved while elsewhere: kept.
	l.Navigate(app.ThisPC)
	d.settle()
	l.SetLock(app.LockSoft)
	l.Navigate(root)
	d.settle()
	s = d.u.Snapshot()
	d3 := newDriver(t)
	d3.u.Restore(s)
	if l3 := d3.u.ws.Panes[0].Tabs[0]; l3.Lock != app.LockSoft || l3.LockPath != app.ThisPC || l3.Path != root {
		t.Fatalf("This PC lock restored: %v %q at %q", l3.Lock, l3.LockPath, l3.Path)
	}
}

// The wheel scrolls an overflowing tab bar by a tab per notch.
func TestTabBarWheel(t *testing.T) {
	d := newFileDriver(t, "a")
	ws := d.u.ws
	for range 30 {
		ws.AddTab(0, d.u.lister().Path, -1, false)
	}
	d.settle()
	bar := &d.u.pane(0).pv.tabs
	if !bar.TabRect(len(ws.Panes[0].Tabs) - 1).Empty() {
		t.Fatal("bar does not overflow")
	}
	at := f32.Pt(float32(bar.TabRect(0).Min.X+20), d.tabBarY())
	scroll := func(dy float32) {
		d.now += 50 * time.Millisecond
		d.router.Queue(
			pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at, Time: d.now},
			pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, dy), Time: d.now},
		)
		d.frame()
		d.frame()
	}
	// By default the wheel turned up shows the tabs further right.
	scroll(-120)
	if !bar.TabRect(0).Empty() || bar.TabRect(1).Empty() {
		t.Fatal("wheel up: the first tab must scroll out")
	}
	scroll(-240)
	if !bar.TabRect(2).Empty() || bar.TabRect(3).Empty() {
		t.Fatal("wheel up twice more: first visible tab must be 3")
	}
	scroll(360)
	if bar.TabRect(0).Empty() {
		t.Fatal("wheel down: back to the first tab")
	}

	// tabs.wheelDown "right" turns it round.
	d.u.settings.Tabs.WheelDown = app.WheelDownRight
	scroll(120)
	if !bar.TabRect(0).Empty() || bar.TabRect(1).Empty() {
		t.Fatal("wheelDown right, wheel down: the first tab must scroll out")
	}
	scroll(-120)
	if bar.TabRect(0).Empty() {
		t.Fatal("wheelDown right, wheel up: back to the first tab")
	}
}

// The + of the tab bar opens the current folder in a new tab behind the
// last one, not next to the current tab.
func TestTabBarPlusAtEnd(t *testing.T) {
	d := newFileDriver(t, "a")
	ws := d.u.ws
	ws.AddTab(0, d.u.lister().Path, -1, false)
	ws.AddTab(0, d.u.lister().Path, -1, false)
	d.settle()
	p := ws.Panes[0]
	cur := p.Lister()
	cur.ShowHidden = !cur.ShowHidden // a view setting the new tab takes
	if p.Current != 0 || len(p.Tabs) != 3 {
		t.Fatalf("setup: current %d of %d", p.Current, len(p.Tabs))
	}
	bar := &d.u.pane(0).pv.tabs
	r := bar.PlusRect()
	d.click(f32.Pt(float32(r.Min.X+r.Dx()/2), d.tabBarY()))
	d.settle()
	if len(p.Tabs) != 4 || p.Current != 3 {
		t.Fatalf("after +: current %d of %d, want 3 of 4", p.Current, len(p.Tabs))
	}
	if p.Tabs[0] != cur || p.Tabs[3].ShowHidden != cur.ShowHidden || p.Tabs[3].Path != cur.Path {
		t.Fatal("new tab is not a copy of the current tab behind the last one")
	}
}

// lockedTabs returns a driver with two tabs in the left lister, the first
// one current and locked with lock, and tabs.confirmCloseLocked set to
// confirm.
func lockedTabs(t *testing.T, lock app.LockMode, confirm bool) (*uiDriver, *app.Lister) {
	d := newFileDriver(t, "a")
	l := d.u.lister()
	d.u.addTab(0, l.Path, 0, false, l)
	l.SetLock(lock)
	d.u.settings.Tabs.ConfirmCloseLocked = confirm
	d.settle()
	d.settleFocus()
	return d, l
}

// With tabs.confirmCloseLocked a locked tab asks before Tab CLOSE closes
// it: Cancel keeps it, Close closes it. A soft lock asks too.
func TestCloseLockedAsks(t *testing.T) {
	for _, lock := range []app.LockMode{app.LockHard, app.LockSoft} {
		d, l := lockedTabs(t, lock, true)
		d.runLine("Tab CLOSE")
		d.tabDialogIs("Close locked tab")
		d.key(key.NameEscape, 0)
		d.settle()
		if d.u.ws.Panes[0].Index(l) < 0 || d.tq().IsOpen() {
			t.Fatalf("%v, Cancel: tab closed or question open", lock)
		}
		d.settleFocus()
		d.runLine("Tab CLOSE")
		d.tabDialogIs("Close locked tab")
		d.key(key.NameReturn, 0) // Close is the default
		d.settle()
		if d.u.ws.Panes[0].Index(l) >= 0 || len(d.u.ws.Panes[0].Tabs) != 1 {
			t.Fatalf("%v, Close: tab still open", lock)
		}
	}
}

// Without the setting, or for a tab without a lock, Tab CLOSE closes at
// once; the last tab of a lister does not ask either.
func TestCloseLockedNoQuestion(t *testing.T) {
	d, l := lockedTabs(t, app.LockHard, false)
	d.runLine("Tab CLOSE")
	if d.u.ws.Panes[0].Index(l) >= 0 || d.tq().IsOpen() {
		t.Fatal("setting off: locked tab not closed at once")
	}

	d, l = lockedTabs(t, app.LockOff, true)
	d.runLine("Tab CLOSE")
	if d.u.ws.Panes[0].Index(l) >= 0 || d.tq().IsOpen() {
		t.Fatal("no lock: tab not closed at once")
	}

	d, l = lockedTabs(t, app.LockHard, true)
	d.u.closeTabNow(0, 1)
	d.u.closeTab(0, 0) // Tab CLOSE is disabled, the × may still come
	d.settle()
	if d.u.ws.Panes[0].Index(l) != 0 || d.tq().IsOpen() {
		t.Fatal("last tab: asked or closed")
	}
}

// The × of a locked tab in the background makes it current and asks
// there; the answer closes the tab where it is by then.
func TestCloseLockedBackground(t *testing.T) {
	d, l := lockedTabs(t, app.LockHard, true)
	d.u.ws.SelectTab(0, 1)
	d.settle()
	d.u.closeTab(0, 0) // as the × does
	d.settle()
	if d.u.lister() != l {
		t.Fatal("the locked tab did not become current")
	}
	d.tabDialogIs("Close locked tab")
	d.u.ws.MoveTab(0, 0, 1) // the tab moves while it asks
	d.key(key.NameReturn, 0)
	d.settle()
	if d.u.ws.Panes[0].Index(l) >= 0 || len(d.u.ws.Panes[0].Tabs) != 1 {
		t.Fatal("moved tab not closed")
	}
}
