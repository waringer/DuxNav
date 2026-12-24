package app

import (
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// Whether a command has something to work on is asked in every frame, for
// each button of a toolbar: these answers stop at the first entry instead
// of collecting the whole selection.

// freeAnswer is the last answer of HasTarget about the selection.
type freeAnswer struct {
	id             int32  // a selected entry that was not busy, if ok
	ok, known      bool   // known: there is an answer
	gen, sel, jobs uint64 // the state it is for (Lister.gen, selSeq, JobSeq)
	next           time.Time
	waking         bool // a redraw at next is on its way
}

// freeShare and freeMaxWait pace the search for an entry the jobs no
// longer use, while they change all the time: it takes one freeShare-th of
// the time at most and comes after freeMaxWait at the latest.
const (
	freeShare   = 10
	freeMaxWait = time.Second
)

// HasTarget reports whether commands on files have something to work on:
// a selected entry that is not busy, else such an entry under the cursor.
// While jobs use the whole of a large selection, the answer may be up to
// freeMaxWait old.
func (l *Lister) HasTarget() bool { return l.freeSelected() || l.freeCursor(nil) }

// HasTargetWith is HasTarget for the entries with ok; the cursor counts
// only if no entry at all is selected and not busy.
func (l *Lister) HasTargetWith(ok func(e *vfs.Entry) bool) bool {
	if l.freeSelected() {
		return l.countSelected(1, ok) > 0
	}
	return l.freeCursor(ok)
}

// SelectedUpTo returns the number of SelectedNames, n at most.
func (l *Lister) SelectedUpTo(n int) int { return l.countSelected(n, nil) }

// freeCursor reports whether the entry under the cursor is not busy and has
// ok (nil: any).
func (l *Lister) freeCursor(ok func(e *vfs.Entry) bool) bool {
	e, has := l.CursorEntry()
	return has && !l.Busy(l.Cursor) && (ok == nil || ok(e))
}

// freeSelected reports whether an entry is selected and not busy.
func (l *Lister) freeSelected() bool {
	if l.SelDirs+l.SelFiles == 0 {
		return false
	}
	f := &l.free
	same := f.known && f.gen == l.gen && f.sel == l.selSeq
	if same && f.ok && int(f.id) < len(l.st.flags) && l.st.selected(f.id) && l.st.live(f.id) && !l.busy(f.id) {
		return true // still that one
	}
	var jobs uint64
	if l.JobSeq != nil {
		jobs = l.JobSeq()
	}
	start := time.Now()
	if same && !f.ok && l.JobSeq != nil {
		if f.jobs == jobs {
			return false
		}
		if wait := f.next.Sub(start); wait > 0 {
			if !f.waking {
				f.waking = true
				time.AfterFunc(wait, l.invalidate)
			}
			return false
		}
	}
	*f = freeAnswer{known: true, gen: l.gen, sel: l.selSeq, jobs: jobs}
	l.eachSelected(nil, func(id int32) bool {
		f.id, f.ok = id, true
		return false
	})
	now := time.Now()
	f.next = now.Add(min(now.Sub(start)*freeShare, freeMaxWait))
	return f.ok
}

// countSelected counts the selected entries with ok (nil: all) that are not
// busy, n at most.
func (l *Lister) countSelected(n int, ok func(e *vfs.Entry) bool) int {
	got := 0
	if n > 0 {
		l.eachSelected(ok, func(int32) bool {
			got++
			return got < n
		})
	}
	return got
}

// eachSelected calls fn for the selected entries with ok (nil: all) that
// are not busy, in view order, until it returns false. The jobs are asked
// for more and more entries at once: mostly the first ones will do.
func (l *Lister) eachSelected(ok func(e *vfs.Entry) bool, fn func(id int32) bool) {
	left := l.SelDirs + l.SelFiles
	size := busyFew
	var ids []int32
	flush := func() bool {
		busy := l.busyOf(ids)
		for k, id := range ids {
			if !busy(k) && !fn(id) {
				return false
			}
		}
		ids, size = ids[:0], size*8
		return true
	}
	for _, id := range l.view {
		if left == 0 {
			break
		}
		if !l.st.selected(id) {
			continue
		}
		left--
		if ok != nil && !ok(&l.st.entries[id]) {
			continue
		}
		if ids = append(ids, id); len(ids) == size && !flush() {
			return
		}
	}
	flush()
}
