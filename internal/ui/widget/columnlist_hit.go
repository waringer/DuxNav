package widget

import (
	"math"

	"gioui.org/f32"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// RowAt returns the row at y (relative to the rows, as ListEvent.Pos) in
// ModeDetails and where y lies in it, from 0 at its top to 1 at its
// bottom. The row may be out of range; not for lists with
// Groups.
func (c *ColumnList) RowAt(y float32) (int, float32) {
	if c.rowH <= 0 {
		return -1, 0
	}
	v := (float32(c.list.Position.First*c.rowH+c.list.Position.Offset) + y) / float32(c.rowH)
	row := math.Floor(float64(v))
	return int(row), v - float32(row)
}

// RowTop returns the top of row i relative to the list (header included)
// and whether the row is visible.
func (c *ColumnList) RowTop(i int, th *theme.Theme, gtx layout.Context) (int, bool) {
	p := c.list.Position
	line := c.lineOf(i)
	if c.rowH <= 0 || line < p.First || (p.Count > 0 && line >= p.First+p.Count) {
		return 0, false
	}
	header := gtx.Dp(th.RowHeight) + gtx.Dp(4)
	return header + c.lineTop(line) - c.lineTop(p.First) - p.Offset, true
}

// rowAt returns the row at y (relative to the rows area); it may be out of
// range, -1 on the header of a group.
func (c *ColumnList) rowAt(y float32) int {
	if c.grouped() {
		row, header := c.itemOfLine(c.rowOf(c.contentMain(y)))
		if header {
			return -1
		}
		return row
	}
	return c.list.Position.First + (int(y)+c.list.Position.Offset)/c.rowH
}

// itemAt returns the item a click at p (relative to the rows area) hits,
// -1 for the free area (n items): below the rows, beside icon and name with
// NameOnly, outside the handles in the other modes.
func (c *ColumnList) itemAt(gtx layout.Context, p f32.Point, n int) int {
	row := c.rowAt(p.Y)
	if c.Mode != ModeDetails {
		row = c.gridItemAt(p, n)
	}
	if row < 0 || row >= n {
		return -1
	}
	if c.nameOnly() && !c.onNameHandle(gtx, row, p.X) {
		return -1
	}
	return row
}

// hoverAt returns the item under the mouse as the list stands, -1 if none:
// not while a button is down, a band is drawn or over the scrollbar.
func (c *ColumnList) hoverAt(gtx layout.Context, n int) int {
	if !c.ptrIn || c.press.active || c.band.active || c.rowH <= 0 {
		return -1
	}
	p := c.ptr
	if c.Mode == ModeList && onScrollbar(&c.list, p.Y, c.rowsH, c.barW) ||
		c.Mode != ModeList && onScrollbar(&c.list, p.X, c.width, c.barW) {
		return -1
	}
	return c.itemAt(gtx, p, n)
}

// hoverHeadAt is hoverAt for the headers of groups.
func (c *ColumnList) hoverHeadAt() int {
	if !c.ptrIn || c.press.active || c.band.active || onScrollbar(&c.list, c.ptr.X, c.width, c.barW) {
		return -1
	}
	return c.headerAt(c.ptr.Y)
}

// Hovered returns the item drawn under the mouse, -1 if none.
func (c *ColumnList) Hovered() int { return c.hov - 1 }
