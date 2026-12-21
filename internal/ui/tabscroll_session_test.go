package ui

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/config"
)

// The scroll position of an overflowing tab bar is saved in the session
// and restored exactly (Rh).
func TestSessionTabBarScroll(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	root := t.TempDir()

	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	ws := d.u.ws
	ws.Dual = false
	for range 30 {
		ws.AddTab(0, root, -1, false)
	}
	d.settle()
	tabs := &d.u.panes[0].tabs
	if tabs.First() != 0 {
		t.Fatalf("first %d before scrolling", tabs.First())
	}
	r := d.u.panes[0].tabsRect
	at := f32.Pt(float32(r.Min.X+20), float32(r.Min.Y+r.Dy()/2))
	for range 4 {
		// wheel up: the tabs further right
		d.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, -120)})
		d.frame()
	}
	if tabs.First() != 4 {
		t.Fatalf("first %d after scrolling, want 4", tabs.First())
	}
	s := d.u.Snapshot()
	if f := s.Panes[0].First; f == nil || *f != 4 {
		t.Fatalf("saved first %v", f)
	}
	if err := config.Save(sessionFile, s); err != nil {
		t.Fatal(err)
	}

	d2 := newDriver(t)
	d2.u.Start(nil, root)
	d2.settle()
	tabs2 := &d2.u.panes[0].tabs
	if got := tabs2.First(); got != 4 {
		t.Fatalf("restored first %d, want 4", got)
	}
	if r := tabs2.TabRect(4); r.Empty() || r.Min.X != r.Dy() { // right behind the left button, a square
		t.Fatalf("tab 4 not first shown: %v", r)
	}
}

// A session without the position (before Rh) shows the current tab.
func TestSessionTabBarScrollOld(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	root := t.TempDir()

	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	d.u.ws.Dual = false
	for range 30 {
		d.u.ws.AddTab(0, root, -1, false)
	}
	d.u.ws.Panes[0].Current = 25
	d.settle()
	s := d.u.Snapshot()
	s.Panes[0].First = nil
	if err := config.Save(sessionFile, s); err != nil {
		t.Fatal(err)
	}

	d2 := newDriver(t)
	d2.u.Start(nil, root)
	d2.settle()
	if r := d2.u.panes[0].tabs.TabRect(25); r.Empty() || r.Max.X > 1000 {
		t.Fatalf("current tab 25 not visible: %v", r)
	}
}
