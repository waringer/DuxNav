package ui

import (
	"image"

	"gioui.org/layout"
)

// tipsBlocked reports whether the list of pane p shows no cut names in full:
// the tips lie on top of everything, so not while something covers the list
// or files are dragged over the window.
func (u *Window) tipsBlocked(p paneParts) bool {
	return u.navTipsBlocked() || p.tv.ask.dlg.IsOpen() ||
		p.l.Missing || !p.tv.loading.box.Empty()
}

// navTipsBlocked is tipsBlocked for the tree and the tabs, which only
// menus and dialogs of the window cover.
func (u *Window) navTipsBlocked() bool {
	return u.menu.IsOpen() || u.dlg.IsOpen() || u.hover.active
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
