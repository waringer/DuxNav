package ui

import (
	"fmt"
	"strings"
	"testing"

	"gioui.org/io/key"
)

// ctxPageFile has a submenu, an entry that cannot be decoded, one with a
// bad item, a separator, a good entry and an unknown field.
const ctxPageFile = `{"version": 1, "future": {"x": 1}, "entries": [
	{"text": "Git", "folders": true, "match": [], "menu": [
		{"text": "Log", "command": "Go UP"},
		{"separator": true},
		{"text": "Status", "command": "Go UP"}]},
	{"text": "Odd", "colour": 1},
	{"text": "Half", "menu": [{"text": "A", "command": "Go UP"}, {"text": "B", "command": "Foo"}]},
	{"separator": true},
	{"text": "Conv", "match": ["*.jpg", "re:a b"], "folders": true, "command": "Go UP"}
]}`

// ctxPageDriver starts a window with contextmenu.json holding data, closes
// the message about its errors and opens the page Context menu.
func ctxPageDriver(t *testing.T, data string) *uiDriver {
	t.Helper()
	d := ctxSaveDriver(t, data)
	if d.u.dlg.IsOpen() {
		d.key(key.NameEscape, 0)
		d.settleFocus()
	}
	d.runLine("Settings PAGE=contextmenu")
	if sp := &d.u.setPanel; !sp.show || sp.pages.Value != setPageContextMenu || !d.u.ctxPanel.show || d.u.menuPage != &d.u.ctxPanel {
		t.Fatalf("Settings PAGE=contextmenu: shown %v, page %d, context menu %v", sp.show, sp.pages.Value, d.u.ctxPanel.show)
	}
	return d
}

// TestCtxForText: the column For says what an entry is for.
func TestCtxForText(t *testing.T) {
	list := func(ps ...string) *[]string { return &ps }
	for _, c := range []struct {
		match   *[]string
		folders bool
		want    string
	}{
		{nil, false, "Files"},
		{nil, true, "Files, folders"},
		{list("*.jpg", "*.webp"), false, "*.jpg *.webp"},
		{list("*.jpg", "*.webp"), true, "*.jpg *.webp, folders"},
		{list(), true, "Folders"},
		{list(), false, "Nothing"},
		{list(`re:a "b"`, "a,b", "{x}"), false, `"re:a ""b""" "a,b" {x}`},
	} {
		if got := ctxForText(ctxMenuEntry{Match: c.match, Folders: c.folders}); got != c.want {
			t.Errorf("%v %v: %q, want %q", c.match, c.folders, got, c.want)
		}
	}
}

// TestCtxPageRows: the page shows all entries at their place in the file,
// those left out in red with their items, and the unknown fields.
func TestCtxPageRows(t *testing.T) {
	d := ctxPageDriver(t, ctxPageFile)
	p := &d.u.ctxPanel
	var got []string
	for _, r := range p.rows {
		got = append(got, fmt.Sprintf("%s|%s|%s|%d|%d|%v|%v", r.label(), toolKindNames[r.kind], r.forText, r.depth, r.button, r.err != nil, r.button < 0))
	}
	want := []string{
		`unknown field "future"|Error||0|-1|true|true`,
		"Git|Submenu|Folders|0|0|false|false",
		"Log|Item||1|0|false|false",
		"|Separator||1|0|false|false",
		"Status|Item||1|0|false|false",
		"Odd|Error||0|1|true|false",
		"Half|Error|Files|0|2|true|false",
		"A|Item||1|2|false|false",
		"B|Item||1|2|true|false",
		"|Separator||0|3|false|false",
		`Conv|Item|*.jpg "re:a b", folders|0|4|false|false`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// The cells go by the columns of the page.
	if c := p.cellOf(d.u.th, 10, 2); c.Text != `*.jpg "re:a b", folders` {
		t.Errorf("For of Conv: %q", c.Text)
	}
	if c := p.cellOf(d.u.th, 10, 3); c.Text != "Go UP" {
		t.Errorf("Command of Conv: %q", c.Text)
	}
	rs := p.tableRows(d.u.th)
	if !rs.NoIcon(0) || rs.NoIcon(1) {
		t.Errorf("no icon: field %v, Git %v", rs.NoIcon(0), rs.NoIcon(1))
	}
	if h := p.doc.hint(); h != "3 entries are left out because of errors (Kind Error)." {
		t.Errorf("hint %q", h)
	}
	if n := p.doc.note(); n != "" {
		t.Errorf("note %q", n)
	}
	if path := d.u.settingsTitlePath(); path != ctxMenuPath(t) {
		t.Errorf("title %q", path)
	}
}

// TestCtxPageOpen: the page is the seventh of the panel "Settings"; Tab
// goes through the pages, the filter, the table and the search; it keeps
// its filter while another page is shown; Esc clears it, then closes.
func TestCtxPageOpen(t *testing.T) {
	d := ctxPageDriver(t, ctxPageFile)
	u, sp, p := d.u, &d.u.setPanel, &d.u.ctxPanel
	d.tabKey(false)
	if !p.filterOn {
		t.Fatal("Tab: the filter has no focus")
	}
	d.typeText("g")
	d.settleFocus()
	d.tabKey(false)
	if !p.focused {
		t.Fatal("Tab Tab: the table has no focus")
	}
	d.tabKey(false)
	if !sp.searchFocused {
		t.Fatal("Tab Tab Tab: the search has no focus")
	}
	d.tabKey(false)
	if !sp.pages.Focused() {
		t.Fatal("Tab ×4: the pages have no focus")
	}
	shown := len(p.shown)
	d.ctrlTab(true)
	if sp.pages.Value != setPageToolbars || p.show || !u.toolPanel.show || u.menuPage != &u.toolPanel {
		t.Fatalf("Ctrl+Shift+Tab: page %d, context menu %v", sp.pages.Value, p.show)
	}
	d.ctrlTab(false)
	if sp.pages.Value != setPageContextMenu || !p.show || p.filter.Text() != "g" || len(p.shown) != shown {
		t.Fatalf("Ctrl+Tab back: page %d, filter %q, %d rows (were %d)", sp.pages.Value, p.filter.Text(), len(p.shown), shown)
	}
	d.ctrlTab(false)
	if sp.pages.Value != setPageFavorites || p.show || !u.favPanel.show {
		t.Fatalf("Ctrl+Tab: page %d, context menu %v", sp.pages.Value, p.show)
	}
	d.ctrlTab(false)
	if sp.pages.Value != setPageLister || u.favPanel.show {
		t.Fatalf("Ctrl+Tab: page %d, favorites %v", sp.pages.Value, u.favPanel.show)
	}
	d.ctrlTab(true)
	d.ctrlTab(true)
	d.tabKey(false)
	d.tabKey(false)
	if !p.focused {
		t.Fatal("the table has no focus")
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.filter.Text() != "" || !sp.show {
		t.Fatalf("Esc: filter %q, settings %v", p.filter.Text(), sp.show)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if sp.show || p.show || u.menuPage != nil {
		t.Fatalf("Esc Esc: settings %v, page %v", sp.show, p.show)
	}
}

// TestCtxPageReload: the page follows a change of the file; one that
// cannot be read keeps the entries, with the reason above them.
func TestCtxPageReload(t *testing.T) {
	d := ctxPageDriver(t, ctxPageFile)
	u, p := d.u, &d.u.ctxPanel
	reloadCtxMenuFile(t, u, `{"version": 1, "entries": [{"text": "New", "command": "Go UP"}]}`)
	if len(p.rows) != 1 || p.rows[0].label() != "New" || p.doc.hint() != "" {
		t.Fatalf("changed: %d rows, hint %q", len(p.rows), p.doc.hint())
	}
	reloadCtxMenuFile(t, u, `{"version": 1, "entries": [`)
	if len(p.rows) != 1 || p.rows[0].label() != "New" || !strings.Contains(p.doc.hint(), "stay as they were") {
		t.Fatalf("unreadable: %d rows, hint %q", len(p.rows), p.doc.hint())
	}
	if err := p.doc.locked(); err == nil || err.Error() != "contextmenu.json cannot be read; editing is off." {
		t.Fatalf("locked: %v", err)
	}
}

// TestCtxPageSearch: the search of the panel counts the entries of the
// page and its link opens it filtered.
func TestCtxPageSearch(t *testing.T) {
	d := ctxPageDriver(t, ctxPageFile)
	sp, p := &d.u.setPanel, &d.u.ctxPanel
	d.search("conv")
	const k = setPageContextMenu - setPageKeyboard
	if n, l := sp.hits.links[k], sp.hits.linkLabel(k); n != 1 || l != "Show 1 context menu entry" {
		t.Fatalf("conv: %d entries, label %q", n, l)
	}
	// The window shows a toolbar above the panel, so the link is reached by
	// keys (formPoint leaves the toolbar out).
	d.key(key.NameDownArrow, 0)
	d.settleFocus()
	if !sp.linkFocused[k] {
		t.Fatal("↓: the link has no focus")
	}
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if sp.searching() || sp.pages.Value != setPageContextMenu || !p.show || p.filter.Text() != "conv" || len(p.shown) != 1 || !p.focused {
		t.Fatalf("Enter on the link: searching %v, page %d, shown %v, filter %q, %d rows, focused %v",
			sp.searching(), sp.pages.Value, p.show, p.filter.Text(), len(p.shown), p.focused)
	}
}
