package ui

import (
	"image"
	"os"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// TestShortcutFor: the key text of a command line comes from the binding
// table, the first binding wins, a line with its own target has none.
func TestShortcutFor(t *testing.T) {
	for _, tc := range []struct{ line, want string }{
		{"Clipboard COPY", "Ctrl+C"}, // before Ctrl+Insert
		{"Clipboard PASTE", "Ctrl+V"},
		{"Clipboard PASTELINK", "Ctrl+Shift+V"},
		{"Set VIEW=details", "Ctrl+Shift+6"},
		{"Go REFRESH", "F5"},
		{"Delete", "Del"},
		{"Delete PERMANENT", "Shift+Del"},
		{"Open", "Enter"},
		{"Sizes", "Ctrl+Alt+S"},
		{"Select PROMPT", "Ctrl+Plus"},
		{"Tab DUPLICATE", "Ctrl+T"},
		{"Tab NEW", ""},
		{"  set   hidden=TOGGLE ", "Ctrl+H"},
		{`Clipboard PASTE TO="C:\x"`, ""},
	} {
		if got := shortcutIn(defaultListBindings, tc.line); got != tc.want {
			t.Errorf("%q: %q, want %q", tc.line, got, tc.want)
		}
	}
}

// menuShortcuts returns label → key text of the items of the open menu
// (submenus included).
func menuShortcuts(items []widget.MenuItem, out map[string]string) map[string]string {
	if out == nil {
		out = map[string]string{}
	}
	for _, it := range items {
		if it.Sub != nil {
			menuShortcuts(it.Sub.Items, out)
		}
		out[it.Label] = it.Shortcut
	}
	return out
}

// TestMenuShortcuts: the entry and folder menus show the same keys as
// before their texts came from the binding table.
func TestMenuShortcuts(t *testing.T) {
	d, _ := dualFileDriver(t, "a.txt")
	l := d.u.lister()
	if err := os.Mkdir(l.Join("sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	l.Reload()
	d.settle()
	fc := testClip(t)
	fc.WriteFiles([]string{l.Join("a.txt")}, false) // "Paste into folder" shows

	check := func(what string, got, want map[string]string) {
		t.Helper()
		for label, key := range want {
			k, ok := got[label]
			if !ok {
				t.Errorf("%s: no item %q", what, label)
			} else if k != key {
				t.Errorf("%s: %q shows %q, want %q", what, label, k, key)
			}
		}
	}
	i := l.IndexOf("sub")
	d.click(d.rowPoint(i))
	d.u.entryMenu(d.u.pane(0), i, image.Pt(50, 50), false)
	check("entry menu", menuShortcuts(d.u.menu.Menu(0).Items, nil), map[string]string{
		"Open": "Enter", "Open in new tab": "", "Open in other lister": "",
		"Cut": "Ctrl+X", "Copy": "Ctrl+C", "Paste into folder": "", "Paste as shortcut into folder": "",
		"Copy to other lister": "", "Move to other lister": "",
		"Rename": "F2", "Delete": "Del", "Delete permanently": "Shift+Del",
		"Copy path": "", "Calculate size": "Ctrl+Alt+S",
	})
	d.u.menu.Close()

	var b menuBuilder
	d.u.folderMenu(&b, d.u.pane(0))
	check("folder menu", menuShortcuts(b.items, nil), map[string]string{
		"Refresh": "F5", "Copy path": "", "Paste": "Ctrl+V", "Paste as shortcut": "Ctrl+Shift+V",
		"New folders…": "Ctrl+N", "Select all": "Ctrl+A",
		"Show hidden files": "Ctrl+H", "Show system files": "Ctrl+Shift+H",
		"Details": "Ctrl+Shift+6", "Power": "Ctrl+Shift+4", "List": "Ctrl+Shift+5", "Medium icons": "Ctrl+Shift+3", "Large icons": "Ctrl+Shift+2",
		"Extra large icons": "Ctrl+Shift+1", "Huge icons": "",
		"Name": "", "Ascending": "",
	})

	// The tab menu: Ctrl+T runs Duplicate, New tab has no key.
	d.u.tabMenu(0, -1, image.Pt(50, 50))
	check("tab bar menu", menuShortcuts(d.u.menu.Menu(0).Items, nil), map[string]string{"New tab": ""})
	d.u.menu.Close()
	d.u.tabMenu(0, 0, image.Pt(50, 50))
	check("tab menu", menuShortcuts(d.u.menu.Menu(0).Items, nil), map[string]string{
		"Duplicate": "Ctrl+T", "Close": "Ctrl+W", "Close others": "",
		"Open in other lister": "", "Move to other lister": "",
		"Off": "", "Locked": "", "Save tabs…": "",
	})
	d.u.menu.Close()
}

// TestMenuDisabled: an item whose command has nothing to do is greyed out.
func TestMenuDisabled(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	l := d.u.lister()
	fc := testClip(t)
	paste := func() widget.MenuItem {
		var b menuBuilder
		d.u.folderMenu(&b, d.u.pane(0))
		for _, it := range b.items {
			if it.Label == "Paste" {
				return it
			}
		}
		t.Fatal("no Paste")
		return widget.MenuItem{}
	}
	if !paste().Disabled {
		t.Fatal("Paste enabled with an empty clipboard")
	}
	fc.WriteFiles([]string{l.Join("a.txt")}, false)
	if paste().Disabled {
		t.Fatal("Paste greyed out with files on the clipboard")
	}
}

// TestEntryMenuExplicitContext: the items work on the entry the menu was
// opened for, even if the cursor moves meanwhile.
func TestEntryMenuExplicitContext(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt", "c.txt")
	d.settleFocus()
	l := d.u.lister()
	tv := d.tv()
	i := l.IndexOf("c.txt")
	d.click(d.rowPoint(i))

	d.u.entryMenu(d.u.pane(0), i, image.Pt(50, 50), false)
	l.MoveCursor(l.IndexOf("a.txt"), false, false)
	clickMenuItem(d, "Copy path")
	d.frame()
	if _, data, ok := d.router.WriteClipboard(); !ok || string(data) != l.Join("c.txt") {
		t.Fatalf("Copy path: %q %v", data, ok)
	}

	d.u.entryMenu(d.u.pane(0), i, image.Pt(50, 50), false)
	l.MoveCursor(l.IndexOf("a.txt"), false, false)
	clickMenuItem(d, "Rename")
	d.frame()
	if tv.renaming != "c.txt" {
		t.Fatalf("Rename works on %q, want c.txt", tv.renaming)
	}
}

// TestSortAndFolderSizesCommands: Set SORT, SORTORDER and FOLDERSIZES.
func TestSortAndFolderSizesCommands(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt")
	d.settleFocus()
	l := d.u.lister()
	tv := d.tv()

	l.SetSortSpec(app.SortSpec{Key: app.ByName, Then: [2]app.SortLevel{{Key: app.ByType}}, NThen: 1})
	d.runBar("Set SORTORDER=desc")
	if l.Sort.Key != app.ByName || !l.Sort.Desc || l.Sort.NThen != 1 {
		t.Fatalf("SORTORDER=desc: %+v", l.Sort)
	}
	d.runBar("Set SORT=size")
	if l.Sort.Key != app.BySize || !l.Sort.Desc || l.Sort.NThen != 0 {
		t.Fatalf("SORT=size: %+v (direction kept, further levels dropped)", l.Sort)
	}
	d.runBar("Set SORTORDER=toggle")
	if l.Sort.Desc {
		t.Fatal("SORTORDER=toggle did not turn ascending")
	}

	d.useSizes(local.FS{})
	drive := platform.DriveFixed
	d.u.sizes.DriveType = func(string) platform.DriveType { return drive }
	d.runBar("Set FOLDERSIZES=on")
	if !l.FolderSizes {
		t.Fatal("FOLDERSIZES=on")
	}
	d.runBar("Set FOLDERSIZES=toggle")
	if l.FolderSizes {
		t.Fatal("FOLDERSIZES=toggle")
	}
	// Not on a network drive (the drive type is cached per volume: a new
	// sizes owner).
	d.useSizes(local.FS{})
	drive = platform.DriveNetwork
	d.u.sizes.DriveType = func(string) platform.DriveType { return drive }
	d.learnDrive()
	d.runBar("Set FOLDERSIZES=on")
	if l.FolderSizes || !strings.Contains(tv.cmdBar.Hint, "not available here") {
		t.Fatalf("network drive: on %v, hint %q", l.FolderSizes, tv.cmdBar.Hint)
	}
	d.closeBar()
}

// TestTabMenuExplicitTab: the tab menu works on the clicked tab, not on
// the current one.
func TestTabMenuExplicitTab(t *testing.T) {
	d := newFileDriver(t, "a")
	ws := d.u.ws
	p0 := ws.Panes[0]
	ws.AddTab(0, p0.Lister().Path, -1, false)
	ws.AddTab(0, p0.Lister().Path, -1, false)
	d.settle()
	t0, t1, t2 := p0.Tabs[0], p0.Tabs[1], p0.Tabs[2]
	if p0.Current != 0 {
		t.Fatalf("current %d", p0.Current)
	}

	d.u.tabMenu(0, 1, image.Pt(50, 50))
	clickMenuItem(d, "Duplicate")
	d.settle()
	if len(p0.Tabs) != 4 || p0.Tabs[0] != t0 || p0.Tabs[1] != t1 || p0.Tabs[3] != t2 {
		t.Fatalf("duplicate of tab 1: %d tabs, t0 %d t1 %d t2 %d", len(p0.Tabs), p0.Index(t0), p0.Index(t1), p0.Index(t2))
	}

	ws.SelectTab(0, 0)
	d.settle()
	d.u.tabMenu(0, 3, image.Pt(50, 50))
	clickMenuItem(d, "Close")
	d.settle()
	if len(p0.Tabs) != 3 || p0.Index(t2) >= 0 || p0.Index(t0) != 0 {
		t.Fatalf("close of tab 3: %d tabs, t0 %d t2 %d", len(p0.Tabs), p0.Index(t0), p0.Index(t2))
	}

	ws.SelectTab(0, 0)
	d.settle()
	var b menuBuilder
	d.u.lockMenu(&b, cmdTarget{p: d.u.tabParts(0, t1)})
	b.acts[b.items[0].Sub.Items[1].ID](layout.Context{}) // Locked
	if t1.Lock != app.LockHard || t0.Lock != app.LockOff {
		t.Fatalf("lock: t1 %v, t0 %v", t1.Lock, t0.Lock)
	}
}

// TestTabMenuDisabled: the last tab cannot be closed or moved away.
func TestTabMenuDisabled(t *testing.T) {
	d := newFileDriver(t, "a")
	ws := d.u.ws
	if !ws.Dual {
		ws.ToggleDual()
	}
	d.settle()
	disabled := func(t int) map[string]bool {
		d.u.tabMenu(0, t, image.Pt(50, 50))
		d.frame()
		out := map[string]bool{}
		for _, it := range d.u.menu.Menu(0).Items {
			out[it.Label] = it.Disabled
		}
		d.u.menu.Close()
		return out
	}
	labels := []string{"Close", "Close others", "Move to other lister"}
	got := disabled(0)
	for _, l := range labels {
		if !got[l] {
			t.Errorf("one tab: %q not greyed out", l)
		}
	}
	ws.AddTab(0, ws.Panes[0].Lister().Path, -1, false)
	d.settle()
	got = disabled(1)
	for _, l := range labels {
		if got[l] {
			t.Errorf("two tabs: %q greyed out", l)
		}
	}
}

// TestTabGroupCommand: TabGroup from the command bar and the groups menu.
func TestTabGroupCommand(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	d := newFileDriver(t, "a")
	ws := d.u.ws
	tv := d.tv()
	name := `x "y" {z}`
	d.u.setGroups([]TabGroup{{Name: name, Panes: []PaneState{d.u.paneState(0)}}})

	d.runBar("TabGroup DELETE=nope")
	if !strings.Contains(tv.cmdBar.Hint, "not available here") {
		t.Fatalf("unknown group: hint %q", tv.cmdBar.Hint)
	}
	d.closeBar()
	if ws.Dual {
		ws.ToggleDual()
		d.settle()
	}
	d.runBar("TabGroup SAVE BOTH")
	if !strings.Contains(tv.cmdBar.Hint, "no other lister") {
		t.Fatalf("SAVE BOTH with one lister: hint %q", tv.cmdBar.Hint)
	}
	d.closeBar()

	d.runBar("TabGroup SAVE")
	d.answer("Save tabs", "new", 0)
	if names := groupNames(t, d.u); !slices.Contains(names, "new") {
		t.Fatalf("saved groups %v", names)
	}

	// The menu items quote the name; " and { survive.
	// item returns the action of the group's item (in submenu sub).
	item := func(sub string) func(layout.Context) {
		var b menuBuilder
		d.u.groupsMenu(&b, cmdTarget{p: d.u.pane(0)})
		items := b.items[0].Sub.Items
		if sub != "" {
			i := slices.IndexFunc(items, func(it widget.MenuItem) bool { return it.Label == sub })
			items = items[i].Sub.Items
		}
		for _, it := range items {
			if it.Label == name {
				return b.acts[it.ID]
			}
		}
		t.Fatalf("no group item in %q", sub)
		return nil
	}
	item("Rename")(layout.Context{})
	d.dialogIs("Rename tab group")
	if !strings.Contains(d.u.dlg.Text, name) {
		t.Fatalf("rename dialog: %q", d.u.dlg.Text)
	}
	d.answer("Rename tab group", "", 1) // Cancel

	ws.AddTab(0, ws.Panes[0].Lister().Path, -1, false)
	d.settle()
	item("")(layout.Context{})
	d.answer("Load tab group", "", 1) // Don't save
	if n := len(ws.Panes[0].Tabs); n != 1 {
		t.Fatalf("load: %d tabs", n)
	}
}

// TestGoHistoryCommands: Go BACK/FORWARD COUNT and the history menu.
func TestGoHistoryCommands(t *testing.T) {
	d := newFileDriver(t, "f")
	l := d.u.lister()
	tv := d.tv()
	root := l.Path
	var dirs []string
	for _, n := range []string{"a", "b", "c"} {
		p := l.Join(n)
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, p)
	}
	at := func(what, p string) {
		t.Helper()
		d.waitFor(what, func() bool { return app.SamePath(l.Path, p) && !l.Loading })
	}
	for _, p := range dirs {
		l.Navigate(p)
		at("navigate", p)
	}

	d.runBar("Go BACK COUNT=2")
	at("BACK COUNT=2", dirs[0])
	d.runBar("Go FORWARD COUNT=2")
	at("FORWARD COUNT=2", dirs[2])
	d.runBar("Go BACK COUNT=5")
	if !strings.Contains(tv.cmdBar.Hint, "not available here") {
		t.Fatalf("COUNT beyond the history: hint %q", tv.cmdBar.Hint)
	}
	d.closeBar()
	d.runBar("Go UP COUNT=2")
	if !strings.Contains(tv.cmdBar.Hint, "COUNT needs") {
		t.Fatalf("COUNT with UP: hint %q", tv.cmdBar.Hint)
	}
	d.closeBar()

	// The second item of the back menu goes two steps: b, then a.
	d.u.historyMenu(d.u.pane(0), false, image.Pt(50, 50))
	d.frame()
	items := d.u.menu.Menu(0).Items
	if len(items) != 3 || !app.SamePath(items[1].Label, dirs[0]) {
		t.Fatalf("back menu %+v (root %s)", items, root)
	}
	clickMenuItem(d, items[1].Label)
	at("history menu", dirs[0])
}

// TestGoThisPCAndBackground: Go THISPC and a new tab behind.
func TestGoThisPCAndBackground(t *testing.T) {
	d := newFileDriver(t, "f")
	l := d.u.lister()
	tv := d.tv()
	root := l.Path
	pane := d.u.ws.Panes[0]

	n, cur := len(pane.Tabs), pane.Current
	d.runBar("Go PATH=" + command.Quote(root) + " NEWTAB BACKGROUND")
	if len(pane.Tabs) != n+1 || pane.Current != cur || d.u.lister() != l {
		t.Fatalf("NEWTAB BACKGROUND: %d tabs, current %d", len(pane.Tabs), pane.Current)
	}
	d.runBar("Go PATH=" + command.Quote(root) + " BACKGROUND")
	if !strings.Contains(tv.cmdBar.Hint, "BACKGROUND needs NEWTAB") {
		t.Fatalf("BACKGROUND without NEWTAB: hint %q", tv.cmdBar.Hint)
	}
	d.closeBar()

	d.runBar("Go THISPC")
	d.waitFor("This PC", func() bool { return l.Path == app.ThisPC && !l.Loading })
}

// TestColumnCommand: Column SHOW/HIDE/TOGGLE/RESET and the header menu.
func TestColumnCommand(t *testing.T) {
	d := newFileDriver(t, "f")
	d.frame()
	tv := d.tv()
	list := tv.list
	has := func(id string) bool { return columnIndex(list.Columns, id) >= 0 }

	d.runBar("Column HIDE=size")
	if has(idSize) {
		t.Fatal("HIDE=size")
	}
	d.runBar("Column SHOW=size")
	if !has(idSize) {
		t.Fatal("SHOW=size")
	}
	d.runBar("Column TOGGLE=ext")
	if !has(idExt) {
		t.Fatal("TOGGLE=ext")
	}
	d.runBar("Column RESET")
	if !slices.Equal(colIDs(list.Columns), colIDs(defaultColumns())) {
		t.Fatalf("RESET: %v", colIDs(list.Columns))
	}
	for _, line := range []string{"Column HIDE=name", "Column TOGGLE=name", "Column SHOW=size"} {
		d.runBar(line)
		if !strings.Contains(tv.cmdBar.Hint, "not available here") {
			t.Fatalf("%s: hint %q", line, tv.cmdBar.Hint)
		}
		d.closeBar()
	}

	// The header menu: Name greyed out, Size hides the column.
	d.clickMods(d.headerPoint(1), 0, true)
	d.frame()
	if it := d.u.menu.Menu(0).Items[0]; it.Label != "Name" || !it.Disabled {
		t.Fatalf("Name item %+v", it)
	}
	d.key(key.NameEscape, 0)
	d.frame()
	d.headerMenu(1, "Size")
	if has(idSize) {
		t.Fatal("header menu Size")
	}
}

// TestFavoritesMenuCommands: the favorites dropdown opens favorites (also
// with { in the path) and adds or removes the folder.
func TestFavoritesMenuCommands(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	d := newFileDriver(t, "f")
	l := d.u.lister()
	fav := l.Join("x{y}")
	if err := os.Mkdir(fav, 0o755); err != nil {
		t.Fatal(err)
	}
	d.u.favorites.Add(fav)
	item := func(label string) widget.MenuItem {
		t.Helper()
		d.u.favoritesMenu(d.u.pane(0), image.Pt(50, 50))
		d.frame()
		for _, it := range d.u.menu.Menu(0).Items {
			if it.Label == label {
				return it
			}
		}
		t.Fatalf("no item %q", label)
		return widget.MenuItem{}
	}
	if it := item("Add this folder"); it.Shortcut != "Ctrl+D" {
		t.Fatalf("Add this folder shows %q", it.Shortcut)
	}
	d.u.menu.Close()
	if it := item("x{y}"); it.Shortcut != fav {
		t.Fatalf("favorite shows %q, want its path", it.Shortcut)
	}
	clickMenuItem(d, "x{y}")
	d.waitFor("favorite", func() bool { return app.SamePath(l.Path, fav) && !l.Loading })

	if it := item("Remove this folder"); it.Shortcut != "Ctrl+D" {
		t.Fatalf("Remove this folder shows %q", it.Shortcut)
	}
	clickMenuItem(d, "Remove this folder")
	d.frame()
	if d.u.favorites.Index(fav) >= 0 {
		t.Fatal("Remove this folder")
	}
}

// TestCrumbMenuCommands: the breadcrumb menus run Go, Clipboard and
// Favorite on their segment.
func TestCrumbMenuCommands(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	d := newFileDriver(t, "f")
	l := d.u.lister()
	root := l.Path
	sub, other := l.Join("s{1}"), l.Join("t")
	for _, p := range []string{sub, other} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	l.Navigate(sub)
	d.waitFor("sub", func() bool { return app.SamePath(l.Path, sub) && !l.Loading })
	pane := d.u.ws.Panes[0]
	pt := image.Pt(50, 50)

	// Open in new tab: behind, the current tab stays.
	n, cur := len(pane.Tabs), pane.Current
	d.u.crumbContextMenu(d.u.pane(0), root, pt)
	clickMenuItem(d, "Open in new tab")
	d.settle()
	if len(pane.Tabs) != n+1 || pane.Current != cur || !app.SamePath(pane.Tabs[cur+1].Path, root) {
		t.Fatalf("new tab: %d tabs, current %d", len(pane.Tabs), pane.Current)
	}

	d.u.crumbContextMenu(d.u.pane(0), sub, pt)
	clickMenuItem(d, "Copy path")
	d.frame()
	if _, data, ok := d.router.WriteClipboard(); !ok || string(data) != sub {
		t.Fatalf("Copy path: %q %v", data, ok)
	}
	d.u.crumbContextMenu(d.u.pane(0), sub, pt)
	clickMenuItem(d, "Add to favorites")
	d.frame()
	if d.u.favorites.Index(sub) < 0 {
		t.Fatal("Add to favorites")
	}

	// The dropdown of the root opens a subfolder.
	d.u.crumbMenu(d.u.pane(0), widget.Dropdown{Path: root}, pt)
	d.waitFor("folders", func() bool {
		m := d.u.menu.Menu(0)
		return m != nil && len(m.Items) > 0 && m.Items[0].Label != "Loading…"
	})
	clickMenuItem(d, "t")
	d.waitFor("dropdown", func() bool { return app.SamePath(l.Path, other) && !l.Loading })

	d.u.crumbContextMenu(d.u.pane(0), app.ThisPC, pt)
	clickMenuItem(d, "Open")
	d.waitFor("This PC", func() bool { return l.Path == app.ThisPC && !l.Loading })
}
