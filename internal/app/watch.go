package app

import (
	"context"
	"errors"
	"io/fs"
	"slices"

	"github.com/waringer/DuxNav/internal/vfs"
)

// maxWatchBatch is the largest change batch applied as a diff; larger
// bursts reload the folder instead.
const maxWatchBatch = 1000

type watchItem struct {
	name   string
	entry  vfs.Entry
	exists bool
	from   string // old name of a renamed hit: it keeps its selection and cursor
	key    NameKey
}

// foundItem is the item of the entry e found as name, with its sort key:
// computed here, in the goroutine that read e, not on the UI goroutine.
func foundItem(name string, e vfs.Entry) watchItem {
	return watchItem{name: name, entry: e, exists: true, key: EntryKey(&e)}
}

type watchUpdate struct {
	items    []watchItem
	overflow bool
}

// joinChanges joins the changes of us up to the first overflow, to be
// applied together: many updates may wait when no frame was drawn for a
// while. An update with renamed hits begins a new part, since it looks up
// the old names as the changes before it left them.
func joinChanges(us []watchUpdate) (parts [][]watchItem, overflow bool) {
	for _, u := range us {
		if u.overflow {
			return parts, true
		}
		renames := slices.ContainsFunc(u.items, func(it watchItem) bool { return it.from != "" })
		if n := len(parts); n > 0 && !renames {
			parts[n-1] = append(parts[n-1], u.items...)
		} else {
			parts = append(parts, u.items)
		}
	}
	return parts, false
}

// startWatch watches the current folder until the next navigation or
// Suspend, one opened as admin with the rights given for it.
func (l *Lister) startWatch() {
	p := fsFor(l.fs, l.grant, l.Path)
	w, ok := p.(vfs.Watcher)
	if !ok || l.loadCtx == nil || l.suspended || IsPseudo(l.Path) {
		return
	}
	l.stopWatch()
	ctx, cancel := context.WithCancel(l.loadCtx)
	l.watchCancel = cancel
	gen, dir := l.gen, l.Path
	go func() {
		err := w.Watch(ctx, dir, func(c vfs.Changes) {
			u := watchUpdate{overflow: c.Overflow || len(c.Names) > maxWatchBatch}
			if !u.overflow {
				for _, n := range c.Names {
					e, err := p.Stat(dir, n)
					switch {
					case err == nil:
						u.items = append(u.items, foundItem(n, e))
					case errors.Is(err, fs.ErrNotExist):
						u.items = append(u.items, watchItem{name: n})
					}
					// Other errors (e.g. access denied): keep what we show.
				}
			}
			l.mu.Lock()
			if l.inbox.gen == gen {
				l.inbox.watch = append(l.inbox.watch, u)
			}
			l.mu.Unlock()
			l.invalidate()
		})
		if err != nil && ctx.Err() == nil {
			// Windows ends the watch of a folder that is deleted with an
			// error, not an event: then it is loaded again (Missing).
			parent, name := parentOf(dir)
			_, serr := p.Stat(parent, name)
			gone := parent != ThisPC && errors.Is(serr, fs.ErrNotExist)
			l.mu.Lock()
			if l.inbox.gen == gen {
				if gone {
					l.inbox.gone = true
				} else {
					l.inbox.watchErr = err
				}
			}
			l.mu.Unlock()
			l.invalidate()
		}
	}()
}

func (l *Lister) stopWatch() {
	if l.watchCancel != nil {
		l.watchCancel()
		l.watchCancel = nil
	}
}

// Close stops loading and watching for good (closed tab).
func (l *Lister) Close() {
	if l.cancel != nil {
		l.cancel()
	}
	l.stopWatch()
	l.mu.Lock()
	l.takeGrant().end()
	l.mu.Unlock()
	l.setGrant(nil)
	l.suspended = true
	l.deferred = false
}

// Suspend stops watching while the lister is not visible (inactive tab).
// The entries stay; Resume reloads them.
func (l *Lister) Suspend() {
	if l.suspended {
		return
	}
	l.suspended = true
	l.stopWatch()
}

// Resume undoes Suspend: a lister that was never loaded (Defer) loads now,
// otherwise it refreshes, keeping cursor and selection, and watches again.
// A location that is gone becomes Missing; after Removed the nearest parent
// that exists is shown instead.
func (l *Lister) Resume() {
	if !l.suspended {
		return
	}
	l.suspended = false
	switch {
	case l.deferred:
		fb := l.resumeFallback
		l.deferred, l.resumeFallback = false, false
		l.load(loadTarget{path: l.Path, selectName: l.deferSelect, fallback: fb, missing: !fb, fileToFolder: l.deferFile})
	case !l.Loading:
		l.Refresh()
	}
}

// sameListed reports whether a stored entry equals one read from the
// disk; a folder's stored Size is its computed size, not read.
func sameListed(stored, read vfs.Entry) bool {
	if stored.IsDir() {
		stored.Size = read.Size
	}
	return stored == read
}

// applyChanges merges watcher results into store, order and view, keeping
// selection and cursor of changed entries.
func (l *Lister) applyChanges(items []watchItem) {
	var ed edit
	var dirs []string // changed subfolders
	l.idByName("")    // builds byName
	// The old names of renamed hits are removed below, before the new ones
	// come.
	fromSel, fromCursor := map[string]bool{}, ""
	for _, it := range items {
		if id, ok := l.byName[it.from]; ok && it.from != "" {
			fromSel[it.from] = l.st.selected(id)
			if l.cursorID == id {
				fromCursor = it.from
			}
		}
	}
	changed := false
	for _, it := range items {
		old, had := l.byName[it.name]
		if had && l.ghost(old) && !it.exists && !l.ghosts[it.name] {
			continue // still to create: only resolving removes a placeholder
		}
		if had && !l.ghost(old) && it.exists && sameListed(l.st.entries[old], it.entry) {
			// E.g. only the access time changed, as when the folder was
			// walked for its size; the size stays valid.
			continue
		}
		if had && l.st.entries[old].IsDir() || it.exists && it.entry.IsDir() {
			dirs = append(dirs, JoinChild(l.Path, it.name))
		}
		if it.entry.IsDir() && l.Sizes != nil && !IsPseudo(l.Path) {
			it.entry.Size = 0 // its size is stale, see below
		}
		changed = true
		wasSel, wasCursor := false, false
		if had {
			wasSel, wasCursor = l.st.selected(old), l.cursorID == old
			l.removeID(old, &ed)
			delete(l.byName, it.name)
		}
		if !it.exists {
			continue
		}
		if it.from != "" {
			wasSel, wasCursor = fromSel[it.from], fromCursor == it.from
		}
		if it.key == (NameKey{}) {
			it.key = EntryKey(&it.entry)
		}
		id := l.st.add(it.entry, it.key)
		l.count(&it.entry, 1)
		l.byName[it.name] = id
		if wasSel {
			l.setSelected(id, true)
		}
		ed.added = append(ed.added, id)
		if wasCursor {
			l.cursorID = id
		}
	}
	l.commit(ed)
	if changed {
		// Something changed in this folder: its size and those of the
		// folders above are stale, and so are the sizes of changed
		// subfolders.
		l.Sizes.InvalidateUp(l.Path)
		l.Sizes.InvalidateAll(dirs)
	}
	// Every change leaves a tombstone; a folder watched for long with steady
	// changes (a growing log file) would grow the store without bound. Not
	// while a view is built in the background: its ids would no longer fit.
	if l.st.needsCompaction() && !l.Sorting {
		l.compact()
	}
	l.fixCursor()
	if len(dirs) > 0 && l.OnDirsChanged != nil {
		l.OnDirsChanged(l.Path)
	}
}
