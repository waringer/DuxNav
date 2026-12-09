package ui

import (
	"image"
	"math"
	"reflect"
	"slices"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// barMove is a toolbar dragged by its grip with Alt to another place (by
// view index: u.toolbars).
type barMove struct {
	on  bool
	bar int
	ok  bool // there is a place below the pointer
	to  barTarget
}

// barTarget is where a dragged toolbar goes, by view index: into the row
// of toolbar ref, at the left or the right with offset dp from that edge
// (toolbarDef.Offset; none unless placed), or into a row of its own before
// or after the row of ref (keeping its alignment and offset). push are new
// offsets (dp) of others, by view index, that make room for it. line is
// the mark in the window.
type barTarget struct {
	newRow bool
	ref    int
	after  bool
	right  bool
	placed bool
	offset int
	push   map[int]int
	line   image.Rectangle
}

// barPlace is a barTarget by index in toolbarsState; fixed are offsets
// (dp) others get first, by index: those without one, so that none moves
// when the order in the file changes, and those that make room for it.
type barPlace struct {
	newRow bool
	ref    int
	after  bool
	right  bool
	placed bool
	offset int
	fixed  map[int]int
}

// minGap is the smallest room a drop leaves to a neighbour or the edge, in
// dp; less is none.
const minGap = 4

// barRowsOf returns the row of each of bars as toolbarRows counts them,
// -1 for those that cannot be read.
func barRowsOf(bars []toolbarState) []int {
	rows := make([]int, len(bars))
	row, prev := -1, -1
	for i, tb := range bars {
		if tb.err != nil {
			rows[i] = -1
			continue
		}
		if prev < 0 || !tb.sameRow || tb.bottom != bars[prev].bottom {
			row++
		}
		rows[i], prev = row, i
	}
	return rows
}

// placeBar moves toolbar from to place p, keeping the rows of all others:
// into the row of ref it goes last, so it lies over the others; a toolbar
// that followed it in its row and now would join the row before starts
// the row instead. The toolbars in p.fixed get their offsets first. It
// returns the new index of the toolbar and whether anything changed.
func (s *toolbarsState) placeBar(from int, p barPlace) (int, bool) {
	if from < 0 || from >= len(s.bars) || p.ref < 0 || p.ref >= len(s.bars) ||
		s.bars[from].err != nil || s.bars[p.ref].err != nil {
		return from, false
	}
	bars := slices.Clone(s.bars)
	for i, o := range p.fixed {
		if i >= 0 && i < len(bars) && i != from && bars[i].err == nil {
			bars[i].placed, bars[i].offset = true, o
		}
	}
	rows := barRowsOf(bars)
	// The ends of the row of ref without the toolbar itself.
	first, last := -1, -1
	for i, r := range rows {
		if r == rows[p.ref] && i != from {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 { // alone in its row: it stays there
		if !p.newRow {
			bars[from].right, bars[from].placed, bars[from].offset = p.right, p.placed, p.offset
		}
		return s.applyBars(bars, from)
	}
	// The next one in its row starts it instead, if it starts it.
	next := -1
	for i := from + 1; i < len(bars); i++ {
		if bars[i].err == nil {
			next = i
			break
		}
	}
	if next >= 0 && rows[next] == rows[from] && rows[from] != rowBefore(rows, from) {
		bars[next].sameRow = false
	}
	t := bars[from]
	bars = slices.Delete(bars, from, from+1)
	shift := func(i int) int {
		if i > from {
			return i - 1
		}
		return i
	}
	ref, first, last := shift(p.ref), shift(first), shift(last)
	var at int
	if p.newRow {
		t.sameRow, t.bottom = false, bars[ref].bottom
		at = first
		if p.after {
			at = last + 1
		}
		bars = slices.Insert(bars, at, t)
		// The row after it starts its own row, as before.
		if !p.after {
			bars[at+1].sameRow = false
		}
		return s.applyBars(bars, at)
	}
	t.bottom, t.right, t.placed, t.offset = bars[ref].bottom, p.right, p.placed, p.offset
	at = last + 1
	t.sameRow = true
	bars = slices.Insert(bars, at, t)
	return s.applyBars(bars, at)
}

// rowBefore returns the row of the readable toolbar before i in rows (from
// barRowsOf); -1 for none.
func rowBefore(rows []int, i int) int {
	for k := i - 1; k >= 0; k-- {
		if rows[k] >= 0 {
			return rows[k]
		}
	}
	return -1
}

// applyBars takes bars as the toolbars if they differ, at being the moved
// one; it returns at and whether they differed.
func (s *toolbarsState) applyBars(bars []toolbarState, at int) (int, bool) {
	if reflect.DeepEqual(bars, s.bars) {
		return at, false
	}
	s.bars = bars
	return at, true
}

// barMoveEvent handles the drag of toolbar i by its grip at the end of a
// frame; rs are the places of the bars in the window.
func (u *Window) barMoveEvent(i int, d widget.ToolDrag, rs []image.Rectangle, m unit.Metric) {
	pt := rs[i].Min.Add(image.Pt(int(d.Pos.X), int(d.Pos.Y)))
	switch d.Kind {
	case widget.ToolDragMoved, widget.ToolDragEnded:
		to, ok := u.barMoveAt(i, pt, int(d.Grab), rs, m)
		u.barMove = barMove{on: true, bar: i, ok: ok, to: to}
		if d.Kind == widget.ToolDragEnded {
			bm := u.barMove
			u.barMove = barMove{}
			if bm.ok {
				u.dropBar(bm)
			}
		}
	case widget.ToolDragCancel:
		u.barMove = barMove{}
	}
}

// barEdge is the edge of the buttons of a toolbar, in dp, where a dragged
// toolbar goes right before or after it; further in it lies over it.
const barEdge = 8

// barMoveAt returns where toolbar drag, grabbed grab pixels right of its
// first button and dropped at pt (window coordinates), goes; false if
// nowhere. In the upper or lower quarter of a row it goes into a row of its
// own before or after it. At the edges of the buttons of another toolbar
// (barEdge) it goes right before or after it, aligned as that one. Else
// its first button goes where the pointer puts it (dropAt).
func (u *Window) barMoveAt(drag int, pt image.Point, grab int, rs []image.Rectangle, m unit.Metric) (barTarget, bool) {
	lw := m.Dp(2)
	for i := 0; i < len(u.toolbars) && i < len(rs); {
		end := i + 1
		for end < len(u.toolbars) && !u.rowStart(end) {
			end++
		}
		row := image.Rect(0, rs[i].Min.Y, 0, rs[i].Max.Y)
		for k := i; k < end; k++ {
			row.Max.X = max(row.Max.X, rs[k].Max.X)
		}
		if pt.Y < row.Min.Y || pt.Y >= row.Max.Y {
			i = end
			continue
		}
		def := u.toolbars[drag].def
		q := row.Dy() / 4
		switch {
		case pt.Y < row.Min.Y+q || pt.Y >= row.Max.Y-q:
			to := barTarget{newRow: true, ref: i, right: def.Align == alignRight, placed: def.Offset != nil}
			if def.Offset != nil {
				to.offset = *def.Offset
			}
			y := row.Min.Y
			if pt.Y >= row.Max.Y-q {
				to.after, y = true, row.Max.Y
			}
			to.line = image.Rect(0, y-lw/2, row.Max.X, y-lw/2+lw)
			return to, true
		}
		vline := func(x int) image.Rectangle {
			x = min(max(x-lw/2, 0), max(row.Max.X-lw, 0))
			return image.Rect(x, row.Min.Y, x+lw, row.Max.Y)
		}
		natW := u.toolbars[drag].nat
		// The others of the row: at the edges of their buttons it goes
		// right beside them.
		var others []int
		for k := i; k < end; k++ {
			if k == drag {
				continue
			}
			others = append(others, k)
			lo, hi := u.barButtonSpan(k, rs[k])
			if pt.X < lo || pt.X >= hi {
				continue
			}
			e := min(m.Dp(barEdge), (hi-lo)/3)
			if pt.X >= lo+e && pt.X < hi-e {
				continue // over it
			}
			right := u.toolbars[k].def.Align == alignRight
			kLo, kHi := u.toolbars[k].wish, u.toolbars[k].wish+u.toolbars[k].nat
			after := pt.X >= lo+e
			// At the left it goes in from k on, at the right up to k.
			var x, lx int
			switch {
			case !right && !after:
				x, lx = kLo, kLo
			case !right:
				x, lx = kHi+1, kHi
			case !after:
				x, lx = kLo-1-natW, kLo
			default:
				x, lx = kHi-natW, kHi
			}
			to := u.targetAt(drag, x, right, row.Max.X, m)
			to.ref, to.line = k, vline(lx)
			to.push = u.pushAside(drag, i, end, x, x+natW, right, row.Max.X, m)
			return to, true
		}
		to := u.dropAt(drag, pt.X-grab, pt.X, others, rs, row.Max.X, m)
		to.ref = drag // alone in its row
		if len(others) > 0 {
			to.ref = others[0]
		}
		to.line = vline(to.line.Min.X)
		return to, true
	}
	return barTarget{}, false
}

// dropAt returns where toolbar drag goes with its first button at x
// (window), the pointer at px, in a row of width w with the toolbars
// others (view indexes). On the buttons of one of them it keeps its
// alignment and lies over it. Else its neighbours are the toolbars whose
// buttons end before px (a) and start after it (b), or the edges: between
// a left and a right one (or an edge) the half of the room between them
// decides its alignment, else its neighbours do; alone in the row the
// half of the row does. Closer than minGap to a neighbour or the edge it
// goes right beside it. The x of line is where its first button will be.
func (u *Window) dropAt(drag, x, px int, others []int, rs []image.Rectangle, w int, m unit.Metric) barTarget {
	natW := u.toolbars[drag].nat
	a, b := -1, -1
	aEnd, bStart := 0, w
	right := u.toolbars[drag].def.Align == alignRight
	on := false
	for _, k := range others {
		lo, hi := u.barButtonSpan(k, rs[k])
		if px >= lo && px < hi {
			on = true
		}
		if hi <= px && (a < 0 || hi+1 > aEnd) {
			a, aEnd = k, hi+1 // the line after it
		}
		if lo > px && (b < 0 || lo-1 < bStart) {
			b, bStart = k, lo-1 // the line before it
		}
	}
	if !on {
		aRight := a >= 0 && u.toolbars[a].def.Align == alignRight
		bRight := b >= 0 && u.toolbars[b].def.Align == alignRight
		switch {
		case a >= 0 && !aRight && b >= 0 && !bRight:
			right = false
		case aRight && bRight:
			right = true
		case aRight: // the edge after it
			right = true
		case b >= 0 && !bRight: // the edge before it
			right = false
		default: // left | right, or edges
			right = x+natW/2 >= (aEnd+bStart)/2
		}
		// Close to a neighbour or the edge it goes right beside it.
		near := m.Dp(minGap)
		if a >= 0 {
			aEnd = u.toolbars[a].wish + u.toolbars[a].nat + 1
		}
		if b >= 0 {
			bStart = u.toolbars[b].wish - 1
		}
		if !right && x != aEnd && abs(x-aEnd) < near {
			x = aEnd
		}
		if right && x+natW != bStart && abs(bStart-(x+natW)) < near {
			x = bStart - natW
		}
	}
	return u.targetAt(drag, x, right, w, m)
}

// pushAside returns the offsets (dp, by view index) of the toolbars of the
// row from i to end (without drag) on the side of the row that drag goes
// to with its buttons from x0 to x1 (window), that would lie under it:
// moved outwards as far as needed, each keeping to the one before it, so
// that it goes in between.
func (u *Window) pushAside(drag, i, end, x0, x1 int, right bool, w int, m unit.Metric) map[int]int {
	var ks []int
	for k := i; k < end; k++ {
		tv := &u.toolbars[k]
		if k == drag || (tv.def.Align == alignRight) != right {
			continue
		}
		if !right && tv.wish >= x0 || right && tv.wish+tv.nat <= x1 {
			ks = append(ks, k)
		}
	}
	push := map[int]int{}
	if !right {
		slices.SortStableFunc(ks, func(a, b int) int { return u.toolbars[a].wish - u.toolbars[b].wish })
		e := x1 // the end of the one before
		for _, k := range ks {
			tv := &u.toolbars[k]
			s := max(tv.wish, e+1)
			if s != tv.wish {
				push[k] = pxToDp(s, m)
			}
			e = s + tv.nat
		}
		return push
	}
	slices.SortStableFunc(ks, func(a, b int) int {
		return (u.toolbars[b].wish + u.toolbars[b].nat) - (u.toolbars[a].wish + u.toolbars[a].nat)
	})
	s := x0 // the start of the one after
	for _, k := range ks {
		tv := &u.toolbars[k]
		e := min(tv.wish+tv.nat, s-1)
		if e != tv.wish+tv.nat {
			push[k] = pxToDp(max(w-e, 0), m)
		}
		s = e - tv.nat
	}
	return push
}

// targetAt returns a target for toolbar drag with its first button at x
// (window) in a row of width w, at the left or the right: its offset from
// that edge in dp, at least 0. The x of line is where its first button
// will be.
func (u *Window) targetAt(drag, x int, right bool, w int, m unit.Metric) barTarget {
	natW := u.toolbars[drag].nat
	off := x
	if right {
		off = w - (x + natW)
	}
	to := barTarget{right: right, placed: true, offset: pxToDp(max(off, 0), m)}
	lx := m.Dp(unit.Dp(to.offset))
	if right {
		lx = w - lx - natW
	}
	to.line = image.Rect(lx, 0, lx, 0)
	return to
}

// abs returns the absolute value of v.
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// pxToDp returns px pixels in whole dp, at most maxOffset.
func pxToDp(px int, m unit.Metric) int {
	if m.PxPerDp <= 0 {
		return 0
	}
	return min(int(math.Round(float64(px)/float64(m.PxPerDp))), maxOffset)
}

// barButtonSpan returns where the buttons of toolbar k at r stand (window
// x), without its gap and the free room; if some do not fit, up to the end
// of its more button.
func (u *Window) barButtonSpan(k int, r image.Rectangle) (lo, hi int) {
	b := &u.toolbars[k].bar
	if mr := b.MoreRect(); !mr.Empty() {
		return r.Min.X + b.GripX(), r.Min.X + mr.Max.X
	}
	if b.Hidden() == 0 {
		return r.Min.X, r.Max.X
	}
	return r.Min.X + b.GripX(), r.Min.X + b.InsertX(b.Hidden())
}

// dropBar moves the dragged toolbar to its place, shows and saves the
// toolbars; the toolbars without an offset in its row and the row it goes
// to get theirs first, so none moves. The panel puts its cursor on it.
func (u *Window) dropBar(bm barMove) {
	st := &u.toolbarsState
	sbs := st.shownBars()
	if bm.bar < 0 || bm.bar >= len(sbs) || bm.to.ref < 0 || bm.to.ref >= len(sbs) || !u.barDragAllowed() {
		return
	}
	fixed := map[int]int{}
	for k := range u.toolbars {
		if k == bm.bar || k >= len(sbs) || u.toolbars[k].def.Offset != nil {
			continue
		}
		if r := u.toolbars[k].row; r == u.toolbars[bm.bar].row || r == u.toolbars[bm.to.ref].row {
			fixed[sbs[k].bar] = u.toolbars[k].offDp
		}
	}
	for k, o := range bm.to.push {
		if k >= 0 && k < len(sbs) {
			fixed[sbs[k].bar] = o
		}
	}
	at, changed := st.placeBar(sbs[bm.bar].bar, barPlace{newRow: bm.to.newRow, ref: sbs[bm.to.ref].bar,
		after: bm.to.after, right: bm.to.right, placed: bm.to.placed, offset: bm.to.offset, fixed: fixed})
	if !changed {
		return
	}
	u.toolStructChanged()
	if u.toolPanel.show {
		u.toolPanel.cursorTo(toolRow{bar: at, button: -1})
	}
}

// layoutBarMove draws the mark where the dragged toolbar goes.
func (u *Window) layoutBarMove(gtx layout.Context) {
	if bm := u.barMove; bm.on && bm.ok {
		st := op.Offset(bm.to.line.Min).Push(gtx.Ops)
		theme.Fill(gtx, u.th.Accent, bm.to.line.Size())
		st.Pop()
	}
}
