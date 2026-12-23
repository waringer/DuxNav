package widget

import (
	"image"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// layoutTextTip shows the label under the pointer in full, right over it,
// if it is cut, as the tree was just laid out.
func (t *Tree) layoutTextTip(gtx layout.Context, th *theme.Theme, rows TreeRows) {
	t.tip.Wake, t.tip.Room = t.Wake, t.TipRoom
	if rows.NoTips || t.press.active || t.renameRow >= 0 {
		t.tip.Hide()
		return
	}
	i := t.hoverAt(rows.N)
	top, visible := t.RowTop(i)
	if i < 0 || !visible {
		t.tip.Leave()
		return
	}
	r := rows.Row(i)
	cl := Cell{Text: r.Label, Color: th.Fg, MarkBlanks: r.MarkBlanks, bold: r.Bold}
	if r.Dim {
		cl.Color = th.FgDim
	}
	x := min(t.labelX(gtx, th, r), t.rowW)
	cut := cellTextSize(gtx, th, cl, 0).X+2*gtx.Dp(th.Pad) > t.rowW-x
	t.tip.Layout(gtx, th, textTipKey{row: i, text: cl.Text}, cl, image.Rect(x, top, t.rowW, top+t.rowH), cut)
}

// labelX is where the label of r starts in its row, its padding included.
func (t *Tree) labelX(gtx layout.Context, th *theme.Theme, r TreeRow) int {
	x := (r.Depth + 1) * t.indent
	if r.Icon != nil {
		x += iconSlot(gtx, th) - gtx.Dp(th.Pad) // the icon sits where the text would start
	}
	return x
}

// TipShown returns the label shown in full in the last layout and the area
// of that tip, relative to the tree; "" if none.
func (t *Tree) TipShown() (string, image.Rectangle) { return t.tip.Drawn() }

// layoutTextTip shows the name of the tab under the pointer in full if it is
// cut: above the bar, as on the tab it would cover the ×. items are those
// just laid out.
func (b *TabBar) layoutTextTip(gtx layout.Context, th *theme.Theme, items []TabItem) {
	b.nameTip.Wake = b.Wake
	b.nameTip.Room = b.TipRoom
	if b.TipRoom.Empty() {
		b.nameTip.Room = image.Rect(0, -1<<20, gtx.Constraints.Max.X, 0)
	}
	b.nameTip.Room.Max.Y = 0 // more lines grow upwards
	if b.NoTips || b.drag > 0 {
		b.nameTip.Hide()
		return
	}
	i := -1
	if b.ptrIn {
		i = b.tabAt(b.ptr)
	}
	if i < 0 {
		b.nameTip.Leave()
		return
	}
	r := b.tabs[i]
	// The × drawn over the end of a name that fits does not count as a cut.
	cut := tabNaturalWidth(gtx, th, items[i], b.Close) > r.Dx()
	cl := Cell{Text: items[i].Label, Color: th.Fg}
	b.nameTip.Layout(gtx, th, textTipKey{row: i, text: cl.Text}, cl, image.Rect(r.Min.X, -gtx.Dp(th.RowHeight), r.Max.X, 0), cut)
}

// NameTipShown returns the tab name shown in full in the last layout and the
// area of that tip, relative to the bar; "" if none.
func (b *TabBar) NameTipShown() (string, image.Rectangle) { return b.nameTip.Drawn() }
