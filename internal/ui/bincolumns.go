package ui

import (
	"slices"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// sharedView is the view of a kind of virtual location (the recycle bin,
// search results), shared by all tabs that show one and kept in the
// session: its columns and its sort. gen counts the changes of cols.
type sharedView struct {
	cols []widget.Column
	gen  int
	sort app.SortSpec // the listers' VirtualSort of the kind
}

// binView is the shared view of the recycle bin and what its icon knows.
type binView struct {
	sharedView

	changes int64 // changes of the content seen, for the icon (binwatch.go)
	shown   int64 // the changes value whose icon has loaded last
	hangs   bool  // a call for the items hangs (binHangs)
}

// sharedViewOf returns the shared view of the location path, nil for
// folders.
func (u *Window) sharedViewOf(path string) *sharedView {
	switch colKind(path) {
	case app.KindBin:
		return &u.bin.sharedView
	case app.KindSearch:
		return &u.search
	case app.KindDrives:
		return &u.drives
	}
	return nil
}

// syncBinColumns gives the list of tv the shared columns of the virtual
// location l shows (recycle bin, search results), and the tab's own
// columns back when l leaves it. A change of the columns in one tab there
// (width, shown, reset) goes to all tabs showing that kind.
func (u *Window) syncBinColumns(l *app.Lister, tv *tabView) {
	sv := u.sharedViewOf(l.Path)
	switch {
	case sv == nil:
		if tv.shared != nil {
			tv.list.Columns, tv.ownCols, tv.shared = tv.ownCols, nil, nil
		}
		return
	case tv.shared == nil:
		tv.ownCols = tv.list.Columns
	case tv.shared != sv: // from one kind to another
	case tv.sharedGen == sv.gen && !slices.Equal(tv.list.Columns, sv.cols):
		sv.cols = slices.Clone(tv.list.Columns) // changed in this tab
		sv.gen++
		tv.sharedGen = sv.gen
		return
	case tv.sharedGen == sv.gen:
		return
	}
	tv.shared = sv
	tv.list.Columns, tv.sharedGen = slices.Clone(sv.cols), sv.gen
}

// tabColumnsOf returns the tab's own columns of l, also while it shows a
// virtual location (for the session and for tabs opened from it).
func (u *Window) tabColumnsOf(l *app.Lister) []widget.Column {
	tv := u.view(l)
	if tv.shared != nil {
		return tv.ownCols
	}
	return tv.list.Columns
}

// newBinView is the recycle bin's view without a session: its default
// columns, the most recently deleted first.
func newBinView() binView {
	return binView{sharedView: sharedView{cols: defaultColumnsIn(app.KindBin), sort: app.SortSpec{Key: app.ByDeleted, Desc: true}}}
}

// newSearchView is the view of search results without a session: its
// default columns, sorted by folder (and so by name in each).
func newSearchView() sharedView {
	return sharedView{cols: defaultColumnsIn(app.KindSearch), sort: app.SortSpec{Key: app.ByFolder}}
}

// newDrivesView is the view of ThisPC without a session: its default
// columns, sorted by name (the drive letters).
func newDrivesView() sharedView {
	return sharedView{cols: defaultColumnsIn(app.KindDrives)}
}
