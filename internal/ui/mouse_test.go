package ui

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// TestKeymapMouseSection: the section "mouse" is nested by target; clicks
// parse in any case and spacing; unknown and fixed clicks, keys among the
// clicks and clicks among the keys are errors; it is saved nested again.
func TestKeymapMouseSection(t *testing.T) {
	c, err := parseClick("ListEntry", " ctrl+shift+middle  click ")
	if err != nil || c != (keyCombo{"ListEntry MiddleClick", key.ModCtrl | key.ModShift}) {
		t.Fatalf("parse: %v %v", c, err)
	}
	if l := clickLabel(c); l != "Ctrl+Shift+Middle click" {
		t.Fatalf("label %q", l)
	}
	if again, err := parseClick("ListEntry", clickLabel(c)); err != nil || again != c {
		t.Fatalf("round trip: %v %v", again, err)
	}
	for _, x := range []struct{ target, click, err string }{
		{"ListEntry", "TripleClick", "unknown click"},
		{"Lister", "Click", "Click on Lister cannot be bound (possible: Button 4, Button 5)"},
		{"ListEntry", "Click", "Click on List entry is fixed (selection)"},
		{"Tab", "Click", "fixed (select, drag)"},
		{"Favorites", "Click", ""},
		{"Back", "RightClick", ""},
		{"Up", "Right click", ""},
		{"Lister", "Alt+Button4", ""},
	} {
		c, err := parseClick(x.target, x.click)
		if err == nil {
			err = keyAllowed(c, "mouse")
		}
		switch {
		case x.err == "" && err != nil:
			t.Errorf("%s %s: %v", x.target, x.click, err)
		case x.err != "" && (err == nil || !strings.Contains(err.Error(), x.err)):
			t.Errorf("%s %s: %v, want %q", x.target, x.click, err, x.err)
		}
	}
	if err := keyAllowed(keyCombo{key.NameF5, 0}, "mouse"); err == nil || !strings.Contains(err.Error(), "a key") {
		t.Errorf("F5 in mouse: %v", err)
	}
	if err := keyAllowed(c, "list"); err == nil || !strings.Contains(err.Error(), "a mouse click") {
		t.Errorf("click in list: %v", err)
	}

	writeKeymap(t, `{"version": 1, "mouse": {
		"Favorites": {"MiddleClick": "Favorite TOGGLE"},
		"ListEntry": {"Click": "Open", "ctrl+middle click": "Go UP"},
		"Foo": {"Click": "Go UP"},
		"Tab": {"MiddleClick": null}
	}}`)
	km, st, msgs := loadKeymap()
	for _, want := range []string{
		`mouse "ListEntry" "Click": Click on List entry is fixed (selection)`,
		`mouse "Foo" "Click": unknown click target "Foo"`,
	} {
		if len(msgs) != 1 || !strings.Contains(errText(msgs[0]), want) {
			t.Errorf("messages lack %q: %q", want, msgs)
		}
	}
	for _, x := range []struct {
		target, click string
		mods          key.Modifiers
		want          string
	}{
		{"Favorites", "MiddleClick", 0, "Favorite TOGGLE"},
		{"ListEntry", "MiddleClick", key.ModCtrl, "Go UP"},
		{"ListEntry", "MiddleClick", key.ModShift, "Open NEWTAB BACKGROUND"}, // the default, any modifiers
		{"Tab", "MiddleClick", 0, ""},
	} {
		if l := mouseLine(km.mouse, x.target, x.click, x.mods); l != x.want {
			t.Errorf("%v+%s %s runs %q, want %q", x.mods, x.target, x.click, l, x.want)
		}
	}
	// Saved nested again, in the spelling as written.
	data, err := json.Marshal(st.doc())
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Mouse map[string]map[string]*string `json:"mouse"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("%v: %s", err, data)
	}
	if l := doc.Mouse["ListEntry"]["ctrl+middle click"]; l == nil || *l != "Go UP" {
		t.Errorf("saved %s", data)
	}
	if l, ok := doc.Mouse["Tab"]["MiddleClick"]; !ok || l != nil || doc.Mouse["Foo"]["Click"] == nil {
		t.Errorf("saved %s", data)
	}

	writeKeymap(t, `{"version": 1, "mouse": {"Tab": 5}}`)
	if _, st, _ := loadKeymap(); !strings.Contains(errText(st.locked), `"mouse"`) {
		t.Errorf("target not an object: locked %q", st.locked)
	}
}

// setMouse applies flat entries of the section "mouse" to the window's
// clicks.
func setMouse(t *testing.T, u *Window, entries map[string]*string) {
	t.Helper()
	bs, errs := applyKeymap(defaultMouseBindings, entries, "mouse", lineValidator("mouse"))
	if len(errs) > 0 {
		t.Fatalf("mouse entries: %v", errs)
	}
	u.keys.mouse = bs
}

func ptr(s string) *string { return &s }

// pressMods sends a press and release of buttons at p with mods held.
func (d *uiDriver) pressMods(p f32.Point, buttons pointer.Buttons, mods key.Modifiers) {
	d.now += time.Second // never a double click
	d.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p, Time: d.now, Modifiers: mods},
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: buttons, Position: p, Time: d.now, Modifiers: mods},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p, Time: d.now, Modifiers: mods},
	)
	d.frame()
}

// doubleClick sends two primary clicks at p with mods, within the double
// click time.
func (d *uiDriver) doubleClick(p f32.Point, mods key.Modifiers) {
	d.now += time.Second
	for range 2 {
		d.router.Queue(
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p, Time: d.now, Modifiers: mods},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p, Time: d.now, Modifiers: mods},
		)
	}
	d.frame()
}

// TestMouseBindings: the clicks of the section "mouse" run their commands
// on what was clicked; with modifiers, removed, on new targets.
func TestMouseBindings(t *testing.T) {
	d, root := newDirDriver(t, "dir")
	u := d.u
	l := u.lister()
	pane := u.ws.Panes[0]
	dir := filepath.Join(root, "dir")
	setMouse(t, u, map[string]*string{
		"Ctrl+ListEntry MiddleClick": ptr("Open"),
		"Favorites MiddleClick":      ptr("Favorite TOGGLE"),
		"Lister Button4":             nil,
		"Up RightClick":              ptr("Go UP"),
		"Tab MiddleClick":            nil,
		"TabBar MiddleClick":         ptr("Tab NEW"),
		"Ctrl+Tab DoubleClick":       ptr("Tab DUPLICATE"),
	})

	// The middle button on a row: Ctrl opens it here, without it a tab
	// opens behind as by default.
	d.pressMods(d.rowPoint(0), pointer.ButtonTertiary, key.ModCtrl)
	d.settle()
	if !app.SamePath(l.Path, dir) || len(pane.Tabs) != 1 {
		t.Fatalf("Ctrl+middle click: %q, %d tabs", l.Path, len(pane.Tabs))
	}
	d.press(d.navPoint(widget.NavUp), pointer.ButtonSecondary) // Up RightClick
	d.settle()
	if !app.SamePath(l.Path, root) {
		t.Fatalf("right click on Up: %q", l.Path)
	}
	d.press(d.rowPoint(0), pointer.ButtonTertiary)
	d.settle()
	if len(pane.Tabs) != 2 || pane.Current != 0 {
		t.Fatalf("middle click: %d tabs, current %d", len(pane.Tabs), pane.Current)
	}

	// Button 4 does nothing: Back is removed.
	l.Navigate(dir)
	d.settle()
	d.press(d.rowPoint(0), pointer.ButtonQuaternary)
	d.settle()
	if !app.SamePath(l.Path, dir) {
		t.Fatalf("button 4 went back: %q", l.Path)
	}
	l.Navigate(root)
	d.settle()

	// ★: the middle button adds and removes the folder; the tooltip names
	// the click that does it first.
	d.press(d.navPoint(widget.NavFavorite), pointer.ButtonTertiary)
	if u.favorites.Index(root) < 0 {
		t.Fatal("middle click on ★ did not add the folder")
	}
	d.frame()
	if tip := u.panes[0].nav.Tip(widget.NavFavorite); tip != "Favorites (middle-click: remove this folder)" {
		t.Fatalf("tooltip %q", tip)
	}
	d.press(d.navPoint(widget.NavFavorite), pointer.ButtonTertiary)
	if u.favorites.Index(root) >= 0 {
		t.Fatal("middle click on ★ did not remove the folder")
	}

	// The tabs: the middle button closes nothing; on the free area of the
	// bar it opens a tab; Ctrl+double click duplicates the clicked tab.
	tabs := &u.panes[0].tabs
	d.press(f32.Pt(float32(tabs.TabRect(0).Min.X+10), d.tabBarY()), pointer.ButtonTertiary)
	if len(pane.Tabs) != 2 {
		t.Fatalf("middle click on a tab: %d tabs", len(pane.Tabs))
	}
	d.press(f32.Pt(float32(tabs.PlusRect().Max.X+40), d.tabBarY()), pointer.ButtonTertiary)
	d.settle()
	if len(pane.Tabs) != 3 {
		t.Fatalf("middle click on the free bar: %d tabs", len(pane.Tabs))
	}
	d.doubleClick(f32.Pt(float32(tabs.TabRect(0).Min.X+10), d.tabBarY()), key.ModCtrl)
	d.settle()
	if len(pane.Tabs) != 4 {
		t.Fatalf("Ctrl+double click on a tab: %d tabs", len(pane.Tabs))
	}

	// Without a binding the star's tooltip says nothing about clicks.
	setMouse(t, u, map[string]*string{"Favorites RightClick": nil})
	d.frame()
	if tip := u.panes[0].nav.Tip(widget.NavFavorite); tip != "Favorites" {
		t.Fatalf("tooltip without a binding %q", tip)
	}
}

// TestMouseExtraButtons: the mouse buttons 4/5 bound on a target run
// there; unbound there (or with other modifiers) they go to the lister.
func TestMouseExtraButtons(t *testing.T) {
	d, root := newDirDriver(t, "dir")
	u := d.u
	pane := u.ws.Panes[0]
	dir := filepath.Join(root, "dir")
	u.lister().Navigate(dir)
	d.settle()
	setMouse(t, u, map[string]*string{
		"Tab Button4":       ptr("Favorite TOGGLE"),
		"ListEntry Button5": ptr("Open NEWTAB BACKGROUND"),
		"Favorites Button4": ptr("Favorite TOGGLE"),
	})
	tabs := &u.panes[0].tabs // the geometry of the last layout
	path := func() string { return u.lister().Path }

	d.press(f32.Pt(float32(tabs.TabRect(0).Min.X+10), d.tabBarY()), pointer.ButtonQuaternary)
	d.settle()
	if u.favorites.Index(dir) < 0 || !app.SamePath(path(), dir) {
		t.Fatalf("button 4 on a tab: favorite %d, %q", u.favorites.Index(dir), path())
	}
	d.press(f32.Pt(float32(tabs.PlusRect().Max.X+40), d.tabBarY()), pointer.ButtonQuaternary)
	d.settle()
	if !app.SamePath(path(), root) || len(pane.Tabs) != 1 {
		t.Fatalf("button 4 on the free tab bar: %q, %d tabs", path(), len(pane.Tabs))
	}
	d.press(d.rowPoint(0), pointer.ButtonQuinary)
	d.settle()
	if len(pane.Tabs) != 2 || !app.SamePath(path(), root) {
		t.Fatalf("button 5 on an entry: %d tabs, %q", len(pane.Tabs), path())
	}
	d.press(d.rowPoint(4), pointer.ButtonQuinary) // below the entries
	d.settle()
	if !app.SamePath(path(), dir) {
		t.Fatalf("button 5 on the free list: %q", path())
	}
	d.pressMods(f32.Pt(float32(tabs.TabRect(0).Min.X+10), d.tabBarY()), pointer.ButtonQuaternary, key.ModCtrl)
	d.settle()
	if !app.SamePath(path(), root) || len(pane.Tabs) != 2 {
		t.Fatalf("Ctrl+button 4 on a tab: %q, %d tabs", path(), len(pane.Tabs))
	}
	d.press(d.navPoint(widget.NavFavorite), pointer.ButtonQuaternary)
	d.settle()
	if u.favorites.Index(root) < 0 || !app.SamePath(path(), root) {
		t.Fatalf("button 4 on ★: favorite %d, %q", u.favorites.Index(root), path())
	}
	if tip := u.panes[0].nav.Tip(widget.NavFavorite); tip != "Favorites (mouse button 4: remove this folder)" {
		t.Fatalf("tooltip %q", tip)
	}
}

// TestTreeExtraButton: the mouse button 4 bound on a tree folder runs.
func TestTreeExtraButton(t *testing.T) {
	d, root := newTreeDriver(t, "sub")
	u := d.u
	m := u.tree.model
	expandTreeRoot(d, root, "sub")
	sub := filepath.Join(root, "sub")
	row := -1
	for i := range m.Len() {
		if m.Node(i) == treeNodeOf(m, sub) {
			row = i
		}
	}
	setMouse(t, u, map[string]*string{"TreeFolder Button4": ptr("Tree OPEN")})
	d.press(d.treeLabelPoint(row), pointer.ButtonQuaternary)
	d.settle()
	if !app.SamePath(u.lister().Path, sub) {
		t.Fatalf("button 4 on a folder: %q", u.lister().Path)
	}
}

// TestRowCtrlDoubleClick: a double click with Ctrl runs its own binding
// (none by default), not Open.
func TestRowCtrlDoubleClick(t *testing.T) {
	d, root := newDirDriver(t, "dir")
	u := d.u
	l := u.lister()
	pane := u.ws.Panes[0]
	double := func(mods key.Modifiers) {
		d.doubleClick(d.rowPoint(0), mods)
		d.settle()
	}
	double(key.ModCtrl)
	if !app.SamePath(l.Path, root) || len(pane.Tabs) != 1 {
		t.Fatalf("Ctrl+double click without a binding: %q, %d tabs", l.Path, len(pane.Tabs))
	}
	setMouse(t, u, map[string]*string{"Ctrl+ListEntry DoubleClick": ptr("Open NEWTAB BACKGROUND")})
	double(key.ModCtrl)
	if !app.SamePath(l.Path, root) || len(pane.Tabs) != 2 {
		t.Fatalf("Ctrl+double click: %q, %d tabs", l.Path, len(pane.Tabs))
	}
	double(0)
	if !app.SamePath(l.Path, filepath.Join(root, "dir")) {
		t.Fatalf("double click: %q", l.Path)
	}
}

// TestTreeClickNoDelay: without a double click on the folder, a click
// opens at once; with one it waits (TestTreeDoubleClick).
func TestTreeClickNoDelay(t *testing.T) {
	old := widget.DoubleClickTime
	widget.DoubleClickTime = 5 * time.Second // long: an opening at once did not wait
	t.Cleanup(func() { widget.DoubleClickTime = old })
	d, root := newTreeDriver(t, "sub")
	u := d.u
	m := u.tree.model
	expandTreeRoot(d, root, "sub")
	sub := filepath.Join(root, "sub")
	row := -1
	for i := range m.Len() {
		if m.Node(i) == treeNodeOf(m, sub) {
			row = i
		}
	}
	setMouse(t, u, map[string]*string{"TreeFolder DoubleClick": nil})
	d.frame()
	d.clickMods(d.treeLabelPoint(row), 0, false)
	d.settle() // well within the double click time
	if !app.SamePath(u.lister().Path, sub) {
		t.Fatalf("click without a double click binding: %q", u.lister().Path)
	}
	// Ctrl+double click bound: Ctrl+click waits, a plain click does not.
	l := u.lister()
	l.Navigate(root)
	d.settle()
	setMouse(t, u, map[string]*string{"TreeFolder DoubleClick": nil, "Ctrl+TreeFolder DoubleClick": ptr("Tree TOGGLE")})
	d.frame()
	d.clickMods(d.treeLabelPoint(row), key.ModCtrl, false)
	d.settle()
	if app.SamePath(l.Path, sub) || l.Loading {
		t.Fatal("Ctrl+click opened before the double click time")
	}
}

// savedMouse returns the section "mouse" of the saved keymap.json.
func savedMouse(t *testing.T, u *Window) map[string]map[string]*string {
	t.Helper()
	var m map[string]map[string]*string
	if raw, ok := savedKeymap(t, u)["mouse"]; ok {
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

// pageButton is the window position of key page i in the list of pages of
// the panel "Settings": left of the key page (its origin), in the row of
// page setPageKeyboard+i, below the search field and a gap of 6.
func (d *uiDriver) pageButton(i int) f32.Point {
	u := d.u
	o := u.keyPanel.origin
	rowH := float32(u.th.BarHeight)
	return f32.Pt(float32(o.X)-60, float32(o.Y)+rowH+6+rowH*float32(setPageKeyboard+i)+rowH/2)
}

// toMouse opens the panel on page Mouse and focuses its table.
func (d *uiDriver) toMouse() {
	d.t.Helper()
	d.openPanel()
	d.click(d.pageButton(pageMouse))
	d.settleFocus()
	d.toTable()
	if p := &d.u.keyPanel; p.page != pageMouse || !p.focused {
		d.t.Fatalf("page Mouse, Tab Tab: page %d, focused %v", p.page, p.focused)
	}
}

// clickField is the window position of the middle of the click recorder.
func (d *uiDriver) clickField() f32.Point {
	d.t.Helper()
	d.frame()
	p := &d.u.keyPanel
	if p.mode == keyView || p.clickRect.Empty() {
		d.t.Fatalf("no click field: mode %v", p.mode)
	}
	c := p.clickRect.Add(p.origin)
	return f32.Pt(float32(c.Min.X+c.Max.X)/2, float32(c.Min.Y+c.Max.Y)/2)
}

// TestKeyPanelPages: the panel shows keys and clicks on two pages, each
// with its own filter and cursor; Ctrl+K opens the last one.
func TestKeyPanelPages(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	p := &u.keyPanel
	d.openPanel()
	if p.page != pageKeys || !hasRow(panelRows(u), "List", "F8", "Set TREE=toggle", keySrcDefault) || shownIndex(u, "List entry", "Middle click") >= 0 {
		t.Fatalf("page %d: keys and clicks mixed", p.page)
	}
	d.typeText("f8")
	d.settleFocus()
	keysShown := len(p.shown)
	d.key(key.NameTab, key.ModShortcut)
	d.settleFocus()
	if p.page != pageMouse || p.filter.Text() != "" || !u.setPanel.pages.Focused() {
		t.Fatalf("Ctrl+Tab: page %d, filter %q, pages focused %v", p.page, p.filter.Text(), u.setPanel.pages.Focused())
	}
	if !hasRow(panelRows(u), "List entry", "Middle click", "Open NEWTAB BACKGROUND", keySrcDefault) || shownIndex(u, "List", "F8") >= 0 {
		t.Fatal("page Mouse: no click rows, or keys")
	}
	d.toTable()
	d.key(key.NameDownArrow, 0)
	d.key(key.NameDownArrow, 0)
	d.frame()
	d.click(d.pageButton(pageKeys))
	d.settleFocus()
	if p.page != pageKeys || p.filter.Text() != "f8" || len(p.shown) != keysShown {
		t.Fatalf("back to Keyboard: page %d, filter %q, %d rows (were %d)", p.page, p.filter.Text(), len(p.shown), keysShown)
	}
	d.click(d.pageButton(pageMouse))
	d.settleFocus()
	if p.page != pageMouse || p.cursor != 2 {
		t.Fatalf("back to Mouse: page %d, cursor %d", p.page, p.cursor)
	}

	// Ctrl+K opens the page shown last; Keymap PAGE= a given one.
	u.closeSettingsPanel(layout.Context{})
	d.settleFocus()
	d.openPanel()
	if p.page != pageMouse {
		t.Fatalf("Ctrl+K: page %d", p.page)
	}
	u.closeSettingsPanel(layout.Context{})
	d.settleFocus()
	d.runBar("Keymap PAGE=keyboard")
	d.settleFocus()
	if !p.show || p.page != pageKeys {
		t.Fatalf("Keymap PAGE=keyboard: shown %v, page %d", p.show, p.page)
	}
}

// TestKeyPanelPageWhileEditing: Ctrl+Tab and the page buttons apply a
// row being edited, in any cell, and switch; a row with an error stays
// open on its page. While recording the buttons are locked.
func TestKeyPanelPageWhileEditing(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	p := &u.keyPanel
	d.openPanel()

	// Ctrl+Tab in the command cell.
	d.cursorTo("List", "F8", keySrcDefault)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.key("A", key.ModCtrl)
	d.typeText("Go UP")
	d.key(key.NameTab, key.ModShortcut)
	d.settleFocus()
	if p.page != pageMouse || p.edit.on {
		t.Fatalf("Ctrl+Tab in the command cell: page %d, editing %v", p.page, p.edit.on)
	}
	var list map[string]*string
	if err := json.Unmarshal(savedKeymap(t, u)["list"], &list); err != nil || list["F8"] == nil || *list["F8"] != "Go UP" {
		t.Fatalf("row not applied: %v %v", list, err)
	}

	// A click on Keyboard in the area cell.
	d.toTable()
	d.cursorTo("Tab", "Middle click", keySrcDefault)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.toArea()
	d.click(d.pageButton(pageKeys))
	d.settleFocus()
	if p.page != pageKeys || p.edit.on || !u.setPanel.pages.Focused() {
		t.Fatalf("click in the area cell: page %d, editing %v, pages focused %v", p.page, p.edit.on, u.setPanel.pages.Focused())
	}

	// Ctrl+Tab in the area cell; a bad command line keeps the row.
	d.toTable()
	d.cursorTo("List", "F8", keySrcFile)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.key("A", key.ModCtrl)
	d.typeText("Foo")
	d.toArea()
	d.key(key.NameTab, key.ModShortcut)
	d.settleFocus()
	if p.page != pageKeys || !p.edit.on || p.edit.cell != keyColCommand || p.list.RenameError() == "" {
		t.Fatalf("bad row: page %d, editing %v, cell %d, %q", p.page, p.edit.on, p.edit.cell, p.list.RenameError())
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()

	// While a key is recorded the other page cannot be chosen.
	d.key(key.NameReturn, 0)
	d.settleFocus()
	d.click(d.pageButton(pageMouse))
	d.settleFocus()
	if p.page != pageKeys || p.mode != keyCapture {
		t.Fatalf("while recording: page %d, mode %v", p.page, p.mode)
	}
	// Greyed.
	if !u.setPanel.pages.Off {
		t.Fatal("list of pages not locked while recording")
	}
}

// toTable moves the focus from the list of pages to the table of a key
// page: Tab to the filter, Tab to the table.
func (d *uiDriver) toTable() {
	d.t.Helper()
	d.key(key.NameTab, 0)
	d.settleFocus()
	d.key(key.NameTab, 0)
	d.settleFocus()
	if !d.u.keyPanel.focused {
		d.t.Fatal("Tab Tab: the table has no focus")
	}
}

// TestKeyPanelClickCapture: Change click records a click on the field:
// with modifiers, double, fixed ones refused, a bound one asked for.
func TestKeyPanelClickCapture(t *testing.T) {
	old := widget.DoubleClickTime
	widget.DoubleClickTime = 40 * time.Millisecond
	t.Cleanup(func() { widget.DoubleClickTime = old })
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	p := &u.keyPanel
	d.toMouse()

	// Ctrl+middle click for Tab CLOSE: no question, the row's own default
	// covers it; saved by target.
	d.cursorTo("Tab", "Middle click", keySrcDefault)
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if p.mode != keyCapture || !strings.Contains(u.keyPanelHint(), "Possible: Double click, Middle click") {
		t.Fatalf("Change click: mode %v, hint %q", p.mode, u.keyPanelHint())
	}
	d.pressMods(d.clickField(), pointer.ButtonTertiary, key.ModCtrl)
	d.settleFocus()
	if p.mode != keyView {
		t.Fatalf("after the click: mode %v, hint %q", p.mode, u.keyPanelHint())
	}
	tab := savedMouse(t, u)["Tab"]
	if l := tab["Ctrl+MiddleClick"]; l == nil || *l != "Tab CLOSE" {
		t.Fatalf("saved %v", tab)
	}
	if l, ok := tab["MiddleClick"]; !ok || l != nil {
		t.Fatalf("old click not removed: %v", tab)
	}
	if mouseLine(u.keys.mouse, "Tab", "MiddleClick", 0) != "" || mouseLine(u.keys.mouse, "Tab", "MiddleClick", key.ModCtrl) != "Tab CLOSE" {
		t.Fatal("not applied")
	}
	if r, _ := p.cursorRow(); r.key != "Ctrl+Middle click" {
		t.Fatalf("cursor on %q", r.key)
	}

	// A click on a list entry is fixed: the reason, the recording goes
	// on; a click beside the field does not count, a key neither.
	d.cursorTo("List entry", "Double click", keySrcDefault)
	d.key(key.NameReturn, 0)
	d.settleFocus()
	f := d.clickField()
	d.press(f32.Pt(f.X, float32(p.clickRect.Add(p.origin).Min.Y)-10), pointer.ButtonTertiary)
	if p.mode != keyCapture || p.capErr != "" {
		t.Fatalf("click beside the field: mode %v, error %q", p.mode, p.capErr)
	}
	d.key("A", 0)
	if !strings.Contains(p.capErr, "click into the field") {
		t.Fatalf("a key: %q", p.capErr)
	}
	d.pressMods(f, pointer.ButtonPrimary, 0)
	if !p.clickWait || !strings.Contains(u.keyPanelHint(), "click again") {
		t.Fatalf("a click waits: %v %q", p.clickWait, u.keyPanelHint())
	}
	time.Sleep(3 * widget.DoubleClickTime)
	d.frame()
	if p.mode != keyCapture || !strings.Contains(u.keyPanelHint(), "Click on List entry is fixed (selection)") {
		t.Fatalf("plain click: mode %v, hint %q", p.mode, u.keyPanelHint())
	}
	// A double click with Ctrl moves Open there.
	d.doubleClick(f, key.ModCtrl)
	d.settleFocus()
	if p.mode != keyView || mouseLine(u.keys.mouse, "ListEntry", "DoubleClick", key.ModCtrl) != "Open" || mouseLine(u.keys.mouse, "ListEntry", "DoubleClick", 0) != "" {
		t.Fatalf("Ctrl+double click: mode %v", p.mode)
	}

	// A bound click asks: Enter replaces.
	d.cursorTo("Lister", "Button 4", keySrcDefault)
	d.key(key.NameReturn, 0)
	d.settleFocus()
	d.press(d.clickField(), pointer.ButtonQuinary)
	if p.mode != keyConflict || !strings.Contains(u.keyPanelHint(), `Button 5 on Lister runs "Go FORWARD"`) {
		t.Fatalf("bound click: mode %v, hint %q", p.mode, u.keyPanelHint())
	}
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if mouseLine(u.keys.mouse, "Lister", "Button5", 0) != "Go BACK" || mouseLine(u.keys.mouse, "Lister", "Button4", 0) != "" {
		t.Fatal("Enter did not replace")
	}

	// Esc cancels.
	d.cursorTo("Up ↑", "Click", keySrcDefault)
	d.key(key.NameReturn, 0)
	d.settleFocus()
	d.key(key.NameEscape, 0)
	if p.mode != keyView || mouseLine(u.keys.mouse, "Up", "Click", 0) != "Go UP" {
		t.Fatalf("Esc: mode %v", p.mode)
	}
}

// TestKeyPanelClickAdd: Add asks for the target (the cursor row's
// preselected), records the click, then the command.
func TestKeyPanelClickAdd(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	p := &u.keyPanel
	d.toMouse()
	d.cursorTo("Tab", "Middle click", keySrcDefault)
	d.key(key.NameInsert, 0)
	d.frame()
	if !u.menu.IsOpen() || p.mode != keyView {
		t.Fatalf("Add: menu %v, mode %v", u.menu.IsOpen(), p.mode)
	}
	m := u.menu.Menu(0)
	if len(m.Items) != len(mouseTargets) || m.Items[m.Preselect-1].Label != "Tab" {
		t.Fatalf("target menu %v, preselected %d", m.Items, m.Preselect)
	}
	u.menuActs[menuItem(t, m.Items, "Favorites ★").ID](layout.Context{})
	u.menu.Close()
	d.settleFocus()
	if p.mode != keyCapture || p.target.target != "Favorites" || !strings.Contains(u.keyPanelHint(), "add a click on Favorites ★") {
		t.Fatalf("after the target: mode %v, %q", p.mode, u.keyPanelHint())
	}
	d.press(d.clickField(), pointer.ButtonTertiary)
	d.settleFocus()
	if r, _ := p.cursorRow(); !p.edit.on || p.edit.cell != keyColCommand || r.area != "Favorites ★" || r.key != "Middle click" {
		t.Fatalf("after the click: editing %v cell %d row %+v", p.edit.on, p.edit.cell, r)
	}
	d.editLine("Favorite TOGGLE")
	d.settleFocus()
	if l := savedMouse(t, u)["Favorites"]["MiddleClick"]; l == nil || *l != "Favorite TOGGLE" {
		t.Fatal("added click not saved")
	}
	u.closeSettingsPanel(layout.Context{})
	d.settleFocus()
	if tip := u.panes[0].nav.Tip(widget.NavFavorite); !strings.Contains(tip, "middle-click: add this folder") {
		t.Fatalf("tooltip %q", tip)
	}
}

// menuItem returns the item labelled label.
func menuItem(t *testing.T, items []widget.MenuItem, label string) widget.MenuItem {
	t.Helper()
	for _, it := range items {
		if it.Label == label {
			return it
		}
	}
	t.Fatalf("no item %q in %v", label, items)
	return widget.MenuItem{}
}

// TestKeyPanelClickEdit: F2 edits a click as text and its target with the
// area cell, checked against the target; back to the default leaves no
// entry.
func TestKeyPanelClickEdit(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u := d.u
	p := &u.keyPanel
	d.toMouse()
	d.cursorTo("Up ↑", "Click", keySrcDefault)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.tab(true) // to Click
	if txt, _ := p.list.RenameText(); p.edit.cell != keyColKey || txt != "Click" {
		t.Fatalf("Click cell: %d %q", p.edit.cell, txt)
	}
	d.editLine("ctrl+right click")
	d.settleFocus()
	if p.edit.on {
		t.Fatalf("still editing: %q", p.list.RenameError())
	}
	if l := savedMouse(t, u)["Up"]["Ctrl+RightClick"]; l == nil || *l != "Go UP" {
		t.Fatalf("saved %v", savedMouse(t, u)["Up"])
	}

	// To Lister, where the right click cannot be bound: the reason at Click.
	d.cursorTo("Up ↑", "Ctrl+Right click", keySrcFile)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.toArea()
	d.key(key.NameSpace, 0)
	d.frame()
	items := u.menu.Menu(0).Items
	if len(items) != len(mouseTargets) || !menuItem(t, items, "Up ↑").Checked {
		t.Fatalf("area menu %v", items)
	}
	u.menuActs[menuItem(t, items, "Lister").ID](layout.Context{})
	u.menu.Close()
	d.settleFocus()
	d.key(key.NameReturn, 0)
	d.frame()
	if p.edit.cell != keyColKey || !strings.Contains(p.list.RenameError(), "cannot be bound") {
		t.Fatalf("to Lister: cell %d, %q", p.edit.cell, p.list.RenameError())
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()

	// Back to the default: no entry.
	d.cursorTo("Tab", "Middle click", keySrcDefault)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.editLine("Go UP")
	d.settleFocus()
	d.cursorTo("Tab", "Middle click", keySrcFile)
	d.key(key.NameF2, 0)
	d.settleFocus()
	d.editLine("tab close")
	d.settleFocus()
	if _, ok := savedMouse(t, u)["Tab"]; ok {
		t.Fatalf("entry left: %v", savedMouse(t, u))
	}
}
