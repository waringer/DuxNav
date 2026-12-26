package widget

import (
	"image"

	"gioui.org/layout"
	"gioui.org/text"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// layoutTextTip shows the text under the pointer in full if it is cut
// (TextTips), as the list was just laid out.
func (c *ColumnList) layoutTextTip(gtx layout.Context, th *theme.Theme, rows Rows) {
	if !c.TextTips {
		return
	}
	c.tip.Wake, c.tip.Room = c.Wake, c.TipRoom
	if rows.NoTips || c.press.active || c.band.active || c.renameRow >= 0 {
		c.tip.Hide()
		return
	}
	row, col, r, ok := c.textAt(gtx, th, rows)
	if !ok {
		c.tip.Leave()
		return
	}
	cl := rows.Cell(row, col)
	if c.Mode.Tiles() {
		shown := cl
		shown.Text, _ = cl.shown() // cut as shown
		cut := c.tileNameCut(gtx, th, shown, r.Dx()).cut
		c.tip.LayoutTile(gtx, th, textTipKey{row, col, cl.Text}, cl, r, gtx.Dp(tileEditW), gtx.Dp(tilePad), cut)
		return
	}
	// The edges of the text as drawn uncut. One that fits its cell may
	// still reach beyond the list (scrolled sideways).
	pad := gtx.Dp(th.Pad)
	w := cellTextSize(gtx, th, cl, 0).X + 2*pad
	cut := w > r.Dx()
	if !cut {
		if c.Mode == ModeDetails && c.Columns[col].Align == text.End {
			r.Min.X = r.Max.X - w
		}
		right := c.width
		if c.Mode == ModeDetails && c.vscrolls() {
			right -= c.barW
		}
		cut = r.Min.X+pad < 0 || r.Min.X+w-pad > right
	}
	r.Min.X = max(r.Min.X, 0)
	c.tip.Layout(gtx, th, textTipKey{row, col, cl.Text}, cl, r, cut && cl.Text != "")
}

// textAt returns the cell under the pointer and the area of its text,
// padding included, relative to the list (header included). In the icon modes
// that is the box of the lines of the name, without padding, moved into the
// list if it reaches beyond its top or bottom; the icon counts as the text.
func (c *ColumnList) textAt(gtx layout.Context, th *theme.Theme, rows Rows) (row, col int, r image.Rectangle, ok bool) {
	if !c.ptrIn || c.rowH <= 0 || rows.Cell == nil {
		return 0, 0, r, false
	}
	p := c.ptr
	switch c.Mode {
	case ModeDetails:
		// Not by itemAt: with NameOnly it knows the first column only.
		row, col = c.rowAt(p.Y), c.columnAt(gtx, p.X)
		if row < 0 || row >= rows.N || col < 0 || onScrollbar(&c.list, p.X, c.width, c.barW) {
			return 0, 0, r, false
		}
		x := -c.scrollX
		for j := range col {
			x += c.colPx(gtx, j)
		}
		r = image.Rect(x, c.textTop(), x+c.colPx(gtx, col), c.textTop()+c.textH)
		if col == 0 {
			r.Min.X = min(r.Min.X+rows.TextX(gtx, th, row), r.Max.X)
		}
		pos := c.list.Position
		return row, col, r.Add(image.Pt(0, c.headerH+c.lineTop(c.lineOf(row))-c.lineTop(pos.First)-pos.Offset)), true
	case ModeList:
		if onScrollbar(&c.list, p.Y, c.rowsH, c.barW) {
			return 0, 0, r, false
		}
		row = c.gridItemAt(p, rows.N)
		o, visible := c.cellOrigin(row)
		if !visible {
			return 0, 0, r, false
		}
		r = image.Rect(0, 0, c.cellW(), c.rowH)
		if rows.Icon != nil {
			r.Min.X = min(iconSlot(gtx, th), r.Max.X)
		}
		return row, 0, r.Add(o), true
	default: // tiles, see layoutTiles
		if onScrollbar(&c.list, p.X, c.width, c.barW) {
			return 0, 0, r, false
		}
		row = c.gridItemAt(p, rows.N)
		o, visible := c.cellOrigin(row)
		if !visible {
			return 0, 0, r, false
		}
		pad, h := gtx.Dp(tilePad), tileNameLines*tileLineH(gtx, th)
		y := o.Y + 2*pad + c.bandH(c.lineOf(row))
		y = max(min(y, c.rowsH-h-pad), pad)
		return row, 0, image.Rect(o.X+pad, y, o.X+c.cellSize(row).X-pad, y+h), true
	}
}

// vscrolls reports whether the rows scroll, so that the scrollbar shows.
func (c *ColumnList) vscrolls() bool {
	p := c.list.Position
	return p.First > 0 || p.Offset > 0 || p.BeforeEnd
}

// TipShown returns the text shown in full over its cell in the last layout
// and the area of that tip, relative to the list; "" if none.
func (c *ColumnList) TipShown() (string, image.Rectangle) { return c.tip.Drawn() }
