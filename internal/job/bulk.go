package job

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// ErrRolledBack is the note added after a failed bulk rename whose other
// names were all restored.
var ErrRolledBack = i18n.Errorf("nothing was renamed: the other names were restored")

// tempName returns a name a renamed entry takes for a moment to break a
// ring (a→b, b→a). A variable for tests.
var tempName = func() string { return fmt.Sprintf(".duxnav-rename-%08x", rand.Uint32()) }

// tempTries is how often a taken temporary name is replaced by another.
const tempTries = 10

// nameKey is what paths are compared by: names that differ only in case
// are the same entry on Windows.
func nameKey(p string) string { return winpath.Key(p) }

// bulkPairs returns the renames of a BulkRename job: Sources to the Names
// in the same folder. The names are checked before they become paths
// (filepath.Join would clean ".." or "x/y" into a valid-looking name);
// if one is invalid, the job fails and there are none.
func (j *job) bulkPairs() []Item {
	s := j.spec
	if len(s.Sources) != len(s.Names) {
		j.fail(s.Dest, i18n.Errorf("bulk rename: as many names as sources needed"), Item{})
		return nil
	}
	for _, n := range s.Names {
		if err := ValidName(n); err != nil {
			j.fail(filepath.Join(s.Dest, n), err, Item{})
			return nil
		}
	}
	pairs := make([]Item, len(s.Sources))
	for i, src := range s.Sources {
		pairs[i] = Item{Src: src, Dst: filepath.Join(filepath.Dir(src), s.Names[i])}
	}
	return pairs
}

// bulkRename renames each pair's Src to its Dst, all or nothing: a target
// that is the old name of another pair waits until that one has moved, and
// in a ring (a→b, b→a) one entry takes a temporary name first. An existing
// target is never replaced. If a rename fails and is not retried, or the
// job is cancelled, everything done so far is renamed back. A folder and
// entries in it can be renamed together: the deepest go first, so that the
// paths of the others stay valid. On success every pair leaves an
// UndoRename step and its target as result, both with the new names of the
// folders above it. The names are not checked here (bulkPairs does so for
// new ones): an Undo gives back old names, whatever they are.
func (j *job) bulkRename(pairs []Item) {
	j.mu.Lock()
	j.noSkip = true
	j.mu.Unlock()
	j.files.Add(int64(len(pairs)))
	for _, p := range pairs {
		j.touch(filepath.Dir(p.Src))
	}

	var done []Item // renames made, in order (temporary ones included)
	for _, level := range byDepth(pairs) {
		if !j.renameLevel(level, &done) {
			j.rollback(done, j.ctx.Err() == nil)
			return
		}
	}
	if j.ctx.Err() != nil { // cancelled during the last rename
		j.rollback(done, false)
		return
	}
	place := newPlaces(pairs)
	for _, p := range pairs {
		to := filepath.Join(place(filepath.Dir(p.Src)), filepath.Base(p.Dst))
		j.touch(filepath.Dir(to))
		j.addUndo(UndoStep{Op: UndoRename, From: p.Src, To: to})
		j.addResult(to)
	}
}

// byDepth groups pairs by the depth of their Src, the deepest first; the
// order within a group stays.
func byDepth(pairs []Item) [][]Item {
	groups := map[int][]Item{}
	for _, p := range pairs {
		d := strings.Count(filepath.Clean(p.Src), string(filepath.Separator))
		groups[d] = append(groups[d], p)
	}
	var out [][]Item
	for _, d := range slices.Backward(slices.Sorted(maps.Keys(groups))) {
		out = append(out, groups[d])
	}
	return out
}

// newPlaces returns a function giving where a folder is after all of pairs:
// it and the folders above it may have new names.
func newPlaces(pairs []Item) func(dir string) string {
	names := make(map[string]string, len(pairs))
	for _, p := range pairs {
		names[nameKey(filepath.Clean(p.Src))] = filepath.Base(p.Dst)
	}
	known := map[string]string{}
	var place func(dir string) string
	place = func(dir string) string {
		if to, ok := known[dir]; ok {
			return to
		}
		to := dir
		if up := filepath.Dir(dir); up != dir {
			name, renamed := names[nameKey(dir)]
			if !renamed {
				name = filepath.Base(dir)
			}
			if newUp := place(up); renamed || newUp != up {
				to = filepath.Join(newUp, name)
			}
		}
		known[dir] = to
		return to
	}
	return place
}

// renameLevel renames pairs, whose Src all have the same depth, for
// bulkRename and appends what it did to done; false: a rename failed or
// the job was cancelled.
func (j *job) renameLevel(pairs []Item, done *[]Item) bool {
	cur := make([]string, len(pairs)) // where each pair's entry is now
	srcIdx := map[string]int{}        // pairs that still occupy their name
	for i, p := range pairs {
		cur[i] = p.Src
		srcIdx[nameKey(p.Src)] = i
	}
	waiter := map[string]int{} // a pair waiting for the name another occupies
	var ready []int
	for i, p := range pairs {
		if o, ok := srcIdx[nameKey(p.Dst)]; ok && o != i {
			waiter[nameKey(p.Dst)] = i
		} else {
			ready = append(ready, i)
		}
	}
	// free marks the name src as vacated: a pair waiting for it can go.
	free := func(src string) {
		k := nameKey(src)
		delete(srcIdx, k)
		if w, ok := waiter[k]; ok {
			delete(waiter, k)
			ready = append(ready, w)
		}
	}

	finished := make([]bool, len(pairs))
	left, next := len(pairs), 0
	for left > 0 {
		if j.gate() != nil {
			return false
		}
		if len(ready) == 0 {
			// Only rings are left: one entry steps aside.
			for finished[next] {
				next++
			}
			i := next
			tmp, ok := j.toTemp(cur[i])
			if !ok {
				return false
			}
			*done = append(*done, Item{Src: cur[i], Dst: tmp})
			old := cur[i]
			cur[i] = tmp
			free(old)
			continue
		}
		i := ready[0]
		ready = ready[1:]
		j.setCurrent(cur[i])
		if !j.renameRetry(cur[i], pairs[i].Dst) {
			return false
		}
		*done = append(*done, Item{Src: cur[i], Dst: pairs[i].Dst})
		finished[i] = true
		left--
		j.filesDone.Add(1)
		free(cur[i])
	}
	return true
}

// renameRetry renames from to to, asking about errors; false: it failed
// (reported) or the job was cancelled.
func (j *job) renameRetry(from, to string) bool {
	for {
		err := j.fsys().Rename(from, to)
		if err == nil {
			return true
		}
		if !j.retry(from, err, Item{}) {
			return false
		}
	}
}

// toTemp renames p to a free temporary name in its folder and returns it.
func (j *job) toTemp(p string) (string, bool) {
	dir := filepath.Dir(p)
	for range tempTries {
		tmp := filepath.Join(dir, tempName())
		for {
			err := j.fsys().Rename(p, tmp)
			if err == nil {
				return tmp, true
			}
			if errors.Is(err, fs.ErrExist) {
				break // taken: another name
			}
			if !j.retry(p, err, Item{}) {
				return "", false
			}
		}
	}
	j.fail(p, i18n.Errorf("no free temporary name in %s", dir), Item{})
	return "", false
}

// rollback renames back what a failed or cancelled bulk rename did, newest
// first, even though the job may be cancelled. A name that cannot be
// restored is an error; note adds ErrRolledBack when there was something
// to restore and all of it was.
func (j *job) rollback(done []Item, note bool) {
	ok := true
	for k := len(done) - 1; k >= 0; k-- {
		d := done[k]
		if err := j.fsys().Rename(d.Dst, d.Src); err != nil {
			ok = false
			j.addError(Error{Path: d.Dst, Err: i18n.Errorf("could not restore the name %s: %w", filepath.Base(d.Src), err)})
		}
	}
	if note && ok && len(done) > 0 {
		j.addError(Error{Path: filepath.Dir(done[0].Src), Err: ErrRolledBack})
	}
}
