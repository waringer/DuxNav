package widget

import (
	"container/heap"
	"image"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// headerState is the state of the header: presses, resizing (also by a
// double click on a border) and moving columns.
type headerState struct {
	headerTag   int
	pressCol    int // header column pressed, -1 if none
	resizeCol   int // column being resized, -1 if none
	resizeX     float32
	resizeWidth unit.Dp
	dpPerPx     float32
	borderCol   int // border of the last header press, for double clicks
	borderTime  time.Duration
	fitCol      int // column to fit to its content in the next layout, -1 if none
	move        colMove
}

func newHeaderState() headerState {
	return headerState{pressCol: -1, resizeCol: -1, borderCol: -1, fitCol: -1, move: colMove{col: -1}}
}

// SortMark marks column Col as a sort level with its direction. Level is
// the number shown after the arrow; 0 shows none (a single level).
type SortMark struct {
	Col   int
	Desc  bool
	Level int
}

// colMove is a header press that may become, or is, a column drag.
type colMove struct {
	col    int     // column pressed, -1 if none
	active bool    // the pointer moved beyond dragSlop
	startX float32 // press, header coordinates
	grabDX float32 // press relative to the left edge of the column
	x      float32 // pointer, header coordinates
	gap    int     // gap the column falls into: before column gap
	scroll edgeScroll
}

// borderAt returns the column whose right border is near x, or -1.
func (c *ColumnList) borderAt(gtx layout.Context, x float32) int {
	grip := float32(gtx.Dp(4))
	x += float32(c.scrollX)
	edge := float32(0)
	for i, col := range c.Columns {
		edge += float32(gtx.Dp(col.Width))
		if x >= edge-grip && x <= edge+grip {
			return i
		}
	}
	return -1
}

// colLeft returns the left edge of column i in content px.
func (c *ColumnList) colLeft(gtx layout.Context, i int) int {
	x := 0
	for _, col := range c.Columns[:i] {
		x += gtx.Dp(col.Width)
	}
	return x
}

// gapAt returns the gap a dragged column at header x falls into: the
// column before whose middle x lies, or len(Columns) behind the last; never
// in front of the fixed columns.
func (c *ColumnList) gapAt(gtx layout.Context, x float32) int {
	cx := int(x) + c.scrollX
	edge, gap := 0, len(c.Columns)
	for i, col := range c.Columns {
		w := gtx.Dp(col.Width)
		if cx < edge+w/2 {
			gap = i
			break
		}
		edge += w
	}
	return max(gap, min(c.FixedCols, len(c.Columns)))
}

// moveColumn moves column from into gap and returns its new index.
// The sort marks follow the columns.
func (c *ColumnList) moveColumn(from, gap int) int {
	to := gap
	if gap > from {
		to--
	}
	if to == from || from < 0 || from >= len(c.Columns) {
		return from
	}
	col := c.Columns[from]
	c.Columns = slices.Insert(slices.Delete(c.Columns, from, from+1), to, col)
	for k := range c.Sorts {
		switch s := &c.Sorts[k].Col; {
		case *s == from:
			*s = to
		case from < *s && *s <= to:
			*s--
		case to <= *s && *s < from:
			*s++
		}
	}
	return to
}

// moveScroll scrolls the columns sideways while a dragged column is at or
// beyond the left or right edge of the list.
func (c *ColumnList) moveScroll(gtx layout.Context) {
	m := &c.move
	if !m.active {
		m.scroll.stop()
		return
	}
	var d float32 // px beyond the edge, negative on the left
	switch edge := float32(gtx.Dp(8)); {
	case m.x < edge:
		d = m.x - edge
	case m.x >= float32(c.viewW)-edge:
		d = m.x - (float32(c.viewW) - edge - 1)
	}
	if m.scroll.stepX(gtx.Now, d, c.rowH, &c.scrollX, c.maxScrollX(), bandSpeed) {
		m.gap = c.gapAt(gtx, m.x)
		c.wake(gtx)
	}
}

func (c *ColumnList) columnAt(gtx layout.Context, x float32) int {
	x += float32(c.scrollX)
	edge := 0
	for i, col := range c.Columns {
		edge += gtx.Dp(col.Width)
		if int(x) < edge {
			return i
		}
	}
	return -1
}

// sortMark returns the sort mark of column i: the UI icon and text symbol
// of its direction and its level number ("" with a single level).
func (c *ColumnList) sortMark(i int) (id, sym, level string, ok bool) {
	k := slices.IndexFunc(c.Sorts, func(m SortMark) bool { return m.Col == i })
	if k < 0 {
		return "", "", "", false
	}
	id, sym = uiicons.ListSortAsc, " ▲"
	if c.Sorts[k].Desc {
		id, sym = uiicons.ListSortDesc, " ▼"
	}
	if n := c.Sorts[k].Level; n > 0 {
		level = strconv.Itoa(n)
	}
	return id, sym, level, true
}

// layoutTitle draws the title of column i (w×h at the origin), with the
// sort arrow (and the level number with several levels) after it if the
// list is sorted by it.
func (c *ColumnList) layoutTitle(gtx layout.Context, th *theme.Theme, i, w, h int) {
	col := c.Columns[i]
	cell := func(x, cw int, f func(gtx layout.Context)) {
		st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		cg := gtx
		cg.Constraints = layout.Exact(image.Pt(max(cw, 0), h))
		f(cg)
		st.Pop()
	}
	title := col.Title
	if id, sym, level, ok := c.sortMark(i); ok {
		if !hasUIIcon(gtx, th, id) {
			title += sym + level
		} else {
			// Text, then the arrow and the level; right-aligned titles
			// keep them at the right edge.
			lw := 0
			if level != "" {
				lw = th.TextWidth(gtx, level)
			}
			tw := w - uiSlot(gtx, th) - lw
			if col.Align != text.End {
				tw = min(th.TextWidth(gtx, title), tw)
			}
			cell(0, tw, func(gtx layout.Context) { th.Text(gtx, title, col.Align, th.Fg) })
			cell(tw, gtx.Dp(th.UIIcon), func(gtx layout.Context) { iconOrText(gtx, th, id, sym, th.FgDim) })
			if level != "" {
				cell(tw+gtx.Dp(th.UIIcon), lw, func(gtx layout.Context) { th.Text(gtx, level, text.Start, th.FgDim) })
			}
			return
		}
	}
	cell(0, w, func(gtx layout.Context) { th.Text(gtx, title, col.Align, th.Fg) })
}

func (c *ColumnList) layoutHeader(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(th.RowHeight)+gtx.Dp(4))
	c.headerH = size.Y
	theme.Fill(gtx, th.Bar, size)

	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &c.headerTag)
	if c.resizeCol >= 0 {
		pointer.CursorColResize.Add(gtx.Ops)
	}
	area.Pop()

	cl := clip.Rect{Max: size}.Push(gtx.Ops)
	defer cl.Pop()
	x := -c.scrollX
	for i, col := range c.Columns {
		w := gtx.Dp(col.Width)
		st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		c.layoutTitle(gtx, th, i, w, size.Y)
		// border line and resize grip
		grip := gtx.Dp(4)
		line := op.Offset(image.Pt(w-1, gtx.Dp(4))).Push(gtx.Ops)
		theme.Fill(gtx, th.Border, image.Pt(1, size.Y-gtx.Dp(8)))
		line.Pop()
		g := clip.Rect{Min: image.Pt(w-grip, 0), Max: image.Pt(w+grip, size.Y)}.Push(gtx.Ops)
		pointer.CursorColResize.Add(gtx.Ops)
		g.Pop()
		st.Pop()
		x += w
	}
	c.layoutMove(gtx, th, size.Y)
	return layout.Dimensions{Size: size}
}

// layoutMove draws a dragged column: its header following the pointer and
// a mark at the gap it falls into (only where it would move).
func (c *ColumnList) layoutMove(gtx layout.Context, th *theme.Theme, h int) {
	m := c.move
	if !m.active || m.col < 0 || m.col >= len(c.Columns) {
		return
	}
	if m.gap != m.col && m.gap != m.col+1 {
		mw := gtx.Dp(2)
		st := op.Offset(image.Pt(c.colLeft(gtx, m.gap)-c.scrollX-mw/2, 0)).Push(gtx.Ops)
		theme.Fill(gtx, th.Accent, image.Pt(mw, h))
		st.Pop()
	}
	w := gtx.Dp(c.Columns[m.col].Width)
	st := op.Offset(image.Pt(int(m.x-m.grabDX), 0)).Push(gtx.Ops)
	defer st.Pop()
	ghost := th.Sel
	ghost.A = 0xb0
	theme.Fill(gtx, ghost, image.Pt(w, h))
	theme.Frame(gtx, th.Border, image.Pt(w, h), 1)
	c.layoutTitle(gtx, th, m.col, w, h)
}

// fitCandidates is how many of the longest texts (by rune count) fit
// measures exactly; measuring every text of a huge folder would take long.
const fitCandidates = 200

// fit sets the width of column j to its widest content (header included),
// like a double click on a column border in Explorer.
func (c *ColumnList) fit(gtx layout.Context, th *theme.Theme, rows Rows, j int) {
	col := &c.Columns[j]
	title := col.Title
	arrow := 0
	if id, sym, level, ok := c.sortMark(j); ok {
		if hasUIIcon(gtx, th, id) {
			arrow = uiSlot(gtx, th)
			if level != "" {
				arrow += th.TextWidth(gtx, level)
			}
		} else {
			title += sym + level
		}
	}
	w := th.TextWidth(gtx, title) + arrow
	if rows.Cell != nil {
		var top candHeap // the longest texts, shortest on top
		for i := range rows.N {
			s := rows.Cell(i, j).Text
			n := utf8.RuneCountInString(s)
			switch {
			case len(top) < fitCandidates:
				heap.Push(&top, cand{s, n})
			case n > top[0].n:
				top[0] = cand{s, n}
				heap.Fix(&top, 0)
			}
		}
		for _, t := range top {
			w = max(w, th.TextWidth(gtx, t.s))
		}
	}
	if j == 0 && rows.Icon != nil {
		w += iconSlot(gtx, th)
	}
	if j == 0 && rows.Indent != nil {
		deepest := 0
		for i := range rows.N {
			deepest = max(deepest, rows.Indent(i))
		}
		w += deepest * iconSlot(gtx, th)
	}
	w += gtx.Dp(4) // room for the border grip
	dp := unit.Dp(float32(w) / gtx.Metric.PxPerDp)
	if gtx.Metric.PxPerDp <= 0 {
		dp = unit.Dp(w)
	}
	col.Width = max(dp, col.MinWidth, 24)
}

// fillCol widens column j (the one just fitted, left of the border that was
// double clicked) by what the columns leave of the list width. It does
// nothing if the columns are wider than the list already.
func (c *ColumnList) fillCol(gtx layout.Context, j int) {
	avail := gtx.Constraints.Max.X
	if p := c.list.Position; p.First > 0 || p.Offset > 0 || p.BeforeEnd {
		avail -= c.barW // the vertical scrollbar takes its strip
	}
	total := 0
	for _, col := range c.Columns {
		total += gtx.Dp(col.Width)
	}
	if free := avail - total; free > 0 && j >= 0 && j < len(c.Columns) && gtx.Metric.PxPerDp > 0 {
		c.Columns[j].Width += unit.Dp(float32(free) / gtx.Metric.PxPerDp)
	}
}

type cand struct {
	s string
	n int // runes
}

// candHeap is a min-heap of texts by rune count.
type candHeap []cand

func (h candHeap) Len() int           { return len(h) }
func (h candHeap) Less(i, j int) bool { return h[i].n < h[j].n }
func (h candHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *candHeap) Push(x any)        { *h = append(*h, x.(cand)) }
func (h *candHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

// headerEvents handles the pointer over the header: the header menu,
// sorting, resizing and fitting (double click on a border) and moving
// columns.
func (c *ColumnList) headerEvents(gtx layout.Context, evs []ListEvent) []ListEvent {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &c.headerTag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Press:
			evs = c.headerPress(gtx, pe, evs)
		case pointer.Drag:
			c.headerDrag(gtx, pe)
		case pointer.Release:
			evs = c.headerRelease(gtx, pe, evs)
		case pointer.Cancel:
			c.resizeCol, c.pressCol, c.move = -1, -1, colMove{col: -1}
		}
	}
	return evs
}

// headerPress starts resizing (on a border), fits a column (double click
// on its border), opens the header menu (right button) or notes the
// column pressed for sorting or moving.
func (c *ColumnList) headerPress(gtx layout.Context, pe pointer.Event, evs []ListEvent) []ListEvent {
	if pe.Buttons.Contain(pointer.ButtonSecondary) {
		return append(evs, ListEvent{Kind: HeaderMenu, Index: c.columnAt(gtx, pe.Position.X), Pos: pe.Position})
	}
	if !pe.Buttons.Contain(pointer.ButtonPrimary) {
		return evs
	}
	if col := c.borderAt(gtx, pe.Position.X); col >= 0 {
		if col == c.borderCol && pe.Time-c.borderTime < DoubleClickTime {
			// Double click on a border: fit the column to its content.
			c.fitCol, c.borderCol = col, -1
			gtx.Execute(op.InvalidateCmd{})
			return evs
		}
		c.borderCol, c.borderTime = col, pe.Time
		c.resizeCol, c.resizeX, c.resizeWidth = col, pe.Position.X, c.Columns[col].Width
	} else {
		c.borderCol = -1
		c.pressCol = c.columnAt(gtx, pe.Position.X)
		if c.pressCol >= c.FixedCols {
			left := float32(c.colLeft(gtx, c.pressCol) - c.scrollX)
			c.move = colMove{col: c.pressCol, startX: pe.Position.X, grabDX: pe.Position.X - left, x: pe.Position.X, gap: c.pressCol}
		}
	}
	return evs
}

// headerDrag resizes the column or moves the pressed column once the
// pointer went beyond dragSlop.
func (c *ColumnList) headerDrag(gtx layout.Context, pe pointer.Event) {
	if c.resizeCol >= 0 {
		col := &c.Columns[c.resizeCol]
		w := c.resizeWidth + unit.Dp((pe.Position.X-c.resizeX)*c.dpPerPx)
		col.Width = max(w, col.MinWidth, 24)
	}
	if m := &c.move; m.col >= 0 {
		dx := pe.Position.X - m.startX
		if !m.active && (dx > float32(gtx.Dp(dragSlop)) || -dx > float32(gtx.Dp(dragSlop))) {
			m.active = true
		}
		if m.active {
			m.x = pe.Position.X
			m.gap = c.gapAt(gtx, m.x)
		}
	}
}

// headerRelease drops a moved column or reports a click on a title as
// SortClicked.
func (c *ColumnList) headerRelease(gtx layout.Context, pe pointer.Event, evs []ListEvent) []ListEvent {
	if m := c.move; m.active {
		if to := c.moveColumn(m.col, c.gapAt(gtx, pe.Position.X)); to != m.col {
			evs = append(evs, ListEvent{Kind: ColumnMoved, Index: m.col, To: to})
		}
	} else if c.resizeCol < 0 && c.pressCol >= 0 && c.columnAt(gtx, pe.Position.X) == c.pressCol {
		evs = append(evs, ListEvent{Kind: SortClicked, Index: c.pressCol, Mods: pe.Modifiers})
	}
	c.resizeCol, c.pressCol, c.move = -1, -1, colMove{col: -1}
	return evs
}
