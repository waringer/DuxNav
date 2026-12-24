package job

import (
	"hash/maphash"
	"iter"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/platform"
)

// UndoOp is the kind of an Undo step.
type UndoOp uint8

const (
	UndoMove    UndoOp = iota // move To back to From
	UndoRecycle               // To, a new entry of the job, into the recycle bin
	UndoRmdir                 // remove the folder To if it is still empty
	UndoRestore               // move To, in the recycle bin, back to From
	// UndoRename renames To back to From; the steps of a job are taken back
	// together, as a bulk rename (rings and chains of a BulkRename).
	UndoRename
	UndoGrant // give the folder To the rights before a Grant again (Rights)
)

// UndoStep is one step that takes back part of a finished job (Info.Undo).
type UndoStep struct {
	Op       UndoOp
	From, To string
	// Stamp is To as the job left it; the Undo asks before it takes back
	// an entry changed since. nil: not checked.
	Stamp *platform.FileStamp
	// Rights is what a Grant changed. A pointer: a job may have millions
	// of steps of the other kinds.
	Rights *GrantedRights
}

// GrantedRights are the own entries of the account SID of the folder Place
// before and after a Grant (platform.GrantRead).
type GrantedRights struct {
	Place              platform.Folder
	SID, Before, After string
	// again: writing Before back failed. What inherits from the folder may
	// still have the right even if the folder itself has not.
	again atomic.Bool
}

// addUndo records u with the stamp of its To (Move, Recycle, Rename).
func (j *job) addUndo(u UndoStep) {
	switch u.Op {
	case UndoMove, UndoRecycle, UndoRename:
		u.Stamp = j.stamp(u.To)
	}
	j.mu.Lock()
	j.restampLocked(u.To, u.Stamp)
	j.undoAt.add(u.To)
	j.undo = append(j.undo, u)
	j.mu.Unlock()
}

// stepIndex finds the steps of job.undo by their To. It keeps hashes, not
// paths: a job has a step for each of maybe millions of files.
type stepIndex struct {
	last map[uint64]int32 // hash of To → its newest step
	prev []int32          // for each step the one before with its hash, or -1
}

var stepSeed = maphash.MakeSeed()

// stepHash is the same for paths that are the same (samePath); others may
// share it.
var stepHash = func(to string) uint64 { return maphash.String(stepSeed, pathKey(to)) }

// add notes the To of the next step.
func (x *stepIndex) add(to string) {
	if x.last == nil {
		x.last = map[uint64]int32{}
	}
	h := stepHash(to)
	before, ok := x.last[h]
	if !ok {
		before = -1
	}
	x.last[h] = int32(len(x.prev))
	x.prev = append(x.prev, before)
}

// steps yields the steps whose To may be to, the newest first.
func (x *stepIndex) steps(to string) iter.Seq[int] {
	return func(yield func(int) bool) {
		k, ok := x.last[stepHash(to)]
		for ; ok && k >= 0; k = x.prev[k] {
			if !yield(int(k)) {
				return
			}
		}
	}
}

// restamp renews the stamps of the steps whose To is dst: the job wrote
// dst again (overwritten within the job).
func (j *job) restamp(dst string) {
	s := j.stamp(dst)
	j.mu.Lock()
	j.restampLocked(dst, s)
	j.mu.Unlock()
}

func (j *job) restampLocked(dst string, s *platform.FileStamp) {
	for k := range j.undoAt.steps(dst) {
		if u := &j.undo[k]; u.Stamp != nil && samePath(u.To, dst) {
			u.Stamp = s
		}
	}
}

// compactUndo drops the Move and Recycle steps whose To lies within the To
// of another step of the same kind: a new folder is taken back as a whole.
// Renames stay: a folder and an entry in it were renamed each on its own. So
// do the rights of a Grant.
func compactUndo(steps []UndoStep) []UndoStep {
	type target struct {
		op  UndoOp
		key string // pathKey of To
	}
	stays := func(op UndoOp) bool { return op == UndoRmdir || op == UndoRename || op == UndoGrant }
	first := make(map[target]int, len(steps)) // the first step for each target
	for k, s := range steps {
		if stays(s.Op) {
			continue
		}
		t := target{s.Op, pathKey(s.To)}
		if _, ok := first[t]; !ok {
			first[t] = k
		}
	}
	covered := func(k int, s UndoStep) bool {
		if stays(s.Op) {
			return false
		}
		p := pathKey(s.To)
		if first[target{s.Op, p}] < k {
			return true // the same entry again
		}
		for dir := filepath.Dir(p); dir != p; p, dir = dir, filepath.Dir(dir) {
			if _, ok := first[target{s.Op, dir}]; ok {
				return true
			}
		}
		return false
	}
	var out []UndoStep
	for k, s := range steps {
		if !covered(k, s) {
			out = append(out, s)
		}
	}
	return out
}

// UndoSpec returns the job that takes back steps (Info.Undo of a job);
// false if there are none. It runs them in an order that cannot collide:
// first the new entries into the recycle bin, then the moves back, last
// the new folders removed, deepest first.
func UndoSpec(steps []UndoStep) (Spec, bool) {
	if len(steps) == 0 {
		return Spec{}, false
	}
	s := Spec{Kind: Undo, Undo: slices.Clone(steps)}
	for _, u := range steps {
		s.Sources = append(s.Sources, u.To)
		if u.Op == UndoMove || u.Op == UndoRestore {
			s.Items = append(s.Items, Item{Src: u.To, Dst: u.From})
		}
	}
	switch {
	case len(s.Items) > 0:
		s.Dest = filepath.Dir(s.Items[0].Dst) // the volume of the moves
	case steps[0].Op == UndoGrant:
		s.Dest = steps[0].To // the folder above is not the job's
	default:
		s.Dest = filepath.Dir(steps[0].To)
	}
	return s, true
}

// RestoreSpec returns the job that moves entries out of the recycle bin:
// items are {$R… path, original path}. The original paths are its Sources
// (shown instead of the $R names).
func RestoreSpec(items []Item) Spec {
	s := Spec{Kind: Restore, Items: slices.Clone(items)}
	for _, it := range items {
		s.Sources = append(s.Sources, it.Dst)
	}
	if len(items) > 0 {
		s.Dest = filepath.Dir(items[0].Dst)
	}
	return s
}

// restoreBin runs a Restore job: like the restores of an Undo, but what
// it moved back goes into the recycle bin again when it is taken back.
func (j *job) restoreBin() {
	j.setState(Running)
	var steps []UndoStep
	for _, it := range j.spec.Items {
		steps = append(steps, UndoStep{Op: UndoRestore, From: it.Dst, To: it.Src})
	}
	j.setSteps(steps, j.spec.Items)
	j.setSteps(steps, j.inBin(j.spec.Items))
	if len(j.spec.Items) > 0 && j.ctx.Err() == nil {
		j.transfer(true)
		j.dropBinInfo()
	}
	// Moving them back into $Recycle.Bin would leave them without a
	// record ($I): taking back recycles them.
	j.mu.Lock()
	for k, u := range j.undo {
		if u.Op == UndoMove {
			j.undo[k] = UndoStep{Op: UndoRecycle, To: u.To, Stamp: u.Stamp}
		}
	}
	j.mu.Unlock()
}

// setSteps replaces the steps and items of the job. Only its own goroutine
// does so, while no worker runs: the job reads them without the lock, but
// info copies the spec at any time.
func (j *job) setSteps(steps []UndoStep, items []Item) {
	j.mu.Lock()
	j.spec.Undo, j.spec.Items = steps, items
	j.mu.Unlock()
}

// takeBack runs an Undo job (UndoSpec).
func (j *job) takeBack() {
	j.setState(Running)
	var rec, rm []string
	var renames []Item
	for _, u := range j.spec.Undo {
		if j.ctx.Err() != nil {
			return
		}
		switch u.Op {
		case UndoRecycle, UndoRename:
			redo := Item{Src: u.To}
			if u.Op == UndoRename {
				redo = Item{} // taken back together with the others
			}
			if !j.unchanged(u, redo) {
				continue
			}
		}
		switch u.Op {
		case UndoRecycle:
			rec = append(rec, u.To)
		case UndoRmdir:
			rm = append(rm, u.To)
		case UndoGrant:
			j.ungrant(u)
		case UndoRename:
			// Within its folder: From names the folders above as they
			// were, and those are taken back after it.
			renames = append(renames, Item{Src: u.To, Dst: filepath.Join(filepath.Dir(u.To), filepath.Base(u.From))})
		}
	}
	if len(rec) > 0 {
		j.recycleList(rec)
	}
	if len(renames) > 0 && j.ctx.Err() == nil {
		j.bulkRename(renames)
	}
	j.setSteps(j.spec.Undo, j.unchangedMoves(j.inBin(j.spec.Items)))
	if len(j.spec.Items) > 0 && j.ctx.Err() == nil {
		j.transfer(true)
		j.dropBinInfo()
	}
	if len(rm) > 0 && j.ctx.Err() == nil {
		j.rmdirList(rm)
	}
}

// unchangedMoves drops the moves back (UndoMove) from items whose entry
// changed since the job and is not to be moved back all the same.
func (j *job) unchangedMoves(items []Item) []Item {
	steps := j.itemSteps(UndoMove)
	var out []Item
	for _, it := range items {
		if u, ok := steps[it]; ok && !j.unchanged(u, it) {
			continue
		}
		out = append(out, it)
	}
	return out
}

// itemSteps returns the steps of kind op of an Undo by their item (To →
// From); of several for one item the first.
func (j *job) itemSteps(op UndoOp) map[Item]UndoStep {
	steps := map[Item]UndoStep{}
	for _, u := range j.spec.Undo {
		it := Item{Src: u.To, Dst: u.From}
		if _, ok := steps[it]; u.Op == op && !ok {
			steps[it] = u
		}
	}
	return steps
}

// unchanged reports whether step u of an Undo is to be taken back: its To
// is still what the job left (or cannot be read: the step then fails as
// it would have), or it is to be taken back all the same (Force). A step
// skipped is counted and reported with redo.
func (j *job) unchanged(u UndoStep, redo Item) bool {
	if u.Stamp == nil {
		return true
	}
	now, err := j.q.cfg.Stamp(j.here(u.To))
	if err != nil || platform.SameEntry(*u.Stamp, now) {
		return true
	}
	j.setCurrent(u.To)
	if j.ask(u.To, errChangedSince, false, true, redo) == Force {
		return true
	}
	j.files.Add(1)
	j.filesDone.Add(1)
	return false
}

// inBin drops the restores (UndoRestore) from items whose entry is no
// longer in the recycle bin or cannot be read there, with an error for each.
func (j *job) inBin(items []Item) []Item {
	restores := j.itemSteps(UndoRestore)
	var out []Item
	for _, it := range items {
		if _, ok := restores[it]; ok && !j.readableInBin(it) {
			j.files.Add(1)
			j.filesDone.Add(1)
			continue
		}
		out = append(out, it)
	}
	return out
}

// readableInBin reports whether the entry it is to restore is in the recycle
// bin. If not, the error is reported; one that cannot be read is not taken
// for gone, but asked about.
func (j *job) readableInBin(it Item) bool {
	for {
		_, err := j.stat(it.Src)
		if err == nil {
			return true
		}
		if missing(err) {
			j.fail(it.Dst, errNotInBin, Item{})
			return false
		}
		if !j.retry(it.Dst, &notedError{err, "in the recycle bin"}, it) {
			return false
		}
	}
}

// dropBinInfo finishes every entry restored out of the recycle bin: it
// takes the inherited rights of its folder again (moving it back kept
// those of the recycle bin, so a file in a protected folder could be
// deleted without rights), and the recycle bin's record ($I) is removed,
// so that the recycle bin does not list it any more.
func (j *job) dropBinInfo() {
	moved := j.movedTo()
	for _, u := range j.spec.Undo {
		if u.Op != UndoRestore {
			continue
		}
		if _, err := j.stat(u.To); !missing(err) {
			continue // not restored, or it cannot be told
		}
		dst, ok := moved[pathKey(u.To)]
		if !ok {
			dst = u.From // a folder merged into one that existed
		}
		if _, ok := j.exists(dst); !ok {
			continue
		}
		if ai, ok := j.fsys().(elevate.ACLInheriter); ok {
			if err := ai.InheritACL(dst); err != nil {
				dlog.Errorf("undo: rights of %s: %v", dst, err) // best effort
			}
		}
		if info := binInfo(u.To); info != "" {
			j.fsys().Remove(info) // best effort
		}
	}
}

// dropBinRecords removes the record ($I…) of each recycle bin item among
// the sources of a Delete that is gone; an item that is still there (in
// part, or cannot be read) keeps it, so the bin still shows its name and
// place.
func (j *job) dropBinRecords() {
	for _, src := range j.spec.Sources {
		info := binInfo(src)
		if info == "" {
			continue
		}
		if _, err := j.stat(src); !missing(err) {
			continue
		}
		j.fsys().Remove(info) // best effort, as in dropBinInfo
	}
}

// movedTo returns where the job moved each entry (by pathKey): the target
// recorded by the move, e.g. "a (2).txt" after Keep both; of several the
// first.
func (j *job) movedTo() map[string]string {
	j.mu.Lock()
	defer j.mu.Unlock()
	moved := map[string]string{}
	for _, u := range j.undo {
		if u.Op != UndoMove {
			continue
		}
		k := pathKey(u.From)
		if _, ok := moved[k]; !ok {
			moved[k] = u.To
		}
	}
	return moved
}

// binInfo is the record ($I…) of the recycle bin entry bin ($R…); "" if bin
// is not named like one.
func binInfo(bin string) string {
	name := filepath.Base(bin)
	if len(name) < 3 || !strings.HasPrefix(name, "$R") {
		return ""
	}
	return filepath.Join(filepath.Dir(bin), "$I"+name[2:])
}

// deepestFirst sorts paths so that a folder comes after everything in it.
func deepestFirst(paths []string) []string {
	paths = slices.Clone(paths)
	depth := func(p string) int { return strings.Count(filepath.Clean(p), string(filepath.Separator)) }
	slices.SortStableFunc(paths, func(a, b string) int { return depth(b) - depth(a) })
	return paths
}

// rmdirList removes the empty folders srcs, deepest first; a folder with
// contents fails.
func (j *job) rmdirList(srcs []string) {
	srcs = deepestFirst(srcs)
	j.files.Add(int64(len(srcs)))
	for _, p := range srcs {
		if j.gate() != nil {
			return
		}
		j.setCurrent(p)
		j.touch(filepath.Dir(p))
		j.removeRetry(p, Item{Src: p})
		j.filesDone.Add(1)
	}
}

// mkdirs creates dir and its missing parents.
func (j *job) mkdirs(dir string) error {
	if e, ok := j.exists(dir); ok {
		if e.IsDir() {
			return nil
		}
		return errTypeClash
	}
	if parent := filepath.Dir(dir); parent != dir {
		if err := j.mkdirs(parent); err != nil {
			return err
		}
	}
	return j.fsys().Mkdir(dir)
}
