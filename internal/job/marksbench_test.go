package job

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs"
)

// The folders of markJob.
var markSrc, markDst = testtemp.Path(`C:\src`), testtemp.Path(`C:\dst`)

// markJob returns a queue with one running copy of the folder markSrc with n
// files to markDst, listed but nothing copied; with tops the files are the
// sources themselves.
func markJob(n int, tops bool) (*Queue, *job, item, []vfs.Entry) {
	es := make([]vfs.Entry, n)
	for i := range es {
		es[i] = vfs.Entry{Name: fmt.Sprintf("File%06d.txt", i), Size: 1}
	}
	q := &Queue{dirty: make(chan struct{}, 1)}
	j := &job{q: q, spec: Spec{Kind: Copy}, ctx: context.Background()}
	q.jobs = []*job{j}
	dir := item{src: markSrc, dst: markDst, root: markSrc, top: true, e: vfs.Entry{Name: "src", Attr: vfs.AttrDir}}
	if tops {
		for _, e := range es {
			j.markPlan(item{src: filepath.Join(markSrc, e.Name), dst: filepath.Join(markDst, e.Name), top: true, e: e})
		}
	} else {
		j.markPlan(dir)
		j.markListed(dir, es)
	}
	return q, j, dir, es
}

// BenchmarkPending measures Pending, which holds the lock of the job.
func BenchmarkPending(b *testing.B) {
	for _, tops := range []bool{false, true} {
		for _, n := range []int{10_000, 100_000} {
			q, _, _, _ := markJob(n, tops)
			b.Run(fmt.Sprintf("tops=%v/%d", tops, n), func(b *testing.B) {
				for b.Loop() {
					if len(q.Pending(markDst)) != n {
						b.Fatal("entries missing")
					}
				}
			})
		}
	}
}

// BenchmarkMarkListed measures recording a listed folder.
func BenchmarkMarkListed(b *testing.B) {
	for _, n := range []int{10_000, 100_000} {
		_, j, dir, es := markJob(n, false)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			for b.Loop() {
				j.markListed(dir, es)
			}
		})
	}
}

// TestPendingRenamedTop: a source whose target changed (Keep both) is
// pending in the folder and with the name it really gets.
func TestPendingRenamedTop(t *testing.T) {
	q, j, _, _ := markJob(2, true)
	j.markDst(filepath.Join(markSrc, "File000000.txt"), true, testtemp.Path(`C:\other\New.txt`))
	if got := pending(q, markDst); got != "File000001.txt:1" {
		t.Errorf("dst: %q", got)
	}
	other := testtemp.Path(`C:\other`)
	if winpath.Same("a", "A") {
		other = testtemp.Path(`C:\OTHER`)
	}
	if got := pending(q, other); got != "New.txt:1" {
		t.Errorf("other: %q", got)
	}
}

// BenchmarkMarksOf measures asking for all entries of the target folder,
// which are all pending.
func BenchmarkMarksOf(b *testing.B) {
	for _, tops := range []bool{false, true} {
		for _, n := range []int{10_000, 100_000} {
			q, _, _, es := markJob(n, tops)
			names := make([]string, n)
			for i, e := range es {
				names[i] = e.Name
			}
			b.Run(fmt.Sprintf("tops=%v/%d", tops, n), func(b *testing.B) {
				for b.Loop() {
					if q.MarksOf(markDst, names)[n-1] != Target {
						b.Fatal("not pending")
					}
				}
			})
		}
	}
}
