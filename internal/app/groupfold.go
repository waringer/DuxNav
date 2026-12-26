package app

import (
	"slices"
	"strings"
	"time"
)

// foldState are the collapsed groups of a listing: their entries stay in
// rows but not in view, so everything that goes by the view (the selection,
// patterns, jobs) leaves them out. They last as long as the location and
// the column grouped by.
type foldState struct {
	shut   map[string]bool // by foldKey
	shutBy GroupKey        // the grouping they are of
	last   lastFold
	shown  shownNames
}

// lastFold is the group CollapseAtCursor collapsed last: at entry was, which
// left the cursor on entry now.
type lastFold struct {
	key      string
	was, now int32
}

// foldKey is the key in shut of the group labelled label. The labels of a
// group may differ in case (that of its first entry).
func foldKey(label string) string { return strings.ToLower(label) }

// fold sets view from rows: without the entries of collapsed groups, which
// are deselected. To be called after every change of rows.
func (l *Lister) fold() {
	l.view = l.rows
	if len(l.shut) > 0 && l.shutBy != l.Sort.Group {
		l.unfold()
	}
	if len(l.shut) == 0 || l.by.Group == GroupNone || l.unsorted {
		return
	}
	gs := l.findGroups()
	if !slices.ContainsFunc(gs, func(g Group) bool { return g.Collapsed }) {
		return
	}
	view := make([]int32, 0, len(l.rows))
	for _, g := range gs {
		ids := l.rows[g.First : g.First+g.N]
		if g.Collapsed {
			l.setAll(ids, false)
		} else {
			view = append(view, ids...)
		}
	}
	l.view = view
}

// Matching is the number of entries the filter lets through: the visible
// rows and those of collapsed groups.
func (l *Lister) Matching() int { return len(l.rows) }

// refold shows the rows after shut has changed. The cursor stays on its
// entry; from a group that is collapsed now it goes to the next visible
// entry, else to the last one. The list does not scroll.
func (l *Lister) refold() {
	scroll, anchored, id := l.ScrollTo, l.Anchored, l.cursorID
	if id < 0 && l.Cursor >= 0 && l.Cursor < len(l.view) {
		id = l.view[l.Cursor]
	}
	l.cursorID = id
	l.setView(l.rows)
	l.ScrollTo, l.Anchored = scroll, anchored
	if id < 0 || len(l.view) == 0 {
		return // collapsed all: the cursor comes back with its entry
	}
	at := slices.Index(l.rows, id)
	if at < 0 {
		return
	}
	for _, g := range l.Groups() {
		if at -= g.N; at < 0 {
			if g.Collapsed {
				l.Cursor = min(g.First, len(l.view)-1)
				l.cursorID = l.view[l.Cursor]
			}
			break
		}
	}
	if l.anchorID >= 0 && !slices.Contains(l.view, l.anchorID) {
		l.anchorID = l.cursorID
	}
}

// Collapse collapses (on) or expands the group labelled label.
func (l *Lister) Collapse(label string, on bool) {
	key := foldKey(label)
	if l.shut[key] == on {
		return
	}
	if on {
		if l.shut == nil {
			l.shut = map[string]bool{}
		}
		l.shut[key], l.shutBy = true, l.Sort.Group
		l.shown = shownNames{}
	} else {
		delete(l.shut, key)
	}
	l.refold()
}

// CollapseAll collapses (on) or expands all groups and scrolls to the
// cursor.
func (l *Lister) CollapseAll(on bool) {
	l.shut, l.shown = nil, shownNames{}
	if on {
		l.shut, l.shutBy = map[string]bool{}, l.Sort.Group
		for _, g := range l.Groups() {
			l.shut[foldKey(g.Label)] = true
		}
	}
	l.refold()
	l.scrollToCursor()
}

func (l *Lister) scrollToCursor() {
	if len(l.view) > 0 {
		l.ScrollTo, l.Anchored = l.Cursor, false
	}
}

// AnyGroup reports whether there is a group that is collapsed or not.
func (l *Lister) AnyGroup(collapsed bool) bool {
	return slices.ContainsFunc(l.Groups(), func(g Group) bool { return g.Collapsed == collapsed })
}

// CollapseAtCursor collapses the group of the cursor.
func (l *Lister) CollapseAtCursor() {
	for _, g := range l.Groups() {
		if !g.Collapsed && l.Cursor >= g.First && l.Cursor < g.First+g.N {
			was := l.view[l.Cursor]
			l.Collapse(g.Label, true)
			l.last = lastFold{foldKey(g.Label), was, l.cursorID}
			l.scrollToCursor()
			return
		}
	}
}

// CanReopen reports whether Reopen has a group to expand: the cursor is
// still where CollapseAtCursor left it.
func (l *Lister) CanReopen() bool {
	return l.shut[l.last.key] && l.last.now == l.cursorID && l.Groups() != nil
}

// Reopen expands the group CollapseAtCursor collapsed last, with the cursor
// back on its entry.
func (l *Lister) Reopen() {
	if !l.CanReopen() {
		return
	}
	delete(l.shut, l.last.key)
	l.refold()
	if pos := slices.Index(l.view, l.last.was); pos >= 0 {
		l.setCursorPos(pos)
	}
}

// unfold expands all groups for good: they are of another location or
// column.
func (l *Lister) unfold() { l.foldState = foldState{} }

// openGroup expands the group of entry id without showing it (refold, fold).
func (l *Lister) openGroup(id int32) (changed bool) {
	key := foldKey(groupLabel(&l.st.entries[id], l.by))
	changed = l.shut[key]
	delete(l.shut, key)
	return changed
}

// expose expands the collapsed groups with one of the entries names: they
// are about to be shown. seen is the state of the rows for which names were
// looked for last (0: none): while an entry is awaited, only new rows are
// worth another look.
func (l *Lister) expose(names []string, seen *uint64) {
	if len(l.shut) == 0 || len(l.view) == len(l.rows) || *seen == l.Content+1 {
		return
	}
	changed := false
	var missing map[string]bool // by samePathKey
	for _, n := range names {
		if id, ok := l.idByName(n); ok {
			if l.filter.keep(&l.st.entries[id]) {
				changed = l.openGroup(id) || changed
			}
			continue
		}
		if missing == nil {
			missing = map[string]bool{}
		}
		missing[samePathKey(n)] = true
	}
	if len(missing) > 0 {
		var buf []byte
		for _, id := range l.rows {
			buf = appendPathFold(buf[:0], l.st.entries[id].Name)
			if missing[string(buf)] {
				changed = l.openGroup(id) || changed
			}
		}
	}
	if changed {
		l.refold()
	}
	*seen = l.Content + 1
}

// shownNames are entries just shown to the user (SelectWhenAppears,
// ShowRenamed). Up to until, one that changes into a collapsed group expands
// it instead of vanishing: a placeholder has no date, and the final date of
// a file may come after the file.
type shownNames struct {
	names map[string]bool // by samePathKey
	until time.Time
}

// noteShown remembers names as shown. Without collapsed groups there is
// nothing to do: collapsing one forgets them.
func (l *Lister) noteShown(names ...string) {
	if len(l.shut) == 0 {
		return
	}
	now := time.Now()
	if l.shown.names == nil || now.After(l.shown.until) {
		l.shown.names = make(map[string]bool, len(names))
	}
	for _, n := range names {
		l.shown.names[samePathKey(n)] = true
	}
	l.shown.until = now.Add(awaitTimeout)
}

// keepShown expands the groups of those of the new rows ids that were just
// shown. To be called before fold.
func (l *Lister) keepShown(ids []int32) {
	if len(l.shut) == 0 || len(l.shown.names) == 0 || l.by.Group == GroupNone {
		return
	}
	if time.Now().After(l.shown.until) {
		l.shown = shownNames{}
		return
	}
	var buf []byte
	for _, id := range ids {
		buf = appendPathFold(buf[:0], l.st.entries[id].Name)
		if l.shown.names[string(buf)] {
			l.openGroup(id)
		}
	}
}
