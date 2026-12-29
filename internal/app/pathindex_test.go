package app

import (
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs"
)

// The plain versions compare a path with every move; the index must give
// the same answers.

func plainAtOnce(p string, moves []Move) (string, bool) {
	to, depth := "", -1
	for _, m := range moves {
		if len(m.From) <= depth {
			continue
		}
		if np, ok := movedPath(p, m.From, m.To); ok {
			to, depth = np, len(m.From)
		}
	}
	return to, depth >= 0
}

func plainInOrder(p string, moves []Move) (string, bool) {
	moved := false
	for _, m := range moves {
		if np, ok := movedPath(p, m.From, m.To); ok {
			p, moved = np, true
		}
	}
	return p, moved
}

// plainRemoved is Lister.removed of a suspended lister for one path.
func plainRemoved(l *Lister, p string) {
	if _, ok := movedPath(l.LockPath, p, p); ok && l.LockPath != "" {
		base := l.LockPath
		if rest, ok := winpath.CutPrefix(base, strings.TrimRight(p, `\/`)); ok {
			base = base[:len(base)-len(rest)]
		}
		l.LockPath = Parent(base)
	}
	if _, ok := movedPath(l.Path, p, p); ok {
		l.deferred, l.resumeFallback = true, true
	}
}

// randomPath returns one of not very many paths: with other spellings,
// names that start the same, roots and separators at the end.
func randomPath(r *rand.Rand) string {
	pick := func(s ...string) string { return s[r.IntN(len(s))] }
	sep, other := `\`, `/`
	if filepath.Separator == '/' {
		sep, other = other, sep
	}
	p := pick(`C:`, `c:`, `\\srv\share`, `/data`, ``)
	for range r.IntN(4) {
		// Mostly the separator of the system, now and then the other one.
		p += pick(sep, sep, sep, other) + pick("a", "A", "ab", "b", "s", "ſ", "k", "\u212a", "ä", "Ä", "\u0250", "\u2c6f", "\xff", "\ufffd")
	}
	return p + pick("", "", "", "", `\`, `/`, `\\`)
}

func randomMoves(r *rand.Rand) []Move {
	moves := make([]Move, r.IntN(20))
	for i := range moves {
		moves[i] = Move{randomPath(r), randomPath(r)}
	}
	return moves
}

// indexVariants runs f with the index always used, used from some moves on,
// and with hashes that collide.
func indexVariants(t *testing.T, f func(t *testing.T, r *rand.Rand)) {
	few, hash := fewMoves, pathHash
	defer func() { fewMoves, pathHash = few, hash }()
	for _, v := range []struct {
		name string
		few  int
		hash func([]byte) uint64
	}{
		{"index", 0, hash},
		{"mixed", few, hash},
		{"colliding", 0, func(b []byte) uint64 { return hash(b) % 3 }},
	} {
		fewMoves, pathHash = v.few, v.hash
		t.Run(v.name, func(t *testing.T) { f(t, rand.New(rand.NewPCG(1, 2))) })
	}
}

func TestPathIndexAsPlain(t *testing.T) {
	indexVariants(t, func(t *testing.T, r *rand.Rand) {
		hits, chains := 0, 0
		for range 20_000 {
			moves := randomMoves(r)
			x := newPathIndex(moves)
			for range 4 {
				p := randomPath(r)
				to, ok := x.atOnce(p)
				if wto, wok := plainAtOnce(p, moves); to != wto || ok != wok {
					t.Fatalf("%q at once: %q %v, want %q %v\n%q", p, to, ok, wto, wok, moves)
				}
				if x.has(p) != ok {
					t.Fatalf("has %q is %v\n%q", p, !ok, moves)
				}
				in, ok2 := x.inOrder(p)
				if win, wok := plainInOrder(p, moves); in != win || ok2 != wok {
					t.Fatalf("%q in order: %q %v, want %q %v\n%q", p, in, ok2, win, wok, moves)
				}
				if ok {
					hits++
				}
				if ok && in != to {
					chains++
				}
			}
		}
		if hits < 1000 || chains < 1000 {
			t.Fatalf("only %d hits, %d chains", hits, chains)
		}
	})
}

func TestRemovedAsPlain(t *testing.T) {
	indexVariants(t, func(t *testing.T, r *rand.Rand) {
		again := 0
		for range 20_000 {
			paths := make([]string, r.IntN(20))
			for i := range paths {
				paths[i] = randomPath(r)
			}
			got := &Lister{Path: randomPath(r), LockPath: randomPath(r), hasPath: true, suspended: true}
			want := &Lister{Path: got.Path, LockPath: got.LockPath, hasPath: true, suspended: true}
			lock, steps := got.LockPath, 0
			got.removed(newGoneIndex(paths))
			for _, p := range paths {
				before := want.LockPath
				plainRemoved(want, p)
				if want.LockPath != before {
					steps++
				}
			}
			if steps > 1 {
				again++
			}
			if got.LockPath != want.LockPath || got.deferred != want.deferred || got.resumeFallback != want.resumeFallback {
				t.Fatalf("%q lock %q: %q %v, want %q %v\n%q", got.Path, lock, got.LockPath, got.deferred, want.LockPath, want.deferred, paths)
			}
		}
		least := 100
		if !foldsCase { // fewer of the paths are the same
			least = 50
		}
		if again < least {
			t.Fatalf("the lock moved more than once only %d times", again)
		}
	})
}

// askedFS tells which names were looked at; none exists.
type askedFS struct {
	vfs.Provider
	seen chan string
}

func (f askedFS) Stat(_, name string) (vfs.Entry, error) {
	f.seen <- name
	return vfs.Entry{}, fs.ErrNotExist
}

// TestRecheckHitsAsPlain: the hits looked at again are those the plain
// comparison finds; a renamed one is looked for under its new name.
func TestRecheckHitsAsPlain(t *testing.T) {
	indexVariants(t, func(t *testing.T, r *rand.Rand) {
		for range 300 {
			hits := map[string]bool{}
			for range 30 {
				hits[randomPath(r)] = true
			}
			var es []vfs.Entry
			for _, n := range slices.Sorted(maps.Keys(hits)) {
				es = append(es, vfs.Entry{Name: n})
			}
			renamed := randomMoves(r)
			var gone []string
			for _, m := range randomMoves(r) {
				gone = append(gone, m.From)
			}
			var want []string
			for n := range hits {
				if to, ok := plainAtOnce(n, renamed); ok {
					want = append(want, to)
				} else if slices.ContainsFunc(gone, func(p string) bool { _, ok := movedPath(n, p, p); return ok }) {
					want = append(want, n)
				}
			}
			tab := func(seen chan string) *Lister {
				l := newMemLister(es)
				l.Path, l.fs = SearchRoot+`\x`, askedFS{seen: seen}
				return l
			}
			// Two tabs share the indexes; a hidden one and a folder are left out.
			shown, other, no := make(chan string, 100), make(chan string, 100), make(chan string, 100)
			hidden, folder := tab(no), tab(no)
			hidden.suspended, folder.Path = true, "mem"
			w := &Workspace{Panes: [2]*Pane{{Tabs: []*Lister{hidden, tab(shown)}}, {Tabs: []*Lister{folder, tab(other)}}}}
			w.RecheckHits(gone, renamed)
			slices.Sort(want)
			for _, seen := range []chan string{shown, other} {
				var got []string
				for range want {
					select {
					case n := <-seen:
						got = append(got, n)
					case <-time.After(5 * time.Second):
						t.Fatalf("looked only at %q, want %q", got, want)
					}
				}
				slices.Sort(got)
				if !slices.Equal(got, want) || len(seen) != 0 {
					t.Fatalf("looked at %q (and %d), want %q", got, len(seen), want)
				}
			}
			if len(no) != 0 {
				t.Fatal("looked for hits of a tab without any")
			}
		}
	})
}

// TestIndexesOfAsPlain: the same places as asking for each name.
func TestIndexesOfAsPlain(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	letters := []string{"a", "A", "b", "B", "s", "S", "ſ", "k", "K", "\u212a", "ä", "Ä", "σ", "ς", "Σ", "\xff"}
	name := func() string { return letters[r.IntN(len(letters))] + letters[r.IntN(len(letters))] }
	folded := 0
	for range 3000 {
		es := make([]vfs.Entry, r.IntN(40))
		for i := range es {
			es[i] = vfs.Entry{Name: name()}
		}
		l := newMemLister(es)
		names := make([]string, r.IntN(20))
		for i := range names {
			names[i] = name()
		}
		got := l.IndexesOf(names)
		if len(got) != len(names) {
			t.Fatalf("%d places for %d names", len(got), len(names))
		}
		for i, n := range names {
			want := l.findName(n)
			if got[i] != want {
				t.Fatalf("%q at %d, want %d in %q", n, got[i], want, viewNames(l))
			}
			if want >= 0 && l.st.entries[l.view[want]].Name != n {
				folded++
			}
		}
	}
	if foldsCase && folded < 1000 {
		t.Fatalf("only %d found by another spelling", folded)
	}
	if !foldsCase && folded > 0 {
		t.Fatalf("%d found by another spelling", folded)
	}
}

// TestSelectAwaited: nothing is selected while a name is missing; then the
// cursor goes to the first of the names, not to the first in the list.
func TestSelectAwaited(t *testing.T) {
	l := newMemLister(files("a", "b", "c", "d"))
	l.Click(0, false, false)
	l.SelectWhenAppears([]string{spelled("c", "C"), "b", "e"})
	if !l.Awaiting() || !slices.Equal(l.SelectedNames(), []string{"a"}) {
		t.Fatalf("e is missing: awaiting %v, selected %q", l.Awaiting(), l.SelectedNames())
	}
	l.awaitUntil = time.Time{} // it never comes
	l.selectAwaited()
	if e, _ := l.CursorEntry(); l.Awaiting() || e.Name != "c" || !slices.Equal(l.SelectedNames(), []string{"b", "c"}) {
		t.Fatalf("awaiting %v, cursor on %q, selected %q", l.Awaiting(), e.Name, l.SelectedNames())
	}
}

// TestInvalidateAllAsPlain: the same sizes go as with Invalidate for each
// folder.
func TestInvalidateAllAsPlain(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	sep := string(filepath.Separator)
	path := func() string {
		p := []string{sep, "C:" + sep, sep + sep + "srv" + sep + "share", "rel"}[r.IntN(4)]
		for range r.IntN(4) {
			p = strings.TrimRight(p, sep) + sep + []string{"a", "A", "ab", "b"}[r.IntN(4)]
		}
		return p
	}
	left := 0
	for range 20_000 {
		got, want := NewDirSizes(nil, func() {}), NewDirSizes(nil, func() {})
		for range r.IntN(15) {
			p := path()
			got.m[pathKey(p)], want.m[pathKey(p)] = &sizeEntry{path: p}, &sizeEntry{path: p}
		}
		dirs := make([]string, r.IntN(4))
		for i := range dirs {
			dirs[i] = path()
		}
		all := slices.Sorted(maps.Keys(want.m))
		got.InvalidateAll(dirs)
		for _, d := range dirs {
			want.Invalidate(d)
		}
		g, w := slices.Sorted(maps.Keys(got.m)), slices.Sorted(maps.Keys(want.m))
		if !slices.Equal(g, w) || len(got.changed) != len(want.changed) {
			t.Fatalf("%q without %q leaves %q, want %q", all, dirs, g, w)
		}
		if len(dirs) > 0 && len(w) > 0 && len(w) < len(all) {
			left++
		}
	}
	if left < 1000 {
		t.Fatalf("only %d cases where some go", left)
	}
	(*DirSizes)(nil).InvalidateAll([]string{"a"}) // no sizes: nothing to do
}

// TestFollowLoadsOnce: a tab whose folder a job moved in many steps loads
// once, at the last place, keeping cursor and selection.
func TestFollowLoadsOnce(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "m0")
	for _, f := range []string{"f1.txt", "f2.txt", "f3.txt"} {
		if err := os.WriteFile(filepath.Join(root, "m0", f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := newWS(t)
	l := h.w.AddTab(0, filepath.Join(root, "m0"), -1, true)
	h.settle(t)
	l.Click(l.findName("f2.txt"), false, false)
	l.Click(l.findName("f3.txt"), true, false)
	want := l.SelectedNames()

	var moves []Move
	for i := range 12 {
		moves = append(moves, Move{filepath.Join(root, fmt.Sprint("m", i)), filepath.Join(root, fmt.Sprint("m", i+1))})
	}
	last := moves[len(moves)-1].To
	if err := testtemp.Rename(moves[0].From, last); err != nil {
		t.Fatal(err)
	}
	gen := l.gen
	h.w.MovedInOrder(moves)
	if l.gen != gen+1 {
		t.Fatalf("%d loads", l.gen-gen)
	}
	h.settle(t)
	e, _ := l.CursorEntry()
	if l.Path != last || l.Message != "" || e.Name != "f3.txt" || len(want) != 2 || !slices.Equal(l.SelectedNames(), want) {
		t.Fatalf("%q (%s), cursor %q, selected %q, want %q", l.Path, l.Message, e.Name, l.SelectedNames(), want)
	}

	// Deleted in many steps (entries first, then the folder): one load too.
	gone := make([]string, 0, 13)
	for i := range 12 {
		gone = append(gone, filepath.Join(last, fmt.Sprint("x", i)))
	}
	if err := testtemp.RemoveAll(last); err != nil {
		t.Fatal(err)
	}
	h.settle(t)
	gen = l.gen
	h.w.RemovedAll(append(gone, last, last))
	if l.gen != gen+1 {
		t.Fatalf("%d loads after the deletion", l.gen-gen)
	}
	h.settle(t)
	if l.Path != root {
		t.Fatalf("deleted: %q, want %q", l.Path, root)
	}
}
