package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/config"
)

// panelToolbars has every kind of row and entries left out: an unknown
// field, a button whose submenu item fails, one that cannot be decoded and
// a toolbar that cannot be decoded.
const panelToolbars = `{"version": 2, "extra": 1, "toolbars": [
	{"name": "Main", "buttons": [
		{"text": "Copy", "icon": "tabler:copy", "tip": "Copy it", "command": "Copy"},
		{"separator": true},
		{"text": "Go", "menu": [
			{"text": "Here", "command": "Go UP"},
			{"separator": true},
			{"text": "More", "menu": [{"text": "Deep", "command": "Go BACK"}]}
		]},
		{"text": "Split", "command": ["Go UP", "Go BACK"], "menu": [{"text": "Var", "command": "Go UP"}]},
		{"text": "Bad", "menu": [
			{"text": "A", "command": "Go UP"},
			{"text": "B", "menu": [{"text": "C", "command": "Foo"}]}
		]},
		{"text": "Odd", "colour": 1}
	]},
	{"name": 3}
]}`

// rowSig is a row as "depth kind label".
func rowSig(r toolRow) string {
	return fmt.Sprintf("%d %s %s", r.depth, toolKindNames[r.kind], r.label())
}

// shownSigs returns the rows the panel shows.
func shownSigs(u *Window) []string {
	p := &u.toolPanel
	out := make([]string, len(p.shown))
	for i, k := range p.shown {
		out[i] = rowSig(p.rows[k])
	}
	return out
}

// TestToolRows: the rows are the toolbars with their buttons, menu items
// and submenus, indented by depth, in the order of the file; entries left
// out are rows of kind Error with their reason, and the item a button's
// error is about is marked.
func TestToolRows(t *testing.T) {
	useToolbarsFile(t, panelToolbars)
	_, st, _ := loadToolbars()
	rows := toolRows(&st, defaultToolbars())
	var got []string
	for _, r := range rows {
		got = append(got, rowSig(r))
	}
	want := []string{
		`0 Error unknown field "extra"`,
		"0 Toolbar Main",
		"1 Button Copy",
		"1 Separator ",
		"1 Menu button Go",
		"2 Item Here",
		"2 Separator ",
		"2 Submenu More",
		"3 Item Deep",
		"1 Split button Split",
		"2 Item Var",
		"1 Error Bad",
		"2 Item A",
		"2 Submenu B",
		"3 Item C",
		"1 Error Odd",
		"0 Error Toolbar 2",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("rows\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for i, r := range rows {
		bad := r.kind == toolKindError || r.label() == "C"
		if (r.err != nil) != bad {
			t.Errorf("row %q: error %v", got[i], r.err)
		}
		if r.depth > 0 && rows[r.parent].depth != r.depth-1 {
			t.Errorf("row %q: parent %q", got[i], got[r.parent])
		}
	}
	if c := rows[14]; !strings.Contains(c.err.Error(), `unknown command "Foo"`) {
		t.Errorf("C: %v", c.err)
	}
	if odd := rows[15]; odd.raw == nil || !strings.Contains(odd.err.Error(), "colour") {
		t.Errorf("Odd: raw %s, %v", odd.raw, odd.err)
	}
	if n := st.errCount(); n != 4 {
		t.Errorf("%d errors", n)
	}

	// No file: the default toolbars.
	useToolbarsFile(t, "")
	_, st, _ = loadToolbars()
	rows = toolRows(&st, defaultToolbars())
	if len(rows) != defaultRows() || rowSig(rows[0]) != "0 Toolbar Files" || rowSig(rows[1]) != "1 Split button Copy" {
		t.Errorf("default rows %v", rows)
	}
	// A file that cannot be read: the default toolbars too.
	useToolbarsFile(t, `{"version": 1,`)
	_, st, _ = loadToolbars()
	if rows := toolRows(&st, defaultToolbars()); st.readErr == nil || len(rows) != defaultRows() {
		t.Errorf("unreadable: %v, %d rows", st.readErr, len(rows))
	}
}

// defaultRows returns the number of rows of the default toolbars: the
// toolbars, their buttons and the menu items.
func defaultRows() int {
	var count func(bs []toolButton) int
	count = func(bs []toolButton) int {
		n := len(bs)
		for _, b := range bs {
			n += count(b.Menu)
		}
		return n
	}
	n := 0
	for _, tb := range defaultToolbars() {
		n += 1 + count(tb.Buttons)
	}
	return n
}

// toolPanelDriver starts a window with toolbars.json holding data and
// closes the message about its errors.
func toolPanelDriver(t *testing.T, data string) *uiDriver {
	t.Helper()
	d := toolbarDriver(t, data)
	// Before the temporary directory goes: a write may be under way.
	t.Cleanup(d.u.toolbarsSaver.wait)
	if d.u.dlg.IsOpen() {
		d.key(key.NameEscape, 0)
		d.settleFocus()
	}
	if d.u.dlg.IsOpen() || !d.tv().listFocused {
		t.Fatalf("dialog %q open %v, list focused %v", d.u.dlg.Title, d.u.dlg.IsOpen(), d.tv().listFocused)
	}
	return d
}

// openToolPanel opens the panel with Ctrl+Shift+B and waits for its focus.
func (d *uiDriver) openToolPanel() {
	d.t.Helper()
	d.key("B", key.ModShortcut|key.ModShift)
	d.settleFocus()
	if !d.u.toolPanel.show || !d.u.toolPanel.focused {
		d.t.Fatalf("Ctrl+Shift+B: shown %v, focused %v", d.u.toolPanel.show, d.u.toolPanel.focused)
	}
}

// TestToolPanelOpen: Ctrl+Shift+B and Toolbars open the panel "Settings"
// on the page Toolbars in place of the panes; Esc, × and Toolbars CLOSE
// close it, the lister gets the focus. Ctrl+K and Ctrl+Shift+B switch pages.
func TestToolPanelOpen(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	// The panel uses what was read at the start, not the disk.
	config.SetDir(filepath.Join(t.TempDir(), "elsewhere"))
	d.openToolPanel()
	if len(u.toolPanel.rows) != 17 {
		t.Errorf("%d rows", len(u.toolPanel.rows))
	}
	// The hidden listers take nothing; the toolbar and the panel take a
	// file for a button.
	if z := u.drop.zones.Load(); z != nil && slices.ContainsFunc(z.zones, func(z dropZone) bool { return z.accept == nil }) {
		t.Errorf("drop zones of folders: %+v", z.zones)
	}
	d.key(key.NameF8, 0) // Set TREE=toggle in the list
	d.frame()
	if u.tree.show {
		t.Fatal("F8 reached the hidden lister")
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if u.toolPanel.show || !d.tv().listFocused {
		t.Fatalf("Esc: shown %v, list focused %v", u.toolPanel.show, d.tv().listFocused)
	}

	d.runBar("Toolbars")
	if !u.toolPanel.show || !u.toolPanel.focused {
		t.Fatalf("Toolbars: shown %v, focused %v", u.toolPanel.show, u.toolPanel.focused)
	}

	// Ctrl+K: the key page replaces it, Ctrl+Shift+B there comes back.
	d.key("K", key.ModShortcut)
	d.settleFocus()
	if u.toolPanel.show || !u.keyPanel.show || !u.keyPanel.focused {
		t.Fatalf("Ctrl+K: tools %v, keys %v, focused %v", u.toolPanel.show, u.keyPanel.show, u.keyPanel.focused)
	}
	d.openToolPanel()
	if u.keyPanel.show {
		t.Fatal("Ctrl+Shift+B: the key panel stays")
	}

	// × at the right of the title row.
	pad, rowH := float32(u.th.Pad), float32(u.th.BarHeight)
	o := u.setPanel.origin // below the toolbar
	d.click(f32.Pt(1000-pad-rowH/2, float32(o.Y)+pad+rowH/2))
	d.settleFocus()
	if u.toolPanel.show || !d.tv().listFocused {
		t.Fatalf("×: shown %v, list focused %v", u.toolPanel.show, d.tv().listFocused)
	}

	d.openToolPanel()
	if err := u.runCommandOn(d.gtx(), cmdTarget{p: u.pane(u.ws.Active)}, "Toolbars CLOSE", nil); err != nil {
		t.Fatal(err)
	}
	d.settleFocus()
	if u.toolPanel.show || !d.tv().listFocused {
		t.Fatalf("Toolbars CLOSE: shown %v, list focused %v", u.toolPanel.show, d.tv().listFocused)
	}
}

// TestToolPanelFilter: typing filters by name and command; the hits keep
// their parents. Esc clears the filter, then closes the panel.
func TestToolPanelTypeKeys(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	d.openToolPanel()
	// One key per frame, as typed: the second key comes while the focus
	// moves from the table to the filter and must go after the first.
	for i, c := range []string{"d", "e", "e", "p"} {
		d.typeText(c)
		if got, want := d.u.toolPanel.filter.Text(), "deep"[:i+1]; got != want {
			t.Fatalf("after %q: filter %q, want %q", c, got, want)
		}
	}
}

func TestToolPanelFilter(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	d.openToolPanel()
	d.typeText("deep")
	want := []string{"0 Toolbar Main", "1 Menu button Go", "2 Submenu More", "3 Item Deep"}
	if got := shownSigs(u); !slices.Equal(got, want) {
		t.Fatalf("filter deep: %q", got)
	}
	// By command, also a later line: Go BACK is in Deep and Split.
	d.key(key.NameEscape, 0)
	d.settleFocus()
	d.typeText("go back")
	want = []string{"0 Toolbar Main", "1 Menu button Go", "2 Submenu More", "3 Item Deep", "1 Split button Split"}
	if got := shownSigs(u); !slices.Equal(got, want) {
		t.Fatalf("filter go back: %q", got)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if !u.toolPanel.show || u.toolPanel.filter.Text() != "" || len(u.toolPanel.shown) != len(u.toolPanel.rows) {
		t.Fatalf("Esc: shown %v, filter %q, %d rows", u.toolPanel.show, u.toolPanel.filter.Text(), len(u.toolPanel.shown))
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if u.toolPanel.show || !d.tv().listFocused {
		t.Fatalf("second Esc: shown %v, list focused %v", u.toolPanel.show, d.tv().listFocused)
	}
}

// TestToolPanelDetails: the details show all command lines, the icon and
// why an entry is left out; the hint counts the entries left out.
// TestToolPanelIndent: a toolbar keeps no icon slot, so its name stands
// left of its buttons' icons; each level moves the text by one slot. Every
// row keeps a slot for the expander first (F9g).
func TestToolPanelIndent(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	rows := p.tableRows(u.th)
	slot := int(u.th.Pad + u.th.IconSize)
	sigs := shownSigs(u)
	for sig, want := range map[string]int{
		"0 Toolbar Main":    slot,     // the expander slot
		"1 Button Copy":     3 * slot, // expander, indent and icon slot
		"2 Item Here":       4 * slot,
		"3 Item Deep":       5 * slot,
		"0 Error Toolbar 2": slot,
	} {
		if x := rows.TextX(gtx, u.th, slices.Index(sigs, sig)); x != want {
			t.Errorf("%s: text at %d, want %d", sig, x, want)
		}
	}
}

func TestToolPanelDetails(t *testing.T) {
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	d.openToolPanel()
	p := &u.toolPanel
	details := func(label string) []toolDetail {
		t.Helper()
		k := slices.IndexFunc(p.shown, func(i int) bool { return p.rows[i].label() == label })
		if k < 0 {
			t.Fatalf("no row %q", label)
		}
		p.setCursor(k)
		d.frame()
		r, _ := p.cursorRow()
		return toolDetails(r)
	}
	text := func(ds []toolDetail) string {
		var s []string
		for _, x := range ds {
			s = append(s, x.label+"="+x.value)
		}
		return strings.Join(s, "|")
	}
	if got := text(details("Split")); got != "Text=Split|Command=Go UP|=Go BACK" {
		t.Errorf("Split: %q", got)
	}
	ds := details("Copy")
	if got := text(ds); got != "Text=Copy|Icon=tabler:copy|Tip=Copy it|Command=Copy" || ds[1].icon == nil {
		t.Errorf("Copy: %q, icon %v", got, ds[1].icon != nil)
	}
	ds = details("C")
	if last := ds[len(ds)-1]; !last.err || last.label != "Error" || !strings.Contains(last.value, `unknown command "Foo"`) {
		t.Errorf("C: %q", text(ds))
	}
	if got := text(details("Odd")); !strings.Contains(got, `As written={"text": "Odd", "colour": 1}`) || !strings.Contains(got, "Error=") {
		t.Errorf("Odd: %q", got)
	}
	if p.details < 4 {
		t.Errorf("%d detail lines", p.details)
	}
	if h := u.toolPanelHint(); !strings.HasPrefix(h, "4 entries") {
		t.Errorf("hint %q", h)
	}
	if !strings.HasSuffix(u.toolPanelPath(), toolbarsFile) {
		t.Errorf("path %q", u.toolPanelPath())
	}
}

// TestToolPanelDefault: without toolbars.json the panel shows the default
// toolbar and says so.
func TestToolPanelDefault(t *testing.T) {
	d := toolPanelDriver(t, "")
	d.openToolPanel()
	if got := d.u.toolPanelPath(); got != "Default toolbars (no toolbars.json)" || d.u.toolPanelHint() != "" {
		t.Errorf("path %q, hint %q", got, d.u.toolPanelHint())
	}
	if got := shownSigs(d.u); len(got) < 2 || got[1] != "1 Split button Copy" {
		t.Errorf("rows %q", got)
	}
}

// errStr is the text of err in English, "" for nil.
func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
