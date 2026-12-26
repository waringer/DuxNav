package widget

import (
	"image"
	"slices"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// clickState tracks clicks on the rows for double clicks, double clicks on
// the free area (FreeActivate) and slow clicks (RowSlowClick).
type clickState struct {
	lastClickRow  int
	lastClickTime time.Duration
	lastFreeTime  time.Duration // the last primary press on the free area, 0: none

	focused  bool // the rows had the focus in the last frame
	slowCand int  // row of a press that may become a slow click, -1 if none
	slowRow  int  // row waiting for the double click time to pass, -1 if none
	slowDue  time.Time
	slowWake bool      // Wake was called for slowDue
	slowPos  f32.Point // position of the press of slowCand
}

func newClickState() clickState {
	return clickState{lastClickRow: -1, slowCand: -1, slowRow: -1}
}

// rowPress is a primary or secondary press on the rows until its release.
type rowPress struct {
	active    bool
	row       int // -1: the free area below the rows
	pos       f32.Point
	secondary bool
	dragged   bool
	cur       f32.Point // the pointer of a row drag (DragRows)
	bandable  bool      // a drag draws a rubber band (see ColumnList.Band)
	mods      key.Modifiers
	// deferred is reported at the release unless the row was dragged: a
	// right click, a click on the header of a group, a plain click on a
	// selected row (which keeps a multiple selection for dragging, as in
	// Explorer), or a click that may start a rubber band.
	deferred *ListEvent
}

// rubberBand is a rubber band selection in progress.
type rubberBand struct {
	active   bool
	y0       int     // start, px from the top of the content
	x0       float32 // start, px from the left of the content
	cur      f32.Point
	from, to int     // rows last reported
	none     bool    // they were none: only headers of groups
	curX     float32 // the pointer x last reported (NameOnly)
	mods     key.Modifiers
	scroll   edgeScroll
}

// dragSlop is how far the pointer moves before a press becomes a drag.
const dragSlop unit.Dp = 4

// Banding reports whether a rubber band is being drawn.
func (c *ColumnList) Banding() bool { return c.band.active }

// contentMain returns the content coordinate along the scroll axis of v
// (relative to the rows area).
func (c *ColumnList) contentMain(v float32) int {
	return c.lineTop(c.list.Position.First) + c.list.Position.Offset + int(v)
}

// bandEvent reports the rows of the band if they changed (or always).
func (c *ColumnList) bandEvent(gtx layout.Context, evs []ListEvent, kind ListEventKind, always bool) []ListEvent {
	b := &c.band
	from := c.itemOfContent(b.y0, b.x0)
	to := c.itemOfContent(c.contentMain(c.mainOf(b.cur)), c.crossOf(b.cur))
	none := false // only headers of groups
	tiles := c.grouped() && c.Mode.Tiles()
	if c.grouped() && !tiles {
		from, to, none = c.bandRows(b.y0, c.contentMain(b.cur.Y))
	}
	nameOnly := c.nameOnly()
	if !always && from == b.from && to == b.to && none == b.none && (!nameOnly || b.cur.X == b.curX) {
		return evs
	}
	b.from, b.to, b.none, b.curX = from, to, none, b.cur.X
	ev := ListEvent{Kind: kind, Index: from, To: to, Mods: b.mods, PerLine: c.PerLine(), Span: [2]int{from, to}}
	switch {
	case tiles:
		c.tileBand(&ev, from, to)
	case none:
		ev.Hit = func(int) bool { return false }
	case nameOnly:
		x0 := int(b.x0)
		x1 := int(b.cur.X) + c.scrollX
		lo, hi := min(x0, x1), max(x0, x1)
		ev.Hit = func(i int) bool {
			l, r := c.nameHandle(gtx, i)
			return l < r && lo < r && hi >= l
		}
	}
	return append(evs, ev)
}

// nameOnly reports whether only icon and name are the target of a row
// (NameOnly in ModeDetails).
func (c *ColumnList) nameOnly() bool { return c.NameOnly && c.Mode == ModeDetails }

// nameHandle returns the left and right edge of the icon and name of row i
// in the first column, content px (as x+scrollX), as of the last layout;
// both 0 if the row is unknown. The name ends with its padding and at the
// column edge.
func (c *ColumnList) nameHandle(gtx layout.Context, i int) (l, r int) {
	rows, th := c.lastRows, c.lastTheme
	if th == nil || rows.Cell == nil || i < 0 || i >= rows.N || len(c.Columns) == 0 {
		return 0, 0
	}
	if key := (listWidthKey{rows.Content, rows.N, gtx.Metric.PxPerDp, th.TextSize, th.Face, rows.MarkBlanks, rows.MarkExt}); key != c.nameWKey || len(c.nameW) != rows.N {
		c.nameWKey = key
		c.nameW = slices.Grow(c.nameW[:0], rows.N)[:rows.N]
		for k := range c.nameW {
			c.nameW[k] = -1
		}
	}
	if c.nameW[i] < 0 {
		s, _ := rows.Cell(i, 0).shown()
		c.nameW[i] = th.TextWidth(gtx, s)
	}
	colW := c.colPx(gtx, 0)
	l, _ = rows.nameSlot(gtx, th, i)
	return min(l, colW), min(rows.TextX(gtx, th, i)+c.nameW[i], colW)
}

// onNameHandle reports whether x (relative to the rows) lies on the icon
// or name of row i.
func (c *ColumnList) onNameHandle(gtx layout.Context, i int, x float32) bool {
	l, r := c.nameHandle(gtx, i)
	cx := int(x) + c.scrollX
	return cx >= l && cx < r
}

// layoutBand draws the rubber band over the rows, left of the scrollbar.
func (c *ColumnList) layoutBand(gtx layout.Context, th *theme.Theme) {
	b := &c.band
	if !b.active {
		return
	}
	top := c.contentMain(0)
	start := image.Pt(int(b.x0), b.y0-top)
	if c.Mode == ModeDetails {
		start.X -= c.scrollX
	}
	area := image.Rect(0, 0, c.width-c.barW, c.rowsH)
	if c.Mode == ModeList {
		start = image.Pt(b.y0-top, int(b.x0))
		area = image.Rect(0, 0, c.width, c.rowsH-c.barW)
	}
	r := image.Rectangle{Min: start, Max: image.Pt(int(b.cur.X), int(b.cur.Y))}.Canon()
	r = r.Intersect(area)
	if r.Empty() {
		return
	}
	fill := th.Accent
	fill.A = 0x38
	st := op.Offset(r.Min).Push(gtx.Ops)
	theme.Fill(gtx, fill, r.Size())
	theme.Frame(gtx, th.Accent, r.Size(), max(gtx.Dp(1), 1))
	st.Pop()
}

// rowPointerEvents handles the pointer over the rows: the hover, presses
// (clicks, double and slow clicks), row drags and the rubber band.
func (c *ColumnList) rowPointerEvents(gtx layout.Context, n int, evs []ListEvent) []ListEvent {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &c.rowTag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Move | pointer.Enter | pointer.Leave})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Move, pointer.Enter:
			if pe.Source == pointer.Mouse {
				c.ptr, c.ptrIn = pe.Position, true
			}
		case pointer.Leave:
			c.ptrIn = false
		case pointer.Drag:
			evs = c.rowDrag(gtx, pe, n, evs)
		case pointer.Release:
			evs = c.rowRelease(gtx, pe, evs)
		case pointer.Cancel:
			evs = c.rowCancel(gtx, evs)
		default: // a press
			c.tip.Hush()
			evs = c.rowPress(gtx, pe, n, evs)
		}
	}
	return evs
}

// rowDrag moves the rubber band, starts it or a row drag beyond dragSlop
// and reports the pointer of a row drag (DragRows).
func (c *ColumnList) rowDrag(gtx layout.Context, pe pointer.Event, n int, evs []ListEvent) []ListEvent {
	c.ptr = pe.Position
	p := &c.press
	if c.band.active {
		c.band.cur = pe.Position
		return c.bandEvent(gtx, evs, BandChanged, false)
	}
	if p.active && !p.dragged && p.bandable {
		d := pe.Position.Sub(p.pos)
		if slop := float32(gtx.Dp(dragSlop)); d.X*d.X+d.Y*d.Y >= slop*slop {
			p.dragged, p.deferred = true, nil
			c.slowCand = -1
			x0 := c.crossOf(p.pos)
			if c.Mode == ModeDetails {
				x0 += float32(c.scrollX)
			}
			c.band = rubberBand{active: true, y0: c.contentMain(c.mainOf(p.pos)), x0: x0, cur: pe.Position, mods: p.mods}
			evs = c.bandEvent(gtx, evs, BandChanged, true)
		}
		return evs
	}
	if p.active && !p.dragged && p.row >= 0 && p.row < n {
		d := pe.Position.Sub(p.pos)
		if slop := float32(gtx.Dp(dragSlop)); d.X*d.X+d.Y*d.Y >= slop*slop {
			p.dragged, p.deferred = true, nil
			c.slowCand = -1
			evs = append(evs, ListEvent{Kind: RowDragged, Index: p.row, Secondary: p.secondary, Pos: p.pos})
		}
	}
	if p.active && p.dragged && c.DragRows {
		p.cur = pe.Position
		evs = append(evs, ListEvent{Kind: RowDragMoved, Index: p.row, Secondary: p.secondary, Pos: p.cur})
	}
	return evs
}

// rowRelease ends a row drag or the rubber band, reports a deferred click
// and starts the wait for a slow click.
func (c *ColumnList) rowRelease(gtx layout.Context, pe pointer.Event, evs []ListEvent) []ListEvent {
	if p := c.press; p.active && p.dragged && c.DragRows {
		c.drag.stop()
		evs = append(evs, ListEvent{Kind: RowDragEnded, Index: p.row, Secondary: p.secondary, Pos: pe.Position})
	}
	if c.band.active {
		c.band.cur = pe.Position
		evs = c.bandEvent(gtx, evs, BandEnded, true)
		c.band = rubberBand{}
	}
	if c.press.active && !c.press.dragged && c.press.deferred != nil {
		evs = append(evs, *c.press.deferred)
	}
	if p := c.press; p.active && !p.dragged && !p.secondary && c.slowCand >= 0 && c.slowCand == p.row {
		c.slowRow, c.slowDue, c.slowWake = p.row, gtx.Now.Add(DoubleClickTime), false
	}
	c.slowCand = -1
	c.press = rowPress{}
	return evs
}

// rowCancel ends a row drag (cancelled) and the rubber band.
func (c *ColumnList) rowCancel(gtx layout.Context, evs []ListEvent) []ListEvent {
	c.ptrIn = false
	if p := c.press; p.active && p.dragged && c.DragRows {
		c.drag.stop()
		evs = append(evs, ListEvent{Kind: RowDragEnded, Index: p.row, Secondary: p.secondary, Pos: p.cur, Cancel: true})
	}
	if c.band.active {
		evs = c.bandEvent(gtx, evs, BandEnded, true)
		c.band = rubberBand{}
	}
	c.slowCand = -1
	c.press = rowPress{}
	return evs
}

// rowPress handles a press on the rows: the mouse buttons 4 and 5
// (ExtraButtons), clicks (some deferred to the release), the start of a
// rubber band, double clicks on the free area (FreeActivate) and, with
// rowClickTimes, double and slow clicks.
func (c *ColumnList) rowPress(gtx layout.Context, pe pointer.Event, n int, evs []ListEvent) []ListEvent {
	if extra := pe.Buttons & (pointer.ButtonQuaternary | pointer.ButtonQuinary); extra != 0 && c.ExtraButtons && c.rowH > 0 {
		row := c.rowAt(pe.Position.Y)
		if c.Mode != ModeDetails {
			row = c.gridItemAt(pe.Position, n)
		}
		if row < 0 || row >= n {
			row = -1 // the free area
		}
		return append(evs, ListEvent{Kind: RowClicked, Index: row, Mods: pe.Modifiers, Extra: extra, Pos: pe.Position})
	}
	if c.rowH <= 0 || pe.Buttons&(pointer.ButtonPrimary|pointer.ButtonSecondary|pointer.ButtonTertiary) == 0 {
		return evs
	}
	if c.Mode == ModeList && onScrollbar(&c.list, pe.Position.Y, c.rowsH, c.barW) ||
		c.Mode != ModeList && onScrollbar(&c.list, pe.Position.X, c.width, c.barW) {
		return evs
	}
	if c.renameRow >= 0 && c.inEditor {
		return evs // a click into the rename editor; elsewhere it ends renaming
	}
	gtx.Execute(key.FocusCmd{Tag: &c.rowTag})
	primary := pe.Buttons.Contain(pointer.ButtonPrimary)
	middle := pe.Buttons.Contain(pointer.ButtonTertiary)
	secondary := pe.Buttons.Contain(pointer.ButtonSecondary)
	row := c.itemAt(gtx, pe.Position, n)
	if primary && !secondary && !middle && c.onExpander(gtx, row, pe.Position.X) {
		c.slowRow, c.slowCand = -1, -1
		c.press = rowPress{}
		return append(evs, ListEvent{Kind: RowToggled, Index: row, Pos: pe.Position})
	}
	if secondary && c.SecondaryNameOnly && c.Mode == ModeDetails && len(c.Columns) > 0 && int(pe.Position.X)+c.scrollX >= c.colPx(gtx, 0) {
		row = -1 // not on the name
	}
	if c.CellNav && c.renameRow >= 0 && row == c.renameRow && primary && c.Mode == ModeDetails {
		if col := c.columnAt(gtx, pe.Position.X); col != c.EditCol {
			c.cellClick = col // updateEditor ends renaming with EditCell
		}
	}
	head := -1
	if !middle {
		head = c.headerAt(pe.Position.Y)
	}
	if head >= 0 {
		c.anchor.on = false // the items it counts by are about to change
	}
	click := ListEvent{Kind: RowClicked, Index: row, Mods: pe.Modifiers, Secondary: secondary, Middle: middle, Pos: pe.Position}
	if head >= 0 {
		click.Kind, click.Index, click.Text = GroupClicked, head, c.Groups[head].Label
	}
	// Any press ends the wait for a slow click; one on the waiting row
	// does not start another.
	waiting := c.slowRow
	c.slowRow, c.slowCand = -1, -1
	c.press = rowPress{}
	if middle {
		return append(evs, click)
	}
	c.press = rowPress{active: true, row: row, pos: pe.Position, secondary: secondary && !primary, mods: pe.Modifiers}
	// A primary press outside the name column (or below the rows) may
	// start a rubber band; its click waits for the release.
	// In the other modes only the free area: items are icon and name.
	outsideName := c.Mode == ModeDetails && (len(c.Columns) == 0 || int(pe.Position.X)+c.scrollX >= c.colPx(gtx, 0))
	c.press.bandable = c.Band && primary && !secondary && (row < 0 || outsideName)
	plain := pe.Modifiers&(key.ModCtrl|key.ModShift) == 0
	switch {
	case c.press.secondary:
		c.press.deferred = &click // the menu opens at the release
	case head >= 0 || c.press.bandable && row >= 0:
		c.press.deferred = &click
	case row >= 0 && plain && c.selected != nil && c.selected(row):
		c.press.deferred = &click
	default:
		evs = append(evs, click)
	}
	if c.FreeActivate && primary && !secondary && row < 0 && head < 0 {
		if c.lastFreeTime > 0 && pe.Time-c.lastFreeTime < DoubleClickTime {
			evs = append(evs, ListEvent{Kind: RowActivated, Index: -1, Mods: pe.Modifiers, Pos: pe.Position})
			c.lastFreeTime = 0
		} else {
			c.lastFreeTime = pe.Time
		}
	} else if row >= 0 || head >= 0 {
		c.lastFreeTime = 0 // a click on an entry or header in between
	}
	if row < 0 {
		c.lastClickRow = -1 // a click on a row and one beside it are no double click
	}
	if primary && row >= 0 && (plain || c.ModActivate) {
		evs = c.rowClickTimes(gtx, pe, row, waiting, plain, secondary, evs)
	}
	return evs
}

// rowClickTimes handles a primary press on row (without Ctrl or Shift
// unless ModActivate): a double click activates it, a plain press may
// become a slow click at its release. waiting is the row that waited for
// a slow click before the press.
func (c *ColumnList) rowClickTimes(gtx layout.Context, pe pointer.Event, row, waiting int, plain, secondary bool, evs []ListEvent) []ListEvent {
	prevRow, prevTime := c.lastClickRow, c.lastClickTime
	if row == c.lastClickRow && pe.Time-c.lastClickTime < DoubleClickTime {
		c.press.deferred = nil // activated: the click is moot
		evs = append(evs, ListEvent{Kind: RowActivated, Index: row, Mods: pe.Modifiers, Pos: pe.Position})
		c.lastClickRow = -1
	} else if !plain {
		c.lastClickRow, c.lastClickTime = row, pe.Time // no slow click with Ctrl or Shift
	} else {
		c.lastClickRow, c.lastClickTime = row, pe.Time
		// A click on the name of a selected row in the focused
		// list may turn into a slow click at the release.
		onName := c.Mode != ModeDetails || len(c.Columns) > 0 && int(pe.Position.X)+c.scrollX < c.colPx(gtx, 0)
		cand := onName && c.selected != nil && c.selected(row)
		if c.SlowClick != nil {
			cand = c.SlowClick(row)
		}
		// Within SlowWindow of the previous click on the row (never if
		// it is negative: off).
		inWindow := c.SlowWindow == 0 || row == prevRow && pe.Time-prevTime <= c.SlowWindow
		if !secondary && c.focused && cand && inWindow && row != waiting {
			c.slowCand, c.slowPos = row, pe.Position
		}
	}
	return evs
}

// slowClickDue reports RowSlowClick once the double click time after the
// release has passed, and asks for a frame then (Wake).
func (c *ColumnList) slowClickDue(gtx layout.Context, evs []ListEvent) []ListEvent {
	if c.slowRow >= 0 {
		if !gtx.Now.Before(c.slowDue) {
			evs = append(evs, ListEvent{Kind: RowSlowClick, Index: c.slowRow, Pos: c.slowPos})
			c.slowRow = -1
		} else if !c.slowWake && c.Wake != nil {
			c.slowWake = true
			c.Wake(c.slowDue.Sub(gtx.Now))
		}
	}
	return evs
}

// onExpander reports whether x (relative to the rows) lies on the expander
// of row (Rows.Expander, Details only).
func (c *ColumnList) onExpander(gtx layout.Context, row int, x float32) bool {
	rows, th := c.lastRows, c.lastTheme
	if rows.Expander == nil || th == nil || row < 0 || row >= rows.N || c.Mode != ModeDetails ||
		rows.Expander(row) == NoExpander {
		return false
	}
	right, _ := rows.nameSlot(gtx, th, row)
	left := float32(right - iconSlot(gtx, th) - c.scrollX)
	return x >= left && x < float32(right-c.scrollX)
}
