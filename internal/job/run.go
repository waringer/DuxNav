package job

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// bigFile is the size from which files of one job are copied one after
// another: several large streams on one disk only slow each other down.
const bigFile = 1 << 20

var (
	errIntoItself      = errors.New("cannot copy or move a folder into itself")
	errDriveRoot       = errors.New("cannot copy, move or delete a whole drive")
	errUnsupported     = errors.New("not supported on this system")
	errTypeClash       = errors.New("a file and a folder of the same name")
	errNotInBin        = errors.New("no longer in the recycle bin")
	errHardLinkDir     = errors.New("cannot create a hard link to a folder")
	errHardLinkVol     = errors.New("hard links only work within one drive")
	errJunctionFile    = errors.New("junctions only point to folders")
	errJunctionNet     = errors.New("junctions cannot point to a network folder")
	errSameFile        = errors.New("source and target are the same file")
	errSourceChanged   = errors.New("source changed during the copy; it was kept")
	errSourceUnchecked = errors.New("cannot tell whether the source changed during the copy; it was kept")
	errChangedSince    = errors.New("changed since the job")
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
// removed the staging folder: a missing source is no proof of a move.
func (j *job) removeOrigins() {
	s := j.spec
	if s.Kind != Move || len(s.Origins) != len(s.Sources) {
		return
	}
	for i, src := range s.Sources {
		if !j.wasRemoved(src) {
			continue
		}
		if err := os.RemoveAll(s.Origins[i]); err != nil {
			j.addError(Error{Path: s.Origins[i], Err: err})
		}
	}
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
			j.addError(Error{Path: path, Err: fmt.Errorf("internal error: %v", r)})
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

// transfer copies or moves the sources into Dest (or the Items to their
// targets). Moves on one volume are renames; everything else is copied
// (and for a move then removed).
func (j *job) transfer(move bool) {
	dest := j.spec.Dest
	dv := j.volume(dest)
	var renames, copies []item
	var removes []string
	// add plans src; dst is its target, "" for into dest by its name.
	add := func(src, dst string) {
		parent, name := filepath.Dir(src), filepath.Base(src)
		next := dst == "" && samePath(parent, dest) // next to itself
		target := dst
		if target == "" {
			target = filepath.Join(dest, name)
		}
		redo := Item{src, target}
		if next {
			redo = Item{} // the name of the copy is chosen when it is made
		}
		se, err := j.stat(src)
		if err != nil {
			j.fail(src, err, redo)
			return
		}
		if se.IsDir() {
			in, err := j.into(filepath.Dir(target), src)
			if err != nil {
				j.fail(src, fmt.Errorf("cannot check whether the target lies inside the folder: %w", err), redo)
				return
			}
			if in {
				j.fail(src, errIntoItself, Item{})
				return
			}
		}
		if next || samePath(src, target) {
			if move {
				return // already there
			}
			isDir := se.IsDir()
			target = j.freeName(parent, func(n int) string { return copyName(name, isDir, n) })
		}
		it := item{src: src, dst: target, root: src, e: se, top: true, sv: j.volume(src)}
		j.markPlan(it)
		if move {
			j.touch(parent)
			if it.sv.ID == dv.ID {
				renames = append(renames, it)
				return
			}
		}
		copies = append(copies, it)
	}
	if j.spec.Items == nil {
		j.touch(dest)
		for _, src := range j.spec.Sources {
			add(src, "")
		}
	} else {
		for _, it := range j.spec.Items {
			switch {
			case it.Dst != "":
				j.touch(filepath.Dir(it.Dst))
				// Moved back by Undo, its old folder may be gone.
				err := j.mkdirs(filepath.Dir(it.Dst))
				for err != nil && j.retry(filepath.Dir(it.Dst), err, it) {
					err = j.mkdirs(filepath.Dir(it.Dst))
				}
				if err == nil {
					add(it.Src, it.Dst)
				}
			case move: // copied already, only the source is left
				j.touch(filepath.Dir(it.Src))
				removes = append(removes, it.Src)
			}
		}
	}
	if len(renames) > 0 || len(removes) > 0 {
		j.setState(Running)
		j.files.Add(int64(len(renames) + len(removes)))
		for _, it := range renames {
			if j.moveRename(it.src, it.dst, it.e, true, &copies) {
				j.files.Add(-1) // copied below, counted by the scan
				continue
			}
			j.markDone(it.root)
			j.filesDone.Add(1)
		}
		for _, src := range removes {
			if j.gate() != nil {
				return
			}
			j.setCurrent(src)
			j.removeRetry(src, Item{Src: src})
			j.filesDone.Add(1)
		}
	}
	if len(copies) == 0 || j.ctx.Err() != nil {
		return
	}
	leave, ok := j.enterLane(dv)
	if !ok {
		return
	}
	defer leave()
	j.setState(Running)
	j.copyTree(copies, dv, move)
}

// keeper remembers source folders that must stay after a move because
// something in them was not moved.
type keeper struct {
	mu   sync.Mutex
	keep map[string]bool
}

func (k *keeper) add(path string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.keep == nil {
		k.keep = map[string]bool{}
	}
	for p := filepath.Dir(path); !k.keep[p]; p = filepath.Dir(p) {
		k.keep[p] = true
		if filepath.Dir(p) == p {
			break
		}
	}
}

func (k *keeper) has(path string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.keep[path]
}

// scanInto starts the scan of tops and returns the items in scan order.
// The scan runs ahead into an unbounded queue, so the totals are known as
// soon as every folder is listed, not only near the end of the work.
func (j *job) scanInto(tops []item, bytes bool, kept *keeper) <-chan item {
	q := newItemQueue()
	go j.guarded(tops[0].src, func() { j.scan(tops, q, bytes, kept) })
	out := make(chan item)
	go func() {
		defer close(out)
		for {
			it, ok := q.pop(j.ctx)
			if !ok {
				return
			}
			select {
			case out <- it:
			case <-j.ctx.Done():
				return
			}
		}
	}()
	return out
}

// scan pushes the tops and everything below them (depth first, folders
// before their contents, links not followed) to q and counts them.
func (j *job) scan(tops []item, q *itemQueue, bytes bool, kept *keeper) {
	defer q.close()
	defer j.scanning.Store(false)
	j.scanning.Store(true)
	send := func(e queued) bool {
		if !isTree(&e.e) {
			j.files.Add(1)
			if bytes {
				j.bytes.Add(e.e.Size)
			}
		}
		q.push(e)
		return j.ctx.Err() == nil
	}
	var walk func(it item) bool
	walk = func(parent item) bool {
		var children []vfs.Entry
		list := func() error {
			children = children[:0]
			return j.fsys().List(j.ctx, parent.src, func(b []vfs.Entry) { children = append(children, b...) })
		}
		redo := Item{parent.src, parent.dst} // copy: the folder again
		if parent.dst == "" {
			redo = Item{Src: parent.root} // delete: the whole source again
		}
		err := list()
		for err != nil && j.retry(parent.src, err, redo) {
			err = list() // a folder only the elevated helper may read, say
		}
		if err != nil {
			kept.add(filepath.Join(parent.src, "*"))
			j.markListed(parent, nil)
			return j.ctx.Err() == nil
		}
		j.markListed(parent, children) // before a worker can finish one
		in := &scanDir{src: parent.src, dst: parent.dst, root: parent.root, sv: parent.sv}
		for _, c := range children {
			e := queued{in, c}
			if !send(e) {
				return false
			}
			if isTree(&c) && !walk(e.item()) {
				return false
			}
		}
		return true
	}
	for _, t := range tops {
		if !send(queuedTop(t)) {
			return
		}
		if t.isTree() && !walk(t) {
			return
		}
	}
}

// copyTree copies the tops recursively. Folders are created here, in scan
// order, so they exist before their contents; files go to parallel
// workers.
func (j *job) copyTree(tops []item, dv platform.Volume, move bool) {
	var kept keeper
	items := j.scanInto(tops, true, &kept)

	work := make(chan item)
	var wg sync.WaitGroup
	for range j.q.lim.width(tops[0].sv, dv) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range work { // on after a panic: the sender must not block
				j.guarded(it.src, func() { j.copyEntry(it, dv, move, &kept) })
			}
		}()
	}
	failed := map[string]bool{} // target folders that could not be created
	var made, moved []item
	for it := range items {
		if j.gate() != nil {
			continue // drain until the scan sees the cancellation
		}
		if failed[filepath.Dir(it.dst)] {
			if it.isTree() {
				failed[it.dst] = true
				j.markMade(it)
			} else {
				j.skipped(it, move, &kept)
				j.markFinished(it)
			}
			kept.add(it.src)
			continue
		}
		if !it.isTree() {
			work <- it
			continue
		}
		j.setCurrent(it.src)
		created, err := j.mkdirFor(it)
		for err != nil && j.retry(it.dst, err, Item{it.src, it.dst}) {
			created, err = j.mkdirFor(it)
		}
		j.markMade(it) // or failed: either way nothing more to wait for
		if err != nil {
			failed[it.dst] = true
			kept.add(it.src)
			continue
		}
		if created {
			made = append(made, it)
			if move {
				j.addUndo(UndoStep{Op: UndoMove, From: it.src, To: it.dst})
			} else {
				j.addUndo(UndoStep{Op: UndoRecycle, To: it.dst})
			}
		}
		if move {
			moved = append(moved, it)
		}
		if it.top {
			j.addResult(it.dst)
		}
	}
	close(work)
	wg.Wait()
	if j.ctx.Err() != nil {
		return
	}
	for i := len(made) - 1; i >= 0; i-- { // deepest first
		if err := j.fsys().CopyMeta(made[i].src, made[i].dst); err != nil {
			j.fail(made[i].dst, err, Item{})
		}
	}
	for i := len(moved) - 1; i >= 0; i-- {
		if src := moved[i].src; !kept.has(src) {
			j.removeRetry(src, Item{Src: src})
		}
	}
}

// mkdirFor creates the target folder of it; an existing folder is merged.
func (j *job) mkdirFor(it item) (bool, error) {
	if de, ok := j.exists(it.dst); ok {
		if de.IsDir() && !de.Has(vfs.AttrLink) {
			return false, nil
		}
		return false, errTypeClash
	}
	if err := j.fsys().Mkdir(it.dst); err != nil {
		return false, err
	}
	return true, nil
}

// skipped accounts an entry that is left where it is.
func (j *job) skipped(it item, move bool, kept *keeper) {
	j.filesDone.Add(1)
	j.bytesDone.Add(it.e.Size)
	if move {
		kept.add(it.src)
	}
}

// copyEntry copies one file or folder link.
func (j *job) copyEntry(it item, dv platform.Volume, move bool, kept *keeper) {
	defer j.markFinished(it) // copied, skipped or failed
	if j.gate() != nil {
		return
	}
	tok := j.setCurrentFile(it.src, it.e.Size)
	unclaim, ok := j.claim(it.dst)
	if !ok {
		return
	}
	defer unclaim()
	dst, overwrite := it.dst, false
	rights := false // the file replaced may have rights of its own
	if de, ok := j.exists(dst); ok {
		if de.IsDir() && !de.Has(vfs.AttrLink) || it.e.IsDir() {
			j.fail(dst, errTypeClash, Item{it.src, it.dst})
			j.skipped(it, move, kept)
			return
		}
		if j.oneFile(it.src, dst) { // another name of it: replacing would lose it
			j.fail(dst, errSameFile, Item{it.src, it.dst})
			j.skipped(it, move, kept)
			return
		}
		switch j.resolve(it.src, it.e, dst, de) {
		case Skip:
			j.skipped(it, move, kept)
			return
		case KeepBoth:
			dst = j.freeName(filepath.Dir(dst), numberedFrom2(filepath.Base(dst), false))
			j.markDst(it.src, it.top, dst)
		default:
			if it.e.Has(vfs.AttrLink) && j.leadsTo(it.src, dst) {
				j.fail(dst, errSameFile, Item{it.src, it.dst})
				j.skipped(it, move, kept)
				return
			}
			overwrite = true
			rights = !it.e.Has(vfs.AttrLink) && !de.Has(vfs.AttrLink)
		}
	}
	shared := "" // the copy, for further names of a file with more
	if f, first := j.sharedFile(it); first {
		defer func() { f.finish(shared) }() // after a panic too: no one waits for ever
	} else if f != nil && j.linkShared(f, dst, overwrite, rights) {
		j.bytesDone.Add(it.e.Size)
		j.filesDone.Add(1)
		j.copied(it, dst, overwrite, move, kept, sourceMark{unchecked: true}) // checked with the first name
		return
	}
	// Replacing dst: copy to a temp file next to it, then replace dst in one
	// step, so that a failed or cancelled copy leaves dst as it was.
	replace, target := overwrite, dst
	own := false // target is a temp file of this entry, to be removed
	if replace {
		overwrite = false
		defer func() {
			if own {
				j.fsys().Remove(target)
			}
		}()
	}
	if it.e.Size >= bigFile {
		j.big.Lock() // before the slots, or two workers could wait for each other
		defer j.big.Unlock()
	}
	pre := sourceMark{unchecked: true} // the source before the copy, for a move
	var err error
	release := func() {}
	defer func() { release() }() // after a panic too; releasing twice is harmless
	for taken := 0; ; {
		release, err = j.acquire(j.ctx, it.sv, dv)
		if err != nil {
			release = func() {}
			return
		}
		var reported int64
		skip := false
		if move && !it.e.IsDir() {
			pre = j.mark(it.src)
		}
		at := it.src
		if replace { // a new temp file for each attempt
			if own {
				j.fsys().Remove(target) // the rest of the failed one
			}
			target, own, err = j.tempFor(dst, rights)
			overwrite = own
			if err != nil {
				at = dst
			}
		}
		if err != nil {
			// no temp file: ask
		} else if it.e.IsDir() {
			err = j.fsys().CopyDirLink(it.src, dst)
		} else {
			made := own
			own = replace
			fctx, done := j.fileCtx()
			err = j.fsys().CopyFile(fctx, it.src, target, overwrite, func(done, total int64) {
				j.bytesDone.Add(done - reported)
				reported = done
				j.fileProgress(tok, done)
				if j.isPaused() {
					// Paused jobs hold no slots: other jobs on these
					// volumes go on meanwhile.
					release()
					release = func() {}
					if j.gateCtx(fctx) == nil {
						if r, err := j.acquire(fctx, it.sv, dv); err == nil {
							release = r
						}
					}
				}
			})
			skip = err != nil && fctx.Err() != nil && j.ctx.Err() == nil
			done()
			if !made && errors.Is(err, fs.ErrExist) {
				own = false // someone else's file
			}
		}
		release()
		if skip { // Queue.Skip: leave the file out like a skipped conflict
			j.bytesDone.Add(-reported)
			if _, ok := j.exists(target); ok && !overwrite && !replace {
				j.fsys().Remove(target) // a partial copy the provider kept
			}
			j.skipped(it, move, kept)
			return
		}
		if err == nil {
			j.bytesDone.Add(max(it.e.Size-reported, 0))
			break
		}
		j.bytesDone.Add(-reported)
		if replace && !own && at == it.src && errors.Is(err, fs.ErrExist) && taken < maxTaken {
			taken++ // the name of the temp file was taken in between
			continue
		}
		if !j.retry(at, err, Item{it.src, it.dst}) {
			j.bytesDone.Add(it.e.Size)
			break
		}
		if _, ok := j.exists(target); ok && !replace && !overwrite && !errors.Is(err, fs.ErrExist) {
			overwrite = true // the rest of the failed attempt, not a new file
		}
	}
	for err == nil && replace {
		err = j.fsys().RenameReplace(target, dst)
		if err == nil {
			replace, own = false, false // done: nothing left to remove
		} else if j.retry(dst, err, Item{it.src, it.dst}) {
			err = nil
		}
	}
	j.filesDone.Add(1)
	if err != nil {
		kept.add(it.src)
		return
	}
	shared = dst
	j.copied(it, dst, target != dst, move, kept, pre)
}

// copied completes a copy of it to dst: the result, the source removed
// by a move, the step of Undo; overwrite: dst was there before. A move
// removes the source only after dst is on the disk and only if the source
// is still what pre was read of.
func (j *job) copied(it item, dst string, overwrite, move bool, kept *keeper, pre sourceMark) {
	if it.top {
		j.addResult(dst)
	}
	switch {
	case !move:
		if !overwrite {
			j.addUndo(UndoStep{Op: UndoRecycle, To: dst})
		} else {
			j.restamp(dst) // a step of this job for dst stays valid
		}
	case j.settled(it, dst, pre) && j.removeRetry(it.src, Item{Src: it.src}):
		j.addUndo(UndoStep{Op: UndoMove, From: it.src, To: dst})
	default:
		kept.add(it.src)
		if !overwrite { // only copied: the source is still there
			j.addUndo(UndoStep{Op: UndoRecycle, To: dst})
		} else {
			j.restamp(dst)
		}
	}
}

// stamp reads the stamp of path; nil if it cannot be read (an Undo
// then takes back unchecked; for a move see mark).
func (j *job) stamp(path string) *platform.FileStamp {
	s, err := j.q.cfg.Stamp(path)
	if err != nil {
		dlog.Printf("job %d: no stamp of %s: %v", j.id, path, err)
		return nil
	}
	return &s
}

// settled tells whether a move may remove the source of it now that it is
// copied to dst: dst is written to the disk (asking about errors), and the
// source is unchanged since pre. Otherwise the source stays, which is
// reported with the move to repeat.
func (j *job) settled(it item, dst string, pre sourceMark) bool {
	if !it.e.Has(vfs.AttrLink) {
		for {
			err := j.fsys().Flush(dst)
			if err == nil {
				break
			}
			if !j.retry(dst, err, Item{it.src, it.dst}) {
				return false
			}
		}
	}
	if err := j.unchangedSince(it.src, pre); err != nil {
		j.fail(it.src, err, Item{it.src, it.dst})
		return false
	}
	return true
}

// removeRetry removes p, asking about errors; it reports success. redo
// repeats the step later (Error.Redo).
func (j *job) removeRetry(p string, redo Item) bool {
	for {
		err := j.fsys().Remove(p)
		if err == nil {
			j.sourceRemoved(p)
			return true
		}
		if !j.retry(p, err, redo) {
			return false
		}
	}
}

// moveRename moves src to dst on the same volume. An existing folder is
// merged entry by entry; other targets follow the conflict policy; a file
// replaces the target in one step. Where the target turns out to lie on
// another volume (behind a junction), the entry is added to copies instead
// and moveRename reports true.
func (j *job) moveRename(src, dst string, se vfs.Entry, top bool, copies *[]item) bool {
	if j.gate() != nil {
		return false
	}
	j.setCurrent(src)
	cross := func() bool {
		*copies = append(*copies, item{src: src, dst: dst, root: src, e: se, top: top, sv: j.volume(src)})
		return true
	}
	err := j.fsys().Rename(src, dst)
	if err == nil {
		j.sourceRemoved(src)
		j.addUndo(UndoStep{Op: UndoMove, From: src, To: dst})
		if top {
			j.addResult(dst)
		}
		return false
	}
	if errors.Is(err, vfs.ErrCrossVolume) {
		return cross()
	}
	de, ok := j.exists(dst)
	if !ok {
		if j.retry(src, err, Item{src, dst}) {
			return j.moveRename(src, dst, se, top, copies)
		}
		return false
	}
	srcTree := se.IsDir() && !se.Has(vfs.AttrLink)
	dstTree := de.IsDir() && !de.Has(vfs.AttrLink)
	if srcTree && dstTree {
		var children []vfs.Entry
		if err := j.fsys().List(j.ctx, src, func(b []vfs.Entry) { children = append(children, b...) }); err != nil {
			j.fail(src, err, Item{src, dst})
			return false
		}
		for _, e := range children {
			j.moveRename(filepath.Join(src, e.Name), filepath.Join(dst, e.Name), e, false, copies)
		}
		if top {
			j.addResult(dst)
		}
		if j.ctx.Err() == nil {
			var left bool
			j.fsys().List(j.ctx, src, func(b []vfs.Entry) { left = left || len(b) > 0 })
			if !left {
				if err := j.fsys().Remove(src); err != nil {
					j.fail(src, err, Item{Src: src})
				} else {
					j.sourceRemoved(src)
				}
			}
		}
		return false
	}
	if srcTree || dstTree {
		j.fail(dst, errTypeClash, Item{src, dst})
		return false
	}
	if j.oneFile(src, dst) { // another name of it: replacing would lose it
		j.fail(dst, errSameFile, Item{src, dst})
		return false
	}
	rename := func(a, b string) error { return j.fsys().Rename(a, b) }
	switch j.resolve(src, se, dst, de) {
	case Skip:
		return false
	case KeepBoth:
		dst = j.freeName(filepath.Dir(dst), numberedFrom2(filepath.Base(dst), se.IsDir()))
		j.markDst(src, top, dst) // merged entries have no marks of their own
	default:
		if se.Has(vfs.AttrLink) && j.leadsTo(src, dst) {
			j.fail(dst, errSameFile, Item{src, dst})
			return false
		}
		if se.IsDir() || de.IsDir() {
			// Folder links cannot be replaced in one step.
			if !j.removeRetry(dst, Item{src, dst}) {
				return false
			}
		} else {
			rename = func(a, b string) error { return j.fsys().RenameReplace(a, b) }
		}
	}
	err = rename(src, dst)
	for err != nil && !errors.Is(err, vfs.ErrCrossVolume) && j.retry(src, err, Item{src, dst}) {
		err = rename(src, dst)
	}
	if errors.Is(err, vfs.ErrCrossVolume) {
		return cross()
	}
	if err != nil {
		return false
	}
	j.sourceRemoved(src)
	j.addUndo(UndoStep{Op: UndoMove, From: src, To: dst})
	if top {
		j.addResult(dst)
	}
	return false
}

// delete removes the sources permanently: files by parallel workers, then
// the folders, deepest first.
func (j *job) delete() {
	j.setState(Running)
	var tops []item
	for _, src := range j.spec.Sources {
		se, err := j.stat(src)
		if err != nil {
			j.fail(src, err, Item{Src: src})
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
		parts := splitName(TrimName(name))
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
	for _, src := range j.spec.Sources {
		if j.linker() == nil {
			j.fail(src, errUnsupported, Item{})
			return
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
		e, err := j.stat(src)
		if err != nil {
			j.fail(src, err, Item{Src: src})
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
		err = call()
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
