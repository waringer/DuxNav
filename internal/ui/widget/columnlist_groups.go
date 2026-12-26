package widget

import (
	"image"
	"sort"
	"strconv"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// RowGroup is a group of neighbouring items with a header line above: the
// N items from First on.
type RowGroup struct {
	Label     string
	First, N  int
	Collapsed bool // none of its N items is in the list; First is the one below
}

// With Groups, the lines of ModeDetails (for the icon modes see
// tilegroups.go) are the header of the first group,
// its rows, the header of the next one and so on. Items keep their numbers;
// lineOf and itemOfLine convert. The headers belong to no item: a click on
// one is reported as GroupClicked, the other mouse buttons as on the free
// area.

// groupHeadPad is how much higher the header of a group is than a line of
// text.
const groupHeadPad unit.Dp = 4

// grouped reports whether the list shows Groups.
func (c *ColumnList) grouped() bool { return c.Mode != ModeList && len(c.Groups) > 0 }

// groupLine returns the line of the header of group g.
func (c *ColumnList) groupLine(g int) int { return c.linesOfGroups().head[g] }

// groupAtLine returns the last group whose header is not below line l, at
// least the first one.
func (c *ColumnList) groupAtLine(l int) int {
	head := c.linesOfGroups().head
	return max(sort.Search(len(head), func(g int) bool { return head[g] > l })-1, 0)
}

// groupOf returns the group of item i.
func (c *ColumnList) groupOf(i int) int {
	return max(sort.Search(len(c.Groups), func(g int) bool { return c.Groups[g].First > i })-1, 0)
}

// lineOf returns the line of item i.
func (c *ColumnList) lineOf(i int) int {
	if !c.grouped() {
		return i / c.PerLine()
	}
	g := c.groupOf(i)
	return c.groupLine(g) + 1 + (i-c.Groups[g].First)/c.PerLine()
}

// firstLineOf is lineOf, or the line of the header above item i if it is
// in the first line of its group.
func (c *ColumnList) firstLineOf(i int) int {
	l := c.lineOf(i)
	if c.isHeader(l - 1) {
		l--
	}
	return l
}

// itemOfLine returns the first item in line l. For the header of a group it
// is the first item below, and header is true. The item may be out of range.
func (c *ColumnList) itemOfLine(l int) (i int, header bool) {
	if !c.grouped() {
		return l * c.PerLine(), false
	}
	if l < 0 {
		return l * c.PerLine(), false
	}
	g := c.groupAtLine(l)
	if l == c.groupLine(g) {
		return c.Groups[g].First, true
	}
	return c.Groups[g].First + (l-c.groupLine(g)-1)*c.PerLine(), false
}

// headerAt returns the group whose header is at y (relative to the rows
// area), -1 if none.
func (c *ColumnList) headerAt(y float32) int {
	if !c.grouped() || c.rowH <= 0 {
		return -1
	}
	if l := c.rowOf(max(c.contentMain(y), 0)); l == c.groupLine(c.groupAtLine(l)) {
		return c.groupAtLine(l)
	}
	return -1
}

// groupedTop is lineTop with Groups in ModeDetails.
func (c *ColumnList) groupedTop(l int) int {
	if l <= 0 {
		return l * c.rowH
	}
	heads := c.groupAtLine(l-1) + 1 // above line l
	return heads*c.groupH + (l-heads)*c.rowH
}

// groupedLineAt is rowOf with Groups in ModeDetails, for y >= 0.
func (c *ColumnList) groupedLineAt(y int) int {
	top := func(g int) int { return c.Groups[g].First*c.rowH + g*c.groupH }
	g := max(sort.Search(len(c.Groups), func(g int) bool { return top(g) > y })-1, 0)
	if y -= top(g); y < c.groupH {
		return c.groupLine(g)
	}
	return c.groupLine(g) + 1 + (y-c.groupH)/max(c.rowH, 1)
}

// PageFrom returns the item a page key goes to from item i, dir +1 down or
// -1 up. It may be out of range.
func (c *ColumnList) PageFrom(i, dir int) int {
	if !c.grouped() || c.rowH <= 0 {
		return i + dir*c.PageItems()
	}
	if c.Mode.Tiles() {
		return c.tilePage(i, dir)
	}
	// A page of px, as much as PageItems lines without Groups: the headers
	// in between take their room. A row only partly in it is not reached.
	page := max(c.rowsH/c.rowH, 1) * c.rowH
	y := c.lineTop(c.lineOf(i)) + dir*page
	if dir < 0 {
		y += c.rowH - 1
	}
	to, header := c.itemOfLine(c.rowOf(max(y, 0)))
	if header && dir > 0 {
		to-- // the end of the group before
	}
	if dir > 0 {
		return max(to, i+1)
	}
	return min(to, i-1)
}

// bandRows returns, in ModeDetails, the rows between the content px y0 (the start of a
// rubber band) and y1, in that order; none if there are only headers.
func (c *ColumnList) bandRows(y0, y1 int) (from, to int, none bool) {
	lo, _ := c.itemOfLine(c.rowOf(min(y0, y1)))
	hi, header := c.itemOfLine(c.rowOf(max(y0, y1)))
	if header {
		hi--
	}
	if hi < lo {
		return lo, lo, true
	}
	if y1 < y0 {
		return hi, lo, false
	}
	return lo, hi, false
}

// layoutGroupHeader draws the header of group g: the expander, its label, the
// number of its items and a rule up to the right edge. It does not scroll sideways.
func (c *ColumnList) layoutGroupHeader(gtx layout.Context, th *theme.Theme, g int) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, c.groupH)
	gr := c.Groups[g]
	if g == c.hovHead-1 {
		theme.Fill(gtx, th.Hover, size)
	}
	e := Expanded
	if gr.Collapsed {
		e = Collapsed
	}
	drawExpander(gtx, th, e, 0, c.groupH)
	slot := min(iconSlot(gtx, th), size.X)
	defer op.Offset(image.Pt(slot, 0)).Push(gtx.Ops).Pop()
	size.X -= slot
	count := "(" + strconv.Itoa(gr.N) + ")"
	pad := gtx.Dp(th.Pad)
	countW := min(th.TextWidth(gtx, count)+pad, size.X)
	// Bold is wider than measured by TextWidth.
	labelW := min(cellTextSize(gtx, th, Cell{Text: gr.Label, bold: true}, 0).X+2*pad, size.X-countW)
	tgtx := gtx
	tgtx.Constraints = layout.Exact(image.Pt(labelW, size.Y))
	th.TextWeight(tgtx, gr.Label, text.Start, th.Accent, font.Bold)
	st := op.Offset(image.Pt(labelW-pad, 0)).Push(gtx.Ops)
	tgtx.Constraints = layout.Exact(image.Pt(countW+pad, size.Y))
	th.Text(tgtx, count, text.Start, th.FgDim)
	st.Pop()
	if x := labelW + countW; x < size.X-pad {
		st := op.Offset(image.Pt(x, size.Y/2)).Push(gtx.Ops)
		theme.Fill(gtx, th.Border, image.Pt(size.X-pad-x, max(gtx.Dp(1), 1)))
		st.Pop()
	}
	return layout.Dimensions{Size: image.Pt(size.X+slot, size.Y)}
}
