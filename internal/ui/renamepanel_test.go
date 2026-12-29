package ui

import (
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/rename"
	"github.com/waringer/DuxNav/internal/testtemp"
)

// renamePanelDriver shows the files names, selects sel and opens the rename
// panel with Shift+F2.
func renamePanelDriver(t *testing.T, names, sel []string) *uiDriver {
	d := newFileDriver(t, names...)
	d.useQueue(&fakeRecycle{})
	m := map[string]bool{}
	for _, n := range sel {
		m[n] = true
	}
	d.u.lister().SelectNames(m)
	d.settleFocus()
	d.key(key.NameF2, key.ModShift)
	d.settleFocus()
	if !d.u.renamePanel.show {
		t.Fatal("Shift+F2 did not open the rename panel")
	}
	return d
}

// setPattern types s over the selected text of the field (all of it after
// selectAllField) and waits for its preview.
func (d *uiDriver) setPattern(s string) {
	d.t.Helper()
	r := &d.u.renamePanel
	d.selectAllField()
	d.typeText(s)
	d.waitFor("preview of "+s, func() bool { return r.fields[0].Text() == s && r.previewed() })
}

// previewed reports whether the preview is that of the steps as they are.
func (r *renamePanel) previewed() bool { return r.askedRev == r.rev && r.shownRev == r.rev }

// selectAllField selects the text of the field of the rename panel.
func (d *uiDriver) selectAllField() {
	d.key("A", key.ModShortcut)
}

func (d *uiDriver) focusedOn(tag any) bool { return d.router.Source().Focused(tag) }

// newNames are the new names of the preview.
func newNames(r *renamePanel) []string {
	var out []string
	for _, row := range r.rows {
		out = append(out, row.New)
	}
	return out
}

// TestRenamePanelPreview: Shift+F2 opens the panel on the selection, in
// the order of the list, with the focus and the whole default pattern
// selected in the field; typing a pattern updates the preview. Unchanged
// names are dimmed and keep Rename off.
func TestRenamePanelPreview(t *testing.T) {
	d := renamePanelDriver(t, []string{"b.txt", "a.txt", "c.log", "keep.md"}, []string{"c.log", "a.txt", "b.txt"})
	r := &d.u.renamePanel
	if !d.focusedOn(r.fields[0].Tag()) || r.fields[0].Text() != defaultRenamePattern {
		t.Fatalf("field focused %v, text %q", d.focusedOn(r.fields[0].Tag()), r.fields[0].Text())
	}
	d.waitFor("first preview", func() bool { return r.previewed() })
	var old []string
	for _, it := range r.items {
		old = append(old, it.Name)
	}
	if want := []string{"a.txt", "b.txt", "c.log"}; !slices.Equal(old, want) {
		t.Fatalf("items %v, want %v", old, want)
	}
	if r.ready() || r.cellOf(d.u.th, 0, renameColNew).Color != d.u.th.FgDim {
		t.Fatalf("unchanged: ready %v, colour %v", r.ready(), r.cellOf(d.u.th, 0, renameColNew).Color)
	}
	if line, bad := r.status(); bad || line != "0 of 3 will be renamed" {
		t.Fatalf("status %q %v", line, bad)
	}
	// Typing replaces the selected default.
	d.typeText("{counter}{ext}")
	d.waitFor("preview", func() bool { return r.fields[0].Text() == "{counter}{ext}" && r.previewed() })
	if got, want := newNames(r), []string{"1.txt", "2.txt", "3.log"}; !slices.Equal(got, want) {
		t.Fatalf("new names %v, want %v", got, want)
	}
	if !r.ready() || r.cellOf(d.u.th, 0, renameColNew).Color != d.u.th.Fg {
		t.Fatal("not ready to rename")
	}
	if line, _ := r.status(); line != "3 of 3 will be renamed" || r.fields[0].Info != line {
		t.Fatalf("status %q, info %q", line, r.fields[0].Info)
	}
}

// TestRenamePanelBlocked: a conflict colours its rows, blocks Rename and
// Enter; a syntax error is a hint at the field and leaves New empty.
func TestRenamePanelBlocked(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt", "b.txt", "keep.txt"}, []string{"a.txt", "b.txt"})
	r := &d.u.renamePanel
	d.setPattern("x{ext}") // the same new name twice
	if r.blocking != 2 || r.ready() {
		t.Fatalf("blocking %d, ready %v", r.blocking, r.ready())
	}
	c := r.cellOf(d.u.th, 1, renameColStatus)
	if c.Color != d.u.th.Error || c.Text == "" {
		t.Fatalf("conflict cell %+v", c)
	}
	if !strings.Contains(r.fields[0].Hint, "2 names conflict") {
		t.Fatalf("hint %q", r.fields[0].Hint)
	}
	if slices.Contains(d.u.renameFocusStops(), any(&r.btn.Clickable)) {
		t.Fatal("Rename is a stop of Tab while blocked")
	}
	d.key(key.NameReturn, 0)
	d.frame()
	if !r.show || len(d.u.jobs.follow) != 0 {
		t.Fatalf("Enter despite the conflict: shown %v, jobs %d", r.show, len(d.u.jobs.follow))
	}
	d.setPattern("{bogus}")
	if r.rows != nil || r.cellOf(d.u.th, 0, renameColNew).Text != "" || !strings.Contains(r.fields[0].Hint, "column 1") {
		t.Fatalf("syntax error: rows %v, hint %q", r.rows, r.fields[0].Hint)
	}
	if r.cellOf(d.u.th, 0, renameColOld).Text != "a.txt" {
		t.Fatal("old name not shown with a syntax error")
	}
}

// TestRenamePanelRename: Enter renames, closes the panel and selects the
// new names; the panel opens again with that pattern.
func TestRenamePanelRename(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt", "b.txt", "keep.md"}, []string{"a.txt", "b.txt"})
	r := &d.u.renamePanel
	l := d.u.lister()
	d.setPattern("new_{name}{ext}")
	d.key(key.NameReturn, 0)
	if r.show {
		t.Fatal("panel still open after Enter")
	}
	want := []string{"new_a.txt", "new_b.txt"}
	d.waitFor("renamed", func() bool {
		return exists(l.Join(want[0])) && exists(l.Join(want[1])) && len(d.u.jobs.follow) == 0
	})
	d.waitFor("new names selected", func() bool { return slices.Equal(l.SelectedNames(), want) })
	d.settleFocus()
	d.key(key.NameF2, key.ModShift)
	d.settleFocus()
	if !r.show || r.fields[0].Text() != "new_{name}{ext}" {
		t.Fatalf("again: shown %v, text %q", r.show, r.fields[0].Text())
	}
}

// TestRenamePanelKeys: Esc closes the list of completions first, then the
// panel; Tab goes field → preview → Rename → steps → Add → Reset →
// Presets → field.
func TestRenamePanelKeys(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt", "b.txt"}, []string{"a.txt", "b.txt"})
	r := &d.u.renamePanel
	d.setPattern("x_{name}{ext}")
	stops := []any{r.list.Tag(), &r.btn.Clickable, r.stepList.Tag(), &r.stepBtns.add.Clickable, &r.stepBtns.reset.Clickable, &r.stepBtns.presets.Clickable, r.fields[0].Tag()}
	for _, want := range stops {
		d.key(key.NameTab, 0)
		d.settleFocus()
		if !d.focusedOn(want) {
			t.Fatalf("Tab: focus not on %T", want)
		}
	}
	d.key(key.NameTab, key.ModShift)
	d.settleFocus()
	if !d.focusedOn(&r.stepBtns.presets.Clickable) {
		t.Fatal("Shift+Tab: focus not on Presets")
	}
	d.key(key.NameTab, 0)
	d.settleFocus()
	d.key(key.NameEnd, key.ModShortcut) // the caret to the end
	d.typeText("{c")
	d.waitFor("completions", func() bool { c, _ := r.fields[0].Completions(); return len(c) > 0 })
	d.key(key.NameEscape, 0)
	d.frame()
	if c, _ := r.fields[0].Completions(); len(c) != 0 || !r.show {
		t.Fatalf("first Esc: completions %v, shown %v", c, r.show)
	}
	d.key(key.NameEscape, 0)
	d.frame()
	if r.show {
		t.Fatal("second Esc did not close the panel")
	}
}

// TestRenamePanelCompletions: the open placeholder before the caret is
// completed from rename.Hints.
func TestRenamePanelCompletions(t *testing.T) {
	text := "a{co}b"
	from, to, items := patternCompletions(text, 4)
	if from != 1 || to != 5 || len(items) == 0 || items[0].Text != "{counter}" {
		t.Fatalf("%d:%d %v", from, to, items)
	}
	if _, _, items := patternCompletions("{name}x", 7); items != nil {
		t.Fatalf("closed placeholder completed: %v", items)
	}
}

// TestRenamePanelPrefill: Rename PANEL PATTERN=… puts the pattern in the
// field.
func TestRenamePanelPrefill(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.useQueue(&fakeRecycle{})
	d.runLine(`Rename PANEL PATTERN="z{ext}"`)
	r := &d.u.renamePanel
	if !r.show || r.fields[0].Text() != "z{ext}" {
		t.Fatalf("shown %v, text %q", r.show, r.fields[0].Text())
	}
	d.waitFor("preview", func() bool { return r.ready() })
}

// TestRenamePanelClose: Rename PANEL CLOSE closes the panel and is grey
// while it is closed; CLOSE goes with PANEL alone.
func TestRenamePanelClose(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.useQueue(&fakeRecycle{})
	u := d.u
	x := cmdTarget{p: u.pane(u.ws.Active)}
	if !u.commandDisabled(x, "Rename PANEL CLOSE") {
		t.Fatal("Rename PANEL CLOSE not grey with the panel closed")
	}
	d.runLine("Rename PANEL")
	r := &u.renamePanel
	if !r.show || u.commandDisabled(x, "Rename PANEL CLOSE") {
		t.Fatalf("open: shown %v, close grey %v", r.show, u.commandDisabled(x, "Rename PANEL CLOSE"))
	}
	d.runLine("Rename PANEL CLOSE")
	if r.show {
		t.Fatal("Rename PANEL CLOSE left the panel open")
	}
	for _, line := range []string{"Rename CLOSE", `Rename PANEL CLOSE PATTERN="x"`, "Rename PANEL CLOSE RECURSIVE"} {
		if commands.Validate(line) == nil {
			t.Errorf("%s accepted", line)
		}
	}
}

// TestRenamePanelStale: a preview of an older pattern is dropped.
func TestRenamePanelStale(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt"}, []string{"a.txt"})
	r := &d.u.renamePanel
	d.setPattern("new{ext}")
	gen := r.gen
	d.u.showRenamePreview(gen-1, r.rev-1, []rename.Row{{Old: "a.txt", New: "old.txt"}})
	if !r.previewed() || newNames(r)[0] != "new.txt" {
		t.Fatalf("stale preview shown: %v", newNames(r))
	}
}

// TestRenamePanelReturns: a rename that fails and is rolled back brings the
// panel back with its pattern and the reason; no job window is held.
func TestRenamePanelReturns(t *testing.T) {
	d := renamePanelDriver(t, []string{"a.txt", "b.txt"}, []string{"a.txt", "b.txt"})
	r := &d.u.renamePanel
	l := d.u.lister()
	d.setPattern("x_{name}{ext}")
	// b.txt is gone since the preview: its rename fails after a.txt's.
	if err := testtemp.Remove(l.Join("b.txt")); err != nil {
		t.Fatal(err)
	}
	d.key(key.NameReturn, 0)
	d.waitFor("question", func() bool { return d.tq().IsOpen() && d.tq().Title == "Cannot rename" })
	d.key(key.NameEscape, 0) // Roll back
	d.waitFor("panel back", func() bool { return r.show && len(d.u.jobs.follow) == 0 })
	d.frame() // the field shows the reason
	if r.fields[0].Text() != "x_{name}{ext}" || !strings.Contains(r.fields[0].Hint, "b.txt: Not found – nothing was renamed") {
		t.Fatalf("text %q, hint %q", r.fields[0].Text(), r.fields[0].Hint)
	}
	if !exists(l.Join("a.txt")) || exists(l.Join("x_a.txt")) {
		t.Fatal("not rolled back")
	}
	if n := len(d.u.queue().Snapshot()); n != 0 {
		t.Fatalf("%d jobs held", n)
	}
	// Editing the pattern drops the reason.
	d.setPattern("y_{name}{ext}")
	if strings.Contains(r.fields[0].Hint, "nothing was renamed") {
		t.Fatalf("hint %q after editing", r.fields[0].Hint)
	}
}
