package ui

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/rename"
)

// renamePresetsExample is the example of docs/rename.md.
const renamePresetsExample = `{
  "$schema": "./schemas/rename-presets.schema.json",
  "version": 1,
  "presets": [
    { "name": "Photos", "steps": [
        {"type": "case", "name": "lower", "ext": "lower"},
        {"type": "replace", "find": " ", "with": "_"},
        {"type": "number", "start": 1, "digits": 3, "separator": "_", "position": "before"} ] },
    { "name": "Tidy", "steps": [
        {"type": "trim", "chars": "_-"},
        {"type": "replace", "find": "\\s+", "with": " ", "regex": true, "scope": "name"} ] }
  ]
}`

// renamePresetDir makes a configuration directory of its own with
// rename-presets.json data ("" none).
func renamePresetDir(t *testing.T, data string) string {
	t.Helper()
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	if data != "" {
		writeRenamePresets(t, data)
	}
	return dir
}

func writeRenamePresets(t *testing.T, data string) {
	t.Helper()
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, renamePresetsFile), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// renamePresetsWith is rename-presets.json with the presets ps.
func renamePresetsWith(t *testing.T, ps ...any) string {
	t.Helper()
	if ps == nil {
		ps = []any{}
	}
	data, err := json.Marshal(obj{"$schema": config.SchemaRef(renamePresetsFile), "version": 1, "presets": ps})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// renamePresetOf is a preset called name with steps.
func renamePresetOf(name string, steps ...any) obj { return obj{"name": name, "steps": steps} }

// renamePresetsProblem returns why DuxNav cannot use data as
// rename-presets.json.
func renamePresetsProblem(t *testing.T, data string) error {
	t.Helper()
	renamePresetDir(t, data)
	return readRenamePresetsFile().err
}

// TestRenamePresetFile: the presets are read sorted by name; the fields a
// step has are set, the others keep the defaults of the panel.
func TestRenamePresetFile(t *testing.T) {
	renamePresetDir(t, renamePresetsExample)
	r := readRenamePresetsFile()
	if r.err != nil || !r.exists {
		t.Fatalf("read: %v %v", r.err, r.exists)
	}
	if len(r.ps) != 2 || r.ps[0].name != "Photos" || r.ps[1].name != "Tidy" || len(r.ps[0].steps) != 3 {
		t.Fatalf("presets %+v", r.ps)
	}
	c, rp, num := r.ps[0].steps[0], r.ps[0].steps[1], r.ps[0].steps[2]
	if c.kind != stepCase || c.choices != [maxStepGroups]int{int(rename.CaseLower), int(rename.CaseLower)} {
		t.Errorf("case %+v", c)
	}
	if rp.kind != stepReplace || rp.texts[0] != " " || rp.texts[1] != "_" || rp.flags[0] || rp.choices[0] != int(rename.ScopeWhole) {
		t.Errorf("replace %+v", rp)
	}
	want := newRenameStep(stepNumber)
	want.texts[numDigits] = "3"
	if num != want {
		t.Errorf("number %+v, want %+v", num, want)
	}
	trim := r.ps[1].steps[0]
	if trim.kind != stepTrim || trim.texts[trimChars] != "_-" || !trim.flags[0] || !trim.flags[1] || trim.choices[0] != int(rename.ScopeName) {
		t.Errorf("trim %+v", trim)
	}

	// Only the type: the defaults of the panel, for every kind.
	var all []any
	for _, typ := range stepTypes {
		all = append(all, obj{"type": typ})
	}
	renamePresetDir(t, renamePresetsWith(t, renamePresetOf("all", all...)))
	r = readRenamePresetsFile()
	if r.err != nil {
		t.Fatal(r.err)
	}
	for k, s := range r.ps[0].steps {
		if s != newRenameStep(renameStepKind(k)) {
			t.Errorf("%s: %+v", stepTypes[k], s)
		}
	}

	renamePresetDir(t, "")
	if r := readRenamePresetsFile(); r.exists || r.err != nil || r.ps != nil {
		t.Fatalf("missing file: %+v", r)
	}
}

// TestRenamePresetFileErrors: a typing error anywhere, a preset without
// name or steps, a name used twice and a step that does not build make the
// file unusable, with the preset, the step and the reason.
func TestRenamePresetFileErrors(t *testing.T) {
	ok := obj{"type": "pattern"}
	for _, c := range []struct {
		data, want string
	}{
		{`{"version": 1, "presets": [], "preset": []}`, `unknown field "preset"`},
		{`{"version": 1, "presets": {}}`, `"presets" is not a list`},
		{renamePresetsWith(t, obj{"name": "P", "stepz": []any{ok}}), `preset "P": json: unknown field "stepz"`},
		{renamePresetsWith(t, renamePresetOf("P", ok, obj{"type": "replace", "fnd": "a"})), `preset "P", step 2: json: unknown field "fnd"`},
		{renamePresetsWith(t, renamePresetOf("P", obj{"type": "pattern", "find": "a"})), `unknown field "find"`},
		{renamePresetsWith(t, renamePresetOf("P", obj{"type": "trim", "start": 1})), `step 1: json: cannot unmarshal number`},
		{renamePresetsWith(t, renamePresetOf("P", obj{"type": "number", "start": "1"})), `step 1: json: cannot unmarshal string`},
		{renamePresetsWith(t, renamePresetOf("P", obj{"find": "a"})), `step 1: "type" is missing`},
		{renamePresetsWith(t, renamePresetOf("P", obj{"type": "rename"})), `unknown type "rename" (pattern, replace, number, case, remove, insert or trim)`},
		{renamePresetsWith(t, renamePresetOf("P", obj{"type": "replace", "scope": "all"})), `unknown scope "all"`},
		{renamePresetsWith(t, renamePresetOf("P", obj{"type": "number", "position": "middle"})), `unknown position "middle"`},
		{renamePresetsWith(t, renamePresetOf("P", obj{"type": "case", "name": "Upper"})), `unknown case "Upper"`},
		{renamePresetsWith(t, renamePresetOf("P", obj{"type": "case", "ext": "words"})), `unknown case of the extension "words"`},
		{renamePresetsWith(t, renamePresetOf("P", ok, obj{"type": "number", "step": 0})), `preset "P", step 2: step must be`},
		{renamePresetsWith(t, renamePresetOf("P", obj{"type": "number", "digits": 21})), `step 1: digits must be`},
		{renamePresetsWith(t, renamePresetOf("P", obj{"type": "remove", "at": 256})), `step 1: position must be`},
		{renamePresetsWith(t, renamePresetOf("P", obj{"type": "replace", "find": "(", "regex": true})), `preset "P", step 1:`},
		{renamePresetsWith(t, renamePresetOf("P", obj{"type": "pattern", "pattern": "{bogus}"})), `preset "P", step 1:`},
		{renamePresetsWith(t, renamePresetOf("A", ok), renamePresetOf(" a ", ok)), `preset "a": the name is used twice`},
		{renamePresetsWith(t, renamePresetOf(" ", ok)), `preset 1: the name is missing`},
		{renamePresetsWith(t, renamePresetOf("A", ok), obj{"steps": []any{ok}}), `preset 2: the name is missing`},
		{renamePresetsWith(t, renamePresetOf("P")), `preset "P": it has no steps`},
		{renamePresetsWith(t, obj{"name": "P"}), `preset "P": it has no steps`},
	} {
		err := renamePresetsProblem(t, c.data)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s:\n  got %v\n  want %q", c.data, err, c.want)
		}
	}
}

// TestRenamePresetRoundTrip: a step written as the file has it
// (presetStepOf) reads back as the same step; a step of the panel reads
// back as one doing the same.
func TestRenamePresetRoundTrip(t *testing.T) {
	renamePresetDir(t, renamePresetsExample)
	r := readRenamePresetsFile()
	if r.err != nil {
		t.Fatal(r.err)
	}
	full := []renameStep{
		patternStep("{counter}_{name}{ext}"),
		{kind: stepReplace, texts: [maxStepTexts]string{"a", "b"}, flags: [maxStepBoxes]bool{true, true, true}, choices: [maxStepGroups]int{int(rename.ScopeExt)}},
		{kind: stepNumber, texts: [maxStepTexts]string{"-5", "-2", "4", "", "3"}, flags: [maxStepBoxes]bool{true}, choices: [maxStepGroups]int{int(rename.NumAt)}},
		{kind: stepCase, choices: [maxStepGroups]int{int(rename.CaseSentence), int(rename.CaseUpper)}},
		{kind: stepRemove, texts: [maxStepTexts]string{"2", "7"}, flags: [maxStepBoxes]bool{true}, choices: [maxStepGroups]int{int(rename.ScopeWhole)}},
		{kind: stepInsert, texts: [maxStepTexts]string{"x y", "1"}, choices: [maxStepGroups]int{int(rename.ScopeExt)}},
		{kind: stepTrim, texts: [maxStepTexts]string{"."}, flags: [maxStepBoxes]bool{false, true}, choices: [maxStepGroups]int{int(rename.ScopeName)}},
	}
	back := func(s renameStep) renameStep {
		t.Helper()
		data, err := json.Marshal(presetStepOf(s))
		if err != nil {
			t.Fatal(err)
		}
		got, err := decodePresetStep(data)
		if err != nil {
			t.Fatalf("%s: %v", data, err)
		}
		return got
	}
	for _, s := range append(slices.Concat(r.ps[0].steps, r.ps[1].steps), full...) {
		if got := back(s); got != s {
			t.Errorf("%s:\n  got  %+v\n  want %+v", stepTypes[s.kind], got, s)
		}
	}
	for _, k := range renameStepKinds {
		s := newRenameStep(k)
		got := back(s)
		gs, _ := got.summary()
		ws, _ := s.summary()
		if gs != ws {
			t.Errorf("%s: %q, want %q", stepTypes[k], gs, ws)
		}
	}
}

// TestRenamePresetsSchema: the schema compiles; the example, every kind
// with all its fields and with only its type are valid; what DuxNav
// refuses and the schema can tell, the schema refuses.
func TestRenamePresetsSchema(t *testing.T) {
	sch := compileSchema(t, renamePresetsSchema())
	var full, bare []any
	for _, k := range renameStepKinds {
		full = append(full, presetStepOf(newRenameStep(k)))
		bare = append(bare, obj{"type": stepTypes[k]})
	}
	for _, f := range []string{renamePresetsExample, renamePresetsWith(t), renamePresetsWith(t, renamePresetOf("Full", full...), renamePresetOf("Bare", bare...))} {
		if err := validate(t, sch, f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
		if err := renamePresetsProblem(t, f); err != nil {
			t.Errorf("%s: DuxNav reports %v", f, err)
		}
	}
	ok := obj{"type": "pattern"}
	for _, f := range []string{
		`{"version": 1, "presets": [], "preset": []}`,
		renamePresetsWith(t, obj{"name": "P", "stepz": []any{ok}}),
		renamePresetsWith(t, obj{"name": "P"}),
		renamePresetsWith(t, renamePresetOf("P")),
		renamePresetsWith(t, renamePresetOf(" ", ok)),
		renamePresetsWith(t, obj{"steps": []any{ok}}),
		renamePresetsWith(t, renamePresetOf("P", obj{"find": "a"})),
		renamePresetsWith(t, renamePresetOf("P", obj{"type": "rename"})),
		renamePresetsWith(t, renamePresetOf("P", obj{"type": "replace", "fnd": "a"})),
		renamePresetsWith(t, renamePresetOf("P", obj{"type": "pattern", "find": "a"})),
		renamePresetsWith(t, renamePresetOf("P", obj{"type": "trim", "start": 1})),
		renamePresetsWith(t, renamePresetOf("P", obj{"type": "replace", "scope": "all"})),
		renamePresetsWith(t, renamePresetOf("P", obj{"type": "number", "position": "middle"})),
		renamePresetsWith(t, renamePresetOf("P", obj{"type": "number", "step": 0})),
		renamePresetsWith(t, renamePresetOf("P", obj{"type": "number", "start": 1_000_000_001})),
		renamePresetsWith(t, renamePresetOf("P", obj{"type": "number", "digits": 21})),
		renamePresetsWith(t, renamePresetOf("P", obj{"type": "number", "start": 1.5})),
		renamePresetsWith(t, renamePresetOf("P", obj{"type": "case", "ext": "words"})),
		renamePresetsWith(t, renamePresetOf("P", obj{"type": "remove", "count": -1})),
		renamePresetsWith(t, renamePresetOf("P", obj{"type": "insert", "at": 256})),
	} {
		if err := validate(t, sch, f); err == nil {
			t.Errorf("%s is valid", f)
		}
		if err := renamePresetsProblem(t, f); err == nil {
			t.Errorf("%s: DuxNav reports nothing", f)
		}
	}
	if _, ok := configSchemas[renamePresetsFile]; !ok {
		t.Fatal("the schema is not written")
	}
}

// renamePresetsDriver starts a window with rename-presets.json data (""
// none), read at the start as by DuxNav, showing the files names.
func renamePresetsDriver(t *testing.T, data string, names ...string) *uiDriver {
	t.Helper()
	renamePresetDir(t, data)
	d := newDriver(t)
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d.u.Start([]string{dir}, t.TempDir())
	d.u.setTreeShown(false)
	d.useQueue(&fakeRecycle{})
	d.settle()
	d.waitFor("listed", func() bool { return len(d.u.lister().AllNames()) == len(names) })
	return d
}

// reloadRenamePresetsFile writes rename-presets.json from outside of the
// window and gives it the result as the watcher would.
func reloadRenamePresetsFile(t *testing.T, u *Window, data string) {
	t.Helper()
	writeRenamePresets(t, data)
	u.reloadRenamePresets(readRenamePresetsFile())
}

func renamePresetNames(u *Window) []string {
	var ns []string
	for _, p := range u.renamePresets {
		ns = append(ns, p.name)
	}
	return ns
}

// TestReloadRenamePresets: a changed file takes effect at once; a file
// that cannot be read keeps the presets, with a dialog once that goes when
// it can be read again. An error at the start is a dialog of the start.
func TestReloadRenamePresets(t *testing.T) {
	d := renamePresetsDriver(t, renamePresetsExample)
	u := d.u
	if got := renamePresetNames(u); !slices.Equal(got, []string{"Photos", "Tidy"}) {
		t.Fatalf("start %v", got)
	}
	reloadRenamePresetsFile(t, u, renamePresetsWith(t, renamePresetOf("New", obj{"type": "pattern"})))
	if got := renamePresetNames(u); !slices.Equal(got, []string{"New"}) || u.renamePresetsErr != nil {
		t.Fatalf("changed %v %v", got, u.renamePresetsErr)
	}
	reloadRenamePresetsFile(t, u, renamePresetsWith(t, renamePresetOf("X", obj{"type": "replace", "fnd": "a"})))
	if u.renamePresetsErr == nil || !slices.Equal(renamePresetNames(u), []string{"New"}) {
		t.Fatalf("broken: %v %v", u.renamePresetsErr, renamePresetNames(u))
	}
	if !u.dlg.IsOpen() || u.dlg.Title != "Rename presets" || !strings.Contains(u.dlg.Text, `preset "X", step 1: json: unknown field "fnd"`) {
		t.Fatalf("dialog %v %q %q", u.dlg.IsOpen(), u.dlg.Title, u.dlg.Text)
	}
	reloadRenamePresetsFile(t, u, `{"version": 1, "presets": [], "preset": []}`)
	if len(u.dlgQueue) != 0 || !strings.Contains(u.renamePresetsErr.Error(), `unknown field "preset"`) {
		t.Fatalf("second error: %d queued, %v", len(u.dlgQueue), u.renamePresetsErr)
	}
	reloadRenamePresetsFile(t, u, renamePresetsExample)
	if u.renamePresetsErr != nil || len(u.renamePresets) != 2 || u.dlg.IsOpen() {
		t.Fatalf("fixed: %v %v, dialog %v", u.renamePresetsErr, renamePresetNames(u), u.dlg.IsOpen())
	}

	d = renamePresetsDriver(t, `{"version": 1, "presets": [{"name": "A"}]}`)
	if d.u.renamePresetsErr == nil || d.u.dlg.Title != "Configuration" || !strings.Contains(d.u.dlg.Text, renamePresetsFile) {
		t.Fatalf("start: %v, dialog %q %q", d.u.renamePresetsErr, d.u.dlg.Title, d.u.dlg.Text)
	}
}

// TestWatchConfigRenamePresets: the watcher brings changes of
// rename-presets.json to the window.
func TestWatchConfigRenamePresets(t *testing.T) {
	d := renamePresetsDriver(t, renamePresetsExample)
	u := d.u
	t.Cleanup(u.watchConfig())
	time.Sleep(100 * time.Millisecond) // the watcher is up
	writeRenamePresets(t, strings.Replace(renamePresetsExample, `"Tidy"`, `"Far"`, 1))
	deadline := time.Now().Add(5 * time.Second)
	for !slices.Contains(renamePresetNames(u), "Far") {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %v", renamePresetNames(u))
		}
		select {
		case <-d.dirty:
		case <-time.After(50 * time.Millisecond):
		}
		d.frame()
	}
}

// TestRenamePresetCommand: Rename PRESET= renames the selection by the
// steps of the preset (its name ignoring case) as one job; a conflict and
// an unknown preset are dialogs and nothing is renamed; PATTERN and PRESET
// exclude each other; with PANEL the panel opens with the steps.
func TestRenamePresetCommand(t *testing.T) {
	data := renamePresetsWith(t,
		renamePresetOf("Upper", obj{"type": "case", "name": "upper", "ext": "keep"}, obj{"type": "number", "digits": 2, "separator": "-"}),
		renamePresetOf("Same", obj{"type": "pattern", "pattern": "same{ext}"}))
	d := renamePresetsDriver(t, data, "a.txt", "b.txt", "keep.md")
	u := d.u
	l := u.lister()
	l.SelectNames(map[string]bool{"a.txt": true, "b.txt": true})
	d.runReported("Rename PRESET=same")
	d.waitFor("dialog", d.tq().IsOpen)
	if !strings.Contains(d.tq().Text, "2 names conflict") || len(u.jobs.follow) != 0 {
		t.Fatalf("conflict: dialog %v %q", d.tq().IsOpen(), d.tq().Text)
	}
	d.tq().Close()
	d.runReported("Rename PRESET=nope")
	if !u.dlg.IsOpen() || !strings.Contains(u.dlg.Text, `The rename preset "nope" does not exist.`) {
		t.Fatalf("unknown: dialog %v %q", u.dlg.IsOpen(), u.dlg.Text)
	}
	u.dlg.Close()
	x := cmdTarget{p: u.pane(u.ws.Active)}
	if u.commandDisabled(x, "Rename PRESET=nope") {
		t.Fatal("an unknown preset is grey: a key would do nothing")
	}
	if err := u.runCommandOn(d.gtx(), x, "Rename PRESET=upper PATTERN=x", nil); err == nil || !strings.Contains(err.Error(), "exclude each other") {
		t.Fatalf("PATTERN and PRESET: %v", err)
	}
	d.settle()
	d.runReported("Rename PRESET=upper")
	want := []string{"01-A.txt", "02-B.txt"}
	d.waitFor("renamed", func() bool {
		return exists(l.Join(want[0])) && exists(l.Join(want[1])) && len(u.jobs.follow) == 0
	})
	if d.tq().IsOpen() || !exists(l.Join("keep.md")) {
		t.Fatalf("dialog %q, keep.md %v", d.tq().Text, exists(l.Join("keep.md")))
	}

	d.waitFor("new names selected", func() bool { return slices.Equal(l.SelectedNames(), want) })
	d.runLine("Rename PANEL PRESET=UPPER")
	r := &u.renamePanel
	if !r.show || len(r.steps) != 2 || r.steps[0].kind != stepCase || r.steps[1].texts[numSep] != "-" {
		t.Fatalf("panel: shown %v, steps %+v", r.show, r.steps)
	}
}

// openPresetsMenu opens the menu Presets with the button (Tab and Space).
func (d *uiDriver) openPresetsMenu() {
	d.t.Helper()
	r := &d.u.renamePanel
	d.tabTo(&r.stepBtns.presets.Clickable)
	d.key(key.NameSpace, 0)
	d.frame()
	if !d.u.menu.IsOpen() {
		d.t.Fatal("the button Presets did not open the menu")
	}
}

// TestRenamePresetsMenu: the menu Presets lists the presets by name; one
// chosen replaces the steps of the panel, the first control of its first
// step gets the focus; the button also opens it with the mouse, below it.
// Without presets, or while the file cannot be read, the menu says so.
func TestRenamePresetsMenu(t *testing.T) {
	data := renamePresetsWith(t,
		renamePresetOf("B&W", obj{"type": "replace", "find": "a", "with": "b"}),
		renamePresetOf("Alpha", obj{"type": "insert", "text": "x_"}, obj{"type": "case", "name": "upper"}))
	d := renamePresetsDriver(t, data, "a.txt", "c.txt")
	u := d.u
	r := &u.renamePanel
	u.lister().SelectNames(map[string]bool{"a.txt": true, "c.txt": true})
	d.settleFocus()
	d.key(key.NameF2, key.ModShift)
	d.settleFocus()
	d.setPattern("p_{name}{ext}")
	d.addPatternStep("q_{name}{ext}")

	d.openPresetsMenu()
	if got := menuLabels(u.menu.Menu(0)); !slices.Equal(got, []string{"Save as preset…", "Alpha", "B&W", "Rename", "Delete"}) || u.menu.Menu(0).Items[0].Disabled {
		t.Fatalf("items %v", got)
	}
	d.key(key.NameDownArrow, 0)
	d.key(key.NameReturn, 0)
	d.settleFocus()
	d.waitFor("preview", r.previewed)
	if len(r.steps) != 1 || r.steps[0].kind != stepReplace || r.sel != 0 || !d.focusedOn(r.fields[0].Tag()) {
		t.Fatalf("after B&W: %+v, sel %d, find focused %v", r.steps, r.sel, d.focusedOn(r.fields[0].Tag()))
	}
	if got := newNames(r); !slices.Equal(got, []string{"b.txt", "c.txt"}) {
		t.Fatalf("preview %v", got)
	}

	d.frame()
	at := r.origin.Add(r.presetsAt)
	d.click(f32.Pt(float32(at.X+8), float32(at.Y-8)))
	if !u.menu.IsOpen() || !d.menuAt(at) {
		t.Fatalf("click: menu %v at %v, want %v", u.menu.IsOpen(), u.menu.Rect(0), at)
	}
	d.key(key.NameReturn, 0) // the first preset is preselected
	d.waitFor("preview", r.previewed)
	if len(r.steps) != 2 || r.steps[0].kind != stepInsert || !slices.Equal(newNames(r), []string{"X_A.txt", "X_C.txt"}) {
		t.Fatalf("after Alpha: %+v, preview %v", r.steps, newNames(r))
	}

	reloadRenamePresetsFile(t, u, `{"version": 1, "presets": "x"}`)
	u.dlg.Close()
	d.frame()
	d.openPresetsMenu()
	m := u.menu.Menu(0)
	if got := menuLabels(m); !slices.Equal(got, []string{"Save as preset…", "Presets cannot be read", "Alpha", "B&W"}) || !m.Items[0].Disabled || !m.Items[2].Disabled {
		t.Fatalf("broken: %v", got)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if !d.focusedOn(&r.stepBtns.presets.Clickable) {
		t.Fatal("Esc: the focus is not back on Presets")
	}

	reloadRenamePresetsFile(t, u, renamePresetsWith(t))
	d.openPresetsMenu()
	m = u.menu.Menu(0)
	if got := menuLabels(m); !slices.Equal(got, []string{"Save as preset…", "No presets"}) || m.Items[0].Disabled || !m.Items[2].Disabled {
		t.Fatalf("none: %v", got)
	}
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if len(r.steps) != 2 {
		t.Fatalf("a disabled item changed the steps: %+v", r.steps)
	}
	_ = image.Point{}
}

// renamePanelWith opens the rename panel of d for a.txt with steps.
func (d *uiDriver) renamePanelWith(steps ...renameStep) {
	d.t.Helper()
	d.settleFocus()
	d.key(key.NameF2, key.ModShift)
	d.settleFocus()
	r := &d.u.renamePanel
	if !r.show {
		d.t.Fatal("the rename panel is not open")
	}
	r.steps = steps
	r.edit()
	r.selectStep(0)
	d.frame()
}

// savedRenamePresets returns the presets of the file once written, after
// checking that they are those in memory and that the file is valid for
// the schema.
func savedRenamePresets(t *testing.T, u *Window) []renamePreset {
	t.Helper()
	u.renamePresetsSaver.wait()
	r := readRenamePresetsFile()
	if r.err != nil {
		t.Fatal(r.err)
	}
	if !reflect.DeepEqual(r.ps, u.renamePresets) {
		t.Fatalf("file %+v, memory %+v", r.ps, u.renamePresets)
	}
	if !slices.Contains(u.renamePresetsOwn, r.key) {
		t.Fatal("the file written is not noted as its own: reloading it would apply it again")
	}
	dir, _ := config.Dir()
	data, err := os.ReadFile(filepath.Join(dir, renamePresetsFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := validate(t, compileSchema(t, renamePresetsSchema()), string(data)); err != nil {
		t.Fatalf("schema: %v\n%s", err, data)
	}
	return r.ps
}

// TestRenamePresetSave: RenamePreset SAVE saves the steps of the panel
// under a name, their numbers as the file has them; a name in use is a
// warning at the field first, saving again replaces it. It is greyed
// without the panel, with a step that does not build and while the file
// cannot be read. The name last loaded or saved is offered.
func TestRenamePresetSave(t *testing.T) {
	d := renamePresetsDriver(t, renamePresetsWith(t, renamePresetOf("Other", obj{"type": "pattern"})), "a.txt")
	u := d.u
	x := cmdTarget{p: u.pane(u.ws.Active)}
	if !u.commandDisabled(x, "RenamePreset SAVE") {
		t.Fatal("SAVE without the panel is not greyed")
	}
	num := newRenameStep(stepNumber)
	num.texts[numStart], num.texts[numDigits] = "007", "3"
	cs := newRenameStep(stepCase)
	cs.choices[0] = int(rename.CaseUpper)
	d.renamePanelWith(num, cs)
	if u.commandDisabled(x, "RenamePreset SAVE") {
		t.Fatal("SAVE in the panel is greyed")
	}
	save := func(name string) {
		t.Helper()
		if err := u.runCommandOn(d.gtx(), x, "RenamePreset SAVE", nil); err != nil {
			t.Fatal(err)
		}
		d.frame()
		d.dialogIs("Save as preset")
		d.key("A", key.ModShortcut)
		d.answer("Save as preset", name, 0)
	}
	save("Mine")
	ps := savedRenamePresets(t, u)
	if len(ps) != 2 || ps[0].name != "Mine" || len(ps[0].steps) != 2 || ps[0].steps[0].texts[numStart] != "7" ||
		ps[0].steps[0].texts[numDigits] != "3" || ps[0].steps[1].choices[0] != int(rename.CaseUpper) || u.lastRenamePreset != "Mine" {
		t.Fatalf("saved %+v, last %q", ps, u.lastRenamePreset)
	}

	u.renamePanel.steps = []renameStep{newRenameStep(stepTrim)}
	u.renamePanel.edit()
	save("MINE")
	if !u.dlg.IsOpen() || !strings.Contains(u.dlg.Error(), `"Mine" exists already`) {
		t.Fatalf("name in use: open %v, hint %q", u.dlg.IsOpen(), u.dlg.Error())
	}
	if ps := savedRenamePresets(t, u); len(ps[0].steps) != 2 {
		t.Fatalf("replaced without asking %+v", ps)
	}
	d.key(key.NameReturn, 0)
	d.frame()
	d.settle()
	if ps := savedRenamePresets(t, u); len(ps) != 2 || ps[0].name != "MINE" || len(ps[0].steps) != 1 || ps[0].steps[0].kind != stepTrim || u.dlg.IsOpen() {
		t.Fatalf("replaced %+v, open %v", ps, u.dlg.IsOpen())
	}

	u.loadRenamePreset(ps[1])
	if u.lastRenamePreset != "Other" {
		t.Fatalf("loaded: last %q", u.lastRenamePreset)
	}
	bad := newRenameStep(stepNumber)
	bad.texts[numStart] = "x"
	u.renamePanel.steps = []renameStep{bad}
	u.renamePanel.edit()
	if !u.commandDisabled(x, "RenamePreset SAVE") {
		t.Fatal("SAVE with a step that does not build is not greyed")
	}
	u.renamePanel.steps = []renameStep{newRenameStep(stepTrim)}
	reloadRenamePresetsFile(t, u, `{"version": 1, "presets": "x"}`)
	u.dlg.Close()
	d.frame()
	for _, line := range []string{"RenamePreset SAVE", "RenamePreset RENAME=Other", "RenamePreset DELETE=Other"} {
		if !u.commandDisabled(x, line) {
			t.Fatalf("%s is not greyed while the file cannot be read", line)
		}
	}
}

// TestRenamePresetRenameDelete: renaming checks the name at the field (a
// name in use is a hint) and the name offered for saving follows; deleting
// asks with Cancel first; an unknown preset is greyed.
func TestRenamePresetRenameDelete(t *testing.T) {
	d := renamePresetsDriver(t, renamePresetsExample, "a.txt")
	u := d.u
	x := cmdTarget{p: u.pane(u.ws.Active)}
	names := func() []string {
		t.Helper()
		var out []string
		for _, p := range savedRenamePresets(t, u) {
			out = append(out, p.name)
		}
		return out
	}
	run := func(line string) {
		t.Helper()
		if err := u.runCommandOn(d.gtx(), x, line, nil); err != nil {
			t.Fatal(err)
		}
		d.frame()
	}
	for _, line := range []string{"RenamePreset RENAME=Nope", "RenamePreset DELETE=Nope"} {
		if !u.commandDisabled(x, line) {
			t.Fatalf("%s is not greyed", line)
		}
	}
	if u.commandDisabled(x, "RenamePreset RENAME=photos") || u.commandDisabled(x, "RenamePreset DELETE=TIDY") {
		t.Fatal("known presets are greyed")
	}
	if err := u.runCommandOn(d.gtx(), x, "RenamePreset SAVE RENAME=Photos", nil); err == nil {
		t.Fatal("SAVE and RENAME together are accepted")
	}

	u.lastRenamePreset = "Photos"
	run("RenamePreset RENAME=photos")
	d.dialogIs("Rename preset")
	d.key("A", key.ModShortcut)
	d.typeText("tidy")
	d.key(key.NameReturn, 0)
	d.frame()
	if !u.dlg.IsOpen() || !strings.Contains(u.dlg.Error(), `"Tidy" exists already`) {
		t.Fatalf("name in use: open %v, hint %q", u.dlg.IsOpen(), u.dlg.Error())
	}
	d.key("A", key.ModShortcut)
	d.answer("Rename preset", "Pics", 0)
	if got := names(); !slices.Equal(got, []string{"Pics", "Tidy"}) || u.lastRenamePreset != "Pics" || u.dlg.IsOpen() {
		t.Fatalf("renamed %v, last %q, open %v", got, u.lastRenamePreset, u.dlg.IsOpen())
	}
	if p, _ := u.renamePresetNamed("pics"); len(p.steps) != 3 {
		t.Fatalf("the steps are lost: %+v", p)
	}

	run("RenamePreset DELETE=pics")
	d.answer("Delete preset", "", 0) // Cancel first
	if got := renamePresetNames(u); len(got) != 2 {
		t.Fatalf("deleted on cancel %v", got)
	}
	run("RenamePreset DELETE=pics")
	d.dialogIs("Delete preset")
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.frame()
	if got := names(); !slices.Equal(got, []string{"Tidy"}) || u.lastRenamePreset != "" {
		t.Fatalf("delete %v, last %q", got, u.lastRenamePreset)
	}
}

// TestRenamePresetsOwnWrite: reading back a file this window wrote does
// not take it for a change from outside: a later state is kept.
func TestRenamePresetsOwnWrite(t *testing.T) {
	d := renamePresetsDriver(t, renamePresetsExample)
	u := d.u
	ps := slices.Clone(u.renamePresets)
	u.setRenamePresets(ps[:1])
	u.renamePresetsSaver.wait()
	first := readRenamePresetsFile()
	u.setRenamePresets(slices.Clone(ps))
	u.reloadRenamePresets(first)
	if got := renamePresetNames(u); !slices.Equal(got, []string{"Photos", "Tidy"}) {
		t.Fatalf("an own earlier write was applied: %v", got)
	}
	u.renamePresetsSaver.wait()
}

// TestRenamePresetsMenuDialogs: the dialogs of the menu Presets get the
// focus: their field takes what is typed, also after the menu closed.
func TestRenamePresetsMenuDialogs(t *testing.T) {
	d := renamePresetsDriver(t, renamePresetsExample, "a.txt")
	u := d.u
	d.renamePanelWith(newRenameStep(stepTrim))

	d.openPresetsMenu()
	d.key(key.NameUpArrow, 0) // from the first preset to Save as preset…
	d.key(key.NameReturn, 0)
	d.settleFocus()
	d.dialogIs("Save as preset")
	d.typeText("Typed")
	d.key(key.NameReturn, 0)
	d.frame()
	d.settle()
	if got := renamePresetNames(u); !slices.Contains(got, "Typed") || u.dlg.IsOpen() {
		t.Fatalf("save: %v, open %v, field %q", got, u.dlg.IsOpen(), u.dlg.Error())
	}
	d.settleFocus()
	if !d.focusedOn(&u.renamePanel.stepBtns.presets.Clickable) {
		t.Fatal("after saving, the focus is not back on Presets")
	}

	d.openPresetsMenu()
	d.key(key.NameEnd, 0) // Delete
	d.key(key.NameUpArrow, 0)
	d.key(key.NameRightArrow, 0) // the submenu Rename, at its first preset
	d.key(key.NameReturn, 0)
	d.settleFocus()
	d.dialogIs("Rename preset")
	d.key("A", key.ModShortcut)
	d.typeText("Pics")
	d.key(key.NameReturn, 0)
	d.frame()
	d.settle()
	if got := renamePresetNames(u); !slices.Contains(got, "Pics") || slices.Contains(got, "Photos") || u.dlg.IsOpen() {
		t.Fatalf("rename: %v, open %v", got, u.dlg.IsOpen())
	}
	u.renamePresetsSaver.wait()
}
