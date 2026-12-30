package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// configGoneRecheck is how long a missing configuration file is waited for
// before it is written again: editors that save by deleting and renaming
// put the new file in place meanwhile.
var configGoneRecheck = 500 * time.Millisecond

// configWatch is how a configuration file is reloaded: read reads it (not
// on the UI goroutine) and reports whether it is missing; apply takes the
// result on the UI goroutine.
type configWatch struct {
	read  func() (r any, missing bool)
	apply func(u *Window, r any)
	// check reports why this version cannot read a file from elsewhere (a
	// backup), which it leaves as it is.
	check func(data []byte) error
}

// decodes is a configWatch.check: whether data can be read with migrations.
func decodes(migrations []config.Migration) func(data []byte) error {
	return func(data []byte) error {
		var doc map[string]any
		return config.Decode(bytes.Clone(data), &doc, migrations)
	}
}

// configWatches are the configuration files reloaded when they change.
var configWatches = map[string]configWatch{
	app.SettingsFile: {
		check: func(b []byte) error { _, err := app.DecodeSettings(b); return err },
		read: func() (any, bool) {
			r := readSettings()
			return r, errors.Is(r.err, fs.ErrNotExist)
		},
		apply: func(u *Window, r any) { u.reloadSettings(r.(settingsRead)) },
	},
	keymapFile: {
		check: decodes(keymapMigrations),
		read: func() (any, bool) {
			r := readKeymap()
			return r, !r.st.exists
		},
		apply: func(u *Window, r any) { u.reloadKeymap(r.(keymapRead)) },
	},
	toolbarsFile: {
		check: decodes(toolbarMigrations),
		read: func() (any, bool) {
			r := readToolbars()
			return r, !r.st.exists
		},
		apply: func(u *Window, r any) { u.reloadToolbars(r.(toolbarsRead)) },
	},
	contextMenuFile: {
		check: decodes(ctxMenuMigrations),
		read: func() (any, bool) {
			r := readContextMenu()
			return r, !r.st.exists
		},
		apply: func(u *Window, r any) { u.reloadContextMenu(r.(ctxMenuRead)) },
	},
	presetsFile: {
		check: decodes(presetsMigrations),
		read: func() (any, bool) {
			r := readPresetsFile()
			return r, !r.exists
		},
		apply: func(u *Window, r any) { u.reloadPresets(r.(presetsRead)) },
	},
	renamePresetsFile: {
		check: decodes(renamePresetsMigrations),
		read: func() (any, bool) {
			r := readRenamePresetsFile()
			return r, !r.exists
		},
		apply: func(u *Window, r any) { u.reloadRenamePresets(r.(renamePresetsRead)) },
	},
	filterPresetsFile: {
		check: decodes(filterPresetsMigrations),
		read: func() (any, bool) {
			r := readFilterPresetsFile()
			return r, !r.exists
		},
		apply: func(u *Window, r any) { u.reloadFilterPresets(r.(filterPresetsRead)) },
	},
	app.FavoritesFile: {
		check: app.CheckFavorites,
		read: func() (any, bool) {
			r := app.ReadFavorites()
			return r, !r.Exists
		},
		apply: func(u *Window, r any) { u.reloadFavorites(r.(app.FavoritesRead)) },
	},
	tabGroupsFile: {
		check: decodes(tabGroupsMigrations),
		read: func() (any, bool) {
			r := readTabGroupsFile()
			return r, !r.exists
		},
		apply: func(u *Window, r any) { u.reloadTabGroups(r.(tabGroupsRead)) },
	},
}

// watchConfig reloads the configuration files (configWatches) when they
// change outside of DuxNav (an editor, another instance), until the
// returned stop is called. They are read on the watching goroutine; the
// UI goroutine only applies the results.
func (u *Window) watchConfig() (stop func()) {
	if u.settingsPath == "" {
		return func() {}
	}
	dir := filepath.Dir(u.settingsPath)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		err := local.FS{}.Watch(ctx, dir, func(c vfs.Changes) {
			for name, w := range configWatches {
				if !c.Overflow && !slices.ContainsFunc(c.Names, func(n string) bool { return strings.EqualFold(filepath.Base(n), name) }) {
					continue
				}
				r, missing := w.read()
				if missing {
					select {
					case <-ctx.Done():
						return
					case <-time.After(configGoneRecheck):
					}
					r, _ = w.read()
				}
				u.post(func() { w.apply(u, r) })
			}
		})
		if err != nil && ctx.Err() == nil {
			dlog.Errorf("config: cannot watch %s: %v", dir, err)
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

// canonKey returns v as canonical JSON (app.DocKey), whatever Go types it
// is made of (json.RawMessage, pointers, numbers).
func canonKey(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	var doc map[string]any
	if json.Unmarshal(data, &doc) != nil {
		return ""
	}
	return app.DocKey(doc)
}

// The kinds of configuration errors with a dialog (configErr).
const (
	configErrRead    = "read"    // the file cannot be read
	configErrEntries = "entries" // entries of the file are skipped
)

// configErrState is the error of a configuration file that has been
// reported: its kind and the text of its dialog ("" if reported at the
// start, in the dialog Configuration).
type configErrState struct {
	kind, text string
}

// showConfigError shows text as dialog about an error of kind in file,
// unless an error of that kind was reported since the file was last
// without errors; one of another kind is taken away first.
func (u *Window) showConfigError(file, kind, title, text string) {
	if e, ok := u.configErr[file]; ok && e.kind == kind {
		return
	}
	u.closeConfigError(file)
	if u.configErr == nil {
		u.configErr = map[string]configErrState{}
	}
	u.configErr[file] = configErrState{kind, text}
	u.showError(title, text)
}

// notSaved is the text about file that could not be written.
func notSaved(file string, err error) string { return i18n.Tf("%s could not be saved:\n%v", file, err) }

// problemsText returns the texts of ps for a dialog.
func problemsText(ps []error) string {
	ts := make([]string, len(ps))
	for i, p := range ps {
		ts[i] = i18n.ErrText(p)
	}
	return strings.Join(ts, "\n\n")
}

// noteConfigError records an error of kind in file reported elsewhere
// (at the start), so that reloading does not report it again.
func (u *Window) noteConfigError(file, kind string) {
	if u.configErr == nil {
		u.configErr = map[string]configErrState{}
	}
	u.configErr[file] = configErrState{kind: kind}
}

// closeConfigError takes the dialog about an error of file away, open or
// still waiting: the file is without errors again.
func (u *Window) closeConfigError(file string) {
	t := u.configErr[file].text
	delete(u.configErr, file)
	if t == "" {
		return
	}
	u.dlgQueue = slices.DeleteFunc(u.dlgQueue, func(q queuedDialog) bool { return q.d.Text == t && q.done == nil })
	if u.dlg.IsOpen() && u.dlg.Text == t && u.dlgDone == nil {
		u.dlg.Close()
		u.nextDialog()
	}
}

// settingsRead is settings.json as read after a change of the file.
type settingsRead struct {
	s   app.Settings
	doc map[string]any
	err error
}

// readSettings reads settings.json (not on the UI goroutine).
func readSettings() settingsRead {
	s, doc, err := app.ReadSettingsDoc()
	return settingsRead{s: s, doc: doc, err: err}
}

// noteOwnSettings remembers doc as written by this window (app.OwnDocs).
func (u *Window) noteOwnSettings(doc map[string]any) {
	u.settingsOwn.Note(app.DocKey(doc))
}

// reloadSettings applies settings.json as read after a change of the file:
//   - a document this window wrote is ignored, unless it was put back from
//     outside (app.OwnDocs);
//   - another one takes effect at once and unlocks the panel Settings;
//   - a missing file is written again with the settings as they are;
//   - a file that cannot be read keeps the settings and locks the panel,
//     so that it does not overwrite the file being edited; only the first
//     such read shows a dialog, which goes away once the file can be read
//     again (if it was not closed yet).
func (u *Window) reloadSettings(r settingsRead) {
	switch {
	case errors.Is(r.err, fs.ErrNotExist):
		if u.settingsDoc == nil {
			doc, err := app.SettingsDocOf(u.settings)
			if err != nil {
				dlog.Errorf("settings: %v", err)
				return
			}
			u.settingsDoc, u.settingsLocked = doc, nil
			u.closeConfigError(app.SettingsFile)
		}
		app.SetSchemaRef(u.settingsDoc)
		doc := app.CloneDoc(u.settingsDoc)
		u.noteOwnSettings(doc)
		u.settingsSaver.save(doc)
	case r.err != nil:
		dlog.Errorf("settings: %v", r.err)
		u.settingsDoc = nil
		u.settingsLocked = i18n.Errorf("%s cannot be read: %v. The settings stay as they were; editing is off until the file can be read again.", app.SettingsFile, r.err)
		u.showConfigError(app.SettingsFile, configErrRead, i18n.T("Settings"), i18n.Tf("%s cannot be read:\n%v\nThe settings stay as they were; editing in Settings is off until the file can be read again.", app.SettingsFile, r.err))
	default:
		if u.settingsLocked == nil && u.settingsOwn.Read(app.DocKey(r.doc), u.settingsSaver.idle()) {
			return
		}
		u.settingsOwn = nil
		old := u.settings
		u.settings, u.settingsDoc, u.settingsLocked = r.s, r.doc, nil
		u.closeConfigError(app.SettingsFile)
		for _, d := range settingDefs {
			if d.apply != nil && settingValue(d, &old) != settingValue(d, &u.settings) {
				d.apply(u)
			}
		}
		// A font size outside the limits shows as the default: report it
		// (or take its dialog away) also when the size used stays.
		n, bad := badFontSize(&u.settings)
		if oldN, oldBad := badFontSize(&old); n != oldN || bad != oldBad {
			applyFontSize(u)
		}
		if !slices.Equal(old.Tree.Groups, u.settings.Tree.Groups) {
			u.tree.model.SetGroups(u.settings.Tree.Groups)
		}
		if !slices.Equal(old.Tree.UserFolders, u.settings.Tree.UserFolders) {
			u.tree.model.SetUserFolders(u.settings.Tree.UserFolders)
		}
	}
	u.invalidate()
}

// settingValue returns the value of setting d in s, as a string.
func settingValue(d settingDef, s *app.Settings) string {
	if d.external() {
		return "" // not in settings.json
	}
	if d.isSwitch() {
		return fmt.Sprint(d.isOn(s))
	}
	return d.get(s)
}

// keymapRead is keymap.json as read after a change of the file
// (loadKeymap).
type keymapRead struct {
	km       keymap
	st       keymapState
	problems []error
}

// readKeymap reads keymap.json (not on the UI goroutine).
func readKeymap() keymapRead {
	km, st, ps := loadKeymap()
	return keymapRead{km, st, ps}
}

// keyEditing reports whether the key panel records a key or edits a row:
// a reloaded keymap.json waits until it ends (keymapPending).
func (u *Window) keyEditing() bool {
	p := &u.keyPanel
	return p.mode != keyView || p.edit.on
}

// reloadKeymap applies keymap.json as read after a change of the file,
// as reloadSettings; while the key panel records a key or edits a row it
// waits for that to end (applyPendingKeymap). Entries that are skipped
// show a dialog once, until the file is without errors.
func (u *Window) reloadKeymap(r keymapRead) {
	if r.st.exists && r.st.readErr == nil && u.keymapState.locked == nil && u.keymapOwn.Read(r.st.key, u.keymapSaver.idle()) {
		u.keymapPending = nil // the file has what this window wrote again
		return
	}
	if u.keyEditing() {
		u.keymapPending = &r
		return
	}
	u.applyKeymapRead(r)
}

// applyPendingKeymap applies a reloaded keymap.json that waited for the
// key panel: at once when edit (the panel commits a change, which goes on
// top of it), else once the panel no longer records or edits.
func (u *Window) applyPendingKeymap(edit bool) {
	if r := u.keymapPending; r != nil && (edit || !u.keyEditing()) {
		u.applyKeymapRead(*r)
	}
}

func (u *Window) applyKeymapRead(r keymapRead) {
	u.keymapPending = nil
	st := &u.keymapState
	switch {
	case !r.st.exists:
		if !st.exists {
			return // there was none (a report of everything after an overflow)
		}
		if st.readErr != nil {
			st.readErr, st.locked = nil, nil
			u.closeConfigError(keymapFile)
		}
		st.exists, st.plain = true, true
		doc := st.doc()
		u.keymapOwn.Note(canonKey(doc))
		u.keymapSaver.save(doc)
	case r.st.readErr != nil:
		dlog.Errorf("keymap: %v", r.st.readErr)
		st.readErr = r.st.readErr
		st.locked = i18n.Errorf("%s cannot be read: %v. The keys stay as they were; editing is off until the file can be read again.", keymapFile, r.st.readErr)
		u.showConfigError(keymapFile, configErrRead, i18n.T("Keys"), i18n.Tf("%s cannot be read:\n%v\nThe keys stay as they were; editing in Settings is off until the file can be read again.", keymapFile, r.st.readErr))
	default:
		u.keys, u.keymapState, u.keymapOwn = r.km, r.st, nil
		if len(r.problems) > 0 {
			for _, p := range r.problems {
				dlog.Printf("keymap: %s", p)
			}
			u.showConfigError(keymapFile, configErrEntries, i18n.T("Keys"), problemsText(r.problems))
		} else {
			u.closeConfigError(keymapFile)
		}
		if u.keyPanel.show {
			u.refreshKeyRows("", "")
		}
	}
	u.invalidate()
}

// toolbarsRead is toolbars.json as read after a change of the file
// (loadToolbars).
type toolbarsRead struct {
	tbs      []toolbarDef
	st       toolbarsState
	problems []error
}

// readToolbars reads toolbars.json (not on the UI goroutine).
func readToolbars() toolbarsRead {
	tbs, st, ps := loadToolbars()
	return toolbarsRead{tbs, st, ps}
}

// toolbarsBusy reports whether the toolbars are being changed (a row or
// a draft in the panel, a drag) or run a sequence, which refers to them
// by place: a reloaded toolbars.json waits until it ends
// (toolbarsPending).
func (u *Window) toolbarsBusy() bool {
	p := &u.toolPanel
	return p.edit.on || p.drag.on || u.toolbarsState.draft != nil ||
		u.barDrag.on || u.barMove.on || u.fileDrop.on || len(u.seqs) > 0
}

// reloadToolbars applies toolbars.json as read after a change of the
// file, as reloadKeymap; while the toolbars are busy (toolbarsBusy) it
// waits for that to end (applyPendingToolbars).
func (u *Window) reloadToolbars(r toolbarsRead) {
	if r.st.exists && r.st.readErr == nil && u.toolbarsState.readErr == nil && u.toolbarsOwn.Read(r.st.key, u.toolbarsSaver.idle()) {
		u.toolbarsPending = nil // the file has what this window wrote again
		return
	}
	if u.toolbarsBusy() {
		u.toolbarsPending = &r
		return
	}
	u.applyToolbarsRead(r)
}

// applyPendingToolbars applies a reloaded toolbars.json that waited for
// the toolbars once they are no longer busy.
func (u *Window) applyPendingToolbars() {
	if r := u.toolbarsPending; r != nil && !u.toolbarsBusy() {
		u.applyToolbarsRead(*r)
	}
}

// takePendingToolbars settles a reloaded toolbars.json that waited while
// the toolbars were changed here, before the change is saved: the change
// replaces it, with a message, unless it is missing (written again by
// the change) or cannot be read (applied: nothing is written).
func (u *Window) takePendingToolbars() {
	r := u.toolbarsPending
	if r == nil {
		return
	}
	u.toolbarsPending = nil
	switch {
	case !r.st.exists:
	case r.st.readErr != nil:
		u.applyToolbarsRead(*r)
	default:
		dlog.Printf("toolbars: changed outside while changed here; replaced")
		u.showError(i18n.T("Toolbars"), i18n.Tf("%s was changed outside DuxNav while the toolbars were changed here.\nThe change made here replaces it.", toolbarsFile))
	}
}

func (u *Window) applyToolbarsRead(r toolbarsRead) {
	u.toolbarsPending = nil
	st := &u.toolbarsState
	switch {
	case !r.st.exists:
		if !st.exists {
			return // there was none (a report of everything after an overflow)
		}
		if st.readErr != nil {
			if !st.kept {
				// Unreadable since the start: the default toolbar is shown.
				st.bars, st.other, st.rawOther = barsOf(defaultToolbars()), nil, nil
			}
			st.readErr, st.kept = nil, false
			u.closeConfigError(toolbarsFile)
		}
		st.plain = true
		doc := st.doc()
		u.toolbarsOwn.Note(canonKey(doc))
		u.toolbarsSaver.save(doc)
	case r.st.readErr != nil:
		dlog.Errorf("toolbars: %v", r.st.readErr)
		if st.readErr == nil {
			st.kept = true // else as it was: kept, or the default toolbar
		}
		st.readErr = r.st.readErr
		u.showConfigError(toolbarsFile, configErrRead, i18n.T("Toolbars"), i18n.Tf("%s cannot be read:\n%v\nThe toolbars stay as they were; editing in Settings is off until the file can be read again.", toolbarsFile, r.st.readErr))
	default:
		u.toolbarsState, u.toolbarsOwn = r.st, nil
		u.setToolbars(r.tbs)
		if len(r.problems) > 0 {
			for _, p := range r.problems {
				dlog.Printf("toolbars: %s", p)
			}
			u.showConfigError(toolbarsFile, configErrEntries, i18n.T("Toolbars"), problemsText(r.problems))
		} else {
			u.closeConfigError(toolbarsFile)
		}
		u.iconPanel.toolOK = false
	}
	if u.toolPanel.show {
		u.toolPanel.setRows(u.toolPanelRows())
	}
	u.invalidate()
}
