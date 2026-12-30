package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
)

// openToolCmds opens the panel "Toolbars" and its command list with
// Ctrl+L and waits for the list's focus.
func (d *uiDriver) openToolCmds() {
	d.t.Helper()
	d.openToolPanel()
	d.key("L", key.ModShortcut)
	d.settleFocus()
	if c := &d.u.toolCmds; !c.show || !c.focused {
		d.t.Fatalf("Ctrl+L: shown %v, focused %v", c.show, c.focused)
	}
}

// cmdLines returns the lines the command list shows.
func cmdShown(u *Window) []string {
	c := &u.toolCmds
	var out []string
	for _, i := range c.shown {
		out = append(out, c.all[i].line)
	}
	return out
}

// cmdRowAt returns the window position of the shown line of the command
// list; the filter shows it first if needed.
func (d *uiDriver) cmdRowAt(line string) f32.Point {
	d.t.Helper()
	u, c := d.u, &d.u.toolCmds
	k := slices.Index(cmdShown(u), line)
	if k < 0 {
		d.t.Fatalf("no line %q", line)
	}
	c.list.EnsureVisible(k)
	d.frame()
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	top, ok := c.list.RowTop(k, u.th, gtx)
	if !ok {
		d.t.Fatalf("line %q not visible", line)
	}
	header := gtx.Dp(u.th.RowHeight) + gtx.Dp(4)
	x := c.origin.X + c.rowsAt.X + 60
	y := c.origin.Y + c.rowsAt.Y - header + top + gtx.Dp(u.th.RowHeight)/2
	return f32.Pt(float32(x), float32(y))
}

// TestToolCmdsList: Ctrl+L shows the commands with their variants, only
// good buttons; a command that needs an argument is a heading that cannot
// be added. The filter shows the matching lines with their command. The
// list and the icon panel replace each other; Esc and the panel close it.
func TestToolCmdsList(t *testing.T) {
	d := toolPanelDriver(t, dragToolbars)
	u := d.u
	c := &u.toolCmds
	d.openToolCmds()
	lines := cmdShown(u)
	for _, want := range []string{"Clipboard", "Clipboard COPY", "Set VIEW=details", "Go BACK"} {
		if !slices.Contains(lines, want) {
			t.Errorf("no %q", want)
		}
	}
	heading := -1
	for i, e := range c.all {
		if strings.HasPrefix(e.line, "Go PATH") {
			t.Errorf("free value listed: %q", e.line)
		}
		if good := checkToolButton(cmdButton(e.line)) == nil; e.ok != good || e.variant && !e.ok {
			t.Errorf("%q ok %v, good %v", e.line, e.ok, good)
		}
		if !e.ok && heading < 0 {
			heading = i
		}
	}
	if heading < 0 {
		t.Fatal("no heading that is no good button")
	}
	before := barLabels(u, 0)
	c.setCursor(slices.Index(c.shown, heading))
	d.key(key.NameReturn, 0)
	if errStr(c.note) != errCmdHeading.Error() || !slices.Equal(barLabels(u, 0), before) {
		t.Fatalf("heading %q added: note %q, bar %q", c.all[heading].line, errStr(c.note), barLabels(u, 0))
	}

	d.typeText("view")
	d.settleFocus()
	if got := cmdShown(u); !slices.Contains(got, "Set") || !slices.Contains(got, "Set VIEW=details") {
		t.Fatalf("filter view: %q", got)
	}
	for _, l := range cmdShown(u) {
		if !strings.Contains(strings.ToLower(l), "view") && strings.Contains(l, " ") {
			t.Errorf("filter view shows %q", l)
		}
	}
	d.key(key.NameEscape, 0) // clears the filter
	d.settleFocus()
	if !c.show || c.filter.Text() != "" {
		t.Fatalf("Esc in the filter: shown %v, %q", c.show, c.filter.Text())
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if c.show || !u.toolPanel.focused {
		t.Fatalf("Esc: shown %v, table focused %v", c.show, u.toolPanel.focused)
	}

	d.key("L", key.ModShortcut)
	d.settleFocus()
	u.openToolIconPanel()
	d.frame()
	if c.show || !u.iconPanel.show {
		t.Fatalf("icon panel: list %v, icons %v", c.show, u.iconPanel.show)
	}
	u.toggleToolCmds()
	d.settleFocus()
	if !c.show || u.iconPanel.show {
		t.Fatalf("list: list %v, icons %v", c.show, u.iconPanel.show)
	}
	u.closeSettingsPanel(layout.Context{})
	d.frame()
	if c.show {
		t.Error("the list stayed without the panel")
	}
}

// TestToolCmdsDragTable: a line dragged into the table goes to the place
// marked as for a dragged row, also into a menu, as a button with the line
// as its text; where it cannot go the reason is shown and nothing is
// added. A move below the threshold only sets the cursor; Esc cancels.
func TestToolCmdsDragTable(t *testing.T) {
	d := toolPanelDriver(t, dragToolbars)
	u := d.u
	c := &u.toolCmds
	d.openToolCmds()

	from := d.cmdRowAt("Clipboard COPY")
	d.toolDragTo(from, d.toolRowAt("Go", 0.5), false)
	d.frame()
	if fd := u.fileDrop; !c.drag.on || !fd.on || !fd.panel || fd.err != nil || !fd.slot.frame {
		t.Fatalf("marked %+v (drag %+v)", fd, c.drag)
	}
	d.toolRelease(d.toolRowAt("Go", 0.5))
	if got := buttonMenu(u, "Go"); len(got) != 3 || got[2] != "Clipboard COPY" {
		t.Fatalf("Go %q", got)
	}
	if s := cursorSig(u); s != "2 Item Clipboard COPY" {
		t.Errorf("cursor on %q", s)
	}
	if b, _ := barButton(u, "Go"); !slices.Equal(b.Menu[2].Command, cmdLines{"Clipboard COPY"}) || b.Menu[2].Icon != "" {
		t.Errorf("item %+v", b.Menu[2])
	}

	to := d.toolRowAt("Toolbar 2", 0.5)
	d.toolDragTo(d.cmdRowAt("Clipboard COPY"), to, false)
	d.frame()
	if fd := u.fileDrop; !fd.on || fd.err != errToolOutside {
		t.Fatalf("toolbar 2: %+v", fd)
	}
	d.toolRelease(to)
	if n := len(u.toolbarsState.bars[1].buttons); n != 0 {
		t.Fatalf("added to toolbar 2: %d", n)
	}

	n := len(barLabels(u, 0))
	d.pressMove(d.cmdRowAt("Go BACK"), 2, false, true, 0)
	if e, _ := c.cursorEntry(); c.drag.on || e.line != "Go BACK" || len(barLabels(u, 0)) != n {
		t.Fatalf("small move: drag %v, cursor %q, bar %q", c.drag.on, e.line, barLabels(u, 0))
	}

	to = d.toolRowAt("Copy", 0.2)
	d.toolDragTo(d.cmdRowAt("Go BACK"), to, false)
	d.frame()
	d.key(key.NameEscape, 0)
	d.frame()
	if c.drag.on || u.fileDrop.on || !c.show {
		t.Fatalf("Esc: drag %v, marked %v, shown %v", c.drag.on, u.fileDrop.on, c.show)
	}
	d.toolRelease(to)
	if len(barLabels(u, 0)) != n {
		t.Fatalf("added after Esc: %q", barLabels(u, 0))
	}

	// While a row is edited nothing is dragged.
	d.click(d.toolRowAt("Plain", 0.5)) // the table gets the focus for F2
	d.toolEdit()
	d.toolDragTo(d.cmdRowAt("Go BACK"), to, false)
	d.frame()
	if c.drag.on || u.fileDrop.on || errStr(c.note) != errToolEditing.Error() {
		t.Fatalf("while editing: drag %v, marked %v, note %q", c.drag.on, u.fileDrop.on, errStr(c.note))
	}
	d.toolRelease(to)
	if len(barLabels(u, 0)) != n {
		t.Fatalf("added while editing: %q", barLabels(u, 0))
	}
}

// TestToolCmdsDragBar: a line dragged onto a toolbar, without Alt, goes to
// the gap below the pointer, marked by the line of Alt+drag; the file
// follows.
func TestToolCmdsDragBar(t *testing.T) {
	d := toolPanelDriver(t, barDragToolbars)
	u := d.u
	d.openToolCmds()
	to := d.barPoint(0, "Two", 0.8)
	d.toolDragTo(d.cmdRowAt("Clipboard COPY"), to, false)
	d.frame()
	if fd := u.fileDrop; !fd.on || fd.panel || fd.toBar != 0 || fd.toSlot != 2 {
		t.Fatalf("marked %+v", fd)
	}
	d.toolRelease(to)
	if got := barLabelsOf(u, 0); !slices.Equal(got, []string{"One", "Two", "Clipboard COPY", "-", "Three"}) {
		t.Fatalf("toolbar %q", got)
	}
	if got := savedBarTexts(t, u, 0); !slices.Equal(got, []string{"One", "Bad", "Two", "Clipboard COPY", "-", "Three"}) {
		t.Errorf("saved %q", got)
	}
}

// TestToolCmdsEnter: Enter or a double click adds the line below the
// cursor row of the table, where New puts an entry: after a button, or as
// an item after an item. While a row is edited it says why not.
func TestToolCmdsEnter(t *testing.T) {
	d := toolPanelDriver(t, dragToolbars)
	u := d.u
	c := &u.toolCmds
	d.openToolCmds()
	d.toolCursorTo("Copy")
	c.setCursor(slices.Index(cmdShown(u), "Clipboard COPY"))
	d.key(key.NameReturn, 0)
	if got := barLabels(u, 0); !slices.Equal(got, []string{"Copy", "Clipboard COPY", "Tip", "Go", "Split", "Plain"}) {
		t.Fatalf("after Copy: %q (note %q)", got, errStr(c.note))
	}
	if r, _ := u.toolPanel.cursorRow(); r.label() != "Clipboard COPY" || !c.focused {
		t.Errorf("cursor on %q, list focused %v", r.label(), c.focused)
	}

	d.toolCursorTo("Here")
	d.doubleClick(d.cmdRowAt("Go BACK"), 0)
	if got := buttonMenu(u, "Go"); !slices.Equal(got, []string{"Here", "Go BACK", "More"}) {
		t.Fatalf("after Here: %q (note %q)", got, errStr(c.note))
	}

	d.click(d.toolRowAt("Plain", 0.5)) // the table gets the focus for F2
	d.toolEdit()
	n := len(barLabels(u, 0))
	u.addToolCmd()
	if errStr(c.note) != errToolEditing.Error() || len(barLabels(u, 0)) != n {
		t.Fatalf("while editing: note %q, bar %q", errStr(c.note), barLabels(u, 0))
	}
}

// TestToolCmdsScroll: dragged near the bottom edge of the table, the table
// scrolls.
func TestToolCmdsScroll(t *testing.T) {
	var bs []string
	for i := range 60 {
		bs = append(bs, fmt.Sprintf(`{"text": "B%d", "command": "Copy"}`, i))
	}
	d := toolPanelDriver(t, `{"version": 1, "toolbars": [{"name": "Main", "buttons": [`+strings.Join(bs, ",")+`]}]}`)
	u := d.u
	p := &u.toolPanel
	d.openToolCmds()
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	last := 0
	for i := range p.shown {
		if _, ok := p.list.RowTop(i, u.th, gtx); ok {
			last = i
		}
	}
	to := d.toolRowPoint(last)
	d.toolDragTo(d.cmdRowAt("Go BACK"), to, false)
	for range 20 {
		d.skew += 50 * time.Millisecond
		d.frame()
	}
	if _, ok := p.list.RowTop(0, u.th, gtx); ok {
		t.Fatal("the table did not scroll")
	}
	// Where to lies within a row after scrolling depends on how far the
	// table scrolled: before or after a button adds one, the middle of it
	// makes Go BACK an item of its menu (CI, x64). Either counts.
	d.toolRelease(to)
	if u.toolCmds.drag.on || !barHasLabel(u, 0, "Go BACK") {
		t.Fatalf("drag %v, Go BACK not added", u.toolCmds.drag.on)
	}
}

// barHasLabel reports whether toolbar i has a button or a menu item (at
// any depth) labelled label.
func barHasLabel(u *Window, i int, label string) bool {
	var has func(bs []toolButton) bool
	has = func(bs []toolButton) bool {
		for _, b := range bs {
			if b.label() == label || has(b.Menu) {
				return true
			}
		}
		return false
	}
	return has(u.toolbars[i].def.Buttons)
}
