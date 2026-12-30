package ui

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
)

// compileSchema compiles s as the JSON schema of a configuration file.
func compileSchema(t *testing.T, s *config.Schema) *jsonschema.Schema {
	t.Helper()
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("file.schema.json", doc); err != nil {
		t.Fatal(err)
	}
	sch, err := c.Compile("file.schema.json")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	return sch
}

// validate checks the JSON text data against sch.
func validate(t *testing.T, sch *jsonschema.Schema, data string) error {
	t.Helper()
	v, err := jsonschema.UnmarshalJSON(strings.NewReader(data))
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	return sch.Validate(v)
}

// settingsWith returns the default settings.json with "$schema" and value
// v at path.
func settingsWith(t *testing.T, path string, v any) string {
	t.Helper()
	doc, err := app.SettingsDocOf(app.DefaultSettings())
	if err != nil {
		t.Fatal(err)
	}
	app.SetSchemaRef(doc)
	if path != "" {
		app.SetDocValue(doc, path, v)
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestSettingsSchemaValid: the schema of settings.json compiles; the
// default file and every value the panel offers are valid.
func TestSettingsSchemaValid(t *testing.T) {
	sch := compileSchema(t, settingsSchema())
	if err := validate(t, sch, settingsWith(t, "", nil)); err != nil {
		t.Fatalf("default: %v", err)
	}
	s := app.DefaultSettings()
	for _, d := range settingDefs {
		var vs []string
		switch {
		case d.isOn != nil:
			vs = []string{"true", "false"}
		default:
			vs, _ = d.choices(&s)
		}
		for _, v := range vs {
			var j any = v
			switch {
			case d.jsonValue != nil:
				j = d.jsonValue(v)
			case d.isOn != nil:
				j = v == "true"
			}
			if err := validate(t, sch, settingsWith(t, d.path, j)); err != nil {
				t.Errorf("%s = %v: %v", d.path, j, err)
			}
		}
	}
	all := `{"$schema": "./schemas/settings.schema.json", "version": 1,
		"tree": {"follow": false, "showHidden": true, "showSystem": false,
			"groups": [{"id": "network", "show": false}, {"id": "favorites", "show": true}],
			"userFolders": [{"id": "downloads", "show": true}, {"id": "home", "show": false}], "recycleBin": "thisPC"},
		"lister": {"typeAhead": "jump", "rowRightClick": "name", "slowClick": 1234,
			"sortLanguage": "de-u-co-phonebk", "fullRowSelect": false, "runEachAsk": 7, "inexactNames": "direct", "confirmRecycle": true, "confirmNoBin": false, "markBlanks": false, "markExtBlanks": false},
		"tabs": {"wheelDown": "right", "showDrive": false, "filterBanner": false},
		"appearance": {"toolbarIcons": "large", "language": "pt-BR"},
		"thumbnails": {"show": false, "cacheDir": "D:\\thumbs", "cacheSize": 2048},
		"backup": {"dir": "D:\\backups"}}`
	if err := validate(t, sch, all); err != nil {
		t.Fatalf("all fields: %v", err)
	}
}

// TestSettingsSchemaNull: null is valid where docs/settings.md names it.
func TestSettingsSchemaNull(t *testing.T) {
	sch := compileSchema(t, settingsSchema())
	for _, p := range []string{"lister.slowClick", "lister.runEachAsk", "lister.confirmNoBin", "lister.markBlanks", "lister.markExtBlanks", "lister.sortLanguage", "appearance.fontSize", "appearance.font", "appearance.language", "diagnostics.pprofPort"} {
		if err := validate(t, sch, settingsWith(t, p, nil)); err != nil {
			t.Errorf("%s = null: %v", p, err)
		}
	}
}

// TestSettingsSchemaRejects: wrong values, unknown fields and a negative
// time are errors.
func TestSettingsSchemaRejects(t *testing.T) {
	sch := compileSchema(t, settingsSchema())
	for _, c := range []struct {
		path string
		v    any
	}{
		{"lister.typeAhead", "jupm"},
		{"lister.rowRightClick", 1},
		{"lister.fullRowSelect", "yes"},
		{"lister.markBlanks", "yes"},
		{"lister.slowClick", -1},
		{"lister.slowClick", "fast"},
		{"lister.sortLanguage", 7},
		{"lister.runEachAsk", -1},
		{"lister.runEachAsk", "x"},
		{"lister.runEachAsk", 2.5},
		{"tabs.wheelDown", "up"},
		{"tabs.showDrive", "no"},
		{"tabs.filterBanner", "no"},
		{"appearance.toolbarIcons", "huge"},
		{"appearance.language", 7},
		{"thumbnails.show", "yes"},
		{"thumbnails.cacheDir", 7},
		{"thumbnails.cacheSize", 0},
		{"thumbnails.cacheSize", 65537},
		{"thumbnails.cacheSize", "big"},
		{"thumbnails.other", 1},
		{"backup.dir", 7},
		{"tree.follow", "on"},
		{"tree.groups", []any{map[string]any{"id": "nope", "show": true}}},
		{"tree.groups", []any{map[string]any{"id": "network", "shown": true}}},
		{"tree.userFolders", []any{map[string]any{"id": "network", "show": true}}},
		{"tree.userFolders", []any{map[string]any{"show": true}}},
		{"tree.recycleBin", "desktop"},
		{"typo", 1},
		{"lister.typo", 1},
		{"tree.typo", 1},
		{"tabs.typo", 1},
	} {
		if err := validate(t, sch, settingsWith(t, c.path, c.v)); err == nil {
			t.Errorf("%s = %v is valid", c.path, c.v)
		}
	}
}

// TestSettingsSchemaCoversDefs: every setting of the panel is in the
// schema, with its text.
func TestSettingsSchemaCoversDefs(t *testing.T) {
	root := settingsSchema()
	for _, d := range settingDefs {
		if d.external() {
			if root.Properties["shell"] != nil {
				t.Errorf("%s is in the schema of settings.json", d.path)
			}
			continue
		}
		sec, key, _ := strings.Cut(d.path, ".")
		p := root.Properties[sec].Properties[key]
		if p == nil || !strings.Contains(p.Description, english(d.label)) || !strings.Contains(p.Description, english(d.help)) {
			t.Errorf("%s: %+v", d.path, p)
		}
	}
	if root.Properties["tree"].Properties["groups"] == nil {
		t.Error("no tree.groups")
	}
	if p := root.Properties["tree"].Properties["userFolders"]; p == nil || !strings.Contains(p.Description, english(userFoldersHelp)) {
		t.Error("no tree.userFolders")
	}
}

// TestSettingsSavedWithSchema: settings.json written by the panel names
// its schema, and reading it back is the panel's own write.
func TestSettingsSavedWithSchema(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	u.setSetting(settingDefs[defIndex(t, "lister.typeAhead")], app.TypeAheadJump)
	u.settingsSaver.wait()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m["$schema"] != "./schemas/settings.schema.json" {
		t.Fatalf("$schema %v", m["$schema"])
	}
	r := readSettings()
	if !slices.Contains(u.settingsOwn, app.DocKey(r.doc)) {
		t.Fatal("not the panel's own write")
	}
	if err := validate(t, compileSchema(t, settingsSchema()), string(data)); err != nil {
		t.Fatalf("written file: %v", err)
	}
}

// TestWriteSchemas: the schemas land in the folder schemas of the
// configuration directory.
func TestWriteSchemas(t *testing.T) {
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	writeSchemas()
	data, err := os.ReadFile(dir + "/schemas/settings.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("draft-07")) || !bytes.Contains(data, []byte("typeAhead")) {
		t.Fatalf("schema %s", data)
	}
	data, err = os.ReadFile(dir + "/schemas/keymap.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("propertyNames")) || !bytes.Contains(data, []byte("ListEntry")) {
		t.Fatalf("keymap schema %s", data)
	}
	data, err = os.ReadFile(dir + "/schemas/toolbars.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("tabler:")) || !bytes.Contains(data, []byte(`"separator"`)) {
		t.Fatalf("toolbars schema %s", data)
	}
}
