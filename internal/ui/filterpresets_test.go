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

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// filtersExample is the example of docs/filter.md.
const filtersExample = `{
  "$schema": "./schemas/filters.schema.json",
  "version": 1,
  "filters": [
    { "name": "Photos", "filter": { "EXT": "jpg,jpeg,png", "SIZE": ">100KB" } },
    { "name": "This week", "filter": { "MODIFIED": "<7d", "SHOW": "files" } }
  ]
}`

// filtersWith is filters.json with the named filters fs.
func filtersWith(t *testing.T, fs ...any) string {
	t.Helper()
	if fs == nil {
		fs = []any{}
	}
	data, err := json.Marshal(obj{"$schema": config.SchemaRef(filterPresetsFile), "version": 1, "filters": fs})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// filterOf is a named filter called name with the criteria kv (key, value,
// key, value …).
func filterOf(name string, kv ...string) obj {
	f := obj{}
	for i := 0; i+1 < len(kv); i += 2 {
		f[kv[i]] = kv[i+1]
	}
	return obj{"name": name, "filter": f}
}

// filtersDir makes a configuration directory of its own with filters.json
// data ("" none).
func filtersDir(t *testing.T, data string) {
	t.Helper()
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	if data != "" {
		writeFilters(t, data)
	}
}

func writeFilters(t *testing.T, data string) {
	t.Helper()
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, filterPresetsFile), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// filtersProblem returns why DuxNav cannot use data as filters.json.
func filtersProblem(t *testing.T, data string) error {
	t.Helper()
	filtersDir(t, data)
	return readFilterPresetsFile().err
}

// filterPresetsDriver starts a window with filters.json data and the files
// of filterDriver.
func filterPresetsDriver(t *testing.T, data string) *uiDriver {
	t.Helper()
	filtersDir(t, data)
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for n, size := range map[string]int{"big.bin": 2 << 20, "a.txt": 10, "b.md": 20, "c.png": 200 << 10, "d.jpg": 1} {
		if err := os.WriteFile(filepath.Join(root, n), make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t)
	d.u.Start([]string{root}, t.TempDir())
	d.u.setTreeShown(false)
	d.settle()
	d.waitFor("listed", func() bool { return len(d.u.lister().AllNames()) == 6 })
	return d
}

func filterPresetNames(u *Window) []string {
	var ns []string
	for _, p := range u.filterPresets {
		ns = append(ns, p.name)
	}
	return ns
}

func reloadFilters(t *testing.T, u *Window, data string) {
	t.Helper()
	writeFilters(t, data)
	u.reloadFilterPresets(readFilterPresetsFile())
}

// filters.json is read sorted by name (ignoring case) with the criteria as
// Filter sets them; without the file there are none.
func TestReadFilterPresets(t *testing.T) {
	filtersDir(t, "")
	if r := readFilterPresetsFile(); r.exists || r.err != nil || r.ps != nil {
		t.Fatalf("no file: %+v", r)
	}
	filtersDir(t, filtersWith(t,
		filterOf("this week", "MODIFIED", "<7d", "SHOW", "Files"),
		filterOf(" Photos ", "EXT", "*.jpg, png", "SIZE", ">100KB"),
		filterOf("big", "SIZE", ">1MB", "SHOW", "all")))
	r := readFilterPresetsFile()
	if r.err != nil || !r.exists {
		t.Fatalf("read: %v", r.err)
	}
	var got []string
	for _, p := range r.ps {
		got = append(got, p.name+": "+filterText(p.f))
	}
	want := []string{"big: SIZE=>1MB", "Photos: SIZE=>100KB EXT=jpg,png", "this week: MODIFIED=<7d SHOW=files"}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

// Anything DuxNav cannot use makes the whole file unusable, the error says
// where.
func TestReadFilterPresetsErrors(t *testing.T) {
	ok := filterOf("A", "EXT", "txt")
	for _, c := range []struct{ data, want string }{
		{`{"version": 1, "filters": [], "filter": []}`, `unknown field "filter"`},
		{`{"version": 1, "filters": {}}`, `"filters" is not a list`},
		{filtersWith(t, obj{"name": "P", "filtr": obj{"EXT": "a"}}), `filter "P": json: unknown field "filtr"`},
		{filtersWith(t, ok, filterOf("P", "EXTENSION", "a")), `filter "P": unknown criterion "EXTENSION"`},
		{filtersWith(t, filterOf("P", "ext", "a")), `filter "P": unknown criterion "ext"`},
		{filtersWith(t, filterOf("P", "SIZE", "x")), `filter "P": SIZE: `},
		{filtersWith(t, filterOf("P", "SHOW", "dirs")), `filter "P": SHOW: expected all, files or folders`},
		{filtersWith(t, filterOf("P", "EXT", " ")), `filter "P": EXT: the value is empty`},
		{filtersWith(t, filterOf("P")), `filter "P": it has no criteria`},
		{filtersWith(t, obj{"name": "P"}), `filter "P": it has no criteria`},
		{filtersWith(t, filterOf("P", "SHOW", "all")), `filter "P": it has no criteria`},
		{filtersWith(t, ok, filterOf(" a ", "EXT", "md")), `filter "a": the name is used twice`},
		{filtersWith(t, filterOf(" ", "EXT", "md")), `filter 1: the name is missing`},
		{filtersWith(t, ok, obj{"filter": obj{"EXT": "md"}}), `filter 2: the name is missing`},
		{filtersWith(t, obj{"name": "P", "filter": obj{"SIZE": 1}}), `filter "P": json: cannot unmarshal number`},
	} {
		err := filtersProblem(t, c.data)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s:\n  got %v\n  want %q", c.data, err, c.want)
		}
	}
}

// A changed file takes effect at once; one that cannot be read keeps the
// filters, with a dialog once that goes when it can be read again. An
// error at the start is a dialog of the start.
func TestReloadFilterPresets(t *testing.T) {
	d := filterPresetsDriver(t, filtersExample)
	u := d.u
	if got := filterPresetNames(u); !slices.Equal(got, []string{"Photos", "This week"}) {
		t.Fatalf("start %v", got)
	}
	reloadFilters(t, u, filtersWith(t, filterOf("New", "EXT", "md")))
	if got := filterPresetNames(u); !slices.Equal(got, []string{"New"}) || u.filterPresetsErr != nil {
		t.Fatalf("changed %v %v", got, u.filterPresetsErr)
	}
	reloadFilters(t, u, filtersWith(t, filterOf("X", "SIZE", "x")))
	if u.filterPresetsErr == nil || !slices.Equal(filterPresetNames(u), []string{"New"}) {
		t.Fatalf("broken: %v %v", u.filterPresetsErr, filterPresetNames(u))
	}
	if !u.dlg.IsOpen() || u.dlg.Title != "Filters" || !strings.Contains(u.dlg.Text, `filter "X": SIZE:`) {
		t.Fatalf("dialog %v %q %q", u.dlg.IsOpen(), u.dlg.Title, u.dlg.Text)
	}
	reloadFilters(t, u, `{"version": 1, "filters": [], "filter": []}`)
	if len(u.dlgQueue) != 0 || !strings.Contains(u.filterPresetsErr.Error(), `unknown field "filter"`) {
		t.Fatalf("second error: %d queued, %v", len(u.dlgQueue), u.filterPresetsErr)
	}
	reloadFilters(t, u, filtersExample)
	if u.filterPresetsErr != nil || len(u.filterPresets) != 2 || u.dlg.IsOpen() {
		t.Fatalf("fixed: %v %v, dialog %v", u.filterPresetsErr, filterPresetNames(u), u.dlg.IsOpen())
	}

	d = filterPresetsDriver(t, filtersWith(t, filterOf("A")))
	if d.u.filterPresetsErr == nil || d.u.dlg.Title != "Configuration" || !strings.Contains(d.u.dlg.Text, filterPresetsFile) {
		t.Fatalf("start: %v, dialog %q %q", d.u.filterPresetsErr, d.u.dlg.Title, d.u.dlg.Text)
	}
}

// The watcher brings changes of filters.json to the window.
func TestWatchConfigFilters(t *testing.T) {
	d := filterPresetsDriver(t, filtersExample)
	u := d.u
	t.Cleanup(u.watchConfig())
	time.Sleep(100 * time.Millisecond) // the watcher is up
	writeFilters(t, strings.Replace(filtersExample, `"This week"`, `"Far"`, 1))
	deadline := time.Now().Add(5 * time.Second)
	for !slices.Contains(filterPresetNames(u), "Far") {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %v", filterPresetNames(u))
		}
		select {
		case <-d.dirty:
		case <-time.After(50 * time.Millisecond):
		}
		d.frame()
	}
}

// Filter PRESET= sets the criteria of the named filter (its name ignoring
// case): in place of the filter, with ADD to it; criteria given as well
// win. An unknown name is a dialog and the filter stays; PRESET does not
// go with CLEAR or PANEL.
func TestFilterPresetCommand(t *testing.T) {
	d := filterPresetsDriver(t, filtersExample)
	u, l := d.u, d.u.lister()
	text := func() string { return filterText(l.AdvFilter()) }
	if err := d.runOn("Filter NAME=a*"); err != nil {
		t.Fatal(err)
	}
	if err := d.runOn("Filter PRESET=photos"); err != nil || text() != "SIZE=>100KB EXT=jpg,jpeg,png" {
		t.Fatalf("replace: %v %q", err, text())
	}
	d.settle()
	if got := listNames(l); !slices.Equal(got, []string{"sub", "c.png"}) { // NAME is gone
		t.Fatalf("listed %v", got)
	}
	if err := d.runOn("Filter PRESET=Photos SIZE="); err != nil || text() != "EXT=jpg,jpeg,png" {
		t.Fatalf("given wins: %v %q", err, text())
	}
	if err := d.runOn(`Filter PRESET="This week" ADD`); err != nil || text() != "MODIFIED=<7d EXT=jpg,jpeg,png SHOW=files" {
		t.Fatalf("ADD: %v %q", err, text())
	}
	if err := d.runOn("Filter PRESET=Photos EXT=md ADD"); err != nil || text() != "SIZE=>100KB MODIFIED=<7d EXT=md SHOW=files" {
		t.Fatalf("ADD, given wins: %v %q", err, text())
	}
	before := text()
	d.runReported("Filter PRESET=nope")
	if !u.dlg.IsOpen() || !strings.Contains(u.dlg.Text, `The filter "nope" does not exist.`) || text() != before {
		t.Fatalf("unknown: dialog %v %q, filter %q", u.dlg.IsOpen(), u.dlg.Text, text())
	}
	u.dlg.Close()
	x := cmdTarget{p: u.pane(u.ws.Active)}
	if u.commandDisabled(x, "Filter PRESET=nope") {
		t.Fatal("an unknown filter is grey: a key would do nothing")
	}
	for line, want := range map[string]string{
		"Filter PRESET=Photos CLEAR": "CLEAR takes no criteria or PRESET",
		"Filter PRESET=Photos PANEL": "PANEL takes no criteria, PRESET",
		"Filter PRESET=":             "PRESET needs the name",
	} {
		if err := d.runOn(line); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", line, err)
		}
	}
	if text() != before {
		t.Fatalf("errors changed the filter: %q", text())
	}
}

// The status bar names the named filter equal to the filter of the tab,
// else shows its criteria.
func TestFilterPresetStatus(t *testing.T) {
	d := filterPresetsDriver(t, filtersExample)
	u, l := d.u, d.u.lister()
	d.runLine("Filter EXT=png,jpeg,jpg SIZE=>100KB")
	if got := u.filterStatus(l.AdvFilter()); got != "Filter: SIZE=>100KB EXT=png,jpeg,jpg ▾" {
		t.Fatalf("other order: %q", got) // not Equal: the extensions differ in order
	}
	d.runLine("Filter PRESET=Photos")
	if got := u.filterStatus(l.AdvFilter()); got != "Filter: Photos ▾" {
		t.Fatalf("named: %q", got)
	}
	d.runLine("Filter SIZE=>200KB ADD")
	if got := u.filterStatus(l.AdvFilter()); got != "Filter: SIZE=>200KB EXT=jpg,jpeg,png ▾" {
		t.Fatalf("changed: %q", got)
	}
	reloadFilters(t, u, filtersWith(t, filterOf("Big photos", "SIZE", ">200KB", "EXT", "jpg,jpeg,png")))
	if got := u.filterStatus(l.AdvFilter()); got != "Filter: Big photos ▾" {
		t.Fatalf("after reload: %q", got)
	}
}

// The named filters are in the submenu Filter of the tab menu, in the
// filter menu of the status bar and in the menu of the button "Filters ▾"
// of the panel (above it, by Tab and Space too), the one equal to the
// filter of the tab checked; a choice applies it. Without named filters,
// or while the file cannot be read, the panel's menu says so.
func TestFilterPresetMenus(t *testing.T) {
	d := filterPresetsDriver(t, filtersExample)
	u, l := d.u, d.u.lister()
	checked := func(li int) []string {
		t.Helper()
		var out []string
		for _, it := range u.menu.Menu(li).Items {
			if it.Checked {
				out = append(out, it.Label)
			}
		}
		return out
	}

	u.tabMenu(0, 0, image.Pt(50, 50))
	d.frame()
	d.choose(0, "Filter")
	d.waitFor("submenu", func() bool { return u.menu.Levels() == 2 })
	if got := d.menuLabels(1); !slices.Equal(got, []string{"Edit filter…", "-", "Photos", "This week"}) {
		t.Fatalf("tab menu %q", got)
	}
	d.choose(1, "Photos")
	if got := filterText(l.AdvFilter()); got != "SIZE=>100KB EXT=jpg,jpeg,png" {
		t.Fatalf("tab menu chose %q", got)
	}
	u.tabMenu(0, 0, image.Pt(50, 50))
	d.frame()
	d.choose(0, "Filter")
	d.waitFor("submenu", func() bool { return u.menu.Levels() == 2 })
	if got := d.menuLabels(1); !slices.Equal(got, []string{"Edit filter…", "-", "Photos", "This week", "-", "Clear filter"}) {
		t.Fatalf("tab menu with filter %q", got)
	}
	if got := checked(1); !slices.Equal(got, []string{"Photos"}) {
		t.Fatalf("tab menu checked %q", got)
	}
	u.menu.Close()

	d.settle()
	d.click(widget.Center(u.pane(0).pv.filterRect.Add(u.paneOrigin[0])))
	d.frame()
	want := []string{"Edit filter…", "-", "Photos", "This week", "Save filter as…", "-", "Remove SIZE=>100KB", "Remove EXT=jpg,jpeg,png", "-", "Clear filter"}
	if got := d.menuLabels(0); !slices.Equal(got, want) {
		t.Fatalf("filter menu %q\nwant %q", got, want)
	}
	if got := checked(0); !slices.Equal(got, []string{"Photos"}) {
		t.Fatalf("filter menu checked %q", got)
	}
	d.choose(0, "This week")
	if got := filterText(l.AdvFilter()); got != "MODIFIED=<7d SHOW=files" {
		t.Fatalf("filter menu chose %q", got)
	}

	// The panel in the right pane: Tab to the button, Space opens the
	// menu above it, a choice applies and the focus goes back.
	d.runLine("Focus OTHER")
	d.settle()
	if u.ws.Active != 1 {
		t.Fatalf("active pane %d", u.ws.Active)
	}
	l = u.lister()
	a := d.openAdv()
	d.tabTo(&a.presets.Clickable)
	d.key(key.NameSpace, 0)
	d.frame()
	if !u.menu.IsOpen() {
		t.Fatal("Space on Filters: no menu")
	}
	btn := a.presetsRect.Add(u.paneOrigin[1].Add(image.Pt(0, u.pane(1).pv.advTop)))
	if r := u.menu.Rect(0); r.Max.Y > btn.Min.Y+1 || r.Min.X < btn.Min.X-1 || r.Min.X > btn.Max.X {
		t.Fatalf("menu %v, button %v", r, btn)
	}
	if got := d.menuLabels(0); !slices.Equal(got, []string{"Save as named filter…", "-", "Photos", "This week", "-", "Rename", "Delete"}) || len(checked(0)) != 0 {
		t.Fatalf("panel menu %q, checked %q", got, checked(0))
	}
	d.choose(0, "Photos")
	d.settleFocus()
	if got := filterText(l.AdvFilter()); got != "SIZE=>100KB EXT=jpg,jpeg,png" || a.fields[2].Text() != ">100KB" {
		t.Fatalf("panel chose %q, Size %q", got, a.fields[2].Text())
	}
	if !d.focusedOn(&a.presets.Clickable) {
		t.Fatal("the focus did not go back to Filters")
	}
	d.click(widget.Center(btn))
	d.frame()
	if got := checked(0); !slices.Equal(got, []string{"Photos"}) {
		t.Fatalf("panel menu checked %q", got)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if !a.open || !d.focusedOn(&a.presets.Clickable) {
		t.Fatalf("Esc in the menu: panel open %v, Filters focused %v", a.open, d.focusedOn(&a.presets.Clickable))
	}

	for _, c := range []struct{ data, want string }{
		{filtersWith(t), "No named filters"},
		{`{"version": 1, "filters": [], "filter": []}`, "Filters cannot be read"}, // none kept
	} {
		data, want := c.data, c.want
		reloadFilters(t, u, data)
		u.dlg.Close()
		d.settle()
		d.click(widget.Center(btn))
		d.frame()
		if got := d.menuItem(0, want); !got.Disabled {
			t.Fatalf("%s not greyed", want)
		}
		if got := d.menuLabels(0); !slices.Equal(got, []string{"Save as named filter…", "-", want}) {
			t.Fatalf("panel menu without filters to change %q", got)
		}
		u.menu.Close()
		d.settle()
	}
}

// savedFilterPresets waits for filters.json to be written and returns the
// named filters of it, after checking that they are those of u, that the
// file is noted as its own and that it passes the schema.
func savedFilterPresets(t *testing.T, u *Window) []filterPreset {
	t.Helper()
	u.filterPresetsSaver.wait()
	r := readFilterPresetsFile()
	if r.err != nil {
		t.Fatal(r.err)
	}
	if (len(r.ps) > 0 || len(u.filterPresets) > 0) && !reflect.DeepEqual(r.ps, u.filterPresets) {
		t.Fatalf("file %+v, memory %+v", r.ps, u.filterPresets)
	}
	if !slices.Contains(u.filterPresetsOwn, r.key) {
		t.Fatal("the file written is not noted as its own: reloading it would apply it again")
	}
	dir, _ := config.Dir()
	data, err := os.ReadFile(filepath.Join(dir, filterPresetsFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := validate(t, compileSchema(t, filtersSchema()), string(data)); err != nil {
		t.Fatalf("schema: %v\n%s", err, data)
	}
	var head struct {
		Schema string `json:"$schema"`
	}
	if err := json.Unmarshal(data, &head); err != nil || head.Schema != config.SchemaRef(filterPresetsFile) {
		t.Fatalf("$schema %q (%v):\n%s", head.Schema, err, data)
	}
	return r.ps
}

// runFilterLine runs line on the active tab as a key would.
func runFilterLine(t *testing.T, d *uiDriver, line string) {
	t.Helper()
	u := d.u
	if err := u.runCommandOn(d.gtx(), cmdTarget{p: u.pane(u.ws.Active)}, line, nil); err != nil {
		t.Fatal(err)
	}
	d.frame()
}

// FilterPreset SAVE saves the filter of the tab under a name; a name in use
// is a warning at the field first, saving again replaces it. It is greyed
// without a filter and while the file cannot be read. The name last
// applied or saved is offered.
func TestFilterPresetSave(t *testing.T) {
	d := filterPresetsDriver(t, "")
	u, l := d.u, d.u.lister()
	x := cmdTarget{p: u.pane(u.ws.Active)}
	if !u.commandDisabled(x, "FilterPreset SAVE") {
		t.Fatal("SAVE without a filter is not greyed")
	}
	d.runLine("Filter EXT=png SIZE=>1KB")
	if u.commandDisabled(x, "FilterPreset SAVE") {
		t.Fatal("SAVE with a filter is greyed")
	}
	save := func(name string) {
		t.Helper()
		runFilterLine(t, d, "FilterPreset SAVE")
		d.dialogIs("Save as named filter")
		d.key("A", key.ModShortcut)
		d.answer("Save as named filter", name, 0)
	}
	save("PNG")
	ps := savedFilterPresets(t, u)
	if len(ps) != 1 || ps[0].name != "PNG" || filterText(ps[0].f) != "SIZE=>1KB EXT=png" || u.lastFilterPreset != "PNG" {
		t.Fatalf("saved %+v, last %q", ps, u.lastFilterPreset)
	}
	if got := u.filterStatus(l.AdvFilter()); got != "Filter: PNG ▾" {
		t.Fatalf("status %q", got)
	}

	d.runLine("Filter EXT=md")
	save("png")
	if !u.dlg.IsOpen() || !strings.Contains(u.dlg.Error(), `"PNG" exists already`) {
		t.Fatalf("name in use: open %v, hint %q", u.dlg.IsOpen(), u.dlg.Error())
	}
	if ps := savedFilterPresets(t, u); filterText(ps[0].f) != "SIZE=>1KB EXT=png" {
		t.Fatalf("replaced without asking %+v", ps)
	}
	d.key(key.NameReturn, 0)
	d.frame()
	d.settle()
	if ps := savedFilterPresets(t, u); len(ps) != 1 || ps[0].name != "png" || filterText(ps[0].f) != "EXT=md" || u.dlg.IsOpen() {
		t.Fatalf("replaced %+v, open %v", ps, u.dlg.IsOpen())
	}

	reloadFilters(t, u, filtersExample)
	d.runLine("Filter PRESET=photos")
	if u.lastFilterPreset != "Photos" {
		t.Fatalf("applied: last %q", u.lastFilterPreset)
	}
	runFilterLine(t, d, "FilterPreset SAVE")
	d.dialogIs("Save as named filter")
	if got := u.dlg.InputText(); got != "Photos" {
		t.Fatalf("offered %q", got)
	}
	u.dlg.Close()
	d.frame()

	reloadFilters(t, u, `{"version": 1, "filters": "x"}`)
	u.dlg.Close()
	d.frame()
	for _, line := range []string{"FilterPreset SAVE", "FilterPreset RENAME=Photos", "FilterPreset DELETE=Photos"} {
		if !u.commandDisabled(x, line) {
			t.Fatalf("%s is not greyed while the file cannot be read", line)
		}
	}
	if err := u.runCommandOn(d.gtx(), x, "FilterPreset SAVE", nil); err == nil {
		t.Fatal("SAVE runs while the file cannot be read")
	}
	if u.dlg.IsOpen() {
		t.Fatalf("SAVE while the file cannot be read: dialog %q", u.dlg.Title)
	}
}

// Renaming checks the name at the field (a name in use is a hint) and the
// name offered for saving follows; deleting asks with Cancel first; tabs
// keep their filter; an unknown named filter is greyed.
func TestFilterPresetRenameDelete(t *testing.T) {
	d := filterPresetsDriver(t, filtersExample)
	u, l := d.u, d.u.lister()
	x := cmdTarget{p: u.pane(u.ws.Active)}
	names := func() []string {
		t.Helper()
		var out []string
		for _, p := range savedFilterPresets(t, u) {
			out = append(out, p.name)
		}
		return out
	}
	for _, line := range []string{"FilterPreset RENAME=Nope", "FilterPreset DELETE=Nope"} {
		if !u.commandDisabled(x, line) {
			t.Fatalf("%s is not greyed", line)
		}
	}
	if u.commandDisabled(x, "FilterPreset RENAME=photos") || u.commandDisabled(x, `FilterPreset DELETE="THIS WEEK"`) {
		t.Fatal("known filters are greyed")
	}
	if err := u.runCommandOn(d.gtx(), x, "FilterPreset SAVE RENAME=Photos", nil); err == nil {
		t.Fatal("SAVE and RENAME together are accepted")
	}

	d.runLine("Filter PRESET=Photos")
	runFilterLine(t, d, "FilterPreset RENAME=photos")
	d.dialogIs("Rename named filter")
	d.key("A", key.ModShortcut)
	d.typeText("this week")
	d.key(key.NameReturn, 0)
	d.frame()
	if !u.dlg.IsOpen() || !strings.Contains(u.dlg.Error(), `"This week" exists already`) {
		t.Fatalf("name in use: open %v, hint %q", u.dlg.IsOpen(), u.dlg.Error())
	}
	d.key("A", key.ModShortcut)
	d.answer("Rename named filter", "Images", 0)
	if got := names(); !slices.Equal(got, []string{"Images", "This week"}) || u.lastFilterPreset != "Images" || u.dlg.IsOpen() {
		t.Fatalf("renamed %v, last %q, open %v", got, u.lastFilterPreset, u.dlg.IsOpen())
	}
	if got := u.filterStatus(l.AdvFilter()); got != "Filter: Images ▾" {
		t.Fatalf("status after renaming %q", got)
	}

	runFilterLine(t, d, "FilterPreset DELETE=images")
	d.answer("Delete named filter", "", 0) // Cancel first
	if got := filterPresetNames(u); len(got) != 2 {
		t.Fatalf("deleted on cancel %v", got)
	}
	runFilterLine(t, d, "FilterPreset DELETE=images")
	d.dialogIs("Delete named filter")
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.frame()
	if got := names(); !slices.Equal(got, []string{"This week"}) || u.lastFilterPreset != "" {
		t.Fatalf("delete %v, last %q", got, u.lastFilterPreset)
	}
	if got := filterText(l.AdvFilter()); got != "SIZE=>100KB EXT=jpg,jpeg,png" {
		t.Fatalf("the tab lost its filter: %q", got)
	}
	if got := u.filterStatus(l.AdvFilter()); got != "Filter: SIZE=>100KB EXT=jpg,jpeg,png ▾" {
		t.Fatalf("status after deleting %q", got)
	}
	runFilterLine(t, d, `FilterPreset DELETE="This week"`)
	d.dialogIs("Delete named filter")
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.frame()
	if got := names(); len(got) != 0 { // the file passes the schema without filters too
		t.Fatalf("delete the last %v", got)
	}
}

// Reading back a file this window wrote does not take it for a change from
// outside: a later state is kept.
func TestFilterPresetsOwnWrite(t *testing.T) {
	d := filterPresetsDriver(t, filtersExample)
	u := d.u
	ps := slices.Clone(u.filterPresets)
	u.setFilterPresets(ps[:1])
	u.filterPresetsSaver.wait()
	first := readFilterPresetsFile()
	u.setFilterPresets(slices.Clone(ps))
	u.reloadFilterPresets(first)
	if got := filterPresetNames(u); !slices.Equal(got, []string{"Photos", "This week"}) {
		t.Fatalf("an own earlier write was applied: %v", got)
	}
	u.filterPresetsSaver.wait()
}

// The schema takes the example and every criterion; what DuxNav refuses
// and the schema can tell, the schema rejects.
func TestFiltersSchema(t *testing.T) {
	sch := compileSchema(t, filtersSchema())
	all := filterOf("All", "NAME", "re:^a", "EXT", "jpg", "SIZE", "1MB..", "MODIFIED", "<7d", "CREATED", ">1y", "ATTR", "+h -r", "SHOW", "folders")
	for _, f := range []string{filtersExample, filtersWith(t), filtersWith(t, all)} {
		if err := validate(t, sch, f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
		if err := filtersProblem(t, f); err != nil {
			t.Errorf("%s: DuxNav reports %v", f, err)
		}
	}
	if got := len(filtersSchema().Definitions["filter"].Properties["filter"].Properties); got != len(app.FilterKeys) {
		t.Errorf("the schema has %d criteria, want %d", got, len(app.FilterKeys))
	}
	for _, f := range []string{
		`{"version": 1, "filters": [], "filter": []}`,
		filtersWith(t, obj{"name": "P", "filtr": obj{"EXT": "a"}}),
		filtersWith(t, filterOf("P", "EXTENSION", "a")),
		filtersWith(t, filterOf("P", "SHOW", "dirs")),
		filtersWith(t, filterOf("P", "EXT", " ")),
		filtersWith(t, filterOf(" ", "EXT", "md")),
		filtersWith(t, obj{"filter": obj{"EXT": "md"}}),
		filtersWith(t, obj{"name": "P"}),
		filtersWith(t, obj{"name": "P", "filter": obj{"SIZE": 1}}),
	} {
		if err := validate(t, sch, f); err == nil {
			t.Errorf("%s is valid", f)
		}
		if err := filtersProblem(t, f); err == nil {
			t.Errorf("%s: DuxNav reports nothing", f)
		}
	}
}
