//go:build windows

package ui

import (
	"image"
	"path/filepath"
	"slices"
	"testing"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/ui/widget"
)

// Hits of several folders drag together, by their paths.
func TestSearchDragHits(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	got := d.recordDrags()
	l := searchHere(t, d, "Search *.txt")
	a, b := filepath.Join(root, "a.txt"), filepath.Join(root, `sub\b.txt`)
	l.SelectNames(map[string]bool{a: true, b: true})
	d.u.dragRow(l, l.IndexOf(b), false)
	if len(*got) != 1 {
		t.Fatalf("drags %v", *got)
	}
	paths := slices.Clone((*got)[0].paths)
	slices.Sort(paths)
	if !slices.Equal(paths, []string{a, b}) {
		t.Fatalf("dragged %v", paths)
	}
}

// The shell menu of hits of two folders has the shell's entries; the free
// area of search results has none.
func TestSearchShellMenu(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	u := d.u
	u.realShell()
	defer u.closeWork()
	l := searchHere(t, d, "Search *.txt")
	a, b := filepath.Join(root, "a.txt"), filepath.Join(root, `sub\b.txt`)
	pos := image.Pt(100, 100)

	var mb menuBuilder
	mb.add(widget.MenuItem{Label: "Own"}, func(layout.Context) {})
	m := u.openMenu(&mb, pos)
	u.addShellMenu(m, l, []string{a, b}, false, false, pos)
	d.waitShell("shell entries", m)
	if len(m.Items) < 5 {
		t.Fatalf("items %+v", m.Items)
	}
	u.menu.Close()
	d.frame()
	m = u.openMenu(&mb, pos)
	u.addShellMenu(m, l, nil, true, false, pos)
	if len(m.Items) != 1 {
		t.Fatalf("free area: %+v", m.Items)
	}
	u.menu.Close()
	d.frame()
}
