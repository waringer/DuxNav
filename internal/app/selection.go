package app

import "strings"

// Selection follows Explorer/Opus: a plain click or cursor movement selects
// exactly one entry, Ctrl toggles or moves the cursor only, Shift selects a
// range from the anchor.

// Click handles a primary mouse click on row pos.
func (l *Lister) Click(pos int, ctrl, shift bool) {
	if pos < 0 || pos >= len(l.view) {
		return
	}
	id := l.view[pos]
	switch {
	case ctrl && shift:
		l.selectRange(l.anchorPos(), pos, true)
	case ctrl:
		l.pick(id, !l.st.selected(id))
		l.anchorID = id
	case shift:
		a := l.anchorPos()
		l.ClearSelection()
		l.selectRange(a, pos, true)
	default:
		l.ClearSelection()
		l.pick(id, true)
		l.anchorID = id
	}
	l.setCursorPos(pos)
}

// RightClick selects row pos alone unless it is already selected.
func (l *Lister) RightClick(pos int) {
	if pos < 0 || pos >= len(l.view) {
		return
	}
	if !l.st.selected(l.view[pos]) {
		l.Click(pos, false, false)
		return
	}
	l.setCursorPos(pos)
}

// MoveCursor moves the cursor to row pos (clamped) like the keyboard does:
// plain selects that row, shift extends from the anchor, ctrl moves only.
func (l *Lister) MoveCursor(pos int, ctrl, shift bool) {
	if len(l.view) == 0 {
		return
	}
	pos = max(0, min(pos, len(l.view)-1))
	switch {
	case shift:
		if l.anchorID < 0 {
			l.anchorID = l.view[max(0, min(l.Cursor, len(l.view)-1))]
		}
		a := l.anchorPos()
		l.ClearSelection()
		l.selectRange(a, pos, true)
	case ctrl:
	default:
		l.ClearSelection()
		l.pick(l.view[pos], true)
		l.anchorID = l.view[pos]
	}
	l.setCursorPos(pos)
}

// Jump moves the cursor like a plain arrow key to the next row whose name
// starts with prefix (ignoring case), searching from the cursor (next: from
// the row after it) to the end and on from the top. Without a match nothing
// changes and it reports false.
func (l *Lister) Jump(prefix string, next bool) bool {
	n := len(l.view)
	if n == 0 || prefix == "" {
		return false
	}
	prefix = strings.ToLower(prefix)
	start := max(0, min(l.Cursor, n-1))
	if next {
		start++
	}
	for k := range n {
		pos := (start + k) % n
		if strings.HasPrefix(strings.ToLower(l.Entry(pos).DisplayName()), prefix) {
			l.MoveCursor(pos, false, false)
			return true
		}
	}
	return false
}

// ToggleAtCursor toggles the selection of the cursor row.
func (l *Lister) ToggleAtCursor() {
	if l.Cursor < 0 || l.Cursor >= len(l.view) {
		return
	}
	id := l.view[l.Cursor]
	l.pick(id, !l.st.selected(id))
	l.anchorID = id
	l.cursorID = id
}

// SelectAll selects all visible entries that are not busy.
func (l *Lister) SelectAll() { l.pickAll(l.view, true) }

// InvertSelection inverts the selection of all visible entries that are not
// busy.
func (l *Lister) InvertSelection() {
	busy := l.busyOf(l.view)
	for k, id := range l.view {
		if !busy(k) {
			l.setSelected(id, !l.st.selected(id))
		}
	}
}

// ClearSelection deselects everything.
func (l *Lister) ClearSelection() {
	if l.SelDirs+l.SelFiles == 0 {
		return
	}
	for id := range l.st.flags {
		l.setSelected(int32(id), false)
	}
}

// SelectPattern selects (or deselects) all visible entries matching p and
// returns how many matched.
func (l *Lister) SelectPattern(p Pattern, on bool) int {
	var ids []int32
	for _, id := range l.view {
		if p.Match(l.st.entries[id].DisplayName()) {
			ids = append(ids, id)
		}
	}
	l.pickAll(ids, on)
	return len(ids)
}

// Busy reports whether row pos is a placeholder or in use by a job
// (JobBusy): it cannot be selected, and entries selected before do not count
// in SelectedNames.
func (l *Lister) Busy(pos int) bool { return l.busy(l.view[pos]) }

func (l *Lister) busy(id int32) bool {
	return l.ghost(id) || l.JobBusy != nil && l.JobBusy(l.st.entries[id].Name)
}

// busyFew is up to how many entries busyOf asks JobBusy for each.
const busyFew = 32

// busyOf returns busy for the entries ids by their index. For many of them
// the jobs are asked once, not for each entry.
func (l *Lister) busyOf(ids []int32) func(k int) bool {
	if len(ids) <= busyFew || l.JobsBusy == nil {
		return func(k int) bool { return l.busy(ids[k]) }
	}
	busy := l.JobsBusy(len(ids), func(k int) string { return l.st.entries[ids[k]].Name })
	return func(k int) bool { return l.ghost(ids[k]) || busy != nil && busy[k] }
}

// SelectedNames returns the names of the selected entries in view order,
// without busy ones (they stay selected and count again once the job is
// done with them).
func (l *Lister) SelectedNames() []string {
	if l.SelDirs+l.SelFiles == 0 {
		return nil
	}
	ids := make([]int32, 0, l.SelDirs+l.SelFiles)
	for _, id := range l.view {
		if l.st.selected(id) {
			ids = append(ids, id)
		}
	}
	busy := l.busyOf(ids)
	var out []string
	for k, id := range ids {
		if !busy(k) {
			if out == nil {
				out = make([]string, 0, len(ids)-k)
			}
			out = append(out, l.st.entries[id].Name)
		}
	}
	return out
}

func (l *Lister) selectedSet() map[string]bool {
	if l.SelDirs+l.SelFiles == 0 {
		return nil
	}
	m := make(map[string]bool, l.SelDirs+l.SelFiles)
	for id := range l.st.flags {
		if l.st.selected(int32(id)) {
			m[l.st.entries[id].Name] = true
		}
	}
	return m
}

func (l *Lister) anchorPos() int {
	if l.anchorID >= 0 {
		for pos, id := range l.view {
			if id == l.anchorID {
				return pos
			}
		}
	}
	return max(0, min(l.Cursor, len(l.view)-1))
}

func (l *Lister) selectRange(a, b int, on bool) {
	if a > b {
		a, b = b, a
	}
	if a <= b {
		l.pickAll(l.view[a:b+1], on)
	}
}

// pick selects or deselects entry id for the user: busy entries are never
// selected (the lister keeps their selection only when it existed before,
// as on a refresh).
func (l *Lister) pick(id int32, on bool) {
	if on && l.busy(id) {
		return
	}
	l.setSelected(id, on)
}

// pickAll is pick for each of ids.
func (l *Lister) pickAll(ids []int32, on bool) {
	if !on {
		l.setAll(ids, false)
		return
	}
	busy := l.busyOf(ids)
	for k, id := range ids {
		if !busy(k) {
			l.setSelected(id, true)
		}
	}
}

// setAll is setSelected for each of ids.
func (l *Lister) setAll(ids []int32, on bool) {
	for _, id := range ids {
		l.setSelected(id, on)
	}
}

func (l *Lister) setCursorPos(pos int) {
	l.Cursor = pos
	l.cursorID = l.view[pos]
	l.ScrollTo = pos
}

func (l *Lister) setSelected(id int32, on bool) {
	f := &l.st.flags[id]
	if (*f&FlagSelected != 0) == on || *f&FlagRemoved != 0 {
		return
	}
	*f ^= FlagSelected
	l.selSeq++
	sign := -1
	if on {
		sign = 1
	}
	e := &l.st.entries[id]
	switch {
	case !e.IsDir():
		l.SelFiles += sign
	case l.Path == ThisPC:
		l.SelDirs += sign
		return // drives: Size is the capacity
	default:
		l.SelDirs += sign
		if *f&FlagSized != 0 {
			l.selDirsSized += sign
		}
	}
	l.SelBytes += int64(sign) * e.Size
}

// SelectedSet returns the names of all selected entries, or nil.
func (l *Lister) SelectedSet() map[string]bool { return l.selectedSet() }

// SelectNames selects the visible entries whose names are in names (exact
// match first, else case-insensitive) and returns how many matched; busy
// ones are not selected.
func (l *Lister) SelectNames(names map[string]bool) int { return l.selectNames(names, l.pickAll) }

// selectNames is SelectNames selecting with sel: pickAll for the user,
// setAll for the results of a job or rename, which may still be busy for a
// moment when they appear.
func (l *Lister) selectNames(names map[string]bool, sel func(ids []int32, on bool)) int {
	if len(names) == 0 {
		return 0
	}
	folded := make(map[string]bool, len(names))
	for n := range names {
		folded[strings.ToLower(n)] = true
	}
	var ids []int32
	for _, id := range l.view {
		name := l.st.entries[id].Name
		if names[name] || folded[strings.ToLower(name)] {
			ids = append(ids, id)
		}
	}
	sel(ids, true)
	return len(ids)
}

// bandState is a rubber band selection in progress: the selection at its
// start and the positions of the lines it spanned last.
type bandState struct {
	base     map[string]bool // selected names at the start (nil: none)
	add, xor bool            // Shift adds the band, Ctrl inverts it
	from, to int             // positions spanned last; from > to: none
	missed   bool            // a hit test left out all positions spanned last
}

// BeginBand starts a rubber band selection. Without a key the band
// replaces the selection, with shift it adds to it, with ctrl it inverts
// the rows it covers.
func (l *Lister) BeginBand(ctrl, shift bool) {
	b := &bandState{add: shift && !ctrl, xor: ctrl, from: 0, to: -1}
	if ctrl || shift {
		b.base = l.selectedSet()
	} else {
		l.ClearSelection()
	}
	l.band = b
}

// Banding reports whether a rubber band selection is in progress.
func (l *Lister) Banding() bool { return l.band != nil }

// SetBand lets the band span the rows a..b (in any order, possibly beyond
// the rows); it covers those that exist. Rows the band left get their
// state from the start back.
func (l *Lister) SetBand(a, b int) { l.SetBandGrid(a, b, 1) }

// SetBandHit is SetBand for a band that covers only the rows of a..b for
// which hit reports true (nil: all), such as those whose name it meets.
// Rows it no longer hits get their state from the start back.
func (l *Lister) SetBandHit(a, b int, hit func(pos int) bool) { l.setBand(a, b, 1, hit) }

// SetBandGrid lets the band span a rectangle of a grid with perLine
// positions per line (a row of tiles or a column of the list view): it
// covers the positions whose line and place in the line lie between those
// of the corners a and b (in any order, possibly beyond the positions).
// Positions the band left get their state from the start back.
func (l *Lister) SetBandGrid(a, b, perLine int) { l.setBand(a, b, perLine, nil) }

// setBand is SetBandGrid covering only the positions for which hit
// reports true (nil: all).
func (l *Lister) setBand(a, b, perLine int, hit func(pos int) bool) {
	bs := l.band
	if bs == nil {
		return
	}
	perLine = max(perLine, 1)
	la, sa := floorDiv(a, perLine)
	lb, sb := floorDiv(b, perLine)
	l0, l1 := min(la, lb), max(la, lb)
	s0, s1 := min(sa, sb), max(sa, sb)
	covered := func(pos int) bool {
		line, slot := pos/perLine, pos%perLine
		return line >= l0 && line <= l1 && slot >= s0 && slot <= s1 && (hit == nil || hit(pos))
	}
	// The positions of the lines spanned, now and before.
	from, to := max(l0*perLine, 0), min(l1*perLine+perLine-1, len(l.view)-1)
	lo, hi := from, to
	switch {
	case bs.from > bs.to: // nothing spanned before
	case from > to:
		lo, hi = bs.from, bs.to
	default:
		lo, hi = min(lo, bs.from), max(hi, bs.to)
	}
	hi = min(hi, len(l.view)-1)
	bs.missed = hit != nil
	var ids []int32
	if lo <= hi {
		ids = l.view[lo : hi+1]
	}
	busy := l.busyOf(ids)
	for k, id := range ids {
		pos := lo + k
		in := pos >= from && pos <= to && covered(pos)
		if in {
			bs.missed = false
		}
		if busy(k) {
			continue // the band neither selects nor deselects it
		}
		was := bs.base[l.st.entries[id].Name]
		switch {
		case bs.xor:
			l.setSelected(id, was != in)
		case bs.add:
			l.setSelected(id, was || in)
		default:
			l.setSelected(id, in)
		}
	}
	bs.from, bs.to = from, to
}

// floorDiv splits i into line and place for n per line, rounding down
// (also below 0).
func floorDiv(i, n int) (line, slot int) {
	line, slot = i/n, i%n
	if slot < 0 {
		line, slot = line-1, slot+n
	}
	return line, slot
}

// EndBand ends the band. If it covered rows, the anchor goes to row anchor
// and the cursor to row cursor (both clamped to the rows) for later Shift
// clicks.
func (l *Lister) EndBand(anchor, cursor int) {
	bs := l.band
	l.band = nil
	if bs == nil || bs.from > bs.to || bs.missed || len(l.view) == 0 {
		return
	}
	clamp := func(i int) int { return max(0, min(i, len(l.view)-1)) }
	l.anchorID = l.view[clamp(anchor)]
	l.setCursorPos(clamp(cursor))
}
