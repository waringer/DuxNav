package ui

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/testtemp"
)

// keymapWith returns keymap.json with "$schema" and section sec as v.
func keymapWith(t *testing.T, sec string, v any) string {
	t.Helper()
	data, err := json.Marshal(map[string]any{"$schema": config.SchemaRef(keymapFile), "version": 1, sec: v})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// keymapProblems returns what DuxNav reports when it reads data as
// keymap.json.
func keymapProblems(t *testing.T, data string) []error {
	t.Helper()
	writeKeymap(t, data)
	_, _, ps := loadKeymap()
	return ps
}

// TestKeymapSchemaValid: the schema of keymap.json compiles; the example
// of docs/keymap.md, every default key and click, other spellings and a file
// written by DuxNav are valid, and DuxNav reads them without errors.
func TestKeymapSchemaValid(t *testing.T) {
	sch := compileSchema(t, keymapSchema())
	example := `{
		"$schema": "./schemas/keymap.schema.json",
		"version": 1,
		"list": {"Ctrl+E": "Set TREE=toggle", "F8": null, "F5": "Go UP", "Ctrl+Shift+N": "CreateFolder NAME={prompt:Name}"},
		"tree": {"Ctrl+R": "Tree REFRESH"},
		"keys": {"F2": null, "Ctrl+E": "Keymap EDIT"},
		"menus": {"Ctrl+D": "Toolbars DUPLICATE", "F2": null},
		"mouse": {
			"ListEntry": {"Ctrl+MiddleClick": "Open NEWTAB BACKGROUND"},
			"Favorites": {"MiddleClick": "Favorite TOGGLE"},
			"Tab": {"MiddleClick": null}
		}
	}`
	files := []string{
		example,
		keymapWith(t, "list", map[string]any{"ctrl + shift + p": "go up", "Ctrl++": "Go UP", "Alt + -": "Go UP", "alt+F10": nil, "Cmd+Shift+Space": "Go BACK", "Ctrl+Alt+Del": "Go REFRESH"}),
	}
	for sec, bs := range map[string][]binding{"list": defaultListBindings, "tree": defaultTreeBindings, "keys": defaultKeysBindings, "menus": defaultMenusBindings} {
		for _, b := range bs {
			files = append(files, keymapWith(t, sec, map[string]any{b.label(): b.line}))
		}
	}
	for _, tg := range mouseTargets {
		for _, c := range tg.gestures {
			clicks := map[string]any{c: "Go UP", "Ctrl+Shift+" + c: nil, "alt+" + strings.ToLower(c): "Go UP"}
			if c == "MiddleClick" {
				clicks["Ctrl + middle click"] = "Go UP"
			}
			files = append(files, keymapWith(t, "mouse", map[string]any{tg.name: clicks}))
		}
	}
	for _, b := range defaultMouseBindings {
		tg, c := splitGesture(b.name)
		files = append(files, keymapWith(t, "mouse", map[string]any{tg: map[string]any{binding{mods: b.mods}.label() + c: b.line}}))
	}
	line := func(s string) *string { return &s }
	st := keymapState{entries: map[string]map[string]*string{
		"list":  {"Ctrl+J": line("Go UP"), "F8": nil},
		"mouse": {"Ctrl+ListEntry MiddleClick": line("Open NEWTAB")},
	}}
	data, err := json.Marshal(st.doc())
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, string(data))
	for _, f := range files {
		if err := validate(t, sch, f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
		if ps := keymapProblems(t, f); len(ps) > 0 {
			t.Errorf("%s: DuxNav reports %v", f, ps)
		}
	}
}

// TestKeymapSchemaRejects: unknown keys, commands, sections, targets and
// clicks that cannot be bound are errors, as DuxNav reports them.
func TestKeymapSchemaRejects(t *testing.T) {
	sch := compileSchema(t, keymapSchema())
	for _, f := range []string{
		keymapWith(t, "list", map[string]any{"Ctlr+P": "Go UP"}),
		keymapWith(t, "list", map[string]any{"Ctrl+Pgup2": "Go UP"}),
		keymapWith(t, "list", map[string]any{"Ctrl+": "Go UP"}),
		keymapWith(t, "list", map[string]any{"Ctrl+J": "Goo UP"}),
		keymapWith(t, "list", map[string]any{"Ctrl+J": "GoUP"}),
		keymapWith(t, "list", map[string]any{"Ctrl+J": 1}),
		keymapWith(t, "list", map[string]any{"ListEntry MiddleClick": "Open"}),
		keymapWith(t, "tree", map[string]any{"Ctrl+J": "Nope"}),
		keymapWith(t, "keys", map[string]any{"Ctrl+E": "Go UP"}),
		keymapWith(t, "menus", map[string]any{"Ctrl+E": "Go UP"}),
		keymapWith(t, "lists", map[string]any{}),
		keymapWith(t, "mouse", map[string]any{"Row": map[string]any{"MiddleClick": "Open"}}),
		keymapWith(t, "mouse", map[string]any{"ListEntry": map[string]any{"Click": "Open"}}),
		keymapWith(t, "mouse", map[string]any{"Lister": map[string]any{"MiddleClick": "Go UP"}}),
		keymapWith(t, "mouse", map[string]any{"Tab": map[string]any{"Ctrl+Wheel": "Go UP"}}),
		keymapWith(t, "mouse", map[string]any{"Tab": map[string]any{"MiddleClick": "Nope"}}),
	} {
		if err := validate(t, sch, f); err == nil {
			t.Errorf("%s is valid", f)
		}
		if ps := keymapProblems(t, f); len(ps) == 0 {
			t.Errorf("%s: DuxNav reports nothing", f)
		}
	}
}

// TestKeymapSchemaCovers: every target and every command is in the
// schema; the section keys offers only the panel commands.
func TestKeymapSchemaCovers(t *testing.T) {
	root := keymapSchema()
	mouse := root.Properties["mouse"]
	for _, tg := range mouseTargets {
		if p := mouse.Properties[tg.name]; p == nil || !strings.Contains(p.Description, english(tg.label)) {
			t.Errorf("target %s: %+v", tg.name, p)
		}
	}
	list, _ := root.Properties["list"].AdditionalProperties.(*config.Schema)
	keys, _ := root.Properties["keys"].AdditionalProperties.(*config.Schema)
	if list == nil || keys == nil {
		t.Fatal("no values")
	}
	for _, n := range commands.Names() {
		if !slices.Contains(list.Examples, any(n)) {
			t.Errorf("command %s missing", n)
		}
		if slices.Contains(keys.Examples, any(n)) != panelCommand(n) {
			t.Errorf("command %s in keys: %v", n, !panelCommand(n))
		}
	}
	if p := root.Properties["list"].Properties["F5"]; p == nil || p.Description != "Default: Go REFRESH" {
		t.Errorf("default F5: %+v", p)
	}
	if p := root.Properties["keys"].Properties["Enter"]; p == nil || p.Description != "Default: Keymap CHANGE" {
		t.Errorf("default Enter: %+v", p)
	}
}

// TestKeymapSchemaRef: a "$schema" in keymap.json is no section; the
// panel and the rewrite after a delete write it, and reading the panel's
// write back is its own.
func TestKeymapSchemaRef(t *testing.T) {
	writeKeymap(t, `{"$schema": "./schemas/keymap.schema.json", "version": 1}`)
	if _, st, ps := loadKeymap(); len(ps) > 0 || st.raw["$schema"] != nil {
		t.Fatalf("read: %v %v", ps, st.raw)
	}

	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	line := func(s string) *string { return &s }
	u.editKeys("list", "", func() { u.entriesOf("list")["Ctrl+J"] = line("Go UP") })
	saved := savedKeymap(t, u)
	if string(saved["$schema"]) != `"./schemas/keymap.schema.json"` {
		t.Fatalf("$schema %s", saved["$schema"])
	}
	if r := readKeymap(); !slices.Contains(u.keymapOwn, r.st.key) {
		t.Fatal("not the panel's own write")
	}
	data, err := os.ReadFile(u.keymapState.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := validate(t, compileSchema(t, keymapSchema()), string(data)); err != nil {
		t.Fatalf("written file: %v", err)
	}

	if err := testtemp.Remove(u.keymapState.path); err != nil {
		t.Fatal(err)
	}
	u.reloadKeymap(readKeymap())
	if saved := savedKeymap(t, u); string(saved["$schema"]) != `"./schemas/keymap.schema.json"` {
		t.Fatalf("written again: $schema %s", saved["$schema"])
	}
}
