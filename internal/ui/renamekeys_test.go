package ui

import (
	"slices"
	"testing"

	"gioui.org/io/key"
)

// The rename editor moves, selects and deletes by parts of the name
// (Ctrl+← →, with Shift, Ctrl+Backspace/Delete), and End stops before the
// extension first (U2f).
func TestRenameWordKeys(t *testing.T) {
	d := newFileDriver(t, "my-file_v2.txt")
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	l, tv := d.u.lister(), d.tv()
	d.u.startRename(d.u.pane(0), l.IndexOf("my-file_v2.txt"))
	d.frame()
	d.frame()
	caret := func() int { _, c := tv.list.RenameLine(); return c }
	ctrl := key.ModShortcutAlt

	d.key(key.NameHome, 0)
	var got []int
	for range 7 {
		d.key(key.NameRightArrow, ctrl)
		got = append(got, caret())
	}
	if want := []int{2, 3, 7, 8, 10, 11, 14}; !slices.Equal(got, want) {
		t.Fatalf("Ctrl+→ stops %v, want %v", got, want)
	}
	d.key(key.NameLeftArrow, ctrl)
	if c := caret(); c != 11 {
		t.Fatalf("Ctrl+← from the end: %d, want 11", c)
	}
	d.key(key.NameHome, 0)
	d.key(key.NameRightArrow, ctrl)
	d.key(key.NameRightArrow, ctrl|key.ModShift)
	d.key(key.NameRightArrow, ctrl|key.ModShift)
	if _, sel := renameText(tv); sel != "-file" {
		t.Fatalf("Ctrl+Shift+→ twice selected %q, want -file", sel)
	}

	// End: before the extension, then to the end; Shift+End selects so.
	d.key(key.NameHome, 0)
	d.key(key.NameEnd, 0)
	if c := caret(); c != 10 {
		t.Fatalf("End: %d, want 10 (before .txt)", c)
	}
	d.key(key.NameEnd, 0)
	if c := caret(); c != 14 {
		t.Fatalf("second End: %d, want 14", c)
	}
	d.key(key.NameHome, 0) // from the end: to the start of the extension
	d.key(key.NameHome, 0)
	d.key(key.NameEnd, key.ModShift)
	if _, sel := renameText(tv); sel != "my-file_v2" {
		t.Fatalf("Shift+End selected %q, want my-file_v2", sel)
	}
	d.key(key.NameEnd, key.ModShift)
	if _, sel := renameText(tv); sel != "my-file_v2.txt" {
		t.Fatalf("second Shift+End selected %q", sel)
	}

	// Home inside the extension: to its start, then to the start of the
	// name; Shift+Home selects so. At the start of the extension (or
	// before) it goes to the start at once.
	d.key(key.NameEnd, 0)
	d.key(key.NameEnd, 0)
	d.key(key.NameHome, 0)
	if c := caret(); c != 11 {
		t.Fatalf("Home in the extension: %d, want 11 (after the dot)", c)
	}
	d.key(key.NameHome, 0)
	if c := caret(); c != 0 {
		t.Fatalf("second Home: %d, want 0", c)
	}
	d.key(key.NameEnd, 0)
	d.key(key.NameEnd, 0)
	d.key(key.NameHome, key.ModShift)
	if _, sel := renameText(tv); sel != "txt" {
		t.Fatalf("Shift+Home selected %q, want txt", sel)
	}
	d.key(key.NameHome, key.ModShift)
	if _, sel := renameText(tv); sel != "my-file_v2.txt" {
		t.Fatalf("second Shift+Home selected %q", sel)
	}
	d.key(key.NameEnd, 0) // before the dot: Home goes to the start
	d.key(key.NameHome, 0)
	if c := caret(); c != 0 {
		t.Fatalf("Home before the extension: %d, want 0", c)
	}

	// Ctrl+Backspace and Ctrl+Delete remove one part each.
	d.key(key.NameHome, 0)
	for range 3 {
		d.key(key.NameRightArrow, ctrl) // to 7, before "_"
	}
	if c := caret(); c != 7 {
		t.Fatalf("caret %d, want 7", c)
	}
	d.key(key.NameDeleteBackward, ctrl)
	if txt, _ := renameText(tv); txt != "my-_v2.txt" {
		t.Fatalf("Ctrl+Backspace: %q, want my-_v2.txt", txt)
	}
	d.key(key.NameDeleteForward, ctrl)
	if txt, _ := renameText(tv); txt != "my-v2.txt" {
		t.Fatalf("Ctrl+Delete: %q, want my-v2.txt", txt)
	}
	if !tv.list.Renaming() {
		t.Fatal("the word keys ended renaming")
	}
}
