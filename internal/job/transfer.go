package job

import (
	"errors"
	"io/fs"
	"path/filepath"
	"sync"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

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
		se, ok := j.statSource(src, redo)
		if !ok {
			return
		}
		if se.IsDir() {
			in, err := j.into(target, src)
			for err != nil {
				err = i18n.Errorf("cannot check whether the target lies inside the folder: %w", err)
				if !errors.Is(err, fs.ErrPermission) {
					j.fail(src, err, redo)
					return
				}
				if !j.retry(src, err, redo) {
					return
				}
				in, err = j.into(target, src)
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
		} else if se.IsDir() && j.isSame(src, target) {
			// There already, by another path (a share, a junction): merged with
			// itself, a move would remove its empty folders.
			j.fail(target, errSameFolder, Item{})
			return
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
			switch l, ok := j.spec.left[pathKey(src)]; {
			case !ok: // a folder: goes only if it is empty
				j.removeRetry(src, Item{Src: src})
			case l.folder:
				j.removeMoved(src, l.dst)
			default:
				j.removeSource(src, l.dst, l.mark, true)
			}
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
			j.removeMoved(src, moved[i].dst)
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

// place decides about the target dst of it, which may exist: the path to
// copy to, whether that replaces a file there, and whether that file may
// have rights of its own (rights). ok is false if the entry is not copied;
// it is accounted then.
func (j *job) place(it item, dst string, move bool, kept *keeper) (to string, replace, rights, ok bool) {
	redo := Item{it.src, it.dst}
	leave := func() (string, bool, bool, bool) {
		j.skipped(it, move, kept)
		return dst, false, false, false
	}
	de, exists, ok := j.target(dst, redo)
	switch {
	case !ok:
		return leave()
	case !exists:
		return dst, false, false, true
	case de.IsDir() && !de.Has(vfs.AttrLink) || it.e.IsDir():
		j.fail(dst, errTypeClash, redo)
		return leave()
	case j.isSame(it.src, dst): // another name of it: replacing would lose it
		j.fail(dst, errSameFile, redo)
		return leave()
	}
	switch j.resolve(it.src, it.e, dst, de) {
	case Skip:
		return leave()
	case KeepBoth:
		dst = j.freeName(filepath.Dir(dst), numberedFrom2(filepath.Base(dst), false))
		j.markDst(it.src, it.top, dst)
		return dst, false, false, true
	}
	if !j.mayReplace(it.src, dst, it.e.Has(vfs.AttrLink)) {
		return leave()
	}
	return dst, true, !it.e.Has(vfs.AttrLink) && !de.Has(vfs.AttrLink), true
}

// copyEntry copies one file or folder link.
func (j *job) copyEntry(it item, dv platform.Volume, move bool, kept *keeper) {
	defer j.markFinished(it) // copied, skipped or failed
	if j.gate() != nil {
		return
	}
	j.setCurrentFile(it.src, it.e.Size)
	unclaim, ok := j.claim(it.dst)
	if !ok {
		return
	}
	defer unclaim()
	// Replacing dst: copy to a temp file next to it, then replace dst in one
	// step, so that a failed or cancelled copy leaves dst as it was.
	dst, replace, rights, ok := j.place(it, it.dst, move, kept)
	if !ok {
		return
	}
	shared := ""                       // the copy, for further names of a file with more
	pre := sourceMark{unchecked: true} // the source before the copy, for a move
	if f, first := j.sharedFile(it); first {
		defer func() { f.finish(shared, pre) }() // after a panic too: no one waits for ever
	} else if f != nil && j.linkShared(f, it.src, dst, replace, rights) {
		j.bytesDone.Add(it.e.Size)
		j.filesDone.Add(1)
		j.copied(it, dst, replace, move, kept, f.mark) // still what the first name was copied from
		return
	}
	target, overwrite := dst, false
	own := false // target is a temp file of this entry, to be removed
	defer func() {
		if own {
			j.fsys().Remove(target)
		}
	}()
	if it.e.Size >= bigFile {
		j.big.Lock() // before the slots, or two workers could wait for each other
		defer j.big.Unlock()
	}
	var err error
	release := func() {}
	defer func() { release() }() // after a panic too; releasing twice is harmless
	var file *activeFile
	for taken := 0; ; {
		release, err = j.acquire(j.ctx, it.sv, dv)
		if err != nil {
			release = func() {}
			return
		}
		if file == nil { // only now it is its turn
			file = j.beginFile(it.src, it.e.Size)
			defer j.endFile(file) // once: before j.big is unlocked for the next one
		}
		file.done.Store(0)
		var reported int64
		skip := false
		started := false // CopyFile created target: it reports progress only then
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
				started = true
				j.bytesDone.Add(done - reported)
				reported = done
				file.done.Store(done)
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
		if err != nil && !replace && started && !errors.Is(err, fs.ErrExist) {
			// The rest the provider kept goes now: later no one could tell it
			// from the file of someone else. If it stays, the retry asks.
			j.fsys().Remove(target)
		}
		if skip { // Queue.Skip: leave the file out like a skipped conflict
			j.bytesDone.Add(-reported)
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
		if !replace { // something may be there by now: decided like the first time
			if dst, replace, rights, ok = j.place(it, dst, move, kept); !ok {
				return
			}
			target = dst
		}
	}
	// The user's leave to overwrite is for the path, whatever is there by now:
	// asking again after each change, a file that is written to all the time
	// (a log) could never be replaced.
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
	case j.settled(it, dst, pre) && j.removeSource(it.src, dst, pre, false):
		j.addUndo(UndoStep{Op: UndoMove, From: it.src, To: dst})
		if it.e.IsDir() { // a link
			j.folderMoved(it.src, dst)
		}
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
	s, err := j.q.cfg.Stamp(j.here(path))
	if err != nil {
		dlog.Printf("job %d: no stamp of %s: %v", j.id, path, err)
		return nil
	}
	return &s
}

// settled tells whether a move may remove the source of it now that it is
// copied to dst: dst is written to the disk (asking about errors), and the
// source is unchanged since pre. Otherwise the source stays, which is
// reported with the move to repeat: to dst, not to it.dst, where with Keep
// both the file of someone else is.
func (j *job) settled(it item, dst string, pre sourceMark) bool {
	if !it.e.Has(vfs.AttrLink) {
		for {
			err := j.fsys().Flush(dst)
			if err == nil {
				break
			}
			if !j.retry(dst, err, Item{it.src, dst}) {
				return false
			}
		}
	}
	if err := j.unchangedSince(it.src, pre); err != nil {
		j.fail(it.src, err, Item{it.src, dst})
		return false
	}
	return true
}

// removeSource removes src, which a move copied to dst, asking about errors;
// it reports success. m is what was copied: before each further try, with
// check before the first too, src must still be that, or an edit made while
// the question was open would be lost. Changed, it stays, which is reported
// with the move to repeat.
func (j *job) removeSource(src, dst string, m sourceMark, check bool) bool {
	for ; ; check = true {
		if check {
			if err := j.unchangedSince(src, m); err != nil {
				if _, serr := j.stat(src); !missing(serr) { // gone: Remove says so
					j.fail(src, err, Item{src, dst})
					return false
				}
			}
		}
		err := j.fsys().Remove(src)
		if err == nil {
			j.sourceRemoved(src)
			return true
		}
		if m.unchecked { // nothing to compare so far: from now on there is
			m = j.mark(src)
		}
		j.noteLeft(src, leftSource{dst: dst, mark: m})
		if !j.retry(src, err, Item{Src: src}) {
			return false
		}
	}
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

// removeMoved removes the folder src, whose contents a move brought to dst,
// asking about errors; one that stays is noted for Queue.RetryFailed.
func (j *job) removeMoved(src, dst string) {
	if j.removeRetry(src, Item{Src: src}) {
		j.folderMoved(src, dst)
	} else {
		j.noteLeft(src, leftSource{dst: dst, folder: true})
	}
}

// folderMoved records for Info.Moved that the folder src is now at dst.
func (j *job) folderMoved(src, dst string) {
	j.mu.Lock()
	j.moved = append(j.moved, Item{src, dst})
	j.mu.Unlock()
}

// listRetry lists the folder p, asking about errors; ok is false if it stays
// unreadable. redo repeats the step later (Error.Redo).
func (j *job) listRetry(p string, redo Item) (es []vfs.Entry, ok bool) {
	for {
		es = nil // a failed try may have listed a part
		err := j.fsys().List(j.ctx, p, func(b []vfs.Entry) { es = append(es, b...) })
		if err == nil {
			return es, true
		}
		if !j.retry(p, err, redo) {
			return nil, false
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
		if se.IsDir() {
			j.folderMoved(src, dst)
		}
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
		children, ok := j.listRetry(src, Item{src, dst})
		if !ok {
			return false
		}
		for _, e := range children {
			j.moveRename(filepath.Join(src, e.Name), filepath.Join(dst, e.Name), e, false, copies)
		}
		if top {
			j.addResult(dst)
		}
		if j.ctx.Err() == nil {
			if left, ok := j.listRetry(src, Item{src, dst}); ok && len(left) == 0 {
				j.removeMoved(src, dst)
			}
		}
		return false
	}
	// A folder link does not replace a file either, as in place: the file
	// would have to go before the rename.
	if srcTree || dstTree || se.IsDir() && !de.IsDir() {
		j.fail(dst, errTypeClash, Item{src, dst})
		return false
	}
	if j.isSame(src, dst) { // another name of it: replacing would lose it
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
		if !j.mayReplace(src, dst, se.Has(vfs.AttrLink)) {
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
	if se.IsDir() {
		j.folderMoved(src, dst)
	}
	if top {
		j.addResult(dst)
	}
	return false
}
