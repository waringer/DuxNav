package ui

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// copiedToolbars returns toolbars.json as version 1 wrote it, with a copy of
// the default buttons of that time (testdata/toolbars-v1.json, M10d1), after
// change (nil: none).
func copiedToolbars(t *testing.T, change func(m map[string]any, bars []map[string]any)) string {
	t.Helper()
	data, err := os.ReadFile("testdata/toolbars-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	var bars []map[string]any
	for _, b := range m["toolbars"].([]any) {
		bars = append(bars, b.(map[string]any))
	}
	if change != nil {
		change(m, bars)
	}
	if data, err = json.Marshal(m); err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// dropPower removes "Power" from the menu View of toolbar View, which gives
// its default buttons before M10d1.
func dropPower(t *testing.T, view map[string]any) {
	t.Helper()
	for _, b := range view["buttons"].([]any) {
		bt := b.(map[string]any)
		if bt["tip"] != "View" {
			continue
		}
		items := bt["menu"].([]any)
		n := len(items)
		items = slices.DeleteFunc(items, func(it any) bool { return it.(map[string]any)["text"] == "Power" })
		if len(items) != n-1 {
			t.Fatal("no item Power")
		}
		bt["menu"] = items
		return
	}
	t.Fatal("no button View")
}

// savedBars returns the fields of the toolbars of a saved toolbars.json.
func savedBars(t *testing.T, u *Window) []map[string]json.RawMessage {
	t.Helper()
	var bars []map[string]json.RawMessage
	if err := json.Unmarshal(savedToolbars(t, u)["toolbars"], &bars); err != nil {
		t.Fatal(err)
	}
	return bars
}

// refersTo reports whether a saved toolbar only refers to default toolbar
// name.
func refersTo(tb map[string]json.RawMessage, name string) bool {
	_, buttons := tb["buttons"]
	return string(tb["default"]) == `"`+name+`"` && !buttons
}

// TestToolbarFollowSaved: a moved or renamed default toolbar is saved
// without its buttons and read back alike; one with changed buttons is saved
// with them, until they are as the default again.
func TestToolbarFollowSaved(t *testing.T) {
	d := toolPanelDriver(t, "")
	u := d.u
	st := &u.toolbarsState
	d.openToolPanel()
	if _, ok := st.placeBar(1, barPlace{ref: 0, placed: true, offset: 300}); !ok {
		t.Fatal("not moved")
	}
	i := slices.IndexFunc(st.bars, func(tb toolbarState) bool { return tb.name == "View" })
	st.bars[i].name = "Mine"
	u.toolStructChanged()
	bars := savedBars(t, u)
	for k, tb := range bars {
		want := strings.ToLower(st.bars[k].name)
		if k == i {
			want = "view"
		}
		if !refersTo(tb, want) {
			t.Errorf("toolbar %d saved as %v", k, tb)
		}
	}
	if string(bars[i]["offset"]) != "300" {
		t.Errorf("offset %s", bars[i]["offset"])
	}
	defs, _, ps := loadToolbars()
	if len(ps) != 0 || !reflect.DeepEqual(defs, st.defs()) {
		t.Errorf("read back differs: %v", ps)
	}

	all := st.bars[i].buttons
	st.bars[i].buttons = slices.Clone(all[1:])
	u.toolStructChanged()
	bars = savedBars(t, u)
	if bars[i]["default"] != nil || len(savedButtons(t, savedToolbars(t, u), i)) != len(all)-1 {
		t.Errorf("changed toolbar saved with default %s", bars[i]["default"])
	}
	if !refersTo(bars[0], "files") {
		t.Errorf("Files saved as %v", bars[0])
	}
	st.bars[i].buttons = all
	u.toolStructChanged()
	if tb := savedBars(t, u)[i]; !refersTo(tb, "view") {
		t.Errorf("restored toolbar saved as %v", tb)
	}
}

// TestToolbarFollowEmpty: a toolbar without buttons keeps the empty list.
func TestToolbarFollowEmpty(t *testing.T) {
	st := toolbarsState{bars: []toolbarState{{name: "Empty"}}}
	data, err := json.Marshal(st.doc()["toolbars"])
	if err != nil || string(data) != `[{"name":"Empty","buttons":[]}]` {
		t.Errorf("%s %v", data, err)
	}
}

// TestToolbarFollowRead: "default" gives the default buttons of today at the
// place in the file; it does not go with buttons or another name.
func TestToolbarFollowRead(t *testing.T) {
	useToolbarsFile(t, `{"version": 2, "toolbars": [
		{"name": "V", "default": "view", "position": "bottom", "offset": 7, "hidden": true},
		{"name": "Both", "default": "view", "buttons": []},
		{"name": "Other", "default": "nope"},
		{"name": "None", "default": ""}]}`)
	defs, st, ps := loadToolbars()
	off := 7
	want := []toolbarDef{{Name: "V", Hidden: true, Position: posBottom, Offset: &off, Buttons: defaultViewBar()}}
	if !reflect.DeepEqual(defs, want) || !reflect.DeepEqual(st.defs(), want) {
		t.Errorf("read %+v", defs)
	}
	if st.errCount() != 3 || len(ps) != 1 {
		t.Fatalf("%d errors, %q", st.errCount(), ps)
	}
	for _, s := range []string{"toolbar 2: default or buttons, not both", `toolbar 3: unknown default toolbar "nope" (files, view, tools)`, `toolbar 4: unknown default toolbar ""`} {
		if !strings.Contains(errText(ps[0]), s) {
			t.Errorf("%q lacks %q", ps[0], s)
		}
	}
	data, _ := json.Marshal(st.doc()["toolbars"])
	if !strings.Contains(string(data), `"nope"`) {
		t.Errorf("bad toolbar not kept: %s", data)
	}
}

// TestToolbarFollowOldFile: an unchanged copy of the default buttons in a
// file of version 1 follows the default at its place, also the copy from
// before M10d1; a changed copy stays, and so does any list in version 2.
func TestToolbarFollowOldFile(t *testing.T) {
	load := func(change func(m map[string]any, bars []map[string]any)) []toolbarDef {
		t.Helper()
		useToolbarsFile(t, copiedToolbars(t, change))
		defs, _, ps := loadToolbars()
		if len(ps) != 0 || len(defs) != 3 {
			t.Fatalf("%d toolbars, %q", len(defs), ps)
		}
		return defs
	}
	follows := func(what string, defs []toolbarDef) {
		t.Helper()
		for i, def := range defaultToolbars() {
			if !reflect.DeepEqual(defs[i].Buttons, def.Buttons) {
				t.Errorf("%s: %s does not follow", what, def.Name)
			}
		}
	}
	follows("M10d1", load(nil))
	defs := load(func(_ map[string]any, bars []map[string]any) {
		dropPower(t, bars[1])
		bars[1]["offset"] = 737
	})
	follows("before M10d1", defs)
	if defs[1].Offset == nil || *defs[1].Offset != 737 {
		t.Errorf("offset %v", defs[1].Offset)
	}
	// The migration itself, whatever the defaults of today are.
	var m map[string]any
	if err := json.Unmarshal([]byte(copiedToolbars(t, nil)), &m); err != nil {
		t.Fatal(err)
	}
	if err := referToDefaults(m); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"files", "view", "tools"} {
		if tb := m["toolbars"].([]any)[i].(map[string]any); tb["default"] != want || tb["buttons"] != nil {
			t.Errorf("toolbar %d: default %v", i, tb["default"])
		}
	}

	var left int // not of the defaults of today
	defs = load(func(_ map[string]any, bars []map[string]any) {
		bs := bars[1]["buttons"].([]any)[1:]
		bars[1]["buttons"], left = bs, len(bs)
	})
	if n := len(defs[1].Buttons); n != left {
		t.Errorf("changed copy: %d buttons", n)
	}
	defs = load(func(m map[string]any, bars []map[string]any) {
		m["version"] = 2
		dropPower(t, bars[1])
	})
	if reflect.DeepEqual(defs[1].Buttons, defaultViewBar()) {
		t.Error("version 2 without Power has it again")
	}
}

// TestToolbarMigrateOdd: the migration leaves what it cannot read.
func TestToolbarMigrateOdd(t *testing.T) {
	for _, s := range []string{`{}`, `{"toolbars": 1}`, `{"toolbars": [1, null, {}, {"buttons": 3}, {"buttons": []}]}`} {
		var m, want map[string]any
		json.Unmarshal([]byte(s), &m)
		json.Unmarshal([]byte(s), &want)
		if err := referToDefaults(m); err != nil || !reflect.DeepEqual(m, want) {
			t.Errorf("%s: %v %v", s, m, err)
		}
	}
}
