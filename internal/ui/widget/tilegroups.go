package widget

// With Groups the lines of the icon modes are, as in ModeDetails, headers
// and rows: every group starts a new row of tiles, and its last one may be
// partly filled. The heights of the rows are those of tileRows.

// groupLines holds the lines of the headers for Groups and PerLine.
type groupLines struct {
	of     *RowGroup // the first of Groups
	n, per int
	head   []int // the line of the header of each group
	lines  int   // of all groups
}

// shown is the number of items of the group in the list.
func (g RowGroup) shown() int {
	if g.Collapsed {
		return 0
	}
	return g.N
}

// firstGroup identifies Groups, which are replaced whenever they change;
// nil if the list shows none.
func (c *ColumnList) firstGroup() *RowGroup {
	if !c.grouped() {
		return nil
	}
	return &c.Groups[0]
}

// linesOfGroups returns the lines of the headers of Groups.
func (c *ColumnList) linesOfGroups() *groupLines {
	t, per := &c.groupLines, c.PerLine()
	if of := c.firstGroup(); t.of != of || t.n != len(c.Groups) || t.per != per {
		*t = groupLines{of: of, n: len(c.Groups), per: per, head: t.head[:0]}
		for _, g := range c.Groups {
			t.head = append(t.head, t.lines)
			t.lines += 1 + (g.shown()+per-1)/per
		}
	}
	return t
}

// isHeader reports whether line l is the header of a group.
func (c *ColumnList) isHeader(l int) bool {
	return c.grouped() && l >= 0 && l == c.groupLine(c.groupAtLine(l))
}

// lineItems returns the first item of line l and how many there are, none
// in the header of a group. Without Groups the last line counts as full.
func (c *ColumnList) lineItems(l int) (first, n int) {
	first, header := c.itemOfLine(l)
	switch {
	case !c.grouped():
		return first, c.PerLine()
	case header || l < 0:
		return first, 0
	}
	g := c.Groups[c.groupAtLine(l)]
	return first, max(min(g.First+g.shown()-first, c.PerLine()), 0)
}

// slotOf returns the place of item i in its line.
func (c *ColumnList) slotOf(i int) int {
	if c.grouped() {
		i -= c.Groups[c.groupOf(i)].First
	}
	return i % c.PerLine()
}

// keptSlot is the place in the line RowFrom started from when it went to
// item, in a line too short for it.
type keptSlot struct{ item, slot int }

// RowFrom returns the item a line below (dir +1) or above (-1) item i of n,
// at the same place in the line or the last one of a shorter line; i if
// there is no such line. With Groups it skips their headers and goes back
// to the place after shorter lines.
func (c *ColumnList) RowFrom(i, dir, n int) int {
	pl := c.PerLine()
	if !c.grouped() {
		switch {
		case dir < 0 && i >= pl:
			return i - pl
		case dir > 0 && i/pl < (n-1)/pl:
			return min(i+pl, n-1)
		}
		return i
	}
	l := c.rowLine(c.lineOf(i)+dir, dir)
	if l < 0 {
		return i
	}
	slot := c.slotOf(i)
	if c.kept.slot > slot && c.kept.item == i {
		slot = c.kept.slot
	}
	first, cnt := c.lineItems(l)
	to := first + min(slot, cnt-1)
	c.kept = keptSlot{to, slot}
	return to
}

// rowLine returns line l or, if it is a header, the next row in direction
// dir; -1 if there is none.
func (c *ColumnList) rowLine(l, dir int) int {
	for l >= 0 && l < c.linesOfGroups().lines {
		if !c.isHeader(l) {
			return l
		}
		l += dir
	}
	return -1
}

// tilePage is PageFrom in the icon modes with Groups: a page of px, rounded
// to the row nearer to item i, at the same place in the line.
func (c *ColumnList) tilePage(i, dir int) int {
	at := c.lineOf(i)
	page := max(c.rowsH-c.lineH(at), 1)
	y := max(c.lineTop(at)+dir*page, 0)
	l := min(c.rowOf(y), c.linesOfGroups().lines)
	if dir < 0 && c.lineTop(l) < y {
		l++
	}
	for l != at && c.isHeader(l) {
		l -= dir
	}
	if (l-at)*dir <= 0 { // at least one row
		l = c.rowLine(at+dir, dir)
	}
	if first, n := c.lineItems(l); l >= 0 && n > 0 {
		return first + min(c.slotOf(i), n-1)
	}
	if dir < 0 {
		return 0
	}
	last := c.Groups[len(c.Groups)-1]
	return last.First + last.shown() - 1
}

// tileBand sets the items a rubber band covers in the icon modes with
// Groups: those whose line and place in it lie between its corners a and b
// (line*PerLine + place).
func (c *ColumnList) tileBand(ev *ListEvent, a, b int) {
	pl := c.PerLine()
	split := func(i int) (line, slot int) {
		slot = (i%pl + pl) % pl
		return (i - slot) / pl, slot
	}
	la, sa := split(a)
	lb, sb := split(b)
	l0, l1, s0, s1 := min(la, lb), max(la, lb), min(sa, sb), max(sa, sb)
	// The item at a corner, seen from there towards the other one.
	corner := func(l, slot, dir int) int {
		l = c.rowLine(min(max(l, 0), c.linesOfGroups().lines-1), dir)
		if l < 0 {
			return 0 // only headers: nothing is hit
		}
		first, n := c.lineItems(l)
		return first + min(slot, n-1)
	}
	dir := 1
	if lb < la {
		dir = -1
	}
	ev.Index, ev.To = corner(la, sa, dir), corner(lb, sb, -dir)
	first, _ := c.itemOfLine(max(l0, 0))
	end, _ := c.itemOfLine(max(l1, 0) + 1)
	ev.Span = [2]int{first, max(end-1, first)}
	ev.Hit = func(i int) bool {
		l, s := c.lineOf(i), c.slotOf(i)
		return l >= l0 && l <= l1 && s >= s0 && s <= s1
	}
}
