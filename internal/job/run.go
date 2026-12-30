package job

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/stage"
	"github.com/waringer/DuxNav/internal/vfs"
)

// bigFile is the size from which files of one job are copied one after
// another: several large streams on one disk only slow each other down.
const bigFile = 1 << 20

var (
	errIntoItself      = i18n.Errorf("cannot copy or move a folder into itself")
	errDriveRoot       = i18n.Errorf("cannot copy, move or delete a whole drive")
	errUnsupported     = i18n.Errorf("not supported on this system")
	errTypeClash       = i18n.Errorf("a file and a folder of the same name")
	errNotInBin        = i18n.Errorf("no longer in the recycle bin")
	errHardLinkDir     = i18n.Errorf("cannot create a hard link to a folder")
	errHardLinkVol     = i18n.Errorf("hard links only work within one drive")
	errJunctionFile    = i18n.Errorf("junctions only point to folders")
	errJunctionNet     = i18n.Errorf("junctions cannot point to a network folder")
	errSameFile        = i18n.Errorf("source and target are the same file")
	errSameFolder      = i18n.Errorf("source and target are the same folder")
	errSourceChanged   = i18n.Errorf("source changed since the copy started; it was kept")
	errSourceUnchecked = i18n.Errorf("cannot tell whether the source changed since the copy started; it was kept")
	errChangedSince    = i18n.Errorf("changed since the job")
	errOriginChanged   = i18n.Errorf("changed since the drop; it was kept")
	errOriginAdded     = i18n.Errorf("added since the drop; it was kept")
	errOriginUnchecked = i18n.Errorf("cannot tell whether it changed since the drop; it was kept")
)

// item is one entry of a scanned source tree.
type item struct {
	src, dst string
	e        vfs.Entry
	root     string // the source (top) it belongs to
	top      bool   // one of the sources itself
	sv       platform.Volume
}

func (it *item) isTree() bool { return isTree(&it.e) }

// isTree reports whether e is a folder with contents to go through: links
// are not followed.
func isTree(e *vfs.Entry) bool { return e.IsDir() && !e.Has(vfs.AttrLink) }

func (j *job) run() {
	defer j.q.wg.Done()
	j.guarded(j.where(), j.fixPlaces)
	j.guarded(j.where(), j.work)
	j.guarded(j.where(), j.removeOrigins)
	j.endElevation()
	j.mu.Lock()
	j.undo = compactUndo(j.undo)
	j.undoAt, j.touchedKeys = stepIndex{}, nil // nothing is added any more
	j.mu.Unlock()
	st := Done
	if j.ctx.Err() != nil {
		st = Cancelled
	}
	j.setState(st)
	if j.q.cfg.OnDone != nil {
		j.q.cfg.OnDone(j.info())
	}
	j.cancel()
}

// removeOrigins finishes a staged move (Spec.Origins): the original of
// each source that was moved completely (the job itself removed it from
// the staging folder, see sourceRemoved) is removed. A source left over
// (skipped, failed, cancelled) keeps its original, also when something else
// removed the staging folder: a missing source is no proof of a move. Of an
// original only what is still as it was staged goes (Spec.OriginMarks).
func (j *job) removeOrigins() {
	s := j.spec
	if s.Kind != Move || len(s.Origins) != len(s.Sources) {
		return
	}
	for i, src := range s.Sources {
		if !j.wasRemoved(src) {
			continue
		}
		var marks stage.Marks
		if i < len(s.OriginMarks) {
			marks = s.OriginMarks[i]
		}
		j.removeOrigin(s.Origins[i], marks)
	}
}

// keptError is why an entry of an original stays: it is not what was staged.
type keptError struct {
	path string
	err  error
}

func (e *keptError) Error() string   { return e.path + ": " + e.err.Error() }
func (e *keptError) ErrText() string { return e.path + ": " + i18n.ErrText(e.err) }

// checkOrigin tells whether path is still the entry its mark was read of: nil,
// a keptError, or an error that says it is gone. known: there is a mark.
// An unreadable stamp is no missing right to be asked about: the elevated
// helper does not read stamps.
func (j *job) checkOrigin(path string, mark platform.FileStamp, known bool) error {
	switch {
	case !known:
		return &keptError{path, errOriginAdded}
	case mark == platform.FileStamp{}:
		return &keptError{path, errOriginUnchecked}
	}
	now, err := j.q.cfg.Stamp(j.here(path))
	switch {
	case missing(err):
		return err
	case err != nil:
		return &keptError{path, i18n.Errorf("%w: %v", errOriginUnchecked, err)}
	case !platform.SameEntry(mark, now):
		return &keptError{path, errOriginChanged}
	}
	return nil
}

// removeOrigin removes one original as far as it matches marks. A missing
// right is asked about, since the helper may be allowed to; other errors are
// only reported, the first one of an original. A cancelled job does not ask,
// but still tells what stays: its source has moved.
func (j *job) removeOrigin(path string, marks stage.Marks) {
	j.setCurrent(path)
	if marks == nil {
		marks = stage.Marks{"": {}} // unchecked
	}
	for {
		err := j.removeTree(path, "", marks)
		if err == nil {
			return
		}
		var kept *keptError
		if errors.As(err, &kept) {
			j.addError(Error{Path: kept.path, Err: kept.err})
			return
		}
		if errors.Is(err, fs.ErrPermission) && j.ctx.Err() == nil {
			if j.retry(path, err, Item{}) {
				continue
			}
			if j.ctx.Err() == nil {
				return // reported by retry
			}
			// Cancelled in the question: retry reported nothing.
		}
		j.addError(Error{Path: path, Err: err})
		return
	}
}

// removeTree removes path and what is in it through the job's file system,
// also once the job is cancelled. rel is path relative to the original marks
// belong to: an entry that is not as marked stays (checkOrigin), and so do the
// folders above it. Links are removed, not followed, also one that takes the
// place of a folder meanwhile (removeExact). What is gone already is no error.
// It goes on after an error and returns the first one, a missing right before
// others: that one can be helped.
func (j *job) removeTree(path, rel string, marks stage.Marks) error {
	e, err := j.stat(path)
	if err != nil {
		return unlessMissing(err)
	}
	mark, known := marks[rel]
	if err := j.checkOrigin(path, mark, known); err != nil {
		return unlessMissing(err)
	}
	if isTree(&e) {
		var names []string
		err := j.fsys().List(context.WithoutCancel(j.ctx), path, func(es []vfs.Entry) {
			for i := range es {
				names = append(names, es[i].Name)
			}
		})
		if err != nil {
			return unlessMissing(err)
		}
		var first error
		for _, n := range names {
			err := j.removeTree(filepath.Join(path, n), filepath.Join(rel, n), marks)
			if err != nil && (first == nil || errors.Is(err, fs.ErrPermission) && !errors.Is(first, fs.ErrPermission)) {
				first = err
			}
		}
		if first != nil {
			return first
		}
	}
	return unlessMissing(removeExact(j.fsys(), path))
}

// unlessMissing is err, or nil if it only tells that the entry is gone.
func unlessMissing(err error) error {
	if missing(err) {
		return nil
	}
	return err
}

// sourceRemoved records that the job removed p (renamed or deleted it
// after copying) if p is one of the sources of a staged move.
func (j *job) sourceRemoved(p string) {
	if len(j.spec.Origins) == 0 {
		return
	}
	k := pathKey(p)
	for _, s := range j.spec.Sources {
		if pathKey(s) == k {
			j.mu.Lock()
			if j.removed == nil {
				j.removed = map[string]bool{}
			}
			j.removed[k] = true
			j.mu.Unlock()
			return
		}
	}
}

// wasRemoved reports whether the job removed source p (sourceRemoved).
func (j *job) wasRemoved(p string) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.removed[pathKey(p)]
}

// guarded runs f and turns a panic in it into an error of the job at path
// (with the stack in the log) and cancels the job: a bug ends this job,
// not the program with all other jobs. Goroutines of a job run their work
// through it too.
func (j *job) guarded(path string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			dlog.Errorf("job %d: panic at %s: %v\n%s", j.id, path, r, debug.Stack())
			j.addError(Error{Path: path, Err: i18n.Errorf("internal error: %v", r)})
			j.cancel()
		}
	}()
	f()
}

// where is the path a job is about, for errors of the job as a whole.
func (j *job) where() string {
	if len(j.spec.Sources) > 0 {
		return j.spec.Sources[0]
	}
	return j.spec.Dest
}

func (j *job) work() {
	switch j.spec.Kind {
	case Copy:
		j.transfer(false)
	case Move:
		j.transfer(true)
	case Delete:
		j.delete()
		if j.spec.Bin {
			j.dropBinRecords()
		}
	case Recycle:
		j.recycle()
	case Mkdir:
		j.mkdir()
	case Rename:
		j.rename()
	case Create:
		j.create()
	case Link:
		j.link()
	case Undo:
		j.takeBack()
	case BulkRename:
		j.setState(Running)
		j.bulkRename(j.bulkPairs())
	case Restore:
		j.restoreBin()
	case Grant:
		j.grant()
	}
}

func (j *job) volume(path string) platform.Volume {
	v, err := j.q.cfg.Volume(path)
	if err != nil {
		return platform.Volume{ID: strings.ToLower(filepath.VolumeName(path))}
	}
	return v
}

func (j *job) exists(path string) (vfs.Entry, bool) {
	e, err := j.fsys().Stat(filepath.Dir(path), filepath.Base(path))
	return e, err == nil
}

func (j *job) stat(path string) (vfs.Entry, error) {
	if filepath.Dir(path) == path {
		return vfs.Entry{}, errDriveRoot
	}
	return j.fsys().Stat(filepath.Dir(path), filepath.Base(path))
}

// statSource returns the entry of the source src; if it cannot be read, the
// error is reported and ok is false. A missing right is asked about: in a
// folder this process may not read, the elevated helper still finds it.
func (j *job) statSource(src string, redo Item) (e vfs.Entry, ok bool) {
	for {
		e, err := j.stat(src)
		switch {
		case err == nil:
			return e, true
		case !errors.Is(err, fs.ErrPermission):
			j.fail(src, err, redo)
			return e, false
		case !j.retry(src, err, redo):
			return e, false
		}
	}
}

// freeName returns the first path in dir from name(1), name(2), ... that
// does not exist.
func (j *job) freeName(dir string, name func(n int) string) string {
	for n := 1; ; n++ {
		p := filepath.Join(dir, name(n))
		if _, ok := j.exists(p); !ok || n > 9999 {
			return p
		}
	}
}

// numberedFrom2 keeps name first, then "a (2).txt", "a (3).txt", ...
func numberedFrom2(name string, dir bool) func(int) string {
	base, ext := splitExt(name, dir)
	return func(n int) string {
		if n == 1 {
			return name
		}
		return numbered(base, ext, n)
	}
}

// delete removes the sources permanently.
func (j *job) delete() {
	j.setState(Running)
	j.deleteList(j.spec.Sources)
}

// deleteList removes srcs permanently: files by parallel workers, then the
// folders, deepest first.
func (j *job) deleteList(srcs []string) {
	var tops []item
	for _, src := range srcs {
		se, ok := j.statSource(src, Item{Src: src})
		if !ok {
			continue
		}
		j.touch(filepath.Dir(src))
		tops = append(tops, item{src: src, root: src, e: se, top: true, sv: j.volume(src)})
	}
	if len(tops) == 0 {
		return
	}
	var kept keeper
	items := j.scanInto(tops, false, &kept)
	work := make(chan item)
	var wg sync.WaitGroup
	for range j.q.lim.width(tops[0].sv) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range work { // on after a panic: the sender must not block
				j.guarded(it.src, func() { j.deleteEntry(it, &kept) })
			}
		}()
	}
	var dirs []item
	for it := range items {
		if it.isTree() {
			dirs = append(dirs, it)
		} else {
			work <- it
		}
	}
	close(work)
	wg.Wait()
	if j.ctx.Err() != nil {
		return
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		if !kept.has(dirs[i].src) {
			j.removeRetry(dirs[i].src, Item{Src: dirs[i].root})
		}
	}
}

// deleteEntry removes one file or link of a delete job.
func (j *job) deleteEntry(it item, kept *keeper) {
	if j.gate() != nil {
		return
	}
	j.setCurrent(it.src)
	release, err := j.acquire(j.ctx, it.sv)
	if err != nil {
		return
	}
	defer release() // also after a panic; releasing twice is harmless
	err = j.fsys().Remove(it.src)
	release() // not held while asking
	for err != nil && j.retry(it.src, err, Item{Src: it.root}) {
		err = j.fsys().Remove(it.src)
	}
	if err != nil {
		kept.add(it.src)
	}
	j.filesDone.Add(1)
}

// splitName splits a nested name like `a\b` into its parts.
func splitName(name string) []string {
	return strings.FieldsFunc(name, func(r rune) bool { return r == '/' || r == filepath.Separator })
}

func (j *job) mkdir() {
	j.setState(Running)
	dest := j.spec.Dest
	j.touch(dest)
	var results []string
	result := func(p string) {
		if !slices.ContainsFunc(results, func(r string) bool { return samePath(r, p) }) {
			results = append(results, p)
			j.addResult(p)
		}
	}
	for _, name := range j.spec.Names {
		parts := splitName(name)
		if len(parts) == 0 {
			continue
		}
		p := dest
		for i, part := range parts {
			if err := ValidName(part); err != nil {
				j.fail(name, err, Item{})
				break
			}
			parent := p
			p = filepath.Join(p, part)
			// A folder that exists already is what was asked for: no error,
			// no undo step (Strg+Z must not remove it). A file is in the way.
			if e, ok := j.exists(p); ok {
				if i == len(parts)-1 && j.spec.Policy == KeepBoth {
					p = j.freeName(parent, numberedFrom2(part, true)) // "New folder (2)"
				} else {
					if !e.IsDir() {
						j.fail(p, fs.ErrExist, Item{})
						break
					}
					if i == 0 {
						result(p)
					}
					continue
				}
			}
			err := j.fsys().Mkdir(p)
			for err != nil && !errors.Is(err, fs.ErrExist) && j.retry(p, err, Item{}) {
				err = j.fsys().Mkdir(p)
			}
			if err != nil {
				if !errors.Is(err, fs.ErrExist) {
					break // skipped in the question
				}
				if e, ok := j.exists(p); !ok || !e.IsDir() {
					j.fail(p, err, Item{})
					break
				}
				// Created by someone else in between: there as asked.
				if i == 0 {
					result(p)
				}
				continue
			}
			j.addUndo(UndoStep{Op: UndoRmdir, To: p})
			if i == 0 {
				result(p)
			}
		}
	}
}

func (j *job) rename() {
	j.setState(Running)
	if len(j.spec.Sources) != 1 || len(j.spec.Names) != 1 {
		return
	}
	src, name := j.spec.Sources[0], j.spec.Names[0]
	if err := ValidName(name); err != nil {
		j.fail(name, err, Item{})
		return
	}
	dst := filepath.Join(filepath.Dir(src), name)
	j.touch(filepath.Dir(src))
	if dst == src {
		return
	}
	err := j.fsys().Rename(src, dst)
	for err != nil && j.retry(src, err, Item{}) {
		err = j.fsys().Rename(src, dst)
	}
	if err != nil {
		return // reported by retry
	}
	j.addUndo(UndoStep{Op: UndoMove, From: src, To: dst})
	j.folderMoved(src, dst) // or a file: nobody asks for it
	j.addResult(dst)
}

func (j *job) create() {
	j.setState(Running)
	if len(j.spec.Names) != 1 {
		return
	}
	name := j.spec.Names[0]
	if err := ValidName(name); err != nil {
		j.fail(name, err, Item{})
		return
	}
	j.touch(j.spec.Dest)
	var err error
	for range 3 { // the free name may be taken in between
		p := j.freeName(j.spec.Dest, numberedFrom2(name, false))
		err = j.fsys().Create(p, j.spec.Data)
		for err != nil && !errors.Is(err, fs.ErrExist) && j.retry(p, err, Item{}) {
			err = j.fsys().Create(p, j.spec.Data)
		}
		if err == nil {
			j.addUndo(UndoStep{Op: UndoRecycle, To: p})
			j.addResult(p)
			return
		}
		if !errors.Is(err, fs.ErrExist) {
			return // reported by retry
		}
	}
	j.fail(filepath.Join(j.spec.Dest, name), err, Item{})
}

// linkName is the name a shortcut to src starts with: its last element, or
// for a root the drive letter ("C") or the last part of the server or
// share (\\srv → "srv", \\srv\share → "share").
func linkName(src string) string {
	if filepath.Dir(src) != src {
		return filepath.Base(src)
	}
	v := strings.TrimRight(filepath.VolumeName(src), `\/`)
	if parts := strings.FieldsFunc(v, func(r rune) bool { return r == '\\' || r == '/' }); len(parts) > 0 && strings.HasPrefix(v, `\\`) {
		return parts[len(parts)-1]
	}
	return strings.TrimRight(v, ":")
}

func (j *job) link() {
	j.setState(Running)
	j.touch(j.spec.Dest)
	if j.spec.LinkType != LinkShortcut {
		j.fsLinks()
		return
	}
	// The shell cannot address an inexact folder or target: trying again
	// would not help.
	if err := winpath.Check("link", j.spec.Dest); err != nil {
		j.fail(j.spec.Dest, err, Item{})
		return
	}
	for _, src := range j.spec.Sources {
		if j.linker() == nil {
			j.fail(src, errUnsupported, Item{})
			return
		}
		if err := winpath.Check("link", src); err != nil {
			j.fail(src, err, Item{})
			continue
		}
		lnk := j.freeName(j.spec.Dest, numberedFrom2(linkName(src)+" - Shortcut.lnk", false))
		if j.ctx.Err() != nil {
			return
		}
		call := func() error {
			j.alive()
			defer j.sysSince.Store(0)
			return j.linker()(j.ctx, lnk, src) // elevated after "Retry as admin"
		}
		err := call()
		for err != nil && j.retry(src, err, Item{Src: src}) {
			err = call()
		}
		if err == nil {
			j.addUndo(UndoStep{Op: UndoRecycle, To: lnk})
			j.addResult(lnk)
		}
	}
}

// fsLinks creates a hard link, symbolic link or junction (LinkType) to each
// source in Dest under the source's name, numbered if taken ("a (2).txt").
// Sources the type does not fit fail (linkCheck); other errors can be
// retried (elevated, too).
func (j *job) fsLinks() {
	dest := j.volume(j.spec.Dest).ID
	for _, src := range j.spec.Sources {
		if j.ctx.Err() != nil {
			return
		}
		e, ok := j.statSource(src, Item{Src: src})
		if !ok {
			continue
		}
		if err := j.linkCheck(src, e.IsDir(), dest); err != nil {
			j.fail(src, err, Item{})
			continue
		}
		dst := j.freeName(j.spec.Dest, numberedFrom2(filepath.Base(src), false))
		call := func() error {
			j.alive()
			defer j.sysSince.Store(0)
			return j.makeLink(src, dst, e.IsDir()) // elevated after "Retry as admin"
		}
		err := call()
		for err != nil && j.retry(src, err, Item{Src: src}) {
			err = call()
		}
		if err == nil {
			j.addUndo(UndoStep{Op: UndoRecycle, To: dst})
			j.addResult(dst)
		}
	}
}

// claim waits until no other worker of the job writes dst, then claims it
// for the caller; unclaim releases it. Sources of several folders can share
// a target (search hits): the later ones then see the first as an existing
// target and ask, instead of failing in the middle of the copy. ok is false
// when the job is cancelled meanwhile.
func (j *job) claim(dst string) (unclaim func(), ok bool) {
	k := pathKey(dst)
	for {
		j.claimMu.Lock()
		busy, taken := j.claimed[k]
		if !taken {
			if j.claimed == nil {
				j.claimed = map[string]chan struct{}{}
			}
			done := make(chan struct{})
			j.claimed[k] = done
			j.claimMu.Unlock()
			return func() {
				j.claimMu.Lock()
				delete(j.claimed, k)
				j.claimMu.Unlock()
				close(done)
			}, true
		}
		j.claimMu.Unlock()
		select {
		case <-busy:
		case <-j.ctx.Done():
			return nil, false
		}
	}
}

// linkCheck tells why src cannot get a link of the job's LinkType in Dest
// (on volume dest), nil if it can.
func (j *job) linkCheck(src string, dir bool, dest string) error {
	switch j.spec.LinkType {
	case LinkHard:
		if dir {
			return errHardLinkDir
		}
		if j.volume(src).ID != dest {
			return errHardLinkVol
		}
	case LinkJunction:
		if !dir {
			return errJunctionFile
		}
		if platform.IsNetworkPath(src) || j.volume(src).Kind == platform.VolumeNetwork {
			return errJunctionNet
		}
	}
	return nil
}

// makeLink creates the link dst to src of the job's LinkType; dir: src is
// a folder.
func (j *job) makeLink(src, dst string, dir bool) error {
	switch j.spec.LinkType {
	case LinkSymbolic:
		return j.fsys().Symlink(linkTarget(src, filepath.Dir(dst), j.spec.Relative), dst, dir)
	case LinkJunction:
		return j.fsys().Junction(src, dst)
	}
	return j.fsys().HardLink(src, dst)
}

// linkTarget is what a symbolic link in folder dir points to for src: its
// full path, or with relative the path from dir where there is one.
func linkTarget(src, dir string, relative bool) string {
	if !relative {
		return src
	}
	if r, err := filepath.Rel(dir, src); err == nil { // fails across drives
		return r
	}
	return src
}
