package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
)

// TestCommandKeys checks that keys of the binding table run their commands.
func TestCommandKeys(t *testing.T) {
	d := newFileDriver(t, "a.go", "b.txt")
	l := d.u.lister()
	root := l.Path

	d.key("A", key.ModShortcut)
	if l.SelFiles != 2 {
		t.Fatalf("Ctrl+A: %d selected", l.SelFiles)
	}
	d.key("I", key.ModShortcut)
	if l.SelFiles != 0 {
		t.Fatalf("Ctrl+I: %d selected", l.SelFiles)
	}
	d.key("5", key.ModShortcut|key.ModShift)
	if l.View != app.ViewList {
		t.Fatalf("Ctrl+Shift+5: view %v", l.View)
	}
	d.key("6", key.ModShortcut|key.ModShift)
	if l.View != app.ViewDetails {
		t.Fatalf("Ctrl+Shift+6: view %v", l.View)
	}
	dual := d.u.ws.Dual
	d.key(key.NameF9, 0)
	if d.u.ws.Dual == dual {
		t.Fatal("F9 did not toggle the dual mode")
	}
	d.key(key.NameF9, 0)
	d.settleFocus()

	// Backspace edits the filter first; without one it goes up.
	d.typeText("a")
	d.key(key.NameDeleteBackward, 0)
	if l.Filter != "" || l.Path != root {
		t.Fatalf("backspace with filter: filter %q, path %q", l.Filter, l.Path)
	}
	d.key(key.NameEscape, 0) // close the filter field
	d.settleFocus()
	d.key(key.NameDeleteBackward, 0)
	d.settle()
	if l.Path != filepath.Dir(root) {
		t.Fatalf("Backspace: %q, want %q", l.Path, filepath.Dir(root))
	}
	d.settleFocus()
	d.key(key.NameUpArrow, key.ModAlt)
	d.settle()
	if l.Path != filepath.Dir(filepath.Dir(root)) {
		t.Fatalf("Alt+Up: %q, want %q", l.Path, filepath.Dir(filepath.Dir(root)))
	}
}

// TestCommandBar runs command lines through the command bar.
func TestCommandBar(t *testing.T) {
	d := newFileDriver(t, "a.go", "b.txt")
	if !d.u.ws.Dual {
		d.u.ws.ToggleDual()
	}
	dest := t.TempDir()
	if err := os.WriteFile(filepath.Join(dest, "c"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	d.u.ws.Panes[1].Lister().Navigate(dest)
	d.settle()
	d.settleFocus()
	l := d.u.lister()
	tv := d.tv()

	d.runBar("Select PATTERN=*.go")
	if got := l.SelectedNames(); len(got) != 1 || got[0] != "a.go" {
		t.Fatalf("Select PATTERN: %v", got)
	}
	if tv.cmdBar.Open || !tv.listFocused {
		t.Fatalf("after success: bar open %v, list focused %v", tv.cmdBar.Open, tv.listFocused)
	}

	d.runBar("Go PATH={dest}")
	d.settle()
	if l.Path != dest {
		t.Fatalf("Go PATH={dest}: %q, want %q", l.Path, dest)
	}

	d.runBar("Selct ALL")
	if !tv.cmdBar.Open || !strings.Contains(tv.cmdBar.Hint, `unknown command "Selct"`) {
		t.Fatalf("error: bar open %v, hint %q", tv.cmdBar.Open, tv.cmdBar.Hint)
	}
	if l.SelFiles != 0 {
		t.Fatal("a failed command must not run")
	}
	// ↑ browses the history: the failed line is the newest, then the one
	// before it.
	d.key(key.NameUpArrow, 0)
	if got := tv.cmdBar.Text(); got != "Go PATH={dest}" {
		t.Fatalf("history: %q", got)
	}
	d.key(key.NameDownArrow, 0)
	d.key(key.NameDownArrow, 0)
	if got := tv.cmdBar.Text(); got != "" {
		t.Fatalf("history end: %q", got)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if tv.cmdBar.Open || !tv.listFocused {
		t.Fatalf("Esc: bar open %v, list focused %v", tv.cmdBar.Open, tv.listFocused)
	}
}

// runBar runs line through the command bar of the active pane.
func (d *uiDriver) runBar(line string) {
	d.t.Helper()
	d.key("P", key.ModShortcut|key.ModShift)
	if !d.tv().cmdBar.Open {
		d.t.Fatal("Ctrl+Shift+P did not open the command bar")
	}
	d.settleFocus()
	d.typeText(line)
	d.key(key.NameReturn, 0)
	d.settleFocus()
}

// closeBar closes the command bar with Esc.
func (d *uiDriver) closeBar() {
	d.key(key.NameEscape, 0)
	d.settleFocus()
}

// dualFileDriver is a driver with files in the first lister and the empty
// folder dest in the second one.
func dualFileDriver(t *testing.T, names ...string) (d *uiDriver, dest string) {
	d = newFileDriver(t, names...)
	d.useQueue(&fakeRecycle{})
	if !d.u.ws.Dual {
		d.u.ws.ToggleDual()
	}
	dest = t.TempDir()
	d.u.ws.Panes[1].Lister().Navigate(dest)
	d.settle()
	d.settleFocus()
	return d, dest
}

// TestCopyMoveCommands copies to a folder given with TO and moves into the
// other lister without one.
func TestCopyMoveCommands(t *testing.T) {
	d, dest := dualFileDriver(t, "a.txt", "b.txt")
	l := d.u.lister()
	other := t.TempDir()

	d.runBar("Copy " + `"` + l.Join("a.txt") + `"` + " TO=" + other)
	d.waitFor("a.txt copied", func() bool { return exists(filepath.Join(other, "a.txt")) })
	if !exists(l.Join("a.txt")) {
		t.Fatal("copy removed the source")
	}

	d.runBar("Select PATTERN=b.txt")
	d.runBar("Move")
	d.waitFor("b.txt moved", func() bool { return exists(filepath.Join(dest, "b.txt")) && !exists(l.Join("b.txt")) })
}

// TestCopyMoveToPath: TO works like cp and mv. A path that is not a folder
// is the new name of a single entry; a relative one is taken from the
// lister's folder. Bad targets are refused at the command bar.
func TestCopyMoveToPath(t *testing.T) {
	d, dest := dualFileDriver(t, "a.txt", "b.txt", "c.txt")
	if err := testClip(t).WriteFiles([]string{d.u.lister().Join("a.txt")}, false); err != nil { // else PASTE is off
		t.Fatal(err)
	}
	l := d.u.lister()
	tv := d.tv()

	// Rename in place with a relative TO.
	d.runBar(`Move "` + l.Join("a.txt") + `" TO=n.txt`)
	d.waitFor("a.txt renamed to n.txt", func() bool { return exists(l.Join("n.txt")) && !exists(l.Join("a.txt")) })

	// Copy under a new name into another folder.
	d.runBar(`Copy "` + l.Join("b.txt") + `" TO=` + filepath.Join(dest, "copy.txt"))
	d.waitFor("copy.txt", func() bool { return exists(filepath.Join(dest, "copy.txt")) })
	if !exists(l.Join("b.txt")) || exists(filepath.Join(dest, "b.txt")) {
		t.Fatal("Copy TO=<new name> did not copy under that name")
	}

	for _, s := range []struct{ line, hint string }{
		{`Copy "` + l.Join("c.txt") + `" TO=` + filepath.Join(dest, "missing") + `\`, "not found"},
		{`Copy "` + l.Join("c.txt") + `" TO=` + filepath.Join(dest, "missing", "x.txt"), "not found"},
		{`Copy "` + l.Join("b.txt") + `" "` + l.Join("c.txt") + `" TO=` + filepath.Join(dest, "new"), "not found"},
		{`Copy "` + l.Join("b.txt") + `" "` + l.Join("c.txt") + `" TO=` + filepath.Join(dest, "copy.txt"), "is not a folder"},
		{`Copy "` + l.Join("c.txt") + `" TO=` + filepath.Join(dest, "CON"), `"CON"`},
		{`Clipboard PASTE TO=` + filepath.Join(dest, "missing"), "not found"},
	} {
		d.runBar(s.line)
		d.waitFor("hint", func() bool { return tv.cmdBar.Hint != "" })
		if !tv.cmdBar.Open || !strings.Contains(tv.cmdBar.Hint, s.hint) {
			t.Fatalf("%s: bar open %v, hint %q, want %q", s.line, tv.cmdBar.Open, tv.cmdBar.Hint, s.hint)
		}
		d.closeBar()
	}
	d.settle()
	if exists(filepath.Join(dest, "missing")) || exists(filepath.Join(dest, "new")) {
		t.Fatal("a refused TO created a folder")
	}
}

// TestToCheckInBackground: the check of TO reads the file system off the
// UI thread. While it is held the frames go on and the bar stays open
// without a hint; the hint comes once it ends.
func TestToCheckInBackground(t *testing.T) {
	d, dest := dualFileDriver(t, "a.txt")
	l := d.u.lister()
	tv := d.tv()
	release := make(chan struct{})
	statPath = func(p string) (os.FileInfo, error) {
		select {
		case <-release:
		case <-time.After(2 * time.Second): // checked on the UI thread: the frames stood still
		}
		return os.Stat(p)
	}
	t.Cleanup(func() { statPath = os.Stat })

	start := time.Now()
	d.runBar(`Copy "` + l.Join("a.txt") + `" TO=` + filepath.Join(dest, "missing") + `\`)
	if time.Since(start) > time.Second || !tv.cmdBar.Open || tv.cmdBar.Hint != "" {
		t.Fatalf("while checking: took %v, bar open %v, hint %q", time.Since(start), tv.cmdBar.Open, tv.cmdBar.Hint)
	}
	close(release)
	d.waitFor("hint", func() bool { return strings.Contains(tv.cmdBar.Hint, "not found") })
}

// TestCreateFolderCommand creates folders by name and refuses bad names at
// the command bar.
func TestCreateFolderCommand(t *testing.T) {
	d, _ := dualFileDriver(t, "a.txt")
	l := d.u.lister()
	tv := d.tv()

	d.runBar(`CreateFolder NAME=x\y`)
	d.waitFor(`x\y created`, func() bool { return exists(l.Join(filepath.Join("x", "y"))) })

	// A no-break space (U+00A0) is a name, not a blank to trim.
	d.runBar("CreateFolder NAME=\" \"")
	d.waitFor("U+00A0 created", func() bool { return exists(l.Join(" ")) })

	d.runBar("CreateFolder NAME=CON")
	if !tv.cmdBar.Open || !strings.Contains(tv.cmdBar.Hint, `"CON"`) {
		t.Fatalf("CON: bar open %v, hint %q", tv.cmdBar.Open, tv.cmdBar.Hint)
	}
	if exists(l.Join("CON")) {
		t.Fatal("CON was created")
	}
	d.closeBar()

	d.runBar("CreateFolder")
	if !d.u.dlg.IsOpen() {
		t.Fatal("CreateFolder without NAME: no dialog")
	}
}

// TestRenameCommand: Rename from the command bar keeps the rename editor
// open with the focus (the bar must not hand the focus back to the list).
func TestRenameCommand(t *testing.T) {
	d := newFileDriver(t, "old.txt")
	l := d.u.lister()
	tv := d.tv()
	d.settleFocus()

	d.runBar("Rename")
	if tv.cmdBar.Open || !tv.list.Renaming() || tv.renaming != "old.txt" {
		t.Fatalf("bar open %v, renaming %v %q", tv.cmdBar.Open, tv.list.Renaming(), tv.renaming)
	}
	d.typeText("new") // replaces the selected name, keeps ".txt"
	d.key(key.NameReturn, 0)
	d.waitFor("renamed", func() bool { return exists(l.Join("new.txt")) })
}

// TestDisabledCommands: a command with nothing to do says so in the command
// bar, its key does nothing.
func TestDisabledCommands(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	tv := d.tv()
	d.settleFocus()

	d.runBar("Undo")
	if !tv.cmdBar.Open || tv.cmdBar.Hint != "Undo: not available here" {
		t.Fatalf("Undo: bar open %v, hint %q", tv.cmdBar.Open, tv.cmdBar.Hint)
	}
	d.closeBar()
	d.key("Z", key.ModShortcut)
	d.key("W", key.ModShortcut) // the only tab
	d.frame()
	if d.u.dlg.IsOpen() {
		t.Fatal("a key without anything to do opened a dialog")
	}
	if len(d.u.ws.Panes[d.u.ws.Active].Tabs) != 1 {
		t.Fatal("the only tab was closed")
	}
}

// TestTabCommands goes through the tabs, closes and moves one.
func TestTabCommands(t *testing.T) {
	d, _ := dualFileDriver(t, "a.txt")
	ws := d.u.ws
	i := ws.Active
	pane := ws.Panes[i]

	d.key("T", key.ModShortcut) // Tab DUPLICATE
	d.settleFocus()
	d.key("T", key.ModShortcut)
	d.settleFocus()
	if len(pane.Tabs) != 3 || pane.Current != 2 {
		t.Fatalf("Ctrl+T: %d tabs, current %d", len(pane.Tabs), pane.Current)
	}
	d.runBar("Tab PREV")
	if pane.Current != 1 {
		t.Fatalf("Tab PREV: current %d", pane.Current)
	}
	d.runBar("Tab LOCK=locked")
	if pane.Tabs[1].Lock != app.LockHard {
		t.Fatalf("Tab LOCK: %v", pane.Tabs[1].Lock)
	}
	n := len(ws.Panes[1-i].Tabs)
	d.runBar("Tab MOVETOOTHER")
	if len(pane.Tabs) != 2 || len(ws.Panes[1-i].Tabs) != n+1 {
		t.Fatalf("Tab MOVETOOTHER: %d and %d tabs", len(pane.Tabs), len(ws.Panes[1-i].Tabs))
	}
	d.u.activate(i) // the moved tab took the other lister along
	d.settleFocus()
	d.runBar("Tab CLOSEOTHERS")
	if len(pane.Tabs) != 1 {
		t.Fatalf("Tab CLOSEOTHERS: %d tabs", len(pane.Tabs))
	}
	d.runBar("Tab CLOSE")
	if !d.tv().cmdBar.Open || !strings.Contains(d.tv().cmdBar.Hint, "not available here") {
		t.Fatalf("closing the last tab: hint %q", d.tv().cmdBar.Hint)
	}
}

// TestClipboardCommands copies and pastes through the fake clipboard.
func TestClipboardCommands(t *testing.T) {
	fc := testClip(t)
	d, dest := dualFileDriver(t, "a.txt")
	l := d.u.lister()

	d.key("C", key.ModShortcut) // cursor on a.txt; written off the UI thread
	d.waitFor("Ctrl+C", func() bool { return fc.Available().Files })
	if files, move, _ := fc.ReadFiles(); len(files) != 1 || files[0] != l.Join("a.txt") || move {
		t.Fatalf("Ctrl+C: %v move %v", files, move)
	}
	d.runBar("Clipboard PASTE TO={dest}")
	d.waitFor("a.txt pasted", func() bool { return exists(filepath.Join(dest, "a.txt")) })

	d.runBar("Clipboard COPYPATHS")
	if _, data, ok := d.router.WriteClipboard(); !ok || string(data) != l.Join("a.txt") {
		t.Fatalf("COPYPATHS: %q %v", data, ok)
	}
}

// TestOpenAndFavoriteCommands opens a folder in a new tab and toggles the
// folder as a favorite.
func TestOpenAndFavoriteCommands(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	d := newFileDriver(t, "a.txt")
	l := d.u.lister()
	if err := os.Mkdir(l.Join("sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	d.waitFor("sub listed", func() bool { return l.IndexOf("sub") >= 0 })
	l.Cursor = l.IndexOf("sub")
	pane := d.u.ws.Panes[d.u.ws.Active]

	d.runBar("Open NEWTAB BACKGROUND")
	if len(pane.Tabs) != 2 || pane.Tabs[1].Path != l.Join("sub") || pane.Current != 0 {
		t.Fatalf("Open NEWTAB BACKGROUND: %d tabs, current %d", len(pane.Tabs), pane.Current)
	}
	// Without BACKGROUND the new tab comes to the front, as with Go and Tree.
	d.runBar("Open NEWTAB")
	if len(pane.Tabs) != 3 || pane.Current != 1 || pane.Tabs[1].Path != l.Join("sub") {
		t.Fatalf("Open NEWTAB: %d tabs, current %d", len(pane.Tabs), pane.Current)
	}
	if err := commands.Validate("Open BACKGROUND"); err == nil {
		t.Fatal("Open BACKGROUND without NEWTAB accepted")
	}
	d.runBar("Tab PREV") // back to the first tab
	d.settle()
	if d.u.lister() != l {
		t.Fatal("Tab PREV: not the first tab")
	}
	d.key(key.NameReturn, 0) // Open
	d.settle()
	if l.Path != filepath.Join(filepath.Dir(l.Path), "sub") || filepath.Base(l.Path) != "sub" {
		t.Fatalf("Enter: %q", l.Path)
	}

	d.key("D", key.ModShortcut) // Favorite TOGGLE
	if d.u.favorites.Index(l.Path) < 0 {
		t.Fatal("Ctrl+D did not add the folder")
	}
	d.runBar("Favorite REMOVE")
	if d.u.favorites.Index(l.Path) >= 0 {
		t.Fatal("Favorite REMOVE kept the folder")
	}
}

// TestValidateArgs: Validate (keymap.json, the key panel) refuses
// arguments that do not go together, as Run does; every default line of
// every section passes.
func TestValidateArgs(t *testing.T) {
	for _, sec := range keymapSections {
		for _, b := range sectionDefaults(sec) {
			if err := lineValidator(sec)(b.line); err != nil {
				t.Errorf("%s %q: %v", sec, b.line, err)
			}
		}
	}
	for _, tc := range []struct{ line, err string }{
		{`Go UP c:\`, "UP and PATH exclude each other"},
		{"Go UP PATH={dest}", "UP and PATH exclude each other"},
		{"Go", "Go needs one of"},
		{"Go UP NEWTAB", "NEWTAB needs PATH, THISPC or RECYCLEBIN"},
		{"Go BACK MENU COUNT=2", "MENU takes no COUNT"},
		{`Go c:\ d:\`, "more than one PATH"},
		{"Select ALL DESELECT", "DESELECT needs PATTERN or PROMPT"},
		{"Select ALL NONE", "exclude each other"},
		{"Set", "Set needs one of"},
		{"Column RESET HIDE=size", "exclude each other"},
		{"Focus OTHER TREE", "exclude each other"},
		{"Cursor UP DOWN", "exclude each other"},
		{"Clipboard COPY TO=c:\\", "TO needs PASTE or PASTELINK"},
		{"Clipboard PASTE x.txt", "PASTE and PASTELINK take no files"},
		{"Favorite MENU PATH=c:\\", "MENU takes no PATH"},
		{"Favorite ADD REMOVE", "exclude each other"},
		{"Tab NEW CLOSE", "exclude each other"},
		{"TabGroup LOAD=x BOTH", "BOTH needs SAVE"},
		{"Tree TOGGLE NEWTAB", "NEWTAB and OTHER need OPEN"},
		{"Keymap CLOSE MENU", "exclude each other"},
	} {
		err := lineValidator("list")(tc.line)
		if err == nil || !strings.Contains(err.Error(), tc.err) {
			t.Errorf("%q: %v, want %q", tc.line, err, tc.err)
		}
	}
	for _, line := range []string{"Go BACK MENU", "Go PATH={dest} NEWTAB BACKGROUND", "Select PROMPT DESELECT", "Keymap", "Keymap PAGE=toggle", "Set VIEW=list HIDDEN=on"} {
		if err := lineValidator("list")(line); err != nil {
			t.Errorf("%q: %v", line, err)
		}
	}
}
