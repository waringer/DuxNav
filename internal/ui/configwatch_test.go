package ui

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/language"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/platform"
)

// writeSettings replaces settings.json from outside of the window.
func writeSettings(t *testing.T, file, data string) {
	t.Helper()
	if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// countApply counts the calls of the apply of setting path (for the rest
// of the test).
func countApply(t *testing.T, path string) *int {
	t.Helper()
	i := defIndex(t, path)
	old := settingDefs
	settingDefs = slices.Clone(old)
	t.Cleanup(func() { settingDefs = old })
	n := new(int)
	apply := settingDefs[i].apply
	settingDefs[i].apply = func(u *Window) {
		*n++
		apply(u)
	}
	return n
}

// TestReloadSettings: a settings.json changed outside takes effect; what
// needs applying (tree, sort language) is applied only if it changed.
func TestReloadSettings(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	t.Cleanup(func() { app.SetSortLanguage("") })
	hidden := countApply(t, "tree.showHidden")
	writeSettings(t, file, `{"version": 1, "lister": {"typeAhead": "jump"}, "extra": 1}`)
	u.reloadSettings(readSettings())
	if u.settings.Lister.TypeAhead != app.TypeAheadJump || u.settingsDoc["extra"] == nil {
		t.Fatalf("typeAhead %q, doc %v", u.settings.Lister.TypeAhead, u.settingsDoc)
	}
	if *hidden != 0 {
		t.Fatalf("showHidden applied %d times without a change", *hidden)
	}
	writeSettings(t, file, `{"version": 1, "lister": {"typeAhead": "jump", "sortLanguage": "sv"}, "tree": {"showHidden": true, "follow": true}}`)
	u.reloadSettings(readSettings())
	if *hidden != 1 || !u.tree.model.ShowHidden {
		t.Fatalf("showHidden applied %d times, tree %v", *hidden, u.tree.model.ShowHidden)
	}
	if app.SortLanguage() != language.Swedish {
		t.Fatalf("sort language %v", app.SortLanguage())
	}
	// The groups: order from the file.
	writeSettings(t, file, `{"version": 1, "tree": {"follow": true, "groups": [{"id": "network", "show": true}]}}`)
	u.reloadSettings(readSettings())
	if g := treeGroupIDs(u.tree.model); len(g) == 0 || g[0] != app.GroupNetwork {
		t.Fatalf("groups %v", g)
	}
}

// TestReloadSettingsUserFolders: user folders and recycle bin changed in
// settings.json outside take effect in the tree.
func TestReloadSettingsUserFolders(t *testing.T) {
	old := knownFolders
	knownFolders = func() []platform.KnownFolder {
		return []platform.KnownFolder{{ID: app.UserDesktop, Name: "Desktop", Path: `X:\Desk`}, {ID: app.UserDocuments, Name: "Documents", Path: `X:\Docs`}}
	}
	t.Cleanup(func() { knownFolders = old })
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	writeSettings(t, file, `{"version": 1, "tree": {"userFolders": [{"id": "documents", "show": true}, {"id": "desktop", "show": false}], "recycleBin": "none"}}`)
	u.reloadSettings(readSettings())
	if got := labelsOf(u.tree.model.Group(app.GroupKnown).Children); !slices.Equal(got, []string{"Documents"}) {
		t.Fatalf("user folders %v", got)
	}
}

// labelsOf returns the labels of tree nodes.
func labelsOf(ns []*app.Node) []string {
	var out []string
	for _, n := range ns {
		out = append(out, n.Label)
	}
	return out
}

// TestReloadSettingsOwn: reading back what the window wrote changes
// nothing, also an older write after a newer change (fast clicks).
func TestReloadSettingsOwn(t *testing.T) {
	d, _ := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	u.setSetting(settingDefs[defIndex(t, "lister.typeAhead")], app.TypeAheadJump)
	u.settingsSaver.wait()
	first := readSettings()
	u.setSetting(settingDefs[defIndex(t, "lister.rowRightClick")], app.RightClickName)
	u.reloadSettings(first)
	if u.settings.Lister.RowRightClick != app.RightClickName || u.settingsDoc["lister"].(map[string]any)["rowRightClick"] != app.RightClickName {
		t.Fatalf("went back: %+v", u.settings.Lister)
	}
	u.settingsSaver.wait()
	u.reloadSettings(readSettings())
	if u.settings.Lister.RowRightClick != app.RightClickName || u.settings.Lister.TypeAhead != app.TypeAheadJump {
		t.Fatalf("latest: %+v", u.settings.Lister)
	}
}

// TestReloadSettingsBroken: a file that cannot be read keeps the settings
// and locks the panel, with one dialog; the next readable one unlocks.
func TestReloadSettingsBroken(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1, "lister": {"typeAhead": "jump"}}`)
	u := d.u
	writeSettings(t, file, `{"version": 1, "lister": {`)
	u.reloadSettings(readSettings())
	if u.settingsLocked == "" || u.settingsDoc != nil || u.settings.Lister.TypeAhead != app.TypeAheadJump {
		t.Fatalf("locked %q, doc %v, typeAhead %q", u.settingsLocked, u.settingsDoc, u.settings.Lister.TypeAhead)
	}
	if !u.dlg.IsOpen() || !strings.Contains(u.dlg.Text, "cannot be read") {
		t.Fatalf("dialog open %v: %q", u.dlg.IsOpen(), u.dlg.Text)
	}
	u.setSetting(settingDefs[defIndex(t, "lister.typeAhead")], app.TypeAheadFilter)
	if u.settings.Lister.TypeAhead != app.TypeAheadJump {
		t.Fatal("changed while locked")
	}
	writeSettings(t, file, `{"version": 99}`)
	u.reloadSettings(readSettings())
	if len(u.dlgQueue) != 0 || !strings.Contains(u.settingsLocked, "newer") {
		t.Fatalf("second error: %d dialogs queued, locked %q", len(u.dlgQueue), u.settingsLocked)
	}
	writeSettings(t, file, `{"version": 1, "lister": {"rowRightClick": "name"}}`)
	u.reloadSettings(readSettings())
	if u.settingsLocked != "" || u.settingsDoc == nil || u.settings.Lister.RowRightClick != app.RightClickName {
		t.Fatalf("readable: locked %q, %+v", u.settingsLocked, u.settings.Lister)
	}
	// The dialog went with the error.
	if u.dlg.IsOpen() {
		t.Fatalf("dialog still open: %q", u.dlg.Text)
	}
	// Waiting behind another dialog: taken from the queue, the other stays.
	u.showError("Other", "other")
	writeSettings(t, file, `{`)
	u.reloadSettings(readSettings())
	if len(u.dlgQueue) != 1 {
		t.Fatalf("%d dialogs queued", len(u.dlgQueue))
	}
	writeSettings(t, file, `{"version": 1}`)
	u.reloadSettings(readSettings())
	if len(u.dlgQueue) != 0 || !u.dlg.IsOpen() || u.dlg.Title != "Other" {
		t.Fatalf("queued %d, open %v %q", len(u.dlgQueue), u.dlg.IsOpen(), u.dlg.Title)
	}
	// Closed by the user meanwhile: the next error shows a dialog again.
	u.dlg.Close()
	writeSettings(t, file, `{`)
	u.reloadSettings(readSettings())
	u.dlg.Close()
	writeSettings(t, file, `{"version": 1}`)
	u.reloadSettings(readSettings())
	writeSettings(t, file, `{`)
	u.reloadSettings(readSettings())
	if !u.dlg.IsOpen() || u.dlg.Title != "Settings" {
		t.Fatalf("next error: open %v %q", u.dlg.IsOpen(), u.dlg.Title)
	}
}

// TestReloadSettingsGoneClosesError: a broken file deleted (written again)
// takes the dialog away too.
func TestReloadSettingsGoneClosesError(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	writeSettings(t, file, `{`)
	u.reloadSettings(readSettings())
	if !u.dlg.IsOpen() {
		t.Fatal("no dialog")
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	u.reloadSettings(readSettings())
	u.settingsSaver.wait()
	if u.dlg.IsOpen() || u.settingsLocked != "" {
		t.Fatalf("open %v, locked %q", u.dlg.IsOpen(), u.settingsLocked)
	}
}

// TestReloadSettingsLockedAtStart: a file broken at the start that is
// fixed meanwhile unlocks the panel.
func TestReloadSettingsLockedAtStart(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1, "lister": 5}`)
	u := d.u
	if u.settingsLocked == "" {
		t.Fatal("not locked at the start")
	}
	writeSettings(t, file, `{"version": 1, "lister": {"typeAhead": "jump"}}`)
	u.reloadSettings(readSettings())
	if u.settingsLocked != "" || u.settings.Lister.TypeAhead != app.TypeAheadJump {
		t.Fatalf("locked %q, typeAhead %q", u.settingsLocked, u.settings.Lister.TypeAhead)
	}
}

// TestReloadSettingsGone: a deleted settings.json is written again with
// the settings as they are, also from a lock.
func TestReloadSettingsGone(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1, "lister": {"typeAhead": "jump"}, "extra": 1}`)
	u := d.u
	gone := func() {
		t.Helper()
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		u.reloadSettings(readSettings())
		u.settingsSaver.wait()
	}
	gone()
	r := readSettings()
	if r.err != nil || r.s.Lister.TypeAhead != app.TypeAheadJump || r.doc["extra"] == nil || u.settings.Lister.TypeAhead != app.TypeAheadJump {
		t.Fatalf("written again: %v, %+v, doc %v", r.err, r.s.Lister, r.doc)
	}
	if r.doc["$schema"] != "./schemas/settings.schema.json" {
		t.Fatalf("written again without $schema: %v", r.doc)
	}
	u.reloadSettings(r) // its own write: nothing
	writeSettings(t, file, `{`)
	u.reloadSettings(readSettings())
	if u.settingsLocked == "" {
		t.Fatal("not locked")
	}
	gone()
	r = readSettings()
	if u.settingsLocked != "" || r.err != nil || r.s.Lister.TypeAhead != app.TypeAheadJump {
		t.Fatalf("from the lock: locked %q, %v, %+v", u.settingsLocked, r.err, r.s.Lister)
	}
}

// TestWatchSettings: the watcher brings a change from outside to the
// window; the window's own writes change nothing.
func TestWatchSettings(t *testing.T) {
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	t.Cleanup(u.watchConfig())
	time.Sleep(100 * time.Millisecond) // the watcher is up
	wait := func(what string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatalf("%s: timed out", what)
			}
			select {
			case <-d.dirty:
			case <-time.After(50 * time.Millisecond):
			}
			d.frame()
		}
	}
	writeSettings(t, file, `{"version": 1, "lister": {"typeAhead": "jump"}}`)
	wait("change from outside", func() bool { return u.settings.Lister.TypeAhead == app.TypeAheadJump })
	u.setSetting(settingDefs[defIndex(t, "lister.typeAhead")], app.TypeAheadFilter)
	u.settingsSaver.wait()
	time.Sleep(300 * time.Millisecond)
	d.frame()
	if u.settings.Lister.TypeAhead != app.TypeAheadFilter || u.settingsLocked != "" || u.dlg.IsOpen() {
		t.Fatalf("own write: typeAhead %q, locked %q, dialog %v", u.settings.Lister.TypeAhead, u.settingsLocked, u.dlg.IsOpen())
	}
}
