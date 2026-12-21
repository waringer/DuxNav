package job

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
)

// The plain versions of compactUndo and restampLocked, each step compared
// with all others: what the fast ones must agree with.

func plainCompact(steps []UndoStep) []UndoStep {
	var out []UndoStep
	for k, s := range steps {
		covered := false
		if s.Op != UndoRmdir && s.Op != UndoRename {
			for n, o := range steps {
				if n == k || o.Op != s.Op || !within(s.To, o.To) {
					continue
				}
				if !samePath(s.To, o.To) || n < k {
					covered = true
					break
				}
			}
		}
		if !covered {
			out = append(out, s)
		}
	}
	return out
}

func plainRestamp(steps []UndoStep, dst string, s *platform.FileStamp) {
	for k, u := range steps {
		if u.Stamp != nil && samePath(u.To, dst) {
			steps[k].Stamp = s
		}
	}
}

// randomPath returns a path of up to four levels with few names, so that
// equal and nested ones are common; on Windows in changing case.
func randomPath(r *rand.Rand) string {
	p := filepath.FromSlash("/top")
	for range r.IntN(4) {
		name := string(rune('a' + r.IntN(3)))
		if runtime.GOOS == "windows" && r.IntN(3) == 0 {
			name = strings.ToUpper(name)
		}
		p = filepath.Join(p, name)
	}
	return p
}

func TestCompactUndoAsPlain(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	root := string(filepath.Separator)
	for range 5000 {
		steps := make([]UndoStep, r.IntN(12))
		for k := range steps {
			steps[k] = UndoStep{Op: UndoOp(r.IntN(int(UndoRename) + 1)), From: fmt.Sprint(k), To: randomPath(r)}
			if r.IntN(40) == 0 {
				steps[k].To = root
			}
		}
		if got, want := compactUndo(steps), plainCompact(steps); !slices.Equal(got, want) {
			t.Fatalf("%+v\ngot  %+v\nwant %+v", steps, got, want)
		}
	}
}

// TestRestampAsPlain records and restamps steps at random, once with real
// hashes and once with ones that many paths share.
func TestRestampAsPlain(t *testing.T) {
	hash := stepHash
	defer func() { stepHash = hash }()
	for name, h := range map[string]func(string) uint64{
		"hash":       hash,
		"collisions": func(p string) uint64 { return hash(p) % 2 },
	} {
		stepHash = h
		r := rand.New(rand.NewPCG(3, 4))
		for range 1000 {
			j := undoJob()
			size := int64(0)
			unreadable := false
			j.q.cfg.Stamp = func(string) (platform.FileStamp, error) {
				size++
				if unreadable {
					return platform.FileStamp{}, errors.New("unreadable")
				}
				return platform.FileStamp{Size: size}, nil
			}
			var want []UndoStep
			for range 15 {
				unreadable = r.IntN(8) == 0
				to := randomPath(r)
				stamp := &platform.FileStamp{Size: size + 1}
				if unreadable {
					stamp = nil
				}
				if r.IntN(3) == 0 {
					j.restamp(to)
					plainRestamp(want, to, stamp)
					continue
				}
				u := UndoStep{Op: UndoOp(r.IntN(int(UndoRename) + 1)), To: to}
				j.addUndo(u)
				if u.Op == UndoMove || u.Op == UndoRecycle || u.Op == UndoRename {
					u.Stamp = stamp
				}
				plainRestamp(want, to, u.Stamp)
				want = append(want, u)
			}
			j.cancel()
			if !slices.EqualFunc(j.undo, want, func(a, b UndoStep) bool {
				return a.Op == b.Op && a.To == b.To && (a.Stamp == nil) == (b.Stamp == nil) &&
					(a.Stamp == nil || *a.Stamp == *b.Stamp)
			}) {
				t.Fatalf("%s:\ngot  %+v\nwant %+v", name, j.undo, want)
			}
		}
	}
}

// TestSnapshotSteps checks that the steps, results and touched folders come
// with the end of the job, and that a snapshot costs the same however many
// there are.
func TestSnapshotSteps(t *testing.T) {
	j := undoJob()
	defer j.cancel()
	paths := manyPaths(filepath.FromSlash("/dst"), 5000)
	few := testing.AllocsPerRun(10, func() { j.info() })
	for _, p := range paths {
		j.addUndo(UndoStep{Op: UndoRecycle, To: p})
		j.addResult(p)
		j.touch(p)
	}
	if i := j.info(); i.Undo != nil || i.Results != nil || i.Touched != nil {
		t.Fatalf("a running job gives out %d steps, %d results, %d folders", len(i.Undo), len(i.Results), len(i.Touched))
	}
	if n := testing.AllocsPerRun(10, func() { j.info() }); n != few {
		t.Errorf("running: %v allocations, %v without steps", n, few)
	}
	j.setState(Done)
	i := j.info()
	if len(i.Undo) != len(paths) || !slices.Equal(i.Results, paths) || !slices.Equal(i.Touched, paths) {
		t.Fatalf("ended: %d steps, %d results, %d folders", len(i.Undo), len(i.Results), len(i.Touched))
	}
	if i2 := j.info(); &i2.Undo[0] != &i.Undo[0] || &i2.Results[0] != &i.Results[0] || &i2.Touched[0] != &i.Touched[0] {
		t.Error("ended: the lists are copied for each snapshot")
	}
}

// TestIndexDropped checks that a job that ended keeps only its lists.
func TestIndexDropped(t *testing.T) {
	src := filepath.Join(t.TempDir(), "a.txt")
	write(t, src, "a")
	q := newQueue(t, Config{})
	id := q.Add(Spec{Kind: Copy, Sources: []string{src}, Dest: t.TempDir()})
	j := q.find(id)
	wait(t, q, id)
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.undo) != 1 || j.undoAt.last != nil || j.undoAt.prev != nil || j.touchedKeys != nil {
		t.Errorf("%d steps, index %v, folders %v", len(j.undo), j.undoAt, j.touchedKeys)
	}
}

func TestTouchOnce(t *testing.T) {
	j := undoJob()
	defer j.cancel()
	a, b := filepath.FromSlash("/x/a"), filepath.FromSlash("/x/b")
	j.touch(b, a)
	j.touch(a)
	want := []string{b, a}
	upper := strings.ToUpper(a)
	j.touch(upper)
	if runtime.GOOS != "windows" {
		want = append(want, upper)
	}
	if !slices.Equal(j.touched, want) {
		t.Errorf("%q, want %q", j.touched, want)
	}
}

// TestFirstStepOfItem checks which step counts when several are about the
// same entry: the first.
func TestFirstStepOfItem(t *testing.T) {
	j := undoJob()
	defer j.cancel()
	one, two := &platform.FileStamp{Size: 1}, &platform.FileStamp{Size: 2}
	j.spec = Spec{Kind: Undo, Undo: []UndoStep{
		{Op: UndoRestore, From: "a", To: "b", Stamp: two},
		{Op: UndoMove, From: "a", To: "b", Stamp: one},
		{Op: UndoMove, From: "a", To: "b", Stamp: two},
		{Op: UndoMove, From: "c", To: "b", Stamp: two},
	}}
	got := j.itemSteps(UndoMove)
	if len(got) != 2 || got[Item{"b", "a"}].Stamp != one || got[Item{"b", "c"}].Stamp != two {
		t.Errorf("steps %+v", got)
	}
	j.undo = []UndoStep{
		{Op: UndoRecycle, From: "x", To: "no move"},
		{Op: UndoMove, From: "x", To: "first"},
		{Op: UndoMove, From: "x", To: "second"},
	}
	if m := j.movedTo(); len(m) != 1 || m[pathKey("x")] != "first" {
		t.Errorf("moved %v", m)
	}
}
