package app

import (
	"errors"
	"io/fs"
)

// RecheckHits looks again at the hits of a search result after a job:
// those at or below one of gone (removed or moved away) are read again,
// and those gone disappear; the rest are updated in place, keeping
// selection and cursor. Those at or below the From of one of renamed take
// the new path, selected and under the cursor as before, also if they no
// longer match. New files are not looked
// for; that is F5. It does nothing outside a search result and while the
// search still runs. The disk is read in the background; the result comes
// through the inbox like a watcher update.
func (l *Lister) RecheckHits(gone []string, renamed []Move) {
	if !IsSearch(l.Path) || len(gone) == 0 && len(renamed) == 0 || l.Loading || l.suspended || l.deferred || l.fs == nil {
		return
	}
	l.idByName("") // builds byName
	var check []string
	moves := map[string]string{} // old hit → new path
	for n := range l.byName {
		if to, ok := movedAny(n, renamed); ok {
			moves[n] = to
			continue
		}
		for _, p := range gone {
			if _, ok := movedPath(n, p, p); ok {
				check = append(check, n)
				break
			}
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

// RecheckHits calls Lister.RecheckHits for every tab; a hidden one reads
// the search anew when shown.
func (w *Workspace) RecheckHits(gone []string, renamed []Move) {
	if len(gone) == 0 && len(renamed) == 0 {
		return
	}
	for _, p := range w.Panes {
		for _, l := range p.Tabs {
			l.RecheckHits(gone, renamed)
		}
	}
}
