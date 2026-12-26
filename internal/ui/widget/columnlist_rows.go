package widget

import (
	"image"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// draw draws the text of c in the exact constraints of gtx.
func (c Cell) draw(gtx layout.Context, th *theme.Theme, align text.Alignment) {
	style := font.Regular
	if c.Italic {
		style = font.Italic
	}
	s, marks := c.shown()
	th.TextMarked(gtx, s, marks, align, c.Color, font.Normal, style)
}

// iconSize is the size of the icons in ModeDetails.
func (rows Rows) iconSize(th *theme.Theme) unit.Dp {
	if rows.IconSize > 0 {
		return rows.IconSize
	}
	return th.IconSize
}

// iconSlot is the width of the slot of the icon in ModeDetails.
func (rows Rows) iconSlot(gtx layout.Context, th *theme.Theme) int {
	return gtx.Dp(th.Pad) + gtx.Dp(rows.iconSize(th))
}

// nameSlot returns the indent of row i in the first column, px, and
// whether an icon slot follows it.
func (rows Rows) nameSlot(gtx layout.Context, th *theme.Theme, i int) (int, bool) {
	indent := 0
	if rows.Indent != nil {
		indent = rows.Indent(i) * iconSlot(gtx, th)
	}
	if rows.Expander != nil {
		indent += iconSlot(gtx, th) // the slot of the expander
	}
	return indent, rows.Icon != nil && (rows.NoIcon == nil || !rows.NoIcon(i))
}

// TextX returns where the text of row i starts in the first column, px.
func (rows Rows) TextX(gtx layout.Context, th *theme.Theme, i int) int {
	x, icon := rows.nameSlot(gtx, th, i)
	if icon {
		x += rows.iconSlot(gtx, th)
	}
	return x
}

func (c *ColumnList) layoutRows(gtx layout.Context, th *theme.Theme, rows Rows) layout.Dimensions {
	theme.Fill(gtx, th.Bg, gtx.Constraints.Max)
	// The row handler must be a parent area of the list: the list's own
	// scroll handler is topmost, and Gio does not deliver pointer events to
	// sibling handlers below it, only to ancestors.
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	defer area.Pop()
	event.Op(gtx.Ops, &c.rowTag)
	switch c.Mode {
	case ModeList:
		return c.layoutListItems(gtx, th, rows)
	case ModeIcons, ModeLargeIcons, ModeXLargeIcons, ModeHugeIcons:
		return c.layoutTiles(gtx, th, rows)
	}

	ls := material.List(th.Theme, &c.list)
	c.width, c.barW = gtx.Constraints.Max.X, gtx.Dp(ls.Width())
	c.rowsH = gtx.Constraints.Max.Y
	defer c.layoutBand(gtx, th)
	c.anchorBefore()
	defer c.anchorAfter()
	nameOnly := c.nameOnly()
	lines := rows.N
	if c.grouped() {
		lines += len(c.Groups)
	}
	return ls.Layout(gtx, lines, func(gtx layout.Context, line int) layout.Dimensions {
		i, header := c.itemOfLine(line)
		if header {
			return c.layoutGroupHeader(gtx, th, c.groupAtLine(line))
		}
		size := image.Pt(gtx.Constraints.Max.X, c.rowH)
		// The selection and the cursor cover the row, or with NameOnly its
		// icon and name (over the stripes).
		mark, markX := size, 0
		if nameOnly {
			l, r := c.nameHandle(gtx, i)
			markX, mark.X = l-c.scrollX, max(r-l, 0)
		}
		selected := rows.Selected != nil && rows.Selected(i)
		if i%2 == 1 && (!selected || nameOnly) {
			theme.Fill(gtx, th.BgAlt, size)
		}
		mst := op.Offset(image.Pt(markX, 0)).Push(gtx.Ops)
		if selected {
			sel := th.Sel
			if rows.Inactive {
				sel = th.SelInactive
			}
			theme.Fill(gtx, sel, mark)
		}
		if i == c.hov-1 {
			theme.Fill(gtx, th.Hover, mark)
		}
		if i == rows.Cursor {
			frame := th.CursorInactive
			if rows.Focused {
				frame = th.Cursor
			}
			theme.Frame(gtx, frame, mark, gtx.Dp(1))
		}
		mst.Pop()
		x := -c.scrollX
		for j, col := range c.Columns {
			w := c.colPx(gtx, j)
			if x >= size.X {
				break
			}
			if x+w <= 0 {
				x += w // scrolled out to the left
				continue
			}
			cl := rows.Cell(i, j)
			st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
			cgtx := gtx
			cgtx.Constraints = layout.Exact(image.Pt(w, c.rowH))
			slot := 0
			if j == 0 {
				indent, icon := rows.nameSlot(gtx, th, i)
				if rows.Expander != nil {
					drawExpander(cgtx, th, rows.Expander(i), indent-iconSlot(gtx, th), c.rowH)
				}
				if icon {
					// The icon slot: text and rename editor follow it.
					px := gtx.Dp(rows.iconSize(th))
					drawIcon(cgtx, rows.Icon(i, px), indent+gtx.Dp(th.Pad), px)
				}
				slot = rows.TextX(gtx, th, i)
			}
			if slot > 0 {
				cgtx.Constraints = layout.Exact(image.Pt(max(w-slot, 0), c.rowH))
			}
			tst := op.Offset(image.Pt(slot, 0)).Push(gtx.Ops)
			if j == c.EditCol && i == c.renameRow {
				c.editX = x + slot
				// One line of text high, also in a higher row.
				est := op.Offset(image.Pt(0, c.textTop())).Push(gtx.Ops)
				cgtx.Constraints = layout.Exact(image.Pt(cgtx.Constraints.Max.X, c.textH))
				c.layoutEditor(cgtx, th, cl)
				est.Pop()
			} else {
				cl.draw(cgtx, th, col.Align)
				if cl.Frame {
					theme.Frame(cgtx, th.Accent, cgtx.Constraints.Max, gtx.Dp(1))
				}
			}
			tst.Pop()
			st.Pop()
			x += w
		}
		return layout.Dimensions{Size: size}
	})
}
