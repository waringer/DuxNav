package widget

import "sort"

// tileRows holds the tops of the rows of tiles, whose heights follow their
// pictures (Rows.IconHeight): the band of the pictures of a row is as high
// as its highest one. The tops are summed up on demand, as far as they are
// asked for, and start anew when the items, the sizes or the heights
// change.
type tileRows struct {
	key    tileRowsKey
	iconH  func(i, px int) int // nil: all rows are tileH high
	n      int
	groups *RowGroup // the first of Groups the tops are for, nil: none
	tops   []int     // tops[l] is the top of line l, content px; tops[0] is 0
	fixedH int       // height of a row without its band of pictures
}

// tileRowsKey is what the tops depend on.
type tileRowsKey struct {
	content, ver     uint64
	n, per, px, rowH int
	on               bool
}

// setTileRows starts the tops anew if rows or the sizes of the tiles
// changed; tileH, tilePer and the icon size px are those of this layout.
func (c *ColumnList) setTileRows(rows Rows, px int) {
	t := &c.tileRows
	k := tileRowsKey{rows.Content, rows.IconHeightVer, rows.N, c.tilePer, px, c.tileH, rows.IconHeight != nil}
	if k == t.key && t.tops != nil && t.groups == c.firstGroup() {
		return
	}
	t.key, t.iconH, t.n = k, rows.IconHeight, rows.N
	t.fixedH = c.tileH - px
	t.groups, t.tops = c.firstGroup(), append(t.tops[:0], 0)
}

// variable reports whether the lines differ in height (rows of tiles
// with IconHeight or below headers).
func (c *ColumnList) variable() bool {
	return c.Mode.Tiles() && (c.tileRows.iconH != nil || c.grouped())
}

// tileLines is the number of rows of tiles, with the headers of Groups.
func (c *ColumnList) tileLines() int {
	if c.grouped() {
		return c.linesOfGroups().lines
	}
	pl := c.PerLine()
	return (c.tileRows.n + pl - 1) / pl
}

// bandH is the height of the band of pictures of row l of tiles: that of
// its highest picture.
func (c *ColumnList) bandH(l int) int {
	t := &c.tileRows
	px := t.key.px
	if t.iconH == nil {
		return px
	}
	first, n := c.lineItems(l)
	h := 0
	for i := first; i < min(first+n, t.n) && h < px; i++ {
		h = max(h, min(max(t.iconH(i, px), 1), px))
	}
	if h == 0 {
		return px
	}
	return h
}

// lineTop is the top of line l along the scroll axis, content px. Beyond
// the last row of tiles the rows are tileH high.
func (c *ColumnList) lineTop(l int) int {
	if c.grouped() && c.Mode == ModeDetails {
		return c.groupedTop(l)
	}
	if !c.variable() || l <= 0 {
		return l * c.lineSize()
	}
	t := &c.tileRows
	if g := c.firstGroup(); g != t.groups || len(t.tops) == 0 { // changed since the last layout
		t.groups, t.tops = g, append(t.tops[:0], 0)
	}
	n := min(l, c.tileLines())
	for len(t.tops) <= n {
		k := len(t.tops) - 1
		h := c.groupH
		if !c.isHeader(k) {
			h = t.fixedH + c.bandH(k)
		}
		t.tops = append(t.tops, t.tops[k]+h)
	}
	return t.tops[n] + (l-n)*c.tileH
}

// lineH is the height of line l along the scroll axis, px.
func (c *ColumnList) lineH(l int) int {
	if !c.variable() {
		return c.lineSize()
	}
	return c.lineTop(l+1) - c.lineTop(l)
}

// rowOf returns the line at content coordinate y along the scroll axis
// (the row in ModeDetails); it may lie outside the lines.
func (c *ColumnList) rowOf(y int) int {
	ls := max(c.lineSize(), 1)
	if y < 0 {
		return (y+1)/ls - 1
	}
	if c.grouped() && c.Mode == ModeDetails {
		return c.groupedLineAt(y)
	}
	if !c.variable() {
		return y / ls
	}
	n := c.tileLines()
	if end := c.lineTop(n); y >= end {
		return n + (y-end)/ls
	}
	t := &c.tileRows
	for len(t.tops) <= n && t.tops[len(t.tops)-1] <= y {
		c.lineTop(len(t.tops)) // one more
	}
	return sort.Search(len(t.tops), func(l int) bool { return t.tops[l] > y }) - 1
}
