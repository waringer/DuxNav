package ui

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// ctxToTable gives the table of the page Context menu the focus from the
// list of pages and puts the cursor on the row labelled label.
func (d *uiDriver) ctxToTable(label string) {
	d.t.Helper()
	p := &d.u.ctxPanel
	if !p.focused {
		d.tabKey(false)
		d.tabKey(false)
	}
	if !p.focused {
		d.t.Fatal("the table has no focus")
	}
	k := slices.IndexFunc(p.shown, func(i int) bool { return p.rows[i].label() == label })
	if k < 0 {
		d.t.Fatalf("no row %q", label)
	}
	p.setCursor(k)
	d.frame()
}

// ctxEdit edits the cursor row with F2 and waits for its first field.
func (d *uiDriver) ctxEdit() {
	d.t.Helper()
	d.key(key.NameF2, 0)
	d.settleFocus()
	if ed := &d.u.ctxPanel.edit; !ed.on || !ed.active {
		d.t.Fatalf("F2: editing %v, field focused %v (note %q)", ed.on, ed.active, errStr(d.u.ctxPanel.note))
	}
}

// ctxField returns the field of the page Context menu with the focus.
func (d *uiDriver) ctxField() *toolField {
	ed := &d.u.ctxPanel.edit
	return ed.fields[ed.cur]
}

// ctxTabTo goes on with Tab to field name.
func (d *uiDriver) ctxTabTo(name string) {
	d.t.Helper()
	for range 8 {
		if d.ctxField().name == name {
			return
		}
		d.tabKey(false)
	}
	d.t.Fatalf("no field %s", name)
}

// savedCtxEntries waits for the writes of contextmenu.json and returns
// its fields and entries.
func savedCtxEntries(t *testing.T, u *Window) (map[string]json.RawMessage, []map[string]any) {
	t.Helper()
	u.ctxMenuSaver.wait()
	data, err := os.ReadFile(ctxMenuPath(t))
	if err != nil {
		t.Fatal(err)
	}
	var f map[string]json.RawMessage
	var es []map[string]any
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatalf("%v: %s", err, data)
	}
	if err := json.Unmarshal(f["entries"], &es); err != nil {
		t.Fatalf("%v: %s", err, data)
	}
	return f, es
}

// ctxFileUnchanged fails unless contextmenu.json still holds data.
func ctxFileUnchanged(t *testing.T, u *Window, data string) {
	t.Helper()
	u.ctxMenuSaver.wait()
	got, err := os.ReadFile(ctxMenuPath(t))
	if err != nil || !bytes.Equal(got, []byte(data)) {
		t.Fatalf("file %q: %v", got, err)
	}
}

// TestCtxEditFields: F2 edits the fields of an entry; Enter applies them,
// the menus follow and contextmenu.json is written with the other
// entries and the unknown field as they were.
func TestCtxEditFields(t *testing.T) {
	d := ctxPageDriver(t, ctxPageFile)
	u, p := d.u, &d.u.ctxPanel
	d.ctxToTable("Conv")
	d.ctxEdit()
	if names := func() (ns []string) {
		for _, f := range p.edit.fields {
			ns = append(ns, f.name)
		}
		return
	}(); !slices.Equal(names, []string{"Text", "Icon", "Tip", "Command", "Files", "Patterns", "Folders"}) {
		t.Fatalf("fields %v", names)
	}
	d.setText("Convert")
	d.ctxTabTo(toolFieldIcon)
	d.setText("tabler:photo")
	d.ctxTabTo(toolFieldTip)
	d.setText("To PNG")
	d.ctxTabTo(toolFieldCommand)
	d.setText("Go BACK")
	d.key(key.NameReturn, key.ModShortcut)
	d.settleFocus()
	if p.edit.on || !p.focused {
		t.Fatalf("Ctrl+Enter: editing %v, table focused %v", p.edit.on, p.focused)
	}
	if r, ok := p.cursorRow(); !ok || r.label() != "Convert" || r.forText != `*.jpg "re:a b", folders` {
		t.Fatalf("cursor row %q, for %q", r.label(), r.forText)
	}
	i := slices.IndexFunc(u.ctxMenu, func(e ctxMenuEntry) bool { return e.Text == "Convert" })
	if i < 0 || u.ctxMenu[i].Icon != "tabler:photo" || u.ctxMenu[i].Tip != "To PNG" || !slices.Equal(u.ctxMenu[i].Command, cmdLines{"Go BACK"}) || len(u.ctxMenu[i].pats) != 2 {
		t.Fatalf("menus: %q", ownTexts(u))
	}
	f, es := savedCtxEntries(t, u)
	if len(es) != 5 || f["$schema"] == nil || compactJSON(t, f["future"]) != `{"x":1}` {
		t.Fatalf("saved %d entries, $schema %s, future %s", len(es), f["$schema"], f["future"])
	}
	if c := es[4]; c["text"] != "Convert" || c["icon"] != "tabler:photo" || c["tip"] != "To PNG" || c["command"] != "Go BACK" || c["folders"] != true {
		t.Fatalf("saved Conv %v", c)
	}
	if es[1]["colour"] != float64(1) || es[0]["text"] != "Git" {
		t.Fatalf("saved others %v %v", es[0], es[1])
	}
}

// TestCtxEditItem: the items of a submenu are edited the same way; a
// submenu has Text and Icon, a separator no fields.
func TestCtxEditItem(t *testing.T) {
	d := ctxPageDriver(t, ctxPageFile)
	u, p := d.u, &d.u.ctxPanel
	d.ctxToTable("Log")
	d.ctxEdit()
	d.setText("History")
	d.ctxTabTo(toolFieldCommand)
	d.setText("Go BACK")
	d.key(key.NameReturn, key.ModShortcut)
	d.settleFocus()
	if p.edit.on {
		t.Fatal("Ctrl+Enter: still editing")
	}
	_, es := savedCtxEntries(t, u)
	if m := es[0]["menu"].([]any)[0].(map[string]any); m["text"] != "History" || m["command"] != "Go BACK" {
		t.Fatalf("saved item %v", m)
	}

	d.ctxToTable("Git")
	d.ctxEdit()
	if n := len(p.edit.fields); n != 5 || p.edit.fields[1].name != toolFieldIcon || p.edit.fields[2].name != toolFieldFiles {
		t.Fatalf("submenu: %d fields", n)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	k := slices.IndexFunc(p.shown, func(i int) bool { return p.rows[i].kind == toolKindSeparator && p.rows[i].depth == 1 })
	p.setCursor(k)
	d.frame()
	d.key(key.NameF2, 0)
	d.settleFocus()
	if p.edit.on || errStr(p.note) != "A separator has no fields." {
		t.Fatalf("separator: editing %v, note %q", p.edit.on, errStr(p.note))
	}
}

// TestCtxEditKeepsGood: a text that would make a good entry bad stays in
// its field with the reason; a bad entry is fixed field by field and used
// once it is good.
func TestCtxEditKeepsGood(t *testing.T) {
	d := ctxPageDriver(t, ctxPageFile)
	u, p := d.u, &d.u.ctxPanel
	for _, c := range []struct{ field, text string }{{toolFieldText, ""}, {toolFieldCommand, "Foo"}} {
		d.ctxToTable("Conv")
		d.ctxEdit()
		d.ctxTabTo(c.field)
		d.setText(c.text)
		d.key(key.NameReturn, key.ModShortcut)
		d.settleFocus()
		if !p.edit.on {
			t.Fatalf("%s %q: applied", c.field, c.text)
		}
		if f := d.ctxField(); f.name != c.field || errStr(f.err) == "" {
			t.Fatalf("%s %q: editing %v, field %s, reason %q", c.field, c.text, p.edit.on, f.name, errStr(f.err))
		}
		d.key(key.NameEscape, 0)
		d.settleFocus()
	}
	ctxFileUnchanged(t, u, ctxPageFile)

	d.ctxToTable("B")
	d.ctxEdit()
	d.ctxTabTo(toolFieldCommand)
	d.setText("Go UP")
	d.key(key.NameReturn, key.ModShortcut)
	d.settleFocus()
	if p.edit.on {
		t.Fatalf("B fixed: still editing (%q)", errStr(d.ctxField().err))
	}
	for _, r := range p.rows {
		if (r.label() == "Half" || r.label() == "B") && (r.err != nil || r.kind == toolKindError) {
			t.Fatalf("%s still bad: %v", r.label(), r.err)
		}
	}
	if !strings.Contains(ownTexts(u), "Half") {
		t.Fatalf("menus %q", ownTexts(u))
	}
	if h := p.doc.hint(); h != "2 entries are left out because of errors (Kind Error)." {
		t.Fatalf("hint %q", h)
	}
}

// TestCtxRowMenu: the menu of a row has New, Edit, Move, Remove and
// Commands, as they can be used; Ctrl+L opens the command list.
func TestCtxRowMenu(t *testing.T) {
	d := ctxPageDriver(t, ctxPageFile)
	u, p := d.u, &d.u.ctxPanel
	d.ctxToTable("Git")
	d.key("L", key.ModShortcut)
	d.settleFocus()
	if !u.toolCmds.show || errStr(p.note) != "" {
		t.Fatalf("Ctrl+L: commands %v, note %q", u.toolCmds.show, errStr(p.note))
	}
	d.key("L", key.ModShortcut)
	d.settleFocus()
	if u.toolCmds.show {
		t.Fatal("Ctrl+L again: the commands stay")
	}
	d.ctxToTable("Git")
	d.key(key.NameF10, key.ModShift)
	d.frame()
	if !u.menu.IsOpen() {
		t.Fatal("Shift+F10: no menu")
	}
	off := map[string]bool{}
	for _, it := range u.menu.Menu(0).Items {
		if it.Label != "" {
			off[it.Label] = it.Disabled
		}
	}
	// Git is the first entry: it cannot go up.
	want := map[string]bool{"New": false, "Edit": false, "Move up": true, "Move down": false, "Remove": false, "Commands": false}
	for l, dis := range want {
		if v, ok := off[l]; !ok || v != dis {
			t.Errorf("%s: disabled %v (in the menu %v), want %v", l, v, ok, dis)
		}
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	ctxFileUnchanged(t, u, ctxPageFile)
}

// TestCtxEditReloadWaits: a contextmenu.json changed outside while an
// entry is edited waits until the editing ends; a field applied meanwhile
// wins, with a message.
func TestCtxEditReloadWaits(t *testing.T) {
	d := ctxPageDriver(t, ctxPageFile)
	u, p := d.u, &d.u.ctxPanel
	const outside = `{"version": 1, "entries": [{"text": "Outside", "command": "Go UP"}]}`
	d.ctxToTable("Conv")
	d.ctxEdit()
	reloadCtxMenuFile(t, u, outside)
	if u.ctxMenuPending == nil || len(p.rows) != 11 || strings.Contains(ownTexts(u), "Outside") {
		t.Fatalf("while editing: pending %v, %d rows, menus %q", u.ctxMenuPending != nil, len(p.rows), ownTexts(u))
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if u.ctxMenuPending != nil || len(p.rows) != 1 || ownTexts(u) != "Outside" {
		t.Fatalf("after Esc: pending %v, %d rows, menus %q", u.ctxMenuPending != nil, len(p.rows), ownTexts(u))
	}

	d.ctxToTable("Outside")
	d.ctxEdit()
	reloadCtxMenuFile(t, u, ctxPageFile)
	d.setText("Mine")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if !u.dlg.IsOpen() || u.dlg.Title != "Context menu" || !strings.Contains(u.dlg.Text, "replaces it") {
		t.Fatalf("dialog open %v: %q %q", u.dlg.IsOpen(), u.dlg.Title, u.dlg.Text)
	}
	if _, es := savedCtxEntries(t, u); len(es) != 1 || es[0]["text"] != "Mine" || ownTexts(u) != "Mine" {
		t.Fatalf("saved %v, menus %q", es, ownTexts(u))
	}
}

// TestCtxEditUnreadable: while contextmenu.json cannot be read nothing is
// edited.
func TestCtxEditUnreadable(t *testing.T) {
	d := ctxPageDriver(t, ctxPageFile)
	u, p := d.u, &d.u.ctxPanel
	reloadCtxMenuFile(t, u, `{"version": 1, "entries": [`)
	if u.dlg.IsOpen() {
		d.key(key.NameEscape, 0)
		d.settleFocus()
	}
	d.ctxToTable("Conv")
	d.key(key.NameF2, 0)
	d.settleFocus()
	if p.edit.on || errStr(p.note) != "contextmenu.json cannot be read; editing is off." {
		t.Fatalf("F2: editing %v, note %q", p.edit.on, errStr(p.note))
	}
}

// TestCtxEditIcon: Ctrl+Space in field Icon opens the icon panel; a
// choice goes into the field, the entry and the file.
func TestCtxEditIcon(t *testing.T) {
	d := ctxPageDriver(t, ctxPageFile)
	u, ip := d.u, &d.u.iconPanel
	d.ctxToTable("Conv")
	d.ctxEdit()
	d.ctxTabTo(toolFieldIcon)
	f := d.ctxField()
	d.key(key.NameSpace, key.ModShortcut)
	d.settleFocus()
	if name, ok := u.iconTargetName(); !ip.show || !ip.grid.Focused() || !ok || name != "Conv" {
		t.Fatalf("Ctrl+Space: show %v, grid focused %v, target %q %v", ip.show, ip.grid.Focused(), name, ok)
	}
	d.key(key.NameRightArrow, 0)
	c := ip.grid.Cursor
	d.key(key.NameReturn, 0)
	d.frame()
	want := "tabler:" + uiicons.FavoriteIcons[c]
	if f.editor.Text() != want || errStr(f.err) != "" {
		t.Fatalf("field %q (%s), want %q", f.editor.Text(), errStr(f.err), want)
	}
	if _, es := savedCtxEntries(t, u); es[4]["icon"] != want {
		t.Fatalf("saved %v", es[4])
	}
}
