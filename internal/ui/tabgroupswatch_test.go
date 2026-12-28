package ui

import (
	"encoding/json"
	"image"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/config"
)

// groupsFile returns tabgroups.json with groups of one tab on root.
func groupsFile(t *testing.T, root string, names ...string) string {
	t.Helper()
	gs := []TabGroup{}
	for _, n := range names {
		gs = append(gs, TabGroup{Name: n, Panes: []PaneState{{Tabs: []TabState{{Path: root}}}}})
	}
	data, err := json.Marshal(tabGroups{Version: 1, Groups: gs})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// reloadGroupsFile writes tabgroups.json ("" deletes it) from outside of
// the window and gives it the result as the watcher would.
func reloadGroupsFile(t *testing.T, u *Window, data string) {
	t.Helper()
	writeConfigFile(t, tabGroupsFile, data)
	u.reloadTabGroups(readTabGroupsFile())
}

// groupsWatchDriver starts a window with tabgroups.json data read at the
// start as by DuxNav. data gets the folder shown.
func groupsWatchDriver(t *testing.T, data func(root string) string) (*uiDriver, string) {
	t.Helper()
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	root := t.TempDir()
	writeConfigFile(t, tabGroupsFile, data(root))
	d := newDriver(t)
	d.u.Start(nil, root)
	t.Cleanup(func() { d.u.groupsSaver.wait() }) // before SetDir("")
	d.settle()
	return d, root
}

// memGroups returns the names of the groups in u.
func memGroups(u *Window) []string {
	var ns []string
	for _, g := range u.groups {
		ns = append(ns, g.Name)
	}
	return ns
}

// groupsMenuLabels opens the tab menu and returns the labels of Groups.
func groupsMenuLabels(d *uiDriver) []string {
	d.u.tabMenu(0, 0, image.Pt(50, 50))
	d.frame()
	var ls []string
	for _, it := range d.u.menu.Menu(0).Items[0].Sub.Items {
		ls = append(ls, it.Label)
	}
	d.closeMenu()
	return ls
}

// TestReloadTabGroups: a tabgroups.json changed outside takes effect at
// once; files this window wrote change nothing; a deleted file leaves no
// groups and is not written again.
func TestReloadTabGroups(t *testing.T) {
	d, root := groupsWatchDriver(t, func(root string) string { return groupsFile(t, root, "A", "B") })
	u := d.u
	reloadGroupsFile(t, u, groupsFile(t, root, "D", "C"))
	if got := memGroups(u); !slices.Equal(got, []string{"C", "D"}) || !slices.Contains(groupsMenuLabels(d), "C") {
		t.Fatalf("changed: %v", got)
	}

	set := func(name string) {
		gs, err := u.tabGroups()
		if err != nil {
			t.Fatal(err)
		}
		gs[0].Name = name
		u.setGroups(gs)
	}
	set("A1")
	u.groupsSaver.wait()
	first := readTabGroupsFile()
	set("A2")
	u.reloadTabGroups(first)
	if got := memGroups(u); !slices.Equal(got, []string{"A2", "D"}) {
		t.Fatalf("own older write applied: %v", got)
	}
	u.groupsSaver.wait()

	// Changed outside and back to what was saved here: a change again.
	saved, err := os.ReadFile(configFile(t, tabGroupsFile))
	if err != nil {
		t.Fatal(err)
	}
	reloadGroupsFile(t, u, groupsFile(t, root, "E"))
	reloadGroupsFile(t, u, string(saved))
	if got := memGroups(u); !slices.Equal(got, []string{"A2", "D"}) {
		t.Fatalf("undone outside: %v", got)
	}

	reloadGroupsFile(t, u, "")
	d.settle()
	if len(u.groups) != 0 || u.groupsErr != nil {
		t.Fatalf("gone: %v %v", memGroups(u), u.groupsErr)
	}
	if _, err := os.Stat(configFile(t, tabGroupsFile)); err == nil {
		t.Fatal("tabgroups.json written again")
	}
}

// TestReloadTabGroupsBroken: a file that cannot be read keeps the groups
// for loading, without the offer to save first; all else is off, with a
// dialog once until it can be read again.
func TestReloadTabGroupsBroken(t *testing.T) {
	d, root := groupsWatchDriver(t, func(root string) string { return groupsFile(t, root, "A") })
	u := d.u
	x := cmdTarget{p: u.tabParts(0, u.lister())}
	lines := []string{"TabGroup SAVE", "TabGroup RENAME=A", "TabGroup DELETE=A"}
	for _, l := range lines {
		if u.commandDisabled(x, l) {
			t.Fatalf("%s is grey before", l)
		}
	}
	reloadGroupsFile(t, u, `{"version": 1, "group": []}`)
	if !u.dlg.IsOpen() || u.dlg.Title != "Tab groups" || !strings.Contains(u.dlg.Text, `no "groups"`) {
		t.Fatalf("dialog %v %q", u.dlg.IsOpen(), u.dlg.Text)
	}
	reloadGroupsFile(t, u, `{"version": 1, "groups": {}}`)
	if len(u.dlgQueue) != 0 {
		t.Fatalf("second error: %d queued", len(u.dlgQueue))
	}
	for _, l := range lines {
		if !u.commandDisabled(x, l) {
			t.Errorf("%s is not grey", l)
		}
	}
	if u.commandDisabled(x, "TabGroup LOAD=A") {
		t.Fatal("loading is grey")
	}
	d.answer("Tab groups", "", 0) // OK
	if ls := groupsMenuLabels(d); !slices.Contains(ls, "A") || !slices.Contains(ls, "Saved groups cannot be read") || slices.Contains(ls, "Rename") {
		t.Fatalf("menu %q", ls)
	}
	u.addTab(0, root, 0, true, u.lister())
	d.settle()
	d.runLine("TabGroup LOAD=A")
	d.dialogIs("Load tab group")
	if !slices.Equal(u.dlg.Buttons, []string{"Load", "Cancel"}) {
		t.Fatalf("buttons %q", u.dlg.Buttons)
	}
	d.answer("Load tab group", "", 0)
	if n := len(u.ws.Panes[0].Tabs); n != 1 || u.dlg.IsOpen() {
		t.Fatalf("loaded: %d tabs, dialog %q", n, u.dlg.Title)
	}
	reloadGroupsFile(t, u, groupsFile(t, root, "B"))
	if u.groupsErr != nil || !slices.Equal(memGroups(u), []string{"B"}) || u.commandDisabled(x, "TabGroup SAVE") {
		t.Fatalf("readable: %v %v", u.groupsErr, memGroups(u))
	}
}

// TestTabGroupsBrokenStart: an error reported at the start is not reported
// again; the groups are there once the file is good.
func TestTabGroupsBrokenStart(t *testing.T) {
	d, root := groupsWatchDriver(t, func(string) string { return `{"version": 1, "groups": [` })
	u := d.u
	if u.dlg.Title != "Configuration" || u.groupsErr == nil {
		t.Fatalf("start: dialog %q, %v", u.dlg.Title, u.groupsErr)
	}
	reloadGroupsFile(t, u, `{"version": 1}`)
	if len(u.dlgQueue) != 0 {
		t.Fatalf("reported again: %d queued", len(u.dlgQueue))
	}
	reloadGroupsFile(t, u, groupsFile(t, root, "A"))
	if u.groupsErr != nil || !slices.Equal(memGroups(u), []string{"A"}) {
		t.Fatalf("readable: %v %v", u.groupsErr, memGroups(u))
	}
}

// TestTabGroupGoneWhileAsking: a dialog open while the file changes looks
// its group up again: one that is gone is reported, the others stay.
func TestTabGroupGoneWhileAsking(t *testing.T) {
	d, root := groupsWatchDriver(t, func(root string) string { return groupsFile(t, root, "A", "B") })
	u := d.u
	d.runLine("TabGroup RENAME=A")
	d.dialogIs("Rename tab group")
	reloadGroupsFile(t, u, groupsFile(t, root, "B", "C"))
	d.answer("Rename tab group", "Z", 0)
	d.dialogIs("Rename tab group")
	if !strings.Contains(u.dlg.Text, "does not exist anymore") || !slices.Equal(memGroups(u), []string{"B", "C"}) {
		t.Fatalf("dialog %q, groups %v", u.dlg.Text, memGroups(u))
	}
}

// TestWatchConfigTabGroups: the watcher brings changes of tabgroups.json to
// the window.
func TestWatchConfigTabGroups(t *testing.T) {
	d, root := groupsWatchDriver(t, func(root string) string { return groupsFile(t, root, "A") })
	t.Cleanup(d.u.watchConfig())
	time.Sleep(100 * time.Millisecond) // the watcher is up
	writeConfigFile(t, tabGroupsFile, groupsFile(t, root, "Far"))
	d.waitFor("Far", func() bool { return slices.Equal(memGroups(d.u), []string{"Far"}) })
}
