//go:build windows

package ui

import (
	"image"
	"slices"
	"testing"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/platform/shell"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// thisPCItems is a shell menu of the item This PC: Open, Rename and Delete
// are ours (or would open Explorer).
var thisPCItems = []shell.Item{
	{Label: "Shell open", Verb: "open", Cmd: 1},
	{Label: "Map network drive...", Verb: "connectNetworkDrive", Cmd: 2},
	{Label: "Shell rename", Verb: "rename", Cmd: 3},
	{Label: "Shell delete", Verb: "delete", Cmd: 4},
	{Label: "Properties", Verb: "properties", Cmd: 5},
}

// The tree, the path bar and the free area of This PC ask for the menu of
// the item This PC (not of its background); its commands run in the shell.
func TestThisPCShellMenu(t *testing.T) {
	d, f := fakeShellDriver(t)
	pt := image.Pt(50, 50)
	l := d.u.lister()
	for _, c := range []struct {
		name string
		open func()
	}{
		{"tree", func() { d.u.treeMenu(d.u.tree.model.Group(app.GroupThisPC), pt, false) }},
		{"path bar", func() { d.u.crumbContextMenu(d.u.pane(0), app.ThisPC, pt) }},
		{"free area", func() {
			l.Navigate(app.ThisPC)
			d.waitFor("This PC", func() bool { d.frame(); return l.Path == app.ThisPC && !l.Loading })
			d.u.entryMenu(d.u.pane(0), -1, pt, false)
		}},
	} {
		c.open()
		q := f.next(t)
		if !slices.Equal(q.req.Paths, []string{shell.ThisPCPath}) || q.req.Folder != "" || q.req.Rename {
			t.Fatalf("%s: asked for %+v", c.name, q.req)
		}
		fm := &fakeMenu{}
		q.done(fm, thisPCItems, nil)
		d.waitFor(c.name+": shell entries", func() bool { return slices.Contains(d.menuLabels(0), "Properties") })
		got := d.menuLabels(0)
		if !slices.Contains(got, "Map network drive...") || slices.ContainsFunc(got, func(s string) bool {
			return s == "Shell open" || s == "Shell rename" || s == "Shell delete"
		}) {
			t.Fatalf("%s: %q", c.name, got)
		}
		clickMenuItem(d, "Properties")
		d.frame()
		if !slices.Equal(fm.ran, []int{5}) {
			t.Fatalf("%s: ran %v", c.name, fm.ran)
		}
	}
}

// This PC from the tree or the path bar is no item of the lister: a lister
// in the recycle bin does not keep its menu away.
func TestThisPCShellMenuBin(t *testing.T) {
	d, f := fakeShellDriver(t)
	pt := image.Pt(50, 50)
	var b menuBuilder
	b.add(widget.MenuItem{Label: "Own"}, func(layout.Context) {})
	m := d.u.openMenu(&b, pt)
	d.u.addShellMenu(m, &app.Lister{Path: app.RecycleBin}, []string{app.ThisPC}, true, false, pt)
	if q := f.next(t); !slices.Equal(q.req.Paths, []string{shell.ThisPCPath}) {
		t.Fatalf("asked for %+v", q.req)
	}
}
