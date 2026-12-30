package ui

import (
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/widget"
)

// below returns the window position two rows below the last row of list l,
// whose rows start at window y top and x left: the free area.
func (d *uiDriver) below(l *widget.ColumnList, n int, left, top float32) f32.Point {
	d.t.Helper()
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	y, ok := l.RowTop(n-1, d.u.th, gtx)
	if !ok {
		d.t.Fatalf("row %d not visible", n-1)
	}
	return f32.Pt(left+100, top+float32(y)+2.5*float32(d.u.th.RowHeight))
}

// A right click on the free area of the page Keyboard offers Add alone,
// for the list, not for the area of the cursor row.
func TestKeyFreeMenu(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1, "tree": {"Ctrl+Q": "Go UP"}}`)
	u, p := d.u, &d.u.keyPanel
	d.openPanel()
	d.typeText("ctrl+q")
	d.settleFocus()
	d.cursorTo("Tree", "Ctrl+Q", keySrcFile)
	at := d.below(p.list, len(p.shown), tableLeft(u), tableTop(u, 0)+float32(u.th.RowHeight))
	d.clickMods(at, 0, true)
	d.frame()
	if !u.menu.IsOpen() || !slices.Equal(d.openLabels(), []string{"Add"}) {
		t.Fatalf("menu %v %q", u.menu.IsOpen(), d.openLabels())
	}
	d.choose(0, "Add")
	if p.mode != keyCapture || !p.adding || p.target.area != "List" || p.target.sec != "list" {
		t.Fatalf("Add: mode %v, adding %v, target %+v", p.mode, p.adding, p.target)
	}
}

// On the page Mouse, Add from the free area opens the targets at the
// click with none chosen.
func TestMouseFreeMenu(t *testing.T) {
	d := keyPanelDriver(t, `{"version": 1}`)
	u, p := d.u, &d.u.keyPanel
	d.toMouse()
	d.typeText("zzz-no-such-row")
	d.settleFocus()
	at := f32.Pt(tableLeft(u)+100, tableTop(u, 0)+3*float32(u.th.RowHeight))
	if len(p.shown) != 0 {
		t.Fatalf("filter left %d rows", len(p.shown))
	}
	d.clickMods(at, 0, true)
	d.frame()
	if !u.menu.IsOpen() || !slices.Equal(d.openLabels(), []string{"Add"}) {
		t.Fatalf("menu %v %q", u.menu.IsOpen(), d.openLabels())
	}
	d.choose(0, "Add")
	if !u.menu.IsOpen() || !d.menuHas(english(mouseTargets[0].label)) || !d.menuAt(at.Round()) {
		t.Fatalf("targets: open %v, %q", u.menu.IsOpen(), d.openLabels())
	}
	if u.menu.Menu(0).Preselect != 0 {
		t.Errorf("target %d chosen", u.menu.Menu(0).Preselect)
	}
}

// A right click on the free area of the page Toolbars offers New, at the
// end, and the command list; the cursor stays.
func TestToolFreeMenu(t *testing.T) {
	d := toolPanelDriver(t, `{"version": 1, "toolbars": [
		{"name": "A", "buttons": [{"text": "Copy", "command": "Copy"}]},
		{"name": "B", "buttons": [{"text": "Move", "command": "Move"}]}
	]}`)
	u, p := d.u, &d.u.toolPanel
	d.openToolPanel()
	d.toolCursorTo("Copy")
	free := func() {
		t.Helper()
		pt := d.toolRowPoint(len(p.shown) - 1)
		pt.Y += 2.5 * float32(u.th.RowHeight)
		d.clickMods(pt, 0, true)
		d.frame()
		if !u.menu.IsOpen() || !slices.Equal(d.openLabels(), []string{"New", "-", "Reset all toolbars…", "-", "Collapse all", "Expand all", "-", "Commands"}) {
			t.Fatalf("menu %v %q", u.menu.IsOpen(), d.openLabels())
		}
		if s := cursorSig(u); s != "1 Button Copy" {
			t.Fatalf("cursor moved to %q", s)
		}
		d.choose(0, "New")
	}
	free()
	if !d.menuItem(1, "Item").Disabled {
		t.Error("Item from the free area")
	}
	d.choose(1, "Button")
	if i := slices.Index(shownSigs(u), "1 Button (new)"); i != len(p.shown)-1 || shownSigs(u)[i-1] != "1 Button Move" {
		t.Fatalf("rows %q", shownSigs(u))
	}
	u.cancelDraftOf(p)
	p.edit.on = false
	d.frame()

	d.toolCursorTo("Copy")
	free()
	d.choose(1, "Toolbar")
	if s := shownSigs(u); s[len(s)-1] != "0 Toolbar (new)" {
		t.Fatalf("rows %q", s)
	}
}

// Without toolbars, only a toolbar can be added from the free area.
func TestToolFreeMenuEmpty(t *testing.T) {
	d := toolPanelDriver(t, `{"version": 1, "toolbars": []}`)
	u, p := d.u, &d.u.toolPanel
	d.openToolPanel()
	if len(p.shown) != 0 {
		t.Fatalf("rows %q", shownSigs(u))
	}
	d.clickMods(f32.Pt(float32(p.origin.X)+100, float32(p.origin.Y+p.tableY)+3*float32(u.th.RowHeight)), 0, true)
	d.frame()
	d.choose(0, "New")
	for _, it := range u.menu.Menu(1).Items {
		if it.Separator || it.Label == "Default toolbar" {
			continue // TestToolbarRestore
		}
		if dis := it.Label != "Toolbar"; it.Disabled != dis {
			t.Errorf("%s disabled %v", it.Label, it.Disabled)
		}
	}
	d.choose(1, "Toolbar")
	if s := shownSigs(u); len(s) != 1 || s[0] != "0 Toolbar (new)" {
		t.Fatalf("rows %q", s)
	}
}

// On the page Context menu, New from the free area adds a top entry after
// the last, a submenu too.
func TestCtxFreeMenu(t *testing.T) {
	d := ctxPageDriver(t, `{"version": 1, "entries": [
		{"text": "One", "command": "Copy"},
		{"text": "Sub", "menu": [{"text": "Two", "command": "Move"}]}
	]}`)
	u, p := d.u, &d.u.ctxPanel
	k := slices.IndexFunc(p.shown, func(i int) bool { return p.rows[i].label() == "One" })
	p.setCursor(k)
	d.frame()
	pt := d.toolRowPoint(len(p.shown) - 1)
	pt.Y += 2.5 * float32(u.th.RowHeight)
	d.clickMods(pt, 0, true)
	d.frame()
	d.choose(0, "New")
	d.choose(1, "Item")
	r := p.rows[p.shown[len(p.shown)-1]]
	if r.depth != 0 || r.button != 2 || len(r.item) != 0 {
		t.Fatalf("new row %+v, rows %d", r, len(p.shown))
	}
}

// openLabels returns the labels of the first level of the open menu, nil
// if none is open.
func (d *uiDriver) openLabels() []string {
	if !d.u.menu.IsOpen() {
		return nil
	}
	return d.menuLabels(0)
}
