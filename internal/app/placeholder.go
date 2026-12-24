package app

import (
	"maps"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// ghostSync is the state of SyncPlaceholders.
type ghostSync struct {
	path string     // the folder it is about
	last *ghostList // the newest answer for path
	next time.Time  // no question before
	wake time.Time  // when a timer set for next ends
	busy bool       // a question is under way
}

// ghostList is an answer to SyncPlaceholders; it does not change.
type ghostList struct {
	path string
	key  uint64
	es   []vfs.Entry
	keys map[string]NameKey // sort keys of es by name, may hold more
	took time.Duration
}

// Asking for the placeholders takes up to a ghostShare-th of the time, but
// is not put off for longer than ghostMaxWait.
const (
	ghostShare   = 10
	ghostMaxWait = time.Second
)

// SyncPlaceholders keeps the placeholders (SetPlaceholders) as pending
// tells for the folder shown, asking anew whenever key grew; key grows with
// every change of what pending returns. nil means nothing is pending
// anywhere. Call it once per frame after Update: pending runs in the
// background, one call at a time, and the more there is to do the less
// often. A lister not visible asks nothing, Resume lists it anew.
func (l *Lister) SyncPlaceholders(key uint64, pending func(dir string) []vfs.Entry) {
	s := &l.ghostSync
	if l.suspended {
		s.last = nil // out of date once it is shown again
		l.takeGhosts()
		return
	}
	if l.Loading || !l.switched || IsPseudo(l.Path) {
		return
	}
	if s.path != l.Path {
		s.path, s.last, s.next = l.Path, nil, time.Time{}
	}
	in := l.takeGhosts()
	if in != nil && (in.path != l.Path || s.last != nil && in.key < s.last.key) {
		in = nil
	}
	if in != nil {
		s.last = in
	}
	if pending == nil && (s.last == nil || s.last.key != key || len(s.last.es) > 0) {
		s.last = &ghostList{path: l.Path, key: key}
	}
	start := time.Now()
	if s.last != nil { // also after a refresh, which dropped the placeholders
		l.setPlaceholders(s.last.key, s.last.es, s.last.keys)
	}
	now := time.Now()
	if in != nil {
		s.next = now.Add(min(ghostShare*(in.took+now.Sub(start)), ghostMaxWait))
	}
	if s.busy || s.last != nil && s.last.key == key {
		return
	}
	if wait := s.next.Sub(now); wait > 0 {
		if !s.wake.After(now) { // no timer pending
			s.wake = s.next
			time.AfterFunc(wait, l.invalidate)
		}
		return
	}
	s.busy = true
	path, last := l.Path, s.last
	go func() {
		start := time.Now()
		r := &ghostList{path: path, key: key, es: pending(path)}
		r.addKeys(last)
		r.took = time.Since(start)
		l.mu.Lock()
		l.ghostIn = r
		l.mu.Unlock()
		l.invalidate()
	}()
}

// takeGhosts returns the answer that came in, nil if there is none.
func (l *Lister) takeGhosts() *ghostList {
	l.mu.Lock()
	in := l.ghostIn
	l.ghostIn = nil
	l.mu.Unlock()
	if in != nil {
		l.ghostSync.busy = false
	}
	return in
}

// addKeys computes the sort keys of g, taking over those of the answer
// last (may be nil).
func (g *ghostList) addKeys(last *ghostList) {
	if len(g.es) == 0 {
		return
	}
	if last != nil {
		g.keys = last.keys
	}
	var kc *nameCollator
	for i := range g.es {
		e := &g.es[i]
		if _, ok := g.keys[e.Name]; ok {
			continue
		}
		if kc == nil {
			kc = newNameCollator()
			if g.keys = maps.Clone(g.keys); g.keys == nil { // the UI goroutine reads that of last
				g.keys = make(map[string]NameKey, len(g.es))
			}
		}
		g.keys[e.Name] = kc.entryKey(e)
	}
}

// SetPlaceholders shows es, the entries jobs have still to create in this
// folder (job.Queue.Pending), as placeholders (FlagGhost) where no entry of
// that name (in any case) is shown. Placeholders not in es any more are
// checked on the disk in the background and replaced by the real entry or
// removed. key identifies es (the marks of the jobs): a call with the key
// of the last one does nothing. While the folder loads nothing is done; a
// new location starts without placeholders (PlaceholderKey 0).
func (l *Lister) SetPlaceholders(key uint64, es []vfs.Entry) { l.setPlaceholders(key, es, nil) }

// setPlaceholders is SetPlaceholders with sort keys by name, as far as they
// are known.
func (l *Lister) setPlaceholders(key uint64, es []vfs.Entry, keys map[string]NameKey) {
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
	var added []int32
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
		added = append(added, l.addGhost(e, keys))
	}
	l.insertIDs(added, true)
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
// totals. The caller inserts the id returned (insertIDs). keys are those of
// setPlaceholders.
func (l *Lister) addGhost(e vfs.Entry, keys map[string]NameKey) int32 {
	e.ModTime, e.Created = 0, 0
	if e.IsDir() {
		e.Size = 0
	}
	k, ok := keys[e.Name]
	if !ok {
		k = EntryKey(&e)
	}
	id := l.st.add(e, k)
	l.st.flags[id] |= FlagGhost
	l.byName[e.Name] = id
	if l.ghosts == nil {
		l.ghosts = map[string]bool{}
	}
	l.ghosts[e.Name] = false
	return id
}

// resolveGhosts looks up the placeholders names on the disk in the
// background; Update replaces each by its entry or removes it (as a change
// the watcher saw).
func (l *Lister) resolveGhosts(names []string) {
	gen, dir, p := l.gen, l.Path, l.Provider()
	go func() {
		var u watchUpdate
		for _, n := range names {
			if e, err := p.Stat(dir, n); err == nil {
				u.items = append(u.items, foundItem(n, e))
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
