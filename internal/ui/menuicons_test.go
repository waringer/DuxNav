package ui

import (
	"image"
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// menuIconSkip are the items of the checked menus that have no icon on
// purpose: switches (the check takes the place of the icon).
var menuIconSkip = []string{"Show hidden files", "Show system files", "Folder sizes", "Fill width"}

// menuNameSubs are the submenus whose items are names or choices with a
// check, without icons: views, sort keys, groups, lock modes, presets to rename or
// delete.
var menuNameSubs = []string{"View", "Sort by", "Group by", "Lock", "Rename", "Delete"}

// checkMenuIcons fails for every item of items and their submenus without
// an icon that is no separator, hint, switch or one of names (named
// filters, presets, groups, columns listed in the menu), and for every
// label of want whose item is missing or has another icon. path names the
// menu in the messages.
func checkMenuIcons(t *testing.T, path string, items []widget.MenuItem, names []string, want map[string]string) {
	t.Helper()
	found := map[string]bool{}
	var walk func(path string, items []widget.MenuItem, choices bool)
	walk = func(path string, items []widget.MenuItem, choices bool) {
		for _, it := range items {
			p := path + " > " + it.Label
			if id, ok := want[it.Label]; ok {
				found[it.Label] = true
				if it.Icon != id {
					t.Errorf("%s: icon %q, want %q", p, it.Icon, id)
				}
			}
			skip := it.Separator || it.Disabled || it.Checked || choices ||
				slices.Contains(menuIconSkip, it.Label) || slices.Contains(names, it.Label)
			if !skip && it.Icon == "" && it.Image == nil {
				t.Errorf("%s: no icon", p)
			}
			if it.Sub != nil {
				walk(p, it.Sub.Items, slices.Contains(menuNameSubs, it.Label))
			}
		}
	}
	walk(path, items, false)
	for label := range want {
		if !found[label] {
			t.Errorf("%s: no item %q", path, label)
		}
	}
}

// TestMenuItemIcons: the items of the folder, tab, status bar filter and
// column menus have icons, except switches, hints and names; so has
// "Calculate size" of the entry menu.
func TestMenuItemIcons(t *testing.T) {
	d := filterDriver(t)
	u, l := d.u, d.u.lister()
	u.presets = []viewPreset{{Name: "vp"}}
	u.groups = []TabGroup{{Name: "tg"}}
	var f app.AdvFilter
	if err := f.Set("EXT", "txt"); err != nil {
		t.Fatal(err)
	}
	u.filterPresets = []filterPreset{{name: "fp", f: f}}
	l.SetAdvFilter(f)
	d.frame()
	names := []string{"vp", "tg", "fp"}
	folderWant := map[string]string{
		"View":            uiicons.MenuView,
		"Group by":        uiicons.MenuGroupBy,
		"Sort by":         uiicons.MenuSort,
		"Presets":         uiicons.MenuPresets,
		"Save as preset…": uiicons.MenuSave,
		"Rename":          uiicons.MenuRename,
		"Delete":          uiicons.MenuDelete,
		"Filter":          uiicons.MenuFilter,
		"Edit filter…":    uiicons.MenuFilter,
		"Clear filter":    uiicons.MenuFilterClear,
		"Search…":         uiicons.MenuSearch,
	}
	tabWant := map[string]string{
		"Groups":                  uiicons.MenuTabGroups,
		"Save tabs…":              uiicons.MenuSave,
		"Save tabs (both sides)…": uiicons.MenuSave,
		"Lock":                    uiicons.MenuTabLock,
	}
	for k, v := range folderWant {
		tabWant[k] = v
	}

	// The free area of the folder: its own items, without the own entries
	// of toolbars.json and the shell.
	var b menuBuilder
	u.folderMenu(&b, u.pane(0))
	checkMenuIcons(t, "folder", b.items, names, folderWant)

	u.tabMenu(0, 0, image.Pt(50, 50))
	d.frame()
	checkMenuIcons(t, "tab", u.menu.Menu(0).Items, names, tabWant)
	u.menu.Close()

	u.filterMenu(u.pane(0), image.Pt(50, 50))
	d.frame()
	checkMenuIcons(t, "status filter", u.menu.Menu(0).Items, names, map[string]string{
		"Edit filter…":    uiicons.MenuFilter,
		"Save filter as…": uiicons.MenuSave,
		"Remove EXT=txt":  uiicons.MenuRemove,
		"Clear filter":    uiicons.MenuFilterClear,
	})
	u.menu.Close()

	u.columnMenu(u.pane(0), 0)
	d.frame()
	var cols []string
	for _, c := range columnDefs {
		cols = append(cols, string(c.Label))
	}
	checkMenuIcons(t, "columns", u.menu.Menu(0).Items, cols, map[string]string{"Reset columns": uiicons.MenuReset})
	u.menu.Close()

	// The menu of a selected entry: only the item with a new icon (the
	// rest are the own entries and the shell).
	l.SelectNames(map[string]bool{"sub": true})
	u.entryMenu(u.pane(0), l.IndexOf("sub"), image.Pt(50, 50), false)
	d.frame()
	if !slices.ContainsFunc(u.menu.Menu(0).Items, func(it widget.MenuItem) bool {
		return it.Label == "Calculate size" && it.Icon == uiicons.MenuSize
	}) {
		t.Error("entry menu: no Calculate size with its icon")
	}
	u.menu.Close()
}

// TestTreeMenuIcons: Expand and Collapse of a folder node and "Clear
// recent servers" of Network have icons.
func TestTreeMenuIcons(t *testing.T) {
	d, root := newTreeDriver(t, "a")
	m := d.u.tree.model
	n := treeNodeOf(m, root)
	icon := func(items []widget.MenuItem, label string) string {
		for _, it := range items {
			if it.Label == label {
				return it.Icon
			}
		}
		return "no item"
	}
	want := map[bool][2]string{false: {"Expand", uiicons.MenuExpand}, true: {"Collapse", uiicons.MenuCollapse}}
	for range 2 {
		w := want[n.Expanded]
		if got := icon(treeMenuItems(d, n), w[0]); got != w[1] {
			t.Errorf("tree %s: icon %q, want %q", w[0], got, w[1])
		}
		d.u.menu.Close()
		m.Toggle(n)
		d.frame()
	}

	m.SetRecentServers([]string{`\\f2d-a`})
	d.frame()
	items := treeMenuItems(d, m.Group(app.GroupNetwork))
	checkMenuIcons(t, "Network", items, nil, map[string]string{"Clear recent servers": uiicons.MenuRemove})
	d.u.menu.Close()
}
