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
	shownMode Mode // the mode of the list position
	// groupedFirst is the first item on screen in the last layout, if that had
	// Groups (else -1): the groups may have changed since.
	groupedFirst int
	perLine      int // items per column (ModeList)
	itemW        int // width of a column, px (gap included)
	gapW         int // gap after each cell, px
	itemWKey     listWidthKey
	itemWFor     int // itemW measured for itemWKey
	tilePer      int // tiles per row (icon modes)
	tileW        int // tile pitch, px (gap included)
	tileH        int
	labelFirst   int               // item of handles[0], -1 if none drawn
	handles      []image.Rectangle // icon and name of the items drawn, relative to their cell
	nameCuts     map[tileNameKey]tileNameCut
	tileRows     tileRows
	groupLines   groupLines
	kept         keptSlot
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
	// ModeXLargeIcons is ModeIcons with extra large icons.
	ModeXLargeIcons
	// ModeHugeIcons is ModeIcons with huge icons.
	ModeHugeIcons
)

// The items lie in lines along the scroll axis: rows in ModeDetails,
// columns in ModeList, rows of tiles in the icon modes. The widget.List
// scrolls over the lines; item i is in line i/PerLine at place i%PerLine
// (with Groups see lineOf and slotOf).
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

// tileSpec is the size of the tiles of an icon mode: width is the least
// width; the tiles of a row share what is left of it (layoutTiles).
type tileSpec struct {
	icon, width unit.Dp
}

func tileOf(m Mode) tileSpec {
	switch m {
	case ModeLargeIcons:
		return tileSpec{icon: 96, width: 112}
	case ModeXLargeIcons:
		return tileSpec{icon: 192, width: 208}
	case ModeHugeIcons:
		return tileSpec{icon: 256, width: 272}
	}
	return tileSpec{icon: 48, width: 64}
}

// Tiles reports whether m is an icon mode.
func (m Mode) Tiles() bool { return m >= ModeIcons && m <= ModeHugeIcons }

// cellW is the width of an item's cell in ModeList: the column without
// the gap.
func (c *ColumnList) cellW() int { return max(c.itemW-c.gapW, 1) }

// cellSize is the size of the cell of item i outside ModeDetails.
func (c *ColumnList) cellSize(i int) image.Point {
	if c.Mode.Tiles() {
		return image.Pt(max(c.tileW-c.gapW, 1), max(c.lineH(c.lineOf(i))-c.gapW, 1))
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
	case m.Tiles():
		return max(c.tilePer, 1)
	}
	return 1
}

// lineSize is the size of a line along the scroll axis, px.
func (c *ColumnList) lineSize() int {
	switch {
	case c.Mode == ModeList:
		return c.itemW
	case c.Mode.Tiles():
		return c.tileH
	}
	return c.rowH
}

// slotSize is the size of a place in a line across the scroll axis, px.
func (c *ColumnList) slotSize() int {
	if c.Mode.Tiles() {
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

// PageItems is the number of items a page key moves by without
// Groups (see PageFrom): the fully visible lines (at least one) of items.
func (c *ColumnList) PageItems() int { return c.PageRows() * c.PerLine() }

// VisibleRows returns the first item on screen and how many follow (at
// most; the last line may be partly filled).
func (c *ColumnList) VisibleRows() (first, n int) {
	p := c.list.Position
	if c.grouped() {
		first, _ = c.itemOfLine(p.First)
		end, _ := c.itemOfLine(p.First + p.Count)
		return first, end - first
	}
	pl := c.PerLine()
	return p.First * pl, p.Count * pl
}

// HeaderHeight returns the height of the header in the last layout (0
// without one), px.
func (c *ColumnList) HeaderHeight() int { return c.headerH }

// cellOrigin returns the top left corner of the cell of item i relative to
// the rows area and whether its line is on screen (outside ModeDetails).
func (c *ColumnList) cellOrigin(i int) (image.Point, bool) {
	p := c.list.Position
	line := c.lineOf(max(i, 0))
	if c.lineSize() <= 0 || i < 0 || line < p.First || (p.Count > 0 && line >= p.First+p.Count) {
		return image.Point{}, false
	}
	main := c.lineTop(line) - c.lineTop(p.First) - p.Offset
	cross := c.slotOf(i) * c.slotSize()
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
	return image.Rectangle{Max: c.cellSize(i)}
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
		c.handles = append(c.handles, image.Rectangle{Max: c.cellSize(c.labelFirst + len(c.handles))})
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
	line, slot := c.rowOf(main), cross/ss
	if main < 0 {
		return -1
	}
	first, cnt := c.lineItems(line)
	i := first + slot
	if slot >= cnt || i >= n {
		return -1
	}
	in := image.Pt(cross-slot*ss, main-c.lineTop(line)) // in the cell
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
// the place in the line is clamped to the line. With Groups in the icon
// modes it is no item but line*PerLine + place (see tileBand).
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
	key := listWidthKey{rows.Content, rows.N, gtx.Metric.PxPerDp, th.TextSize, th.Face, rows.MarkBlanks, rows.MarkExt}
	if key == c.itemWKey && c.itemWFor > 0 {
		return c.itemWFor
	}
	w := gtx.Dp(listMinItemW)
	if rows.Cell != nil {
		var top candHeap
		for i := range rows.N {
			s, _ := rows.Cell(i, 0).shown()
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
	marks   bool          // Rows.MarkBlanks
	ext     bool          // Rows.MarkExt
}

// setMode switches the arrangement; the first item on screen stays about
// where it was.
func (c *ColumnList) setMode(m Mode) {
	if m == c.shownMode {
		return
	}
	first := c.list.Position.First * c.PerLineOf(c.shownMode)
	if c.groupedFirst >= 0 {
		first = c.groupedFirst
	}
	c.shownMode = m
	c.list.Axis = layout.Vertical
	if m == ModeList {
		c.list.Axis = layout.Horizontal
	}
	line := first / c.PerLineOf(m)
	if c.grouped() {
		line = c.firstLineOf(first)
		if m.Tiles() { // the tiles per row are known in the layout only
			top := 0
			if c.Groups[c.groupOf(first)].First == first {
				top = c.groupH
			}
			c.anchor = scrollAnchor{on: true, item: first, top: top}
		}
	}
	c.list.Position = layout.Position{First: line}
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
	c.anchorBefore()
	defer c.anchorAfter()
	dims := ls.Layout(gtx, lines, func(gtx layout.Context, line int) layout.Dimensions {
		for s := range pl {
			i := line*pl + s
			if i >= rows.N {
				break
			}
			cl := rows.Cell(i, 0)
			name, _ := cl.shown()
			lw := min(slot+th.TextWidth(gtx, name), cellW)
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
		c.deferEditor(gtx, th, rows.Cell(c.renameRow, 0), editAt, w)
	}
	return dims
}

// deferEditor draws the rename editor of cl at (relative to the rows area) with
// width w over the items.
func (c *ColumnList) deferEditor(gtx layout.Context, th *theme.Theme, cl Cell, at image.Point, w int) {
	m := op.Record(gtx.Ops)
	st := op.Offset(at).Push(gtx.Ops)
	egtx := gtx
	egtx.Constraints = layout.Exact(image.Pt(w, c.rowH))
	c.layoutEditor(egtx, th, cl)
	st.Pop()
	op.Defer(gtx.Ops, m.Stop())
}

// tileLineH is the height of a line of a tile's name.
func tileLineH(gtx layout.Context, th *theme.Theme) int {
	return int(math.Ceil(float64(gtx.Sp(th.TextSize)) * 1.25))
}

// tileGrid returns the tiles per row in avail px for tiles of least pitch
// minW (gap included) and their pitch: the row is filled, what is left
// shared by the tiles, as Explorer does (less than per px stays free).
func tileGrid(avail, minW int) (per, pitch int) {
	per = max(avail/max(minW, 1), 1)
	return per, max(avail/per, minW)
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
	c.tilePer, c.tileW = tileGrid(c.width-c.barW, gtx.Dp(spec.width)+c.gapW)
	c.tileH = 3*pad + iconPx + tileNameLines*lineH + pad + c.gapW
	c.setTileRows(rows, iconPx)
	c.labelFirst, c.handles = -1, c.handles[:0]
	editLine, editSlot, editY, editW := -1, 0, 0, 0
	defer c.layoutBand(gtx, th)
	c.anchorBefore()
	defer c.anchorAfter()
	dims := ls.Layout(gtx, c.tileLines(), func(gtx layout.Context, line int) layout.Dimensions {
		if c.isHeader(line) {
			return c.layoutGroupHeader(gtx, th, c.groupAtLine(line))
		}
		first, cnt := c.lineItems(line)
		// The band of the pictures is as high as the highest one; each
		// stands at its bottom, the names follow right below it.
		band := c.bandH(line)
		cell := image.Pt(max(c.tileW-c.gapW, 1), c.lineH(line)-c.gapW)
		nameY := 2*pad + band
		for s := range cnt {
			i := first + s
			if i >= rows.N {
				break
			}
			cl := rows.Cell(i, 0)
			st := op.Offset(image.Pt(s*c.tileW, 0)).Push(gtx.Ops)
			c.fillCell(gtx, th, rows, i, cell)
			h := band
			if rows.IconHeight != nil {
				h = min(max(rows.IconHeight(i, iconPx), 1), band)
			}
			iconR := image.Rect((cell.X-iconPx)/2, pad+band-h, (cell.X+iconPx)/2, pad+band)
			if rows.Icon != nil {
				c.drawTileIcon(gtx, rows.Icon(i, iconPx), image.Rect(0, pad, cell.X, pad+band), iconPx)
			}
			nameR := image.Rect(iconR.Min.X, nameY, iconR.Max.X, nameY+lineH)
			if i == c.renameRow {
				editLine, editSlot, editY, editW = line, s, nameY, cell.X
			} else {
				nameR = c.layoutTileName(gtx, th, cl, image.Rect(pad, nameY, cell.X-pad, nameY+tileNameLines*lineH))
			}
			c.setHandle(i, iconR.Union(nameR))
			st.Pop()
		}
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, c.lineH(line))}
	})
	if p := c.list.Position; editLine >= 0 {
		// One line over the name, at least tileEditW wide, centred on the
		// tile and within the list.
		w := min(max(editW, gtx.Dp(tileEditW)), c.width-c.barW)
		x := editSlot*c.tileW + (editW-w)/2
		x = min(max(x, 0), c.width-c.barW-w)
		c.deferEditor(gtx, th, rows.Cell(c.renameRow, 0), image.Pt(x, c.lineTop(editLine)-c.lineTop(p.First)-p.Offset+editY), w)
	}
	return dims
}

// drawTileIcon draws ic as px×px (or ic.Size×ic.Size) at the bottom of
// band, in the middle across, cut to band.
func (c *ColumnList) drawTileIcon(gtx layout.Context, ic Icon, band image.Rectangle, px int) {
	s := px
	if ic.Size > 0 && ic.Size < px {
		s = ic.Size
	}
	defer clip.Rect(band).Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(band.Min.X+(band.Dx()-s)/2, band.Max.Y-s)).Push(gtx.Ops).Pop()
	igtx := gtx
	igtx.Constraints = layout.Exact(image.Pt(s, s))
	drawIcon(igtx, ic, 0, s)
}

// layoutTileName draws the name of a tile centred in box (up to two lines,
// the rest cut with an ellipsis) and returns the area it covers.
// A name that does not fit keeps its end: the first line shows the start,
// the last "…" and the end, where names of a series differ (numbers,
// extension).
func (c *ColumnList) layoutTileName(gtx layout.Context, th *theme.Theme, cl Cell, box image.Rectangle) image.Rectangle {
	name, marks := cl.shown()
	cl.Text = name // measured and cut as shown
	cut := c.tileNameCut(gtx, th, cl, box.Dx())
	if !cut.cut {
		return drawTileText(gtx, th, cl, name, marks, tileNameLines, box)
	}
	headMarks, tailMarks := cutMarks(marks, cut.head, cut.tail)
	lineH := box.Dy() / tileNameLines
	r := drawTileText(gtx, th, cl, cut.head, headMarks, 1, image.Rect(box.Min.X, box.Min.Y, box.Max.X, box.Min.Y+lineH))
	return r.Union(drawTileText(gtx, th, cl, cut.tail, tailMarks, 1, image.Rect(box.Min.X, box.Min.Y+lineH, box.Max.X, box.Max.Y)))
}

// tileLabel is the label of the name of cl in a tile.
func tileLabel(th *theme.Theme, cl Cell, s string, lines int) material.LabelStyle {
	lbl := material.Label(th.Theme, th.TextSize, s)
	lbl.Color = cl.Color
	if cl.Italic {
		lbl.Font.Style = font.Italic
	}
	lbl.MaxLines = lines
	lbl.Alignment = text.Middle
	return lbl
}

// drawTileText draws s with its marks (nil: none) centred in box in up to
// lines lines and returns the area it covers.
func drawTileText(gtx layout.Context, th *theme.Theme, cl Cell, s string, marks []bool, lines int, box image.Rectangle) image.Rectangle {
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: box.Size()}
	m := op.Record(gtx.Ops)
	lbl := tileLabel(th, cl, s, lines)
	var d layout.Dimensions
	if marks != nil {
		d = theme.LayoutMarked(lgtx, lbl, marks, th.Accent)
	} else {
		d = lbl.Layout(lgtx)
	}
	call := m.Stop()
	at := image.Pt(box.Min.X+(box.Dx()-d.Size.X)/2, box.Min.Y)
	st := op.Offset(at).Push(gtx.Ops)
	cr := clip.Rect{Max: d.Size}.Push(gtx.Ops)
	call.Add(gtx.Ops)
	cr.Pop()
	st.Pop()
	return image.Rectangle{Min: at, Max: at.Add(d.Size)}
}

// tileNameKey and tileNameCut are a name of a tile as cut for a width;
// cut is false for one that fits into tileNameLines lines.
type (
	tileNameKey struct {
		text      string
		w, size   int
		italic    bool
		textScale float32
	}
	tileNameCut struct {
		cut        bool
		head, tail string
	}
)

// maxTileNameCuts bounds the remembered cuts; beyond it they start anew.
const maxTileNameCuts = 4096

// tileNameCut returns how the text of cl (as shown) is cut for a box w wide,
// remembered: measuring it takes several layouts of the text.
func (c *ColumnList) tileNameCut(gtx layout.Context, th *theme.Theme, cl Cell, w int) tileNameCut {
	k := tileNameKey{text: cl.Text, w: w, size: gtx.Sp(th.TextSize), italic: cl.Italic, textScale: gtx.Metric.PxPerSp}
	if r, ok := c.nameCuts[k]; ok {
		return r
	}
	measure := func(s string, lines, w int) image.Point {
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(w, 1<<20)}
		m := op.Record(gtx.Ops)
		d := tileLabel(th, cl, s, lines).Layout(lgtx)
		m.Stop()
		return d.Size
	}
	var r tileNameCut
	if measure(cl.Text, 0, w).Y > measure(cl.Text, tileNameLines, w).Y {
		r.cut = true
		r.head, r.tail = cutTileName(cl.Text, w, func(s string) int { return measure(s, 1, 1<<20).X })
	}
	if len(c.nameCuts) >= maxTileNameCuts || c.nameCuts == nil {
		c.nameCuts = make(map[tileNameKey]tileNameCut)
	}
	c.nameCuts[k] = r
	return r
}

// cutTileName cuts s, which needs more than two lines w wide, into the
// first line, as much of the start as fits, and the second: "…" and as
// much of the end as fits, or the rest if it fits whole. width measures a
// text on one line.
func cutTileName(s string, w int, width func(string) int) (head, tail string) {
	rs := []rune(s)
	// The longest prefix that fits, at least one rune.
	lo, hi := 1, len(rs)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if width(string(rs[:mid])) <= w {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	head, rest := string(rs[:lo]), rs[lo:]
	if width(string(rest)) <= w {
		return head, string(rest)
	}
	// The longest end that fits after "…", possibly none.
	lo, hi = 0, len(rest)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if width("…"+string(rest[len(rest)-mid:])) <= w {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return head, "…" + string(rest[len(rest)-lo:])
}

// renameTextW is the width the editor needs for its text, with room to
// type.
func (c *ColumnList) renameTextW(gtx layout.Context, th *theme.Theme) int {
	return th.TextWidth(gtx, c.editor.Text()) + gtx.Dp(th.RowHeight)
}
