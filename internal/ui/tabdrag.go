package ui

import (
	"image"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/waringer/DuxNav/internal/ui/widget"
)

// tabDrag is a tab dragged out of its bar, maybe to the other lister. The
// tab bars report it while the panes are laid out, before their origins are
// known; finishTabDrag works it out after the layout.
type tabDrag struct {
	active    bool
	cancelled bool // Esc: the rest of the drag does nothing
	pane, tab int
	rel       f32.Point   // pointer relative to the tab bar of pane
	at        image.Point // pointer in window coordinates (finishTabDrag)
	end       *widget.TabEvent
	// The insertion mark for the next frame: before tab insertAt of the
	// bar of pane insertPane (-1: none).
	insertPane, insertAt int
}

// tabDragTarget returns where a tab of pane src dropped at pt (window
// coordinates) goes: the other pane (shown beside it) and the position in
// its tabs, and whether pt is over its tab bar.
func (u *Window) tabDragTarget(src int, pt image.Point) (to, at int, onBar, ok bool) {
	ws := u.ws
	if !ws.Both() {
		return 0, 0, false, false
	}
	to = 1 - src
	pv := &u.panes[to]
	org := u.paneOrigin[to]
	if !pt.In(image.Rectangle{Max: pv.size}.Add(org)) {
		return 0, 0, false, false
	}
	if bar := pv.tabsRect.Add(org); pt.In(bar) {
		return to, pv.tabs.InsertAt(pt.X - bar.Min.X), true, true
	}
	return to, ws.Panes[to].Current + 1, false, true
}

func (u *Window) tabDragMove(p paneParts, ev widget.TabEvent) {
	d := &u.tabDrag
	if d.cancelled {
		return
	}
	d.active, d.pane, d.tab, d.rel = ev.Out, p.idx, ev.Index, ev.Pos
}

func (u *Window) tabDragEnd(p paneParts, ev widget.TabEvent) {
	d := &u.tabDrag
	d.pane, d.tab, d.rel = p.idx, ev.Index, ev.Pos
	d.end = &ev
}

// finishTabDrag runs after the panes are laid out: it places the dragged
// tab in window coordinates and, at the end of the drag, moves (copies with
// Ctrl, or if it is the last one) the tab to the other lister when it was
// dropped there.
func (u *Window) finishTabDrag() {
	d := &u.tabDrag
	d.insertPane, d.insertAt = -1, -1
	if !d.active && d.end == nil {
		if !d.cancelled {
			*d = tabDrag{insertPane: -1, insertAt: -1}
		}
		return
	}
	d.at = image.Pt(int(d.rel.X), int(d.rel.Y)).Add(u.panes[d.pane].tabsRect.Min).Add(u.paneOrigin[d.pane])
	to, at, onBar, ok := u.tabDragTarget(d.pane, d.at)
	ev := d.end
	if ev == nil {
		if ok && onBar {
			d.insertPane, d.insertAt = to, at
		}
		return
	}
	cancelled := d.cancelled || ev.Cancelled
	pane := d.pane
	*d = tabDrag{insertPane: -1, insertAt: -1}
	src := u.ws.Panes[pane]
	if cancelled || !ev.Out || !ok || ev.Index < 0 || ev.Index >= len(src.Tabs) {
		return
	}
	if ev.Mods.Contain(key.ModShortcut) || len(src.Tabs) == 1 {
		l := src.Tabs[ev.Index]
		nl := u.addTab(to, l.Path, at-1, true, l)
		if at == 0 {
			u.ws.MoveTab(to, u.ws.Panes[to].Index(nl), 0)
		}
		u.ws.SetActive(to)
	} else {
		u.ws.MoveTabToPane(pane, ev.Index, to, at)
	}
	u.focusList = true
}

// cancelTabDrag ends a tab drag without effect (Esc); it reports whether
// one was going on.
func (u *Window) cancelTabDrag() bool {
	if !u.tabDrag.active {
		return false
	}
	u.tabDrag = tabDrag{cancelled: true, insertPane: -1, insertAt: -1}
	return true
}

// tabDragInsert returns where the insertion mark of the tab bar of pane i
// goes while a tab is dragged over it, -1 for none.
func (u *Window) tabDragInsert(i int) int {
	if d := u.tabDrag; d.active && d.insertPane == i {
		return d.insertAt
	}
	return -1
}

// layoutTabGhost draws the dragged tab at the pointer while it is outside
// its bar.
func (u *Window) layoutTabGhost(gtx layout.Context) {
	d := u.tabDrag
	if !d.active {
		return
	}
	tabs := u.ws.Panes[d.pane].Tabs
	if d.tab < 0 || d.tab >= len(tabs) {
		return
	}
	l := tabs[d.tab]
	it := u.tabItem(gtx, l)
	off := gtx.Dp(12)
	st := op.Offset(d.at.Add(image.Pt(off, off))).Push(gtx.Ops)
	o := paint.PushOpacity(gtx.Ops, 0.85)
	widget.LayoutTabGhost(gtx, u.th, it, tabCloseMode(u.settings.Tabs))
	o.Pop()
	st.Pop()
}
