package ui

import (
	"path/filepath"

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

// none reports whether nothing has a role in q as of the change seq of its
// marks; false if that is not known yet (sync). It does not ask q.
func (s *jobMarkSet) none(q *job.Queue, seq uint64) bool {
	return s.q == q && s.seq == seq && !s.any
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

// dimRoles are the roles drawn dimmed: the target of a job and the source
// of a move. Sources of a copy stay as they are.
const dimRoles = job.Target | job.MoveSource

// dimmed reports whether path is drawn dimmed (dimRoles).
func (s *jobMarkSet) dimmed(path string) bool { return s.role(path)&dimRoles != 0 }

// dimmedIn is dimmed for the n entries of l called name(i), nil if none is.
// It asks the queue once per folder (search hits lie in several).
func (s *jobMarkSet) dimmedIn(l *app.Lister, n int, name func(i int) string) []bool {
	if !s.any {
		return nil
	}
	type folder struct {
		names []string
		at    []int // their places
	}
	folders := map[string]*folder{}
	if app.IsPseudo(l.Path) { // entries are named by their path
		for i := range n {
			p := name(i)
			dir := filepath.Dir(p)
			f := folders[dir]
			if f == nil {
				f = &folder{}
				folders[dir] = f
			}
			f.names, f.at = append(f.names, filepath.Base(p)), append(f.at, i)
		}
	} else {
		f := &folder{names: make([]string, n)}
		for i := range n {
			f.names[i] = name(i)
		}
		folders[l.Path] = f
	}
	var out []bool
	for dir, f := range folders {
		for k, r := range s.q.MarksOf(dir, f.names) {
			if r&dimRoles == 0 {
				continue
			}
			if out == nil {
				out = make([]bool, n)
			}
			if f.at != nil {
				k = f.at[k]
			}
			out[k] = true
		}
	}
	return out
}

// copied reports whether path is (in) the source of a copy: its icon gets
// the copy badge.
func (s *jobMarkSet) copied(path string) bool {
	return s.role(path)&job.CopySource != 0
}

// syncPlaceholders shows in l the entries the jobs have still to create
// there (job.Queue.Pending, asked in the background), and lets l know which
// of its entries the jobs use (they are busy, M7e6b).
func (u *Window) syncPlaceholders(l *app.Lister) {
	if l.JobBusy == nil {
		l.JobBusy = func(name string) bool { return u.jobMarks.dimmed(l.Join(name)) }
		l.JobsBusy = func(n int, name func(i int) string) []bool { return u.jobMarks.dimmedIn(l, n, name) }
		l.JobSeq = func() uint64 { return u.jobMarks.seq }
	}
	if u.jobs.q == nil {
		return
	}
	seq, pending := u.jobs.q.MarksSeq(), u.jobs.q.Pending
	if seq == 0 || u.jobMarks.none(u.jobs.q, seq) {
		pending = nil
	}
	l.SyncPlaceholders(seq+1, pending) // 0 is a new location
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
