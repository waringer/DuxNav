// Package widget contains DuxNav's custom-drawn widgets.
package widget

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
)

// DoubleClickTime is the maximum interval between the clicks of a double
// click. The application sets it from the operating system at start.
var DoubleClickTime = 500 * time.Millisecond

// Column describes one column of a ColumnList.
type Column struct {
	ID       string   // set by the owner to tell columns apart
	Title    string   // a name shown as it is
	Head     i18n.Msg // translated in place of Title
	Width    unit.Dp
	MinWidth unit.Dp
	Align    text.Alignment
	// Fill: the column takes what the columns leave of the list width and
	// so grows and shrinks with it, never below Width (one column at most).
	Fill bool
}

// title is the text of the header.
func (c *Column) title() string {
	if c.Head != "" {
		return i18n.T(c.Head)
	}
	return c.Title
}

// ListEventKind is the kind of a ListEvent.
type ListEventKind uint8

const (
	RowClicked   ListEventKind = iota // primary or secondary click on a row
	RowActivated                      // double click on a row
	SortClicked                       // click on a column header (Mods: modifiers held)
	RowRenamed                        // the rename editor was submitted (Text)
	RowDragged                        // a row was dragged (Secondary: with the right button)
	// RowSlowClick: a selected row's name was clicked and no second click
	// followed within the double click time (Explorer starts renaming).
	// The list does not know the selection: the owner checks that the row
	// is still the only selected one.
	RowSlowClick
	// BandChanged: a rubber band spans the rows Index (where it started)
	// to To; both may lie beyond the rows. Mods are those of the press.
	BandChanged
	// BandEnded: the rubber band was released (Index, To as above).
	BandEnded
	// HeaderMenu: a right click on the header (Index: the column, -1
	// right of the last one; Pos relative to the header).
	HeaderMenu
	// ColumnMoved: a column was dragged from Index to To; Columns (and
	// Sorts) are already reordered.
	ColumnMoved
	// ZoomWheel: Ctrl+wheel over the list; To is +1 to show more (wheel
	// up, larger items) or -1.
	ZoomWheel
	// EditCell: with CellNav the rename editor closed to edit column Col of
	// its row (Index) instead; Text is the text of the editor. Col may lie
	// outside the columns. To is -1 or +1 for ← at the start or → at the
	// end of the text, Move -1 or +1 for Shift+Tab or Tab; both are 0 for
	// a click on another cell of the row.
	EditCell
	// EditKey: a key of EditPass was pressed in the rename editor (Key),
	// which stays open; Text is its text.
	EditKey
	// RowDragMoved: with DragRows the pointer of a row drag (Index) moved
	// to Pos, or the list scrolled below it.
	RowDragMoved
	// RowDragEnded: with DragRows the row drag (Index) ended at Pos; Cancel
	// if it was cancelled.
	RowDragEnded
	// RowToggled: a primary press on the expander of row Index (Rows.Expander):
	// collapse or expand it. The press does nothing else.
	RowToggled
	// GroupClicked: a primary or secondary click on the header of group Index
	// (Groups), Text its label; reported at the release.
	GroupClicked
)

// ListEvent is reported by ColumnList.Update.
type ListEvent struct {
	Kind      ListEventKind
	Index     int             // row or column
	To        int             // BandChanged, BandEnded: the row under the pointer; ColumnMoved: the new column
	Mods      key.Modifiers   // RowClicked, RowActivated, BandChanged, BandEnded, SortClicked: modifiers held
	Secondary bool            // RowClicked: secondary (right) button
	Middle    bool            // RowClicked: middle button
	Extra     pointer.Buttons // RowClicked: mouse button 4 or 5 on a row (only with ExtraButtons)
	PerLine   int             // BandChanged, BandEnded: items per line (see ColumnList.PerLine)
	// Hit, for BandChanged and BandEnded, reports whether the band hits row
	// i of Span (NameOnly: it meets the icon or name; tiles with Groups:
	// their cell); nil: all rows from Index to To.
	// Valid only while the events of this frame are handled.
	Hit    func(i int) bool
	Span   [2]int    // the first and last row Hit is for, in any order
	Pos    f32.Point // RowClicked, RowActivated, RowSlowClick, RowDragged…: position relative to the rows
	Cancel bool      // RowDragEnded: the drag was cancelled
	Text   string    // RowRenamed: the new name; GroupClicked: the label
	Move   int       // RowRenamed: +1/-1 continues with the next/previous entry (Tab, arrows)
	Col    int       // EditCell: the column to edit next
	Key    key.Event // EditKey: the key
}

// Cell describes the content of one cell.
type Cell struct {
	Text   string
	Color  color.NRGBA
	Frame  bool // an accent frame: the cell is being edited by the owner
	Italic bool // placeholders of entries still to create
	// MarkBlanks draws the blanks at the start and the end of Text as
	// brackets (as ␣); see also Rows.MarkBlanks.
	MarkBlanks bool
	// MarkExt draws the blanks right before the extension of Text, the
	// name of a file, the same way; see also Rows.MarkExt.
	MarkExt bool
	bold    bool // in tips of other widgets; a list draws no bold cells
}

// ColumnList is a virtualized list with a header row. Columns can be
// resized by dragging the header borders, sorted by clicking a header and
// reordered by dragging a header.
type ColumnList struct {
	// Mode arranges the items: rows with columns, the names in columns
	// (ModeList) or tiles (the icon modes).
	Mode    Mode
	Columns []Column
	// Groups are the groups of the items in order, together all items; nil:
	// none. Only ModeDetails shows them. The owner sets them before Update
	// and Layout.
	Groups []RowGroup
	// Sorts are the sort levels shown in the header; a level whose column
	// is hidden is left out by the owner.
	Sorts []SortMark
	// FixedCols leading columns cannot be dragged; no column can be
	// dragged in front of them.
	FixedCols int
	// Band lets a primary drag outside the name column (or below the rows)
	// draw a rubber band instead of dragging the row.
	Band bool
	// DragRows reports a row drag beyond RowDragged: RowDragMoved while
	// the pointer moves and RowDragEnded at its end. Near the top or bottom
	// edge of the rows the list scrolls.
	DragRows bool
	// DragOut, with DragRows, takes rows elsewhere (out of the list): the
	// list does not scroll by the drag.
	DragOut bool
	// SecondaryNameOnly makes a right click in Details outside the name
	// column count as a click in the free area (no row).
	SecondaryNameOnly bool
	// NameOnly makes only the icon and the name of a row in Details its
	// target, not the whole row: a press beside them is on the free area,
	// the rubber band hits only rows whose icon or name it meets, and the
	// selection and cursor are drawn only there.
	NameOnly bool
	// ModActivate reports double clicks with Ctrl or Shift held too
	// (RowActivated with Mods); by default only without them.
	ModActivate bool
	// ExtraButtons reports the mouse buttons 4 and 5 as RowClicked with
	// Extra (Index -1 on the free area); by default they are ignored.
	ExtraButtons bool
	// FreeActivate reports a double click on the free area as
	// RowActivated with Index -1 (and Mods); its first click works as
	// usual.
	FreeActivate bool
	// EditPass are further keys the rename editor passes on (EditKey),
	// such as the keys of a panel; its own keys go first. Focus is
	// ignored.
	EditPass []key.Filter
	// EditCol is the column of the rename editor (default: the first).
	EditCol int
	// CellNav lets ← at the start and → at the end of the rename editor
	// (nothing selected), Tab, Shift+Tab and a click on another cell of
	// its row close it with EditCell, to edit another cell.
	CellNav bool
	// CompleteCol is the column whose rename editor offers completions
	// below it, -1 if none: the owner asks with RenameQuery and answers
	// with SetRenameCompletions. With the list open ↓ ↑ select, Tab (or →
	// on a selected one) takes one, Enter takes the selected one and
	// submits, Esc closes the list first; Ctrl+Space asks for it.
	CompleteCol int
	// SlowClick, if set, tells on which rows a click in any column may
	// become a slow click (RowSlowClick); by default on the name of a
	// selected row.
	SlowClick func(row int) bool
	// SlowWindow is how long after the previous click on the same row a
	// click may still become a slow click: 0 is no limit (a click on a
	// selected row will do), a negative value switches slow clicks off.
	// A slow click becomes RowSlowClick when no second click follows
	// within DoubleClickTime.
	SlowWindow time.Duration

	// TextTips shows a text that is cut off in full over its cell while the
	// pointer rests on it (ModeDetails in every column, ModeList). TipRoom
	// is the space the tips stay inside, relative to the list; empty: the
	// list itself.
	TextTips bool
	TipRoom  image.Rectangle

	// Wake asks for a frame after d (any goroutine): the end of the wait
	// for a slow click (see RowSlowClick) or for a tip (TextTips).
	Wake func(d time.Duration)

	list    widget.List
	rowsH   int // height of the rows area of the last layout, px
	headerH int // height of the header of the last layout, px
	band    rubberBand
	drag    edgeScroll // DragScroll
	rowTag  int
	rowH    int          // height of a row, px (Rows.IconSize included)
	groupH  int          // height of the header of a group, px
	textH   int          // height of a row with small icons, px: editor, tips, scroll steps
	width   int          // rows area of the last layout, px
	barW    int          // scrollbar width, px
	anchor  scrollAnchor // AnchorItem
	laidOut bool         // the list was laid out once (ItemTop)

	selected func(i int) bool // Rows.Selected of the last layout
	press    rowPress

	// Hover: the mouse over the rows and the item drawn under it.
	ptr     f32.Point // relative to the rows area, valid while ptrIn
	ptrIn   bool
	hov     int // item under the pointer plus one, 0 for none
	hovHead int // the same for the group whose header is under it
	tip     TextTip

	// NameOnly: the rows and theme of the last layout, to find the icon
	// and name of rows (also those not drawn), and the text widths of the
	// names measured so far (-1: not yet) for nameWKey.
	lastRows  Rows
	lastTheme *theme.Theme
	nameW     []int
	nameWKey  listWidthKey

	clickState  // double and slow clicks (columnlist_select.go)
	headerState // resizing, sorting and moving columns (columnlist_header.go)
	scrollState // wheel and horizontal scrolling (columnlist_scroll.go)
	renameState // the inline rename editor (columnlist_rename.go)
	gridState   // ModeList and the icon modes (listmode.go)
}

// NewColumnList creates a list with the given columns.
func NewColumnList(cols []Column) *ColumnList {
	c := &ColumnList{Columns: cols, CompleteCol: -1,
		gridState: gridState{groupedFirst: -1}, clickState: newClickState(), headerState: newHeaderState(), renameState: newRenameState()}
	c.list.Axis = layout.Vertical
	return c
}

// Tag is the event tag of the rows; it takes the keyboard focus on click.
func (c *ColumnList) Tag() event.Tag { return &c.rowTag }

// PageRows is the number of fully visible rows.
func (c *ColumnList) PageRows() int { return max(c.list.Position.Count-1, 1) }

// EnsureVisible scrolls minimally so that row (item) i is fully visible.
func (c *ColumnList) EnsureVisible(i int) {
	c.setMode(c.Mode)
	c.anchor.on = false // the cursor moved: it decides now
	line := c.lineOf(i)
	first := c.firstLineOf(i) // with the header of its group
	if view := c.mainLimit(); view > 0 && c.lineTop(line+1)-c.lineTop(first) > view {
		first = line // no room for both
	}
	p := &c.list.Position
	if view := c.mainLimit(); view > 0 {
		// By content px: only a line that is cut off scrolls, a line at
		// the bottom just as far as it ends at the edge. (By lines, the
		// last one shown always scrolled, also when all lines fit; the
		// next layout took it back, and the fill column lost the strip of
		// the scrollbar for a frame.)
		top := c.lineTop(p.First) + p.Offset
		switch lt, lb := c.lineTop(first), c.lineTop(line+1); {
		case lt < top:
			c.list.ScrollTo(first)
		case lb > top+view:
			to := max(lb-view, 0)
			if lb-lt > view {
				to = lt // higher than the view: its top
			}
			p.First = c.rowOf(to)
			p.Offset = to - c.lineTop(p.First)
			p.BeforeEnd = true
		}
		return
	}
	switch {
	case first < p.First || (first == p.First && p.Offset > 0):
		c.list.ScrollTo(first)
	case p.Count > 0 && line >= p.First+p.Count-1:
		p.First = line - p.Count + 2
		p.Offset = 0
		p.BeforeEnd = true
	}
}

// Update processes input and returns the events since the last frame.
// n is the number of rows.
func (c *ColumnList) Update(gtx layout.Context, n int) []ListEvent {
	c.setMode(c.Mode)
	var evs []ListEvent
	c.editorPresses(gtx)
	// Polled always: the list gets events only once its tag was polled.
	// A press on it reaches neither the rows nor NotePress: the editor
	// stays open and keeps the focus.
	if i, picked := c.comp.Clicks(gtx); picked && c.completing() {
		c.takeCompletion(i)
	}
	evs = c.rowPointerEvents(gtx, n, evs)
	evs = c.autoScroll(gtx, evs)
	evs = c.dragRowsScroll(gtx, evs)
	evs = c.slowClickDue(gtx, evs)
	evs = c.headerEvents(gtx, evs)
	c.moveScroll(gtx)
	evs = c.updateEditor(gtx, evs)
	evs = c.wheelEvents(gtx, evs)
	return c.hscrollEvents(gtx, evs)
}

// Rows describes the content of a ColumnList for one frame.
type Rows struct {
	N        int
	Cursor   int  // row with the cursor frame, -1 for none
	Focused  bool // the list has the keyboard focus (bright cursor frame)
	Inactive bool // the lister is not the active one (muted selection)
	Selected func(i int) bool
	Cell     func(i, j int) Cell
	// Content changes whenever the items change; ModeList measures the
	// names again then.
	Content uint64
	// MarkBlanks and MarkExt are whether names come with Cell.MarkBlanks
	// and Cell.MarkExt; their widths are measured again when one changes.
	MarkBlanks bool
	MarkExt    bool
	// Icon returns the icon of row i at px×px pixels. With Icon set the
	// first column reserves a slot for it.
	Icon func(i, px int) Icon
	// IconSize is the size of the icons in ModeDetails, 0 for that of the
	// theme. Larger ones make all rows higher.
	IconSize unit.Dp
	// IconHeight returns the height of the picture of row i in a px×px
	// icon (1..px), as far as it is known, without asking for anything
	// (nil: px for all). The rows of tiles are as high as their highest
	// picture, which stands at the bottom of them. IconHeightVer changes
	// whenever a height may have changed.
	IconHeight    func(i, px int) int
	IconHeightVer uint64
	// Indent returns the level of row i (nil: all 0); the first column
	// moves its icon and text right by an icon slot per level.
	Indent func(i int) int
	// NoIcon reports that row i keeps no icon slot (nil: all keep one,
	// with Icon); its text starts at its indent.
	NoIcon func(i int) bool
	// Expander returns the expander of row i (nil: none). With Expander set
	// every row keeps a slot for it in the first column at its indent; icon
	// and text follow the slot. A primary press on it reports RowToggled.
	Expander func(i int) Expander
	// NoTips hides the tips of TextTips: something covers the list.
	NoTips bool
}

// Layout draws header and rows.
func (c *ColumnList) Layout(gtx layout.Context, th *theme.Theme, rows Rows) layout.Dimensions {
	dims := c.layout(gtx, th, rows)
	c.groupedFirst = -1
	if c.grouped() {
		c.groupedFirst, _ = c.VisibleRows()
	}
	c.layoutTextTip(gtx, th, rows)
	// The vertical wheel goes to the list itself, before the scrolling list
	// sees it: it scrolls the lines (also those of ModeList, which scroll
	// sideways) and reports Ctrl+wheel.
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &c.wheelTag)
	area.Pop()
	pass.Pop()
	return dims
}

// rowIconPad is the space above and below the icons of Rows.IconSize.
const rowIconPad unit.Dp = 2

// setRowHeight sets the heights of the rows for this layout. If the rows
// get higher or lower, the first one on screen stays there; a rubber band,
// whose start is in px, ends.
func (c *ColumnList) setRowHeight(gtx layout.Context, th *theme.Theme, rows Rows) {
	c.textH = gtx.Dp(th.RowHeight)
	c.groupH = c.textH + gtx.Dp(groupHeadPad)
	h := c.textH
	if c.Mode == ModeDetails && rows.IconSize > 0 {
		h = max(h, gtx.Dp(rows.IconSize)+2*gtx.Dp(rowIconPad))
	}
	if c.rowH > 0 && h != c.rowH && c.Mode == ModeDetails {
		c.band = rubberBand{}
		if !c.anchor.on {
			c.list.Position.Offset = min(c.list.Position.Offset, h-1)
		}
	}
	c.rowH = h
}

// textTop is where the line of text starts in a row, px: it stands in the
// middle of a row made higher by its icon.
func (c *ColumnList) textTop() int { return (c.rowH - c.textH) / 2 }

func (c *ColumnList) layout(gtx layout.Context, th *theme.Theme, rows Rows) layout.Dimensions {
	c.setMode(c.Mode)
	c.setRowHeight(gtx, th, rows)
	c.selected = rows.Selected
	c.focused = rows.Focused
	c.lastRows, c.lastTheme = rows, th
	// The hover as of the last layout; if drawing moved the items (the
	// wheel scrolls in the layout), the next frame draws the new one.
	c.hov = c.hoverAt(gtx, rows.N) + 1
	c.hovHead = c.hoverHeadAt() + 1
	defer func() {
		if h, g := c.hoverAt(gtx, rows.N)+1, c.hoverHeadAt()+1; h != c.hov || g != c.hovHead {
			c.hov, c.hovHead = h, g
			gtx.Execute(op.InvalidateCmd{})
		}
	}()
	if gtx.Metric.PxPerDp > 0 {
		c.dpPerPx = 1 / gtx.Metric.PxPerDp
	}
	for _, j := range c.fitCols {
		if j < len(c.Columns) {
			c.fit(gtx, th, rows, j)
		}
	}
	c.fitCols = c.fitCols[:0]
	c.updateFill(gtx)
	c.contentW = 0
	for j := range c.Columns {
		c.contentW += c.colPx(gtx, j)
	}
	c.viewW = gtx.Constraints.Max.X
	c.setScrollX(c.scrollX) // the list or the columns may have changed size
	// Parent area of everything: horizontal wheel events that the list
	// (vertical only) leaves over arrive here.
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	defer area.Pop()
	event.Op(gtx.Ops, &c.scrollTag)
	c.hbar = image.Rectangle{}
	if c.Mode != ModeDetails {
		c.headerH = 0
		return c.layoutRows(gtx, th, rows)
	}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return c.layoutHeader(gtx, th) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return c.layoutRows(gtx, th, rows) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if c.contentW <= c.viewW {
				return layout.Dimensions{}
			}
			return c.layoutHBar(gtx, th)
		}),
	)
	// The scrollbar is the last child, at the bottom.
	c.hbar = c.hbar.Add(image.Pt(0, dims.Size.Y-c.hbar.Dy()))
	return dims
}
