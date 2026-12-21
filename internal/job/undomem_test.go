package job

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// thereFS says that every entry is there, without looking at the disk.
type thereFS struct{ local.FS }

func (thereFS) Stat(_, name string) (vfs.Entry, error) { return vfs.Entry{Name: name}, nil }

// undoJob is a running job that does not touch the disk: every entry is
// there with the same stamp.
func undoJob() *job {
	ctx, cancel := context.WithCancel(context.Background())
	q := &Queue{dirty: make(chan struct{}, 1), cfg: Config{
		FS:    thereFS{},
		Stamp: func(string) (platform.FileStamp, error) { return platform.FileStamp{Size: 1}, nil },
	}}
	j := &job{q: q, ctx: ctx, cancel: cancel, st: Running, started: time.Now()}
	q.jobs = []*job{j}
	return j
}

// manyPaths returns n files below root, 100 in each folder.
func manyPaths(root string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = filepath.Join(root, fmt.Sprintf("Component %04d", i/100), fmt.Sprintf("IMG_20260819_%06d.jpeg", i))
	}
	return out
}

var undoCounts = []int{10_000, 30_000, 100_000}

func perEntry(b *testing.B, n int) {
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(n), "ns/entry")
}

// BenchmarkUndoSteps measures what a job spends on its Undo steps, without
// any disk access: recording them (add), dropping the covered ones at its
// end (compact, for a new folder and for files merged into folders that
// existed), a snapshot meanwhile, and taking them back.
func BenchmarkUndoSteps(b *testing.B) {
	root := filepath.FromSlash("/Backup/2026/Documents/Projects/Archive")
	bin := filepath.FromSlash("/$Recycle.Bin/S-1-5-21")
	for _, n := range undoCounts {
		paths := manyPaths(root, n)
		var recs, moves []UndoStep
		var items []Item
		for i, p := range paths {
			old := filepath.Join(bin, fmt.Sprintf("$R%06d.jpeg", i))
			recs = append(recs, UndoStep{Op: UndoRecycle, To: p})
			moves = append(moves, UndoStep{Op: UndoMove, From: old, To: p, Stamp: &platform.FileStamp{Size: 1}})
			items = append(items, Item{Src: p, Dst: old})
		}
		b.Run(fmt.Sprintf("add/%d", n), func(b *testing.B) {
			for range b.N {
				j := undoJob()
				for _, u := range recs {
					j.addUndo(u)
				}
				j.cancel()
			}
			perEntry(b, n)
		})
		b.Run(fmt.Sprintf("compact-new/%d", n), func(b *testing.B) {
			steps := append([]UndoStep{{Op: UndoRecycle, To: root}}, recs...)
			for range b.N {
				compactUndo(steps)
			}
			perEntry(b, n)
		})
		if n <= 30_000 { // minutes before F11i
			b.Run(fmt.Sprintf("compact-merge/%d", n), func(b *testing.B) {
				for range b.N {
					compactUndo(recs)
				}
				perEntry(b, n)
			})
			b.Run(fmt.Sprintf("takeback-moves/%d", n), func(b *testing.B) {
				for range b.N {
					j := undoJob()
					j.spec = Spec{Kind: Undo, Undo: moves, Items: items}
					j.unchangedMoves(j.inBin(items))
					j.cancel()
				}
				perEntry(b, n)
			})
		}
		b.Run(fmt.Sprintf("touch/%d-folders", n/10), func(b *testing.B) {
			for range b.N {
				j := undoJob()
				for i := range n / 10 {
					j.touch(filepath.Dir(paths[i*10]) + fmt.Sprint(i))
				}
				j.cancel()
			}
			perEntry(b, n/10)
		})
		b.Run(fmt.Sprintf("snapshot/%d", n), func(b *testing.B) {
			j := undoJob()
			j.undo, j.results = recs, paths
			b.ReportAllocs()
			for range b.N {
				j.q.Snapshot()
			}
		})
	}
}
