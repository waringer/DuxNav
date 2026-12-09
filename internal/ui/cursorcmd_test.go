package ui

import (
	"fmt"
	"strings"
	"testing"

	"gioui.org/io/key"
)

// newManyDriver opens a folder with n files f00, f01, ….
func newManyDriver(t *testing.T, n int) *uiDriver {
	t.Helper()
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("f%02d", i)
	}
	d := newFileDriver(t, names...)
	d.settleFocus()
	return d
}

// TestCursorCommand runs Cursor from the command bar: END, HOME, EXTEND,
// KEEPSEL, a column step in List and horizontal scrolling in Details.
func TestCursorCommand(t *testing.T) {
	const n = 60
	d := newManyDriver(t, n)
	l := d.u.lister()
	tv := d.tv()

	d.runBar("Cursor END")
	if l.Cursor != n-1 {
		t.Fatalf("END: cursor %d", l.Cursor)
	}
	d.runBar("Cursor HOME")
	if l.Cursor != 0 {
		t.Fatalf("HOME: cursor %d", l.Cursor)
	}
	d.runBar("Cursor DOWN EXTEND")
	if l.Cursor != 1 || l.SelFiles != 2 {
		t.Fatalf("DOWN EXTEND: cursor %d, selected %d", l.Cursor, l.SelFiles)
	}
	d.runBar("Cursor DOWN KEEPSEL")
	if l.Cursor != 2 || l.SelFiles != 2 || l.IsSelected(2) {
		t.Fatalf("DOWN KEEPSEL: cursor %d, selected %d", l.Cursor, l.SelFiles)
	}

	d.runBar("Cursor UP DOWN")
	if !tv.cmdBar.Open || tv.cmdBar.Hint == "" {
		t.Fatalf("two directions: bar open %v, hint %q", tv.cmdBar.Open, tv.cmdBar.Hint)
	}
	d.closeBar()

	// List: RIGHT goes a column further.
	d.runBar("Set VIEW=list")
	d.frame()
	pl := tv.list.PerLine()
	if pl < 2 || pl >= n {
		t.Fatalf("List shows %d per column", pl)
	}
	d.runBar("Cursor HOME")
	d.runBar("Cursor RIGHT")
	// The open command bar takes two rows (input and syntax), so the
	// column may be shorter while the command runs.
	if l.Cursor < pl-2 || l.Cursor > pl {
		t.Fatalf("RIGHT in List: cursor %d, want a column (%d rows)", l.Cursor, pl)
	}

	// Details: RIGHT scrolls the columns, the cursor stays.
	d.runBar("Set VIEW=details")
	tv.list.Columns[colName].Width = 3000 // wider than the window
	d.frame()
	d.frame() // the scroll range lags one frame behind
	before := l.Cursor
	d.runBar("Cursor RIGHT")
	d.frame()
	if tv.list.ScrollX() <= 0 || l.Cursor != before {
		t.Fatalf("RIGHT in Details: scrollX %d, cursor %d (was %d)", tv.list.ScrollX(), l.Cursor, before)
	}
}

// TestCursorBindings: the cursor keys run Cursor, with Shift as EXTEND and
// Ctrl as KEEPSEL.
func TestCursorBindings(t *testing.T) {
	for _, tc := range []struct {
		name key.Name
		mods key.Modifiers
		line string
	}{
		{key.NameDownArrow, 0, "Cursor DOWN"},
		{key.NameDownArrow, key.ModShift, "Cursor DOWN EXTEND"},
		{key.NameDownArrow, key.ModShortcut, "Cursor DOWN KEEPSEL"},
		{key.NameEnd, key.ModShortcut | key.ModShift, "Cursor END EXTEND KEEPSEL"},
		{key.NameUpArrow, key.ModAlt, "Go UP"},
	} {
		if got, _ := lookupBinding(defaultListBindings, key.Event{Name: tc.name, Modifiers: tc.mods}); got != tc.line {
			t.Errorf("%v %v: %q, want %q", tc.mods, tc.name, got, tc.line)
		}
	}

	d := newManyDriver(t, 5)
	l := d.u.lister()
	d.key(key.NameDownArrow, key.ModShift)
	if l.Cursor != 1 || l.SelFiles != 2 {
		t.Fatalf("Shift+Down: cursor %d, selected %d", l.Cursor, l.SelFiles)
	}
	d.key(key.NameDownArrow, key.ModShortcut)
	if l.Cursor != 2 || l.SelFiles != 2 {
		t.Fatalf("Ctrl+Down: cursor %d, selected %d", l.Cursor, l.SelFiles)
	}
	d.key(key.NameEnd, key.ModShortcut|key.ModShift)
	if l.Cursor != 4 || !l.IsSelected(4) {
		t.Fatalf("Ctrl+Shift+End: cursor %d, selected %v", l.Cursor, l.IsSelected(4))
	}
}

// TestTreeCursorCommand: the cursor keys of the tree run Cursor on the
// tree; EXTEND and KEEPSEL are refused there; an empty list has no cursor.
func TestTreeCursorCommand(t *testing.T) {
	d, root := newTreeDriver(t, "a", "b")
	u := d.u
	m := u.tree.model
	d.key("E", key.ModShortcut|key.ModShift)
	d.settleFocus()
	if !u.tree.focused {
		t.Fatal("the tree has no focus")
	}
	if line, _ := lookupBinding(defaultTreeBindings, key.Event{Name: key.NameDownArrow}); line != "Cursor DOWN" {
		t.Fatalf("tree Down: %q", line)
	}
	d.key(key.NameHome, 0)
	if m.Cursor != 0 {
		t.Fatalf("Home: cursor %d", m.Cursor)
	}
	d.key(key.NameDownArrow, 0)
	if m.Cursor != 1 {
		t.Fatalf("Down: cursor %d", m.Cursor)
	}
	d.key(key.NameEnd, 0)
	if m.Cursor != m.Len()-1 {
		t.Fatalf("End: cursor %d of %d", m.Cursor, m.Len())
	}
	// → on the node of root expands it.
	m.SetCursor(indexOfNode(m, treeNodeOf(m, root)))
	d.key(key.NameRightArrow, 0)
	d.waitFor("expanded", func() bool { return treeNodeOf(m, root).Expanded })

	err := commands.Run(&cmdCtx{cmdTarget: u.treeTarget(m.CursorNode()), u: u}, "Cursor DOWN EXTEND")
	if err == nil || !strings.Contains(err.Error(), "EXTEND and KEEPSEL need the list") {
		t.Fatalf("EXTEND in the tree: %v", err)
	}

	e, _ := newDirDriver(t)
	if !isDisabled(commands.Check(&cmdCtx{cmdTarget: cmdTarget{p: e.u.pane(0)}, u: e.u}, "Cursor DOWN")) {
		t.Fatal("Cursor in an empty list is available")
	}
}
