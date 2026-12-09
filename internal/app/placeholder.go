package app

import (
	"strings"

	"github.com/waringer/DuxNav/internal/vfs"
)

// SetPlaceholders shows es, the entries jobs have still to create in this
// folder (job.Queue.Pending), as placeholders (FlagGhost) where no entry of
// that name (in any case) is shown. Placeholders not in es any more are
// checked on the disk in the background and replaced by the real entry or
// removed. key identifies es (the marks of the jobs): a call with the key
// of the last one does nothing. While the folder loads nothing is done; a
// new location starts without placeholders (PlaceholderKey 0).
func (l *Lister) SetPlaceholders(key uint64, es []vfs.Entry) {
	if key == l.ghostKey || l.Loading || !l.switched || IsPseudo(l.Path) {
		return
	}
	l.ghostKey = key
	if len(es) == 0 && len(l.ghosts) == 0 {
		return
	}
	l.idByName("") // builds byName
	want := make(map[string]bool, len(es))
	var folded map[string]bool // the names shown, in lower case
	for _, e := range es {
		if id, ok := l.byName[e.Name]; ok {
			if l.ghost(id) {
				want[e.Name] = true
				l.ghosts[e.Name] = false // wanted again: not resolving
			}
			continue
		}
		if folded == nil {
			folded = make(map[string]bool, len(l.byName))
			for n := range l.byName {
				folded[strings.ToLower(n)] = true
			}
		}
		if folded[strings.ToLower(e.Name)] {
			continue
		}
		folded[strings.ToLower(e.Name)] = true
		want[e.Name] = true
		l.addGhost(e)
	}
	var gone []string
	for n, resolving := range l.ghosts {
		if !want[n] && !resolving {
			l.ghosts[n] = true
			gone = append(gone, n)
		}
	}
	if len(gone) > 0 {
		l.resolveGhosts(gone)
	}
	l.fixCursor()
}

// PlaceholderKey is the key of the last SetPlaceholders that took effect, 0
// for a new location.
func (l *Lister) PlaceholderKey() uint64 { return l.ghostKey }

// IsPlaceholder reports whether row pos is a placeholder (SetPlaceholders).
func (l *Lister) IsPlaceholder(pos int) bool { return l.ghost(l.view[pos]) }

// addGhost adds e as a placeholder: without times, not counted in the
// totals.
func (l *Lister) addGhost(e vfs.Entry) {
	e.ModTime, e.Created = 0, 0
	if e.IsDir() {
		e.Size = 0
	}
	id := l.st.add(e, EntryKey(&e))
	l.st.flags[id] |= FlagGhost
	l.byName[e.Name] = id
	if l.ghosts == nil {
		l.ghosts = map[string]bool{}
	}
	l.ghosts[e.Name] = false
	l.insertID(id, true)
}

// resolveGhosts looks up the placeholders names on the disk in the
// background; Update replaces each by its entry or removes it (as a change
// the watcher saw).
func (l *Lister) resolveGhosts(names []string) {
	gen, dir, p := l.gen, l.Path, l.fs
	go func() {
		var u watchUpdate
		for _, n := range names {
			if e, err := p.Stat(dir, n); err == nil {
				u.items = append(u.items, watchItem{name: n, entry: e, exists: true})
			} else {
				u.items = append(u.items, watchItem{name: n}) // also if unreadable: the job is done with it
			}
		}
		l.mu.Lock()
		if l.inbox.gen == gen {
			l.inbox.watch = append(l.inbox.watch, u)
		}
		l.mu.Unlock()
		l.invalidate()
	}()
}

// ghost reports whether entry id is a placeholder.
func (l *Lister) ghost(id int32) bool { return l.st.flags[id]&FlagGhost != 0 }
