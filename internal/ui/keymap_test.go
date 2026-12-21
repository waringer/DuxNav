package ui

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/config"
)

// TestParseKey: modifiers in any order and case, names and aliases, Enter
// as both Enter keys; every default key reads back from its menu text.
func TestParseKey(t *testing.T) {
	ret := []keyCombo{{key.NameReturn, 0}, {key.NameEnter, 0}}
	for _, tc := range []struct {
		s    string
		want []keyCombo
	}{
		{"Ctrl+Shift+P", []keyCombo{{"P", key.ModCtrl | key.ModShift}}},
		{"shift + CTRL + p", []keyCombo{{"P", key.ModCtrl | key.ModShift}}},
		{"Alt+Up", []keyCombo{{key.NameUpArrow, key.ModAlt}}},
		{"F5", []keyCombo{{key.NameF5, 0}}},
		{"pagedown", []keyCombo{{key.NamePageDown, 0}}},
		{"PgDn", []keyCombo{{key.NamePageDown, 0}}},
		{"Ctrl++", []keyCombo{{"+", key.ModCtrl}}},
		{"Ctrl+Plus", []keyCombo{{"+", key.ModCtrl}}},
		{"+", []keyCombo{{"+", 0}}},
		{"Ctrl+,", []keyCombo{{",", key.ModCtrl}}},
		{"Enter", ret},
		{"return", ret},
		{"Cmd+K", []keyCombo{{"K", key.ModCommand}}},
	} {
		got, err := parseKey(tc.s)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%q: %v %v, want %v", tc.s, got, err, tc.want)
		}
	}
	for _, s := range []string{"", "Ctrl+", "Ctrl", "Shift+Alt", "Ctrl+Ctrl+A", "Hyper+A", "Ctrl+Foo", "Ctrl++A", "+A"} {
		if got, err := parseKey(s); err == nil {
			t.Errorf("%q: %v, want an error", s, got)
		}
	}
	for _, bs := range [][]binding{defaultListBindings, defaultTreeBindings} {
		for _, b := range bs {
			cs, err := parseKey(b.label())
			if err != nil || !slices.Contains(cs, keyCombo{b.name, b.mods}) {
				t.Errorf("%s (%q): %v %v", b.label(), b.line, cs, err)
			}
		}
	}
}

func lineOf(bs []binding, name key.Name, mods key.Modifiers) string {
	l, _ := lookupBinding(bs, key.Event{Name: name, Modifiers: mods})
	return l
}

// TestApplyKeymap: entries replace, add and remove keys; new keys come
// first; a bad entry is skipped and reported, the others apply.
func TestApplyKeymap(t *testing.T) {
	str := func(s string) *string { return &s }
	validate := func(line string) error { return commands.Validate(line) }
	bs, errs := applyKeymap(defaultListBindings, map[string]*string{
		"Ctrl+E":       str("Set TREE=toggle"),        // new
		"F8":           nil,                           // removed
		"F5":           str("Go UP"),                  // replaced
		"Ctrl+Shift+C": str("Clipboard COPY"),         // a second key, shown first
		"Ctrl+X":       nil,                           // the menu shows no key
		"Enter":        str("Open NEWTAB"),            // both Enter keys
		"Ctrl+Plus":    str("Select PROMPT DESELECT"), // keeps the optional Shift
		"Ctrl+Q":       str("Foo"),                    // unknown command
		"Ctrl+W":       str("Tab BOGUS"),              // unknown argument: Ctrl+W stays
		"Ctrl+Hyper":   str("Go UP"),                  // bad key
		"Q":            str("Go UP"),                  // types text
		"Shift+Q":      str("Go UP"),                  // types text
		"Esc":          str("Go UP"),                  // fixed in the list
		"ctrl+e":       str("Go BACK"),                // the same key as Ctrl+E
		"F12":          nil,                           // no default: nothing to remove
	}, "list", validate)
	for _, tc := range []struct {
		name key.Name
		mods key.Modifiers
		want string
	}{
		{"E", key.ModCtrl, ""}, // both spellings are skipped
		{key.NameF8, 0, ""},
		{key.NameF5, 0, "Go UP"},
		{"C", key.ModCtrl | key.ModShift, "Clipboard COPY"},
		{"C", key.ModCtrl, "Clipboard COPY"},
		{"X", key.ModCtrl, ""},
		{key.NameReturn, 0, "Open NEWTAB"},
		{key.NameEnter, 0, "Open NEWTAB"},
		{"+", key.ModCtrl | key.ModShift, "Select PROMPT DESELECT"},
		{"Q", key.ModCtrl, ""},
		{"W", key.ModCtrl, "Tab CLOSE"},
		{key.NameEscape, 0, ""},
		{key.NameDownArrow, key.ModShift, "Cursor DOWN EXTEND"}, // untouched
	} {
		if got := lineOf(bs, tc.name, tc.mods); got != tc.want {
			t.Errorf("%v %v: %q, want %q", tc.mods, tc.name, got, tc.want)
		}
	}
	for line, want := range map[string]string{"Clipboard COPY": "Ctrl+Shift+C", "Clipboard CUT": "", "Go REFRESH": ""} {
		if got := shortcutIn(bs, line); got != want {
			t.Errorf("menu text of %q: %q, want %q", line, got, want)
		}
	}
	st := keymapState{errs: map[string]map[string]error{"list": errs}}
	all := strings.Join(st.problems(), "\n")
	for _, want := range []string{
		`list "Ctrl+Q": unknown command "Foo"`, `list "Ctrl+W"`, `list "Ctrl+Hyper"`,
		`list "Q": types text`, `list "Shift+Q": types text`, `list "Esc": fixed in the list`,
		`list "Ctrl+E": the same key as "ctrl+e"`, `list "ctrl+e": the same key as "Ctrl+E"`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("problems lack %q:\n%s", want, all)
		}
	}
	if len(errs) != 8 {
		t.Errorf("%d problems:\n%s", len(errs), all)
	}

	// Esc can be bound in the tree.
	tb, errs := applyKeymap(defaultTreeBindings, map[string]*string{"Esc": str("Set TREE=toggle")}, "tree", validate)
	if len(errs) != 0 || lineOf(tb, key.NameEscape, 0) != "Set TREE=toggle" {
		t.Errorf("tree Esc: %q %v", lineOf(tb, key.NameEscape, 0), errs)
	}
}

// writeKeymap writes keymap.json into a fresh configuration directory.
func writeKeymap(t *testing.T, data string) {
	t.Helper()
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	if err := os.WriteFile(filepath.Join(dir, keymapFile), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestKeymapStart: keymap.json is read at the start; its keys work in the
// list, the tree and the menus.
func TestKeymapStart(t *testing.T) {
	writeKeymap(t, `{
		"version": 1,
		// JSONC
		"list": {
			"Ctrl+E": "Set TREE=toggle",
			"F8": null,
			"Ctrl+Shift+C": "Clipboard COPY",
			"Ctrl+X": null,
			"Ctrl+Shift+R": "Go REFRESH",
		},
		"tree": {"Ctrl+R": "Set TREE=toggle", "Ctrl+E": "Set TREE=toggle", "F8": null},
	}`)
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := newDriver(t)
	d.u.Start(nil, home)
	d.settle()
	if d.u.dlg.IsOpen() {
		t.Fatalf("dialog %q: %s", d.u.dlg.Title, d.u.dlg.Text)
	}
	d.key(key.NameF8, 0)
	d.settle()
	if d.u.tree.show {
		t.Fatal("F8 still shows the tree")
	}
	d.key("E", key.ModShortcut)
	d.settle()
	if !d.u.tree.show {
		t.Fatal("Ctrl+E does not show the tree")
	}
	// The status bar names the list's key of Go REFRESH.
	loadedKeys := d.u.keys
	l0 := d.u.lister()
	l0.WatchFailed = true
	if s := d.u.status(l0).Left; !strings.HasSuffix(s, "not watched (Ctrl+Shift+R to refresh)") {
		t.Errorf("status: %q", s)
	}
	d.u.keys.list = defaultListBindings
	if s := d.u.status(l0).Left; !strings.HasSuffix(s, "not watched (F5 to refresh)") {
		t.Errorf("default status: %q", s)
	}
	d.u.keys.list, _ = applyKeymap(defaultListBindings, map[string]*string{"F5": nil}, "list", commands.Validate)
	if s := d.u.status(l0).Left; !strings.HasSuffix(s, "not watched") {
		t.Errorf("status without a key: %q", s)
	}
	l0.WatchFailed = false
	d.u.keys = loadedKeys

	// The hide button of the tree header names the tree's key.
	if tip := d.u.treeHeaderItems()[2].Tip; tip != "Hide folder tree (Ctrl+E)" {
		t.Errorf("hide button: %q", tip)
	}

	l := d.u.lister()
	d.waitFor("sub listed", func() bool { return l.IndexOf("sub") >= 0 })
	i := l.IndexOf("sub")
	d.click(d.rowPoint(i))
	d.u.entryMenu(d.u.pane(0), i, image.Pt(50, 50), false)
	got := menuShortcuts(d.u.menu.Menu(0).Items, nil)
	if got["Copy"] != "Ctrl+Shift+C" || got["Cut"] != "" || got["Delete"] != "Del" {
		t.Errorf("entry menu: Copy %q, Cut %q, Delete %q", got["Copy"], got["Cut"], got["Delete"])
	}
	d.u.menu.Close()
	d.frame()

	d.key("E", key.ModShortcut|key.ModShift) // Focus TREE
	d.settleFocus()
	if !d.u.tree.focused {
		t.Fatal("the tree has no focus")
	}
	d.key("R", key.ModShortcut)
	d.settle()
	if d.u.tree.show {
		t.Fatal("Ctrl+R in the tree does not hide it")
	}
}

// TestKeymapErrors: a bad entry is reported and skipped, the others apply;
// a file that cannot be parsed leaves the default keys.
func TestKeymapErrors(t *testing.T) {
	writeKeymap(t, `{"version": 1, "list": {"Ctrl+Q": "Foo", "Ctrl+E": "Set TREE=toggle"}, "lists": {}}`)
	d := newDriver(t)
	d.u.Start(nil, t.TempDir())
	d.settle()
	d.dialogIs("Configuration")
	for _, want := range []string{keymapFile, `list "Ctrl+Q": unknown command "Foo"`, `unknown section "lists"`} {
		if !strings.Contains(d.u.dlg.Text, want) {
			t.Errorf("message lacks %q:\n%s", want, d.u.dlg.Text)
		}
	}
	if got := lineOf(d.u.keys.list, "E", key.ModShortcut); got != "Set TREE=toggle" {
		t.Errorf("Ctrl+E: %q", got)
	}

	for _, data := range []string{`{"version": 1, "list": {`, `{"version": 2}`, `{"version": 1, "list": []}`} {
		writeKeymap(t, data)
		d := newDriver(t)
		d.u.Start(nil, t.TempDir())
		d.settle()
		d.dialogIs("Configuration")
		if !strings.Contains(d.u.dlg.Text, keymapFile) {
			t.Errorf("%s: message lacks %s:\n%s", data, keymapFile, d.u.dlg.Text)
		}
		if got := lineOf(d.u.keys.list, key.NameF8, 0); got != "Set TREE=toggle" {
			t.Errorf("%s: F8 runs %q", data, got)
		}
		if tip := d.u.treeHeaderItems()[2].Tip; tip != "Hide folder tree (F8)" {
			t.Errorf("%s: hide button %q", data, tip)
		}
	}
}

// TestKeymapKeysSection: the section "keys" binds the key panel; its fixed
// keys and commands other than Keymap are reported and skipped.
func TestKeymapKeysSection(t *testing.T) {
	writeKeymap(t, `{"version": 1, "keys": {"Down": "Keymap EDIT", "Ctrl+G": "Go UP", "Shift+Down": "Keymap ADD", "Ctrl+E": "Keymap EDIT"}, "lists": {}}`)
	d := newDriver(t)
	d.u.Start(nil, t.TempDir())
	d.settle()
	d.dialogIs("Configuration")
	for _, want := range []string{
		`keys "Down": fixed in the key panel`,
		`keys "Ctrl+G": only Keymap, Toolbars and Settings commands in the key panel`,
		`unknown section "lists" (list, tree, keys, menus, mouse)`,
	} {
		if !strings.Contains(d.u.dlg.Text, want) {
			t.Errorf("message lacks %q:\n%s", want, d.u.dlg.Text)
		}
	}
	ks := d.u.keys.keys
	if lineOf(ks, "E", key.ModShortcut) != "Keymap EDIT" || lineOf(ks, key.NameDownArrow, key.ModShift) != "Keymap ADD" || lineOf(ks, key.NameF2, 0) != "Keymap EDIT" {
		t.Errorf("keys: %v", ks)
	}
	if lineOf(ks, key.NameDownArrow, 0) != "" || lineOf(ks, "G", key.ModShortcut) != "" {
		t.Error("a skipped entry applies")
	}
}
