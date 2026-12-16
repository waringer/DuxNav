package ui

import (
	"strings"
	"testing"

	"gioui.org/io/key"
)

// TestCmdCompleteValues: after KEY= the values the window knows are
// suggested: the options of a setting with next, prev and cycle (on, off
// and toggle for one of true and false), the names of presets, filters,
// rename presets, tab groups and toolbars, and the values of SHOW; a name
// with a space is quoted.
func TestCmdCompleteValues(t *testing.T) {
	d, _ := newDirDriver(t, "dir")
	u := d.u
	u.presets = []viewPreset{{Name: "Wide view"}, {Name: "Small"}}
	u.filterPresets = []filterPreset{{name: "Images"}}
	u.renamePresets = []renamePreset{{name: "Dates"}}
	u.groups, u.groupsErr = []TabGroup{{Name: "Work"}}, nil
	complete := func(line string) (texts, labels string) {
		c := u.completeCmd(line, len(line))
		var ts, ls []string
		for _, it := range c.Items {
			ts, ls = append(ts, it.Text), append(ls, it.Label)
		}
		return strings.Join(ts, "|"), strings.Join(ls, "|")
	}
	for line, want := range map[string]string{
		"Settings appearance.theme=":      "",
		"Settings lister.relativeDates=t": "true|toggle",
		"Preset APPLY=":                   "Wide view|Small",
		"Preset DELETE=w":                 "Wide view",
		"Filter PRESET=":                  "Images",
		"FilterPreset RENAME=":            "Images",
		"Rename PRESET=d":                 "Dates",
		"RenamePreset DELETE=":            "Dates",
		"TabGroup LOAD=":                  "Work",
		"Filter SHOW=f":                   "files|folders",
		"Search SHOW=":                    "all|files|folders",
		"Filter SIZE=":                    "",
	} {
		_, labels := complete(line)
		if line == "Settings appearance.theme=" {
			for _, v := range []string{"light", "dark", "next", "prev", "cycle"} {
				if !strings.Contains("|"+labels+"|", "|"+v+"|") {
					t.Errorf("%s: %q lacks %s", line, labels, v)
				}
			}
			continue
		}
		if labels != want {
			t.Errorf("%s: %q, want %q", line, labels, want)
		}
	}
	if texts, _ := complete(`Preset APPLY="Wi`); texts != `"Wide view" ` {
		t.Errorf("quoted name: %q", texts)
	}
	if texts, _ := complete("TabGroup LOAD="); texts != "Work " {
		t.Errorf("plain name: %q", texts)
	}

	// The command bar takes one with Tab.
	d.openBar()
	d.typeText("Preset APPLY=wi")
	d.frame()
	if labels, _ := d.compLabels(); strings.Join(labels, "|") != "Wide view" {
		t.Fatalf("bar: %v", labels)
	}
	d.key(key.NameTab, 0)
	d.frame()
	if txt := d.tv().cmdBar.Text(); txt != `Preset APPLY="Wide view" ` {
		t.Fatalf("bar after Tab: %q", txt)
	}
}

// TestCmdCompleteValuesPanels: the key panel and the toolbar editor
// suggest the same values as the command bar; the names of the toolbars
// read from toolbars.json.
func TestCmdCompleteValuesPanels(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	d.openPanel()
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.setText("Filter SHOW=")
	d.frame()
	if got, _ := d.cellLabels(); got != "all|files|folders" {
		t.Errorf("key panel: %q", got)
	}

	d = toolPanelDriver(t, panelToolbars)
	d.openToolPanel()
	d.toolCommandField("Split")
	d.setText("Filter SHOW=fo")
	if got, _ := d.toolLabels(); got != "folders" {
		t.Errorf("toolbar editor: %q", got)
	}
	if c := d.u.completeCmd("Toolbar NAME=m", len("Toolbar NAME=m")); len(c.Items) != 1 || c.Items[0].Label != "Main" {
		t.Errorf("toolbar names: %+v", c.Items)
	}
}
