package widget

import (
	"container/heap"
	"image"
	"math"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// gridState are the sizes of ModeList and the icon modes as last laid out.
type gridState struct {
	shownMode  Mode // the mode of the list position
	perLine    int  // items per column (ModeList)
	itemW      int  // width of a column, px (gap included)
	gapW       int  // gap after each cell, px
	itemWKey   listWidthKey
	itemWFor   int // itemW measured for itemWKey
	tilePer    int // tiles per row (icon modes)
	tileW      int // tile pitch, px (gap included)
	tileH      int
	labelFirst int               // item of handles[0], -1 if none drawn
	handles    []image.Rectangle // icon and name of the items drawn, relative to their cell
}

// Mode is how a ColumnList arranges its items.
type Mode uint8

const (
	// ModeDetails shows one row per item with the columns and a header.
	ModeDetails Mode = iota
	// ModeList shows icon and name (the first column) only, in columns
	// filled from top to bottom and scrolled sideways.
	ModeList
	// ModeIcons shows tiles of a medium icon with the name below, in rows
	// filled from left to right and scrolled down.
	ModeIcons
	// ModeLargeIcons is ModeIcons with large icons.
	ModeLargeIcons
)

// The items lie in lines along the scroll axis: rows in ModeDetails,
// columns in ModeList, rows of tiles in the icon modes. The widget.List
// scrolls over the lines; item i is in line i/PerLine at place i%PerLine.
// Outside ModeDetails every item has a cell (selection and cursor fill it)
// and in it a handle, icon and name: clicks and drags start there, beside
// it the rubber band.

const (
	// listMaxItemW caps the width of the columns of ModeList.
	listMaxItemW unit.Dp = 300
	listMinItemW unit.Dp = 60
	// listGap separates the cells, so that selected neighbours do not
	// merge into one block.
	listGap unit.Dp = 6
	// tilePad is the space around icon and name in a tile.
	tilePad unit.Dp = 4
	// tileNameLines is how many lines of the name a tile shows.
	tileNameLines = 2
	// tileEditW is the least width of the rename editor of a tile.
	tileEditW unit.Dp = 160
)

// tileSpec is the size of the tiles of an icon mode.
type tileSpec struct {
	icon, width unit.Dp
}

func tileOf(m Mode) tileSpec {
	if m == ModeLargeIcons {
		return tileSpec{icon: 96, width: 136}
	}
	return tileSpec{icon: 48, width: 88}
}

// tiles reports whether m is an icon mode.
func (m Mode) tiles() bool { return m == ModeIcons || m == ModeLargeIcons }

// cellW is the width of an item's cell in ModeList: the column without
// the gap.
func (c *ColumnList) cellW() int { return max(c.itemW-c.gapW, 1) }

// cellSize is the size of an item's cell outside ModeDetails.
func (c *ColumnList) cellSize() image.Point {
	if c.Mode.tiles() {
		return image.Pt(max(c.tileW-c.gapW, 1), max(c.tileH-c.gapW, 1))
	}
	return image.Pt(c.cellW(), c.rowH)
}

// PerLine is the number of items per line: 1 in ModeDetails, the items of
// one column in ModeList, the tiles of a row in the icon modes.
func (c *ColumnList) PerLine() int { return c.PerLineOf(c.Mode) }

// PerLineOf is PerLine for mode m with the sizes of the last layout.
func (c *ColumnList) PerLineOf(m Mode) int {
	switch {
	case m == ModeList:
		return max(c.perLine, 1)
	case m.tiles():
		return max(c.tilePer, 1)
	}
	return 1
}

// lineSize is the size of a line along the scroll axis, px.
func (c *ColumnList) lineSize() int {
	switch {
	case c.Mode == ModeList:
		return c.itemW
	case c.Mode.tiles():
		return c.tileH
	}
	return c.rowH
}

// slotSize is the size of a place in a line across the scroll axis, px.
func (c *ColumnList) slotSize() int {
	if c.Mode.tiles() {
		return c.tileW
	}
	return c.rowH
}

// mainOf is the coordinate of p along the scroll axis, crossOf the other.
func (c *ColumnList) mainOf(p f32.Point) float32 {
	if c.Mode == ModeList {
		return p.X
	}
	return p.Y
}

func (c *ColumnList) crossOf(p f32.Point) float32 {
	if c.Mode == ModeList {
		return p.Y
	}
	return p.X
}

// mainLimit is the size of the rows area along the scroll axis.
func (c *ColumnList) mainLimit() int {
	if c.Mode == ModeList {
		return c.width
	}
	return c.rowsH
}

// PageItems is the number of items a page key moves by: the fully visible
// lines (at least one) of items.
func (c *ColumnList) PageItems() int { return c.PageRows() * c.PerLine() }

// VisibleRows returns the first item on screen and how many follow (at
// most; the last line may be partly filled).
func (c *ColumnList) VisibleRows() (first, n int) {
	pl := c.PerLine()
	return c.list.Position.First * pl, c.list.Position.Count * pl
}

// HeaderHeight returns the height of the header in the last layout (0
// without one), px.
func (c *ColumnList) HeaderHeight() int { return c.headerH }

// cellOrigin returns the top left corner of the cell of item i relative to
// the rows area and whether its line is on screen (outside ModeDetails).
func (c *ColumnList) cellOrigin(i int) (image.Point, bool) {
	p := c.list.Position
	pl := c.PerLine()
	line := i / pl
	if c.lineSize() <= 0 || i < 0 || line < p.First || (p.Count > 0 && line >= p.First+p.Count) {
		return image.Point{}, false
	}
	main := (line-p.First)*c.lineSize() - p.Offset
	cross := (i % pl) * c.slotSize()
	if c.Mode == ModeList {
		return image.Pt(main, cross), true
	}
	return image.Pt(cross, main), true
}

// ItemRect returns the area of item i relative to the list (header
// included) and whether it is visible: the whole row in ModeDetails (with
// NameOnly its icon and name), icon and name (the handle) otherwise.
func (c *ColumnList) ItemRect(i int, th *theme.Theme, gtx layout.Context) (image.Rectangle, bool) {
	if c.Mode == ModeDetails {
		top, ok := c.RowTop(i, th, gtx)
		if ok && c.nameOnly() {
			if l, r := c.nameHandle(gtx, i); r > l {
				return image.Rect(l-c.scrollX, top, r-c.scrollX, top+c.rowH), true
			}
		}
		return image.Rect(0, top, c.width, top+c.rowH), ok
	}
	o, ok := c.cellOrigin(i)
	if !ok {
		return image.Rectangle{}, false
	}
	return c.handle(i).Add(o), true
}

// handle is the area of icon and name of item i in its cell, as last
// drawn (the whole cell if it was not drawn).
func (c *ColumnList) handle(i int) image.Rectangle {
	if k := i - c.labelFirst; c.labelFirst >= 0 && k >= 0 && k < len(c.handles) {
		return c.handles[k]
	}
	return image.Rectangle{Max: c.cellSize()}
}

// setHandle notes the handle of item i while the items are drawn in order.
func (c *ColumnList) setHandle(i int, r image.Rectangle) {
	if c.labelFirst < 0 {
		c.labelFirst = i
	}
	k := i - c.labelFirst
	if k < 0 {
		return
	}
	for len(c.handles) <= k {
		c.handles = append(c.handles, image.Rectangle{Max: c.cellSize()})
	}
	c.handles[k] = r
}

// gridItemAt returns the item whose handle lies at p (relative to the rows
// area) outside ModeDetails, -1 for the free area (n items).
func (c *ColumnList) gridItemAt(p f32.Point, n int) int {
	ls, ss := c.lineSize(), c.slotSize()
	if ls <= 0 || ss <= 0 || p.X < 0 || p.Y < 0 {
		return -1
	}
	main := c.contentMain(c.mainOf(p))
	cross := int(c.crossOf(p))
	line, slot := main/ls, cross/ss
	if main < 0 || slot >= c.PerLine() {
		return -1
	}
	i := line*c.PerLine() + slot
	if i >= n {
		return -1
	}
	in := image.Pt(cross-slot*ss, main-line*ls) // in the cell
	if c.Mode == ModeList {
		in = image.Pt(main-line*ls, cross-slot*ss)
	}
	if !in.In(c.handle(i)) {
		return -1
	}
	return i
}

// itemOfContent returns the item at the content point (main, cross) for a
// rubber band corner: it may lie outside the items; outside ModeDetails
// the place in the line is clamped to the line.
func (c *ColumnList) itemOfContent(main int, cross float32) int {
	line := c.rowOf(main)
	if c.Mode == ModeDetails {
		return line
	}
	pl := c.PerLine()
	slot := min(max(int(cross)/max(c.slotSize(), 1), 0), pl-1)
	if cross < 0 {
		slot = 0
	}
	return line*pl + slot
}

// listItemWidth returns the width of the columns of ModeList: the widest
// name of the longest ones (by runes) with the icon, between the limits.
// It is measured again when the content changes (rows.Content, N).
func (c *ColumnList) listItemWidth(gtx layout.Context, th *theme.Theme, rows Rows) int {
	key := listWidthKey{rows.Content, rows.N, gtx.Metric.PxPerDp, th.TextSize, th.Face}
	if key == c.itemWKey && c.itemWFor > 0 {
		return c.itemWFor
	}
	w := gtx.Dp(listMinItemW)
	if rows.Cell != nil {
		var top candHeap
		for i := range rows.N {
			s := rows.Cell(i, 0).Text
			n := utf8.RuneCountInString(s)
			switch {
			case len(top) < listWidthCandidates:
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
	if rows.Icon != nil {
		w += iconSlot(gtx, th)
	}
	w = min(w+gtx.Dp(th.Pad), gtx.Dp(listMaxItemW)) + gtx.Dp(listGap)
	c.itemWKey, c.itemWFor = key, w
	return w
}

// listWidthCandidates is how many of the longest names ModeList measures.
const listWidthCandidates = 32

type listWidthKey struct {
	content uint64
	n       int
	scale   float32
	text    unit.Sp       // the text size of the theme
	face    font.Typeface // and its font
}

// setMode switches the arrangement; the first item on screen stays about
// where it was.
func (c *ColumnList) setMode(m Mode) {
	if m == c.shownMode {
		return
	}
	first := c.list.Position.First * c.PerLineOf(c.shownMode)
	c.shownMode = m
	c.list.Axis = layout.Vertical
	if m == ModeList {
		c.list.Axis = layout.Horizontal
	}
	c.list.Position = layout.Position{First: first / c.PerLineOf(m)}
	c.band = rubberBand{}
}

// fillCell paints the selection, the hover and the cursor frame of item i
// over a cell of size.
func (c *ColumnList) fillCell(gtx layout.Context, th *theme.Theme, rows Rows, i int, size image.Point) {
	if rows.Selected != nil && rows.Selected(i) {
		sel := th.Sel
		if rows.Inactive {
			sel = th.SelInactive
		}
		theme.Fill(gtx, sel, size)
	}
	if i == c.hov-1 {
		theme.Fill(gtx, th.Hover, size)
	}
	if i == rows.Cursor {
		frame := th.CursorInactive
		if rows.Focused {
			frame = th.Cursor
		}
		theme.Frame(gtx, frame, size, gtx.Dp(1))
	}
}

// layoutListItems draws the items of ModeList: columns of icon and name.
func (c *ColumnList) layoutListItems(gtx layout.Context, th *theme.Theme, rows Rows) layout.Dimensions {
	ls := material.List(th.Theme, &c.list)
	c.width, c.barW = gtx.Constraints.Max.X, gtx.Dp(ls.Width())
	c.rowsH = gtx.Constraints.Max.Y
	c.itemW = c.listItemWidth(gtx, th, rows)
	c.gapW = min(gtx.Dp(listGap), c.itemW-1)
	cellW := c.cellW()
	c.perLine = max((c.rowsH-c.barW)/max(c.rowH, 1), 1)
	pl := c.perLine
	lines := (rows.N + pl - 1) / pl
	c.labelFirst, c.handles = -1, c.handles[:0]
	editLine, editSlot := -1, 0 // the rename editor, drawn over the columns
	slot := 0
	if rows.Icon != nil {
		slot = iconSlot(gtx, th)
	}
	defer c.layoutBand(gtx, th)
	dims := ls.Layout(gtx, lines, func(gtx layout.Context, line int) layout.Dimensions {
		for s := range pl {
			i := line*pl + s
			if i >= rows.N {
				break
			}
			cl := rows.Cell(i, 0)
			lw := min(slot+th.TextWidth(gtx, cl.Text), cellW)
			c.setHandle(i, image.Rect(0, 0, lw, c.rowH))
			st := op.Offset(image.Pt(0, s*c.rowH)).Push(gtx.Ops)
			c.fillCell(gtx, th, rows, i, image.Pt(cellW, c.rowH)) // the whole cell, like a row in Details
			cgtx := gtx
			cgtx.Constraints = layout.Exact(image.Pt(cellW, c.rowH))
			if rows.Icon != nil {
				px := gtx.Dp(th.IconSize)
				drawIcon(cgtx, rows.Icon(i, px), gtx.Dp(th.Pad), px)
			}
			if i == c.renameRow {
				editLine, editSlot = line, s
			} else {
				tst := op.Offset(image.Pt(slot, 0)).Push(gtx.Ops)
				cgtx.Constraints = layout.Exact(image.Pt(max(cellW-slot, 0), c.rowH))
				cl.draw(cgtx, th, text.Start)
				tst.Pop()
			}
			st.Pop()
		}
		return layout.Dimensions{Size: image.Pt(c.itemW, gtx.Constraints.Max.Y)}
	})
	if p := c.list.Position; editLine >= 0 {
		editAt := image.Pt((editLine-p.First)*c.itemW-p.Offset+slot, editSlot*c.rowH)
		// Wider than the column if the name needs it, within the list.
		w := max(cellW-slot, c.renameTextW(gtx, th))
		w = min(w, max(c.width-editAt.X, cellW-slot))
		c.deferEditor(gtx, th, editAt, w)
	}
	return dims
}

// deferEditor draws the rename editor at (relative to the rows area) with
// width w over the items.
func (c *ColumnList) deferEditor(gtx layout.Context, th *theme.Theme, at image.Point, w int) {
	m := op.Record(gtx.Ops)
	st := op.Offset(at).Push(gtx.Ops)
	egtx := gtx
	egtx.Constraints = layout.Exact(image.Pt(w, c.rowH))
	c.layoutEditor(egtx, th)
	st.Pop()
	op.Defer(gtx.Ops, m.Stop())
}

// tileLineH is the height of a line of a tile's name.
func tileLineH(gtx layout.Context, th *theme.Theme) int {
	return int(math.Ceil(float64(gtx.Sp(th.TextSize)) * 1.25))
}

// layoutTiles draws the items of the icon modes: rows of tiles with the
// icon on top and the name below in up to two lines.
func (c *ColumnList) layoutTiles(gtx layout.Context, th *theme.Theme, rows Rows) layout.Dimensions {
	ls := material.List(th.Theme, &c.list)
	c.width, c.barW = gtx.Constraints.Max.X, gtx.Dp(ls.Width())
	c.rowsH = gtx.Constraints.Max.Y
	spec := tileOf(c.Mode)
	pad, iconPx, lineH := gtx.Dp(tilePad), gtx.Dp(spec.icon), tileLineH(gtx, th)
	c.gapW = gtx.Dp(listGap)
	c.tileW = gtx.Dp(spec.width) + c.gapW
	c.tileH = 3*pad + iconPx + tileNameLines*lineH + pad + c.gapW
	c.tilePer = max((c.width-c.barW)/c.tileW, 1)
	pl := c.tilePer
	cell := c.cellSize()
	nameY := 2*pad + iconPx
	lines := (rows.N + pl - 1) / pl
	c.labelFirst, c.handles = -1, c.handles[:0]
	editLine, editSlot := -1, 0
	defer c.layoutBand(gtx, th)
	dims := ls.Layout(gtx, lines, func(gtx layout.Context, line int) layout.Dimensions {
		for s := range pl {
			i := line*pl + s
			if i >= rows.N {
				break
			}
			cl := rows.Cell(i, 0)
			st := op.Offset(image.Pt(s*c.tileW, 0)).Push(gtx.Ops)
			c.fillCell(gtx, th, rows, i, cell)
			iconR := image.Rect((cell.X-iconPx)/2, pad, (cell.X+iconPx)/2, pad+iconPx)
			if rows.Icon != nil {
				igtx := gtx
				igtx.Constraints = layout.Exact(image.Pt(cell.X, iconPx))
				ist := op.Offset(image.Pt(0, pad)).Push(gtx.Ops)
				drawIcon(igtx, rows.Icon(i, iconPx), iconR.Min.X, iconPx)
				ist.Pop()
			}
			nameR := image.Rect(iconR.Min.X, nameY, iconR.Max.X, nameY+lineH)
			if i == c.renameRow {
				editLine, editSlot = line, s
			} else {
				nameR = c.layoutTileName(gtx, th, cl, image.Rect(pad, nameY, cell.X-pad, nameY+tileNameLines*lineH))
			}
			c.setHandle(i, iconR.Union(nameR))
			st.Pop()
		}
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, c.tileH)}
	})
	if p := c.list.Position; editLine >= 0 {
		// One line over the name, at least tileEditW wide, centred on the
		// tile and within the list.
		w := min(max(cell.X, gtx.Dp(tileEditW)), c.width-c.barW)
		x := editSlot*c.tileW + (cell.X-w)/2
		x = min(max(x, 0), c.width-c.barW-w)
		c.deferEditor(gtx, th, image.Pt(x, (editLine-p.First)*c.tileH-p.Offset+nameY), w)
	}
	return dims
}

// layoutTileName draws the name of a tile centred in box (up to two lines,
// the rest cut with an ellipsis) and returns the area it covers.
func (c *ColumnList) layoutTileName(gtx layout.Context, th *theme.Theme, cl Cell, box image.Rectangle) image.Rectangle {
	lbl := material.Label(th.Theme, th.TextSize, cl.Text)
	lbl.Color = cl.Color
	if cl.Italic {
		lbl.Font.Style = font.Italic
	}
	lbl.MaxLines = tileNameLines
	lbl.Alignment = text.Middle
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: box.Size()}
	m := op.Record(gtx.Ops)
	d := lbl.Layout(lgtx)
	call := m.Stop()
	at := image.Pt(box.Min.X+(box.Dx()-d.Size.X)/2, box.Min.Y)
	st := op.Offset(at).Push(gtx.Ops)
	cr := clip.Rect{Max: d.Size}.Push(gtx.Ops)
	call.Add(gtx.Ops)
	cr.Pop()
	st.Pop()
	return image.Rectangle{Min: at, Max: at.Add(d.Size)}
}

// renameTextW is the width the editor needs for its text, with room to
// type.
func (c *ColumnList) renameTextW(gtx layout.Context, th *theme.Theme) int {
	return th.TextWidth(gtx, c.editor.Text()) + gtx.Dp(th.RowHeight)
}
