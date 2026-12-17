package widget

// scrollAnchor holds the line of an item at a place in the list (Back:
// the list as it was). It is applied in every layout, so the line stays
// there while the heights of the rows of tiles arrive or the list changes
// size, until anything else moves the list (wheel, scrollbar, cursor).
type scrollAnchor struct {
	on   bool
	item int // the item whose line is held
	top  int // where its line goes: px below the top of the list
	// The position the last layout left, once there was one (laid): a
	// different one before the next layout means the list was moved.
	laid       bool
	first, off int
	contentTop int // the content px applied before the layout
}

// AnchorItem puts the line of item i top px below the top of the list (may
// be negative or beyond the list: the cursor out of view) and keeps it
// there until the list is moved otherwise.
func (c *ColumnList) AnchorItem(i, top int) {
	c.setMode(c.Mode)
	c.anchor = scrollAnchor{on: true, item: max(i, 0), top: top}
}

// Anchored reports whether an anchor holds the list (AnchorItem).
func (c *ColumnList) Anchored() bool { return c.anchor.on }

// ItemTop returns how far the line of item i is below the top of the
// list as last laid out, px; ok is false before the first layout.
func (c *ColumnList) ItemTop(i int) (top int, ok bool) {
	if !c.laidOut {
		return 0, false
	}
	p := c.list.Position
	return c.lineTop(max(i, 0)/c.PerLine()) - (c.lineTop(p.First) + p.Offset), true
}

// anchorBefore sets the position of the list for the anchor, right before
// the list is laid out; the sizes of this layout are set.
func (c *ColumnList) anchorBefore() {
	a := &c.anchor
	if !a.on {
		return
	}
	p := &c.list.Position
	if a.laid && (p.First != a.first || p.Offset != a.off) {
		a.on = false // moved since: by the wheel, the scrollbar, the cursor
		return
	}
	y := max(c.lineTop(a.item/c.PerLine())-a.top, 0)
	p.First = max(c.rowOf(y), 0)
	p.Offset = y - c.lineTop(p.First)
	p.BeforeEnd = true
	a.contentTop = y
}

// anchorAfter keeps the anchor if the layout left the list where it was
// put, else (the list scrolled in the layout, or stopped at its end) it
// lets go.
func (c *ColumnList) anchorAfter() {
	c.laidOut = true
	a := &c.anchor
	if !a.on {
		return
	}
	p := c.list.Position
	if c.lineTop(p.First)+p.Offset != a.contentTop {
		a.on = false
		return
	}
	a.laid, a.first, a.off = true, p.First, p.Offset
}
