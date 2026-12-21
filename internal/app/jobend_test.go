package app

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs"
)

// goneFS is a file system on which nothing exists.
type goneFS struct{ vfs.Provider }

func (goneFS) Stat(string, string) (vfs.Entry, error) { return vfs.Entry{}, fs.ErrNotExist }

// jobEndTabs returns 10 tabs with 20 history entries each, in folders the
// moves of jobEndMoves do not touch.
func jobEndTabs() *Workspace {
	w := &Workspace{Panes: [2]*Pane{{}, {}}}
	for i := range 10 {
		l := newMemLister(nil)
		l.Path = filepath.FromSlash(fmt.Sprintf("/data/source/other%d/sub", i))
		for k := range 20 {
			l.hist.back = append(l.hist.back, HistEntry{Path: filepath.FromSlash(fmt.Sprintf("/data/source/history%d/folder%d", i, k))})
		}
		w.Panes[i%2].Tabs = append(w.Panes[i%2].Tabs, l)
	}
	return w
}

// jobEndMoves returns n single files moved.
func jobEndMoves(n int) []Move {
	m := make([]Move, n)
	for i := range m {
		m[i] = Move{filepath.FromSlash(fmt.Sprintf("/data/source/dir%03d/file%06d.txt", i%100, i)),
			filepath.FromSlash(fmt.Sprintf("/data/target/dir%03d/file%06d.txt", i%100, i))}
	}
	return m
}

func moveSources(moves []Move) []string {
	out := make([]string, len(moves))
	for i, m := range moves {
		out[i] = m.From
	}
	return out
}

// jobEndHits returns a tab with 1000 search hits no job touched.
func jobEndHits() *Lister {
	es := make([]vfs.Entry, 1000)
	for i := range es {
		es[i] = vfs.Entry{Name: filepath.FromSlash(fmt.Sprintf("/data/source/dir%03d/hit%06d.txt", i%100, i))}
	}
	l := newMemLister(es)
	l.Path, l.fs = SearchRoot+`\x`, goneFS{}
	return l
}

// BenchmarkJobEnd measures what the UI goroutine does with the entries of
// an ended job; the time per entry must not grow with their number.
func BenchmarkJobEnd(b *testing.B) {
	run := func(name string, sizes []int, f func(b *testing.B, n int)) {
		for _, n := range sizes {
			b.Run(fmt.Sprintf("%s/%d", name, n), func(b *testing.B) { f(b, n) })
		}
	}
	all := []int{1000, 10_000, 100_000}
	run("moved", all, func(b *testing.B, n int) {
		w, moves := jobEndTabs(), jobEndMoves(n)
		for b.Loop() {
			w.MovedInOrder(moves)
		}
	})
	run("renamed", all, func(b *testing.B, n int) {
		w, moves := jobEndTabs(), jobEndMoves(n)
		for b.Loop() {
			w.MovedAll(moves)
		}
	})
	run("removed", all, func(b *testing.B, n int) {
		w, gone := jobEndTabs(), moveSources(jobEndMoves(n))
		for b.Loop() {
			w.RemovedAll(gone)
		}
	})
	run("hits", all, func(b *testing.B, n int) {
		w := &Workspace{Panes: [2]*Pane{{}, {}}}
		w.Panes[0].Tabs = []*Lister{jobEndHits()}
		moves := jobEndMoves(n)
		gone := moveSources(moves)
		for b.Loop() {
			w.RecheckHits(gone, moves)
		}
	})
	selected := func(missing int) func(b *testing.B, n int) {
		return func(b *testing.B, n int) {
			es := make([]vfs.Entry, n)
			names := make([]string, n)
			for i := range es {
				names[i] = fmt.Sprintf("file%06d.txt", i)
				es[i] = vfs.Entry{Name: names[i]}
			}
			l := newMemLister(es[:n-missing])
			for l.Sorting { // a large list is sorted in the background
				l.Update()
			}
			for b.Loop() {
				l.SelectWhenAppears(names)
			}
		}
	}
	run("select", awaitSizes, selected(0))
	// The usual state while the watcher still reports the files.
	run("selecthalf", awaitSizes, func(b *testing.B, n int) { selected(n/2)(b, n) })
	run("sizes", all, func(b *testing.B, n int) {
		s := NewDirSizes(nil, func() {})
		for i := range 1000 {
			p := filepath.FromSlash(fmt.Sprintf("/data/other/folder%04d", i))
			s.m[pathKey(p)] = &sizeEntry{path: p}
		}
		dirs := make([]string, n)
		for i := range dirs {
			dirs[i] = filepath.FromSlash(fmt.Sprintf("/data/source/dir%03d/sub%06d", i%100, i))
		}
		for b.Loop() {
			s.InvalidateAll(dirs)
		}
	})
}

var awaitSizes = []int{1000, 10_000, 30_000, 100_000}
