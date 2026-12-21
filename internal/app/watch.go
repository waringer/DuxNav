package app

import (
	"context"
	"errors"
	"io/fs"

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
}

type watchUpdate struct {
	items    []watchItem
	overflow bool
}

// startWatch watches the current folder until the next navigation or
// Suspend.
func (l *Lister) startWatch() {
	w, ok := l.fs.(vfs.Watcher)
	if !ok || l.loadCtx == nil || l.suspended || IsPseudo(l.Path) {
		return
	}
	l.stopWatch()
	ctx, cancel := context.WithCancel(l.loadCtx)
	l.watchCancel = cancel
	gen, dir, p := l.gen, l.Path, l.fs
	go func() {
		err := w.Watch(ctx, dir, func(c vfs.Changes) {
			u := watchUpdate{overflow: c.Overflow || len(c.Names) > maxWatchBatch}
			if !u.overflow {
				for _, n := range c.Names {
					e, err := p.Stat(dir, n)
					switch {
					case err == nil:
						u.items = append(u.items, watchItem{name: n, entry: e, exists: true})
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
	dirs := false
	l.idByName("") // builds byName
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
		// Something changed in this folder: its size and those of the
		// folders above are stale, and so is the size of a changed
		// subfolder.
		l.Sizes.InvalidateUp(l.Path)
		if had && l.st.entries[old].IsDir() || it.exists && it.entry.IsDir() {
			l.Sizes.Invalidate(JoinChild(l.Path, it.name))
		}
		sized := false
		if it.exists {
			it.entry, sized = l.dirSized(it.entry)
		}
		dirs = dirs || it.entry.IsDir() || had && l.st.entries[old].IsDir()
		wasSel, wasCursor := false, false
		if had {
			wasSel, wasCursor = l.st.selected(old), l.cursorID == old
			l.removeID(old)
			delete(l.byName, it.name)
		}
		if !it.exists {
			continue
		}
		if it.from != "" {
			wasSel, wasCursor = fromSel[it.from], fromCursor == it.from
		}
		id := l.st.add(it.entry, EntryKey(&it.entry))
		if sized {
			l.st.flags[id] |= FlagSized
		}
		l.count(&it.entry, 1)
		l.byName[it.name] = id
		if wasSel {
			l.setSelected(id, true)
		}
		l.insertID(id, true)
		if wasCursor {
			l.cursorID = id
		}
	}
	// Every change leaves a tombstone; a folder watched for long with steady
	// changes (a growing log file) would grow the store without bound. Not
	// while a view is built in the background: its ids would no longer fit.
	if l.st.needsCompaction() && !l.Sorting {
		l.compact()
	}
	l.fixCursor()
	if dirs && l.OnDirsChanged != nil {
		l.OnDirsChanged(l.Path)
	}
}
