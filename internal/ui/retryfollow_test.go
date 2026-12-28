package ui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/job"
)

// badMoveFS is badFS that also fails moving the names in bad.
type badMoveFS struct{ badFS }

func (f *badMoveFS) Rename(from, to string) error {
	f.mu.Lock()
	bad := f.bad[filepath.Base(from)]
	f.mu.Unlock()
	if bad {
		return os.ErrPermission
	}
	return f.badFS.Rename(from, to)
}

// retryDriver pastes a.txt, b.txt and c.txt into the empty folder of the
// lister l; those in fsys.bad fail.
type retryDriver struct {
	*uiDriver
	fsys *badMoveFS
	clip *fakeClip
	src  string
	l    *app.Lister
}

func newRetryDriver(t *testing.T, bad ...string) *retryDriver {
	d := &retryDriver{uiDriver: newFileDriver(t), clip: testClip(t), src: t.TempDir()}
	d.fsys = &badMoveFS{badFS{bad: map[string]bool{}}}
	for _, n := range bad {
		d.fsys.bad[n] = true
	}
	d.useQueueFS(&fakeRecycle{}, d.fsys)
	d.u.onShowJob = func(int, bool) {}
	for _, n := range []string{"a.txt", "b.txt", "c.txt"} {
		if err := os.WriteFile(filepath.Join(d.src, n), []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d.l = d.u.lister()
	return d
}

// paste pastes the files and those of more, and waits for the first
// question of the job, whose ID it returns.
func (d *retryDriver) paste(cut bool, more ...string) int {
	d.t.Helper()
	files := []string{filepath.Join(d.src, "a.txt"), filepath.Join(d.src, "b.txt"), filepath.Join(d.src, "c.txt")}
	d.clip.WriteFiles(append(files, more...), cut)
	d.u.paste(d.l, d.l.Path)
	id := 0
	d.waitFor("the job", func() bool { id = d.u.jobs.q.LastID(); return id != 0 })
	d.question(id)
	return id
}

// poll waits for cond of job id without a frame: the UI goroutine is busy
// and hears of nothing.
func (d *retryDriver) poll(what string, id int, cond func(job.Info) bool) {
	d.t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if cond(jobInfo(d.u.jobs.q, id)) {
			return
		}
	}
	d.t.Fatalf("timeout waiting for %s of job %d", what, id)
}

func (d *retryDriver) question(id int) {
	d.t.Helper()
	d.poll("the question", id, func(i job.Info) bool { return i.Failure != nil })
}

func (d *retryDriver) ended(id int) {
	d.t.Helper()
	d.poll("the end", id, func(i job.Info) bool { return i.State.Finished() })
}

// skip skips the failure job id asks about, without a frame.
func (d *retryDriver) skip(id int) {
	d.t.Helper()
	d.u.jobs.q.Answer(id, job.SkipError)
}

// finish lets the UI goroutine hear of the end of job id.
func (d *retryDriver) finish(id int) {
	d.t.Helper()
	d.waitFor("jobDone", func() bool {
		return slices.ContainsFunc(d.uiDriver.ended, func(i job.Info) bool { return i.ID == id })
	})
}

func (d *retryDriver) retry(id int) int {
	d.t.Helper()
	if !d.u.jw.retry(id, d.u.jobs.q) {
		d.t.Fatal("nothing to retry")
	}
	return d.u.jobs.q.LastID()
}

func (d *retryDriver) selected(names ...string) {
	d.t.Helper()
	d.waitFor("the selection", func() bool {
		got := d.l.SelectedNames()
		slices.Sort(got)
		return slices.Equal(got, names)
	})
}

// clipCleared checks whether the clipboard is empty once its queue is.
func (d *retryDriver) clipCleared(want bool) {
	d.t.Helper()
	done := make(chan struct{})
	clipJobs.add(&clipCall{run: func() func(bool) { close(done); return nil }})
	<-done
	if got := !d.clip.Available().Files; got != want {
		d.t.Fatalf("clipboard empty: %v, want %v", got, want)
	}
}

// noFollow checks that nothing is kept for jobs that are gone.
func (d *retryDriver) noFollow() {
	d.t.Helper()
	if n := len(d.u.jobs.follow); n != 0 {
		d.t.Fatalf("%d follows left", n)
	}
}

// TestRetrySelects: a retry selects what it brought.
func TestRetrySelects(t *testing.T) {
	d := newRetryDriver(t, "b.txt")
	id := d.paste(false)
	d.skip(id)
	d.finish(id)
	d.selected("a.txt", "c.txt")
	d.fsys.fix("b.txt")
	next := d.retry(id)
	d.finish(next)
	d.selected("b.txt")
	d.noFollow()
}

// TestRetryElsewhere: a retry leaves a tab alone that went elsewhere.
func TestRetryElsewhere(t *testing.T) {
	d := newRetryDriver(t, "b.txt")
	id := d.paste(false)
	d.skip(id)
	d.finish(id)
	d.selected("a.txt", "c.txt")
	d.l.Navigate(d.src)
	d.settle()
	d.l.SelectWhenAppears([]string{"a.txt"})
	d.selected("a.txt")
	d.fsys.fix("b.txt")
	d.finish(d.retry(id))
	d.frames(100 * time.Millisecond)
	d.selected("a.txt")
}

// TestRetryCut: once everything cut has moved, the clipboard is emptied,
// also after several retries; not if something stays behind for good.
func TestRetryCut(t *testing.T) {
	t.Run("once", func(t *testing.T) {
		d := newRetryDriver(t, "b.txt")
		id := d.paste(true)
		d.skip(id)
		d.finish(id)
		d.clipCleared(false)
		d.fsys.fix("b.txt")
		d.finish(d.retry(id))
		d.clipCleared(true)
		d.noFollow()
	})
	t.Run("twice", func(t *testing.T) {
		d := newRetryDriver(t, "b.txt")
		id := d.paste(true)
		d.skip(id)
		d.finish(id)
		next := d.retry(id)
		d.question(next)
		d.skip(next)
		d.finish(next)
		d.clipCleared(false)
		d.fsys.fix("b.txt")
		d.finish(d.retry(next))
		d.clipCleared(true)
		d.selected("b.txt")
		d.noFollow()
	})
	t.Run("not repeatable", func(t *testing.T) {
		d := newRetryDriver(t, "b.txt")
		id := d.paste(true, d.l.Path) // the folder into itself
		d.skip(id)
		d.poll("the other error", id, func(i job.Info) bool {
			if i.Failure != nil {
				d.skip(id)
			}
			return i.State.Finished()
		})
		d.finish(id)
		d.fsys.fix("b.txt")
		d.finish(d.retry(id))
		d.selected("b.txt")
		d.clipCleared(false)
	})
	t.Run("cancelled", func(t *testing.T) {
		d := newRetryDriver(t, "a.txt", "b.txt")
		id := d.paste(true)
		d.skip(id)
		d.poll("the next question", id, func(i job.Info) bool { return i.Failure != nil && len(i.Errors) == 1 })
		d.u.jobs.q.Cancel(id)
		d.finish(id)
		d.fsys.fix("a.txt")
		d.finish(d.retry(id))
		d.selected("a.txt")
		d.clipCleared(false)
	})
	t.Run("other content", func(t *testing.T) {
		d := newRetryDriver(t, "b.txt")
		id := d.paste(true)
		d.skip(id)
		d.finish(id)
		d.clip.WriteFiles([]string{filepath.Join(d.src, "x.txt")}, true)
		d.fsys.fix("b.txt")
		d.finish(d.retry(id))
		d.clipCleared(false)
	})
}

// TestRetryBeforeDone: the retry of a job window ends before the UI
// goroutine hears of the first job.
func TestRetryBeforeDone(t *testing.T) {
	d := newRetryDriver(t, "b.txt")
	id := d.paste(true)
	d.skip(id)
	d.ended(id)
	d.fsys.fix("b.txt")
	next := d.retry(id)
	d.ended(next)
	d.finish(next)
	d.selected("b.txt")
	d.clipCleared(true)
	d.noFollow()
}

// TestRetryAsksInTab: a retry without a window asks in the tab of the first
// job, not in the main window.
func TestRetryAsksInTab(t *testing.T) {
	d := newRetryDriver(t, "b.txt")
	id := d.paste(false)
	d.skip(id)
	d.finish(id)
	next := d.retry(id)
	d.question(next)
	d.tabDialogIs("Cannot copy")
	if d.u.dlg.IsOpen() {
		t.Fatal("the window asks")
	}
	d.skip(next)
	d.finish(next)
	// Its window closed: nothing is kept for a further retry.
	d.u.forgetJob(next)
	d.noFollow()
}

// TestRetryNoSequence: what waited for the first job does not wait for or
// hear of a retry.
func TestRetryNoSequence(t *testing.T) {
	f := jobFollow{l: &app.Lister{}, dir: "d", cut: true, cutSeq: 3, windowAsks: true, undo: true,
		seq: &cmdSeq{}, renameFrom: "a", enter: "e", folders: []string{"x"}}
	r := f.forRetry()
	if r.l != f.l || r.dir != "d" || !r.cut || r.cutSeq != 3 || !r.windowAsks || !r.undo || !r.ended {
		t.Errorf("lost: %+v", r)
	}
	if r.seq != nil || r.renameFrom != "" || r.enter != "" || r.folders != nil {
		t.Errorf("kept: %+v", r)
	}
}
