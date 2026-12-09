package ui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/vfs"
)

// cellLabels returns the labels of the completions of the command cell
// joined by |, and the selected one.
func (d *uiDriver) cellLabels() (string, int) {
	items, sel := d.u.keyPanel.list.RenameCompletions()
	var out []string
	for _, it := range items {
		out = append(out, it.Label)
	}
	return strings.Join(out, "|"), sel
}

// TestKeyPanelComplete: the command cell of the key panel completes like
// the command bar: typing opens the list below the cell, ↓ ↑ select, Tab
// takes one, Esc closes the list first, Shift+Tab still changes the cell,
// Enter takes the selected one and saves the row, a click takes one and
// keeps the editor; paths relative to the active lister; in area Keys only
// Keymap; the syntax shows in the footer; a late answer is dropped.
func TestKeyPanelComplete(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	p := &u.keyPanel
	root := t.TempDir()
	for _, n := range []string{"sub dir", "Docs", filepath.Join("sub dir", "inner")} {
		if err := os.Mkdir(filepath.Join(root, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "file.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	u.lister().Navigate(root)
	d.settle()
	d.openPanel()
	edit := func(area, k, line string) {
		t.Helper()
		d.cursorTo(area, k, keySrcDefault)
		d.key(key.NameF2, 0)
		d.settleFocus()
		if !p.edit.on || p.edit.cell != keyColCommand {
			t.Fatalf("F2 on %s %s: editing %v cell %d", area, k, p.edit.on, p.edit.cell)
		}
		d.setText(line)
		d.frame()
	}

	edit("List", "F8", "fav")
	if got, _ := d.cellLabels(); got != "Favorite" {
		t.Fatalf("fav: %q", got)
	}
	d.tab(true) // Shift+Tab: to the key cell, the list untouched
	if p.edit.cell != keyColKey || p.edit.line != "fav" {
		t.Fatalf("Shift+Tab with the list: cell %d, line %q", p.edit.cell, p.edit.line)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()

	edit("List", "F8", "fav")
	d.key(key.NameDownArrow, 0)
	if _, sel := d.cellLabels(); sel != 0 || !p.edit.on || p.cursor != shownIndex(u, "List", "F8") {
		t.Fatalf("↓ with the list: selected %d, editing %v", sel, p.edit.on)
	}
	d.key(key.NameTab, 0)
	d.frame()
	if txt, _ := p.list.RenameText(); txt != "Favorite " {
		t.Fatalf("after Tab: %q", txt)
	}
	if got, _ := d.cellLabels(); !strings.Contains(got, "MOVE=") {
		t.Fatalf("arguments after Tab: %q", got)
	}
	if s := u.keyPanelStatus("keys"); !strings.HasPrefix(s, "Favorite ") {
		t.Fatalf("footer while editing: %q", s)
	}
	d.key(key.NameEscape, 0)
	if got, _ := d.cellLabels(); got != "" || !p.edit.on || !p.list.Renaming() {
		t.Fatalf("first Esc: list %q, editing %v", got, p.edit.on)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.edit.on {
		t.Fatal("second Esc: still editing")
	}
	if s := u.keyPanelStatus("keys"); !strings.Contains(s, " of ") {
		t.Fatalf("footer after editing: %q", s)
	}

	// Paths of the active lister's folder; Enter takes and saves.
	edit("List", "F8", "Go PATH=")
	d.waitFor("folders", func() bool { got, _ := d.cellLabels(); return strings.HasPrefix(got, `Docs\|sub dir\`) })
	d.key(key.NameDownArrow, 0)
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if l := lineOf(u.keys.list, key.NameF8, 0); l != `Go PATH=Docs\` || p.edit.on {
		t.Fatalf("Enter on Docs: F8 runs %q, editing %v", l, p.edit.on)
	}

	// Placeholders, then the folders of the active lister after {source}.
	edit("List", "F5", "Go {so")
	if got, _ := d.cellLabels(); got != "{source} – folder of the active lister" {
		t.Fatalf("{so: %q", got)
	}
	d.key(key.NameTab, 0)
	d.typeText(`\`)
	d.waitFor("folders of {source}", func() bool { got, _ := d.cellLabels(); return strings.HasPrefix(got, `Docs\|sub dir\`) })
	if line, _ := p.list.RenameLine(); line != `Go {source}\` {
		t.Fatalf("after Tab: %q", line)
	}
	d.key(key.NameEscape, 0)
	d.key(key.NameEscape, 0)
	d.settleFocus()

	// A click takes a completion; the editor stays. The list is below the
	// cell of the first row, above that of a row near the bottom.
	rowH := d.gtx().Dp(u.th.RowHeight)
	click := func(what string, dy int) {
		t.Helper()
		d.key(key.NameF2, 0)
		d.settleFocus()
		d.setText("fav")
		d.frame()
		pt := p.cellPoint(d.gtx(), u.th, p.edit.idx, keyColCommand) // bottom left of the cell
		d.click(f32.Pt(float32(pt.X+10), float32(pt.Y+dy)))
		d.frame()
		// Not submitted: "Favorite " alone would come back with an error.
		if txt, _ := p.list.RenameText(); txt != "Favorite " || !p.edit.on || !p.list.Renaming() || p.list.RenameError() != "" {
			t.Fatalf("click %s: %q, editing %v, renaming %v, error %q", what, txt, p.edit.on, p.list.Renaming(), p.list.RenameError())
		}
		d.key(key.NameEscape, 0)
		d.key(key.NameEscape, 0)
		d.settleFocus()
	}
	p.setCursor(slices.IndexFunc(p.shown, func(i int) bool { return p.rows[i].area == "List" }))
	d.frame()
	click("below", rowH/2)
	d.cursorTo("List", "F9", keySrcDefault)
	click("above", -rowH-rowH/2)

	// Area Keys: only the commands of the panels.
	edit("Keys", "F2", "x")
	d.key(key.NameDeleteBackward, 0)
	d.key(key.NameSpace, key.ModShortcut)
	d.frame()
	if got, _ := d.cellLabels(); got != "Keymap|Settings|Toolbars" {
		t.Fatalf("names in area Keys: %q", got)
	}
	d.key(key.NameEscape, 0)
	d.key(key.NameEscape, 0)
	d.settleFocus()

	// A late answer after a refused Enter (the editor opens again with the
	// error) stays unseen.
	hold, listed := make(chan struct{}), make(chan struct{})
	orig := listSuggestions
	listSuggestions = func(ctx context.Context, pv vfs.Provider, dir string, vis app.Visibility, exts []string) ([]app.Folder, error) {
		defer close(listed)
		<-hold
		return orig(ctx, pv, dir, vis, exts)
	}
	t.Cleanup(func() { listSuggestions = orig })
	p.cmdSug.reset()
	edit("List", "F5", `Go PATH="sub dir\`)
	d.key(key.NameReturn, 0)
	d.settle()
	if p.list.RenameError() == "" {
		t.Fatal("open quote: no error")
	}
	close(hold)
	<-listed
	d.settle()
	if got, _ := d.cellLabels(); got != "" || !p.edit.on {
		t.Fatalf("late answer: list %q, editing %v", got, p.edit.on)
	}
}
