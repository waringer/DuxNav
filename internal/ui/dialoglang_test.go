package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// dialogText checks that the open dialog has the text want.
func (d *uiDriver) dialogText(want string) {
	d.t.Helper()
	d.frame()
	if !d.u.dlg.IsOpen() || d.u.dlg.Text != want {
		d.t.Errorf("open %v, text %q, want %q", d.u.dlg.IsOpen(), d.u.dlg.Text, want)
	}
}

// checkDialogPseudo reports texts of the open dialog that are not
// translated and closes it. The names in it stay; "OK" is not looked at.
func (d *uiDriver) checkDialogPseudo(what string, names ...string) {
	d.t.Helper()
	d.frame()
	dlg := &d.u.dlg
	if !dlg.IsOpen() {
		d.t.Fatalf("%s: no dialog", what)
	}
	texts := []string{dlg.Title, dlg.Text}
	for _, o := range dlg.Options {
		texts = append(texts, o.Label)
	}
	for _, b := range dlg.Buttons {
		if b != "OK" {
			texts = append(texts, b)
		}
	}
	for _, s := range texts {
		if !isPseudo(s) {
			d.t.Errorf("%s: %q is not translated", what, s)
		}
	}
	for _, n := range names {
		if !strings.Contains(dlg.Text, n) {
			d.t.Errorf("%s: %q lacks %q", what, dlg.Text, n)
		}
	}
	d.closeDialog()
}

func (d *uiDriver) closeDialog() {
	d.key(key.NameEscape, 0)
	d.frame()
	if d.u.dlg.IsOpen() {
		d.t.Fatalf("dialog still open: %q", d.u.dlg.Text)
	}
}

// hint presses the first button and returns the message at the field.
func (d *uiDriver) hint() string {
	d.t.Helper()
	d.frame()
	d.key(key.NameReturn, 0)
	d.frame()
	if !d.u.dlg.IsOpen() {
		d.t.Fatal("no message, the dialog closed")
	}
	return d.u.dlg.Error()
}

// TestDialogsTranslated: the dialogs of tab groups, presets and of removing
// a toolbar button have no English text left, their messages neither.
func TestDialogsTranslated(t *testing.T) {
	d := toolPanelDriver(t, buttonToolbars)
	u := d.u
	useLanguage(t, i18n.PseudoTag)
	one, both := u.paneState(0), []PaneState{u.paneState(0), u.paneState(1)}
	u.groups = []TabGroup{{Name: "Bad"}, {Name: "Duo", Both: true, Panes: both}, {Name: "One", Panes: []PaneState{one}}}
	u.presets = []viewPreset{{Name: "P1", View: "list"}, {Name: "P2", View: "list"}}
	p := u.tabParts(0, u.lister())
	hint := func(what, name string) {
		t.Helper()
		if got := d.hint(); !isPseudo(got) || !strings.Contains(got, name) {
			t.Errorf("%s: %q", what, got)
		}
		d.closeDialog()
	}

	u.saveGroupDialog(0, false, nil)
	d.checkDialogPseudo("save")
	u.saveGroupDialog(0, true, nil)
	d.checkDialogPseudo("save both")
	u.lastGroup[0] = "One"
	u.saveGroupDialog(0, false, nil)
	hint("save again", "One")
	for _, err := range []error{nil, errors.New("reason")} {
		u.groupsErr = err
		for _, n := range []string{"One", "Duo"} {
			u.loadGroupAsk(n, 0)
			d.checkDialogPseudo("load "+n, n)
		}
	}
	u.groupMissing("[x]", "gone", u.groupsErr)
	d.checkDialogPseudo("groups unreadable", "reason")
	u.lastGroup[0] = "New"
	u.saveGroupDialog(0, false, nil)
	d.frame()
	d.key(key.NameReturn, 0)
	d.checkDialogPseudo("not saved", "reason")
	u.groupsErr = nil
	u.loadGroup("Bad", 0)
	d.checkDialogPseudo("damaged", "Bad")
	u.loadGroup("gone", 0)
	d.checkDialogPseudo("load gone", "gone")
	u.loadGroupAsk("gone", 0)
	d.checkDialogPseudo("ask to load gone", "gone")
	u.renameGroupDialog("One")
	d.checkDialogPseudo("rename", "One")
	u.renameGroupDialog("One")
	d.frame()
	u.dlg.SetInput("Duo", 3)
	hint("rename to a used name", "Duo")
	u.renameGroupDialog("One")
	u.dlg.Close()
	u.dlgDone(widget.DialogResult{Text: "Duo"}) // past the check at the field
	d.checkDialogPseudo("renamed to a used name", "Duo")
	u.deleteGroupAsk("One")
	d.checkDialogPseudo("delete", "One")

	u.savePresetDialog(p)
	d.checkDialogPseudo("save preset")
	u.lastPreset = ""
	u.savePresetDialog(p)
	hint("no name", "")
	u.lastPreset = "P1"
	u.savePresetDialog(p)
	hint("save preset again", "P1")
	u.savePresetDialog(p)
	d.frame()
	u.dlg.SetOptions(false)
	hint("no part", "")
	u.renamePresetDialog("P1")
	d.checkDialogPseudo("rename preset", "P1")
	u.renamePresetDialog("P1")
	d.frame()
	u.dlg.SetInput("P2", 2)
	hint("rename preset to a used name", "P2")
	u.renamePresetDialog("P1")
	u.dlg.Close()
	u.dlgDone(widget.DialogResult{Text: "P2"})
	d.checkDialogPseudo("renamed preset to a used name", "P2")
	u.renamePresetDialog("P1")
	d.frame()
	u.dlg.SetInput("", 0)
	hint("rename preset to nothing", "")
	u.deletePresetAsk("P1")
	d.checkDialogPseudo("delete preset", "P1")
	u.presetMissing("[x]", "gone")
	d.checkDialogPseudo("preset gone", "gone")
	u.presetsErr = errors.New("reason")
	u.presetMissing("[x]", "gone")
	d.checkDialogPseudo("presets unreadable", "reason")
	u.lastPreset = "New"
	u.savePresetDialog(p)
	d.frame()
	d.key(key.NameReturn, 0)
	d.checkDialogPseudo("preset not saved", "reason")
	u.presetsErr = nil

	u.removeToolButton(toolRow{bar: 0, button: 1})
	d.checkDialogPseudo("remove a button", "One")
	i := slices.IndexFunc(u.toolbarsState.bars[0].buttons, func(b buttonState) bool { return b.def.Text == "Go" })
	u.removeToolButton(toolRow{bar: 0, button: i})
	d.checkDialogPseudo("remove a menu", "Go")

	// The reasons are not translated yet (I1j), the titles are.
	title := func(what string) {
		t.Helper()
		d.frame()
		if !u.dlg.IsOpen() || !isPseudo(u.dlg.Title) {
			t.Errorf("%s: open %v, title %q", what, u.dlg.IsOpen(), u.dlg.Title)
		}
		d.closeDialog()
	}
	at := d.barPoint(0, "One", 0.5)
	for _, l := range []string{"A", i18n.T("Same row")} {
		if l != "A" {
			at = d.barPoint(1, "Four", 0.5)
		}
		d.press(at, pointer.ButtonSecondary)
		act := u.menuActs[d.menuItem(0, l).ID]
		d.closeMenu()
		u.toolbarsState.readErr = errors.New("reason")
		act(d.gtx())
		title("menu item " + l)
		u.toolbarsState.readErr = nil
	}
	u.toolbarsState.readErr = errors.New("reason")
	place := toolRow{bar: 0, button: 1}
	u.editToolButton(d.gtx(), place)
	title("edit")
	u.duplicateToolButton(place)
	title("duplicate")
	u.removeToolButton(place)
	title("remove")
	u.toolbarsState.readErr = nil
	u.toolbarsState.bars[0].err = errors.New("reason") // nothing can go there
	u.duplicateToolButton(place)
	title("duplicate in a bad toolbar")
}

// TestDialogsGoneGerman: what is gone when a dialog is answered is said
// under the title of the dialog.
func TestDialogsGoneGerman(t *testing.T) {
	d := newFileDriver(t, "a")
	u := d.u
	useLanguage(t, "de")
	check := func(title, text string) {
		t.Helper()
		if u.dlg.Title != title {
			t.Errorf("title %q, want %q", u.dlg.Title, title)
		}
		d.dialogText(text)
		d.closeDialog()
	}
	group := func() { u.groups = []TabGroup{{Name: "One", Panes: []PaneState{u.paneState(0)}}} }
	preset := func() { u.presets = []viewPreset{{Name: "P1", View: "list"}} }

	group()
	u.renameGroupDialog("One")
	d.frame()
	u.dlg.SetInput("Two", 3)
	u.groups = nil
	d.key(key.NameReturn, 0)
	check("Tab-Gruppe umbenennen", "Die Gruppe „One“ gibt es nicht mehr.")
	group()
	u.deleteGroupAsk("One")
	d.frame()
	u.groups = nil
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	check("Tab-Gruppe löschen", "Die Gruppe „One“ gibt es nicht mehr.")
	preset()
	u.renamePresetDialog("P1")
	d.frame()
	u.dlg.SetInput("P2", 2)
	u.presets = nil
	d.key(key.NameReturn, 0)
	check("Preset umbenennen", "Das Preset „P1“ gibt es nicht mehr.")
	preset()
	u.deletePresetAsk("P1")
	d.frame()
	u.presets = nil
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	check("Preset löschen", "Das Preset „P1“ gibt es nicht mehr.")
}

// TestLoadGroupGerman: each of the four questions before loading a group.
func TestLoadGroupGerman(t *testing.T) {
	d := newFileDriver(t, "a")
	u := d.u
	useLanguage(t, "de")
	u.groups = []TabGroup{{Name: "Duo", Both: true}, {Name: "One"}}
	for _, c := range []struct {
		name, text string
		err        error
		buttons    []string
	}{
		{"One", "„One“ ersetzt die Tabs dieses Listers.\nDie jetzigen Tabs vorher als Gruppe speichern?", nil, []string{"Speichern…", "Nicht speichern", "Abbrechen"}},
		{"Duo", "„Duo“ ersetzt die Tabs beider Lister.\nDie jetzigen Tabs vorher als Gruppe speichern?", nil, []string{"Speichern…", "Nicht speichern", "Abbrechen"}},
		{"One", "„One“ ersetzt die Tabs dieses Listers.\nSie lassen sich jetzt nicht als Gruppe speichern: tabgroups.json kann nicht gelesen werden.", errors.New("x"), []string{"Laden", "Abbrechen"}},
		{"Duo", "„Duo“ ersetzt die Tabs beider Lister.\nSie lassen sich jetzt nicht als Gruppe speichern: tabgroups.json kann nicht gelesen werden.", errors.New("x"), []string{"Laden", "Abbrechen"}},
	} {
		u.groupsErr = c.err
		u.loadGroupAsk(c.name, 0)
		d.dialogText(c.text)
		if !slices.Equal(u.dlg.Buttons, c.buttons) {
			t.Errorf("buttons %q", u.dlg.Buttons)
		}
		d.closeDialog()
	}
}

// TestSaveFlowGerman: saving, replacing, renaming and deleting work the same
// in German, and Alt+V still toggles the view.
func TestSaveFlowGerman(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	d := newFileDriver(t, "a")
	u := d.u
	useLanguage(t, "de")
	u.saveGroupDialog(0, false, nil)
	d.answer("Tabs speichern", "arbeit", 0)
	u.saveGroupDialog(0, false, nil)
	d.answer("Tabs speichern", "Arbeit", 0)
	if got, want := u.dlg.Error(), "Eine Gruppe „arbeit“ gibt es schon. Nochmals speichern ersetzt sie."; got != want {
		t.Errorf("hint %q", got)
	}
	d.key(key.NameReturn, 0)
	d.settle()
	if got := groupNames(t, u); !slices.Equal(got, []string{"Arbeit"}) {
		t.Fatalf("replaced %q", got)
	}
	u.renameGroupDialog("Arbeit")
	d.answer("Tab-Gruppe umbenennen", "neu", 0)
	if got := groupNames(t, u); !slices.Equal(got, []string{"neu"}) {
		t.Fatalf("renamed %q", got)
	}
	u.deleteGroupAsk("neu")
	d.dialogIs("Tab-Gruppe löschen")
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.settle()
	if got := groupNames(t, u); len(got) != 0 {
		t.Fatalf("deleted %q", got)
	}

	u.savePresetDialog(u.tabParts(0, u.lister()))
	d.dialogIs("Als Preset speichern")
	var labels []string
	for _, o := range u.dlg.Options {
		labels = append(labels, o.Label)
	}
	if !slices.Equal(labels, []string{"Ansicht", "Spalten", "Sortierung", "Gruppierung"}) {
		t.Errorf("parts %q", labels)
	}
	d.key("V", key.ModAlt)
	d.answer("Als Preset speichern", "liste", 0)
	u.presetsSaver.wait()
	if len(u.presets) != 1 || u.presets[0].View != "" || len(u.presets[0].Columns) == 0 {
		t.Fatalf("preset %+v", u.presets)
	}
}

// TestRemoveButtonGerman: a menu names its items in the right number.
func TestRemoveButtonGerman(t *testing.T) {
	d := toolPanelDriver(t, `{"version": 1, "toolbars": [{"buttons": [
		{"text": "B", "command": "CreateFolder NAME=b"},
		{"text": "M1", "menu": [{"text": "x", "command": "CreateFolder NAME=x"}]},
		{"text": "M2", "menu": [{"text": "x", "command": "CreateFolder NAME=x"}, {"text": "y", "command": "CreateFolder NAME=y"}]}]}]}`)
	useLanguage(t, "de")
	for i, want := range []string{"Knopf „B“ entfernen?", "Menü „M1“ mit 1 Eintrag entfernen?", "Menü „M2“ mit 2 Einträgen entfernen?"} {
		d.u.removeToolButton(toolRow{bar: 0, button: i})
		d.dialogText(want)
		d.closeDialog()
	}
	useLanguage(t, "en")
	d.u.removeToolButton(toolRow{bar: 0, button: 1})
	d.dialogText(`Remove menu "M1" and its 1 item?`)
	d.closeDialog()
}
