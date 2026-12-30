package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
)

// dragToolbars has buttons with and without a tip, menus, a split button,
// a toolbar that cannot be read and a second toolbar.
const dragToolbars = `{"version": 1, "toolbars": [
	{"name": "Main", "buttons": [
		{"text": "Copy", "command": "Copy"},
		{"text": "Tip", "tip": "Has a tip", "command": "Copy"},
		{"text": "Go", "menu": [
			{"text": "Here", "command": "Go UP"},
			{"text": "More", "menu": [{"text": "Deep", "command": "Go BACK"}]}
		]},
		{"text": "Split", "command": "Go UP", "menu": [{"text": "Var", "command": "Go UP"}]},
		{"text": "Plain", "command": "Copy"}
	]},
	{"name": 3},
	{"name": "B", "buttons": [{"text": "B1", "command": "Copy"}]}
]}`

// toolRowAt returns the window position at frac of the height of the
// shown row labelled label (0 its top, 1 its bottom).
func (d *uiDriver) toolRowAt(label string, frac float32) f32.Point {
	d.t.Helper()
	p := d.shownPage()
	k := slices.IndexFunc(p.shown, func(i int) bool { return p.rows[i].label() == label })
	if k < 0 {
		d.t.Fatalf("no row %q", label)
	}
	pt := d.toolRowPoint(k)
	pt.Y += (frac - 0.5) * float32(d.u.th.RowHeight)
	return pt
}

// shownPage returns the menu page shown, the panel "Toolbars" if none.
func (d *uiDriver) shownPage() *toolPanel {
	if p := d.u.menuPage; p != nil {
		return p
	}
	return &d.u.toolPanel
}

// toolDragTo presses at from, drags beyond the threshold to to and, if
// release, lets go there.
func (d *uiDriver) toolDragTo(from, to f32.Point, release bool) {
	d.now += time.Second // never a double click
	b := pointer.ButtonPrimary
	evs := []pointer.Event{
		{Kind: pointer.Move, Source: pointer.Mouse, Position: from, Time: d.now},
		{Kind: pointer.Press, Source: pointer.Mouse, Buttons: b, Position: from, Time: d.now},
		{Kind: pointer.Move, Source: pointer.Mouse, Buttons: b, Position: from.Add(f32.Pt(5, 0)), Time: d.now},
		{Kind: pointer.Move, Source: pointer.Mouse, Buttons: b, Position: to, Time: d.now},
	}
	if release {
		evs = append(evs, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: to, Time: d.now})
	}
	for _, e := range evs {
		d.router.Queue(e)
	}
	d.frame()
}

// toolRelease lets go of a drag at pt.
func (d *uiDriver) toolRelease(pt f32.Point) {
	d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pt, Time: d.now})
	d.frame()
}

// moveRow drags the row labelled from to frac of the row labelled to and
// lets go.
func (d *uiDriver) moveRow(from, to string, frac float32) {
	d.t.Helper()
	d.toolDragTo(d.toolRowAt(from, 0.5), d.toolRowAt(to, frac), true)
	d.frame()
}

// barLabels returns the labels of the buttons of toolbar i on the toolbar.
func barLabels(u *Window, i int) []string {
	var out []string
	for _, b := range u.toolbars[i].def.Buttons {
		out = append(out, b.label())
	}
	return out
}

// buttonMenu returns the labels of the menu of the button labelled label.
func buttonMenu(u *Window, label string) []string {
	b, _ := barButton(u, label)
	var out []string
	for _, it := range b.Menu {
		out = append(out, it.label())
	}
	return out
}

// TestToolDragButton: a row dragged into the upper third of another goes
// before it; a line marks the place while dragging. The toolbar, the file
// and the cursor follow. A move below the threshold is a click.
func TestToolDragButton(t *testing.T) {
	d := toolPanelDriver(t, dragToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	d.pressMove(d.toolRowAt("Copy", 0.5), 2, false, true, 0)
	if p.drag.on || cursorSig(u) != "1 Button Copy" || barLabels(u, 0)[0] != "Copy" {
		t.Fatalf("small move: drag %v, cursor %q", p.drag.on, cursorSig(u))
	}

	to := d.toolRowAt("Plain", 0.15)
	d.toolDragTo(d.toolRowAt("Copy", 0.5), to, false)
	plain := slices.Index(shownSigs(u), "1 Button Plain")
	if s := p.drag.slot; !p.drag.on || p.drag.err != nil || !s.ok || s.frame || s.row != plain || s.depth != 1 {
		t.Fatalf("dragging: %+v", p.drag)
	}
	if !slices.Equal(barLabels(u, 0), []string{"Copy", "Tip", "Go", "Split", "Plain"}) {
		t.Fatal("moved before the release")
	}
	d.toolRelease(to)
	if want := []string{"Tip", "Go", "Split", "Copy", "Plain"}; !slices.Equal(barLabels(u, 0), want) {
		t.Fatalf("toolbar %q", barLabels(u, 0))
	}
	if bs := savedText(t, u, 0); len(bs) != 5 || !strings.Contains(bs[3], `"Copy"`) {
		t.Fatalf("saved %q", bs)
	}
	if s := cursorSig(u); s != "1 Button Copy" || p.drag.on || errStr(p.note) != "" {
		t.Errorf("cursor on %q, drag %v, note %q", s, p.drag.on, errStr(p.note))
	}
}

// TestToolDragIntoMenu: the middle of a menu button puts a button into its
// menu as the last item; an item put between buttons becomes a button. The
// last item of a menu cannot be moved out of it, that of a split button
// takes the menu with it.
func TestToolDragIntoMenu(t *testing.T) {
	d := toolPanelDriver(t, dragToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	d.moveRow("Copy", "Go", 0.5)
	if got := buttonMenu(u, "Go"); !slices.Equal(got, []string{"Here", "More", "Copy"}) {
		t.Fatalf("Go %q", got)
	}
	if s := cursorSig(u); s != "2 Item Copy" {
		t.Errorf("cursor on %q", s)
	}
	if bs := savedText(t, u, 0); len(bs) != 4 || !strings.Contains(bs[1], `{"text":"Copy","command":"Copy"}`) {
		t.Fatalf("saved %q", bs)
	}

	d.moveRow("Here", "Plain", 0.15)
	if got := barLabels(u, 0); !slices.Equal(got, []string{"Tip", "Go", "Split", "Here", "Plain"}) {
		t.Fatalf("toolbar %q", got)
	}
	if s := cursorSig(u); s != "1 Button Here" {
		t.Errorf("cursor on %q", s)
	}

	d.moveRow("Deep", "Plain", 0.15)
	if errStr(p.note) != errToolLastMove.Error() || !slices.Contains(shownSigs(u), "3 Item Deep") {
		t.Fatalf("Deep: note %q", errStr(p.note))
	}

	d.moveRow("Var", "Plain", 0.9)
	if got := barLabels(u, 0); !slices.Equal(got, []string{"Tip", "Go", "Split", "Here", "Plain", "Var"}) {
		t.Fatalf("toolbar %q", got)
	}
	if b, _ := barButton(u, "Split"); b.Menu != nil || !slices.Contains(shownSigs(u), "1 Button Split") {
		t.Errorf("Split %+v", b)
	}
}

// TestToolDragReject: what would make a good button bad, or go into
// itself or a toolbar that cannot be read, is not marked; the reason is in
// the status row and nothing moves. The middle of a toolbar takes an item
// as its last button, its lower third as its first.
func TestToolDragReject(t *testing.T) {
	d := toolPanelDriver(t, dragToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	to := d.toolRowAt("Go", 0.5)
	d.toolDragTo(d.toolRowAt("Split", 0.5), to, false)
	if !p.drag.on || p.drag.err == nil || !strings.Contains(errStr(p.note), "a command or a menu, not both") {
		t.Fatalf("Split into Go: %+v, note %q", p.drag, errStr(p.note))
	}
	d.toolRelease(to)
	if got := buttonMenu(u, "Go"); len(got) != 2 || !strings.Contains(errStr(p.note), "not both") {
		t.Fatalf("Go %q, note %q", got, errStr(p.note))
	}

	// A button keeps its tip as a menu item.
	d.moveRow("Tip", "Go", 0.5)
	if b, _ := barButton(u, "Go"); len(b.Menu) != 3 || b.Menu[2].Tip != "Has a tip" {
		t.Fatalf("Tip into Go: %+v, note %q", b.Menu, errStr(p.note))
	}

	d.moveRow("Go", "More", 0.5)
	if errStr(p.note) != errToolIntoItself.Error() || len(buttonMenu(u, "Go")) != 3 {
		t.Fatalf("Go into More: note %q", errStr(p.note))
	}

	d.moveRow("Copy", "Toolbar 2", 0.5)
	if errStr(p.note) != errToolOutside.Error() || barLabels(u, 0)[0] != "Copy" {
		t.Fatalf("Copy into Toolbar 2: note %q", errStr(p.note))
	}

	d.moveRow("Here", "Main", 0.5)
	if got := barLabels(u, 0); got[len(got)-1] != "Here" {
		t.Fatalf("toolbar %q", got)
	}
	d.moveRow("Var", "B", 0.9)
	if got := barLabels(u, 1); !slices.Equal(got, []string{"Var", "B1"}) {
		t.Fatalf("B %q", got)
	}
	d.moveRow("Copy", "B", 0.1)
	if errStr(p.note) != errToolNeedBar.Error() {
		t.Errorf("above B: note %q", errStr(p.note))
	}
}

// TestToolDragToolbars: a toolbar goes before or after another; a button
// in the middle of a toolbar becomes its last.
func TestToolDragToolbars(t *testing.T) {
	d := toolPanelDriver(t, twoToolbars)
	u := d.u
	d.openToolPanel()
	d.moveRow("B", "A", 0.2)
	var bars []json.RawMessage
	if err := json.Unmarshal(savedToolbars(t, u)["toolbars"], &bars); err != nil || len(bars) != 3 ||
		!strings.Contains(string(bars[0]), `"B"`) || compactJSON(t, bars[2]) != `{"name":3}` {
		t.Fatalf("toolbars %s", bars)
	}
	if s := cursorSig(u); s != "0 Toolbar B" {
		t.Errorf("cursor on %q", s)
	}
	d.moveRow("A1", "B", 0.5)
	if got := barLabels(u, 0); !slices.Equal(got, []string{"B1", "A1"}) {
		t.Fatalf("B %q", got)
	}
}

// TestToolDragCancel: Esc while dragging cancels it, the panel stays
// open; a press while a row is edited takes the field and drags nothing.
func TestToolDragCancel(t *testing.T) {
	d := toolPanelDriver(t, dragToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	to := d.toolRowAt("Plain", 0.15)
	d.toolDragTo(d.toolRowAt("Copy", 0.5), to, false)
	if !p.drag.on {
		t.Fatal("no drag")
	}
	d.key(key.NameEscape, 0)
	d.frame()
	if p.drag.on || !p.show {
		t.Fatalf("Esc: drag %v, shown %v", p.drag.on, p.show)
	}
	d.toolRelease(to)
	if barLabels(u, 0)[0] != "Copy" {
		t.Fatalf("moved after Esc: %q", barLabels(u, 0))
	}

	d.toolCursorTo("Copy")
	d.toolEdit()
	d.toolDragTo(d.toolRowAt("Go", 0.5), to, true)
	d.frame()
	if p.drag.on || p.edit.on || barLabels(u, 0)[2] != "Go" {
		t.Fatalf("while editing: drag %v, editing %v, toolbar %q", p.drag.on, p.edit.on, barLabels(u, 0))
	}
	if s := cursorSig(u); s != "1 Menu button Go" {
		t.Errorf("cursor on %q", s)
	}
}

// TestToolDragScroll: dragged near the bottom of the table, it scrolls.
func TestToolDragScroll(t *testing.T) {
	var bs []string
	for i := range 60 {
		bs = append(bs, fmt.Sprintf(`{"text": "B%d", "command": "Copy"}`, i))
	}
	d := toolPanelDriver(t, `{"version": 1, "toolbars": [{"name": "Main", "buttons": [`+strings.Join(bs, ",")+`]}]}`)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	last := 0
	for i := range p.shown {
		if _, ok := p.list.RowTop(i, u.th, gtx); ok {
			last = i
		}
	}
	to := d.toolRowPoint(last)
	d.toolDragTo(d.toolRowAt("B0", 0.5), to, false)
	for range 20 {
		d.skew += 50 * time.Millisecond
		d.frame()
	}
	if _, ok := p.list.RowTop(0, u.th, gtx); ok {
		t.Fatal("the table did not scroll")
	}
	d.toolRelease(to)
	if p.drag.on || barLabels(u, 0)[0] == "B0" {
		t.Fatalf("drag %v, toolbar %q", p.drag.on, barLabels(u, 0)[:3])
	}
}
