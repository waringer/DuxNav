package app

import "slices"

type viewResult struct {
	gen, viewGen uint64
	n            int      // store length at the snapshot
	removed      int      // store tombstones at the snapshot
	order        []int32  // nil if only the filter changed
	by           SortSpec // the sort of order
	view         []int32
}

// recompute rebuilds view (and order if resort) synchronously for small
// listings, otherwise on a snapshot in the background. It drops the result
// of a rebuild still running; if that was sorting, this one sorts, too.
func (l *Lister) recompute(resort bool) {
	l.viewGen++
	resort = resort || l.sortDue
	l.filter.now = filterNow() // relative times (7d) count from now
	if l.st.needsCompaction() {
		l.compact()
	}
	limit := syncFilterLimit
	if resort {
		limit = syncSortLimit
	}
	if len(l.order) <= limit {
		if resort {
			l.by, l.unsorted = l.orderSpec(), false
			sortIDs(l.order, l.st.entries, l.st.keys, l.by)
		}
		l.setView(filterIDs(l.order, l.st.entries, l.filter))
		l.Sorting, l.sortDue = false, false
		return
	}
	n := len(l.st.entries)
	es, ks := l.st.entries[:n:n], l.st.keys[:n:n]
	ids := slices.Clone(l.order)
	spec, f := l.orderSpec(), l.filter
	gen, viewGen, removed := l.gen, l.viewGen, l.st.removed
	l.Sorting, l.sortDue = true, resort
	go func() {
		if resort {
			sortIDs(ids, es, ks, spec)
		}
		r := &viewResult{gen: gen, viewGen: viewGen, n: n, removed: removed, view: filterIDs(ids, es, f)}
		if resort {
			r.order, r.by = ids, spec
		}
		l.mu.Lock()
		// An older rebuild finishing late must not overwrite a newer result.
		if l.inbox.gen == gen && (l.inbox.view == nil || l.inbox.view.viewGen < viewGen) {
			l.inbox.view = r
		}
		l.mu.Unlock()
		l.invalidate()
	}()
}

func (l *Lister) applyView(r *viewResult) {
	if r.gen != l.gen || r.viewGen != l.viewGen {
		return
	}
	resorted := r.order != nil
	if resorted {
		l.order, l.by, l.unsorted = r.order, r.by, false
	}
	view := r.view
	if l.st.removed != r.removed { // entries removed since the snapshot
		live := func(id int32) bool { return !l.st.live(id) }
		l.order = slices.DeleteFunc(l.order, live)
		view = slices.DeleteFunc(view, live)
	}
	l.rows = view
	l.Content++
	var added []int32
	for id := int32(r.n); int(id) < len(l.st.entries); id++ { // appended since
		if l.st.live(id) {
			added = append(added, id)
		}
	}
	l.insertIDs(added, resorted)
	l.setView(l.rows)
	l.Sorting, l.sortDue = false, false
}

// setView installs new rows and the view of them, drops the selection of
// entries that are no longer visible and keeps the cursor on its entry.
func (l *Lister) setView(v []int32) {
	l.rows = v
	l.fold()
	l.Content++
	if l.SelDirs+l.SelFiles > 0 && len(l.view) < l.Dirs+l.Files+len(l.ghosts) {
		visible := make([]bool, len(l.st.entries))
		for _, id := range l.view {
			visible[id] = true
		}
		for id := range l.st.flags {
			if !visible[id] && l.st.selected(int32(id)) {
				l.setSelected(int32(id), false)
			}
		}
	}
	l.fixCursor()
}

func (l *Lister) fixCursor() {
	if len(l.view) == 0 {
		l.Cursor = 0
		return
	}
	if l.cursorID >= 0 {
		if pos := slices.Index(l.view, l.cursorID); pos >= 0 {
			if pos != l.Cursor {
				l.Cursor, l.ScrollTo, l.Anchored = pos, pos, false
			}
			return
		}
	}
	l.Cursor = max(0, min(l.Cursor, len(l.view)-1))
	if l.cursorID >= 0 { // its entry vanished: stay at the same row
		l.cursorID = l.view[l.Cursor]
	}
}

// edit collects entries removed and added together, so that order and view
// change once for all of them (commit), not once for each.
type edit struct {
	gone, added []int32
}

// commit takes the entries of ed out of order and view and adds its new
// ones that are still live.
func (l *Lister) commit(ed edit) {
	l.unlistIDs(ed.gone)
	l.insertIDs(slices.DeleteFunc(ed.added, func(id int32) bool { return !l.st.live(id) }), true)
}

// insertIDs adds the live entries ids at their sorted positions to view
// (and order); it sorts ids.
func (l *Lister) insertIDs(ids []int32, intoOrder bool) {
	if len(ids) == 0 {
		return
	}
	sortIDs(ids, l.st.entries, l.st.keys, l.by)
	if intoOrder {
		l.order = mergeIDs(l.order, ids, &l.st, l.by)
	}
	if ids = filterIDs(ids, l.st.entries, l.filter); len(ids) > 0 {
		l.rows = mergeIDs(l.rows, ids, &l.st, l.by)
		l.keepShown(ids)
		l.fold()
		l.Content++
	}
}

// mergeIDs inserts the sorted add into the sorted ids, moving each entry of
// ids at most once. If ids is not sorted (a large listing not sorted yet),
// all entries are still there, add at any positions.
func mergeIDs(ids, add []int32, st *store, s SortSpec) []int32 {
	n := len(ids)
	ids = append(ids, add...)
	for k := len(add) - 1; k >= 0; k-- { // from the end, into the room made
		e, key := &st.entries[add[k]], st.keys[add[k]]
		i, _ := slices.BinarySearchFunc(ids[:n], add[k], func(x, _ int32) int {
			return Compare(&st.entries[x], e, st.keys[x], key, s)
		})
		copy(ids[i+k+1:], ids[i:n])
		ids[i+k] = add[k]
		n = i
	}
	return ids
}

// unlistSingly is up to how many entries unlistIDs looks up one by one;
// for more it goes through the lists once.
const unlistSingly = 32

// unlistIDs takes the removed entries ids out of order and view.
func (l *Lister) unlistIDs(ids []int32) {
	switch {
	case len(ids) == 0:
		return
	case len(ids) <= unlistSingly:
		for _, id := range ids {
			l.order = deleteID(l.order, id, &l.st, l.by)
			l.rows = deleteID(l.rows, id, &l.st, l.by)
		}
	default:
		removed := func(id int32) bool { return !l.st.live(id) }
		l.order = slices.DeleteFunc(l.order, removed)
		l.rows = slices.DeleteFunc(l.rows, removed)
	}
	l.fold()
	l.Content++
}

// removeID removes a live entry from the store and adds it to ed: it stays
// in order and view until commit.
func (l *Lister) removeID(id int32, ed *edit) {
	if !l.st.live(id) {
		return
	}
	ed.gone = append(ed.gone, id)
	l.setSelected(id, false)
	if l.ghost(id) {
		delete(l.ghosts, l.st.entries[id].Name)
	} else {
		l.count(&l.st.entries[id], -1)
	}
	l.st.remove(id)
	if l.cursorID == id {
		l.cursorID = -1
	}
	if l.anchorID == id {
		l.anchorID = -1
	}
}

// deleteID removes id from the sorted ids, falling back to a linear search
// when ids is not sorted (large listing still loading).
func deleteID(ids []int32, id int32, st *store, s SortSpec) []int32 {
	es, ks := st.entries, st.keys
	e, k := &es[id], ks[id]
	i, _ := slices.BinarySearchFunc(ids, id, func(x, _ int32) int { return Compare(&es[x], e, ks[x], k, s) })
	for j := i; j < len(ids) && Compare(&es[ids[j]], e, ks[ids[j]], k, s) == 0; j++ {
		if ids[j] == id {
			return slices.Delete(ids, j, j+1)
		}
	}
	if j := slices.Index(ids, id); j >= 0 {
		return slices.Delete(ids, j, j+1)
	}
	return ids
}

func (l *Lister) compact() {
	ns, remap := l.st.compact()
	l.st = ns
	l.order = remapIDs(l.order, remap)
	l.rows = remapIDs(l.rows, remap)
	l.last = lastFold{} // its ids are gone
	l.fold()
	l.cursorID = remapID(l.cursorID, remap)
	l.anchorID = remapID(l.anchorID, remap)
	if l.byName != nil {
		for name, id := range l.byName {
			if n := remap[id]; n >= 0 {
				l.byName[name] = n
			} else {
				delete(l.byName, name)
			}
		}
	}
}

func (l *Lister) findName(name string) int {
	for pos, id := range l.view {
		if l.st.entries[id].Name == name {
			return pos
		}
	}
	for pos, id := range l.view {
		if samePath(l.st.entries[id].Name, name) {
			return pos
		}
	}
	return -1
}
