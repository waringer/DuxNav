package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/backup"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// The restore of a backup (Backup RESTORE): the file is read and checked, a
// question says what it does, the configuration as it is goes into a backup
// of its own, and DuxNav closes. main then puts the files in place
// (Restore.Apply), when nothing here reads or writes them any more, and
// starts DuxNav anew, which says how it went (reportRestored).

// The buttons of the question before a restore.
const (
	restoreGo = iota
	restoreCancel
)

// folderWait is how long a restore waits for a folder of the settings to
// answer whether it is there; a variable for the tests.
var folderWait = 3 * time.Second

// Restore is a backup to be put in place once the window is closed.
type Restore struct {
	from   string // the backup
	saved  string // the backup of the configuration as it was
	dir    string // the configuration folder
	files  map[string][]byte
	remove []string
	parts  []string // see restored.Parts
}

// restored is what came of a Restore, for the next start (JSON).
type restored struct {
	From  string `json:"from"`
	Saved string `json:"saved"`
	Error string `json:"error,omitempty"`
	// Parts are the names of the parts restored, if not all of the backup:
	// the next start may speak another language.
	Parts []string `json:"parts,omitempty"`
}

// Apply puts the backup in place, or leaves all as it was if that fails. It
// returns the outcome for Since.Restored.
func (r *Restore) Apply() string {
	res := restored{From: r.from, Saved: r.saved, Parts: r.parts}
	if err := backup.Apply(r.dir, r.files, r.remove); err != nil {
		dlog.Errorf("restore: %s: %v", r.from, err)
		// The settings are as before, so the next start has this language.
		res.Error = i18n.ErrText(err)
	} else {
		dlog.Printf("restore: %s restored", r.from)
	}
	data, err := json.Marshal(res)
	if err != nil {
		dlog.Errorf("restore: %v", err)
	}
	return string(data)
}

// reportRestored says in a dialog what came of the restore before this
// start (Restore.Apply); "" is none.
func (u *Window) reportRestored(outcome string) {
	if outcome == "" {
		return
	}
	var r restored
	if err := json.Unmarshal([]byte(outcome), &r); err != nil {
		dlog.Errorf("restore: outcome: %v", err)
		return
	}
	if r.Error != "" {
		u.showError(i18n.T(restoreTitle), i18n.Tf("The backup was not restored:\n%s\n\n%s\n\nThe settings before the restore are in:\n%s", r.From, r.Error, r.Saved))
		return
	}
	s := i18n.Tf("Restored from:\n%s\n\nThe settings before are in:\n%s", r.From, r.Saved)
	if len(r.Parts) > 0 {
		s = i18n.Tf("Restored from:\n%s\n\nOnly these parts: %s\n\nThe settings before are in:\n%s", r.From, strings.Join(namedLabels(r.Parts), ", "), r.Saved)
	}
	u.showError(i18n.T(restoreTitle), s)
}

const restoreTitle = i18n.Msg("Restore settings")

// restorePlan is a backup checked for the question.
type restorePlan struct {
	from, dir  string
	c          *backup.Content
	unread     []string // files this version cannot read
	badSession bool     // it cannot read the session, which is left out
	kept       []string // configuration files here that the backup lacks
	removed    []string // those it says did not exist
	folders    []string // folders of its settings that are not there

	parts []backupPart // what can be restored: in it, or removed
	// only are the parts to preselect; nil is all. lacks are those that are
	// not in parts.
	only  []backupPart
	lacks partList
}

func runRestore(c *cmdCtx, a command.Args) error {
	var from string
	if a.Has("FROM") {
		from = expandPath(a.Marked("FROM"))
		full, ok := winpath.Resolve(folderOf(c.p.l.Path), from)
		if !ok {
			return fmt.Errorf("FROM: %w", notFull(from))
		}
		from = full
	} else {
		items := c.Items()
		if len(items) != 1 {
			return notHere(backupCmd)
		}
		from = items[0]
	}
	var only []backupPart
	if a.Has("ONLY") {
		var err error
		if only, err = parseParts(a.String("ONLY")); err != nil {
			return err
		}
	}
	return c.later(func() (func() error, error) {
		p, err := planRestore(from, only)
		if err != nil {
			return nil, err
		}
		return func() error {
			c.askRestore(p)
			return nil
		}, nil
	})
}

// planRestore reads and checks the backup at path, for a question with the
// parts only preselected (nil: all). It touches the disk: not
// on the UI thread.
func planRestore(path string, only []backupPart) (*restorePlan, error) {
	fail := func(err error) (*restorePlan, error) {
		return nil, i18n.Errorf("%s cannot be restored: %w", quoteName(path), err)
	}
	dir, err := config.Dir()
	if err != nil {
		return nil, err
	}
	if fi, err := winpath.Stat(path); err != nil {
		return fail(err)
	} else if !fi.Mode().IsRegular() {
		return fail(i18n.Errorf("it is not a file"))
	}
	data, err := backup.ReadZip(path)
	if err != nil {
		return fail(err)
	}
	files := slices.Sorted(maps.Keys(configWatches))
	c, err := backup.Read(data, backup.Names{Files: files, Session: sessionFile, Themes: themesDir, Langs: langDir})
	if err != nil {
		return fail(err)
	}
	p := &restorePlan{from: path, dir: dir, c: c, only: only}
	for _, name := range files {
		if data, ok := c.Files[name]; ok {
			if err := configWatches[name].check(data); err != nil {
				p.unread = append(p.unread, name)
			}
			continue
		}
		if _, err := winpath.Lstat(filepath.Join(dir, name)); errors.Is(err, os.ErrNotExist) {
			continue
		}
		if slices.Contains(c.Manifest.Absent, name) {
			p.removed = append(p.removed, name)
		} else {
			p.kept = append(p.kept, name)
		}
	}
	if data, ok := c.Files[sessionFile]; ok && decodes(sessionMigrations)(data) != nil {
		// It would only be set aside at the start, for a new session.
		delete(c.Files, sessionFile)
		p.badSession = true
	}
	for _, part := range backupParts {
		if slices.ContainsFunc(slices.Collect(maps.Keys(c.Files)), part.has) || slices.Contains(p.removed, part.file) {
			p.parts = append(p.parts, part)
		} else if slices.Contains(only, part) {
			p.lacks = append(p.lacks, part)
		}
	}
	switch {
	case len(p.parts) == 0:
		return fail(i18n.Errorf("there is nothing in it to restore"))
	case len(only) > 0 && len(p.lacks) == len(only):
		return fail(i18n.Errorf("it does not have what ONLY names: %w", p.lacks))
	}
	if data, ok := c.Files[app.SettingsFile]; ok {
		if s, err := app.DecodeSettings(data); err == nil {
			for _, f := range []string{s.Thumbnails.CacheDir, s.Backup.Dir} {
				if filepath.IsAbs(f) && !slices.Contains(p.folders, f) && !folderThere(f) {
					p.folders = append(p.folders, f)
				}
			}
		}
	}
	return p, nil
}

// folderThere reports whether the folder path is there and answers within
// folderWait.
func folderThere(path string) bool {
	there := make(chan bool, 1)
	go func() {
		fi, err := winpath.Stat(path)
		there <- err == nil && fi.IsDir()
	}()
	select {
	case ok := <-there:
		return ok
	case <-time.After(folderWait):
		return false
	}
}

// text is the text of the question above the check boxes.
func (p *restorePlan) text() string {
	m := p.c.Manifest
	made := i18n.Tf("Made by DuxNav %s.", m.Version)
	if !m.Created.IsZero() {
		made = i18n.Tf("Made on %s by DuxNav %s.", m.Created.Local().Format("2006-01-02 15:04:05"), m.Version)
	}
	return p.from + "\n" + made + "\n\n" +
		i18n.T("What is checked is replaced and DuxNav restarts. All settings as they are now are backed up first.")
}

// notes is the text below the check boxes: what to know about restoring
// sel, some of p.parts.
func (p *restorePlan) notes(sel []backupPart) string {
	var ps []string
	list := func(format i18n.Msg, names []string) {
		const most = 10
		if len(names) == 0 {
			return
		}
		s := strings.Join(names[:min(len(names), most)], ", ")
		if n := len(names) - most; n > 0 {
			s = i18n.Tf("%s and %d more", s, n)
		}
		ps = append(ps, i18n.Tf(format, s))
	}
	labels := func(files []string, all bool) []string {
		var ls []string
		for _, f := range files {
			if all || slices.ContainsFunc(sel, func(x backupPart) bool { return x.has(f) }) {
				ls = append(ls, partLabel(f))
			}
		}
		return ls
	}
	unread := labels(p.unread, false)
	if p.badSession {
		unread = append(unread, i18n.Tf("%s (left out)", partLabel(sessionFile)))
	}
	list("Named by ONLY, but not in the backup: %s", partLabels(p.lacks))
	list("Not in the backup, stays as it is: %s", labels(p.kept, true))
	list("Did not exist then, will be removed: %s", labels(p.removed, false))
	list("Cannot be read by this version of DuxNav: %s", unread)
	list("Not known to this version, left out: %s", p.c.Unknown)
	if slices.ContainsFunc(sel, func(x backupPart) bool { return x.file == app.SettingsFile }) {
		for _, f := range p.folders {
			list("Folder in its settings that is not found here: %s", []string{f})
		}
	}
	return strings.Join(ps, "\n")
}

// chosen are the parts whose check box is set.
func (p *restorePlan) chosen(checked []bool) []backupPart {
	var sel []backupPart
	for i, part := range p.parts {
		if i < len(checked) && checked[i] {
			sel = append(sel, part)
		}
	}
	return sel
}

// askRestore asks whether to restore p, then does it.
func (c *cmdCtx) askRestore(p *restorePlan) {
	d := dwidget.Dialog{Title: i18n.T(restoreTitle), Text: p.text(),
		Buttons: []string{i18n.T("Restore and restart"), i18n.T("Cancel")}, Cancel: restoreCancel, OptionColumns: 2}
	var checked []bool
	for _, part := range p.parts {
		on := p.only == nil || slices.Contains(p.only, part)
		checked = append(checked, on)
		d.Options = append(d.Options, dwidget.DialogOption{Label: i18n.T(part.label), Key: part.key, Checked: on})
	}
	d.Note = p.notes(p.chosen(checked))
	d.OnOptions = func(d *dwidget.Dialog) {
		on := d.OptionsChecked()
		d.SetOption(!slices.Contains(on, false))
		d.Note = p.notes(p.chosen(on))
	}
	if len(p.parts) > 1 {
		d.Option, d.OptionKey, d.Checked = i18n.T("Everything in the backup"), "A", !slices.Contains(checked, false)
		d.OnOption = func(d *dwidget.Dialog) {
			d.SetOptions(d.OptionChecked())
			d.Note = p.notes(p.chosen(d.OptionsChecked()))
		}
	}
	d.Validate = func(_ *dwidget.Dialog, r dwidget.DialogResult) string {
		if !slices.Contains(r.Options, true) {
			return i18n.T("Choose at least one part.")
		}
		return ""
	}
	c.u.ask(d, restoreCancel, func(r dwidget.DialogResult) {
		if r.Button != restoreGo {
			return
		}
		// Its own run: the command itself is over.
		x := *c
		x.run, x.owner = nil, nil
		x.done = func(err error) {
			if err != nil {
				x.u.cmdError(x.cmdTarget, x.line, err)
			}
		}
		if err := x.restore(p, p.chosen(r.Options)); !errors.Is(err, errPending) {
			x.done(err)
		}
	})
}

// restore backs up the configuration as it is, then closes DuxNav to put the
// parts sel of p in place. If the backup fails, nothing else
// happens.
func (c *cmdCtx) restore(p *restorePlan, sel []backupPart) error {
	u := c.u
	now, saved, setting := u.session(), u.configSaved(), u.settings.Backup.Dir
	return c.later(func() (func() error, error) {
		path, err := writeBackup(now, saved, true, func(data []byte, dir string, at time.Time) (string, error) {
			return backup.SaveIn(backupDirOf(setting, dir), at, backup.BeforeRestore, data)
		})
		if err != nil {
			return nil, i18n.Errorf("nothing was restored, as the settings as they are now cannot be backed up: %w", err)
		}
		return func() error {
			u.readBackups() // that one is new
			if u.dlg.IsOpen() && u.queue().Active() > 0 {
				// confirmQuit asks nothing then.
				return i18n.Errorf("nothing was restored: jobs are running and another question is open")
			}
			out := func(name string) bool {
				return !slices.ContainsFunc(sel, func(x backupPart) bool { return x.has(name) })
			}
			r := &Restore{from: p.from, saved: path, dir: p.dir, files: maps.Clone(p.c.Files)}
			maps.DeleteFunc(r.files, func(name string, _ []byte) bool { return out(name) })
			r.remove = slices.DeleteFunc(slices.Clone(p.removed), out)
			if len(sel) < len(p.parts) {
				r.parts = partNames(sel)
			}
			u.restartWith(r)
			return nil
		}, nil
	})
}
