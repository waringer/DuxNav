package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/config"
)

// watchToolbars is a toolbars.json with one toolbar of two buttons.
const watchToolbars = `{"version": 1, "toolbars": [{"name": "Main", "buttons": [
	{"text": "Up", "command": "Go UP"},
	{"text": "Back", "command": "Go BACK"}
]}]}`

// reloadToolbarsFile writes toolbars.json from outside of the window and
// gives it the result as the watcher would.
func reloadToolbarsFile(t *testing.T, u *Window, data string) {
	t.Helper()
	if err := os.WriteFile(u.toolbarsState.path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	u.reloadToolbars(readToolbars())
}

// bar0 returns the labels of the buttons of the first toolbar shown.
func bar0(u *Window) string {
	if len(u.toolbars) == 0 {
		return ""
	}
	var ls []string
	for _, b := range u.toolbars[0].def.Buttons {
		ls = append(ls, b.label())
	}
	return strings.Join(ls, ",")
}

// hasToolRow reports whether the panel has a row labelled label.
func hasToolRow(u *Window, label string) bool {
	for _, r := range u.toolPanel.rows {
		if r.label() == label {
			return true
		}
	}
	return false
}

// TestReloadToolbars: a toolbars.json changed outside takes effect, also
// in the open panel.
func TestReloadToolbars(t *testing.T) {
	d := toolPanelDriver(t, watchToolbars)
	u := d.u
	d.openToolPanel()
	reloadToolbarsFile(t, u, `{"version": 1, "toolbars": [{"name": "Main", "buttons": [
		{"text": "Up", "command": "Go UP"}, {"text": "New", "command": "Go BACK"}]}]}`)
	if got := bar0(u); got != "Up,New" {
		t.Fatalf("toolbar %q", got)
	}
	if !hasToolRow(u, "New") || hasToolRow(u, "Back") {
		t.Fatal("the panel shows the old rows")
	}
}

// TestReloadToolbarsOwn: reading back what the panel wrote changes
// nothing, also an older write after a newer change.
func TestReloadToolbarsOwn(t *testing.T) {
	d := toolPanelDriver(t, watchToolbars)
	u := d.u
	st := &u.toolbarsState
	st.bars[0].buttons[0].def.Text = "A"
	u.toolbarsChanged()
	u.toolbarsSaver.wait()
	first := readToolbars()
	st.bars[0].buttons[0].def.Text = "B"
	u.toolbarsChanged()
	u.reloadToolbars(first)
	if got := bar0(u); got != "B,Back" {
		t.Fatalf("went back: %q", got)
	}
}

// TestReloadToolbarsWaits: while a row is edited, a drag runs or a
// sequence runs, a reloaded toolbars.json waits; a change committed
// meanwhile replaces it, with a message.
func TestReloadToolbarsWaits(t *testing.T) {
	d := toolPanelDriver(t, watchToolbars)
	u := d.u
	outside := `{"version": 1, "toolbars": [{"name": "Main", "buttons": [{"text": "Out", "command": "Go UP"}]}]}`

	// A running sequence: applied once it has ended.
	u.seqs = []*cmdSeq{{}}
	reloadToolbarsFile(t, u, outside)
	u.applyPendingToolbars()
	if got := bar0(u); got != "Up,Back" || u.toolbarsPending == nil {
		t.Fatalf("applied while a sequence runs: %q", got)
	}
	u.seqs = nil
	u.applyPendingToolbars()
	if got := bar0(u); got != "Out" || u.toolbarsPending != nil {
		t.Fatalf("after the sequence: %q", got)
	}

	// A drag on the toolbar.
	u.barMove.on = true
	reloadToolbarsFile(t, u, watchToolbars)
	u.applyPendingToolbars()
	if got := bar0(u); got != "Out" {
		t.Fatalf("applied while dragging: %q", got)
	}
	u.barMove.on = false
	d.frame()
	if got := bar0(u); got != "Up,Back" {
		t.Fatalf("after the drag: %q", got)
	}

	// A row edited meanwhile: its change replaces the file.
	d.openToolPanel()
	d.toolCursorTo("Up")
	d.toolEdit()
	reloadToolbarsFile(t, u, outside)
	d.frame()
	if got := bar0(u); got != "Up,Back" {
		t.Fatalf("applied while editing: %q", got)
	}
	d.setText("Mine")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if got := bar0(u); got != "Mine,Back" || u.toolbarsPending != nil {
		t.Fatalf("committed: %q", got)
	}
	if !u.dlg.IsOpen() || u.dlg.Title != "Toolbars" || !strings.Contains(u.dlg.Text, "changed outside") {
		t.Fatalf("dialog %v %q", u.dlg.IsOpen(), u.dlg.Text)
	}
	bs := savedButtons(t, savedToolbars(t, u), 0)
	if len(bs) != 2 || !strings.Contains(string(bs[0]), "Mine") {
		t.Fatalf("saved %s", bs)
	}
}

// TestReloadToolbarsWaitsOwn: a reload of what the panel wrote itself
// that waited for an edit gives no message.
func TestReloadToolbarsWaitsOwn(t *testing.T) {
	d := toolPanelDriver(t, watchToolbars)
	u := d.u
	d.openToolPanel()
	d.toolCursorTo("Up")
	d.toolEdit()
	d.setText("Mine")
	d.toolTab() // applies the text: saved
	u.toolbarsSaver.wait()
	u.reloadToolbars(readToolbars())
	if u.toolbarsPending == nil {
		t.Fatal("not waiting")
	}
	// The next change of the edit settles it.
	u.toolbarsState.bars[0].buttons[1].def.Text = "Mine too"
	u.toolbarsChanged()
	if u.dlg.IsOpen() || u.toolbarsPending != nil {
		t.Fatalf("dialog %q, pending %v", u.dlg.Text, u.toolbarsPending != nil)
	}
	if got := bar0(u); got != "Mine,Mine too" {
		t.Fatalf("toolbar %q", got)
	}
}

// TestReloadToolbarsBroken: a file that cannot be read keeps the toolbars
// and locks the panel, with one dialog; a change does not write over it;
// the next readable one unlocks and takes the dialog away.
func TestReloadToolbarsBroken(t *testing.T) {
	d := toolPanelDriver(t, watchToolbars)
	u := d.u
	reloadToolbarsFile(t, u, `{`)
	st := &u.toolbarsState
	if st.readErr == nil || bar0(u) != "Up,Back" {
		t.Fatalf("readErr %v, toolbar %q", st.readErr, bar0(u))
	}
	if !strings.Contains(u.toolPanelHint(), "stay as they were") {
		t.Fatalf("hint %q", u.toolPanelHint())
	}
	if !u.dlg.IsOpen() || u.dlg.Title != "Toolbars" || !strings.Contains(u.dlg.Text, "cannot be read") {
		t.Fatalf("dialog %v %q", u.dlg.IsOpen(), u.dlg.Text)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	// The right-click menu names the toolbars kept once, greyed.
	d.press(d.barPoint(0, "Up", 0.5), pointer.ButtonSecondary)
	if got := d.menuLabels(0); !slices.Equal(got, []string{"Edit...", "Duplicate", "Remove", "-", "Main", "-", "Position", "Same row", "Align", "Toolbars..."}) {
		t.Fatalf("menu %q", got)
	}
	if !d.menuItem(0, "Main").Disabled || !d.menuItem(0, "Edit...").Disabled || !d.menuItem(0, "Remove").Disabled {
		t.Error("not greyed")
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.openToolPanel()
	if !hasToolRow(u, "Back") {
		t.Fatal("the panel does not show the toolbars kept")
	}
	reloadToolbarsFile(t, u, `{"version": 99}`)
	if len(u.dlgQueue) != 0 || !strings.Contains(st.readErr.Error(), "newer") {
		t.Fatalf("second error: %d queued, %v", len(u.dlgQueue), st.readErr)
	}
	// A change while locked does not write the broken file over.
	u.toolbarsChanged()
	u.toolbarsSaver.wait()
	if data, _ := os.ReadFile(st.path); string(data) != `{"version": 99}` {
		t.Fatalf("written over: %s", data)
	}
	reloadToolbarsFile(t, u, watchToolbars)
	if st.readErr != nil || st.kept || u.dlg.IsOpen() || bar0(u) != "Up,Back" {
		t.Fatalf("readable: %v, dialog %v", st.readErr, u.dlg.IsOpen())
	}
}

// TestReloadToolbarsSkipped: skipped entries show a dialog once; the
// others apply; without errors the dialog goes. Errors reported at the
// start are not reported again.
func TestReloadToolbarsSkipped(t *testing.T) {
	d := toolPanelDriver(t, watchToolbars)
	u := d.u
	bad := `{"version": 1, "toolbars": [{"name": "Main", "buttons": [
		{"text": "Up", "command": "Go UP"}, {"text": "Odd", "colour": 1}]}]}`
	reloadToolbarsFile(t, u, bad)
	if got := bar0(u); got != "Up" {
		t.Fatalf("toolbar %q", got)
	}
	if !u.dlg.IsOpen() || u.dlg.Title != "Toolbars" || !strings.Contains(u.dlg.Text, "skipped") {
		t.Fatalf("dialog %v %q", u.dlg.IsOpen(), u.dlg.Text)
	}
	reloadToolbarsFile(t, u, strings.Replace(bad, `"Up"`, `"Up2"`, 1))
	if len(u.dlgQueue) != 0 || bar0(u) != "Up2" {
		t.Fatalf("again: %d queued, %q", len(u.dlgQueue), bar0(u))
	}
	reloadToolbarsFile(t, u, watchToolbars)
	if u.dlg.IsOpen() {
		t.Fatalf("dialog still open: %q", u.dlg.Text)
	}

	d = toolbarDriver(t, `{`)
	u = d.u
	t.Cleanup(u.toolbarsSaver.wait)
	if u.dlg.Title != "Configuration" {
		t.Fatalf("start: dialog %q", u.dlg.Title)
	}
	reloadToolbarsFile(t, u, `{"version": 99}`)
	if len(u.dlgQueue) != 0 {
		t.Fatalf("reported again: %d queued", len(u.dlgQueue))
	}
}

// TestReloadToolbarsGone: a deleted toolbars.json is written again with
// the toolbars as they are and what was not read; after a start with a
// file that cannot be read, with the default toolbar; without a file
// before, none is written.
func TestReloadToolbarsGone(t *testing.T) {
	d := toolPanelDriver(t, strings.Replace(watchToolbars, `{"version": 1,`, `{"version": 1, "future": 1,`, 1))
	u := d.u
	if err := os.Remove(u.toolbarsState.path); err != nil {
		t.Fatal(err)
	}
	u.reloadToolbars(readToolbars())
	m := savedToolbars(t, u)
	if bar0(u) != "Up,Back" || string(m["future"]) != "1" || len(savedButtons(t, m, 0)) != 2 {
		t.Fatalf("written again: %v", m)
	}

	d = toolbarDriver(t, `{`)
	u = d.u
	t.Cleanup(u.toolbarsSaver.wait)
	if err := os.Remove(u.toolbarsState.path); err != nil {
		t.Fatal(err)
	}
	u.reloadToolbars(readToolbars())
	if bs := savedButtons(t, savedToolbars(t, u), 0); len(bs) != len(defaultToolbars()[0].Buttons) {
		t.Fatalf("written: %d buttons", len(bs))
	}
	if u.toolbarsState.readErr != nil {
		t.Fatal("still locked")
	}

	config.SetDir(t.TempDir())
	n := newDriver(t)
	n.u.Start(nil, t.TempDir())
	n.u.reloadToolbars(readToolbars())
	n.u.toolbarsSaver.wait()
	if _, err := os.Stat(n.u.toolbarsState.path); err == nil {
		t.Fatal("toolbars.json written without one before")
	}
}

// TestWatchConfigToolbars: the watcher brings changes of toolbars.json to
// the window.
func TestWatchConfigToolbars(t *testing.T) {
	d := toolPanelDriver(t, watchToolbars)
	u := d.u
	t.Cleanup(u.watchConfig())
	time.Sleep(100 * time.Millisecond) // the watcher is up
	path := filepath.Join(filepath.Dir(u.settingsPath), toolbarsFile)
	if err := os.WriteFile(path, []byte(strings.Replace(watchToolbars, `"Back"`, `"Far"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for bar0(u) != "Up,Far" {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %q", bar0(u))
		}
		select {
		case <-d.dirty:
		case <-time.After(50 * time.Millisecond):
		}
		d.frame()
	}
}
