package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"
)

// toolLabels returns the labels of the completions of field Command joined
// by |, and the selected one.
func (d *uiDriver) toolLabels() (string, int) {
	items, sel := d.u.toolPanel.cmdComp.Completions()
	var out []string
	for _, it := range items {
		out = append(out, it.Label)
	}
	return strings.Join(out, "|"), sel
}

// toolCommandField edits row label and goes on to its field Command.
func (d *uiDriver) toolCommandField(label string) *toolField {
	d.t.Helper()
	d.toolCursorTo(label)
	d.toolEdit()
	for d.toolField().name != toolFieldCommand {
		d.toolTab()
	}
	return d.toolField()
}

// fieldCaret returns the text of field f and its caret as a byte offset.
func fieldCaret(f *toolField) (string, int) { return editorCaret(&f.editor) }

// TestToolCommandComplete: field Command completes the line of its caret
// as the command bar does; Tab takes the selected or first completion into
// that line, the others stay; Ctrl+Enter applies all lines; the status row
// shows the syntax of the caret's line.
func TestToolCommandComplete(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	d.toolCommandField("Split")
	d.setText("Go UP\nKey")
	if got, _ := d.toolLabels(); got != "Keymap" {
		t.Fatalf("Key in line 2: %q", got)
	}
	d.key(key.NameTab, 0)
	d.frame()
	f := d.toolField()
	if txt, caret := fieldCaret(f); txt != "Go UP\nKeymap " || caret != len(txt) {
		t.Fatalf("after Tab: %q, caret %d", txt, caret)
	}
	if p.edit.cur != 3 {
		t.Fatalf("Tab with the list left the field: %d", p.edit.cur)
	}
	if got, _ := d.toolLabels(); !strings.Contains(got, "CHANGE") {
		t.Fatalf("arguments after Tab: %q", got)
	}
	if s := p.toolEditStatus(); !strings.HasPrefix(s, "Keymap ") {
		t.Errorf("status %q, want the syntax of Keymap", s)
	}
	d.key(key.NameReturn, key.ModShortcut)
	d.settleFocus()
	if p.edit.on {
		t.Fatal("Ctrl+Enter did not apply")
	}
	if b, _ := barButton(u, "Split"); !slices.Equal(b.Command, cmdLines{"Go UP", "Keymap"}) {
		t.Fatalf("command %q", b.Command)
	}
	if p.cmdComp.Open() {
		t.Error("the list stays after Ctrl+Enter")
	}
}

// TestToolCommandCompleteKeys: with the list closed ↑ ↓ move the caret
// between lines and Tab goes to the next field; with it open ↓ ↑ select,
// Enter takes the selected one and without a selection makes a new line;
// the first Esc closes the list, the second drops the field; Ctrl+Space
// opens the list in an empty line.
func TestToolCommandCompleteKeys(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	f := d.toolCommandField("Split")

	// Closed: the arrows are the editor's.
	d.setText("Go UP\nGo BACK")
	if p.cmdComp.Open() {
		d.key(key.NameEscape, 0) // the list for the typed text
	}
	if !p.edit.on || p.cmdComp.Open() {
		t.Fatalf("list closed: editing %v, list %v", p.edit.on, p.cmdComp.Open())
	}
	d.key(key.NameUpArrow, 0)
	if line, _ := f.editor.CaretPos(); line != 0 || p.cmdComp.Open() {
		t.Fatalf("↑ with the list closed: caret in line %d, list %v", line, p.cmdComp.Open())
	}

	// Open: ↓ ↑ select, Enter takes the selected one.
	d.key(key.NameEnd, key.ModShortcut)
	d.key(key.NameReturn, 0)
	d.typeText("Fav")
	if got, _ := d.toolLabels(); got != "Favorite" {
		t.Fatalf("Fav: %q", got)
	}
	d.key(key.NameDownArrow, 0)
	if _, sel := d.toolLabels(); sel != 0 {
		t.Fatalf("↓: selected %d", sel)
	}
	if line, _ := f.editor.CaretPos(); line != 2 {
		t.Fatalf("↓ with the list moved the caret to line %d", line)
	}
	d.key(key.NameReturn, 0)
	d.frame()
	if txt := f.editor.Text(); txt != "Go UP\nGo BACK\nFavorite " || !p.edit.on {
		t.Fatalf("Enter on the selected one: %q, editing %v", txt, p.edit.on)
	}

	// The first Esc closes the list, Enter without a selection is a new line.
	if !p.cmdComp.Open() {
		t.Fatal("no arguments after Enter")
	}
	d.key(key.NameEscape, 0)
	if p.cmdComp.Open() || !p.edit.on {
		t.Fatalf("first Esc: list %v, editing %v", p.cmdComp.Open(), p.edit.on)
	}
	d.key(key.NameReturn, 0)
	if txt := f.editor.Text(); txt != "Go UP\nGo BACK\nFavorite \n" {
		t.Fatalf("Enter without a list: %q", txt)
	}

	// Ctrl+Space in the empty line: the command names.
	d.key(key.NameSpace, key.ModShortcut)
	d.frame()
	if got, _ := d.toolLabels(); !strings.Contains(got, "Keymap") {
		t.Fatalf("Ctrl+Space in an empty line: %q", got)
	}
	d.key(key.NameEscape, 0)
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.edit.on {
		t.Fatal("second Esc: still editing")
	}
	if b, _ := barButton(u, "Split"); !slices.Equal(b.Command, cmdLines{"Go UP", "Go BACK"}) {
		t.Fatalf("Esc applied %q", b.Command)
	}

	// Tab with the list closed: the next field (round to Text).
	d.toolCommandField("Split")
	d.key(key.NameEnd, key.ModShortcut)
	d.toolTab()
	if p.edit.cur != 0 {
		t.Fatalf("Tab with the list closed: field %d", p.edit.cur)
	}
}

// TestToolCommandCompletePaths: a path in line 2 is completed from the
// active lister's folder, listed in the background, and replaces only its
// part of that line.
func TestToolCommandCompletePaths(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	root := t.TempDir()
	for _, n := range []string{"Docs", "Data"} {
		if err := os.Mkdir(filepath.Join(root, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	u.lister().Navigate(root)
	d.settle()
	d.openToolPanel()
	f := d.toolCommandField("Split")
	d.setText("Go UP\nGo PATH=Do")
	d.waitFor("folders", func() bool { got, _ := d.toolLabels(); return strings.HasPrefix(got, `Docs\|`) })
	d.key(key.NameTab, 0)
	d.frame()
	if txt := f.editor.Text(); txt != "Go UP\nGo PATH=Docs\\" {
		t.Fatalf("after Tab: %q", txt)
	}
}
