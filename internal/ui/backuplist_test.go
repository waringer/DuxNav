package ui

import (
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/event"
	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/backup"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/testtemp"
)

// putBackups writes backups made n, n-1 … 1 days after backupNow to dir and
// returns their paths, the newest first.
func putBackups(t *testing.T, dir string, n int) []string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for i := n; i > 0; i-- {
		path := filepath.Join(dir, backup.Name(backupNow().AddDate(0, 0, i), "", 1))
		writeZip(t, path, map[string]string{keymapFile: `{"version": 1}`})
		paths = append(paths, path)
	}
	return paths
}

// listed waits until the list shows the backups paths.
func (d *uiDriver) listed(paths ...string) {
	d.t.Helper()
	b := &d.u.setPanel.backups
	d.waitFor("the list "+strings.Join(paths, ", "), func() bool {
		var got []string
		for _, e := range b.items {
			got = append(got, e.Path)
		}
		return b.known && len(b.reads) == 0 && slices.Equal(got, paths)
	})
	d.settleFocus()
}

// backupPage opens the panel at the page Backup, in a window high enough
// for all of it.
func (d *uiDriver) backupPage() {
	d.t.Helper()
	d.taller = 400
	d.openSettings()
	if err := d.u.runCommandOn(d.gtx(), d.u.toolbarTarget(), "Settings PAGE=backup", nil); err != nil {
		d.t.Fatal(err)
	}
	d.settleFocus()
}

// backupRow is a window position in row i of the list.
func (d *uiDriver) backupRow(i int) f32.Point {
	d.t.Helper()
	p := &d.u.setPanel
	tag := p.backups.list.Tag()
	pt, line := d.formPoint(tag), float32(d.u.th.RowHeight)
	// Below the name, the help, the status and the header.
	return pt.Add(f32.Pt(2*line, 4*line+4+float32(i)*line))
}

// cancelRestore waits for the question about the backup path and cancels it.
func (d *uiDriver) cancelRestore(path string) {
	d.t.Helper()
	d.dialogIs(i18n.T(restoreTitle))
	if !strings.HasPrefix(d.u.dlg.Text, path+"\n") {
		d.t.Fatalf("question %q, want %s", d.u.dlg.Text, path)
	}
	d.key(key.NameReturn, 0) // Cancel is the default
	d.settle()
	if d.u.dlg.IsOpen() || d.u.restore != nil {
		d.t.Fatal("not cancelled")
	}
}

// TestBackupList: the page lists the backups of the folder; Enter, a double
// click and the button restore the one of the cursor, a click only moves
// the cursor. The folder has a name that a command line would expand.
func TestBackupList(t *testing.T) {
	backupAt(t)
	d, _ := setPanelDriver(t, `{"version": 1}`)
	u, b := d.u, &d.u.setPanel.backups
	dir := filepath.Join(t.TempDir(), "a %TEMP% {name} b")
	u.setSetting(settingDefs[defIndex(t, "backup.dir")], dir)
	paths := putBackups(t, dir, 15)
	d.backupPage()
	d.listed(paths...)
	if s, bad := b.status(); s != "15 backups, the newest first" || bad || b.cursor != 0 {
		t.Errorf("status %q, cursor %d", s, b.cursor)
	}

	d.click(d.backupRow(2))
	d.settleFocus()
	d.idle(100 * time.Millisecond)
	if b.cursor != 2 || !b.focused || u.dlg.IsOpen() {
		t.Fatalf("click: cursor %d, focused %v, question %v", b.cursor, b.focused, u.dlg.IsOpen())
	}
	d.key(key.NameReturn, 0)
	d.cancelRestore(paths[2])
	d.settleFocus()
	if !b.focused {
		t.Fatal("the list has no focus after the question")
	}

	for _, c := range []struct {
		key  key.Name
		want int
	}{{key.NameDownArrow, 3}, {key.NameUpArrow, 2}, {key.NameEnd, 14}, {key.NameDownArrow, 14}, {key.NameHome, 0},
		{key.NameUpArrow, 0}, {key.NamePageDown, b.list.PageRows()}, {key.NamePageUp, 0}} {
		d.key(c.key, 0)
		if b.cursor != c.want {
			t.Errorf("%s: cursor %d, want %d", c.key, b.cursor, c.want)
		}
	}

	d.now += time.Second
	d.click(d.backupRow(4))
	d.click(d.backupRow(4))
	d.cancelRestore(paths[4])

	pt := d.formPoint(&b.restore.Clickable)
	d.click(pt.Add(f32.Pt(20, 0)))
	d.cancelRestore(paths[4])

	// The backup made before a restore is in the list at once.
	u.closeWindow = func() {}
	d.settleFocus()
	d.key(key.NameReturn, 0)
	d.dialogIs(i18n.T(restoreTitle))
	d.goRestore()
	d.waitFor("the backup before", func() bool { return len(b.items) == 16 && b.items[15].Mark == backup.BeforeRestore })
}

// TestBackupListRead: the list is read when the page, the panel or a search
// shows it, after a backup, and for another folder; the cursor stays on its
// backup.
func TestBackupListRead(t *testing.T) {
	at := backupAt(t)
	var reads atomic.Int32
	old := listBackups
	listBackups = func(dir string) ([]backup.Entry, error) { reads.Add(1); return backup.List(dir) }
	t.Cleanup(func() { listBackups = old })
	d, file := setPanelDriver(t, `{"version": 1}`)
	u, p := d.u, &d.u.setPanel
	b := &p.backups
	def := filepath.Join(filepath.Dir(file), "backups")
	run := func(line string) {
		t.Helper()
		if err := u.runCommandOn(d.gtx(), u.toolbarTarget(), line, nil); err != nil && !errors.Is(err, errPending) {
			t.Fatalf("%s: %v", line, err)
		}
		d.settleFocus()
	}
	run("Backup SAVE")
	first := filepath.Join(def, backup.Name(at, "", 1))
	d.backedUp(first)
	d.openSettings()
	d.idle(50 * time.Millisecond)
	if reads.Load() != 0 {
		t.Error("read without being shown")
	}
	d.taller = 400
	run("Settings PAGE=backup")
	d.listed(first)
	run("Backup SAVE")
	second := filepath.Join(def, backup.Name(at, "", 2))
	d.backedUp(second)
	d.listed(second, first)
	if b.cursor != 1 {
		t.Errorf("a new backup: cursor %d, want 1", b.cursor)
	}

	// The panel opens again at this page; the search shows it too.
	if err := testtemp.Remove(first); err != nil {
		t.Fatal(err)
	}
	run("Settings CLOSE")
	d.openSettings()
	d.listed(second)
	run("Settings PAGE=lister")
	third := putBackups(t, def, 1)[0]
	d.search("restore a backup")
	if !slices.Contains(p.formItems(), backupListItem) || p.hits.count() != 1 {
		t.Fatalf("search: %v", p.formItems())
	}
	d.listed(third, second)
	d.search("restart") // of the help, but of others too
	if !slices.Contains(p.formItems(), backupListItem) {
		t.Error("the help is not searched")
	}
	run("Settings PAGE=backup")

	// Another folder, by the setting and by the file.
	other := t.TempDir()
	paths := putBackups(t, other, 2)
	u.setSetting(settingDefs[defIndex(t, "backup.dir")], other)
	d.listed(paths...)
	s := u.settings
	s.Backup.Dir = ""
	doc, err := app.SettingsDocOf(s)
	if err != nil {
		t.Fatal(err)
	}
	u.settingsSaver.wait()
	u.reloadSettings(settingsRead{s: s, doc: doc})
	d.listed(third, second)
}

// TestBackupListEmpty: Tab goes through the list and its button only with
// backups; without, or if the folder cannot be read, the page says so.
func TestBackupListEmpty(t *testing.T) {
	backupAt(t)
	d, file := setPanelDriver(t, `{"version": 1}`)
	u, p := d.u, &d.u.setPanel
	b := &p.backups
	d.backupPage()
	d.listed()
	if s, bad := b.status(); s != "No backups in this folder." || bad {
		t.Errorf("status %q", s)
	}
	stops := len(p.focusStops())
	d.click(d.formPoint(&b.restore.Clickable).Add(f32.Pt(20, 0)))
	d.idle(50 * time.Millisecond)
	if u.dlg.IsOpen() || d.tq().IsOpen() {
		t.Error("the grey button does something")
	}

	paths := putBackups(t, filepath.Join(filepath.Dir(file), "backups"), 1)
	u.readBackups()
	d.listed(paths...)
	if s, _ := b.status(); s != "1 backup" {
		t.Errorf("status %q", s)
	}
	if got := p.focusStops(); len(got) != stops+2 {
		t.Fatalf("%d stops, want %d", len(got), stops+2)
	}
	u.setSettingsPage(d.gtx(), setPageBackup)
	d.settleFocus()
	for _, want := range []event.Tag{p.fields[defIndex(t, "backup.dir")].edit.Tag(), &p.actions[actionIndex(t, "Backup SAVE")].Clickable,
		b.list.Tag(), &b.restore.Clickable, p.search.Tag()} {
		d.key(key.NameTab, 0)
		d.settleFocus()
		if k := p.focusedStop(); k < 0 || p.focusStops()[k] != want {
			t.Fatalf("Tab: stop %d", k)
		}
	}
	d.key(key.NameTab, key.ModShift)
	d.settleFocus()
	d.key(key.NameReturn, 0) // the button
	d.cancelRestore(paths[0])

	// Gone meanwhile: a dialog, and the list without it.
	if err := testtemp.Remove(paths[0]); err != nil {
		t.Fatal(err)
	}
	d.click(d.backupRow(0))
	d.settleFocus()
	d.key(key.NameReturn, 0)
	d.dialogIs("Command failed") // not in the tab, which the panel hides
	d.key(key.NameReturn, 0)
	d.listed()
	if b.focused {
		t.Error("the empty list keeps the focus")
	}

	// Gone while the list has the focus: the pages take it.
	paths = putBackups(t, filepath.Dir(paths[0]), 1)
	u.readBackups()
	d.listed(paths...)
	d.now += time.Second
	d.click(d.backupRow(0))
	d.settleFocus()
	if err := testtemp.Remove(paths[0]); err != nil || !b.focused {
		t.Fatal(err, b.focused)
	}
	u.readBackups()
	d.listed()
	if b.focused || !p.pages.Focused() {
		t.Error("the empty list keeps the focus")
	}

	u.setSetting(settingDefs[defIndex(t, "backup.dir")], file) // no folder
	d.clickAction(actionIndex(t, "Backup SAVE"))
	d.dialogIs("Command failed")
	d.key(key.NameReturn, 0)
	d.waitFor("the error", func() bool { return b.err != nil })
	if s, bad := b.status(); s != "The folder cannot be read: it is not a folder" || !bad {
		t.Errorf("status %q", s)
	}
}

// TestBackupListHangs: a folder that does not answer is reported and read
// only once at a time; its late answer counts only while it is set.
func TestBackupListHangs(t *testing.T) {
	backupAt(t)
	setLaterLimit(t, 50*time.Millisecond)
	hang, fine := t.TempDir(), t.TempDir()
	late, paths := putBackups(t, hang, 2), putBackups(t, fine, 1)
	answer := make(chan struct{})
	var reads atomic.Int32
	old := listBackups
	listBackups = func(dir string) ([]backup.Entry, error) {
		if dir == hang {
			reads.Add(1)
			<-answer
		}
		return backup.List(dir)
	}
	t.Cleanup(func() { listBackups = old })
	d, _ := setPanelDriver(t, `{"version": 1}`)
	u, b := d.u, &d.u.setPanel.backups
	set := func(dir string) { u.setSetting(settingDefs[defIndex(t, "backup.dir")], dir) }
	set(hang)
	d.backupPage()
	slow := func() bool { s, bad := b.status(); return bad && strings.Contains(s, "no answer") }
	d.waitFor("the time limit", slow)
	set(fine)
	d.listed2(paths[0])
	answer <- struct{}{}
	d.waitFor("the late answer", func() bool { return len(b.reads) == 0 })
	if len(b.items) != 1 || b.items[0].Path != paths[0] {
		t.Fatalf("the answer of the folder before is shown: %v", b.items)
	}
	reads.Store(0)
	set(hang)
	d.waitFor("the time limit again", slow)
	set(fine)
	d.listed2(paths[0])
	set(hang)
	d.settleFocus()
	if s, bad := b.status(); !bad || len(b.items) != 0 {
		t.Errorf("back at the folder: %q, %d backups", s, len(b.items))
	}
	if reads.Load() != 1 {
		t.Errorf("%d reads at once", reads.Load())
	}
	set(fine)
	d.listed2(paths[0])
	answer <- struct{}{}
	d.waitFor("the second late answer", func() bool { return len(b.reads) == 0 })
	d.listed(paths...)
	set(hang)
	d.idle(20 * time.Millisecond)
	u.readBackups() // meanwhile: once more
	close(answer)
	d.listed(late...)
	if reads.Load() != 3 {
		t.Errorf("%d reads, want 3", reads.Load())
	}
}

// listed2 is listed for one backup while another folder is still read.
func (d *uiDriver) listed2(path string) {
	d.t.Helper()
	b := &d.u.setPanel.backups
	d.waitFor(path, func() bool { return len(b.items) == 1 && b.items[0].Path == path })
}

// TestBackupListShot renders the page into PNG files (light and dark) when
// DUXNAV_BACKUP_SHOT names their common start.
func TestBackupListShot(t *testing.T) {
	out := os.Getenv("DUXNAV_BACKUP_SHOT")
	if out == "" {
		t.Skip("set DUXNAV_BACKUP_SHOT=<start of the files>")
	}
	at := backupAt(t)
	d, file := setPanelDriver(t, `{"version": 1}`)
	dir := filepath.Join(filepath.Dir(file), "backups")
	putBackups(t, dir, 3)
	for n, mark := range []string{"", backup.BeforeRestore} {
		writeZip(t, filepath.Join(dir, backup.Name(at, mark, n+1)), map[string]string{keymapFile: `{"version": 1}`})
	}
	d.backupPage()
	d.waitFor("the list", func() bool { return len(d.u.setPanel.backups.items) == 5 })
	d.click(d.backupRow(1))
	win, err := headless.NewWindow(1000, 1000)
	if err != nil {
		t.Skipf("headless rendering unavailable: %v", err)
	}
	defer win.Release()
	for _, mode := range []string{"light", "dark"} {
		d.u.setSetting(settingDefs[defIndex(t, "appearance.theme")], mode)
		d.idle(200 * time.Millisecond)
		if err := win.Frame(&d.ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rect(0, 0, 1000, 1000))
		if err := win.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(out + mode + ".png")
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(png.Encode(f, img), f.Close()); err != nil {
			t.Fatal(err)
		}
	}
}
