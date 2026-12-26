package ui

import (
	"os"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
)

// reloadKeymapFile writes keymap.json from outside of the window and
// gives it the result as the watcher would.
func reloadKeymapFile(t *testing.T, u *Window, data string) {
	t.Helper()
	if err := os.WriteFile(u.keymapState.path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	u.reloadKeymap(readKeymap())
}

// TestReloadKeymap: a keymap.json changed outside takes effect, also in the
// open page Keyboard.
func TestReloadKeymap(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	d.openPanel()
	reloadKeymapFile(t, u, `{"version": 1, "list": {"Ctrl+J": "Go UP"}}`)
	if l := lineOf(u.keys.list, "J", key.ModCtrl); l != "Go UP" {
		t.Fatalf("Ctrl+J runs %q", l)
	}
	if !hasRow(panelRows(u), "List", "Ctrl+J", "Go UP", keySrcFile) {
		t.Fatal("no row for Ctrl+J")
	}
}

// TestReloadKeymapOwn: reading back what the panel wrote changes nothing,
// also an older write after a newer change.
func TestReloadKeymapOwn(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	line := func(s string) *string { return &s }
	u.editKeys("List", "", func() { u.entriesOf("list")["Ctrl+J"] = line("Go UP") })
	u.keymapSaver.wait()
	first := readKeymap()
	u.editKeys("List", "", func() { u.entriesOf("list")["Ctrl+Alt+J"] = line("Go BACK") })
	u.reloadKeymap(first)
	if l := lineOf(u.keys.list, "J", key.ModCtrl|key.ModAlt); l != "Go BACK" {
		t.Fatalf("went back: Ctrl+Alt+J runs %q", l)
	}
	if u.keymapState.entries["list"]["Ctrl+Alt+J"] == nil {
		t.Fatal("the entry went back")
	}
}

// TestReloadKeymapWaits: while a key is recorded or a row edited, a
// reloaded keymap.json waits; a committed edit goes on top of it.
func TestReloadKeymapWaits(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	d.openPanel()
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameReturn, 0)
	if u.keyPanel.mode != keyCapture {
		t.Fatal("not recording")
	}
	reloadKeymapFile(t, u, `{"version": 1, "list": {"Ctrl+G": "Go UP"}}`)
	d.frame()
	if l := lineOf(u.keys.list, "G", key.ModCtrl); l != "" || u.keymapPending == nil {
		t.Fatalf("applied while recording: %q", l)
	}
	d.key(key.NameEscape, 0)
	d.frame()
	if l := lineOf(u.keys.list, "G", key.ModCtrl); l != "Go UP" || u.keymapPending != nil {
		t.Fatalf("after Esc: Ctrl+G runs %q", l)
	}
	// A row edited meanwhile: committed on top of the file.
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameF2, 0)
	if !u.keyPanel.edit.on {
		t.Fatal("F2 does not edit")
	}
	reloadKeymapFile(t, u, `{"version": 1, "list": {"Ctrl+G": "Go UP", "Ctrl+Alt+J": "Go BACK"}}`)
	d.frame()
	if l := lineOf(u.keys.list, "J", key.ModCtrl|key.ModAlt); l != "" {
		t.Fatalf("applied while editing: %q", l)
	}
	d.editLine("Go UP")
	if l := lineOf(u.keys.list, "J", key.ModCtrl|key.ModAlt); l != "Go BACK" {
		t.Fatalf("Ctrl+Alt+J runs %q", l)
	}
	if l := lineOf(u.keys.list, key.NameF8, 0); l != "Go UP" {
		t.Fatalf("F8 runs %q", l)
	}
	saved := savedSection(t, u, "list")
	if saved["Ctrl+Alt+J"] == nil || saved["F8"] == nil || *saved["F8"] != "Go UP" {
		t.Fatalf("saved %v", saved)
	}
}

// TestReloadKeymapBroken: a file that cannot be read keeps the keys and
// locks the pages, with one dialog; the next readable one unlocks and
// takes the dialog away.
func TestReloadKeymapBroken(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1, "list": {"Ctrl+J": "Go UP"}}`)
	u := d.u
	reloadKeymapFile(t, u, `{`)
	if u.keymapState.locked == "" || lineOf(u.keys.list, "J", key.ModCtrl) != "Go UP" {
		t.Fatalf("locked %q, Ctrl+J %q", u.keymapState.locked, lineOf(u.keys.list, "J", key.ModCtrl))
	}
	if !u.dlg.IsOpen() || u.dlg.Title != "Keys" || !strings.Contains(u.dlg.Text, "cannot be read") {
		t.Fatalf("dialog %v %q", u.dlg.IsOpen(), u.dlg.Text)
	}
	reloadKeymapFile(t, u, `{"version": 99}`)
	if len(u.dlgQueue) != 0 || !strings.Contains(u.keymapState.locked, "newer") {
		t.Fatalf("second error: %d queued, locked %q", len(u.dlgQueue), u.keymapState.locked)
	}
	// A commit while locked does not write the broken file over.
	u.editKeys("List", "", func() { t.Fatal("edited while locked") })
	reloadKeymapFile(t, u, `{"version": 1, "list": {"Ctrl+Alt+J": "Go BACK"}}`)
	if u.keymapState.locked != "" || u.dlg.IsOpen() || lineOf(u.keys.list, "J", key.ModCtrl|key.ModAlt) != "Go BACK" {
		t.Fatalf("readable: locked %q, dialog %v", u.keymapState.locked, u.dlg.IsOpen())
	}
}

// TestReloadKeymapSkipped: skipped entries show a dialog once; the others
// apply; without errors the dialog goes. Errors reported at the start are
// not reported again.
func TestReloadKeymapSkipped(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	reloadKeymapFile(t, u, `{"version": 1, "list": {"Ctrl+J": "Go UP", "Ctrl+Q": "Nope"}}`)
	if lineOf(u.keys.list, "J", key.ModCtrl) != "Go UP" {
		t.Fatal("the good entry is not applied")
	}
	if !u.dlg.IsOpen() || !strings.Contains(u.dlg.Text, "Ctrl+Q") {
		t.Fatalf("dialog %v %q", u.dlg.IsOpen(), u.dlg.Text)
	}
	reloadKeymapFile(t, u, `{"version": 1, "list": {"Ctrl+J": "Go BACK", "Ctrl+Q": "Nope"}}`)
	if len(u.dlgQueue) != 0 || lineOf(u.keys.list, "J", key.ModCtrl) != "Go BACK" {
		t.Fatalf("again: %d queued", len(u.dlgQueue))
	}
	reloadKeymapFile(t, u, `{"version": 1, "list": {"Ctrl+J": "Go BACK"}}`)
	if u.dlg.IsOpen() {
		t.Fatalf("dialog still open: %q", u.dlg.Text)
	}

	d = keyPanelDriver(t, `{"version": 1, "list": {"Ctrl+Q": "Nope"}}`)
	u = d.u
	if u.dlg.Title != "Configuration" {
		t.Fatalf("start: dialog %q", u.dlg.Title)
	}
	reloadKeymapFile(t, u, `{"version": 1, "list": {"Ctrl+Q": "Nope", "Ctrl+J": "Go UP"}}`)
	if len(u.dlgQueue) != 0 {
		t.Fatalf("reported again: %d queued", len(u.dlgQueue))
	}
}

// TestReloadKeymapGone: a deleted keymap.json is written again with the
// keys as they are and the sections not read; without a file before,
// none is written.
func TestReloadKeymapGone(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1, "list": {"Ctrl+J": "Go UP"}, "future": {"x": 1}}`)
	u := d.u
	if err := os.Remove(u.keymapState.path); err != nil {
		t.Fatal(err)
	}
	u.reloadKeymap(readKeymap())
	saved := savedKeymap(t, u)
	if lineOf(u.keys.list, "J", key.ModCtrl) != "Go UP" || saved["future"] == nil || !strings.Contains(string(saved["list"]), "Ctrl+J") {
		t.Fatalf("written again: %v", saved)
	}

	config.SetDir(t.TempDir())
	n := newDriver(t)
	n.u.Start(nil, t.TempDir())
	n.u.reloadKeymap(readKeymap())
	n.u.keymapSaver.wait()
	if _, err := os.Stat(n.u.keymapState.path); err == nil {
		t.Fatal("keymap.json written without one before")
	}
}

// TestWatchConfigKeymap: the watcher brings changes of keymap.json and
// settings.json to the window.
func TestWatchConfigKeymap(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	t.Cleanup(u.settingsSaver.wait)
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
	writeSettings(t, u.settingsPath, `{"version": 1, "lister": {"typeAhead": "jump"}}`)
	wait("settings.json", func() bool { return u.settings.Lister.TypeAhead == app.TypeAheadJump })
	if err := os.WriteFile(u.keymapState.path, []byte(`{"version": 1, "list": {"Ctrl+J": "Go UP"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	wait("keymap.json", func() bool { return lineOf(u.keys.list, "J", key.ModCtrl) == "Go UP" })
}
