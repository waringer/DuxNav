package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/config"
)

// presetsDriver starts a window with presets.json data ("" none), read at
// the start as by DuxNav.
func presetsDriver(t *testing.T, data string) *uiDriver {
	t.Helper()
	presetDir(t, data)
	d := newDriver(t)
	d.u.Start(nil, t.TempDir())
	d.u.setTreeShown(false)
	d.settle()
	return d
}

// reloadPresetsFile writes presets.json ("" deletes it) from outside of
// the window and gives it the result as the watcher would.
func reloadPresetsFile(t *testing.T, u *Window, data string) {
	t.Helper()
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, presetsFile)
	if data == "" {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	} else if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	u.reloadPresets(readPresetsFile())
}

// presetNames returns the names of the presets in u.
func presetNames(u *Window) []string {
	var ns []string
	for _, p := range u.presets {
		ns = append(ns, p.Name)
	}
	return ns
}

const presetsTwo = `{"version": 1, "presets": [{"name": "A", "view": "list"}, {"name": "B", "sort": [{"by": "size"}]}]}`

// TestReloadPresets: a presets.json changed outside takes effect at once;
// a file this window wrote changes nothing; a deleted file leaves no
// presets and is not written again.
func TestReloadPresets(t *testing.T) {
	d := presetsDriver(t, presetsTwo)
	u := d.u
	if got := presetNames(u); !slices.Equal(got, []string{"A", "B"}) {
		t.Fatalf("start %v", got)
	}
	reloadPresetsFile(t, u, `{"version": 1, "presets": [{"name": "C", "view": "large"}]}`)
	if got := presetNames(u); !slices.Equal(got, []string{"C"}) || u.presetsErr != nil {
		t.Fatalf("changed %v %v", got, u.presetsErr)
	}

	// Own write: read back, u.presets stays the very same slice.
	u.setPresets(append(slices.Clone(u.presets), viewPreset{Name: "D", View: "list"}))
	u.presetsSaver.wait()
	own := &u.presets[0]
	u.reloadPresets(readPresetsFile())
	if &u.presets[0] != own {
		t.Fatal("own write applied as a change from outside")
	}
	data, err := os.ReadFile(presetsPath(t))
	if err != nil || !strings.Contains(string(data), `"$schema": "`+config.SchemaRef(presetsFile)+`"`) {
		t.Fatalf("written without $schema: %v\n%s", err, data)
	}

	reloadPresetsFile(t, u, "")
	if len(u.presets) != 0 || u.presetsErr != nil {
		t.Fatalf("gone: %v %v", presetNames(u), u.presetsErr)
	}
	d.settle()
	if _, err := os.Stat(presetsPath(t)); err == nil {
		t.Fatal("presets.json written again")
	}
}

// TestReloadPresetsBroken: a file that cannot be read keeps the presets to
// apply, but nothing can be changed, with a dialog once; readable again,
// the dialog goes. An error reported at the start is not reported again.
func TestReloadPresetsBroken(t *testing.T) {
	d := presetsDriver(t, presetsTwo)
	u := d.u
	x := cmdTarget{p: u.tabParts(0, u.ws.Panes[0].Lister())}
	reloadPresetsFile(t, u, `{"version": 1, "presets": [{"name": "A", "veiw": "list"}]}`)
	if u.presetsErr == nil || !slices.Equal(presetNames(u), []string{"A", "B"}) {
		t.Fatalf("err %v, presets %v", u.presetsErr, presetNames(u))
	}
	if !u.dlg.IsOpen() || u.dlg.Title != "Presets" || !strings.Contains(u.dlg.Text, `unknown field "veiw"`) {
		t.Fatalf("dialog %v %q", u.dlg.IsOpen(), u.dlg.Text)
	}
	if u.commandDisabled(x, "Preset APPLY=B") {
		t.Fatal("applying is grey")
	}
	for _, line := range []string{"Preset SAVE", "Preset RENAME=A", "Preset DELETE=A"} {
		if !u.commandDisabled(x, line) {
			t.Fatalf("%s is not grey", line)
		}
	}
	reloadPresetsFile(t, u, `{"version": 1, "presets": [], "preset": []}`)
	if len(u.dlgQueue) != 0 || !strings.Contains(u.presetsErr.Error(), `unknown field "preset"`) {
		t.Fatalf("second error: %d queued, %v", len(u.dlgQueue), u.presetsErr)
	}
	reloadPresetsFile(t, u, `{"version": 1, "presets": [{"name": "E", "view": "list"}]}`)
	if u.presetsErr != nil || !slices.Equal(presetNames(u), []string{"E"}) || u.dlg.IsOpen() {
		t.Fatalf("readable: %v %v, dialog %v", u.presetsErr, presetNames(u), u.dlg.IsOpen())
	}
	if u.commandDisabled(x, "Preset SAVE") {
		t.Fatal("saving still grey")
	}

	d = presetsDriver(t, `{"version": 1, "presets": [{"name": "A", "view": "giant"}]}`)
	u = d.u
	if u.dlg.Title != "Configuration" || u.presetsErr == nil || len(u.presets) != 0 {
		t.Fatalf("start: dialog %q, %v, %v", u.dlg.Title, u.presetsErr, presetNames(u))
	}
	reloadPresetsFile(t, u, `{"version": 1, "presets": [{"name": "A", "view": "huger"}]}`)
	if len(u.dlgQueue) != 0 {
		t.Fatalf("reported again: %d queued", len(u.dlgQueue))
	}
}

// TestWatchConfigPresets: the watcher brings changes of presets.json to
// the window.
func TestWatchConfigPresets(t *testing.T) {
	d := presetsDriver(t, presetsTwo)
	u := d.u
	t.Cleanup(u.watchConfig())
	time.Sleep(100 * time.Millisecond) // the watcher is up
	if err := os.WriteFile(presetsPath(t), []byte(strings.Replace(presetsTwo, `"B"`, `"Far"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !slices.Contains(presetNames(u), "Far") {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %v", presetNames(u))
		}
		select {
		case <-d.dirty:
		case <-time.After(50 * time.Millisecond):
		}
		d.frame()
	}
}

// presetsExample is the example of docs/presets.md.
const presetsExample = `{
  "$schema": "./schemas/presets.schema.json",
  "version": 1,
  "presets": [
    { "name": "Photos", "view": "large",
      "columns": [{"id": "name", "width": 320}, {"id": "modified"}], "fill": "modified",
      "sort": [{"by": "modified", "desc": true}, {"by": "name"}], "group": "none" },
    { "name": "By size", "sort": [{"by": "size", "desc": true}] },
    { "name": "Bin by origin", "location": "recycleBin",
      "columns": [{"id": "name"}, {"id": "origin", "width": 300}, {"id": "deleted"}],
      "sort": [{"by": "origin"}, {"by": "deleted", "desc": true}], "group": "deleted" }
  ]
}`

// presetsWith returns presets.json with "$schema" and the presets ps.
func presetsWith(t *testing.T, ps ...any) string {
	t.Helper()
	if ps == nil {
		ps = []any{}
	}
	data, err := json.Marshal(map[string]any{"$schema": config.SchemaRef(presetsFile), "version": 1, "presets": ps})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// presetsProblem returns why DuxNav cannot use data as presets.json.
func presetsProblem(t *testing.T, data string) error {
	t.Helper()
	presetDir(t, data)
	return readPresetsFile().err
}

// TestPresetsSchemaValid: the schema of presets.json compiles; the example
// of docs/presets.md and a file DuxNav writes are valid, and DuxNav reads them.
func TestPresetsSchemaValid(t *testing.T) {
	sch := compileSchema(t, presetsSchema())
	d := presetsDriver(t, "")
	d.u.setPresets([]viewPreset{
		{Name: "All", View: "medium", Columns: []presetColumn{{ID: idName, Width: 250.5}, {ID: idExt}}, Sort: []presetSort{{By: "ext"}, {By: "size", Desc: true}, {By: "name"}}},
		{Name: "Sort", Sort: []presetSort{{By: "created"}}},
		{Name: "Bin", Location: "recycleBin", Columns: []presetColumn{{ID: idName}, {ID: idDeleted}, {ID: idOrigin}}, Sort: []presetSort{{By: "origin"}}},
		{Name: "Found", Location: "search", Columns: []presetColumn{{ID: idFolder}}, Sort: []presetSort{{By: "folder"}}},
		{Name: "Drives", Location: "thisPC", Columns: []presetColumn{{ID: idFree}, {ID: idFS}}, Fill: idFree, Sort: []presetSort{{By: "free", Desc: true}}},
		{Name: "No fill", Columns: []presetColumn{{ID: idSize}}, Fill: presetNoFill},
		{Name: "Name fills", Columns: []presetColumn{{ID: idSize}}, Fill: idName},
		{Name: "Links", Location: "folders", Columns: []presetColumn{{ID: idLinks}}},
		{Name: "Huge", View: "huge"},
		{Name: "XL", View: "xlarge"},
		{Name: "Power", View: "power"},
		{Name: "Group", Group: "modified"},
		{Name: "No group", Group: groupNone},
		{Name: "Drives by fs", Location: "thisPC", Group: "fs"},
	})
	written := func() string {
		t.Helper()
		d.u.presetsSaver.wait()
		data, err := os.ReadFile(presetsPath(t))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	full := written()
	d.u.setPresets(nil) // the last one deleted
	none := written()
	for _, f := range []string{presetsExample, full, none, presetsWith(t)} {
		if err := validate(t, sch, f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
		if err := presetsProblem(t, f); err != nil {
			t.Errorf("%s: DuxNav reports %v", f, err)
		}
	}
}

// TestPresetsSchemaRejects: what DuxNav refuses and the schema can tell,
// the schema rejects.
func TestPresetsSchemaRejects(t *testing.T) {
	sch := compileSchema(t, presetsSchema())
	four := []any{obj{"by": "name"}, obj{"by": "size"}, obj{"by": "type"}, obj{"by": "ext"}}
	for _, f := range []string{
		`{"version": 1, "presets": [], "preset": []}`,
		presetsWith(t, obj{"name": "x", "view": "giant"}),
		presetsWith(t, obj{"name": "x", "veiw": "list"}),
		presetsWith(t, obj{"name": "x"}),
		presetsWith(t, obj{"view": "list"}),
		presetsWith(t, obj{"name": " ", "view": "list"}),
		presetsWith(t, obj{"name": "x", "columns": []any{obj{"id": "nope"}}}),
		presetsWith(t, obj{"name": "x", "columns": []any{obj{"id": "size", "width": -1}}}),
		presetsWith(t, obj{"name": "x", "columns": []any{obj{"id": "size", "widht": 3}}}),
		presetsWith(t, obj{"name": "x", "sort": []any{obj{"by": "colour"}}}),
		presetsWith(t, obj{"name": "x", "sort": four}),
		presetsWith(t, obj{"name": "x", "location": "desktop", "view": "list"}),
		presetsWith(t, obj{"name": "x", "columns": []any{obj{"id": "origin"}}}),
		presetsWith(t, obj{"name": "x", "location": "folders", "sort": []any{obj{"by": "deleted"}}}),
		presetsWith(t, obj{"name": "x", "location": "recycleBin", "columns": []any{obj{"id": "links"}}}),
		presetsWith(t, obj{"name": "x", "location": "thisPC", "columns": []any{obj{"id": "modified"}}}),
		presetsWith(t, obj{"name": "x", "location": "search", "sort": []any{obj{"by": "free"}}}),
		presetsWith(t, obj{"name": "x", "columns": []any{obj{"id": "size"}}, "fill": "nope"}),
		presetsWith(t, obj{"name": "x", "columns": []any{obj{"id": "size"}}, "fill": "free"}),
		presetsWith(t, obj{"name": "x", "view": "list", "fill": "none"}),
		presetsWith(t, obj{"name": "x", "group": "colour"}),
		presetsWith(t, obj{"name": "x", "group": "folder"}),
		presetsWith(t, obj{"name": "x", "location": "thisPC", "group": "size"}),
	} {
		if err := validate(t, sch, f); err == nil {
			t.Errorf("%s is valid", f)
		}
		if err := presetsProblem(t, f); err == nil {
			t.Errorf("%s: DuxNav reports nothing", f)
		}
	}
}

// TestPresetsSchemaCovers: the schema offers every view, column and sort,
// and is written.
func TestPresetsSchemaCovers(t *testing.T) {
	p := presetsSchema().Definitions["preset"].Properties
	enum := func(s *config.Schema) []string {
		var out []string
		for _, v := range s.Enum {
			out = append(out, v.(string))
		}
		return out
	}
	if got := enum(p["view"]); !slices.Equal(got, viewNames) {
		t.Errorf("views %v", got)
	}
	if got := p["view"].EnumDescriptions; len(got) != len(viewNames) {
		t.Errorf("%d descriptions for %d views", len(got), len(viewNames))
	}
	if got := enum(p["group"]); !slices.Equal(got, groupArgs()) {
		t.Errorf("groups %v", got)
	}
	// The columns and sorts of all locations, and per location only theirs.
	if got := enum(p["columns"].Items.Properties["id"]); !slices.Equal(got, presetValues(columnIDsIn)) || len(got) != len(columnDefs) {
		t.Errorf("columns %v", got)
	}
	if got := enum(p["sort"].Items.Properties["by"]); !slices.Equal(got, presetValues(sortNamesIn)) || !slices.Contains(got, "deleted") || !slices.Contains(got, "free") {
		t.Errorf("sorts %v", got)
	}
	if got := enum(p["location"]); !slices.Equal(got, presetLocationNames()) {
		t.Errorf("locations %v", got)
	}
	if got := enum(p["fill"]); !slices.Equal(got, append(presetValues(columnIDsIn), presetNoFill)) {
		t.Errorf("fill %v", got)
	}
	// Per location, then that fill needs columns.
	all := presetsSchema().Definitions["preset"].AllOf
	if len(all) != len(presetLocations)+1 {
		t.Fatalf("%d rules", len(all))
	}
	for i, l := range presetLocations {
		if got := enum(all[i].Then.Properties["columns"].Items.Properties["id"]); !slices.Equal(got, columnIDsIn(l.kind)) {
			t.Errorf("%s: columns %v", l.name, got)
		}
		if got := enum(all[i].Then.Properties["fill"]); !slices.Equal(got, append(columnIDsIn(l.kind), presetNoFill)) {
			t.Errorf("%s: fill %v", l.name, got)
		}
		if got := enum(all[i].Then.Properties["sort"].Items.Properties["by"]); !slices.Equal(got, sortNamesIn(l.kind)) {
			t.Errorf("%s: sorts %v", l.name, got)
		}
		if got := enum(all[i].Then.Properties["group"]); !slices.Equal(got, groupNamesIn(l.kind)) || got[0] != groupNone {
			t.Errorf("%s: groups %v", l.name, got)
		}
	}
	if _, ok := configSchemas[presetsFile]; !ok {
		t.Error("schema not written")
	}
}

// presetsPath returns the path of presets.json in the configuration folder
// of the test.
func presetsPath(t *testing.T) string {
	t.Helper()
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, presetsFile)
}
