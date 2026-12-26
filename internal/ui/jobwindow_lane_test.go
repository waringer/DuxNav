package ui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	gioapp "gioui.org/app"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/vfs"
)

// statHeldFS is heldFS that also holds the check of the source b.txt.
type statHeldFS struct {
	heldFS
	stat chan struct{}
}

func (f *statHeldFS) Stat(dir, name string) (vfs.Entry, error) {
	if name == "b.txt" {
		<-f.stat
	}
	return f.heldFS.Stat(dir, name)
}

// TestAutoOpenWaitsForLane: a copy whose sources are still being checked when
// its window is due gets none if it then waits behind a shown job.
func TestAutoOpenWaitsForLane(t *testing.T) {
	for _, c := range []struct {
		auto string
		hold time.Duration // how long the check of the second job takes
	}{
		{app.AutoOpen1s, 1200 * time.Millisecond},
		{app.AutoOpenNow, 100 * time.Millisecond},
	} {
		t.Run(c.auto, func(t *testing.T) {
			d := newDriver(t)
			u := d.u
			u.settings.Jobs.AutoOpen = c.auto
			var opened []int
			u.onShowJob = func(id int, _ bool) {
				opened = append(opened, id)
				u.jw.open = append(u.jw.open, &jobWindow{w: new(gioapp.Window), job: id, lane: jobInfo(u.jobs.q, id).Lane})
			}
			fs := &statHeldFS{heldFS: heldFS{open: make(chan struct{})}, stat: make(chan struct{})}
			d.useQueueFS(&fakeRecycle{}, fs)
			root := t.TempDir()
			u.Open(root)
			d.settle()
			dst := filepath.Join(root, "dst")
			if err := os.Mkdir(dst, 0o755); err != nil {
				t.Fatal(err)
			}
			add := func(name string) int {
				f := filepath.Join(root, name)
				if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
					t.Fatal(err)
				}
				return u.addJob(job.Spec{Kind: job.Copy, Sources: []string{f}, Dest: dst}, jobFollow{})
			}
			a := add("a.txt")
			d.waitFor("window of the first job", func() bool { return slices.Equal(opened, []int{a}) })
			b := add("b.txt")
			for end := time.Now().Add(c.hold); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
				d.frame()
			}
			if len(opened) != 1 {
				t.Errorf("opened %v while the sources of job %d are checked", opened, b)
			}
			close(fs.stat)
			d.waitFor("second job in the queue", func() bool { return jobInfo(u.jobs.q, b).Queued == 1 })
			d.frame()
			d.frame()
			if !slices.Equal(opened, []int{a}) {
				t.Errorf("opened %v, want only the window of job %d", opened, a)
			}
			u.jw.open = nil
			u.jobs.q.CancelAll()
		})
	}
}

// TestAutoShowDueLane: a job without a known drive is due once it runs or
// joins a queue, at the latest after autoOpenLaneWait.
func TestAutoShowDueLane(t *testing.T) {
	t0 := time.Now()
	i := job.Info{ID: 1, Spec: job.Spec{Kind: job.Copy}, State: job.Waiting, Started: t0}
	due := func(i job.Info, at, after time.Duration) (bool, time.Duration) {
		ids, next := autoShowDue([]job.Info{i}, t0.Add(at), after, map[int]bool{}, nil)
		if next.IsZero() {
			return len(ids) == 1, 0
		}
		return len(ids) == 1, next.Sub(t0)
	}
	if ok, next := due(i, 2*time.Second, time.Second); ok || next != autoOpenLaneWait {
		t.Errorf("checking for 2 s: due %v, next %v", ok, next)
	}
	if ok, _ := due(i, autoOpenLaneWait, time.Second); !ok {
		t.Error("not due after the limit")
	}
	if ok, next := due(i, autoOpenLaneWait, 10*time.Second); ok || next != 10*time.Second {
		t.Errorf("after 10 s: due %v, next %v", ok, next)
	}
	queued, running := i, i
	queued.Lane, running.State = "v", job.Running
	for _, i := range []job.Info{queued, running} {
		if ok, _ := due(i, time.Second, time.Second); !ok {
			t.Errorf("%v on %q: not due after 1 s", i.State, i.Lane)
		}
	}
}
