package ui

import (
	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// jobMarkSet caches what drawn paths are to the copies and moves that are
// not done yet (job.Queue.MarkOf): the lists draw targets and sources of a
// move dimmed (M7e6). The cache holds until the marks change (sync), so
// each row asks the queue at most once per change; it reads memory only.
type jobMarkSet struct {
	q     *job.Queue
	seq   uint64
	any   bool // some path has a role
	cache map[string]job.Role
}

// sync drops the cache if the marks of q changed since the last call.
func (s *jobMarkSet) sync(q *job.Queue) {
	seq := q.MarksSeq()
	if s.q == q && seq == s.seq {
		return
	}
	s.q, s.seq = q, seq
	s.any = q.HasMarks()
	s.cache = nil
}

// role returns what path is to the running jobs.
func (s *jobMarkSet) role(path string) job.Role {
	if !s.any {
		return 0
	}
	k := cutKey(path)
	r, ok := s.cache[k]
	if !ok {
		r = s.q.MarkOf(path)
		if s.cache == nil {
			s.cache = map[string]job.Role{}
		}
		s.cache[k] = r
	}
	return r
}

// dimmed reports whether path is drawn dimmed: the target of a job or the
// source of a move. Sources of a copy stay as they are.
func (s *jobMarkSet) dimmed(path string) bool {
	return s.role(path)&(job.Target|job.MoveSource) != 0
}

// copied reports whether path is (in) the source of a copy: its icon gets
// the copy badge.
func (s *jobMarkSet) copied(path string) bool {
	return s.role(path)&job.CopySource != 0
}

// syncPlaceholders shows in l the entries the jobs have still to create
// there (job.Queue.Pending), once per change of the marks or location, and
// lets l know which of its entries the jobs use (they are busy, M7e6b); it
// reads memory only.
func (u *Window) syncPlaceholders(l *app.Lister) {
	if l.JobBusy == nil {
		l.JobBusy = func(name string) bool { return u.jobMarks.dimmed(l.Join(name)) }
	}
	if app.IsPseudo(l.Path) || u.jobs.q == nil {
		return
	}
	key := u.jobs.q.MarksSeq() + 1 // 0 is a new location
	if l.PlaceholderKey() == key {
		return
	}
	l.SetPlaceholders(key, u.jobs.q.Pending(l.Path))
}

// openable reports whether row i of l may be opened while it is busy: a
// folder a job copies or moves into or out of can be entered, a
// placeholder or a file in use cannot.
func openable(l *app.Lister, i int) bool {
	if app.IsVirtual(l.Path) && !app.IsSearch(l.Path) { // nothing in the recycle bin opens
		return false
	}
	return !l.Busy(i) || !l.IsPlaceholder(i) && l.Entry(i).IsDir()
}

// jobBadge adds the copy badge to ic, an icon of px×px pixels of path, if
// path is copied right now.
func (u *Window) jobBadge(ic widget.Icon, path string, px int) widget.Icon {
	if !u.jobMarks.copied(path) {
		return ic
	}
	if op, ok := u.th.Icons.Icon(uiicons.MenuCopy, widget.BadgeSize(px), u.th.Accent); ok {
		ic.Badge, ic.BadgeBg = op, u.th.Bg
	}
	return ic
}
