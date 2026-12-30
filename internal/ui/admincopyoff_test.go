package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
)

// allowCopies switches lister.adminCopies as the panel does.
func (d *uiDriver) allowCopies(on bool) {
	d.t.Helper()
	i := slices.IndexFunc(settingDefs, func(s settingDef) bool { return s.path == "lister.adminCopies" })
	if i < 0 {
		d.t.Fatal("no setting")
	}
	settingDefs[i].switchTo(&d.u.settings, on)
	settingDefs[i].apply(d.u)
}

// Without the setting no copy is offered; the way to turn it on is told.
func TestAdminCopiesOff(t *testing.T) {
	c, s := recordCopies(t), recordAdmin(t, nil)
	d := adminViewer(t, newContentFS(t))
	ask := &d.tv().ask
	d.activateAsk("a.txt")
	if !slices.Equal(ask.dlg.Buttons, []string{"Open as administrator", "Cancel"}) || ask.dlg.Cancel != 1 ||
		!strings.Contains(ask.dlg.Text, english(adminCopiesLabel)) || strings.Contains(ask.dlg.Text, "read-only") {
		t.Fatalf("%q %d %q", ask.dlg.Buttons, ask.dlg.Cancel, ask.dlg.Text)
	}
	d.settleFocus()
	d.key(key.NameReturn, 0) // Cancel is selected
	d.waitFor("the end of the question", func() bool { return !ask.dlg.IsOpen() })
	d.settle()
	if len(s.calls()) != 0 {
		t.Fatalf("Enter started %q", s.calls())
	}
	d.activateAsk("a.txt")
	d.choosePrevious()
	d.waitFor("the start", func() bool { return len(s.calls()) == 1 })
	d.settle()

	d.activateAsk("z.bin") // no program
	if ask.dlg.Title != "Cannot open z.bin" || !slices.Equal(ask.dlg.Buttons, []string{"OK"}) ||
		!strings.Contains(ask.dlg.Text, "no program for it") || !strings.Contains(ask.dlg.Text, english(adminCopiesLabel)) {
		t.Errorf("%q %q %q", ask.dlg.Title, ask.dlg.Buttons, ask.dlg.Text)
	}
	if n, o := c.counts(); n+o != 0 {
		t.Errorf("%d copied, %d opened", n, o)
	}
}

// Turned off while the question is open, no copy is made.
func TestAdminCopiesOffAsked(t *testing.T) {
	c := recordCopies(t)
	d := adminViewer(t, newContentFS(t))
	d.allowCopies(true)
	d.activateAsk("a.txt")
	d.allowCopies(false)
	d.settleFocus()
	d.key(key.NameReturn, 0)
	ask := &d.tv().ask
	d.waitFor("the reason", func() bool { return ask.dlg.IsOpen() && strings.Contains(ask.dlg.Text, errCopiesOff.Error()) })
	if n, o := c.counts(); n+o != 0 || c.removed.Load() != 0 {
		t.Errorf("%d copied, %d opened, %d removed", n, o, c.removed.Load())
	}
}

// Turning copies off ends the one being made and removes all, without
// holding up the UI goroutine; one made after turning them on again waits
// for that and stays.
func TestAdminCopiesTurnedOff(t *testing.T) {
	d, c := copyingDriver(t)
	g := newGate(t)
	var removing atomic.Bool
	removeCopiesHook.use(t, func() error { removing.Store(true); g.wait(); c.removed.Add(1); return nil })
	returnsWhile(t, "turning off", g, func() { d.allowCopies(false) })
	d.waitFor("the end of the copy", d.noneOpening)
	d.waitFor("the removal", removing.Load)
	d.frame()
	if _, o := c.counts(); o != 0 || d.tv().ask.dlg.IsOpen() {
		t.Errorf("%d opened, dialog %q", o, d.tv().ask.dlg.Text)
	}
	c.hang = nil
	d.allowCopies(true)
	d.activateAsk("a.txt")
	d.settleFocus()
	d.key(key.NameReturn, 0)
	d.frame()
	d.settle()
	if n, _ := c.counts(); n != 1 {
		t.Error("copied while the copies are removed")
	}
	g.open()
	d.waitFor("the copy opened", func() bool { _, o := c.counts(); return o == 1 })
	if c.removed.Load() != 1 {
		t.Errorf("removed %d times", c.removed.Load())
	}
	d.waitFor("the end", d.noneOpening)
	d.allowCopies(false) // a copy that is opened
	d.waitFor("the second removal", func() bool { return c.removed.Load() == 2 })
	d.allowCopies(true)
	d.allowCopies(false) // nothing new
	d.settle()
	if c.removed.Load() != 2 {
		t.Errorf("removed %d times", c.removed.Load())
	}
}

// Shortcuts are never copied, programs neither, whatever the setting is.
func TestAdminOpenNoCopy(t *testing.T) {
	c := recordCopies(t)
	fs := newContentFS(t)
	fs.files["p.exe"], fs.files["s.lnk"] = []byte("MZ"), []byte("no shortcut")
	d := adminViewer(t, fs)
	ask := &d.tv().ask
	for _, on := range []bool{false, true} {
		d.allowCopies(on)
		d.activateAsk("s.lnk")
		if ask.dlg.Title != "Error" || !strings.HasPrefix(ask.dlg.Text, "Cannot open s.lnk: ") || strings.Contains(ask.dlg.Text, errCopiesOff.Error()) {
			t.Errorf("shortcut: %q %q", ask.dlg.Title, ask.dlg.Text)
		}
		d.settleFocus()
		d.key(key.NameEscape, 0)
		d.waitFor("the end of the message", func() bool { return !ask.dlg.IsOpen() })
		d.activateAsk("p.exe")
		if !slices.Equal(ask.dlg.Buttons, []string{"Open as administrator", "Cancel"}) {
			t.Errorf("program: %q %q", ask.dlg.Title, ask.dlg.Buttons)
		}
		d.settleFocus()
		d.key(key.NameEscape, 0)
		d.waitFor("the end of the question", func() bool { return !ask.dlg.IsOpen() })
	}
	if n, o := c.counts(); n+o != 0 {
		t.Errorf("%d copied, %d opened", n, o)
	}
}

// The setting of settings.json holds from the start, and changes with the
// command and with the file.
func TestAdminCopiesSetting(t *testing.T) {
	recordCopies(t)
	dir := t.TempDir()
	config.SetDir(dir)
	t.Cleanup(func() { config.SetDir("") })
	file := filepath.Join(dir, app.SettingsFile)
	write := func(v string) {
		if err := os.WriteFile(file, []byte(`{"version": 1, "lister": {"adminCopies": `+v+`}}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("true")
	d := newDriver(t)
	t.Cleanup(d.u.settingsSaver.wait)
	d.u.Start(nil, t.TempDir())
	d.settle()
	want := func(on bool, when string) {
		t.Helper()
		if _, err := d.u.copies.begin(); (err == nil) != on {
			t.Fatalf("%s: %v", when, err)
		} else if on {
			d.u.copies.wg.Done()
		}
	}
	want(true, "start")
	d.run("Settings lister.adminCopies=off")
	want(false, "command")
	d.u.settingsSaver.wait()
	write("true")
	d.u.reloadSettings(readSettings())
	want(true, "file")
}

// The warning of the setting takes as many lines as it needs, below which
// the next setting starts, and the search finds it.
func TestAdminCopiesWarning(t *testing.T) {
	d, _ := setPanelDriver(t, "")
	p := &d.u.setPanel
	def := defIndex(t, "lister.adminCopies")
	d.openSettings()
	height := func(wider int) int {
		d.wider = wider
		d.settle()
		r, next := p.stopY[p.checks[def].Tag()], p.stopY[p.lists[defIndex(t, "lister.sortLanguage")].tags()[0]]
		if r[1] <= r[0] || next[0] < r[1] {
			t.Fatalf("setting at %v, the next at %v", r, next)
		}
		return r[1] - r[0]
	}
	row := int(d.u.th.RowHeight)
	wide, narrow := height(1000), height(-300)
	if wide < 4*row || narrow < wide+row/2 {
		t.Errorf("height %d wide, %d narrow; rows of %d", wide, narrow, row)
	}
	if !d.u.settingMatches(def, "unprotected") {
		t.Error("the search does not find the warning")
	}
}
