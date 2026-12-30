package job

import (
	"errors"
	"io/fs"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/samefile"
	"github.com/waringer/DuxNav/internal/vfs"
)

// ErrMaybeSame is the error of a target that is not replaced because the job
// cannot tell whether it is the source itself; with Force it is replaced
// all the same.
var ErrMaybeSame = i18n.Errorf("cannot tell whether source and target are the same file")

// sameFile reports whether replacing dst with src would lose dst
// (samefile.Checker.Same); an error means that the job cannot tell. This
// process looks first; once the job runs elevated, the helper looks at what
// this process cannot.
func (j *job) sameFile(src, dst string, link bool) (bool, error) {
	c := samefile.Checker{FileID: j.q.cfg.FileID, FinalPath: j.q.cfg.FinalPath}
	same, err := c.Same(src, dst, link)
	if err == nil || same {
		return same, nil
	}
	if el, ok := j.fsys().(elevatedFS); ok {
		same, err = el.SameFile(src, dst, link)
	}
	if err != nil {
		dlog.Printf("job %d: cannot tell whether %s and %s are one file: %v", j.id, src, dst, err)
	}
	return same, err
}

// isSame reports whether src and dst are known to be one file.
func (j *job) isSame(src, dst string) bool {
	same, _ := j.sameFile(src, dst, false)
	return same
}

// mayReplace reports whether src may replace dst, which exists; link: src
// is a link. It may not if that would lose dst; where the job cannot tell,
// it asks. A refusal is reported with the step to repeat.
func (j *job) mayReplace(src, dst string, link bool) bool {
	redo := Item{src, dst}
	for {
		same, err := j.sameFile(src, dst, link)
		if same {
			j.fail(dst, errSameFile, redo)
			return false
		}
		if err == nil || !link && j.lookDifferent(src, dst) {
			return true
		}
		switch j.ask(dst, i18n.Errorf("%w: %w", ErrMaybeSame, err), true, true, redo) {
		case Force:
			return true
		case Retry:
		default:
			return false
		}
	}
}

// lookDifferent reports whether size, times or kind of a and b differ, so
// that they cannot be one entry; false if they cannot be read.
func (j *job) lookDifferent(a, b string) bool {
	ea, errA := j.stat(a)
	eb, errB := j.stat(b)
	return errA == nil && errB == nil && !sameLook(ea, eb)
}

// sameLook reports whether size, times and kind of a and b are the same.
func sameLook(a, b vfs.Entry) bool {
	return a.Size == b.Size && a.ModTime == b.ModTime && a.Created == b.Created && a.IsDir() == b.IsDir()
}

// missing reports whether err says that an entry does not exist. A server
// that cannot be reached does not say so, though Go counts
// ERROR_BAD_NETPATH as fs.ErrNotExist.
func missing(err error) bool {
	return errors.Is(err, fs.ErrNotExist) && !platform.IsNetworkError(err)
}

// target returns the entry at dst, if there is one. One that cannot be read
// is asked about: taken for missing, it would be overwritten without a
// question once the job runs elevated or the server is back, or stay
// without a word when it is to be deleted (deleteInstead). ok is false if it
// stays unreadable.
func (j *job) target(dst string, redo Item) (e vfs.Entry, exists, ok bool) {
	for {
		e, err := j.stat(dst)
		if err == nil || missing(err) {
			return e, err == nil, true
		}
		if !j.retry(dst, err, redo) {
			return e, false, false
		}
	}
}

// sourceMark is what a move between volumes knows of a source before it
// copies it, to tell later whether it may remove it (job.settled).
type sourceMark struct {
	unchecked bool                // nothing to compare: a folder link, or a copy
	stamp     *platform.FileStamp // nil: not readable, entry stands in
	entry     vfs.Entry
	err       error // neither readable
}

// leftSource is a source that a move copied to dst but could not remove, for
// Queue.RetryFailed.
type leftSource struct {
	dst    string
	mark   sourceMark // what was copied; unused for a folder
	folder bool       // its contents are moved, it goes only if it is empty
}

// noteLeft notes that the source src is left.
func (j *job) noteLeft(src string, l leftSource) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.left == nil {
		j.left = map[string]leftSource{}
	}
	j.left[pathKey(src)] = l
}

// leftSources returns what noteLeft noted; the job has ended.
func (j *job) leftSources() map[string]leftSource {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.left
}

// mark reads the mark of path. The stamp is read by this process; where it
// has no access, the entry comes from the file system of the job, which may
// be the elevated helper's.
func (j *job) mark(path string) sourceMark {
	if s := j.stamp(path); s != nil {
		return sourceMark{stamp: s}
	}
	e, err := j.stat(path)
	return sourceMark{entry: e, err: err}
}

// unchangedSince tells whether path is still what m was read of: nil,
// errSourceChanged, or errSourceUnchecked with the reason.
func (j *job) unchangedSince(path string, m sourceMark) error {
	switch {
	case m.unchecked:
		return nil
	case m.stamp != nil:
		if now, err := j.q.cfg.Stamp(j.here(path)); err != nil || !platform.SameEntry(*m.stamp, now) {
			return errSourceChanged
		}
		return nil
	}
	now, err := j.stat(path)
	if err := errors.Join(m.err, err); err != nil {
		return i18n.Errorf("%w: %v", errSourceUnchecked, err)
	}
	if !sameLook(m.entry, now) {
		return errSourceChanged
	}
	return nil
}
