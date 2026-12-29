package ui

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// toolbarsWith returns toolbars.json with "$schema" and one toolbar with
// buttons bs.
func toolbarsWith(t *testing.T, bs ...any) string {
	t.Helper()
	return toolbarsOf(t, map[string]any{"name": "Main", "buttons": bs})
}

// toolbarsOf returns toolbars.json with "$schema" and toolbars tbs.
func toolbarsOf(t *testing.T, tbs ...any) string {
	t.Helper()
	if tbs == nil {
		tbs = []any{}
	}
	data, err := json.Marshal(map[string]any{"$schema": config.SchemaRef(toolbarsFile), "version": 1, "toolbars": tbs})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// toolbarsProblems returns what DuxNav reports when it reads data as
// toolbars.json.
func toolbarsProblems(t *testing.T, data string) []string {
	t.Helper()
	useToolbarsFile(t, data)
	_, _, ps := loadToolbars()
	return ps
}

type obj = map[string]any

// TestToolbarsSchemaValid: the schema of toolbars.json compiles; the
// default toolbar, the example of docs/toolbars.md, split buttons, nested
// menus, every field value and icon kind and a file written by DuxNav are
// valid, and DuxNav reads them without errors.
func TestToolbarsSchemaValid(t *testing.T) {
	sch := compileSchema(t, toolbarsSchema())
	def := toolbarsState{bars: barsOf(defaultToolbars())}
	data, err := json.Marshal(def.doc())
	if err != nil {
		t.Fatal(err)
	}
	files := []string{
		string(data),
		`{
			"$schema": "./schemas/toolbars.schema.json",
			"version": 1,
			"toolbars": [
				{ "name": "Main", "buttons": [
					{ "text": "Copy", "icon": "tabler:copy", "tip": "Copy to the other lister", "command": "Copy" },
					{ "separator": true },
					{ "icon": "C:\\Tools\\app.exe,0", "tip": "App", "command": "Go PATH=C:\\Tools" }
				] }
			]
		}`,
		toolbarsOf(t),
		toolbarsOf(t, obj{"name": "X", "default": "view", "row": "same", "offset": 10}),
		toolbarsWith(t,
			obj{"text": "Split", "command": []string{"Copy", "go up"}, "menu": []any{
				obj{"text": "A", "command": "Move", "tip": "Move it", "icon": "tabler:copy"},
				obj{"separator": true},
				obj{"text": "Sub", "menu": []any{obj{"text": "B", "command": "Undo"}, obj{"text": "Deeper", "menu": []any{obj{"text": "C", "command": "Rename"}}}}},
			}},
			obj{"icon": "shell:C:\\Windows", "menu": []any{obj{"text": "D", "command": "Delete"}}},
			obj{"icon": "%SystemRoot%\\system32\\shell32.dll,3", "command": "Copy", "separator": false},
		),
	}
	for _, p := range []string{"", posTop, posBottom} {
		for _, r := range []string{"", rowNew, rowSame} {
			for _, a := range []string{"", alignLeft, alignRight} {
				files = append(files, toolbarsOf(t, obj{"name": "X", "hidden": true, "position": p, "row": r, "align": a, "buttons": []any{}}))
			}
		}
	}
	var bs []any
	for _, n := range uiicons.NamedIcons() {
		bs = append(bs, obj{"icon": app.IconTabler + n, "command": "Copy"})
	}
	files = append(files, toolbarsWith(t, bs...))
	for _, f := range files {
		if err := validate(t, sch, f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
		if ps := toolbarsProblems(t, f); len(ps) > 0 {
			t.Errorf("%s: DuxNav reports %v", f, ps)
		}
	}
}

// TestToolbarsSchemaRejects: unknown fields, values, commands and icons,
// buttons and menu items that lack or mix fields are errors, as DuxNav
// reports them.
func TestToolbarsSchemaRejects(t *testing.T) {
	sch := compileSchema(t, toolbarsSchema())
	cmd := func(c any) obj { return obj{"text": "T", "command": c} }
	for _, f := range []string{
		`{"$schema": "./schemas/toolbars.schema.json", "version": 1}`,
		`{"version": 1, "toolbars": [], "extra": 1}`,
		toolbarsOf(t, obj{"name": "X", "colour": "red", "buttons": []any{}}),
		toolbarsOf(t, obj{"name": "X", "position": "middle", "buttons": []any{}}),
		toolbarsOf(t, obj{"name": "X", "row": "next", "buttons": []any{}}),
		toolbarsOf(t, obj{"name": "X", "align": "center", "buttons": []any{}}),
		toolbarsOf(t, obj{"name": "X", "default": "nope"}),
		toolbarsOf(t, obj{"name": "X", "default": "view", "buttons": []any{}}),
		toolbarsWith(t, obj{"text": "T", "command": "Copy", "colour": "red"}),
		toolbarsWith(t, obj{"text": "T"}),
		toolbarsWith(t, obj{"tip": "T", "command": "Copy"}),
		toolbarsWith(t, obj{"separator": true, "text": "x"}),
		toolbarsWith(t, cmd("Copyy")),
		toolbarsWith(t, cmd([]string{"Copy", "Nope"})),
		toolbarsWith(t, cmd([]string{})),
		toolbarsWith(t, cmd(1)),
		toolbarsWith(t, obj{"icon": "tabler:nope", "command": "Copy"}),
		toolbarsWith(t, obj{"icon": "foo.exe", "command": "Copy"}),
		toolbarsWith(t, obj{"text": "M", "menu": []any{obj{"command": "Copy"}}}),
		toolbarsWith(t, obj{"text": "M", "menu": []any{obj{"text": "A", "command": "Copy", "menu": []any{cmd("Copy")}}}}),
		toolbarsWith(t, obj{"text": "M", "menu": []any{obj{"text": "A"}}}),
		toolbarsWith(t, obj{"text": "M", "menu": []any{obj{"text": "A", "tip": "x", "menu": []any{cmd("Copy")}}}}),
		toolbarsWith(t, obj{"text": "M", "menu": []any{}}),
		toolbarsWith(t, obj{"text": "M", "menu": []any{obj{"text": "S", "menu": []any{cmd("Nope")}}}}),
		toolbarsWith(t, obj{"text": "M", "menu": []any{obj{"text": "S", "menu": []any{obj{"text": "x", "icon": "tabler:nope", "command": "Copy"}}}}}),
	} {
		if err := validate(t, sch, f); err == nil {
			t.Errorf("%s is valid", f)
		}
		if ps := toolbarsProblems(t, f); len(ps) == 0 {
			t.Errorf("%s: DuxNav reports nothing", f)
		}
	}
}

// TestToolbarsSchemaCovers: every built-in icon and every command is a
// suggestion of the schema.
func TestToolbarsSchemaCovers(t *testing.T) {
	root := toolbarsSchema()
	icon := root.Definitions["icon"]
	if icon == nil || len(icon.AnyOf) == 0 {
		t.Fatal("no icon")
	}
	for _, n := range uiicons.NamedIcons() {
		if !slices.Contains(icon.AnyOf[0].Enum, any(app.IconTabler+n)) {
			t.Errorf("icon %s missing", n)
		}
	}
	c := root.Definitions["command"]
	for _, n := range commands.Names() {
		if !slices.Contains(c.Examples, any(n)) || !slices.Contains(c.Items.Examples, any(n)) {
			t.Errorf("command %s missing", n)
		}
	}
}

// TestToolbarsSchemaRef: a "$schema" in toolbars.json is no unknown field;
// the panel and the rewrite after a delete write it, and reading the
// panel's write back is its own.
func TestToolbarsSchemaRef(t *testing.T) {
	useToolbarsFile(t, `{"$schema": "./schemas/toolbars.schema.json", "version": 1, "toolbars": []}`)
	if _, st, ps := loadToolbars(); len(ps) > 0 || st.rawOther != nil {
		t.Fatalf("read: %v %v", ps, st.rawOther)
	}

	d := toolPanelDriver(t, watchToolbars)
	u := d.u
	u.toolbarsState.bars[0].buttons[0].def.Text = "A"
	u.toolbarsChanged()
	saved := savedToolbars(t, u)
	if string(saved["$schema"]) != `"./schemas/toolbars.schema.json"` {
		t.Fatalf("$schema %s", saved["$schema"])
	}
	if r := readToolbars(); !slices.Contains(u.toolbarsOwn, r.st.key) {
		t.Fatal("not the panel's own write")
	}
	data, err := os.ReadFile(u.toolbarsState.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := validate(t, compileSchema(t, toolbarsSchema()), string(data)); err != nil {
		t.Fatalf("written file: %v", err)
	}

	if err := testtemp.Remove(u.toolbarsState.path); err != nil {
		t.Fatal(err)
	}
	u.reloadToolbars(readToolbars())
	if saved := savedToolbars(t, u); string(saved["$schema"]) != `"./schemas/toolbars.schema.json"` {
		t.Fatalf("written again: $schema %s", saved["$schema"])
	}
}
