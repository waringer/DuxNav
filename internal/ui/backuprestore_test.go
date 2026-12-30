package ui

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/backup"
	"github.com/waringer/DuxNav/internal/i18n"
)

// writeZip writes a backup of files to path; a manifest is added unless
// files has one.
func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	files = maps.Clone(files)
	if _, ok := files[backup.ManifestFile]; !ok {
		made := time.Date(2026, 12, 28, 13, 0, 0, 0, time.Local) // shown in local time
		files[backup.ManifestFile] = `{"format": 1, "version": "v1", "created": "` + made.Format(time.RFC3339) + `"}`
	}
	for name, data := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(data))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
}

// restoreDriver is a window with the settings and x.zip in the folder of
// its lister; closes counts how often the window is told to close.
func restoreDriver(t *testing.T, files map[string]string) (d *uiDriver, dir string, closes *atomic.Int32) {
	t.Helper()
	backupAt(t)
	d, file := setPanelDriver(t, `{"version": 1}`)
	closes = new(atomic.Int32)
	d.u.closeWindow = func() { closes.Add(1) }
	writeZip(t, filepath.Join(d.u.lister().Path, "x.zip"), files)
	return d, filepath.Dir(file), closes
}

// askedRestore runs line and waits for the question.
func (d *uiDriver) askedRestore(line string) {
	d.t.Helper()
	if err := d.u.runCommandOn(d.gtx(), d.u.toolbarTarget(), line, nil); !errors.Is(err, errPending) {
		d.t.Fatalf("%s: %v", line, err)
	}
	d.dialogIs(i18n.T(restoreTitle))
}

// partsAsked are the check boxes of the parts in the question, * before
// those that are set.
func (d *uiDriver) partsAsked() string {
	var ps []string
	on := d.u.dlg.OptionsChecked()
	for i, o := range d.u.dlg.Options {
		if on[i] {
			ps = append(ps, "*"+o.Label)
		} else {
			ps = append(ps, o.Label)
		}
	}
	return strings.Join(ps, " ")
}

// goRestore presses "Restore and restart" (Cancel is the default).
func (d *uiDriver) goRestore() {
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
}

// TestRestore: the question, the backup before, the restart with the files,
// and the report of the next start; restoring that backup takes away what
// the restore brought.
func TestRestore(t *testing.T) {
	d, dir, closes := restoreDriver(t, map[string]string{
		app.SettingsFile: `{"version": 1, /* mine */ "lister": {"typeAhead": "jump"}}`,
		keymapFile:       `{"version": 1}`,
		sessionFile:      `{"version": 2}`,
	})
	u, zipPath := d.u, filepath.Join(d.u.lister().Path, "x.zip")
	put := filepath.Join(dir, filterPresetsFile)
	if err := os.WriteFile(put, []byte(`{"version": 1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	d.askedRestore("Backup RESTORE FROM=x.zip")
	if s := u.dlg.Text; !strings.Contains(s, zipPath) || !strings.Contains(s, "DuxNav v1") {
		t.Errorf("question %q", s)
	}
	if u.dlg.Note != "Not in the backup, stays as it is: Filters" {
		t.Errorf("note %q", u.dlg.Note)
	}
	if got := d.partsAsked(); got != "*Settings *Keys and mouse *Tabs and window layout" || !u.dlg.OptionChecked() {
		t.Errorf("parts %q", got)
	}
	d.goRestore()
	d.waitFor("the restart", func() bool { d.frame(); return closes.Load() == 1 })
	r := u.restore
	if r == nil || !u.upd.inst.restart {
		t.Fatal("no restore at the restart")
	}
	saved := filepath.Join(dir, "backups", backup.Name(backupNow(), backup.BeforeRestore, 1))
	if r.saved != saved || r.from != zipPath {
		t.Errorf("from %s, saved %s", r.from, r.saved)
	}
	before := readBackup(t, saved)
	if before[app.SettingsFile] != `{"version": 1}` || !strings.Contains(before[backup.ManifestFile], keymapFile) || strings.Contains(before[backup.ManifestFile], filterPresetsFile) {
		t.Errorf("backup before: %q", before)
	}
	out := r.Apply()
	for name, want := range map[string]string{app.SettingsFile: `{"version": 1, /* mine */ "lister": {"typeAhead": "jump"}}`,
		keymapFile: `{"version": 1}`, sessionFile: `{"version": 2}`, filterPresetsFile: `{"version": 1}`} {
		if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(b) != want {
			t.Errorf("%s: %q, %v", name, b, err)
		}
	}
	u.dropRestart()
	u.reportRestored(out)
	d.dialogIs(i18n.T(restoreTitle))
	if s := u.dlg.Text; !strings.Contains(s, "Restored from:\n"+zipPath) || !strings.Contains(s, saved) || strings.Contains(s, "Only") {
		t.Errorf("report %q", s)
	}
	d.key(key.NameReturn, 0)
	d.settle()

	d.askedRestore("Backup RESTORE FROM=" + quoteName(saved))
	if u.dlg.Note != "Did not exist then, will be removed: Keys and mouse" {
		t.Errorf("note %q", u.dlg.Note)
	}
	d.goRestore()
	d.waitFor("the restart", func() bool { d.frame(); return closes.Load() == 2 })
	u.restore.Apply()
	if _, err := os.Stat(filepath.Join(dir, keymapFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s stays: %v", keymapFile, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, app.SettingsFile)); string(b) != `{"version": 1}` {
		t.Errorf("settings %q", b)
	}
}

// TestRestoreCursor: without FROM the file under the cursor; Alt+T leaves
// the session out, Cancel does nothing.
func TestRestoreCursor(t *testing.T) {
	d, dir, closes := restoreDriver(t, map[string]string{sessionFile: `{"version": 2}`, keymapFile: `{"version": 1}`})
	u := d.u
	u.lister().Refresh()
	d.settle()
	d.waitFor("x.zip", func() bool { d.frame(); return u.lister().IndexOf("x.zip") >= 0 })
	u.lister().Cursor = u.lister().IndexOf("x.zip")
	d.askedRestore("Backup RESTORE")
	d.key(key.NameReturn, 0) // Cancel is the default
	d.idle(100 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(dir, "backups")); err == nil || closes.Load() != 0 || u.restore != nil || u.dlg.IsOpen() {
		t.Fatal("cancelled, but something happened")
	}
	d.askedRestore("Backup RESTORE")
	d.key("T", key.ModAlt)
	d.goRestore()
	d.waitFor("the restart", func() bool { d.frame(); return closes.Load() == 1 })
	if got := slices.Collect(maps.Keys(u.restore.files)); !slices.Equal(got, []string{keymapFile}) {
		t.Errorf("files %v", got)
	}
}

// TestRestoreNotes: the question names what cannot be read, what is unknown
// and folders that are missing; a session that cannot be read has no check box.
func TestRestoreNotes(t *testing.T) {
	there, gone := t.TempDir(), filepath.Join(t.TempDir(), "gone")
	quote := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	d, _, _ := restoreDriver(t, map[string]string{
		app.SettingsFile: `{"version": 1, "thumbnails": {"cacheDir": ` + quote(gone) + `}, "backup": {"dir": ` + quote(there) + `}}`,
		keymapFile:       `{"version": 99}`,
		presetsFile:      `{ broken`,
		sessionFile:      `{ broken`,
		"later.json":     `{}`,
	})
	d.askedRestore("Backup RESTORE FROM=x.zip")
	s := d.u.dlg.Note
	for _, want := range []string{"by this version of DuxNav: Keys and mouse, Presets, Tabs and window layout (left out)\n",
		"left out: later.json", "not found here: " + gone} {
		if !strings.Contains(s, want) {
			t.Errorf("%q is not in %q", want, s)
		}
	}
	if got := d.partsAsked(); strings.Contains(s, there) || got != "*Settings *Keys and mouse *Presets" {
		t.Errorf("note %q, parts %q", s, got)
	}
	// Those of a part go with its check box, the others stay.
	d.key("S", key.ModAlt)
	d.key("K", key.ModAlt)
	s = d.u.dlg.Note
	if strings.Contains(s, gone) || strings.Contains(s, "Keys") || !strings.Contains(s, "DuxNav: Presets, Tabs") || !strings.Contains(s, "later.json") {
		t.Errorf("note without two parts %q", s)
	}
}

// TestRestoreFails: a file that is no backup, and a backup before that
// cannot be written, change nothing and say why.
func TestRestoreFails(t *testing.T) {
	d, dir, closes := restoreDriver(t, map[string]string{keymapFile: `{"version": 1}`})
	u, root := d.u, d.u.lister().Path
	writeZip(t, filepath.Join(root, "other.zip"), map[string]string{backup.ManifestFile: `{}`})
	d.backupFails("Backup RESTORE FROM=other.zip", "it is no backup of DuxNav")
	d.backupFails("Backup RESTORE FROM=none.zip", "cannot be restored")
	d.backupFails("Backup RESTORE FROM=.", "it is not a file")
	for _, line := range []string{"Backup RESTORE TO=x.zip", "Backup SAVE FROM=x.zip", "Backup SAVE RESTORE", "Backup SAVE ONLY=keymap",
		"Backup RESTORE FROM=x.zip ONLY=foo", "Backup RESTORE FROM=x.zip ONLY=\",\""} {
		if err := u.runCommandOn(d.gtx(), u.toolbarTarget(), line, nil); err == nil || errors.Is(err, errPending) {
			t.Errorf("%s: %v", line, err)
		}
	}
	u.setSetting(settingDefs[defIndex(t, "backup.dir")], filepath.Join(root, "x.zip", "sub")) // below a file
	d.askedRestore("Backup RESTORE FROM=x.zip")
	d.goRestore()
	d.tabDialogIs("Command failed")
	if !strings.Contains(d.tq().Text, "nothing was restored") {
		t.Errorf("dialog %q", d.tq().Text)
	}
	if _, err := os.Stat(filepath.Join(dir, keymapFile)); err == nil || closes.Load() != 0 || u.restore != nil {
		t.Error("something was restored")
	}
}

// TestRestoreReportsError: a restore that failed says why after the start.
func TestRestoreReportsError(t *testing.T) {
	d, dir, _ := restoreDriver(t, map[string]string{})
	if err := os.Mkdir(filepath.Join(dir, keymapFile), 0o755); err != nil { // in the way
		t.Fatal(err)
	}
	r := &Restore{from: "the.zip", saved: "before.zip", dir: dir, files: map[string][]byte{keymapFile: []byte("{}")}}
	d.u.reportRestored(r.Apply())
	d.dialogIs(i18n.T(restoreTitle))
	if s := d.u.dlg.Text; !strings.Contains(s, "was not restored:\nthe.zip") || !strings.Contains(s, keymapFile+" cannot be read") || !strings.Contains(s, "before.zip") {
		t.Errorf("report %q", s)
	}
}

// TestRestoreJobs: a running job asks as on closing; kept running, nothing
// is restored. A restart taken back (a job started meanwhile) drops the
// restore, and one for an update has none.
func TestRestoreJobs(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	backupAt(t)
	d.useQueue(&fakeRecycle{block: true})
	d.settleFocus()
	closes := new(atomic.Int32)
	u := d.u
	u.closeWindow = func() { closes.Add(1) }
	l := u.lister()
	writeZip(t, filepath.Join(l.Path, "x.zip"), map[string]string{keymapFile: `{"version": 1}`})
	u.remove(l, []string{l.Join("a.txt")}, false)
	d.waitFor("job running", func() bool { return u.queue().Active() == 1 })

	d.askedRestore("Backup RESTORE FROM=x.zip")
	d.goRestore()
	d.dialogIs("Jobs are running")
	d.key(key.NameReturn, 0) // default: keep running
	d.idle(100 * time.Millisecond)
	if closes.Load() != 0 || u.restore != nil || u.upd.inst.restart || u.queue().Active() != 1 {
		t.Fatal("kept running, but it restarts")
	}
	d.askedRestore("Backup RESTORE FROM=x.zip")
	d.goRestore()
	d.dialogIs("Jobs are running")
	d.goRestore() // Cancel jobs and quit
	d.waitFor("the restart", func() bool { d.frame(); return closes.Load() == 1 })
	if u.restore == nil {
		t.Fatal("no restore")
	}
	u.dropRestart()
	if u.restore != nil || u.upd.inst.restart {
		t.Error("the restart was not taken back")
	}
	u.restore = &Restore{}
	u.restartForUpdate()
	if u.restore != nil {
		t.Error("an update restores")
	}
}

// TestConfigChecks: every configuration file can be checked for a restore.
func TestConfigChecks(t *testing.T) {
	for name, w := range configWatches {
		data := []byte("{ // x\n\"version\": 0}")
		was := string(data)
		if err := w.check(data); err != nil || string(data) != was {
			t.Errorf("%s: %v, data %q", name, err, data)
		}
		if w.check([]byte(`{"version": 99}`)) == nil {
			t.Errorf("%s: a newer version is fine", name)
		}
	}
}
