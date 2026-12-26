package app

import "github.com/waringer/DuxNav/internal/vfs"

// Folder sizes in the lister. A computed size goes into the folder's entry
// (Size), so sorting by size and the totals need no special case; an entry
// is replaced like a watcher change when its size changes.

// dirSized returns e with the computed size of its folder, if known, and
// whether it is exact: not if parts of the folder could not be read.
func (l *Lister) dirSized(e vfs.Entry) (vfs.Entry, bool) {
	if !e.IsDir() || IsPseudo(l.Path) || l.Sizes == nil {
		return e, false
	}
	ds, ok := l.Sizes.Get(JoinChild(l.Path, e.Name))
	if !ok || !ds.Done {
		e.Size = 0
		return e, false
	}
	e.Size = ds.Bytes
	return e, !ds.Incomplete
}

// DirSize returns the size of the folder in row pos, computed or being
// computed.
func (l *Lister) DirSize(pos int) (DirSize, bool) {
	e := l.Entry(pos)
	if !e.IsDir() || IsPseudo(l.Path) {
		return DirSize{}, false
	}
	return l.Sizes.Get(JoinChild(l.Path, e.Name))
}

// SelDirsUnsized is the number of selected folders whose size is not
// known exactly; the selection total is a lower bound while it is not 0.
func (l *Lister) SelDirsUnsized() int {
	if IsPseudo(l.Path) {
		return 0
	}
	return l.SelDirs - l.selDirsSized
}

// Reload refreshes the location (F5) and drops the folder sizes in and
// above it, so they are computed anew.
func (l *Lister) Reload() {
	if !IsPseudo(l.Path) {
		l.Sizes.Invalidate(l.Path)
	}
	l.Refresh()
}

// CalcSizes computes the sizes of the selected folders, or of the folder
// under the cursor if none is selected.
func (l *Lister) CalcSizes() {
	if l.Sizes == nil || IsPseudo(l.Path) {
		return
	}
	for _, e := range l.selectedOrCursor() {
		if e.IsDir() {
			l.Sizes.Request(JoinChild(l.Path, e.Name))
		}
	}
}

// CancelSizes stops the computations for folders of this lister, the
// automatic ones until the next load; it reports whether any was running.
func (l *Lister) CancelSizes() bool {
	if l.Sizes == nil || IsPseudo(l.Path) {
		return false
	}
	if l.FolderSizes {
		l.autoOff = true
	}
	var paths []string
	for _, id := range l.order {
		if e := &l.st.entries[id]; e.IsDir() {
			if p := JoinChild(l.Path, e.Name); l.Sizes.Running(p) {
				paths = append(paths, p)
			}
		}
	}
	l.Sizes.Cancel(paths)
	return len(paths) > 0
}

// selectedOrCursor returns the selected entries, or the one under the
// cursor.
func (l *Lister) selectedOrCursor() []vfs.Entry {
	var out []vfs.Entry
	for _, id := range l.order {
		if l.st.selected(id) {
			out = append(out, l.st.entries[id])
		}
	}
	if len(out) == 0 {
		if e, ok := l.CursorEntry(); ok {
			out = append(out, *e)
		}
	}
	return out
}

// applySizes updates the entries of folders whose size changed.
func (l *Lister) applySizes() {
	changed := l.Sizes.Changed()
	if len(changed) == 0 || IsPseudo(l.Path) || !l.hasPath {
		return
	}
	var ed edit
	for _, p := range changed {
		parent, name := parentOf(p)
		if !samePath(parent, l.Path) {
			continue
		}
		id, ok := l.idByName(name)
		if !ok || l.ghost(id) {
			continue
		}
		if _, known := l.Sizes.Get(p); !known {
			l.autoAll = false // dropped: queue it again
		}
		old := l.st.entries[id]
		e, sized := l.dirSized(old)
		if e == old && sized == (l.st.flags[id]&FlagSized != 0) {
			continue
		}
		l.replaceEntry(id, e, sized, &ed)
	}
	if len(ed.gone) > 0 {
		l.commit(ed)
		l.fixCursor()
	}
}

// idByName returns the live entry called name.
func (l *Lister) idByName(name string) (int32, bool) {
	if l.byName == nil {
		l.byName = make(map[string]int32, len(l.order))
		for _, id := range l.order {
			l.byName[l.st.entries[id].Name] = id
		}
	}
	id, ok := l.byName[name]
	return id, ok
}

// replaceEntry replaces entry old by e (same name), keeping selection,
// cursor and anchor; order and view change with the commit of ed.
func (l *Lister) replaceEntry(old int32, e vfs.Entry, sized bool, ed *edit) {
	wasSel, wasCursor, wasAnchor := l.st.selected(old), l.cursorID == old, l.anchorID == old
	key := l.st.keys[old]
	l.removeID(old, ed)
	id := l.st.add(e, key)
	if sized {
		l.st.flags[id] |= FlagSized
	}
	l.count(&e, 1)
	l.byName[e.Name] = id
	if wasSel {
		l.setSelected(id, true)
	}
	ed.added = append(ed.added, id)
	if wasCursor {
		l.cursorID = id
	}
	if wasAnchor {
		l.anchorID = id
	}
}

// SetFolderSizes switches the automatic folder sizes of this tab.
func (l *Lister) SetFolderSizes(on bool) {
	if on == l.FolderSizes {
		return
	}
	l.FolderSizes = on
	l.autoAll, l.autoOff = false, false
	if !on && l.hasPath {
		l.Sizes.DropAuto(l.Path)
	}
}

// FolderSizesActive reports whether the automatic folder sizes work here:
// switched on and on a local drive.
func (l *Lister) FolderSizesActive() bool {
	return l.FolderSizes && l.hasPath && l.Sizes.AutoAllowed(l.Path)
}

// AutoSizes asks for the sizes of the folders in the visible rows first
// .. first+n-1 (view positions), then once for all others; call each frame
// for a visible lister. Folders on screen in the latest frame come first,
// from the top; all the others come after those.
func (l *Lister) AutoSizes(first, n int) {
	if !l.FolderSizesActive() || l.autoOff || l.Loading || l.Sorting {
		return
	}
	s := l.Sizes
	if f := s.Frame(); l.autoFrame != f-1 && l.autoFrame != f {
		l.autoAll = false // not shown meanwhile: queued ones were dropped
	}
	l.autoFrame = s.Frame()
	s.Keep(l.Path)
	top := s.Frame() << 20
	for i := max(first, 0); i < first+n && i < len(l.view); i++ {
		if e := &l.st.entries[l.view[i]]; e.IsDir() && !l.ghost(l.view[i]) {
			s.RequestAuto(JoinChild(l.Path, e.Name), l.Path, top-int64(i-first))
		}
	}
	if l.autoAll {
		return
	}
	l.autoAll = true
	queued := 0
	for i, id := range l.rows {
		if queued == AutoQueueMax {
			break
		}
		if e := &l.st.entries[id]; e.IsDir() && !l.ghost(id) {
			s.RequestAuto(JoinChild(l.Path, e.Name), l.Path, -int64(i))
			queued++
		}
	}
}
