package job

import (
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"

	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
)

// Role is what a path is to the copies and moves that are not done yet
// (Queue.MarkOf); the UI shows such paths as busy (M7e6).
type Role uint8

const (
	CopySource Role = 1 << iota // copied from, still to do or running
	MoveSource                  // moved from, still to do or running
	Target                      // copied or moved to, still to do or running
)

// topMark is a top-level entry of a copy or move that is not done. dst is
// the name the job really creates ("- Copy", "Keep both"); until a
// conflict is decided it is the planned one.
type topMark struct {
	src, dst string
	in       string    // pathKey of the folder of dst
	e        vfs.Entry // the source as planned (Pending)
	tree     bool
	made     bool      // its target folder exists (or could not be made)
	dir      *dirMarks // its contents, once the scan listed them
}

// dirMarks are the entries of a listed source folder that are not done,
// by pathKey of their name. A folder is done once its target folder is
// made, it is listed and nothing in it is pending; it then leaves its
// parent.
type dirMarks struct {
	src     string
	parent  *dirMarks // nil for a top
	name    string    // its key in parent.pending
	top     *topMark  // the owner if parent is nil
	pending map[string]*pendMark
	alias   map[string]string // target name after Keep both → source name (keys)
}

// pendMark is a pending entry of a folder.
type pendMark struct {
	e    vfs.Entry // as listed (Pending: the key is folded)
	dst  string    // its target name if Keep both changed it, else ""
	sub  *dirMarks // its contents, once listed (folders)
	made bool      // its target folder exists (or could not be made)
}

// marks are the entries of a job that are not done; guarded by job.mu.
type marks struct {
	tops    map[string]*topMark // by pathKey of the source
	dstTops map[string]*topMark // by pathKey of the target
	dirs    map[string]*dirMarks
}

// marksSeq counts the changes of the marks of all jobs (Queue.MarksSeq).
var marksSeq atomic.Uint64

// marksChanged counts a change of the marks and tells the UI at once, not
// only with the next tick (a finished file is drawn normal again).
func (j *job) marksChanged() {
	marksSeq.Add(1)
	j.q.changed() // does not block
}

// markPlan adds the planned top it.
func (j *job) markPlan(it item) {
	j.mu.Lock()
	defer j.mu.Unlock()
	m := &j.marks
	if m.tops == nil {
		m.tops, m.dstTops, m.dirs = map[string]*topMark{}, map[string]*topMark{}, map[string]*dirMarks{}
	}
	if old := m.tops[pathKey(it.src)]; old != nil {
		m.removeTop(old)
	}
	t := &topMark{src: it.src, dst: it.dst, in: pathKey(filepath.Dir(it.dst)), e: it.e, tree: it.isTree()}
	m.tops[pathKey(t.src)] = t
	m.dstTops[pathKey(t.dst)] = t
	j.marksChanged()
}

// entry returns the pending entry of src and its folder, nil if src is no
// pending entry of a listed folder.
func (m *marks) entry(src string) (*dirMarks, *pendMark) {
	d := m.dirs[pathKey(filepath.Dir(src))]
	if d == nil {
		return nil, nil
	}
	e := d.pending[pathKey(filepath.Base(src))]
	if e == nil {
		return nil, nil
	}
	return d, e
}

// markDst records the target that src really gets (Keep both).
func (j *job) markDst(src string, top bool, dst string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	m := &j.marks
	if top {
		t := m.tops[pathKey(src)]
		if t == nil || t.dst == dst {
			return
		}
		if m.dstTops[pathKey(t.dst)] == t {
			delete(m.dstTops, pathKey(t.dst))
		}
		t.dst, t.in = dst, pathKey(filepath.Dir(dst))
		m.dstTops[pathKey(dst)] = t
		j.marksChanged()
		return
	}
	d, e := m.entry(src)
	if e == nil {
		return
	}
	if e.dst != "" {
		delete(d.alias, pathKey(e.dst))
	}
	e.dst = filepath.Base(dst)
	if d.alias == nil {
		d.alias = map[string]string{}
	}
	d.alias[pathKey(e.dst)] = pathKey(filepath.Base(src))
	j.marksChanged()
}

// markListed records the entries the scan found in folder parent (none if
// it could not be read).
func (j *job) markListed(parent item, children []vfs.Entry) {
	if j.spec.Kind != Copy && j.spec.Kind != Move {
		return
	}
	// Before the lock: the UI waits for it, and a folder may be large.
	d := &dirMarks{src: parent.src, pending: make(map[string]*pendMark, len(children))}
	for _, c := range children {
		d.pending[pathKey(c.Name)] = &pendMark{e: c}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	m := &j.marks
	if parent.top {
		t := m.tops[pathKey(parent.src)]
		if t == nil {
			return // not a copy or move
		}
		t.dir, d.top = d, t
	} else {
		pd, e := m.entry(parent.src)
		if e == nil {
			return
		}
		e.sub, d.parent, d.name = d, pd, pathKey(filepath.Base(parent.src))
	}
	m.dirs[pathKey(parent.src)] = d
	m.check(d)
	j.marksChanged()
}

// markMade records that the target folder of it exists or could not be
// made.
func (j *job) markMade(it item) {
	j.mu.Lock()
	defer j.mu.Unlock()
	m := &j.marks
	var d *dirMarks
	if it.top {
		t := m.tops[pathKey(it.src)]
		if t == nil {
			return
		}
		t.made, d = true, t.dir
	} else {
		_, e := m.entry(it.src)
		if e == nil {
			return
		}
		e.made, d = true, e.sub
	}
	if d != nil && m.check(d) {
		j.marksChanged()
	}
}

// markFinished records file (or folder link) it as finished: copied,
// skipped or failed.
func (j *job) markFinished(it item) {
	j.mu.Lock()
	defer j.mu.Unlock()
	m := &j.marks
	if it.top {
		if t := m.tops[pathKey(it.src)]; t != nil {
			m.removeTop(t)
			j.marksChanged()
		}
		return
	}
	d, e := m.entry(it.src)
	if e == nil {
		return
	}
	d.remove(pathKey(filepath.Base(it.src)), e)
	m.check(d)
	j.marksChanged()
}

// markDone removes top root, done in one step (a rename).
func (j *job) markDone(root string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if t := j.marks.tops[pathKey(root)]; t != nil {
		j.marks.removeTop(t)
		j.marksChanged()
	}
}

func (d *dirMarks) remove(k string, e *pendMark) {
	delete(d.pending, k)
	if e.dst != "" {
		delete(d.alias, pathKey(e.dst))
	}
}

// check removes d and the folders above it as far as they are done; it
// reports whether d was.
func (m *marks) check(d *dirMarks) bool {
	done := false
	for len(d.pending) == 0 {
		if d.parent == nil {
			if !d.top.made {
				return done
			}
			delete(m.dirs, pathKey(d.src))
			m.removeTop(d.top)
			return true
		}
		e := d.parent.pending[d.name]
		if e == nil || !e.made {
			return done
		}
		delete(m.dirs, pathKey(d.src))
		d.parent.remove(d.name, e)
		d, done = d.parent, true
	}
	return done
}

func (m *marks) removeTop(t *topMark) {
	if m.tops[pathKey(t.src)] == t {
		delete(m.tops, pathKey(t.src))
	}
	if m.dstTops[pathKey(t.dst)] == t {
		delete(m.dstTops, pathKey(t.dst))
	}
}

// MarksSeq changes whenever the result of MarkOf may have changed.
func (q *Queue) MarksSeq() uint64 { return marksSeq.Load() }

// live returns the copies and moves that are neither finished nor
// cancelled.
func (q *Queue) live(fn func(j *job)) {
	q.mu.Lock()
	jobs := append([]*job(nil), q.jobs...)
	q.mu.Unlock()
	for _, j := range jobs {
		if j.spec.Kind != Copy && j.spec.Kind != Move || j.ctx.Err() != nil {
			continue
		}
		j.mu.Lock()
		if !j.st.Finished() && len(j.marks.tops) > 0 {
			fn(j)
		}
		j.mu.Unlock()
	}
}

// HasMarks reports whether any path has a Role.
func (q *Queue) HasMarks() bool {
	has := false
	q.live(func(*job) { has = true })
	return has
}

// MarkOf returns what path is to the copies and moves that are not done:
// an entry still to do or running. It touches no file system.
func (q *Queue) MarkOf(path string) Role {
	var r Role
	q.live(func(j *job) {
		m := &j.marks
		if j.spec.Staged == "" && m.find(path, m.tops, true) {
			if j.spec.Kind == Copy {
				r |= CopySource
			} else {
				r |= MoveSource
			}
		}
		if m.find(path, m.dstTops, false) {
			r |= Target
		}
	})
	return r
}

// MarksOf returns MarkOf for each of the entries names of folder dir; nil
// if none of them has a Role. For many names it is much faster: it finds
// the folder once per job.
func (q *Queue) MarksOf(dir string, names []string) []Role {
	// The keys of the paths, one after the other in buf: with a single
	// allocation, and before the locks, which the jobs wait for.
	dir = filepath.Clean(dir)
	prefix := pathKey(dir)
	if !os.IsPathSeparator(prefix[len(prefix)-1]) { // C:\
		prefix += string(filepath.Separator)
	}
	size := 0
	for _, n := range names {
		size += len(prefix) + len(n)
	}
	buf, ends := make([]byte, 0, size), make([]int, len(names))
	for i, n := range names {
		buf = winpath.AppendKey(append(buf, prefix...), n)
		ends[i] = len(buf)
	}
	var out []Role
	mark := func(m *marks, tops map[string]*topMark, source bool, r Role) {
		d, all := m.folder(dir, tops, source)
		start := 0
		for i, end := range ends {
			path := buf[start:end]
			start = end
			if tops[string(path)] == nil && !all && (d == nil || d.childKey(path[len(prefix):], !source) == nil) {
				continue
			}
			if out == nil {
				out = make([]Role, len(names))
			}
			out[i] |= r
		}
	}
	q.live(func(j *job) {
		m := &j.marks
		if j.spec.Staged == "" {
			r := MoveSource
			if j.spec.Kind == Copy {
				r = CopySource
			}
			mark(m, m.tops, true, r)
		}
		mark(m, m.dstTops, false, Target)
	})
	return out
}

// folder finds folder dir at or below one of tops (by source or by target)
// for the entries in it that are no tops themselves: d are its pending
// entries, nil if it has none; all reports that every entry is pending (a
// source folder not listed yet, see holds).
func (m *marks) folder(dir string, tops map[string]*topMark, source bool) (d *dirMarks, all bool) {
	var names []string // from dir up to the top, deepest first
	for p := dir; ; {
		if t := tops[pathKey(p)]; t != nil {
			if !t.tree {
				return nil, false
			}
			d = t.dir
			for i := len(names) - 1; i >= 0 && d != nil; i-- {
				e := d.child(names[i], !source)
				if e == nil {
					return nil, false // done
				}
				d = e.sub
			}
			return d, d == nil && source
		}
		up := filepath.Dir(p)
		if up == p {
			return nil, false
		}
		names = append(names, filepath.Base(p))
		p = up
	}
}

// find reports whether path is a pending entry below one of tops (by
// source or by target): it goes up to the top and then down its folders.
func (m *marks) find(path string, tops map[string]*topMark, source bool) bool {
	var names []string // from path up to the top, deepest first
	for p := filepath.Clean(path); ; {
		if t := tops[pathKey(p)]; t != nil {
			return t.holds(names, source)
		}
		up := filepath.Dir(p)
		if up == p {
			return false
		}
		names = append(names, filepath.Base(p))
		p = up
	}
}

// holds reports whether the entry reached by names (deepest first) below
// t is pending. A source folder not listed yet is pending as a whole; in
// a target folder not listed yet nothing is known (it may hold other
// files).
func (t *topMark) holds(names []string, source bool) bool {
	if len(names) == 0 {
		return true
	}
	if !t.tree {
		return false
	}
	d := t.dir
	for i := len(names) - 1; i >= 0; i-- {
		if d == nil {
			return source
		}
		e := d.child(names[i], !source)
		if e == nil {
			return false // done
		}
		d = e.sub
	}
	return true
}

// child returns the pending entry name of d, nil if there is none: by its
// source name, or with target by the name it gets in the target (Keep
// both).
func (d *dirMarks) child(name string, target bool) *pendMark {
	return d.childKey([]byte(pathKey(name)), target)
}

// childKey is child for the pathKey k of a name.
func (d *dirMarks) childKey(k []byte, target bool) *pendMark {
	if target {
		if src, ok := d.alias[string(k)]; ok {
			return d.pending[src]
		}
	}
	e := d.pending[string(k)]
	if target && e != nil && e.dst != "" {
		return nil // its target has another name
	}
	return e
}

// Pending returns the entries the copies and moves that are not done have
// still to create or write directly in folder dir, with the names they get
// there and the attributes and sizes of their sources. Entries of target
// folders the scan did not list yet are not known. It touches no file
// system, but with many entries it takes a while: not on the UI goroutine.
func (q *Queue) Pending(dir string) []vfs.Entry {
	var out []vfs.Entry
	key := pathKey(dir)
	q.live(func(j *job) {
		m := &j.marks
		for _, t := range m.dstTops {
			if t.in == key {
				if len(out) == cap(out) { // most likely all of them
					out = slices.Grow(out, len(m.dstTops))
				}
				e := t.e
				e.Name = filepath.Base(t.dst)
				out = append(out, e)
			}
		}
		d := m.targetDir(dir)
		if d == nil {
			return
		}
		out = slices.Grow(out, len(d.pending))
		for _, p := range d.pending {
			e := p.e
			if p.dst != "" {
				e.Name = p.dst
			}
			out = append(out, e)
		}
	})
	return out
}

// targetDir returns the listed folder whose target is dir, nil if there is
// none.
func (m *marks) targetDir(dir string) *dirMarks {
	var names []string // from dir up to the top, deepest first
	for p := filepath.Clean(dir); ; {
		if t := m.dstTops[pathKey(p)]; t != nil {
			if !t.tree {
				return nil
			}
			d := t.dir
			for i := len(names) - 1; i >= 0 && d != nil; i-- {
				e := d.child(names[i], true)
				if e == nil {
					return nil
				}
				d = e.sub
			}
			return d
		}
		up := filepath.Dir(p)
		if up == p {
			return nil
		}
		names = append(names, filepath.Base(p))
		p = up
	}
}
