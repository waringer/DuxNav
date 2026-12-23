package ui

import (
	"image"

	"gioui.org/layout"
)

// tipsBlocked reports whether the list of pane p shows no cut names in full:
// the tips lie on top of everything, so not while something covers the list
// or files are dragged over the window.
func (u *Window) tipsBlocked(p paneParts) bool {
	return u.navTipsBlocked() || p.l.Missing || !p.tv.loading.box.Empty()
}

// navTipsBlocked is tipsBlocked for the tree and the tabs. Any tip may reach
// over the listers, so none shows while one of them asks something or
// suggests paths.
func (u *Window) navTipsBlocked() bool {
	if u.menu.IsOpen() || u.dlg.IsOpen() || u.hover.active {
		return true
	}
	if u.panelShown() {
		return false // in place of the listers
	}
	for i := range u.ws.Panes {
		if !u.ws.Visible(i) {
			continue
		}
		tv := u.pane(i).tv
		if s, _ := tv.crumb.Field().Suggestions(); len(s) > 0 || tv.ask.dlg.IsOpen() {
			return true
		}
	}
	return false
}

// setTipRooms lets the tips of the visible lists, their tabs and the tree
// reach over the whole window. It runs once the panes have their origins,
// for the next frame.
func (u *Window) setTipRooms(gtx layout.Context) {
	win := image.Rectangle{Max: gtx.Constraints.Max}
	u.tree.view.TipRoom = win.Sub(image.Pt(0, u.treeRowsTop()))
	if u.panelShown() {
		return
	}
	for i := range u.ws.Panes {
		if !u.ws.Visible(i) {
			continue
		}
		p := u.pane(i)
		p.tv.list.TipRoom = win.Sub(u.paneOrigin[i].Add(p.pv.listRect.Min))
		p.pv.tabs.TipRoom = win.Sub(u.paneOrigin[i].Add(p.pv.tabsRect.Min))
	}
}
