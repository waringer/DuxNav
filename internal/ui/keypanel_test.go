package ui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/config"
)

// panelRows returns the rows the key panel shows, in order.
func panelRows(u *Window) []keyRow {
	p := &u.keyPanel
	out := make([]keyRow, len(p.shown))
	for i, k := range p.shown {
		out[i] = p.rows[k]
	}
	return out
}

func hasRow(rows []keyRow, area, key, line string, source keySource) bool {
	return slices.ContainsFunc(rows, func(r keyRow) bool {
		return r.area == area && r.key == key && r.line == line && r.source == source
	})
}

// TestKeymapRows: the rows show the keys in effect with their source, the
// removed default keys and the entries with errors; Enter is one row.
func TestKeymapRows(t *testing.T) {
	str := func(s string) *string { return &s }
	entries := map[string]*string{
		"Ctrl+E": str("Set TREE=toggle"),
		"F8":     nil,
		"F5":     str("Go UP"),
		"F12":    nil, // no default key
		"Ctrl+Q": str("Foo"),
		"Ctrl+W": nil,
		"Q":      str("Go UP"),
	}
	km := defaultKeymap()
	var errs map[string]error
	km.list, errs = applyKeymap(defaultListBindings, entries, "list", commands.Validate)
	st := keymapState{
		entries: map[string]map[string]*string{"list": entries},
		errs:    map[string]map[string]error{"list": errs},
	}
	rows := keymapRows(km, &st, pageKeys)
	for _, want := range []keyRow{
		{area: "List", key: "Ctrl+E", line: "Set TREE=toggle", source: keySrcFile},
		{area: "List", key: "F5", line: "Go UP", source: keySrcFile},
		{area: "List", key: "F8", line: "Set TREE=toggle", source: keySrcRemoved},
		{area: "List", key: "F12", line: "", source: keySrcRemoved},
		{area: "List", key: "Ctrl+W", line: "Tab CLOSE", source: keySrcRemoved},
		{area: "List", key: "Ctrl+C", line: "Clipboard COPY", source: keySrcDefault},
		{area: "Tree", key: "F8", line: "Set TREE=toggle", source: keySrcDefault},
		{area: "List", key: "Ctrl+Q", line: "Foo", source: keySrcError},
		{area: "List", key: "Q", line: "Go UP", source: keySrcError},
	} {
		if !hasRow(rows, want.area, want.key, want.line, want.source) {
			t.Errorf("no row %+v", want)
		}
	}
	for _, r := range rows {
		if r.source == keySrcError && r.err == nil {
			t.Errorf("error row without message: %+v", r)
		}
		if r.area == "List" && (r.key == "F8" || r.key == "F5") && r.source == keySrcDefault {
			t.Errorf("removed or replaced key shown as default: %+v", r)
		}
	}
	n := func(area, key, line string) int {
		c := 0
		for _, r := range rows {
			if r.area == area && r.key == key && r.line == line {
				c++
			}
		}
		return c
	}
	if c := n("List", "Enter", "Open"); c != 1 {
		t.Errorf("Enter in the list: %d rows", c)
	}
	cursor := 0
	for _, r := range rows {
		if r.area == "List" && strings.HasPrefix(r.line, "Cursor ") {
			cursor++
		}
	}
	if cursor != 32 {
		t.Errorf("%d cursor rows in the list", cursor)
	}
}

// keyPanelDriver starts a window with keymap.json holding data.
func keyPanelDriver(t *testing.T, data string) *uiDriver {
	t.Helper()
	writeKeymap(t, data)
	d := newDriver(t)
	d.u.Start(nil, t.TempDir())
	// The tests click at panel coordinates: no toolbar above the panel.
	d.u.toolbarOff = true
	d.settle()
	// Changes in the panel save keymap.json in the background: wait for it
	// before the config dir goes (and before config.SetDir("") points the
	// writer at the real configuration). Cleanups run last first.
	t.Cleanup(d.u.keymapSaver.wait)
	return d
}

// tableTop is the window y of the header of the table of a key page below hints lines
// of hint and filter, each followed by a gap of 6.
func tableTop(u *Window, hints int) float32 {
	return float32(u.keyPanel.origin.Y) + float32(1+hints)*(float32(u.th.BarHeight)+6)
}

// tableLeft is the window x of the left edge of the table of a key page.
func tableLeft(u *Window) float32 { return float32(u.keyPanel.origin.X) }

// openPanel opens the key panel with Ctrl+K and waits for its focus.
func (d *uiDriver) openPanel() {
	d.t.Helper()
	d.key("K", key.ModShortcut)
	d.settleFocus()
	if !d.u.keyPanel.show || !d.u.keyPanel.focused {
		d.t.Fatalf("Ctrl+K: shown %v, focused %v", d.u.keyPanel.show, d.u.keyPanel.focused)
	}
}

// TestKeyPanelOpen: Ctrl+K and Keymap open the panel in place of the
// panes; Esc, × and Keymap CLOSE close it, the lister gets the focus.
func TestKeyPanelOpen(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1, "list": {"Ctrl+E": "Set TREE=toggle"}}`)
	u := d.u
	path := u.keymapState.path
	// The panel uses what was read at the start, not the disk.
	config.SetDir(filepath.Join(t.TempDir(), "elsewhere"))
	d.openPanel()
	if !strings.HasSuffix(path, keymapFile) || u.keymapState.path != path {
		t.Errorf("path %q, at start %q", u.keymapState.path, path)
	}
	if !hasRow(panelRows(u), "List", "Ctrl+E", "Set TREE=toggle", keySrcFile) {
		t.Error("no row for Ctrl+E")
	}
	// The panes are not laid out: their keys do not work, there are no
	// drop zones in them.
	if z := u.drop.zones.Load(); z != nil && len(z.zones) != 0 {
		t.Errorf("%d drop zones", len(z.zones))
	}
	d.key(key.NameF8, 0) // Set TREE=toggle in the list
	d.frame()
	if u.tree.show {
		t.Fatal("F8 reached the hidden lister")
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if u.keyPanel.show || !d.tv().listFocused {
		t.Fatalf("Esc: shown %v, list focused %v", u.keyPanel.show, d.tv().listFocused)
	}

	d.runBar("Keymap")
	if !u.keyPanel.show || !u.keyPanel.focused {
		t.Fatalf("Keymap: shown %v, focused %v", u.keyPanel.show, u.keyPanel.focused)
	}
	u.closeSettingsPanel(layout.Context{})
	d.settleFocus()

	d.openPanel()
	// × at the right of the title row.
	pad, rowH := float32(u.th.Pad), float32(u.th.BarHeight)
	d.click(f32.Pt(1000-pad-rowH/2, pad+rowH/2))
	d.settleFocus()
	if u.keyPanel.show || !d.tv().listFocused {
		t.Fatalf("×: shown %v, list focused %v", u.keyPanel.show, d.tv().listFocused)
	}

	d.openPanel()
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: d.router.Source()}
	if err := u.runCommandOn(gtx, cmdTarget{p: u.pane(u.ws.Active)}, "Keymap CLOSE", nil); err != nil {
		t.Fatal(err)
	}
	d.settleFocus()
	if u.keyPanel.show || !d.tv().listFocused {
		t.Fatalf("Keymap CLOSE: shown %v, list focused %v", u.keyPanel.show, d.tv().listFocused)
	}
}

// TestKeyPanelFromTree: Ctrl+K in the tree opens the panel too.
func TestKeyPanelFromTree(t *testing.T) {
	d, _ := newTreeDriver(t, "a")
	d.key("E", key.ModShortcut|key.ModShift)
	d.settleFocus()
	if !d.u.tree.focused {
		t.Fatal("the tree has no focus")
	}
	d.openPanel()
}

// TestKeyPanelFilter: typing filters over all columns, the cursor keys
// move in the table, Esc clears the filter before it closes.
func TestKeyPanelFilter(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	p := &u.keyPanel
	d.openPanel()
	all := len(p.shown)
	d.typeText("tree=")
	d.settleFocus()
	rows := panelRows(u)
	if len(rows) == 0 || len(rows) >= all {
		t.Fatalf("filter tree=: %d of %d rows", len(rows), all)
	}
	for _, r := range rows {
		if r.line != "Set TREE=toggle" {
			t.Errorf("filter tree= shows %+v", r)
		}
	}
	if p.focused {
		t.Error("typing did not move into the filter")
	}
	d.key(key.NameDownArrow, 0)
	if p.cursor != 1 {
		t.Errorf("Down in the filter: cursor %d", p.cursor)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if !p.show || p.filter.Text() != "" || len(p.shown) != all {
		t.Fatalf("first Esc: shown %v, filter %q, %d rows", p.show, p.filter.Text(), len(p.shown))
	}
	d.key(key.NameEnd, 0)
	if p.cursor != all-1 {
		t.Errorf("End: cursor %d of %d", p.cursor, all)
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.show {
		t.Fatal("second Esc did not close")
	}
}

// TestKeyPanelSort: a click on a column header sorts by it, a second click
// reverses.
func TestKeyPanelSort(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	d.openPanel()
	rows := panelRows(u)
	if !slices.IsSortedFunc(rows, func(a, b keyRow) int { return strings.Compare(a.area, b.area) }) {
		t.Fatal("not sorted by area")
	}
	y := tableTop(u, 0) + float32(u.th.RowHeight)/2 // in the header
	x := tableLeft(u) + 60 + 150 + 40               // in Command
	low := strings.ToLower
	byLine := func(a, b keyRow) int { return strings.Compare(low(a.line), low(b.line)) }
	d.click(f32.Pt(x, y))
	if rows := panelRows(u); u.keyPanel.sortCol != 2 || !slices.IsSortedFunc(rows, byLine) {
		t.Fatalf("Command: column %d", u.keyPanel.sortCol)
	}
	d.now += 1e9 // no double click
	d.click(f32.Pt(x, y))
	rows = panelRows(u)
	if !u.keyPanel.sortDesc || !slices.IsSortedFunc(rows, func(a, b keyRow) int { return -byLine(a, b) }) {
		t.Fatalf("Command again: desc %v", u.keyPanel.sortDesc)
	}
}

// TestKeyPanelErrors: entries with errors are red rows with a hint; a file
// that cannot be read gives a hint.
func TestKeyPanelErrors(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1, "list": {"Ctrl+Q": "Foo", "Q": "Go UP"}}`)
	d.key(key.NameReturn, 0) // the Configuration dialog
	d.settleFocus()
	d.openPanel()
	if h := d.u.keyPanelHint(); !strings.Contains(h, "2 entries") {
		t.Errorf("hint %q", h)
	}
	if !hasRow(panelRows(d.u), "List", "Ctrl+Q", "Foo", keySrcError) {
		t.Error("no error row")
	}

	d = keyPanelDriver(t, `{"version": 1, "list": {`)
	d.key(key.NameReturn, 0)
	d.settleFocus()
	d.openPanel()
	if h := d.u.keyPanelHint(); !strings.Contains(h, "cannot be read") {
		t.Errorf("hint %q", h)
	}
}
