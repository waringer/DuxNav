package ui

import (
	"slices"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// TestPowerView (M10d1): Power is Details in higher rows: Ctrl+Shift+4,
// Set VIEW and Ctrl+wheel switch to it, click, keys and rename work, the
// header stays.
func TestPowerView(t *testing.T) {
	d := newFileDriver(t, numbered(60)...)
	d.settleFocus()
	l, list := d.u.lister(), d.tv().list
	height := func() int {
		t.Helper()
		d.frame()
		r, ok := list.ItemRect(0, d.u.th, layout.Context{})
		if !ok {
			t.Fatal("row 0 not visible")
		}
		return r.Dy()
	}
	low, header := height(), list.HeaderHeight()

	d.key("4", key.ModShortcut|key.ModShift)
	if h := height(); l.View != app.ViewPower || list.Mode != widget.ModeDetails || h != 52 || list.HeaderHeight() != header {
		t.Fatalf("view %v, mode %v, rows %d high, header %d", l.View, list.Mode, h, list.HeaderHeight())
	}
	d.clickMods(d.itemPoint(2), 0, false)
	if l.Cursor != 2 || !slices.Equal(l.SelectedNames(), []string{l.Entry(2).Name}) {
		t.Fatalf("click: cursor %d, %v", l.Cursor, l.SelectedNames())
	}
	d.key(key.NameDownArrow, 0)
	if l.Cursor != 3 {
		t.Fatalf("down: cursor %d", l.Cursor)
	}
	d.key(key.NameF2, 0)
	if !list.Renaming() || list.RenameRow() != 3 {
		t.Fatalf("rename row %d", list.RenameRow())
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.key(key.NameEnd, 0)
	if l.Cursor != 59 {
		t.Fatalf("End: cursor %d", l.Cursor)
	}
	d.frame()
	if r, ok := list.ItemRect(59, d.u.th, layout.Context{}); !ok || r.Dy() != 52 {
		t.Fatalf("End: last row at %v (%v)", r, ok)
	}
	d.key(key.NameHome, 0)
	d.frame()

	for _, s := range []struct {
		dy   float32
		want app.ViewMode
	}{{120, app.ViewDetails}, {120, app.ViewDetails}, {-120, app.ViewPower}, {-120, app.ViewList}, {120, app.ViewPower}} {
		d.wheel(d.itemPoint(0), s.dy, key.ModShortcut)
		if l.View != s.want {
			t.Fatalf("ctrl+wheel %v: %v, want %v", s.dy, l.View, s.want)
		}
	}
	d.runLine("Set VIEW=details")
	if h := height(); h != low {
		t.Fatalf("back in Details: rows %d high, were %d", h, low)
	}
	d.runLine("Set VIEW=power")
	if l.View != app.ViewPower {
		t.Fatalf("Set VIEW=power: %v", l.View)
	}
}

// TestPowerViewKept: the session and presets keep the view.
func TestPowerViewKept(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.u.lister().SetView(app.ViewPower)
	if s := d.u.paneState(0); s.Tabs[0].View != "power" {
		t.Fatalf("session: %q", s.Tabs[0].View)
	}
	if v := viewName(app.ViewPower); v != "power" || viewArgs[v] != app.ViewPower {
		t.Fatalf("preset: %q", v)
	}
}
