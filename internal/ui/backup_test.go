package ui

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/backup"
	"github.com/waringer/DuxNav/internal/config"
)

// backupAt sets the time of the backups for the test.
func backupAt(t *testing.T) time.Time {
	t.Helper()
	at := time.Date(2026, 12, 28, 14, 3, 7, 0, time.Local)
	old := backupNow
	backupNow = func() time.Time { return at }
	t.Cleanup(func() { backupNow = old })
	return at
}

// readBackup returns the files in the backup at path by name.
func readBackup(t *testing.T, path string) map[string]string {
	t.Helper()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	got := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		got[f.Name] = string(b)
	}
	return got
}

// backedUp waits for the dialog about the backup at path and closes it.
func (d *uiDriver) backedUp(path string) {
	d.t.Helper()
	d.dialogIs("Backup")
	if d.u.dlg.Text != "Written to:\n"+path {
		d.t.Fatalf("dialog %q, want the path %s", d.u.dlg.Text, path)
	}
	d.key(key.NameReturn, 0) // OK
	d.settle()
	if d.u.dlg.IsOpen() {
		d.t.Fatal("the dialog is still open")
	}
}

// backupFails runs line and waits for the dialog of its error, which contains
// want, and closes it.
func (d *uiDriver) backupFails(line, want string) {
	d.t.Helper()
	d.u.runReported(d.gtx(), d.u.toolbarTarget(), line)
	d.tabDialogIs("Command failed")
	if !strings.Contains(d.tq().Text, want) {
		d.t.Fatalf("%s: dialog %q, want %q", line, d.tq().Text, want)
	}
	d.key(key.NameReturn, 0)
	d.settle()
}

// TestBackupSave: Backup SAVE writes every configuration file as it is, the
// themes and the session as it is now to a new file in the default folder.
func TestBackupSave(t *testing.T) {
	at := backupAt(t)
	d, file := setPanelDriver(t, `{"version": 1}`)
	u, dir := d.u, filepath.Dir(file)
	want := map[string]string{"themes/mine/theme.json": `{"base": "dark"}`, "themes/mine/a.svg": "<svg/>"}
	for name := range configWatches {
		want[name] = "{\"version\": 1, // " + name + "\n}"
	}
	for name, data := range want {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	x := u.toolbarTarget()
	if err := u.runCommandOn(d.gtx(), x, "Backup", nil); err == nil || !strings.Contains(err.Error(), "SAVE") {
		t.Fatalf("Backup without SAVE: %v", err)
	}
	if err := u.runCommandOn(d.gtx(), x, "Backup SAVE", nil); !errors.Is(err, errPending) {
		t.Fatalf("Backup SAVE: %v", err)
	}
	path := filepath.Join(dir, "backups", backup.Name(at, "", 1))
	d.backedUp(path)
	got := readBackup(t, path)
	for name, data := range want {
		if got[name] != data {
			t.Errorf("%s: %q, want %q", name, got[name], data)
		}
	}
	if len(got) != len(want)+2 || got[backup.ManifestFile] == "" {
		t.Errorf("%d files, want %d with the manifest and the session", len(got), len(want)+2)
	}
	var s Session
	if err := json.Unmarshal([]byte(got[sessionFile]), &s); err != nil {
		t.Fatal(err)
	}
	if a, b := canonKey(s), canonKey(u.Snapshot()); a != b {
		t.Errorf("session %s\nwant %s", a, b)
	}

	// "Show in folder" opens a tab there.
	if err := u.runCommandOn(d.gtx(), x, "Backup SAVE", nil); !errors.Is(err, errPending) {
		t.Fatal(err)
	}
	d.dialogIs("Backup")
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.settle()
	if u.lister().Path != filepath.Dir(path) {
		t.Errorf("Show in folder: at %s", u.lister().Path)
	}
}

// TestBackupTo: TO is a folder or a new ZIP file, from the lister; nothing
// is ever replaced.
func TestBackupTo(t *testing.T) {
	at := backupAt(t)
	d, _ := setPanelDriver(t, `{"version": 1}`, "there.zip")
	u, root := d.u, d.u.lister().Path
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ to, path string }{
		{"sub", filepath.Join("sub", backup.Name(at, "", 1))},
		{"sub", filepath.Join("sub", backup.Name(at, "", 2))},
		{"mine.ZIP", "mine.ZIP"},
	} {
		if err := u.runCommandOn(d.gtx(), u.toolbarTarget(), "Backup SAVE TO="+c.to, nil); !errors.Is(err, errPending) {
			t.Fatalf("%s: %v", c.to, err)
		}
		d.backedUp(filepath.Join(root, c.path))
		if readBackup(t, filepath.Join(root, c.path))[backup.ManifestFile] == "" {
			t.Errorf("%s: no manifest", c.path)
		}
	}
	d.backupFails("Backup SAVE TO=there.zip", "exists already")
	if fi, err := os.Stat(filepath.Join(root, "there.zip")); err != nil || fi.Size() != 0 {
		t.Errorf("there.zip was replaced: %v, %v", fi, err)
	}
	d.backupFails("Backup SAVE TO=mine.txt", "neither a folder nor a name ending with .zip")
	d.backupFails("Backup SAVE TO=none\\mine.zip", "not found")
	if _, err := os.Stat(filepath.Join(root, "mine.txt")); err == nil {
		t.Error("mine.txt was written")
	}
}

// TestBackupPage: the page Backup has the folder and the button (Tab,
// Enter, click); the search finds both, and a folder that cannot be made
// shows why.
func TestBackupPage(t *testing.T) {
	at := backupAt(t)
	d, file := setPanelDriver(t, `{"version": 1}`)
	u, p, dir := d.u, &d.u.setPanel, filepath.Dir(file)
	k := actionIndex(t, "Backup SAVE")
	run := func(line string) {
		t.Helper()
		if err := u.runCommandOn(d.gtx(), u.toolbarTarget(), line, nil); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		d.settleFocus()
	}
	d.openSettings()
	run("Settings PAGE=backup")
	if p.pages.Value != setPageBackup {
		t.Fatalf("page %d", p.pages.Value)
	}
	d.key(key.NameTab, 0)
	d.key(key.NameTab, 0)
	d.settleFocus()
	if !p.actionFocused[k] {
		t.Fatal("Tab ×2: the button has no focus")
	}
	d.key(key.NameReturn, 0)
	d.backedUp(filepath.Join(dir, "backups", backup.Name(at, "", 1)))
	d.clickAction(k)
	d.backedUp(filepath.Join(dir, "backups", backup.Name(at, "", 2)))

	// Another folder: relative to the configuration, then absolute.
	abs := filepath.Join(t.TempDir(), "x", "y")
	for _, c := range []struct{ set, dir string }{{"mine", filepath.Join(dir, "mine")}, {abs, abs}} {
		u.setSetting(settingDefs[defIndex(t, "backup.dir")], c.set)
		if note, bad := backupDirSetting.note(u); note != "In use: "+c.dir || bad {
			t.Errorf("note %q", note)
		}
		d.clickAction(k)
		d.backedUp(filepath.Join(c.dir, backup.Name(at, "", 1)))
	}
	u.setSetting(settingDefs[defIndex(t, "backup.dir")], filepath.Join(file, "sub")) // below a file
	d.backupFails("Backup SAVE", "Backup SAVE\n")

	d.search("back up now")
	if !slices.Contains(p.formItems(), actionItem(k)) {
		t.Error("the search does not find the button")
	}
}

// TestBackupWaitsForSave: a change still being saved is in the backup.
func TestBackupWaitsForSave(t *testing.T) {
	at := backupAt(t)
	hold := make(chan struct{})
	old := configSave
	configSave = func(name string, v any) error {
		if name == app.SettingsFile {
			<-hold
		}
		return config.Save(name, v)
	}
	d, file := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	t.Cleanup(func() { u.settingsSaver.wait(); configSave = old })
	if err := u.runCommandOn(d.gtx(), u.toolbarTarget(), "Settings lister.typeAhead=jump", nil); err != nil {
		t.Fatal(err)
	}
	if err := u.runCommandOn(d.gtx(), u.toolbarTarget(), "Backup SAVE", nil); !errors.Is(err, errPending) {
		t.Fatal(err)
	}
	time.AfterFunc(100*time.Millisecond, func() { close(hold) })
	path := filepath.Join(filepath.Dir(file), "backups", backup.Name(at, "", 1))
	d.backedUp(path)
	if s := readBackup(t, path)[app.SettingsFile]; !strings.Contains(s, `"jump"`) {
		t.Errorf("settings.json in the backup: %s", s)
	}
}

// TestBackupSaveHangs: a change that is not saved in time fails the backup.
func TestBackupSaveHangs(t *testing.T) {
	old := backupSaveWait
	backupSaveWait = 20 * time.Millisecond
	t.Cleanup(func() { backupSaveWait = old })
	called := false
	_, err := writeBackup(Session{}, func() bool { return false }, false, func([]byte, string, time.Time) (string, error) {
		called = true
		return "", nil
	})
	if err == nil || !strings.Contains(err.Error(), "still being saved") || called {
		t.Fatalf("error %v, written %v", err, called)
	}
}

// TestBackupKeepsMoved: a backup does not take away that the window was
// moved, which would keep the session from being saved.
func TestBackupKeepsMoved(t *testing.T) {
	backupAt(t)
	d, _ := setPanelDriver(t, `{"version": 1}`)
	u := d.u
	u.moved.Store(true)
	if err := u.runCommandOn(d.gtx(), u.toolbarTarget(), "Backup SAVE", nil); !errors.Is(err, errPending) {
		t.Fatal(err)
	}
	if !u.moved.Load() {
		t.Error("moved is gone")
	}
	d.dialogIs("Backup")
}
