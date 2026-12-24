package job

import (
	"context"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs"
)

// TestMarksOfAsMarkOf: the same roles as asking for each path, whatever is
// planned, listed, made, renamed by Keep both and done in several jobs.
func TestMarksOfAsMarkOf(t *testing.T) {
	root := filepath.Join(t.TempDir(), "r") // not touched
	names := []string{"a", "b", "Ä", "ab.txt", "New"}
	if vary("a") == "A" {
		names = append(names, "A", "ä", "NEW")
	}
	marked, alike := 0, 0
	for seed := range uint64(1500) {
		r := rand.New(rand.NewPCG(seed, 7))
		name := func() string { return names[r.IntN(5)] }
		folder := func() string { return filepath.Join(root, fmt.Sprint("d", r.IntN(3))) }
		q := &Queue{dirty: make(chan struct{}, 1)}
		var dirs []string // to ask in
		for range 1 + r.IntN(3) {
			j := &job{q: q, spec: Spec{Kind: []Kind{Copy, Move}[r.IntN(2)]}, ctx: context.Background()}
			if r.IntN(5) == 0 {
				j.spec.Staged = root
			}
			q.jobs = append(q.jobs, j)
			var items []item // known so far
			for range 1 + r.IntN(3) {
				src := filepath.Join(folder(), name())
				it := item{src: src, dst: filepath.Join(folder(), filepath.Base(src)), root: src, top: true, e: vfs.Entry{Name: filepath.Base(src)}}
				if r.IntN(3) > 0 {
					it.e.Attr = vfs.AttrDir
				}
				j.markPlan(it)
				items = append(items, it)
			}
			for range r.IntN(14) {
				it := items[r.IntN(len(items))]
				switch r.IntN(5) {
				case 0, 1:
					if !it.e.IsDir() {
						continue
					}
					var es []vfs.Entry
					for _, k := range r.Perm(5)[:r.IntN(5)] {
						e := vfs.Entry{Name: names[k]}
						if r.IntN(2) == 0 {
							e.Attr = vfs.AttrDir
						}
						es = append(es, e)
						items = append(items, item{src: filepath.Join(it.src, e.Name), dst: filepath.Join(it.dst, e.Name), root: it.root, e: e})
					}
					j.markListed(it, es)
				case 2:
					j.markDst(it.src, it.top, filepath.Join(filepath.Dir(it.dst), name()))
				case 3:
					j.markMade(it)
				case 4:
					if !it.e.IsDir() {
						j.markFinished(it)
					}
				}
			}
			for _, it := range items {
				dirs = append(dirs, it.src, it.dst, filepath.Dir(it.src), filepath.Dir(it.dst))
			}
		}
		for _, dir := range append(dirs, root, filepath.VolumeName(root)+string(filepath.Separator)) {
			if r.IntN(3) == 0 {
				dir = vary(dir)
			}
			got := q.MarksOf(dir, names)
			any := false
			for i, n := range names {
				want := q.MarkOf(filepath.Join(dir, n))
				any = any || want != 0
				if got == nil && want != 0 || got != nil && got[i] != want {
					t.Fatalf("seed %d: %s in %s: %v, want %v", seed, n, dir, got, want)
				}
			}
			if !any && got != nil {
				t.Fatalf("seed %d: %s: %v, want nil", seed, dir, got)
			}
			if any {
				marked++
			} else {
				alike++
			}
		}
	}
	if marked < 1000 || alike < 1000 {
		t.Fatalf("too few cases: %d with roles, %d without", marked, alike)
	}
}

// vary is p in another case where such paths are the same.
func vary(p string) string {
	if up := strings.ToUpper(p); samePath(up, p) {
		return up
	}
	return p
}
