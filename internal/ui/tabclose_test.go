package ui

import (
	"testing"

	"github.com/waringer/DuxNav/internal/ui/widget"
)

// The setting tabs.closeButton reaches the tab bar at the next frame:
// always makes the tabs wider (room for the ×), never as narrow as hover.
func TestTabCloseSetting(t *testing.T) {
	d := newDriver(t)
	d.u.Open(t.TempDir())
	d.settle()
	bar := &d.u.panes[0].tabs
	if bar.Close != widget.TabCloseHover {
		t.Fatalf("default mode %v", bar.Close)
	}
	hover := bar.TabRect(0).Dx()
	for _, c := range []struct {
		value string
		mode  widget.TabCloseMode
		wider bool
	}{
		{"always", widget.TabCloseAlways, true},
		{"never", widget.TabCloseNever, false},
		{"hover", widget.TabCloseHover, false},
	} {
		settingDefs[defIndex(t, "tabs.closeButton")].set(&d.u.settings, c.value)
		d.frame()
		if bar.Close != c.mode {
			t.Fatalf("%s: mode %v, want %v", c.value, bar.Close, c.mode)
		}
		if w := bar.TabRect(0).Dx(); (w > hover) != c.wider || !c.wider && w != hover {
			t.Fatalf("%s: tab width %d, hover %d", c.value, w, hover)
		}
	}
}
