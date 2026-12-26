package ui

import (
	"image"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// presetDir points the configuration to a new directory with presets.json
// holding body ("" none) and returns the directory.
func presetDir(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	if body != "" {
		if err := os.WriteFile(filepath.Join(dir, presetsFile), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// readPresets reads presets.json into u, as loadSettings does at the start
// (the test drivers do not).
func readPresets(t *testing.T, u *Window) {
	t.Helper()
	if u.presets, u.presetsErr = loadPresets(); u.presetsErr != nil {
		t.Fatal(u.presetsErr)
	}
}

// TestPresetFile: presets.json is read strictly: a preset that cannot be
// used makes the file unusable, with the reason.
func TestPresetFile(t *testing.T) {
	presetDir(t, `{"$schema": "./schemas/presets.schema.json", "version": 1, "presets": [
		{"name": "b", "sort": [{"by": "size", "desc": true}, {"by": "name"}]},
		{"name": "A", "view": "large", "columns": [{"id": "name", "width": 300}, {"id": "modified"}]},
		{"name": "H", "view": "huge"},
	]}`)
	ps, err := loadPresets()
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 3 || ps[0].Name != "A" || ps[1].Name != "b" || ps[2].View != "huge" || len(ps[1].Sort) != 2 || ps[0].Columns[0].Width != 300 {
		t.Fatalf("presets %+v", ps)
	}

	for body, want := range map[string]string{
		`{"name": "x", "view": "giant"}`:                                                  `unknown view "giant"`,
		`{"name": "x", "sort": [{"by": "colour"}]}`:                                       `unknown sort "colour"`,
		`{"name": "x", "columns": [{"id": "nope"}]}`:                                      `unknown column "nope"`,
		`{"name": "x", "columns": [{"id": "size"}, {"id": "size"}]}`:                      `"size" is given twice`,
		`{"name": "x", "columns": [{"id": "size", "width": -1}]}`:                         "negative width",
		`{"name": "x", "sort": [{"by": "name"}, {"by": "name"}]}`:                         `"name" is given twice`,
		`{"name": "x", "sort": [{"by":"name"},{"by":"size"},{"by":"type"},{"by":"ext"}]}`: "4 sort levels, at most 3",
		`{"name": "x", "veiw": "list"}`:                                                   `preset 1: json: unknown field "veiw"`,
		`{"name": "x", "columns": [{"id": "size", "widht": 3}]}`:                          `unknown field "widht"`,
		`{"name": "x"}`:    "no view, columns, sort or group",
		`{"view": "list"}`: "preset 1: the name is missing",
		`{"name": "x", "view": "list"}, {"name": "X", "view": "list"}`: `"X": the name is used twice`,
		`{"name": "x", "group": "colour"}`:                             `unknown group "colour" for folders`,
		`{"name": "x", "group": "origin"}`:                             `unknown group "origin" for folders`,
		`{"name": "x", "location": "thisPC", "group": "size"}`:         `unknown group "size" for This PC`,
	} {
		presetDir(t, `{"version": 1, "presets": [`+body+`]}`)
		if _, err := loadPresets(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", body, err, want)
		}
	}

	// The top level is strict too.
	presetDir(t, `{"version": 1, "presets": [], "preset": []}`)
	if _, err := loadPresets(); err == nil || !strings.Contains(err.Error(), `unknown field "preset"`) {
		t.Errorf("top level: %v", err)
	}

	presetDir(t, "")
	if ps, err := loadPresets(); err != nil || ps != nil {
		t.Fatalf("no file: %v %v", ps, err)
	}
}

// TestPresetApply: Preset APPLY sets the parts of the preset on the tab it
// is run for, no other tab; the parts it lacks stay.
func TestPresetApply(t *testing.T) {
	presetDir(t, `{"version": 1, "presets": [
		{"name": "Photos", "view": "large",
		 "columns": [{"id": "modified", "width": 140}, {"id": "name", "width": 300}, {"id": "ext"}],
		 "sort": [{"by": "modified", "desc": true}, {"by": "name"}]},
		{"name": "By size", "sort": [{"by": "size", "desc": true}]}
	]}`)
	d := newFileDriver(t, "a")
	u := d.u
	readPresets(t, u)
	ws := u.ws
	ws.AddTab(0, ws.Panes[0].Lister().Path, -1, false) // a second tab, not current
	d.settle()
	cur, other := ws.Panes[0].Tabs[0], ws.Panes[0].Tabs[1]
	x := cmdTarget{p: u.tabParts(0, other)}
	run := func(line string) {
		t.Helper()
		if err := u.runCommandOn(d.gtx(), x, line, nil); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		d.settle()
	}
	ids := func(l *app.Lister) (out []string) {
		for _, c := range u.view(l).list.Columns {
			out = append(out, c.ID)
		}
		return out
	}

	curCols := ids(cur)
	run("Preset APPLY=photos")
	cols := u.view(other).list.Columns
	want := app.SortOf([]app.SortLevel{{Key: app.ByModified, Desc: true}, {Key: app.ByName}})
	if other.View != app.ViewLargeIcons || other.Sort != want ||
		!slices.Equal(ids(other), []string{idName, idModified, idExt}) || cols[0].Width != 300 || cols[1].Width != 140 {
		t.Fatalf("applied: view %v, sort %+v, columns %v", other.View, other.Sort, ids(other))
	}
	if cur.View != app.ViewDetails || cur.Sort != (app.SortSpec{}) || !slices.Equal(ids(cur), curCols) {
		t.Fatal("another tab changed")
	}

	// Only the sort: view and columns stay.
	run(`Preset APPLY="By size"`)
	if other.View != app.ViewLargeIcons || other.Sort != (app.SortSpec{Key: app.BySize, Desc: true}) ||
		!slices.Equal(ids(other), []string{idName, idModified, idExt}) {
		t.Fatalf("sort only: view %v, sort %+v, columns %v", other.View, other.Sort, ids(other))
	}

	if !u.commandDisabled(x, "Preset APPLY=Nope") || u.commandDisabled(x, "Preset APPLY=PHOTOS") || u.commandDisabled(x, "Preset SAVE") {
		t.Fatal("enabled")
	}
	// While presets.json cannot be read, the presets kept can be applied,
	// but nothing can be changed.
	u.presetsErr = os.ErrPermission
	if u.commandDisabled(x, "Preset APPLY=Photos") {
		t.Fatal("applying is grey while presets.json cannot be read")
	}
	for _, line := range []string{"Preset SAVE", "Preset RENAME=Photos", "Preset DELETE=Photos"} {
		if !u.commandDisabled(x, line) {
			t.Fatalf("%s is not grey while presets.json cannot be read", line)
		}
	}
}

// TestPresetSave: Preset SAVE asks for a name and saves the view, the
// columns and the sort of its tab; the same name replaces, an empty one is
// refused at the field.
func TestPresetSave(t *testing.T) {
	presetDir(t, "")
	d := newFileDriver(t, "a")
	u := d.u
	ws := u.ws
	ws.AddTab(0, ws.Panes[0].Lister().Path, -1, false)
	d.settle()
	tab := ws.Panes[0].Tabs[1]
	tab.SetView(app.ViewList)
	tab.SetSortSpec(app.SortOf([]app.SortLevel{{Key: app.ByExt}, {Key: app.BySize, Desc: true}}))
	tv := u.view(tab)
	tv.list.Columns = setColumnShown(tv.list.Columns, idExt, true)
	tv.list.Columns[0].Width = 250
	x := cmdTarget{p: u.tabParts(0, tab)}
	save := func(name string) {
		t.Helper()
		if err := u.runCommandOn(d.gtx(), x, "Preset SAVE", nil); err != nil {
			t.Fatal(err)
		}
		d.frame()
		d.dialogIs("Save as preset")
		d.key("A", key.ModShortcut)
		d.answer("Save as preset", name, 0)
	}
	saved := func() []viewPreset {
		t.Helper()
		u.presetsSaver.wait()
		ps, err := loadPresets()
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(ps, u.presets) {
			t.Fatalf("file %+v, memory %+v", ps, u.presets)
		}
		return ps
	}

	save("Code")
	ps := saved()
	if len(ps) != 1 || ps[0].Name != "Code" || ps[0].View != "list" ||
		!reflect.DeepEqual(ps[0].Sort, []presetSort{{By: "ext"}, {By: "size", Desc: true}}) ||
		ps[0].Columns[0] != (presetColumn{ID: idName, Width: 250}) || len(ps[0].Columns) != len(tv.list.Columns) {
		t.Fatalf("saved %+v", ps)
	}

	// The same name in other case: a warning at the field first, nothing
	// saved; changing the text and back warns again; saving again with the
	// warning shown replaces.
	tab.SetView(app.ViewIcons)
	warned := func(when string) {
		t.Helper()
		if !u.dlg.IsOpen() || !strings.Contains(u.dlg.Error(), `"Code" exists already`) {
			t.Fatalf("%s: open %v, error %q", when, u.dlg.IsOpen(), u.dlg.Error())
		}
		if ps := saved(); ps[0].Name != "Code" || ps[0].View != "list" {
			t.Fatalf("%s: replaced without asking %+v", when, ps)
		}
	}
	save("CODE")
	warned("first save")
	d.typeText("X")
	d.key(key.NameDeleteBackward, 0)
	d.key(key.NameReturn, 0)
	d.frame()
	warned("text changed")
	d.key(key.NameReturn, 0)
	d.frame()
	d.settle()
	if ps := saved(); len(ps) != 1 || ps[0].Name != "CODE" || ps[0].View != "medium" || u.dlg.IsOpen() {
		t.Fatalf("replaced %+v, open %v", ps, u.dlg.IsOpen())
	}

	// An empty name: a hint at the field, the dialog stays open.
	if err := u.runCommandOn(d.gtx(), x, "Preset SAVE", nil); err != nil {
		t.Fatal(err)
	}
	d.frame()
	d.key("A", key.ModShortcut)
	d.key(key.NameDeleteBackward, 0)
	d.key(key.NameReturn, 0)
	d.frame()
	if !u.dlg.IsOpen() || u.dlg.Error() == "" {
		t.Fatalf("empty name: open %v, error %q", u.dlg.IsOpen(), u.dlg.Error())
	}
	d.key(key.NameEscape, 0)
	d.frame()
	if ps := saved(); len(ps) != 1 {
		t.Fatalf("after cancel %+v", ps)
	}

	// Parts: without Columns (Alt+C) the preset has view and sort only. No
	// part: a hint, the dialog stays open; ticking one clears the hint.
	if err := u.runCommandOn(d.gtx(), x, "Preset SAVE", nil); err != nil {
		t.Fatal(err)
	}
	d.frame()
	d.dialogIs("Save as preset")
	d.key("C", key.ModAlt)
	d.key("A", key.ModShortcut)
	d.answer("Save as preset", "NoCols", 0)
	ps = saved()
	if i := presetIndex(ps, "NoCols"); i < 0 || ps[i].View != "medium" || len(ps[i].Columns) != 0 || len(ps[i].Sort) != 2 {
		t.Fatalf("without columns %+v", ps)
	}
	if err := u.runCommandOn(d.gtx(), x, "Preset SAVE", nil); err != nil {
		t.Fatal(err)
	}
	d.frame()
	d.key("V", key.ModAlt)
	d.key("C", key.ModAlt)
	d.key("S", key.ModAlt)
	d.key("G", key.ModAlt)
	d.key("A", key.ModShortcut)
	d.typeText("None")
	d.key(key.NameReturn, 0)
	d.frame()
	if !u.dlg.IsOpen() || u.dlg.Error() != "Choose at least one part." {
		t.Fatalf("no part: open %v, error %q", u.dlg.IsOpen(), u.dlg.Error())
	}
	d.key("S", key.ModAlt)
	if u.dlg.Error() != "" {
		t.Fatalf("hint after ticking a part: %q", u.dlg.Error())
	}
	d.key(key.NameReturn, 0)
	d.frame()
	d.settle()
	ps = saved()
	if i := presetIndex(ps, "None"); i < 0 || ps[i].View != "" || len(ps[i].Columns) != 0 || len(ps[i].Sort) != 2 || ps[i].Group != "" || u.dlg.IsOpen() {
		t.Fatalf("sort only %+v, open %v", ps, u.dlg.IsOpen())
	}
}

// TestPresetRenameDelete: renaming checks the name at the field (a name in
// use is a hint, another case of the same is fine) and the name offered
// for saving follows; deleting asks with Cancel first; an unknown preset is
// greyed.
func TestPresetRenameDelete(t *testing.T) {
	presetDir(t, `{"version": 1, "presets": [{"name": "photos", "view": "large"}, {"name": "Code", "view": "list"}]}`)
	d := newFileDriver(t, "a")
	u := d.u
	readPresets(t, u)
	x := cmdTarget{p: u.tabParts(0, u.ws.Panes[0].Lister())}
	names := func() []string {
		t.Helper()
		u.presetsSaver.wait()
		ps, err := loadPresets()
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range ps {
			out = append(out, p.Name)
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
	for _, line := range []string{"Preset RENAME=Nope", "Preset DELETE=Nope"} {
		if !u.commandDisabled(x, line) {
			t.Fatalf("%s is not greyed", line)
		}
	}
	if u.commandDisabled(x, "Preset RENAME=Photos") || u.commandDisabled(x, "Preset DELETE=code") {
		t.Fatal("known presets are greyed")
	}

	u.lastPreset = "photos"
	run("Preset RENAME=photos")
	d.dialogIs("Rename preset")
	d.key("A", key.ModShortcut)
	d.typeText("CODE")
	d.key(key.NameReturn, 0)
	d.frame()
	if !u.dlg.IsOpen() || !strings.Contains(u.dlg.Error(), `"Code" exists already`) {
		t.Fatalf("name in use: open %v, hint %q", u.dlg.IsOpen(), u.dlg.Error())
	}
	d.key("A", key.ModShortcut)
	d.answer("Rename preset", "Photos", 0)
	if got := names(); !slices.Equal(got, []string{"Code", "Photos"}) || u.lastPreset != "Photos" || u.dlg.IsOpen() {
		t.Fatalf("renamed %v, last %q, open %v", got, u.lastPreset, u.dlg.IsOpen())
	}

	run("Preset DELETE=photos")
	d.answer("Delete preset", "", 0) // Cancel first
	if got := names(); len(got) != 2 {
		t.Fatalf("deleted on cancel %v", got)
	}
	run("Preset DELETE=photos")
	d.dialogIs("Delete preset")
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.frame()
	if got := names(); !slices.Equal(got, []string{"Code"}) || u.lastPreset != "" {
		t.Fatalf("delete %v, last %q", got, u.lastPreset)
	}
}

// TestPresetMenu: the submenu of the presets in the tab menu and the menu
// of the free area: saving, the presets to apply; while presets.json cannot
// be read, only saving (greyed) and why.
func TestPresetMenu(t *testing.T) {
	presetDir(t, `{"version": 1, "presets": [{"name": "b&w", "view": "list"}]}`)
	d := newFileDriver(t, "a")
	u := d.u
	readPresets(t, u)
	// sub returns the labels of the presets submenu in items ("-" a
	// separator, "~" in front of a greyed item).
	sub := func(where string, items []widget.MenuItem) []string {
		t.Helper()
		for _, it := range items {
			if it.Label == "Presets" && it.Sub != nil {
				var out []string
				for _, s := range it.Sub.Items {
					switch {
					case s.Separator:
						out = append(out, "-")
					case s.Disabled:
						out = append(out, "~"+s.Label)
					default:
						out = append(out, s.Label)
					}
				}
				return out
			}
		}
		t.Fatalf("%s: no presets submenu", where)
		return nil
	}
	tabMenu := func() []string {
		t.Helper()
		u.tabMenu(0, 0, image.Pt(50, 50))
		d.frame()
		defer u.menu.Close()
		return sub("tab menu", u.menu.Menu(0).Items)
	}
	folderMenu := func() []string {
		t.Helper()
		var b menuBuilder
		u.folderMenu(&b, u.pane(0))
		return sub("folder menu", b.items)
	}
	want := []string{"Save as preset…", "-", "b&w", "-", "Rename", "Delete"}
	if got := tabMenu(); !slices.Equal(got, want) {
		t.Fatalf("tab menu %q", got)
	}
	if got := folderMenu(); !slices.Equal(got, want) {
		t.Fatalf("folder menu %q", got)
	}
	// Rename and Delete list the presets.
	u.tabMenu(0, 0, image.Pt(50, 50))
	d.frame()
	for _, it := range u.menu.Menu(0).Items {
		if it.Label != "Presets" {
			continue
		}
		for _, s := range it.Sub.Items {
			if (s.Label == "Rename" || s.Label == "Delete") && (s.Sub == nil || len(s.Sub.Items) != 1 || s.Sub.Items[0].Label != "b&w" || s.Sub.Items[0].Disabled) {
				t.Fatalf("%s: %+v", s.Label, s.Sub)
			}
		}
	}
	u.menu.Close()
	// Unreadable: saving greyed, why, the presets kept to apply; no rename
	// or delete. Without presets (unreadable at the start) only why.
	u.presetsErr = os.ErrPermission
	want = []string{"~Save as preset…", "-", "~Presets cannot be read", "-", "b&w"}
	if got := tabMenu(); !slices.Equal(got, want) {
		t.Fatalf("unreadable %q", got)
	}
	u.presets = nil
	want = []string{"~Save as preset…", "-", "~Presets cannot be read"}
	if got := tabMenu(); !slices.Equal(got, want) {
		t.Fatalf("unreadable at the start %q", got)
	}
}

// TestPresetGroup (L1b5): a preset keeps the grouping or that there is none,
// and sets it when applied; without group the tab keeps its own.
func TestPresetGroup(t *testing.T) {
	presetDir(t, `{"version": 1, "presets": [
		{"name": "By type", "group": "type"},
		{"name": "Old", "view": "large", "sort": [{"by": "size"}]},
		{"name": "Flat", "view": "details", "group": "none"}
	]}`)
	d := newFileDriver(t, "a.txt", "b.jpg")
	u, l := d.u, d.u.lister()
	readPresets(t, u)
	is := func(when, groups string) {
		t.Helper()
		if got := d.groupLabels(); got != groups {
			t.Fatalf("%s: groups %q, want %q", when, got, groups)
		}
	}
	d.runLine(`Preset APPLY="By type"`)
	is("By type", "JPG File|TXT File")
	if vp := presetOf("x", u.pane(0)); vp.Group != "type" || checkPreset(vp) != nil {
		t.Fatalf("saved grouped %+v", vp)
	}
	d.runLine("Preset APPLY=Old")
	is("Old", "JPG File|TXT File")
	if l.Sort != (app.SortSpec{Key: app.BySize, Group: app.GroupBy(app.ByType)}) {
		t.Fatalf("Old: sort %+v", l.Sort)
	}
	d.runLine("Preset APPLY=Flat")
	is("Flat", "")
	if vp := presetOf("x", u.pane(0)); vp.Group != groupNone || checkPreset(vp) != nil {
		t.Fatalf("saved ungrouped %+v", vp)
	}

	// Alt+S leaves only the grouping to the preset besides view and columns.
	d.runLine("Set GROUP=ext")
	d.runLine("Preset SAVE")
	d.frame()
	d.dialogIs("Save as preset")
	d.key("S", key.ModAlt)
	d.key("A", key.ModShortcut)
	d.answer("Save as preset", "Ext", 0)
	u.presetsSaver.wait()
	ps, err := loadPresets()
	if err != nil {
		t.Fatal(err)
	}
	if i := presetIndex(ps, "Ext"); i < 0 || ps[i].Group != "ext" || ps[i].Sort != nil {
		t.Fatalf("saved %+v", ps)
	}
}
