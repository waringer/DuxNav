package ui

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
)

// ownFile is a configuration file changed in DuxNav: set changes it to one
// of the states "A", "B" and "C" and saves it, get tells the state shown.
type ownFile struct {
	file string
	set  func(state string)
	get  func() string
	wait func() // until it is saved

	// For files that wait while something is edited: busy pretends that,
	// or ends it and applies what waited.
	busy func(on bool)
}

// ownDriver starts a window with all configuration files in a folder of
// its own, and returns them.
func ownDriver(t *testing.T) (*uiDriver, []ownFile) {
	t.Helper()
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	root := t.TempDir()
	for name, data := range map[string]string{
		app.SettingsFile:  `{"version": 1}`,
		keymapFile:        `{"version": 1}`,
		toolbarsFile:      watchToolbars,
		contextMenuFile:   `{"version": 1, "entries": [{"text": "X", "command": "Go UP"}]}`,
		renamePresetsFile: renamePresetsExample,
		filterPresetsFile: filtersExample,
		app.FavoritesFile: favFile(t, root, "x"),
	} {
		writeConfigFile(t, name, data)
	}
	d := newDriver(t)
	u := d.u
	u.Start(nil, root)
	d.settle()

	command := map[string]string{"A": "Go UP", "B": "Go BACK", "C": "Go FORWARD"}
	typing := map[string]string{"A": app.TypeAheadJump, "B": app.TypeAheadFilter, "C": app.TypeAheadFilter}
	click := map[string]string{"A": app.RightClickRow, "B": app.RightClickRow, "C": app.RightClickName}
	steps := u.renamePresets[0].steps
	filter := u.filterPresets[0].f
	files := []ownFile{
		{
			file: app.SettingsFile,
			set: func(s string) {
				u.setSetting(settingDefs[defIndex(t, "lister.typeAhead")], typing[s])
				u.setSetting(settingDefs[defIndex(t, "lister.rowRightClick")], click[s])
			},
			get: func() string {
				for s := range typing {
					if l := u.settings.Lister; l.TypeAhead == typing[s] && l.RowRightClick == click[s] {
						return s
					}
				}
				return "?"
			},
			wait: u.settingsSaver.wait,
		}, {
			file: keymapFile,
			set: func(s string) {
				line := command[s]
				u.editKeys("List", "", func() { u.entriesOf("list")["Ctrl+J"] = &line })
			},
			get: func() string {
				for s, line := range command {
					if lineOf(u.keys.list, "J", key.ModCtrl) == line {
						return s
					}
				}
				return "?"
			},
			wait: u.keymapSaver.wait,
			busy: func(on bool) { u.keyPanel.edit.on = on; u.applyPendingKeymap(false) },
		}, {
			file: toolbarsFile,
			set:  func(s string) { u.toolbarsState.bars[0].buttons[0].def.Text = s; u.toolbarsChanged() },
			get:  func() string { return strings.TrimSuffix(bar0(u), ",Back") },
			wait: u.toolbarsSaver.wait,
			busy: func(on bool) { u.barMove.on = on; u.applyPendingToolbars() },
		}, {
			file: contextMenuFile,
			set:  func(s string) { u.ctxMenuState.entries[0].def.Text = s; ctxMenuDoc{u}.changed() },
			get:  func() string { return ownTexts(u) },
			wait: u.ctxMenuSaver.wait,
			busy: func(on bool) { u.ctxPanel.edit.on = on; u.applyPendingCtxMenu() },
		}, {
			file: presetsFile,
			set:  func(s string) { u.setPresets([]viewPreset{{Name: s, View: "list"}}) },
			get:  func() string { return strings.Join(presetNames(u), ",") },
			wait: u.presetsSaver.wait,
		}, {
			file: renamePresetsFile,
			set:  func(s string) { u.setRenamePresets([]renamePreset{{name: s, steps: steps}}) },
			get:  func() string { return u.renamePresets[0].name },
			wait: u.renamePresetsSaver.wait,
		}, {
			file: filterPresetsFile,
			set:  func(s string) { u.setFilterPresets([]filterPreset{{name: s, f: filter}}) },
			get:  func() string { return u.filterPresets[0].name },
			wait: u.filterPresetsSaver.wait,
		}, {
			file: app.FavoritesFile,
			set:  func(s string) { u.favorites.Rename(0, s) },
			get:  func() string { return strings.Join(favNames(d), ",") },
			wait: u.favorites.Wait,
			busy: func(on bool) { u.favPanel.drag.on = on; u.applyPendingFavorites() },
		}, {
			file: tabGroupsFile,
			set:  func(s string) { u.setGroups([]TabGroup{{Name: s}}) },
			get:  func() string { return strings.Join(memGroups(u), ",") },
			wait: u.groupsSaver.wait,
		},
	}
	if len(files) != len(configWatches) {
		t.Fatalf("%d files of %d", len(files), len(configWatches))
	}
	for _, f := range files {
		t.Cleanup(f.wait) // before SetDir("")
	}
	return d, files
}

// reread gives the window the file as it is now, as the watcher would.
func (f ownFile) reread(u *Window) {
	w := configWatches[f.file]
	r, _ := w.read()
	w.apply(u, r)
}

// save changes f to state here, waits until it is saved and read back, and
// returns the file.
func (f ownFile) save(t *testing.T, u *Window, state string) string {
	t.Helper()
	f.set(state)
	f.wait()
	f.reread(u)
	if got := f.get(); got != state {
		t.Fatalf("saved %s, read back: %s", state, got)
	}
	data, err := os.ReadFile(configFile(t, f.file))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestOwnWritePutBack: a document this window wrote takes effect when it is
// put back from outside (undone in an editor, a backup), in every
// configuration file; its own writes read back late do not.
func TestOwnWritePutBack(t *testing.T) {
	d, files := ownDriver(t)
	u := d.u
	for _, f := range files {
		t.Run(f.file, func(t *testing.T) {
			outside := func(what, data, want string) {
				t.Helper()
				writeConfigFile(t, f.file, data)
				f.reread(u)
				if got := f.get(); got != want {
					t.Fatalf("%s: %s, not %s", what, got, want)
				}
			}
			a := f.save(t, u, "A")
			b := f.save(t, u, "B")
			outside("an older one put back", a, "A")
			outside("the newer one again", b, "B")

			// There and back, all saved before the first is read back.
			f.save(t, u, "C")
			f.set("A")
			f.set("B")
			f.wait()
			f.set("A")
			f.wait()
			f.reread(u)
			outside("after there and back", b, "B")

			// Changed twice, the first read back after the second change.
			f.set("C")
			f.wait()
			r, _ := configWatches[f.file].read()
			f.set("A")
			configWatches[f.file].apply(u, r)
			if got := f.get(); got != "A" {
				t.Fatalf("its own older write applied: %s", got)
			}
			f.wait()
			f.reread(u)
			if u.dlg.IsOpen() {
				t.Fatalf("dialog %q", u.dlg.Text)
			}
		})
	}
}

// TestOwnWritePutBackWaits: also while the file waits for an edit; a change
// made here meanwhile replaces the one put back, with a message (in the
// keymap it goes on top).
func TestOwnWritePutBackWaits(t *testing.T) {
	d, files := ownDriver(t)
	u := d.u
	for _, f := range files {
		if f.busy == nil {
			continue
		}
		t.Run(f.file, func(t *testing.T) {
			f.save(t, u, "C")
			f.busy(true)
			defer f.busy(false)
			a := f.save(t, u, "A")
			f.save(t, u, "B") // read back while it is edited
			writeConfigFile(t, f.file, a)
			f.reread(u)
			if got := f.get(); got != "B" {
				t.Fatalf("applied while edited: %s", got)
			}
			f.busy(false)
			if got := f.get(); got != "A" {
				t.Fatalf("after the edit: %s", got)
			}
			if u.dlg.IsOpen() {
				t.Fatalf("dialog %q", u.dlg.Text)
			}

			f.busy(true)
			b := f.save(t, u, "B")
			f.save(t, u, "A")
			writeConfigFile(t, f.file, b)
			f.reread(u)
			f.save(t, u, "C")
			f.busy(false)
			if got := f.get(); got != "C" {
				t.Fatalf("replaced here: %s", got)
			}
			if f.file == keymapFile {
				return
			}
			if !u.dlg.IsOpen() || !strings.Contains(u.dlg.Text, "changed outside") {
				t.Fatalf("no message: %q", u.dlg.Text)
			}
			u.dlg.Close()
			u.nextDialog()
		})
	}
}

// TestWatchOwnWritePutBack: the same with the watcher itself.
func TestWatchOwnWritePutBack(t *testing.T) {
	d, files := ownDriver(t)
	u := d.u
	t.Cleanup(u.watchConfig())
	time.Sleep(100 * time.Millisecond) // the watcher is up
	f := files[slices.IndexFunc(files, func(f ownFile) bool { return f.file == app.SettingsFile })]
	var a string
	for _, s := range []string{"A", "B"} {
		f.set(s)
		f.wait()
		d.frames(300 * time.Millisecond) // read back
		if f.get() != s {
			t.Fatalf("its own write: %s, not %s", f.get(), s)
		}
		if s == "A" {
			data, err := os.ReadFile(configFile(t, f.file))
			if err != nil {
				t.Fatal(err)
			}
			a = string(data)
		}
	}
	writeConfigFile(t, f.file, a)
	for deadline := time.Now().Add(5 * time.Second); f.get() != "A"; {
		if time.Now().After(deadline) {
			t.Fatalf("put back: still %s", f.get())
		}
		d.frames(20 * time.Millisecond)
	}
}

// TestFavoritesSaveError: favorites.json that cannot be written shows a
// dialog; the change stays and is saved with the next one.
func TestFavoritesSaveError(t *testing.T) {
	d, _ := favWatchDriver(t, favTwo(t))
	u := d.u
	writeConfigFile(t, app.FavoritesFile, "")
	p := configFile(t, app.FavoritesFile)
	if err := os.Mkdir(p, 0o755); err != nil { // no file can take its place
		t.Fatal(err)
	}
	u.favorites.Rename(0, "One")
	u.favorites.Wait()
	d.settle()
	if !u.dlg.IsOpen() || u.dlg.Title != "Favorites" || !strings.Contains(u.dlg.Text, "favorites.json could not be saved") {
		t.Fatalf("dialog %v %q", u.dlg.IsOpen(), u.dlg.Text)
	}
	if got := favNames(d); !slices.Equal(got, []string{"One", "beta"}) {
		t.Fatalf("kept %v", got)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	u.favorites.Rename(1, "Two")
	u.favorites.Wait()
	data, err := os.ReadFile(p)
	if err != nil || !strings.Contains(string(data), `"One"`) || !strings.Contains(string(data), `"Two"`) {
		t.Fatalf("saved %v\n%s", err, data)
	}
}
