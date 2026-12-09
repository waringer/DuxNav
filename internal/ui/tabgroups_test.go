package ui

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
)

// answer waits for the dialog title, types text (if any) and presses the
// button right steps right of the default.
func (d *uiDriver) answer(title, text string, right int) {
	d.t.Helper()
	d.dialogIs(title)
	if text != "" {
		d.typeText(text)
	}
	for range right {
		d.key(key.NameRightArrow, 0)
	}
	d.key(key.NameReturn, 0)
	d.frame()
	d.settle()
}

// groupNames returns the names of the groups of u, after checking that
// the file holds the same once saved.
func groupNames(t *testing.T, u *Window) []string {
	t.Helper()
	names := func(gs []TabGroup) []string {
		var out []string
		for _, g := range gs {
			out = append(out, g.Name)
		}
		return out
	}
	u.groupsSaver.wait()
	gs, err := loadTabGroups()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := names(gs), names(u.groups); !slices.Equal(got, want) {
		t.Fatalf("file %v, memory %v", got, want)
	}
	return names(u.groups)
}

func TestTabGroups(t *testing.T) {
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	d := newFileDriver(t, "a")
	ws := d.u.ws
	p0, p1 := ws.Panes[0], ws.Panes[1]
	root := p0.Lister().Path
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	ws.AddTab(0, sub, -1, false)
	d.settle()
	p0.Tabs[0].SetLock(app.LockSoft)
	p0.Tabs[1].SetView(app.ViewList)
	d.u.view(p0.Tabs[1]).list.Columns[colName].Width = 222

	// One lister.
	d.u.saveGroupDialog(0, false, nil)
	d.answer("Save tabs", "work", 0)
	if got := groupNames(t, d.u); !slices.Equal(got, []string{"work"}) {
		t.Fatalf("groups %v", got)
	}
	right := p1.Lister()
	d.u.closeTab(0, 1)
	d.settle()

	// Cancel changes nothing; "Don't save" loads.
	d.u.loadGroupAsk("work", 0)
	d.answer("Load tab group", "", 2)
	if len(p0.Tabs) != 1 {
		t.Fatal("cancel must not load")
	}
	d.u.loadGroupAsk("work", 0)
	d.answer("Load tab group", "", 1)
	if len(p0.Tabs) != 2 || p0.Tabs[1].Path != sub || p0.Tabs[1].View != app.ViewList ||
		d.u.view(p0.Tabs[1]).list.Columns[colName].Width != 222 || p0.Tabs[0].Lock != app.LockSoft || p0.Tabs[0].LockPath != root {
		t.Fatalf("loaded: %d tabs", len(p0.Tabs))
	}
	if p1.Lister() != right || len(p1.Tabs) != 1 {
		t.Fatal("a group of one lister must leave the other alone")
	}
	if len(d.u.views) != len(p0.Tabs)+len(p1.Tabs) {
		t.Fatalf("%d views left for %d tabs", len(d.u.views), len(p0.Tabs)+len(p1.Tabs))
	}

	// Both sides; loading it with "Save…" first saves exactly what it
	// replaces (both listers), offering the name of the last such group.
	d.u.saveGroupDialog(0, true, nil)
	d.answer("Save tabs of both sides", "duo", 0)
	ws.AddTab(1, sub, -1, true)
	ws.ToggleDual()
	d.settle()
	d.u.loadGroupAsk("duo", 0)
	d.dialogIs("Load tab group")
	d.key(key.NameReturn, 0)
	d.frame()
	d.dialogIs("Save tabs of both sides")
	if d.u.dlg.Title != "Save tabs of both sides" {
		t.Fatal("save first: wrong dialog")
	}
	d.answer("Save tabs of both sides", "before", 0)
	if !ws.Dual || len(p0.Tabs) != 2 || len(p1.Tabs) != 1 || p1.Lister().Path != root {
		t.Fatalf("duo: dual %v, %d/%d tabs", ws.Dual, len(p0.Tabs), len(p1.Tabs))
	}
	gs := d.u.groups
	before := gs[groupIndex(gs, "before")]
	if !before.Both || len(before.Panes) != 2 || len(before.Panes[1].Tabs) != 2 {
		t.Fatalf("saved before loading: %+v", before)
	}

	// The same name warns at the field first, nothing saved; changing the
	// text and back warns again; saving again with the warning shown
	// replaces.
	d.u.saveGroupDialog(0, false, nil)
	d.answer("Save tabs", "WORK", 0)
	warned := func(when string) {
		t.Helper()
		if !d.u.dlg.IsOpen() || !strings.Contains(d.u.dlg.Error(), `"work" exists already`) {
			t.Fatalf("%s: open %v, error %q", when, d.u.dlg.IsOpen(), d.u.dlg.Error())
		}
		if got := groupNames(t, d.u); !slices.Equal(got, []string{"before", "duo", "work"}) {
			t.Fatalf("%s: replaced without asking %v", when, got)
		}
	}
	warned("first save")
	d.typeText("X")
	d.key(key.NameDeleteBackward, 0)
	d.key(key.NameReturn, 0)
	d.frame()
	warned("text changed")
	d.key(key.NameReturn, 0)
	d.frame()
	d.settle()
	if got := groupNames(t, d.u); !slices.Equal(got, []string{"before", "duo", "WORK"}) || d.u.dlg.IsOpen() {
		t.Fatalf("replace: %v", got)
	}

	// Rename; to a name in use: a hint at the field, the dialog stays open,
	// nothing changes.
	d.u.renameGroupDialog("WORK")
	d.answer("Rename tab group", "job", 0)
	d.u.renameGroupDialog("job")
	d.answer("Rename tab group", "Duo", 0)
	if !d.u.dlg.IsOpen() || !strings.Contains(d.u.dlg.Error(), `"duo" exists already`) {
		t.Fatalf("rename to a name in use: open %v, hint %q", d.u.dlg.IsOpen(), d.u.dlg.Error())
	}
	d.key(key.NameEscape, 0)
	d.frame()
	if got := groupNames(t, d.u); !slices.Equal(got, []string{"before", "duo", "job"}) {
		t.Fatalf("rename: %v", got)
	}

	// Delete asks; Cancel is the default.
	d.u.deleteGroupAsk("job")
	d.answer("Delete tab group", "", 0)
	d.u.deleteGroupAsk("job")
	d.dialogIs("Delete tab group")
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.frame()
	if got := groupNames(t, d.u); !slices.Equal(got, []string{"before", "duo"}) {
		t.Fatalf("delete: %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, tabGroupsFile)); err != nil {
		t.Fatal(err)
	}
}

// The groups submenu comes first in the tab menu and lists the groups. It
// shows the groups in memory: opening it does not read the file.
func TestTabGroupsMenu(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	d := newFileDriver(t, "a")
	d.u.setGroups([]TabGroup{{Name: "b&w", Panes: []PaneState{d.u.paneState(0)}}})
	d.u.groupsSaver.wait()
	// Changed on disk behind DuxNav's back: not read again.
	if err := config.Save(tabGroupsFile, tabGroups{Version: len(tabGroupsMigrations), Groups: []TabGroup{{Name: "disk"}}}); err != nil {
		t.Fatal(err)
	}
	d.u.tabMenu(0, 0, image.Pt(50, 50))
	d.frame()
	items := d.u.menu.Menu(0).Items
	if items[0].Label != "Groups" || items[0].Sub == nil {
		t.Fatalf("first item %q", items[0].Label)
	}
	var labels []string
	for _, it := range items[0].Sub.Items {
		labels = append(labels, it.Label)
	}
	if !slices.Contains(labels, "b&w") || !slices.Contains(labels, "Saved tab groups") || slices.Contains(labels, "disk") {
		t.Fatalf("groups menu %q", labels)
	}
}

// Hovering a submenu item opens it after the delay through a timer
// (MenuHost.Wake), not InvalidateCmd{At}: one wake per hover.
func TestSubmenuOpensByTimer(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	d := newFileDriver(t, "a")
	var wakes atomic.Int32
	d.u.menu.Wake = func(dd time.Duration) { wakes.Add(1); d.u.wakeAfter(dd) }
	d.u.tabMenu(0, 0, image.Pt(50, 50))
	d.frame()
	r := d.u.menu.ItemRect(0, 0) // "&Groups"
	pt := f32.Pt(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
	d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pt, Time: d.now})
	d.frame()
	d.waitFor("submenu", func() bool { return d.u.menu.Levels() == 2 })
	if n := wakes.Load(); n != 1 {
		t.Fatalf("%d wakes for one hover", n)
	}
}
