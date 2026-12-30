package ui

import (
	"os"
	"slices"
	"testing"

	"gioui.org/io/key"
)

// ctxRowOf returns the row of the page Context menu labelled label.
func (d *uiDriver) ctxRowOf(label string) toolRow {
	d.t.Helper()
	p := &d.u.ctxPanel
	k := slices.IndexFunc(p.rows, func(r toolRow) bool { return r.label() == label })
	if k < 0 {
		d.t.Fatalf("no row %q", label)
	}
	return p.rows[k]
}

// ctxNew adds an entry at the cursor row with Ins and the item label of the
// menu "New".
func (d *uiDriver) ctxNew(label string) {
	d.t.Helper()
	d.key(key.NameInsert, 0)
	d.frame()
	if !d.menuHas("Item") {
		d.t.Fatalf("Ins opened no menu New (note %q)", errStr(d.u.ctxPanel.note))
	}
	d.menuPick(label)
	d.settleFocus()
}

// ctxFileNow waits for the writes and returns contextmenu.json.
func ctxFileNow(t *testing.T, u *Window) string {
	t.Helper()
	u.ctxMenuSaver.wait()
	data, err := os.ReadFile(ctxMenuPath(t))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// entryTexts returns the texts of the entries saved, "-" for a separator.
func entryTexts(es []map[string]any) []string {
	var ts []string
	for _, e := range es {
		if e["separator"] == true {
			ts = append(ts, "-")
			continue
		}
		s, _ := e["text"].(string)
		ts = append(ts, s)
	}
	return ts
}

// TestCtxNewPlace: a new entry goes into a submenu as its first item, else
// after the cursor row at its level; at the start without a cursor or on
// an unknown field.
func TestCtxNewPlace(t *testing.T) {
	d := ctxPageDriver(t, ctxPageFile)
	doc := d.u.ctxPanel.doc
	for _, c := range []struct {
		label  string // "" no cursor
		button int
		item   []int
	}{
		{"", 0, nil},
		{`unknown field "future"`, 0, nil},
		{"Git", 0, []int{0}},
		{"Log", 0, []int{1}},
		{"Odd", 2, nil},
		{"A", 2, []int{1}},
		{"Conv", 5, nil},
	} {
		var cur toolRow
		if c.label != "" {
			cur = d.ctxRowOf(c.label)
		}
		for _, kind := range doc.newKinds() {
			at, err := doc.newPlace(cur, c.label != "", kind)
			if err != nil || at.bar != 0 || at.button != c.button || !slices.Equal(at.item, c.item) {
				t.Errorf("%q, kind %d: %d %v, %v; want %d %v", c.label, kind, at.button, at.item, err, c.button, c.item)
			}
		}
	}
	// The separator at the top.
	k := slices.IndexFunc(d.u.ctxPanel.rows, func(r toolRow) bool { return r.kind == toolKindSeparator && r.depth == 0 })
	if at, err := doc.newPlace(d.u.ctxPanel.rows[k], true, toolNewItem); err != nil || at.button != 4 || at.item != nil {
		t.Errorf("separator: %d %v, %v", at.button, at.item, err)
	}
	if ks := doc.newKinds(); !slices.Equal(ks, []int{toolNewItem, toolNewSubmenu, toolNewSeparator}) {
		t.Errorf("kinds %v", ks)
	}
}

// TestCtxNewItem: Ins offers Item, Submenu and Separator; a new item is a
// draft below the cursor row, edited at once; the menus and the file get
// it only once it is good. Esc drops a draft.
func TestCtxNewItem(t *testing.T) {
	d := ctxPageDriver(t, ctxFilterFile)
	u, p := d.u, &d.u.ctxPanel
	d.ctxToTable("Conv")
	d.key(key.NameInsert, 0)
	d.frame()
	var labels []string
	for _, it := range u.menu.Menu(0).Items {
		labels = append(labels, it.Label)
	}
	if !slices.Equal(labels, []string{"Item", "Submenu", "Separator"}) {
		t.Fatalf("menu New: %v", labels)
	}
	d.menuPick("Item")
	d.settleFocus()
	before := ctxFileNow(t, u)
	if !p.edit.on || p.doc.draft() == nil || p.edit.row.button != 2 {
		t.Fatalf("Item: editing %v, draft %v, at %d", p.edit.on, p.doc.draft(), p.edit.row.button)
	}
	if ctxEntry(u, "") != nil || len(u.ctxMenu) != 3 {
		t.Fatalf("the draft is in the menus: %d entries", len(u.ctxMenu))
	}
	d.setText("New")
	d.ctxTabTo(toolFieldCommand)
	d.setText("Go UP")
	d.key(key.NameReturn, key.ModShortcut)
	d.settleFocus()
	if p.edit.on || p.doc.draft() != nil {
		t.Fatalf("Ctrl+Enter: editing %v, error %q", p.edit.on, errStr(d.ctxField().err))
	}
	_, es := savedCtxEntries(t, u)
	if ts := entryTexts(es); !slices.Equal(ts, []string{"Plain", "Conv", "New", "Git"}) {
		t.Fatalf("saved %v", ts)
	}
	if _, ok := es[2]["match"]; ok || es[2]["command"] != "Go UP" {
		t.Fatalf("saved %v", es[2])
	}
	if e := ctxEntry(u, "New"); e == nil || !e.matches("x.txt", false) || e.index != 2 {
		t.Fatalf("menus: %v", e)
	}
	if before == ctxFileNow(t, u) {
		t.Fatal("file not written")
	}

	// Esc drops a draft.
	before = ctxFileNow(t, u)
	n := len(p.rows)
	d.ctxNew("Item")
	if !p.edit.on || len(p.rows) != n+1 {
		t.Fatalf("second draft: editing %v, %d rows", p.edit.on, len(p.rows))
	}
	d.setText("Gone")
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.edit.on || p.doc.draft() != nil || len(p.rows) != n {
		t.Fatalf("Esc: editing %v, %d rows", p.edit.on, len(p.rows))
	}
	if r, _ := p.cursorRow(); r.label() != "New" {
		t.Errorf("cursor on %q", r.label())
	}
	ctxFileUnchanged(t, u, before)
}

// TestCtxNewFirst: without contextmenu.json, Ins adds the first entry and
// writes the file.
func TestCtxNewFirst(t *testing.T) {
	d := ctxPageDriver(t, "")
	u, p := d.u, &d.u.ctxPanel
	if _, err := os.Stat(ctxMenuPath(t)); err == nil || len(p.rows) != 0 {
		t.Fatalf("file there (%v) or %d rows", err, len(p.rows))
	}
	d.tabKey(false)
	d.tabKey(false)
	if !p.focused {
		t.Fatal("the empty table has no focus")
	}
	d.ctxNew("Item")
	if !p.edit.on {
		t.Fatalf("Item: not editing, note %q", errStr(p.note))
	}
	d.setText("First")
	d.ctxTabTo(toolFieldCommand)
	d.setText("Go UP")
	d.key(key.NameReturn, key.ModShortcut)
	d.settleFocus()
	if _, es := savedCtxEntries(t, u); !slices.Equal(entryTexts(es), []string{"First"}) || ctxEntry(u, "First") == nil {
		t.Fatalf("saved %v", entryTexts(es))
	}
}

// TestCtxNewSubmenu:a new submenu comes with its first item, which needs
// a text; a separator is added at once.
func TestCtxNewSubmenu(t *testing.T) {
	d := ctxPageDriver(t, ctxFilterFile)
	u, p := d.u, &d.u.ctxPanel
	d.ctxToTable("Conv")
	d.ctxNew("Submenu")
	var names []string
	for _, f := range p.edit.fields {
		names = append(names, f.name)
	}
	if !slices.Equal(names, []string{"Text", "Icon", "Item text", "Item command", "Files", "Patterns", "Folders"}) {
		t.Fatalf("fields %v", names)
	}
	d.setText("Tools")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if f := d.ctxField(); !p.edit.on || f.name != toolFieldItemText || errStr(f.err) == "" {
		t.Fatalf("Enter without an item text: editing %v, field %s, error %q", p.edit.on, f.name, errStr(f.err))
	}
	d.setText("Run")
	d.ctxTabTo(toolFieldItemCommand)
	d.setText("Go UP")
	d.key(key.NameReturn, key.ModShortcut)
	d.settleFocus()
	if p.edit.on {
		t.Fatalf("Ctrl+Enter: still editing, error %q", errStr(d.ctxField().err))
	}
	_, es := savedCtxEntries(t, u)
	if ts := entryTexts(es); !slices.Equal(ts, []string{"Plain", "Conv", "Tools", "Git"}) {
		t.Fatalf("saved %v", ts)
	}
	if m := es[2]["menu"].([]any)[0].(map[string]any); m["text"] != "Run" || m["command"] != "Go UP" {
		t.Fatalf("item %v", m)
	}

	d.ctxToTable("Conv")
	d.ctxNew("Separator")
	if p.edit.on || p.doc.draft() != nil {
		t.Fatalf("Separator: editing %v", p.edit.on)
	}
	_, es = savedCtxEntries(t, u)
	if ts := entryTexts(es); !slices.Equal(ts, []string{"Plain", "Conv", "-", "Tools", "Git"}) {
		t.Fatalf("separator: saved %v", ts)
	}
}

// TestCtxRemove: Del removes an entry, a submenu with items after asking;
// the last item of a submenu and an unknown field cannot go.
func TestCtxRemove(t *testing.T) {
	d := ctxPageDriver(t, ctxPageFile)
	u, p := d.u, &d.u.ctxPanel
	d.ctxToTable("Conv")
	d.key(key.NameDeleteForward, 0)
	d.frame()
	_, es := savedCtxEntries(t, u)
	if ts := entryTexts(es); u.dlg.IsOpen() || !slices.Equal(ts, []string{"Git", "Odd", "Half", "-"}) || ctxEntry(u, "Conv") != nil {
		t.Fatalf("Conv: dialog %v, saved %v", u.dlg.IsOpen(), ts)
	}

	d.ctxToTable("Git")
	d.key(key.NameDeleteForward, 0)
	d.dialogIs("Context menu")
	if want := `Remove menu "Git" and its 3 items?`; u.dlg.Text != want {
		t.Errorf("text %q", u.dlg.Text)
	}
	d.key(key.NameLeftArrow, 0) // from Cancel to Remove
	d.key(key.NameReturn, 0)
	d.settleFocus()
	_, es = savedCtxEntries(t, u)
	if ts := entryTexts(es); !slices.Equal(ts, []string{"Odd", "Half", "-"}) || ctxEntry(u, "Git") != nil {
		t.Fatalf("Git: saved %v", ts)
	}

	// An entry that cannot be read goes too.
	d.ctxToTable("Odd")
	d.key(key.NameDeleteForward, 0)
	d.frame()
	if _, es = savedCtxEntries(t, u); !slices.Equal(entryTexts(es), []string{"Half", "-"}) {
		t.Fatalf("Odd: saved %v", entryTexts(es))
	}

	before := ctxFileNow(t, u)
	d.ctxToTable(`unknown field "future"`)
	p.note = nil
	d.key(key.NameDeleteForward, 0)
	d.frame()
	if errStr(p.note) != "Fix it in contextmenu.json." {
		t.Errorf("unknown field: note %q", errStr(p.note))
	}
	ctxFileUnchanged(t, u, before)

	d2 := ctxPageDriver(t, ctxFilterFile)
	p2 := &d2.u.ctxPanel
	d2.ctxToTable("Log")
	before = ctxFileNow(t, d2.u)
	d2.key(key.NameDeleteForward, 0)
	d2.frame()
	if errStr(p2.note) != errToolLastItem.Error() {
		t.Errorf("last item: note %q", errStr(p2.note))
	}
	ctxFileUnchanged(t, d2.u, before)
}

// TestCtxMove: Alt+↑ ↓ swap entries at the top and items in their menu;
// at an edge the status row says why. The keys of the sequences follow
// the places.
func TestCtxMove(t *testing.T) {
	d := ctxPageDriver(t, ctxFilterFile)
	u, p := d.u, &d.u.ctxPanel
	d.ctxToTable("Plain")
	before := ctxFileNow(t, u)
	d.key(key.NameUpArrow, key.ModAlt)
	d.frame()
	if errStr(p.note) != errToolTop.Error() {
		t.Errorf("Plain up: note %q", errStr(p.note))
	}
	ctxFileUnchanged(t, u, before)
	d.key(key.NameDownArrow, key.ModAlt)
	d.frame()
	_, es := savedCtxEntries(t, u)
	if ts := entryTexts(es); !slices.Equal(ts, []string{"Conv", "Plain", "Git"}) {
		t.Fatalf("Plain down: saved %v", ts)
	}
	if r, _ := p.cursorRow(); r.label() != "Plain" {
		t.Errorf("cursor on %q", r.label())
	}
	if e := ctxEntry(u, "Plain"); e == nil || e.index != 1 || ctxEntry(u, "Conv").index != 0 {
		t.Fatalf("keys: Plain %v", e)
	}
	d.ctxToTable("Git")
	d.key(key.NameDownArrow, key.ModAlt)
	d.frame()
	if errStr(p.note) != errToolBottom.Error() {
		t.Errorf("Git down: note %q", errStr(p.note))
	}

	// Items stay in their menu.
	d2 := ctxPageDriver(t, ctxPageFile)
	p2 := &d2.u.ctxPanel
	d2.ctxToTable("Log")
	d2.key(key.NameDownArrow, key.ModAlt)
	d2.frame()
	_, es = savedCtxEntries(t, d2.u)
	if ts := entryTexts(toMaps(es[0]["menu"])); !slices.Equal(ts, []string{"-", "Log", "Status"}) {
		t.Fatalf("Log down: menu %v", ts)
	}
	d2.ctxToTable("Status")
	d2.key(key.NameDownArrow, key.ModAlt)
	d2.frame()
	if errStr(p2.note) != errToolBottom.Error() {
		t.Errorf("Status down: note %q", errStr(p2.note))
	}
}

// toMaps returns the objects of list v, a JSON array.
func toMaps(v any) []map[string]any {
	var ms []map[string]any
	for _, e := range v.([]any) {
		ms = append(ms, e.(map[string]any))
	}
	return ms
}
