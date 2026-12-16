package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	gioapp "gioui.org/app"
	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// conflictJob starts a copy of a.txt onto an existing a.txt; it waits for
// the conflict to be resolved.
func conflictJob(t *testing.T) (*job.Queue, int, string) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src"), filepath.Join(root, "dst")
	os.MkdirAll(src, 0o755)
	os.MkdirAll(dst, 0o755)
	os.WriteFile(filepath.Join(src, "a.txt"), []byte("new"), 0o644)
	os.WriteFile(filepath.Join(dst, "a.txt"), []byte("old"), 0o644)
	q := job.New(job.Config{
		FS:     local.FS{},
		Volume: func(string) (platform.Volume, error) { return platform.Volume{ID: "v", Kind: platform.VolumeSSD}, nil },
	})
	t.Cleanup(func() { q.Close(5 * time.Second) })
	id := q.Add(job.Spec{Kind: job.Copy, Sources: []string{filepath.Join(src, "a.txt")}, Dest: dst})
	return q, id, dst
}

func waitQuestion(t *testing.T, q *job.Queue, id int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := questionIn(q.Snapshot(), id); ok {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("no question")
}

func TestJobViewAsksQuestion(t *testing.T) {
	q, id, dst := conflictJob(t)
	reg := &jobWindows{}
	d := &jobViewDriver{t: t, q: q, id: id, th: theme.New("")}
	d.v.reg = reg
	waitQuestion(t, q, id)
	d.frame()
	if !d.v.dlg.IsOpen() || d.v.dlg.Title != "File already exists" || !d.v.raise {
		t.Fatalf("question not asked in the window (open %v raise %v)", d.v.dlg.IsOpen(), d.v.raise)
	}
	if !d.v.dlg.AllMods {
		t.Fatal("the window's conflict dialog does not show Shift/Ctrl as \"for all\"")
	}
	d.frame() // the dialog takes the focus
	d.router.Queue(key.Event{Name: key.NameLeftArrow, State: key.Press},
		key.Event{Name: key.NameLeftArrow, State: key.Press},
		key.Event{Name: key.NameLeftArrow, State: key.Press},
		key.Event{Name: key.NameReturn, State: key.Press}) // Overwrite
	d.frame()
	d.state(job.Done)
	if data, _ := os.ReadFile(filepath.Join(dst, "a.txt")); string(data) != "new" {
		t.Fatalf("target %q, want overwritten", data)
	}
	d.frame()
	if d.v.dlg.IsOpen() {
		t.Fatal("asked again")
	}
}

func TestJobViewQuestionGoneWhenCancelled(t *testing.T) {
	q, id, _ := conflictJob(t)
	d := &jobViewDriver{t: t, q: q, id: id, th: theme.New("")}
	waitQuestion(t, q, id)
	d.frame()
	if !d.v.dlg.IsOpen() {
		t.Fatal("question not asked")
	}
	q.Cancel(id)
	d.state(job.Cancelled)
	d.frame()
	if d.v.dlg.IsOpen() {
		t.Fatal("question of a cancelled job still open")
	}
}

func TestMainHandsQuestionToJobWindow(t *testing.T) {
	d := newDriver(t)
	d.useQueue(&fakeRecycle{})
	d.u.Open(t.TempDir())
	d.settle()
	q, id, _ := conflictJob(t)
	d.u.jobs.q = q // a queue of its own, with the conflict
	waitQuestion(t, q, id)
	d.u.jobsChanged()
	d.frame()
	if !d.u.dlg.IsOpen() || d.u.jobs.asking == nil {
		t.Fatal("no question in the main window")
	}

	// A window for the job opens: the main window gives the question up.
	jw := &jobWindow{w: new(gioapp.Window), job: id}
	d.u.jw.mu.Lock()
	d.u.jw.open = append(d.u.jw.open, jw)
	d.u.jw.mu.Unlock()
	d.u.jobsChanged()
	if d.u.dlg.IsOpen() || d.u.jobs.asking != nil {
		t.Fatal("main window still asks although the job window does")
	}

	// The window closed (X): the main window asks again.
	d.u.jw.remove(jw)
	d.u.jobsChanged()
	if !d.u.dlg.IsOpen() {
		t.Fatal("question not asked again")
	}

	// The job is cancelled meanwhile: the question goes away by itself.
	q.Cancel(id)
	d.waitFor("question dropped", func() bool {
		d.u.jobsChanged()
		return !d.u.dlg.IsOpen() && d.u.jobs.asking == nil
	})
}

func TestAutoShowWaitsForQuestion(t *testing.T) {
	t0 := time.Now()
	snap := []job.Info{{ID: 1, Spec: job.Spec{Kind: job.Copy}, State: job.Running, Started: t0.Add(-5 * time.Second)}}
	shown := map[int]bool{}
	// Asked until just now: the window waits another autoShowAfter.
	quiet := map[int]time.Time{1: t0}
	if due, next := autoShowDue(snap, t0, autoShowAfter, shown, quiet); len(due) != 0 || !next.Equal(t0.Add(autoShowAfter)) || shown[1] {
		t.Fatalf("quiet job due %v next %v shown %v", due, next, shown)
	}
	if due, _ := autoShowDue(snap, t0.Add(autoShowAfter), autoShowAfter, shown, quiet); len(due) != 1 {
		t.Fatalf("due %v a second after the answer", due)
	}
}

func TestNoWindowWhileMainAsks(t *testing.T) {
	d := newDriver(t)
	var opened []int
	d.u.onShowJob = func(id int, auto bool) { opened = append(opened, id) }
	d.useQueue(&fakeRecycle{})
	d.u.Open(t.TempDir())
	d.settle()
	q, id, dst := conflictJob(t)
	d.u.jobs.q = q
	waitQuestion(t, q, id)
	d.u.jobsChanged()
	time.Sleep(autoShowAfter + 100*time.Millisecond)
	d.frame()
	d.frame()
	if len(opened) != 0 || !d.u.dlg.IsOpen() {
		t.Fatalf("window opened %v while the main window asks (dialog %v)", opened, d.u.dlg.IsOpen())
	}
	// Overwrite: the job ends at once, so no window comes afterwards either.
	d.frame()
	for range 3 {
		d.key(key.NameLeftArrow, 0)
	}
	d.key(key.NameReturn, 0)
	d.waitFor("job done", func() bool { return q.Active() == 0 })
	d.frame()
	if data, _ := os.ReadFile(filepath.Join(dst, "a.txt")); string(data) != "new" {
		t.Fatalf("target %q", data)
	}
	if len(opened) != 0 {
		t.Fatalf("window opened %v for an ended job", opened)
	}
}
