package job

import (
	"context"
	"fmt"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs"
)

// markJob returns a queue with one running copy of the folder C:\src with n
// files to C:\dst, listed but nothing copied; with tops the files are the
// sources themselves.
func markJob(n int, tops bool) (*Queue, *job, item, []vfs.Entry) {
	es := make([]vfs.Entry, n)
	for i := range es {
		es[i] = vfs.Entry{Name: fmt.Sprintf("File%06d.txt", i), Size: 1}
	}
	q := &Queue{dirty: make(chan struct{}, 1)}
	j := &job{q: q, spec: Spec{Kind: Copy}, ctx: context.Background()}
	q.jobs = []*job{j}
	dir := item{src: `C:\src`, dst: `C:\dst`, root: `C:\src`, top: true, e: vfs.Entry{Name: "src", Attr: vfs.AttrDir}}
	if tops {
		for _, e := range es {
			j.markPlan(item{src: `C:\src\` + e.Name, dst: `C:\dst\` + e.Name, top: true, e: e})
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
					if len(q.Pending(`C:\dst`)) != n {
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
	j.markDst(`C:\src\File000000.txt`, true, `C:\other\New.txt`)
	if got := pending(q, `C:\dst`); got != "File000001.txt:1" {
		t.Errorf("dst: %q", got)
	}
	if got := pending(q, `C:\OTHER`); got != "New.txt:1" {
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
					if q.MarksOf(`C:\dst`, names)[n-1] != Target {
						b.Fatal("not pending")
					}
				}
			})
		}
	}
}
