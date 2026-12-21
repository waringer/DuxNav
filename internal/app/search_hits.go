package app

import (
	"errors"
	"io/fs"
)

// rechecks reports whether recheckHits can do anything: only a loaded search
// result has hits.
func (l *Lister) rechecks() bool {
	return IsSearch(l.Path) && !l.Loading && !l.suspended && !l.deferred && l.fs != nil
}

// recheckHits looks again at the hits of a search result after a job:
// those at or below one of gone (removed or moved away) are read again,
// and those gone disappear; the rest are updated in place, keeping
// selection and cursor. Those at or below the From of one of renamed take
// the new path, selected and under the cursor as before, also if they no
// longer match. New files are not looked for; that is F5. The lister must
// be one that rechecks. The disk is read in the background; the result
// comes through the inbox like a watcher update.
func (l *Lister) recheckHits(gone, renamed *pathIndex) {
	l.idByName("") // builds byName
	var check []string
	moves := map[string]string{} // old hit → new path
	for n := range l.byName {
		if to, ok := renamed.atOnce(n); ok {
			moves[n] = to
			continue
		}
		if gone.has(n) {
			check = append(check, n)
		}
	}
	if len(check) == 0 && len(moves) == 0 {
		return
	}
	gen, dir, p := l.gen, l.Path, l.fs
	go func() {
		var u watchUpdate
		stat := func(n, from string) {
			e, err := p.Stat(dir, n)
			switch {
			case err == nil:
				u.items = append(u.items, watchItem{name: n, entry: e, exists: true, from: from})
			case errors.Is(err, fs.ErrNotExist):
				u.items = append(u.items, watchItem{name: n})
			}
			// Other errors (e.g. access denied): keep what we show.
		}
		for _, n := range check {
			stat(n, "")
		}
		// All old names go first: a renamed hit may take the name of
		// another one (a→b, b→c).
		for n := range moves {
			u.items = append(u.items, watchItem{name: n})
		}
		for n, to := range moves {
			stat(to, n)
		}
		l.mu.Lock()
		if l.inbox.gen == gen {
			l.inbox.watch = append(l.inbox.watch, u)
		}
		l.mu.Unlock()
		l.invalidate()
	}()
}

// RecheckHits calls Lister.recheckHits for every tab with a search result; a
// hidden one reads the search anew when shown.
func (w *Workspace) RecheckHits(gone []string, renamed []Move) {
	if len(gone) == 0 && len(renamed) == 0 {
		return
	}
	var goneAt, renamedAt *pathIndex // built only if a tab needs them
	for _, p := range w.Panes {
		for _, l := range p.Tabs {
			if !l.rechecks() {
				continue
			}
			if goneAt == nil {
				goneAt, renamedAt = newGoneIndex(gone), newPathIndex(renamed)
			}
			l.recheckHits(goneAt, renamedAt)
		}
	}
}
