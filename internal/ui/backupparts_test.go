package ui

import (
	"errors"
	"image"
	"image/png"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/backup"
	"github.com/waringer/DuxNav/internal/i18n"
)

// allParts is a backup with something in every part.
func allParts() map[string]string {
	files := map[string]string{
		themesDir + "/my/theme.json":     `{}`,
		themesDir + "/my/icons/copy.svg": `<svg/>`,
		langDir + "/fr.po":               "",
		sessionFile:                      `{"version": 2}`,
	}
	for name := range configWatches {
		files[name] = `{"version": 1}`
	}
	return files
}

// TestBackupParts: every configuration file, the themes and the session are
// in exactly one part; names and keys tell the parts apart.
func TestBackupParts(t *testing.T) {
	files := allParts()
	for name := range files {
		n := 0
		for _, p := range backupParts {
			if p.has(name) {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s is in %d parts", name, n)
		}
	}
	names, keys := map[string]bool{}, map[key.Name]bool{"A": true}
	for _, p := range backupParts {
		if names[p.name] || keys[p.key] || p.key == "" || p.label == "" {
			t.Errorf("part %+v is ambiguous", p)
		}
		names[p.name], keys[p.key] = true, true
		if !slices.ContainsFunc(slices.Collect(maps.Keys(files)), p.has) {
			t.Errorf("part %s has no file", p.name)
		}
	}
}

func TestParseParts(t *testing.T) {
	got, err := parseParts(" Toolbars, keymap,,TOOLBARS ")
	if err != nil || !slices.Equal(partLabels(got), []string{"Toolbars", "Keys and mouse"}) {
		t.Errorf("%v, %v", got, err)
	}
	for _, s := range []string{"", " , ", "foo", "keymap,foo"} {
		if _, err := parseParts(s); err == nil || !strings.Contains(err.Error(), "settings, keymap, toolbars") {
			t.Errorf("%q: %v", s, err)
		}
	}
}

// TestRestoreParts: "Everything" sets and clears all parts and follows
// them; without any the question stays; only the chosen ones are restored,
// and the report names them.
func TestRestoreParts(t *testing.T) {
	d, dir, closes := restoreDriver(t, allParts())
	u := d.u
	d.askedRestore("Backup RESTORE FROM=x.zip")
	if got := d.partsAsked(); strings.Count(got, "*") != len(backupParts) || !u.dlg.OptionChecked() {
		t.Fatalf("parts %q", got)
	}
	d.key("K", key.ModAlt)
	if u.dlg.OptionChecked() {
		t.Error("everything, but not the keys")
	}
	d.key("K", key.ModAlt)
	if !u.dlg.OptionChecked() {
		t.Error("all parts, but not everything")
	}
	d.key(key.NameSpace, 0)
	if got := d.partsAsked(); strings.Contains(got, "*") {
		t.Fatalf("parts %q", got)
	}
	d.goRestore()
	d.idle(50 * time.Millisecond)
	if !u.dlg.IsOpen() || u.dlg.Error() != "Choose at least one part." {
		t.Fatalf("nothing chosen: open %v, message %q", u.dlg.IsOpen(), u.dlg.Error())
	}
	if _, err := os.Stat(filepath.Join(dir, "backups")); err == nil {
		t.Error("a backup for nothing")
	}
	d.key("A", key.ModAlt)
	if got := d.partsAsked(); strings.Count(got, "*") != len(backupParts) {
		t.Fatalf("parts %q", got)
	}
	d.key("A", key.ModAlt)
	d.key("O", key.ModAlt)
	d.key("H", key.ModAlt)
	d.key("L", key.ModAlt)
	d.key(key.NameReturn, 0) // the button is still selected
	d.waitFor("the restart", func() bool { d.frame(); return closes.Load() == 1 })
	want := []string{langDir + "/fr.po", themesDir + "/my/icons/copy.svg", themesDir + "/my/theme.json", toolbarsFile}
	if got := slices.Sorted(maps.Keys(u.restore.files)); !slices.Equal(got, want) {
		t.Errorf("files %v", got)
	}
	if got := u.restore.parts; !slices.Equal(got, []string{"toolbars", "themes", "languages"}) {
		t.Errorf("the next start gets the parts %q, want their names", got)
	}
	out := u.restore.Apply()
	u.dropRestart()
	u.reportRestored(out)
	d.dialogIs(i18n.T(restoreTitle))
	if !strings.Contains(u.dlg.Text, "Only these parts: Toolbars, Own themes, Language files\n") {
		t.Errorf("report %q", u.dlg.Text)
	}
}

// TestRestorePartsRemoved: a file that did not exist then is removed only if
// its part is chosen.
func TestRestorePartsRemoved(t *testing.T) {
	d, dir, closes := restoreDriver(t, map[string]string{
		app.SettingsFile:    `{"version": 1}`,
		backup.ManifestFile: `{"format": 1, "absent": ["` + keymapFile + `", "` + filterPresetsFile + `", "` + presetsFile + `"]}`,
	})
	for _, name := range []string{keymapFile, filterPresetsFile} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(`{"version": 1}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d.askedRestore("Backup RESTORE FROM=x.zip")
	if got := d.partsAsked(); got != "*Settings *Keys and mouse *Filters" {
		t.Errorf("parts %q", got)
	}
	d.key("K", key.ModAlt)
	if n := d.u.dlg.Note; n != "Did not exist then, will be removed: Filters" {
		t.Errorf("note %q", n)
	}
	d.goRestore()
	d.waitFor("the restart", func() bool { d.frame(); return closes.Load() == 1 })
	if got := d.u.restore.remove; !slices.Equal(got, []string{filterPresetsFile}) {
		t.Errorf("removes %v", got)
	}
}

// TestRestoreOnly: ONLY sets the check boxes; what the backup lacks is
// named, and if it lacks all there is no question.
func TestRestoreOnly(t *testing.T) {
	d, _, _ := restoreDriver(t, map[string]string{app.SettingsFile: `{"version": 1}`, keymapFile: `{"version": 1}`})
	u := d.u
	d.askedRestore("Backup RESTORE FROM=x.zip ONLY=Keymap,favorites")
	if got := d.partsAsked(); got != "Settings *Keys and mouse" || u.dlg.OptionChecked() {
		t.Errorf("parts %q", got)
	}
	if n := u.dlg.Note; n != "Named by ONLY, but not in the backup: Favorites" {
		t.Errorf("note %q", n)
	}
	d.key(key.NameEscape, 0)
	d.settle()
	d.backupFails("Backup RESTORE FROM=x.zip ONLY=favorites", "does not have what ONLY names: Favorites")
	writeZip(t, filepath.Join(u.lister().Path, "empty.zip"), map[string]string{})
	d.backupFails("Backup RESTORE FROM=empty.zip", "nothing in it to restore")
}

// TestRestoreShot renders the question into PNG files, with every part and
// every note, also in a small window, when DUXNAV_BACKUP_SHOT names their common start.
func TestRestoreShot(t *testing.T) {
	out := os.Getenv("DUXNAV_BACKUP_SHOT")
	if out == "" {
		t.Skip("set DUXNAV_BACKUP_SHOT=<start of the files>")
	}
	files := allParts()
	files[app.SettingsFile] = `{"version": 1, "thumbnails": {"cacheDir": "Q:\\Cache\\Thumbnails"}, "backup": {"dir": "Q:\\Backups"}}`
	files[toolbarsFile], files["later.json"] = `{ broken`, `{}`
	delete(files, app.FavoritesFile)
	d, dir, _ := restoreDriver(t, files)
	if err := os.WriteFile(filepath.Join(dir, app.FavoritesFile), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	d.askedRestore("Backup RESTORE FROM=x.zip")
	win, err := headless.NewWindow(1000, 1000)
	if err != nil {
		t.Skipf("headless rendering unavailable: %v", err)
	}
	defer win.Release()
	for _, name := range []string{"light", "dark", "small"} {
		if name == "small" {
			d.wider, d.taller = -600, -160
		} else {
			d.u.setSetting(settingDefs[defIndex(t, "appearance.theme")], name)
		}
		d.idle(200 * time.Millisecond)
		if err := win.Frame(&d.ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rect(0, 0, 1000, 1000))
		if err := win.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(out + "restore-" + name + ".png")
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(png.Encode(f, img), f.Close()); err != nil {
			t.Fatal(err)
		}
		d.key("S", key.ModAlt) // the notes change, the check boxes stay
	}
}
