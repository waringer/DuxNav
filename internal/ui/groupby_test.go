package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// groupLabels are the labels of the groups the list of the lister shows.
func (d *uiDriver) groupLabels() string {
	d.frame()
	var ls []string
	for _, g := range d.tv().list.Groups {
		ls = append(ls, g.Label)
	}
	return strings.Join(ls, "|")
}

// TestGroupByCommand (L1b1): Set GROUP groups the list, with a check in the
// menus, and is not available for columns that do not exist here nor in
// List.
func TestGroupByCommand(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.jpg", "c.txt")
	u, l := d.u, d.u.lister()
	d.runLine("Set GROUP=type")
	if got := d.groupLabels(); got != "JPG File|TXT File" {
		t.Fatalf("groups %q", got)
	}
	menu := func(sub string) map[string]widget.MenuItem {
		var b menuBuilder
		u.tabSettings(&b, cmdTarget{p: u.pane(0)})
		items := map[string]widget.MenuItem{}
		for _, it := range b.items {
			if it.Label == sub {
				for _, s := range it.Sub.Items {
					items[s.Label] = s
				}
			}
		}
		return items
	}
	m := menu("Group by")
	if !m["Type"].Checked || m["None"].Checked || m["Size"].Checked || m["Size"].Disabled || m["Modified"].Label == "" || m["Created"].Label == "" {
		t.Fatalf("menu %+v", m)
	}
	for _, no := range []string{"Folder", "Original location", "File system", "Hard links", "Date deleted", "Attributes"} {
		if _, ok := m[no]; ok {
			t.Errorf("menu has %q", no)
		}
	}
	for _, line := range []string{"Set GROUP=folder", "Set GROUP=origin", "Set GROUP=fs", "Set GROUP=deleted", "Set GROUP=type VIEW=list"} {
		if err := d.runOn(line); !errors.Is(err, command.ErrDisabled) {
			t.Errorf("%s: %v, want disabled", line, err)
		}
	}
	if err := d.runOn("Set GROUP=attr"); err == nil {
		t.Error("Set GROUP=attr accepted")
	}
	x := cmdTarget{p: u.pane(0)}
	if !u.linesChecked(x, cmdLines{"Set GROUP=type"}) || u.linesChecked(x, cmdLines{"Set GROUP=none"}) {
		t.Error("the check of a button with Set GROUP")
	}
	d.runLine("Set SORT=size")
	if l.Sort.Group != app.GroupBy(app.ByType) || l.Sort.Key != app.BySize {
		t.Errorf("Set SORT: %+v", l.Sort)
	}
	d.runLine("Set SORT=name")

	d.runLine("Set VIEW=list")
	if got := d.groupLabels(); got != "" || l.Entry(0).Name != "a.txt" {
		t.Fatalf("List: groups %q, first %s", got, l.Entry(0).Name)
	}
	if m := menu("Group by"); !m["Type"].Disabled || !m["Type"].Checked || !m["None"].Disabled {
		t.Errorf("menu in List %+v", m)
	}
	d.runLine("Set VIEW=power GROUP=name")
	if got := d.groupLabels(); got != "A|B|C" {
		t.Fatalf("Power: groups %q", got)
	}
	// The menu of the header: grouped by Name, so it switches off.
	d.runLine("Set VIEW=details")
	d.settle()
	d.headerMenu(colName, "Group by this column")
	if got := d.groupLabels(); got != "" || l.Sort.Group != app.GroupNone {
		t.Fatalf("header menu: groups %q", got)
	}
	d.headerMenu(colSize, "Group by this column")
	if got := d.groupLabels(); got != "Empty" {
		t.Fatalf("header menu of Size: groups %q", got)
	}
}

// TestGroupedList: clicks, keys and renaming work on the rows of a grouped
// list; the cursor skips the headers.
func TestGroupedList(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.jpg", "c.txt", "d.jpg")
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	l, list := d.u.lister(), d.tv().list
	d.runLine("Set GROUP=type") // b d | a c
	d.frame()
	cur := func(want string) {
		t.Helper()
		if e, ok := l.CursorEntry(); !ok || e.Name != want || !slices.Equal(l.SelectedNames(), []string{want}) {
			t.Fatalf("cursor on %v, selected %v, want %s", e, l.SelectedNames(), want)
		}
	}
	d.click(d.itemPoint(2))
	cur("a.txt")
	d.settleFocus()
	d.key(key.NameUpArrow, 0)
	cur("d.jpg")
	d.key(key.NameDownArrow, 0)
	cur("a.txt")
	d.key(key.NameHome, 0)
	cur("b.jpg")
	d.key(key.NamePageDown, 0)
	cur("c.txt")
	d.key(key.NamePageUp, 0)
	cur("b.jpg")
	d.now += 2 * time.Second
	d.clickMods(d.itemPoint(2), key.ModShift, false)
	if got := l.SelectedNames(); !slices.Equal(got, []string{"b.jpg", "d.jpg", "a.txt"}) {
		t.Fatalf("Shift+click: %v", got)
	}
	// A click on the header of the second group collapses it and deselects
	// its rows; another one expands it.
	r, ok := list.ItemRect(2, d.u.th, layout.Context{})
	if !ok {
		t.Fatal("row 2 not visible")
	}
	p := d.itemPoint(2)
	p.Y -= float32(r.Dy())
	d.now += 2 * time.Second
	d.click(p)
	if got := l.SelectedNames(); !slices.Equal(got, []string{"b.jpg", "d.jpg"}) || l.Len() != 2 {
		t.Fatalf("click on a header: %d rows, selected %v", l.Len(), got)
	}
	d.click(p)
	if l.Len() != 4 {
		t.Fatalf("second click: %d rows", l.Len())
	}

	// Renamed to another type, the file goes to that group with the cursor.
	d.now += 2 * time.Second
	d.click(d.itemPoint(0))
	cur("b.jpg")
	d.settleFocus()
	d.key(key.NameF2, 0)
	d.frame()
	d.frame() // the editor takes the focus
	if !list.Renaming() {
		t.Fatal("rename editor not open")
	}
	d.key("A", key.ModShortcut)
	d.typeText("b.txt")
	d.key(key.NameReturn, 0)
	d.waitFor("the renamed file", func() bool {
		e, ok := l.CursorEntry()
		return ok && e.Name == "b.txt" && !l.Awaiting()
	})
	d.settle()
	if got := d.groupLabels(); got != "JPG File|TXT File" || l.IndexOf("b.txt") != 2 {
		t.Fatalf("renamed: groups %q, row %d", got, l.IndexOf("b.txt"))
	}
	cur("b.txt")
}

// TestGroupSession: tabs and the shared views keep the grouping in the
// session; a duplicated tab and one opened from the tab take it.
func TestGroupSession(t *testing.T) {
	fakeBin(t, `C:\docs\a.txt`)
	d := newFileDriver(t, "a.txt", "b.jpg")
	d.runLine("Set GROUP=ext")
	d.settle()
	if s := d.u.paneState(0); s.Tabs[0].Group != "ext" || tabSort(s.Tabs[0]).Group != app.GroupBy(app.ByExt) {
		t.Fatalf("saved %q", s.Tabs[0].Group)
	}
	if data, _ := json.Marshal(sortState(app.SortSpec{}, nil)); strings.Contains(string(data), "group") {
		t.Errorf("not grouped: %s", data)
	}
	if g := tabSort(TabState{Sort: "name", Group: "nonsense"}).Group; g != app.GroupNone {
		t.Errorf("unknown group: %v", g)
	}
	v := newSearchView()
	v.sort.Group = app.GroupBy(app.ByFolder)
	var r sharedView
	if restoreShared(&r, app.KindSearch, sharedState(v)); r.sort != v.sort {
		t.Errorf("shared view: %+v, want %+v", r.sort, v.sort)
	}
	d.runLine("Tab DUPLICATE")
	d.settle()
	if got := d.groupLabels(); got != "jpg|txt" {
		t.Errorf("duplicated tab: groups %q", got)
	}
	d.runLine(`Go NEWTAB PATH="` + t.TempDir() + `"`)
	d.settle()
	if g := d.u.lister().Sort.Group; g != app.GroupBy(app.ByExt) {
		t.Errorf("new tab: grouped by %v", g)
	}
	// One in the recycle bin leaves the grouping there as it is.
	bin := newBinView().sort
	d.runLine("Go NEWTAB RECYCLEBIN")
	d.settle()
	if l := d.u.lister(); l.Sort.Group != bin.Group || l.TabSort().Group != app.GroupBy(app.ByExt) {
		t.Errorf("new tab in the recycle bin: %+v, own %+v", l.Sort, l.TabSort())
	}
}

// TestGroupShared: in the recycle bin the grouping belongs to all tabs
// there, the folders keep theirs.
func TestGroupShared(t *testing.T) {
	d, _ := binDriver(t, `C:\docs\a.txt`, `D:\other\a.txt`, `C:\docs\b.log`)
	d.runLine("Set GROUP=origin")
	d.settle()
	if got := d.groupLabels(); got != `C:\docs|D:\other` {
		t.Fatalf("groups %q", got)
	}
	d.runLine("Tab DUPLICATE")
	d.settle()
	d.runLine("Set GROUP=type")
	d.settle()
	d.u.ws.SelectTab(0, 0)
	d.settle()
	if got := d.groupLabels(); got != "LOG File|TXT File" {
		t.Fatalf("other tab: groups %q", got)
	}
	d.u.lister().Navigate(t.TempDir())
	d.settle()
	if g := d.u.lister().Sort.Group; g != app.GroupNone {
		t.Fatalf("folder grouped by %v", g)
	}
}

// TestGroupByDate (L1b2): grouped by date, a redraw is due at midnight,
// also without relative dates, as long as such a tab is on screen; in the
// recycle bin the deletion time groups.
func TestGroupByDate(t *testing.T) {
	notAtMidnight(t)
	fakeBin(t, `C:\docs\a.txt`)
	d := newFileDriver(t, "a.txt", "b.txt")
	u, l := d.u, d.u.lister()
	old := time.Now().AddDate(-3, 0, 0)
	if err := os.Chtimes(filepath.Join(l.Path, "a.txt"), old, old); err != nil {
		t.Fatal(err)
	}
	l.Refresh()
	d.settle()
	if u.dates.wake != nil {
		t.Fatal("timer without need")
	}
	d.runLine("Set GROUP=modified")
	if got := d.groupLabels(); got != "Today|Older" {
		t.Fatalf("groups %q", got)
	}
	if u.dates.wake == nil || !u.dates.wakeAt.Equal(app.NextMidnight(time.Now())) {
		t.Fatalf("grouped: timer for %v", u.dates.wakeAt)
	}
	d.runLine("Set VIEW=list")
	d.frame()
	if u.dates.wake != nil {
		t.Error("timer in List")
	}
	d.runLine("Set VIEW=details")
	d.frame()
	if u.dates.wake == nil {
		t.Error("no timer back in Details")
	}
	d.runLine("Set GROUP=none")
	d.frame()
	if u.dates.wake != nil {
		t.Error("timer not grouped")
	}

	d.runLine("Go RECYCLEBIN")
	d.settle()
	d.runLine("Set GROUP=deleted")
	if got := d.groupLabels(); got == "" || got == "No date" {
		t.Errorf("recycle bin: groups %q", got)
	}
}

// TestGroupCollapse (L1b3): the command Group and the menu of the headers
// collapse and expand; the status and the filter count do not take the
// entries for filtered.
func TestGroupCollapse(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.jpg", "c.txt", "d.jpg", "e.log")
	u, l := d.u, d.u.lister()
	for _, line := range []string{"Group COLLAPSE", "Group TOGGLE ALL", "Group EXPAND"} {
		if err := d.runOn(line); !errors.Is(err, command.ErrDisabled) {
			t.Errorf("not grouped: %s: %v", line, err)
		}
	}
	if err := d.runOn("Group ALL"); err == nil || errors.Is(err, command.ErrDisabled) {
		t.Errorf("Group ALL: %v", err)
	}
	d.runLine("Set GROUP=ext") // b d | e | a c
	d.frame()
	l.Click(0, false, false)
	d.runLine("Group TOGGLE")
	if e, _ := l.CursorEntry(); l.Len() != 3 || e.Name != "e.log" {
		t.Fatalf("collapsed: %d rows, cursor on %v", l.Len(), e)
	}
	if s := u.status(l).Left; strings.Contains(s, "filtered") {
		t.Errorf("status %q", s)
	}
	d.runLine("Group TOGGLE")
	if e, _ := l.CursorEntry(); l.Len() != 5 || e.Name != "b.jpg" {
		t.Fatalf("toggled back: %d rows, cursor on %v", l.Len(), e)
	}
	if err := d.runOn("Group EXPAND ALL"); !errors.Is(err, command.ErrDisabled) {
		t.Errorf("all are expanded: %v", err)
	}
	d.runLine("Group COLLAPSE ALL")
	d.frame()
	d.frame()
	if l.Len() != 0 || len(d.tv().list.Groups) != 3 {
		t.Fatalf("collapsed all: %d rows, %d headers", l.Len(), len(d.tv().list.Groups))
	}
	for _, line := range []string{"Group COLLAPSE", "Group COLLAPSE ALL", "Cursor DOWN"} {
		if err := d.runOn(line); !errors.Is(err, command.ErrDisabled) {
			t.Errorf("all collapsed: %s: %v", line, err)
		}
	}
	d.runLine("Group TOGGLE ALL")
	d.frame()

	// The menu of the header above b.jpg.
	header := d.itemPoint(0)
	r, _ := d.tv().list.ItemRect(0, u.th, layout.Context{})
	header.Y -= float32(r.Dy())
	d.now += 2 * time.Second
	d.clickMods(header, 0, true)
	d.frame()
	want := []string{"Collapse group", "Collapse all", "Expand all", "Group by"}
	var got []string
	for _, s := range d.menuLabels(0) {
		if s != "-" {
			got = append(got, s)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("menu %q", got)
	}
	u.menuActs[0](layout.Context{})
	if l.Len() != 3 || l.IndexOf("b.jpg") >= 0 {
		t.Fatalf("Collapse group: %d rows", l.Len())
	}
}

// TestGroupIcons (L1b4): the icon views show the groups; the cursor keys go
// from row to row over the headers, a rubber band selects across groups and
// a click on a header collapses.
func TestGroupIcons(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.jpg", "c.txt", "d.jpg", "e.log")
	l, list := d.u.lister(), d.tv().list
	d.runLine("Set GROUP=ext VIEW=medium") // b d | e | a c
	if got := d.groupLabels(); got != "jpg|log|txt" {
		t.Fatalf("groups %q", got)
	}
	d.frame()
	d.settleFocus()
	cur := func(want string) {
		t.Helper()
		if e, ok := l.CursorEntry(); !ok || e.Name != want {
			t.Fatalf("cursor on %v, want %s", e, want)
		}
	}
	d.click(d.itemPoint(1))
	cur("d.jpg")
	d.settleFocus()
	d.key(key.NameDownArrow, 0)
	cur("e.log")
	d.key(key.NameDownArrow, 0)
	cur("c.txt") // back in the second column
	d.key(key.NameUpArrow, 0)
	d.key(key.NameUpArrow, 0)
	cur("d.jpg")

	// The band over the first column selects one of each group, as the
	// widget reports it.
	l.BeginBand(false, false)
	setBand(l, widget.ListEvent{Index: 2, To: 3, PerLine: 5, Span: [2]int{0, 4}, Hit: func(i int) bool { return i == 0 || i == 2 || i == 3 }})
	l.EndBand(0, 3)
	if got := l.SelectedNames(); !slices.Equal(got, []string{"b.jpg", "e.log", "a.txt"}) {
		t.Fatalf("band: %v", got)
	}
	cur("a.txt")

	r, ok := list.ItemRect(0, d.u.th, layout.Context{})
	if !ok {
		t.Fatal("item 0 not visible")
	}
	p := d.itemPoint(0)
	p.Y -= float32(r.Dy()/2 + 12) // above the tile
	d.now += 2 * time.Second
	d.click(p)
	if l.Len() != 3 {
		t.Fatalf("click on the header: %d rows", l.Len())
	}
	d.runLine("Go PATH=\"" + t.TempDir() + "\"") // empty: no groups, no items
	d.settle()
	if got := d.groupLabels(); got != "" {
		t.Errorf("empty folder: groups %q", got)
	}
}

// TestIconHeightShrunk: the height of a tile asked for with the rows of the
// last layout does not fail after the listing got shorter.
func TestIconHeightShrunk(t *testing.T) {
	d := newFileDriver(t, "a.jpg")
	if h := d.u.rowIconHeight(d.u.lister(), 1, 48); h != 48 {
		t.Errorf("height %d", h)
	}
}
