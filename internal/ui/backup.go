package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/backup"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/version"
)

// The backup of the configuration (package backup): the command Backup and
// the page Backup of the panel "Settings".

// backupCmd is the name of the command Backup.
const backupCmd = "Backup"

// backupsDir is the folder for backups in the configuration folder, unless
// backup.dir names another.
const backupsDir = "backups"

// backupNow is the time of a backup; a variable for the tests.
var backupNow = time.Now

// backupSaveWait is how long a backup waits for changes that are still being
// saved; a variable for the tests.
var backupSaveWait = 10 * time.Second

// backupDirSetting is the folder backups go to.
var backupDirSetting = settingDef{
	page: setPageBackup, path: "backup.dir", label: "Folder for backups",
	help:      "Where backups go. Empty is \"" + backupsDir + "\" in the configuration folder; a relative path starts there.",
	field:     true,
	column:    "Folder:",
	dir:       true,
	fieldHint: errFolderField,
	options: func(s *app.Settings) (values, labels []string) {
		return []string{s.Backup.Dir}, []string{s.Backup.Dir}
	},
	get:   func(s *app.Settings) string { return s.Backup.Dir },
	set:   func(s *app.Settings, v string) { s.Backup.Dir = v },
	free:  freeFolder,
	apply: (*Window).readBackups,
	note: func(u *Window) (string, bool) {
		if u.settingsPath == "" {
			return "", false
		}
		return i18n.Tf("In use: %s", backupDirOf(u.settings.Backup.Dir, filepath.Dir(u.settingsPath))), false
	},
}

// backupAction is the button that makes a backup.
var backupAction = setAction{
	page: setPageBackup, label: "Back up the settings",
	help:   "Settings, keys, toolbars, menus, presets, favorites, themes and session in a new ZIP file.",
	button: "Back up now", icon: uiicons.MenuSave,
	line: backupCmd + " SAVE",
	note: func(*Window) (string, bool) {
		return i18n.T("Not encrypted: paths, favorites and open tabs can be read in it."), false
	},
}

// backupDirOf returns the folder for backups for the setting backup.dir and
// the configuration folder dir.
func backupDirOf(setting, dir string) string {
	switch {
	case setting == "":
		return filepath.Join(dir, backupsDir)
	case filepath.IsAbs(setting):
		return filepath.Clean(setting)
	}
	return filepath.Join(dir, setting)
}

// registerBackupCommand registers Backup: SAVE writes the configuration to a
// new ZIP file, in the folder of backup.dir or as TO says, and shows its path;
// RESTORE puts back the one of FROM or the file under the cursor
// (backuprestore.go), ONLY preselecting parts of it (backupparts.go).
func registerBackupCommand(r *command.Registry[*cmdCtx]) {
	r.Register(command.Spec[*cmdCtx]{
		Name: backupCmd,
		Args: append(flags("SAVE", "RESTORE"),
			command.ArgSpec{Name: "TO", Kind: command.Path}, command.ArgSpec{Name: "FROM", Kind: command.Path, Files: true},
			command.ArgSpec{Name: "ONLY", Kind: command.String}),
		CheckArgs: func(a command.Args) error {
			what, err := one(backupCmd, a, "SAVE", "RESTORE")
			switch {
			case err != nil:
				return err
			case a.Has("TO") && what != "SAVE":
				return fmt.Errorf("%s: TO needs SAVE", backupCmd)
			case a.Has("FROM") && what != "RESTORE":
				return fmt.Errorf("%s: FROM needs RESTORE", backupCmd)
			case a.Has("ONLY") && what != "RESTORE":
				return fmt.Errorf("%s: ONLY needs RESTORE", backupCmd)
			}
			return nil
		},
		Enabled: func(c *cmdCtx, a command.Args) error {
			if a.Has("RESTORE") && !a.Has("FROM") && len(c.Items()) != 1 {
				return notHere(backupCmd)
			}
			return nil
		},
		Run: func(c *cmdCtx, a command.Args) error {
			if a.Has("RESTORE") {
				return runRestore(c, a)
			}
			return runBackup(c, a)
		},
	})
}

func runBackup(c *cmdCtx, a command.Args) error {
	u := c.u
	session := u.session()
	setting, base := u.settings.Backup.Dir, c.p.l.Path
	to, hasTo := a.Marked("TO"), a.Has("TO")
	saved := u.configSaved()
	return c.later(func() (func() error, error) {
		path, err := writeBackup(session, saved, false, func(data []byte, dir string, now time.Time) (string, error) {
			if hasTo {
				return saveBackupTo(base, to, data, now)
			}
			return backup.SaveIn(backupDirOf(setting, dir), now, "", data)
		})
		if err != nil {
			return nil, err
		}
		return func() error {
			u.readBackups()
			d := dwidget.Dialog{Title: i18n.T("Backup"), Text: i18n.Tf("Written to:\n%s", path),
				Buttons: []string{i18n.T("Show in folder"), i18n.T("OK")}, Cancel: dumpOK}
			u.ask(d, dumpOK, func(r dwidget.DialogResult) {
				if r.Button == dumpShow {
					u.showConfigFile(c.p, path)
				}
			})
			return nil
		}, nil
	})
}

// saveBackupTo writes the backup data as TO of Backup says: into an existing
// folder, or as a new ZIP file. A relative path starts at base.
func saveBackupTo(base, to string, data []byte, now time.Time) (string, error) {
	path, into, err := resolveTo(base, to, true)
	if err != nil {
		return "", err
	}
	if into {
		return backup.SaveIn(path, now, "", data)
	}
	if !strings.EqualFold(filepath.Ext(path), backup.Ext) {
		return "", i18n.Errorf("TO: %s is neither a folder nor a name ending with %s", quoteName(path), backup.Ext)
	}
	err = backup.SaveAs(path, data)
	if errors.Is(err, fs.ErrExist) {
		return "", i18n.Errorf("TO: %s exists already; a backup never replaces a file", quoteName(path))
	}
	return path, err
}

// writeBackup makes the backup and hands it to save with the configuration
// folder and the time. saved reports whether all changes are on disk;
// noteAbsent is backup.Source.NoteAbsent. It touches the disk: not on the UI thread.
func writeBackup(session Session, saved func() bool, noteAbsent bool, save func(data []byte, dir string, now time.Time) (string, error)) (string, error) {
	for end := time.Now().Add(backupSaveWait); !saved(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			return "", i18n.Errorf("the last changes are still being saved; try again later")
		}
	}
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	sess, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return "", fmt.Errorf("%s: %w", sessionFile, err)
	}
	now := backupNow()
	data, err := backup.Build(backup.Source{
		Dir:    dir,
		Files:  slices.Sorted(maps.Keys(configWatches)),
		Themes: themesDir,
		Langs:  langDir,
		Extra:  map[string][]byte{sessionFile: append(sess, '\n')},

		NoteAbsent: noteAbsent,
	}, backup.Manifest{Version: version.Version(), Platform: version.Target(), Created: now})
	if err != nil {
		return "", err
	}
	return save(data, dir, now)
}

// configSaved returns a function that reports whether no change of a
// configuration file is still being saved; it may run on any goroutine.
func (u *Window) configSaved() func() bool {
	idle := []func() bool{
		u.settingsSaver.idle, u.keymapSaver.idle, u.toolbarsSaver.idle, u.ctxMenuSaver.idle,
		u.presetsSaver.idle, u.renamePresetsSaver.idle, u.filterPresetsSaver.idle, u.groupsSaver.idle,
		u.favorites.Idle,
	}
	return func() bool {
		return !slices.ContainsFunc(idle, func(f func() bool) bool { return !f() })
	}
}
