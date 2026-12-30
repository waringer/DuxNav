package ui

import (
	"os"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
)

// ctxFilterFile has an entry for every file (Plain), one for patterns
// (Conv) and a submenu for folders only (Git).
const ctxFilterFile = `{"version": 1, "entries": [
	{"text": "Plain", "command": "Go UP"},
	{"text": "Conv", "match": ["*.jpg", "a b.txt"], "command": "Go UP"},
	{"text": "Git", "folders": true, "match": [], "menu": [{"text": "Log", "command": "Go UP"}]}
]}`

// ctxFieldNamed returns the field called name of the entry being edited.
func (d *uiDriver) ctxFieldNamed(name string) *toolField {
	d.t.Helper()
	f := d.u.ctxPanel.edit.field(name)
	if f == nil {
		d.t.Fatalf("no field %s", name)
	}
	return f
}

// ctxCheckPoint returns the window position of the box of the switch in
// field row k from the bottom (0 the last): the fields of an entry at the
// top end with Files, Patterns and Folders at the bottom of the page.
func (d *uiDriver) ctxCheckPoint(fromEnd int) f32.Point {
	u := d.u
	pad, rowH := float32(u.th.Pad), float32(u.th.BarHeight)
	bottom := 600 - pad
	var y float32
	switch fromEnd {
	case 0: // Folders
		y = bottom - rowH/2
	default: // Files, above Patterns
		y = bottom - rowH - (rowH + 2) - rowH/2
	}
	return f32.Pt(float32(u.ctxPanel.origin.X)+pad+90+8, y)
}

// ctxEntry returns the good entry called text of the menus, nil if none.
func ctxEntry(u *Window, text string) *ctxMenuEntry {
	for i := range u.ctxMenu {
		if u.ctxMenu[i].Text == text {
			return &u.ctxMenu[i]
		}
	}
	return nil
}

// TestSplitPatterns: the patterns of field Patterns, as quotePattern
// writes them.
func TestSplitPatterns(t *testing.T) {
	for _, ps := range [][]string{
		nil,
		{"*.jpg"},
		{"*.jpg", "a b.txt", `say "hi"`, "a,b", "", "{x}", "re:^a\tb$"},
	} {
		var qs []string
		for _, p := range ps {
			qs = append(qs, quotePattern(p))
		}
		s := ""
		for i, q := range qs {
			if i > 0 {
				s += " "
			}
			s += q
		}
		got, err := splitPatterns("  " + s + " ")
		if err != nil || !slices.Equal(got, ps) {
			t.Errorf("%q: %q, %v; want %q", s, got, err, ps)
		}
	}
	if got, err := splitPatterns(`*.jpg  a"b c"d`); err != nil || !slices.Equal(got, []string{"*.jpg", "ab cd"}) {
		t.Errorf("quote within: %q, %v", got, err)
	}
	if _, err := splitPatterns(`*.jpg "a b`); err == nil || err.Error() != "unclosed quote" {
		t.Errorf("open quote: %v", err)
	}
}

// TestCtxEditFilterFields: an entry at the top has its filter as fields,
// a submenu at the top too, an item in a submenu not; their values come
// from the file.
func TestCtxEditFilterFields(t *testing.T) {
	d := ctxPageDriver(t, ctxFilterFile)
	p := &d.u.ctxPanel
	names := func() (ns []string) {
		for _, f := range p.edit.fields {
			ns = append(ns, f.name)
		}
		return
	}
	for _, c := range []struct {
		row                      string
		files, patterns, folders string
	}{
		{"Plain", "on", "", ""},
		{"Conv", "on", `*.jpg "a b.txt"`, ""},
		{"Git", "", "", "on"},
	} {
		d.ctxToTable(c.row)
		d.ctxEdit()
		if f := d.ctxFieldNamed(toolFieldFiles); f.check == nil || f.text() != c.files {
			t.Errorf("%s: Files %q", c.row, f.text())
		}
		if f := d.ctxFieldNamed(toolFieldPatterns); f.check != nil || f.text() != c.patterns {
			t.Errorf("%s: Patterns %q", c.row, f.text())
		}
		if f := d.ctxFieldNamed(toolFieldFolders); f.check == nil || f.text() != c.folders {
			t.Errorf("%s: Folders %q", c.row, f.text())
		}
		if c.row == "Git" && !slices.Equal(names(), []string{"Text", "Icon", "Files", "Patterns", "Folders"}) {
			t.Errorf("submenu: %v", names())
		}
		d.key(key.NameEscape, 0)
		d.settleFocus()
	}
	d.ctxToTable("Log")
	d.ctxEdit()
	if !slices.Equal(names(), []string{"Text", "Icon", "Tip", "Command"}) {
		t.Fatalf("item in a submenu: %v", names())
	}
}

// TestCtxEditFiles: Space on Files switches it at once; off, Patterns is
// grey and keeps its text, Tab passes it; on again, the patterns apply
// again; editing ended while off loses them.
func TestCtxEditFiles(t *testing.T) {
	d := ctxPageDriver(t, ctxFilterFile)
	u, p := d.u, &d.u.ctxPanel
	d.ctxToTable("Conv")
	d.ctxEdit()
	d.ctxTabTo(toolFieldFiles)
	d.key(key.NameSpace, 0)
	d.frame()
	if !p.edit.on || d.ctxField().name != toolFieldFiles {
		t.Fatalf("Space: editing %v, field %s", p.edit.on, d.ctxField().name)
	}
	_, es := savedCtxEntries(t, u)
	if m, ok := es[1]["match"].([]any); !ok || len(m) != 0 {
		t.Fatalf("Files off: match %v", es[1]["match"])
	}
	if e := ctxEntry(u, "Conv"); e == nil || e.matches("x.jpg", false) {
		t.Fatalf("Files off: the menus still show it for files: %v", e)
	}
	if r, _ := p.cursorRow(); r.forText != "Nothing" {
		t.Fatalf("Files off: For %q", r.forText)
	}
	pf := d.ctxFieldNamed(toolFieldPatterns)
	if !p.edit.fieldOff(pf) || pf.text() != `*.jpg "a b.txt"` {
		t.Fatalf("Files off: Patterns off %v, text %q", p.edit.fieldOff(pf), pf.text())
	}
	if !pf.editor.ReadOnly {
		t.Fatal("Files off: Patterns can be typed into")
	}
	d.tabKey(false)
	if f := d.ctxField(); f.name != toolFieldFolders {
		t.Fatalf("Tab from Files: field %s, not Folders", f.name)
	}
	d.tabKey(true)
	d.key(key.NameSpace, 0)
	d.frame()
	_, es = savedCtxEntries(t, u)
	if m, _ := es[1]["match"].([]any); !slices.Equal(m, []any{"*.jpg", "a b.txt"}) {
		t.Fatalf("Files on again: match %v", es[1]["match"])
	}
	if e := ctxEntry(u, "Conv"); e == nil || !e.matches("x.jpg", false) || e.matches("x.png", false) {
		t.Fatalf("Files on again: menus %v", e)
	}

	// Off and ended: the patterns are gone.
	d.key(key.NameSpace, 0)
	d.frame()
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.ctxEdit()
	d.ctxTabTo(toolFieldFiles)
	d.key(key.NameSpace, 0)
	d.frame()
	_, es = savedCtxEntries(t, u)
	if _, ok := es[1]["match"]; ok {
		t.Fatalf("Files on after the end: match %v, want none (every file)", es[1]["match"])
	}
	if f := d.ctxFieldNamed(toolFieldPatterns); f.text() != "" {
		t.Fatalf("Patterns %q", f.text())
	}
}

// TestCtxEditPatterns: Patterns apply as typed, quoted; a bad pattern
// stays at the field; an empty field is every file.
func TestCtxEditPatterns(t *testing.T) {
	d := ctxPageDriver(t, ctxFilterFile)
	u, p := d.u, &d.u.ctxPanel
	d.ctxToTable("Plain")
	d.ctxEdit()
	d.ctxTabTo(toolFieldPatterns)
	d.setText(`*.jpg "a b.txt"`)
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if p.edit.on {
		t.Fatalf("Enter: still editing, error %q", errStr(d.ctxField().err))
	}
	_, es := savedCtxEntries(t, u)
	if m, _ := es[0]["match"].([]any); !slices.Equal(m, []any{"*.jpg", "a b.txt"}) {
		t.Fatalf("match %v", es[0]["match"])
	}
	if r, _ := p.cursorRow(); r.forText != `*.jpg "a b.txt"` {
		t.Fatalf("For %q", r.forText)
	}
	if e := ctxEntry(u, "Plain"); e == nil || !e.matches("a b.txt", false) || e.matches("x.png", false) {
		t.Fatalf("menus %v", e)
	}

	u.ctxMenuSaver.wait()
	before, err := os.ReadFile(ctxMenuPath(t))
	if err != nil {
		t.Fatal(err)
	}
	d.ctxEdit()
	d.ctxTabTo(toolFieldPatterns)
	d.setText("re:(")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if !p.edit.on {
		t.Fatal("re:(: applied, editing ended")
	}
	if f := d.ctxField(); f.name != toolFieldPatterns || errStr(f.err) == "" {
		t.Fatalf("re:(: field %s, error %q", f.name, errStr(f.err))
	}
	ctxFileUnchanged(t, u, string(before))

	d.setText("")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	_, es = savedCtxEntries(t, u)
	if _, ok := es[0]["match"]; ok || p.edit.on {
		t.Fatalf("empty: match %v, editing %v", es[0]["match"], p.edit.on)
	}
}

// TestCtxEditFolders: Space and a click switch Folders; the menus of
// folders follow.
func TestCtxEditFolders(t *testing.T) {
	d := ctxPageDriver(t, ctxFilterFile)
	u, p := d.u, &d.u.ctxPanel
	d.ctxToTable("Plain")
	d.ctxEdit()
	d.ctxTabTo(toolFieldFolders)
	d.key(key.NameSpace, 0)
	d.frame()
	_, es := savedCtxEntries(t, u)
	if es[0]["folders"] != true || !ctxEntry(u, "Plain").matches("x", true) {
		t.Fatalf("Space: folders %v", es[0]["folders"])
	}
	d.click(d.ctxCheckPoint(0))
	d.frame()
	_, es = savedCtxEntries(t, u)
	if _, ok := es[0]["folders"]; ok || ctxEntry(u, "Plain").matches("x", true) {
		t.Fatalf("click: folders %v", es[0]["folders"])
	}
	// A click on Files leaves Folders and switches Files.
	d.click(d.ctxCheckPoint(1))
	d.frame()
	if f := d.ctxField(); !p.edit.on || f.name != toolFieldFiles || f.text() != "" {
		t.Fatalf("click on Files: field %s, %q", f.name, f.text())
	}
	if r, _ := p.cursorRow(); r.forText != "Nothing" {
		t.Fatalf("click on Files: For %q", r.forText)
	}
}

// TestCtxEditCheckKeys: Enter on a switch ends editing, as does Esc;
// Ctrl+Tab goes to the next page.
func TestCtxEditCheckKeys(t *testing.T) {
	d := ctxPageDriver(t, ctxFilterFile)
	u, p := d.u, &d.u.ctxPanel
	d.ctxToTable("Plain")
	d.ctxEdit()
	d.ctxTabTo(toolFieldFolders)
	if s := p.toolEditStatus(); s != "Space switches, Enter applies, Esc cancels, Tab: next field" {
		t.Fatalf("status %q", s)
	}
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if p.edit.on {
		t.Fatal("Enter on a switch: still editing")
	}
	d.ctxEdit()
	d.ctxTabTo(toolFieldFiles)
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.edit.on || !p.focused {
		t.Fatalf("Esc on a switch: editing %v, table focused %v", p.edit.on, p.focused)
	}
	d.ctxEdit()
	d.ctxTabTo(toolFieldFolders)
	d.key(key.NameTab, key.ModShortcut)
	d.settleFocus()
	if p.edit.on || u.setPanel.pages.Value == setPageContextMenu {
		t.Fatalf("Ctrl+Tab on a switch: editing %v, page %d", p.edit.on, u.setPanel.pages.Value)
	}
}
