package ui

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
)

// hoverOpenDelay is how long a drag rests on a collapsed tree node or a
// background tab before the node expands or the tab is selected.
var hoverOpenDelay = 800 * time.Millisecond

// hoverTarget is what a drag rests on: a tree node or a tab.
type hoverTarget struct {
	node      string // path of a collapsed tree node
	pane, tab int    // a background tab; tab -1 if none
}

// dragHoverState follows a drag over the window (UI goroutine).
type dragHoverState struct {
	at     image.Point // pointer in window coordinates
	active bool        // a drag is over the window
	alt    bool        // Alt is held during it (the toolbars take a drop)
	target hoverTarget
	since  time.Time // when target was entered
	timer  *time.Timer
}

// setDragOver records the pointer of a drag over the window, or its end.
func (u *Window) setDragOver(p image.Point, active bool) {
	h := &u.hover
	h.at, h.active = p, active
	if !active {
		u.links.reset()
	}
	u.invalidate()
}

// dragHover scrolls the list or tree under a drag near its edge and
// expands a tree node or selects a tab the drag rests on. Called each
// frame after the drop map is built.
func (u *Window) dragHover(gtx layout.Context) {
	h := &u.hover
	scrolling := false
	pt := h.at
	for i := range u.ws.Panes {
		if !u.ws.Visible(i) {
			continue
		}
		p := u.pane(i)
		list := p.pv.listRect.Add(u.paneOrigin[i])
		if h.active && pt.In(list) {
			scrolling = p.tv.list.DragScroll(gtx.Now, f32.Pt(float32(pt.X-list.Min.X), float32(pt.Y-list.Min.Y))) || scrolling
		} else {
			p.tv.list.StopDragScroll()
		}
	}
	treeArea := image.Rectangle{}
	if u.treeVisible() {
		treeArea = image.Rect(0, u.treeRowsTop(), u.tree.split.BarPos(), gtx.Constraints.Max.Y-u.barBottom)
		if h.active && pt.In(treeArea) {
			scrolling = u.tree.view.DragScroll(gtx.Now, float32(pt.Y-u.treeRowsTop())) || scrolling
		} else {
			u.tree.view.StopDragScroll()
		}
	}

	t := hoverTarget{tab: -1}
	if h.active {
		t = u.hoverTargetAt(pt, treeArea)
	}
	if t != h.target {
		h.target, h.since = t, gtx.Now
	}
	wait := time.Duration(0)
	if t.node != "" || t.tab >= 0 {
		if left := hoverOpenDelay - gtx.Now.Sub(h.since); left > 0 {
			wait = left
		} else {
			u.hoverOpen(t)
			h.target = hoverTarget{tab: -1}
		}
	}
	switch {
	case scrolling:
		u.wakeIn(16 * time.Millisecond)
	case wait > 0:
		u.wakeIn(wait)
	}
}

// hoverTargetAt returns what at p can open on a resting drag: a collapsed,
// expandable tree node or a background tab.
func (u *Window) hoverTargetAt(p image.Point, treeArea image.Rectangle) hoverTarget {
	if p.In(treeArea) {
		tm := u.tree.model
		if i := u.tree.view.RowAt(float32(p.Y-u.treeRowsTop()), tm.Len()); i >= 0 {
			if n := tm.Node(i); n.Expandable() && !n.Expanded {
				return hoverTarget{node: n.Path + "\x00" + n.Label, tab: -1}
			}
		}
		return hoverTarget{tab: -1}
	}
	for i := range u.ws.Panes {
		if !u.ws.Visible(i) {
			continue
		}
		pv := u.pane(i).pv
		tabs := pv.tabsRect.Add(u.paneOrigin[i])
		if !p.In(tabs) {
			continue
		}
		for k := range u.ws.Panes[i].Tabs {
			if k != u.ws.Panes[i].Current && p.In(pv.tabs.TabRect(k).Add(tabs.Min)) {
				return hoverTarget{pane: i, tab: k}
			}
		}
	}
	return hoverTarget{tab: -1}
}

// hoverOpen expands the tree node or selects the tab of t.
func (u *Window) hoverOpen(t hoverTarget) {
	if t.tab >= 0 {
		u.ws.SelectTab(t.pane, t.tab)
		return
	}
	tm := u.tree.model
	for i := range tm.Len() {
		if n := tm.Node(i); n.Path+"\x00"+n.Label == t.node {
			if n.Expandable() && !n.Expanded {
				tm.Expand(n)
			}
			return
		}
	}
}

// wakeIn asks for a frame after d; a pending request is replaced.
func (u *Window) wakeIn(d time.Duration) {
	h := &u.hover
	if h.timer != nil {
		h.timer.Stop()
	}
	// A timer, not InvalidateCmd{At}: that one replays input events.
	h.timer = time.AfterFunc(d, u.invalidate)
}
