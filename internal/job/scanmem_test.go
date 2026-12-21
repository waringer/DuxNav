package job

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// madeUpFS lists a tree that is not on the disk: 100 × 100 folders with 100
// files each. list is called with every listing.
type madeUpFS struct {
	local.FS
	root string
	list func()
}

func (f *madeUpFS) List(_ context.Context, dir string, emit func([]vfs.Entry)) error {
	f.list()
	depth := strings.Count(strings.TrimPrefix(dir, f.root), string(filepath.Separator))
	entries := make([]vfs.Entry, 100)
	for i := range entries {
		e := vfs.Entry{Name: fmt.Sprintf("Component %03d", i), ModTime: 1, Created: 1, Attr: vfs.AttrDir}
		if depth == 2 {
			e.Name, e.Size, e.Attr = fmt.Sprintf("IMG_20260819_%06d.jpeg", i), 4096, 0
		}
		entries[i] = e
	}
	emit(entries)
	return nil
}

// BenchmarkScanMemory measures what a scan of 1 million files that runs far
// ahead of the work holds in memory: the queue alone (delete, copy) and with
// the marks of a copy. B/entry is what is live at the end, peak-MB the most
// heap in use on the way, garbage included.
func BenchmarkScanMemory(b *testing.B) {
	root := filepath.FromSlash("/Users/someone/Documents/Projects/Archive")
	dst := filepath.FromSlash("/Backup/2026/Documents/Projects/Archive")
	for _, c := range []struct {
		name, dst string
		marks     bool
	}{{"delete", "", false}, {"copy", dst, false}, {"copy+marks", dst, true}} {
		b.Run(c.name, func(b *testing.B) {
			var live, peak float64
			for range b.N {
				var ms runtime.MemStats
				runtime.GC()
				runtime.ReadMemStats(&ms)
				before, most := ms.HeapAlloc, uint64(0)
				fsys := &madeUpFS{root: root, list: func() {
					runtime.ReadMemStats(&ms)
					most = max(most, ms.HeapInuse)
				}}
				ctx, cancel := context.WithCancel(context.Background())
				j := &job{q: &Queue{cfg: Config{FS: fsys}, dirty: make(chan struct{}, 1)}, ctx: ctx, started: time.Now()}
				top := item{src: root, dst: c.dst, root: root, top: true, e: vfs.Entry{Name: "Archive", Attr: vfs.AttrDir}}
				if c.marks {
					j.markPlan(top)
				}
				var kept keeper
				q := newItemQueue()
				j.scan([]item{top}, q, true, &kept)
				if q.n != 1+100+100*100+1000*1000 {
					b.Fatalf("%d items", q.n)
				}
				runtime.GC()
				runtime.ReadMemStats(&ms)
				live += float64(ms.HeapAlloc-before) / float64(q.n)
				peak += float64(most) / (1 << 20)
				runtime.KeepAlive(q)
				runtime.KeepAlive(j)
				cancel()
			}
			b.ReportMetric(live/float64(b.N), "B/entry")
			b.ReportMetric(peak/float64(b.N), "peak-MB")
		})
	}
}
