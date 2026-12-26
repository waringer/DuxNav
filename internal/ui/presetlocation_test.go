package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/app"
)

// presetNamesIn returns the presets the folder menu of the active pane
// offers to apply.
func presetNamesIn(t *testing.T, d *uiDriver) []string {
	t.Helper()
	var b menuBuilder
	d.u.folderMenu(&b, d.u.pane(d.u.ws.Active))
	for _, it := range b.items {
		if it.Label != "Presets" || it.Sub == nil {
			continue
		}
		var out []string
		for _, s := range it.Sub.Items[1:] {
			if s.Separator {
				continue
			}
			if s.Sub != nil { // Rename, Delete
				break
			}
			out = append(out, s.Label)
		}
		return out
	}
	t.Fatal("no presets submenu")
	return nil
}

// TestPresetThisPC: a preset saved in This PC is for This PC: it keeps the
// columns of the drives, applies to the view shared by all tabs there and
// is offered only there; a preset for folders cannot be applied there.
func TestPresetThisPC(t *testing.T) {
	presetDir(t, `{"version": 1, "presets": [
		{"name": "F", "columns": [{"id": "name"}, {"id": "modified"}], "sort": [{"by": "modified"}]}
	]}`)
	d := newDriver(t)
	u := d.u
	home := t.TempDir()
	u.Start(nil, home)
	d.settle()
	readPresets(t, u)
	u.lister().Navigate(app.ThisPC)
	d.settle()
	u.ws.AddTab(0, app.ThisPC, 0, false) // a second tab there, not current
	d.settle()
	x := cmdTarget{p: u.pane(0)}
	if !u.commandDisabled(x, "Preset APPLY=F") || u.commandDisabled(x, "Preset SAVE") {
		t.Fatal("folder preset applicable in This PC, or saving off")
	}

	vp := presetOf("D", u.pane(0))
	if vp.Location != "thisPC" || !slices.ContainsFunc(vp.Columns, func(c presetColumn) bool { return c.ID == idFree }) {
		t.Fatalf("saved %+v", vp)
	}
	if err := checkPreset(vp); err != nil {
		t.Fatal(err)
	}
	vp.Sort = []presetSort{{By: "free", Desc: true}}
	vp.Fill = idFree
	u.setPresets(append(u.presets, vp))
	u.presetsSaver.wait()

	d.runLine("Column HIDE=fs")
	d.runLine("Set SORT=name")
	d.settle()
	d.runLine("Preset APPLY=D")
	d.settle()
	want := []string{idName, idType, idTotal, idFree, idUsed, idFS}
	if got := colIDs(d.tv().list.Columns); !slices.Equal(got, want) || u.lister().Sort != (app.SortSpec{Key: app.ByFree, Desc: true}) || fillOf(d.tv().list.Columns) != idFree {
		t.Fatalf("applied: columns %v, sort %+v, fill %q", got, u.lister().Sort, fillOf(d.tv().list.Columns))
	}
	if got := presetNamesIn(t, d); !slices.Equal(got, []string{"D"}) {
		t.Fatalf("menu in This PC %q", got)
	}
	// The other tab in This PC shows the same columns and sort.
	if u.drives.sort != (app.SortSpec{Key: app.ByFree, Desc: true}) {
		t.Fatalf("shared sort %+v", u.drives.sort)
	}
	u.ws.SelectTab(0, 1)
	d.settle()
	if got := colIDs(d.tv().list.Columns); !slices.Equal(got, want) || u.lister().Sort.Key != app.ByFree || fillOf(d.tv().list.Columns) != idFree {
		t.Fatalf("other tab: columns %v, sort %+v, fill %q", got, u.lister().Sort, fillOf(d.tv().list.Columns))
	}

	// In a folder: only the folder preset.
	u.lister().Navigate(home)
	d.settle()
	x = cmdTarget{p: u.pane(0)}
	if !u.commandDisabled(x, "Preset APPLY=D") || u.commandDisabled(x, "Preset APPLY=F") {
		t.Fatal("presets in a folder")
	}
	// The command line says what the preset is for.
	if err := d.runOn("Preset APPLY=D"); err == nil || !strings.Contains(err.Error(), `the preset "D" is for This PC`) {
		t.Fatalf("applied in a folder: %v", err)
	}
	if got := presetNamesIn(t, d); !slices.Equal(got, []string{"F"}) {
		t.Fatalf("menu in a folder %q", got)
	}
}

// TestPresetBinAndSearch: presets saved in the recycle bin and in search
// results keep their columns and sort and apply there only.
func TestPresetBinAndSearch(t *testing.T) {
	if !hasRecycleBin {
		t.Skip("no recycle bin on this platform")
	}
	fakeBin(t, `C:\docs\a.txt`, `D:\other\b.txt`)
	root := searchRoot(t)
	d := searchDriver(t, root)
	u := d.u
	presetDir(t, `{"version": 1, "presets": [
		{"name": "Bin", "location": "recycleBin", "columns": [{"id": "name"}, {"id": "deleted", "width": 200}, {"id": "origin"}], "sort": [{"by": "origin"}], "group": "deleted"},
		{"name": "Found", "location": "search", "columns": [{"id": "name"}, {"id": "folder"}, {"id": "ext"}], "sort": [{"by": "ext", "desc": true}]},
		{"name": "F", "view": "list"}
	]}`)
	readPresets(t, u)

	d.runLine("Go RECYCLEBIN")
	d.settle()
	x := cmdTarget{p: u.pane(u.ws.Active)}
	if u.commandDisabled(x, "Preset APPLY=Bin") || !u.commandDisabled(x, "Preset APPLY=Found") || !u.commandDisabled(x, "Preset APPLY=F") || u.commandDisabled(x, "Preset SAVE") {
		t.Fatal("enabled in the bin")
	}
	d.runLine("Preset APPLY=Bin")
	d.settle()
	cs := d.tv().list.Columns
	if got := colIDs(cs); !slices.Equal(got, []string{idName, idDeleted, idOrigin}) || cs[1].Width != 200 || u.lister().Sort != (app.SortSpec{Key: app.ByOrigin, Group: app.GroupBy(app.ByDeleted)}) {
		t.Fatalf("bin: columns %v, sort %+v", got, u.lister().Sort)
	}
	if u.bin.sort != u.lister().Sort || !slices.Equal(colIDs(u.bin.cols), colIDs(cs)) {
		t.Fatal("shared view of the bin not changed")
	}
	if vp := presetOf("B2", u.pane(u.ws.Active)); vp.Location != "recycleBin" || checkPreset(vp) != nil {
		t.Fatalf("saved in the bin %+v", vp)
	}
	if got := presetNamesIn(t, d); !slices.Equal(got, []string{"Bin"}) {
		t.Fatalf("menu in the bin %q", got)
	}

	d.runLine("Go BACK")
	d.settle()
	if err := d.runOn("Search *.txt"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	x = cmdTarget{p: u.pane(u.ws.Active)}
	if u.commandDisabled(x, "Preset APPLY=Found") || !u.commandDisabled(x, "Preset APPLY=Bin") {
		t.Fatal("enabled in search results")
	}
	d.runLine("Preset APPLY=Found")
	d.settle()
	if got := colIDs(d.tv().list.Columns); !slices.Equal(got, []string{idName, idFolder, idExt}) || u.lister().Sort != (app.SortSpec{Key: app.ByExt, Desc: true}) {
		t.Fatalf("search: columns %v, sort %+v", got, u.lister().Sort)
	}
	if vp := presetOf("S2", u.pane(u.ws.Active)); vp.Location != "search" || checkPreset(vp) != nil {
		t.Fatalf("saved in search results %+v", vp)
	}
}

// TestPresetFill: a preset keeps the column filling the width, or none;
// applied, it sets it. Without fill (older presets) the tab keeps its own
// if the preset shows it.
func TestPresetFill(t *testing.T) {
	presetDir(t, `{"version": 1, "presets": [
		{"name": "Old", "columns": [{"id": "name"}, {"id": "size"}]}
	]}`)
	d := newFileDriver(t, "a")
	u := d.u
	readPresets(t, u)
	fill := func() string { t.Helper(); return fillOf(d.tv().list.Columns) }

	d.runLine("Column FILL=size")
	vp := presetOf("Size", u.pane(u.ws.Active))
	if vp.Fill != idSize || checkPreset(vp) != nil {
		t.Fatalf("saved %+v", vp)
	}
	if presetParts(vp, true, false, true, true).Fill != "" {
		t.Fatal("fill kept without columns")
	}
	d.runLine("Column FILL=NONE")
	none := presetOf("None", u.pane(u.ws.Active))
	if none.Fill != presetNoFill {
		t.Fatalf("saved without fill %+v", none)
	}
	u.setPresets(append(u.presets, vp, none))
	u.presetsSaver.wait()

	d.runLine("Column RESET")
	if fill() != idName {
		t.Fatalf("after reset %q", fill())
	}
	d.runLine("Preset APPLY=Size")
	d.frame()
	if fill() != idSize {
		t.Fatalf("applied Size: %q fills", fill())
	}
	d.runLine("Preset APPLY=None")
	d.frame()
	if fill() != "" {
		t.Fatalf("applied None: %q fills", fill())
	}
	// Without fill: the tab's own stays, if the preset shows it.
	d.runLine("Column FILL=size")
	d.runLine("Preset APPLY=Old")
	d.frame()
	if fill() != idSize {
		t.Fatalf("applied Old: %q fills", fill())
	}

	for _, c := range []struct {
		vp viewPreset
		ok bool
	}{
		{viewPreset{View: "list", Fill: presetNoFill}, false},
		{viewPreset{Columns: []presetColumn{{ID: idSize}}, Fill: idExt}, false},
		{viewPreset{Columns: []presetColumn{{ID: idSize}}, Fill: idName}, true},
		{viewPreset{Columns: []presetColumn{{ID: idSize}}, Fill: "nope"}, false},
		{viewPreset{Location: "thisPC", Columns: []presetColumn{{ID: idFree}}, Fill: idFree}, true},
	} {
		if err := checkPreset(c.vp); (err == nil) != c.ok {
			t.Errorf("%+v: %v", c.vp, err)
		}
	}
}
