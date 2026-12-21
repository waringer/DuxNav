package job

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// maxLinks bounds the links followed from one entry.
const maxLinks = 64

// oneFile reports whether a and b are names of one file or folder (hard
// links, or a junction, subst drive or share on the way); a link is asked
// itself, not its target. Without file IDs (a file system that has none, no
// access) the paths are compared, which misses hard links; false if these
// cannot be resolved either.
func (j *job) oneFile(a, b string) bool {
	ia, _, errA := j.q.cfg.FileID(a)
	ib, _, errB := j.q.cfg.FileID(b)
	if errA == nil && errB == nil && ia.Ino != 0 && ib.Ino != 0 {
		return ia == ib
	}
	pa, errA := j.entryPath(a)
	pb, errB := j.entryPath(b)
	if err := errors.Join(errA, errB); err != nil {
		dlog.Printf("job %d: cannot tell whether %s and %s are one file: %v", j.id, a, b, err)
		return false
	}
	return samePath(pa, pb)
}

// entryPath returns the path of the entry at path with the folders on the
// way resolved, but not the entry itself if it is a link.
func (j *job) entryPath(path string) (string, error) {
	dir, err := j.q.cfg.FinalPath(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, filepath.Base(path)), nil
}

// leadsTo reports whether the link src leads to dst, directly or through
// further links: replacing dst with src would leave a link to itself. Two
// links that lead to the same file do not lead to each other.
func (j *job) leadsTo(src, dst string) bool {
	// The end as the system finds it, also past links of kinds that
	// linkTargets cannot read.
	end, err := j.q.cfg.FinalPath(src)
	if err == nil && j.oneFile(end, dst) {
		return true
	}
	// The links between src and the end.
	todo := []string{src}
	for n := 0; n < len(todo) && n < maxLinks; n++ {
		for _, p := range j.linkTargets(todo[n]) {
			if end != "" {
				// Not where the system goes: the other reading of a
				// relative target.
				if e, err := j.q.cfg.FinalPath(p); err != nil || !samePath(e, end) {
					continue
				}
			}
			if j.oneFile(p, dst) {
				return true
			}
			todo = append(todo, p)
		}
	}
	return false
}

// linkTargets returns the path the link at path leads to, none for
// anything else. A relative target may have two readings: Windows starts at
// the folder as it is reached behind a junction, at the real folder behind
// a symbolic link.
func (j *job) linkTargets(path string) []string {
	t, err := os.Readlink(path)
	if err != nil {
		return nil
	}
	if filepath.IsAbs(t) {
		return []string{t}
	}
	if vol := filepath.VolumeName(path); vol != "" && strings.HasPrefix(t, `\`) { // \dir\name
		return []string{vol + t}
	}
	dir := filepath.Dir(path)
	out := []string{filepath.Join(dir, t)}
	if real, err := j.q.cfg.FinalPath(dir); err == nil && !samePath(real, dir) {
		out = append(out, filepath.Join(real, t))
	}
	return out
}

// sourceMark is what a move between volumes knows of a source before it
// copies it, to tell later whether it may remove it (job.settled).
type sourceMark struct {
	unchecked bool                // nothing to compare: a folder link, a further name of a file
	stamp     *platform.FileStamp // nil: not readable, entry stands in
	entry     vfs.Entry
	err       error // neither readable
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
		if now, err := j.q.cfg.Stamp(path); err != nil || !platform.SameEntry(*m.stamp, now) {
			return errSourceChanged
		}
		return nil
	}
	now, err := j.stat(path)
	if err := errors.Join(m.err, err); err != nil {
		return fmt.Errorf("%w: %v", errSourceUnchecked, err)
	}
	if e := m.entry; now.Size != e.Size || now.ModTime != e.ModTime || now.Created != e.Created || now.IsDir() != e.IsDir() {
		return errSourceChanged
	}
	return nil
}
