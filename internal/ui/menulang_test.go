package ui

import (
	"image"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// useLanguage makes tag the language of the interface until t ends.
func useLanguage(t *testing.T, tag string) {
	t.Helper()
	resetLanguage(t)
	fakeSystemTexts(t)
	c, _, err := i18n.Load(tag, nil)
	if err != nil {
		t.Fatal(err)
	}
	i18n.Use(c)
}

// isPseudo reports whether s is a text of the pseudo language.
func isPseudo(s string) bool { return strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") }

// checkPseudo reports texts and keys of items and their submenus that are
// not translated, except names, the texts of the user. It returns how many
// items it looked at.
func checkPseudo(t *testing.T, what string, items []widget.MenuItem, names ...string) int {
	t.Helper()
	seen := 0
	for _, it := range items {
		if it.Separator || slices.Contains(names, it.Label) {
			continue
		}
		seen++
		if !isPseudo(it.Label) {
			t.Errorf("%s: %q is not translated", what, it.Label)
		}
		if it.Shortcut != "" {
			for k := range strings.SplitSeq(it.Shortcut, "+") {
				if f := strings.TrimPrefix(k, "F"); !isPseudo(k) && utf8.RuneCountInString(k) != 1 && strings.Trim(f, "0123456789") != "" {
					t.Errorf("%s: key %q of %q is not translated", what, it.Shortcut, it.Label)
				}
			}
		}
		if it.Sub != nil {
			seen += checkPseudo(t, what+" "+it.Label, it.Sub.Items, names...)
		}
	}
	return seen
}

// TestListMenusTranslated: the menus of the list header, of a group, of the
// path bar and its dropdown have no English text left.
func TestListMenusTranslated(t *testing.T) {
	d, root := newDirDriver(t, "dir", "empty")
	u := d.u
	u.ws.Dual = true
	l := u.lister()
	testClip(t).WriteFiles([]string{root}, false) // "Paste into folder" shows
	useLanguage(t, i18n.PseudoTag)
	check := func(what string, least int, names ...string) {
		t.Helper()
		if n := checkPseudo(t, what, u.menu.Menu(0).Items, names...); n < least {
			t.Errorf("%s: only %d items", what, n)
		}
		u.menu.Close()
	}
	u.columnMenu(u.pane(0), 0)
	check("columns", 12)
	u.columnMenu(u.pane(0), 1)
	check("columns", 12)

	d.runLine("Set GROUP=type")
	d.waitFor("groups", func() bool { return len(l.Groups()) > 0 })
	label := l.Groups()[0].Label
	for range 2 { // open, then collapsed
		u.groupClicked(u.pane(0), label, true)
		check("group", 8)
		u.groupClicked(u.pane(0), label, false)
	}

	pt := image.Pt(50, 50)
	for range 2 { // no favorite, then one
		u.crumbContextMenu(u.pane(0), root, pt)
		check("segment", 7)
		u.favorites.Items = append(u.favorites.Items, app.Favorite{Name: "Mine", Path: root})
	}

	drop := func(path string) []string {
		u.crumbMenu(u.pane(0), widget.Dropdown{Path: path}, pt)
		m := u.menu.Menu(0)
		if len(m.Items) != 1 || !isPseudo(m.Items[0].Label) {
			t.Errorf("dropdown at first %q", itemLabels(m.Items))
		}
		loading := m.Items[0].Label
		d.waitFor("the folders", func() bool { return len(m.Items) > 0 && m.Items[0].Label != loading })
		u.menu.Close()
		return itemLabels(m.Items)
	}
	if got := drop(filepath.Join(root, "empty")); len(got) != 1 || !isPseudo(got[0]) {
		t.Errorf("empty dropdown %q", got)
	}
	if got := drop(root); !slices.Equal(got, []string{"dir", "empty"}) {
		t.Errorf("dropdown %q", got)
	}
	var m widget.Menu
	u.crumbMenu(u.pane(0), widget.Dropdown{Path: root}, pt)
	u.fillCrumbMenu(&m, u.pane(0), widget.Dropdown{Path: root}, make([]app.Folder, maxCrumbItems+7), nil, nil)
	if it := m.Items[len(m.Items)-1]; !isPseudo(it.Label) || !strings.Contains(it.Label, "7") {
		t.Errorf("the rest: %q", it.Label)
	}

	useLanguage(t, "de")
	u.fillCrumbMenu(&m, u.pane(0), widget.Dropdown{Path: root}, nil, nil, filepath.ErrBadPattern)
	if m.Items[0].Label != filepath.ErrBadPattern.Error() {
		t.Errorf("unknown error %q", m.Items[0].Label)
	}
	u.fillCrumbMenu(&m, u.pane(0), widget.Dropdown{Path: root}, nil, nil, notFull("x"))
	if !strings.HasSuffix(m.Items[0].Label, "ist kein vollständiger Pfad") {
		t.Errorf("error %q", m.Items[0].Label)
	}
	u.menu.Close()
}

// TestTreeMenusTranslated: the menus of the tree have no English text left.
func TestTreeMenusTranslated(t *testing.T) {
	d, root := newTreeDriver(t, "a")
	u := d.u
	m := u.tree.model
	u.ws.Dual = true
	testClip(t).WriteFiles([]string{root}, false)
	expandTreeRoot(d, root, "a")
	m.SetRecentServers([]string{`\\f2d-a`})
	useLanguage(t, i18n.PseudoTag)
	check := func(what string, n *app.Node, least int) {
		t.Helper()
		items := treeMenuItems(d, n)
		if s := checkPseudo(t, what, items); s < least {
			t.Errorf("%s: only %d items", what, s)
		}
		u.menu.Close()
	}
	check("free area", nil, 3)
	check("root", treeNodeOf(m, root), 10) // expanded
	a := treeNodeOf(m, filepath.Join(root, "a"))
	check("folder", a, 13)
	check("network", m.Group(app.GroupNetwork), 5)
	check("server", serverNode(m, `\\f2d-a`), 6)
	d.key("E", key.ModShortcut|key.ModShift)
	d.settleFocus()
	d.key("D", key.ModShortcut) // makes the cursor node a favorite
	i := slices.IndexFunc(m.Group(app.GroupFavorites).Children, func(n *app.Node) bool { return n.Kind == app.NodeFavorite })
	if i < 0 {
		t.Fatal("no favorite")
	}
	check("favorite", m.Group(app.GroupFavorites).Children[i], 13)
	check("folder that is a favorite", treeNodeOf(m, root), 10)
}

// TestToolbarMenuTranslated: the menu of a toolbar has no English text left;
// the names of the toolbars stay.
func TestToolbarMenuTranslated(t *testing.T) {
	d := toolPanelDriver(t, `{"version": 1, "toolbars": [
		{"name": "Top", "buttons": [{"text": "One", "command": "CreateFolder NAME=one"}]},
		{"buttons": [{"text": "Two", "command": "CreateFolder NAME=two"}]}]}`)
	at := d.barPoint(1, "Two", 0.5)
	useLanguage(t, i18n.PseudoTag)
	d.press(at, pointer.ButtonSecondary)
	items := d.u.menu.Menu(0).Items
	if n := checkPseudo(t, "toolbar", items, "Top"); n < 12 {
		t.Errorf("only %d items", n)
	}
	if got := itemLabels(items); !slices.Contains(got, "Top") {
		t.Errorf("the name of the user is gone: %q", got)
	}
}

// TestKeysShown: in English menus name keys as keymap.json does; in German
// each has a name of its own, and keymap.json keeps the English one.
func TestKeysShown(t *testing.T) {
	var all []binding
	k := defaultKeymap()
	for _, bs := range [][]binding{k.list, k.tree, k.keys, k.menus} {
		all = append(all, bs...)
	}
	for n := range shownKeys {
		all = append(all, binding{name: n, mods: key.ModCtrl | key.ModAlt | key.ModShift | key.ModCommand})
	}
	english := map[string]string{}
	for _, b := range all {
		if b.shown() != b.label() {
			t.Errorf("shown %q, written %q", b.shown(), b.label())
		}
		english[b.label()] = ""
	}
	for n := range keyLabels {
		if _, ok := shownKeys[n]; !ok {
			t.Errorf("key %q has no name to show", n)
		}
	}
	useLanguage(t, "de")
	german := map[string]string{}
	for _, b := range all {
		l, s := b.label(), b.shown()
		if _, ok := english[l]; !ok {
			t.Errorf("keymap.json would get %q", l)
		}
		if other, ok := german[s]; ok && other != l {
			t.Errorf("%q and %q are both %q", other, l, s)
		}
		german[s] = l
	}
	for l, want := range map[string]string{
		"Ctrl+Shift+V": "Strg+Umschalt+V", "Shift+Del": "Umschalt+Entf", "Alt+Up": "Alt+Oben", "F5": "F5",
		"Backspace": "Rück", "Enter": "Eingabe", "Ctrl+Space": "Strg+Leertaste",
	} {
		if german[want] != l {
			t.Errorf("%q is %q, want %q", want, german[want], l)
		}
	}
}

// TestKeyPanelGerman: with German menus the page "Keyboard" writes the
// English names, shows the German ones, and the menus show the new key in German.
func TestKeyPanelGerman(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	useLanguage(t, "de")
	d.openPanel()
	d.cursorTo("Liste", "F8", keySrcDefault)
	d.key(key.NameReturn, 0)
	d.key(key.NameDeleteForward, key.ModCtrl|key.ModShift)
	if saved := savedSection(t, d.u, "list"); saved["Ctrl+Shift+Del"] == nil {
		t.Errorf("saved %v", saved)
	}
	if got := shortcutIn(d.u.keys.list, "Set TREE=toggle"); got != "Strg+Umschalt+Entf" {
		t.Errorf("menus show %q", got)
	}
	d.cursorTo("Liste", "Strg+Umschalt+Entf", keySrcFile)
}

// TestNavTipsGerman: the tooltips of the navigation buttons, with and
// without a click bound to their menus.
func TestNavTipsGerman(t *testing.T) {
	d, _ := newDirDriver(t, "dir")
	useLanguage(t, "de")
	nav := &d.u.panes[0].nav
	check := func(want ...string) {
		t.Helper()
		d.frame()
		for i, w := range want {
			if got := nav.Tip(widget.NavAction(i)); got != w {
				t.Errorf("tip %d: %q, want %q", i, got, w)
			}
		}
	}
	check("Zurück (Rechtsklick: Verlauf)", "Vorwärts (Rechtsklick: Verlauf)", "Übergeordneter Ordner", "Aktualisieren",
		"Favoriten (Rechtsklick: diesen Ordner hinzufügen)")
	d.u.favorites.Items = append(d.u.favorites.Items, app.Favorite{Name: "Mine", Path: d.u.lister().Path})
	setMouse(t, d.u, map[string]*string{
		"Back RightClick": nil, "Forward RightClick": nil,
		"Favorites RightClick": nil, "Ctrl+Favorites MiddleClick": ptr("Favorite TOGGLE"),
	})
	check("Zurück", "Vorwärts", "Übergeordneter Ordner", "Aktualisieren", "Favoriten (Strg+Mittelklick: diesen Ordner entfernen)")
	setMouse(t, d.u, map[string]*string{"Favorites RightClick": nil})
	if got := nav.Tip(widget.NavFavorite); got == "" {
		t.Error("no tip")
	}
	d.frame()
	if got := nav.Tip(widget.NavFavorite); got != "Favoriten" {
		t.Errorf("tip without a click: %q", got)
	}
}
