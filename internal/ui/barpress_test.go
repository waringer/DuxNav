package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/ui/widget"
)

// The separator of the breadcrumb stays pressed while its list of
// subfolders is open, until it closes; another menu later does not press
// it again.
func TestBreadcrumbDropdownPressed(t *testing.T) {
	d := newFileDriver(t, "file.txt")
	u := d.u
	root := u.lister().Path
	if err := os.Mkdir(filepath.Join(root, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	d.settle()
	d.waitFor("separator after the last segment", func() bool { return !d.tv().crumb.NoSubdirs })
	d.frame()
	check := func(when string, part widget.CrumbPart, path string) {
		t.Helper()
		if gp, gs := d.tv().crumb.Pressed(); gp != part || gs != path {
			t.Errorf("%s: pressed %v %q, want %v %q", when, gp, gs, part, path)
		}
	}
	d.clickMods(d.sepPoint(0), 0, false)
	d.frame()
	d.frame()
	if !u.menu.IsOpen() {
		t.Fatal("no dropdown")
	}
	last := d.tv().crumb.Segments()
	check("dropdown open", widget.CrumbSeparator, last[len(last)-1].Path)
	d.closeMenu()
	check("dropdown closed", widget.CrumbNone, "")

	d.runLine("Filter EXT=txt") // another menu: that of the filter
	d.settle()
	d.click(widget.Center(u.pane(0).pv.filterRect.Add(u.paneOrigin[0])))
	d.frame()
	d.frame()
	if !u.menu.IsOpen() {
		t.Fatal("no filter menu")
	}
	check("filter menu open", widget.CrumbNone, "")
}

// The filter button of the status bar stays pressed while its menu is
// open, until it closes.
func TestFilterButtonPressed(t *testing.T) {
	d := filterDriver(t)
	u := d.u
	d.runLine("Filter EXT=md")
	d.settle()
	btn := &u.pane(0).pv.filterBtn
	if btn.Pressed() {
		t.Fatal("pressed before a click")
	}
	d.click(widget.Center(u.pane(0).pv.filterRect.Add(u.paneOrigin[0])))
	d.frame()
	d.frame()
	if !u.menu.IsOpen() {
		t.Fatal("no filter menu")
	}
	if !btn.Pressed() {
		t.Error("not pressed while its menu is open")
	}
	d.closeMenu()
	if btn.Pressed() {
		t.Error("pressed after its menu closed")
	}
}
