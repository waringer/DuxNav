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
// area of search results has none. The verb rename opens the editor on
// the hit, delete removes it through the job queue.
func TestSearchShellMenu(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	rec := &fakeRecycle{}
	d.useQueue(rec)
	u := d.u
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

	d.settleFocus()
	f := u.ownVerb("rename", l, []string{b})
	if f == nil {
		t.Fatal("rename not intercepted")
	}
	f(layout.Context{})
	d.frame()
	d.frame()
	if tv := d.tv(); !tv.list.Renaming() || tv.renaming != b {
		t.Fatalf("rename editor %v on %q", tv.list.Renaming(), tv.renaming)
	}
	d.tv().list.StopRename()
	d.tv().renaming = ""

	f = u.ownVerb("delete", l, []string{a})
	if f == nil {
		t.Fatal("delete not intercepted")
	}
	f(layout.Context{})
	d.waitFor("recycled", func() bool { return !exists(a) })
	hitsAre(d, l, "b.txt")
}
