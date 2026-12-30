package ui

import (
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

func TestAutoShowDue(t *testing.T) {
	t0 := time.Now()
	info := func(id int, k job.Kind, st job.State, age time.Duration) job.Info {
		return job.Info{ID: id, Spec: job.Spec{Kind: k}, State: st, Started: t0.Add(-age)}
	}
	shown := map[int]bool{}

	// Short kinds never get a window; young jobs schedule the next frame.
	snap := []job.Info{
		info(1, job.Rename, job.Running, 5*time.Second),
		info(2, job.Mkdir, job.Running, 5*time.Second),
		info(3, job.Copy, job.Running, 300*time.Millisecond),
		info(4, job.Delete, job.Waiting, 600*time.Millisecond),
		info(5, job.Move, job.Done, 5*time.Second),
	}
	due, next := autoShowDue(snap, t0, autoShowAfter, shown, nil)
	if len(due) != 0 {
		t.Fatalf("due %v for short or young jobs", due)
	}
	if want := t0.Add(400 * time.Millisecond); !next.Equal(want) {
		t.Fatalf("next = %v, want %v", next.Sub(t0), want.Sub(t0))
	}

	// After a second the copy and the waiting delete are due, once.
	due, next = autoShowDue(snap, t0.Add(time.Second), autoShowAfter, shown, nil)
	if !slices.Equal(due, []int{3, 4}) || !next.IsZero() {
		t.Fatalf("due %v next %v", due, next)
	}
	if due, _ = autoShowDue(snap, t0.Add(2*time.Second), autoShowAfter, shown, nil); len(due) != 0 {
		t.Fatalf("due again (window closed by the user): %v", due)
	}

	// A new long job is due; gone jobs are forgotten.
	snap = []job.Info{info(6, job.Recycle, job.Running, 2*time.Second)}
	if due, _ = autoShowDue(snap, t0, autoShowAfter, shown, nil); !slices.Equal(due, []int{6}) {
		t.Fatalf("due %v for a new job", due)
	}
	if len(shown) != 1 || !shown[6] {
		t.Fatalf("shown = %v", shown)
	}
}

func TestSuccessorAndQueued(t *testing.T) {
	snap := []job.Info{
		{ID: 1, Lane: "d", State: job.Done},
		{ID: 2, Lane: "d", State: job.Waiting, Queued: 2},
		{ID: 3, Lane: "d", State: job.Running},
		{ID: 4, Lane: "e", State: job.Running},
		{ID: 5, Lane: "d", State: job.Waiting, Queued: 1}, // moved before 2
		{ID: 6, State: job.Running},
		{ID: 7, Lane: "d", State: job.Waiting}, // not on the waiting list yet
	}
	none := func(int) bool { return false }
	if id, ok := successor(snap, "d", none); !ok || id != 3 {
		t.Fatalf("successor %d %v, want the running job 3", id, ok)
	}
	if id, ok := successor(snap, "d", func(id int) bool { return id == 3 }); !ok || id != 5 {
		t.Fatalf("successor %d %v, want the first waiting job 5", id, ok)
	}
	if _, ok := successor(snap, "f", none); ok {
		t.Fatal("successor from another lane")
	}
	if _, ok := successor(snap, "", none); ok {
		t.Fatal("successor without a lane")
	}
	got := queued(snap, snap[2])
	if len(got) != 3 || got[0].ID != 5 || got[1].ID != 2 || got[2].ID != 7 {
		t.Fatalf("queued %v", got)
	}
	if got := queued(snap, snap[5]); got != nil {
		t.Fatalf("queued without a lane: %v", got)
	}
}

func TestJobWindowsSync(t *testing.T) {
	failedErrs := []job.Error{{Path: "x"}}
	r := &jobWindows{}
	a := &jobWindow{job: 1, lane: "d"} // its job fails, 2 waits behind it
	b := &jobWindow{job: 3, lane: "e"} // its job ends cleanly, 4 waits behind it
	c := &jobWindow{job: 5, lane: "f"} // its job ends cleanly, nothing follows
	r.open = []*jobWindow{a, b, c}
	snap := []job.Info{
		{ID: 1, Lane: "d", State: job.Done, Errors: failedErrs},
		{ID: 2, Lane: "d", State: job.Waiting},
		{ID: 3, Lane: "e", State: job.Done},
		{ID: 4, Lane: "e", State: job.Running},
		{ID: 5, Lane: "f", State: job.Done},
	}
	closing, open := r.sync(snap, 5)
	if a.job != 1 || a.lane != "" || a.closing {
		t.Errorf("window of the failed job: job %d lane %q closing %v", a.job, a.lane, a.closing)
	}
	if len(open) != 1 || open[0].ID != 2 {
		t.Errorf("open %v, want the next job of lane d", open)
	}
	if b.job != 4 || b.closing {
		t.Errorf("window of lane e: job %d closing %v, want handed over to 4", b.job, b.closing)
	}
	if len(closing) != 1 || closing[0] != c || !c.closing {
		t.Errorf("closing %v", closing)
	}
	if r.laneShown("d") {
		t.Error("lane d still shown by the window of the failed job")
	}

	// Once the next job has a window, a later sync opens nothing more.
	r.open = append(r.open, &jobWindow{job: 2, lane: "d"})
	if _, open = r.sync(snap, 5); len(open) != 0 {
		t.Errorf("opened again: %v", open)
	}
	// The failed job forgotten (window closed elsewhere): its window closes.
	if closing, _ = r.sync(snap[1:], 5); len(closing) != 1 || closing[0] != a {
		t.Errorf("closing %v, want the window of the forgotten job", closing)
	}
}

func TestJobViewErrors(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "a.txt"), []byte("a"), 0o644)
	dst := filepath.Join(root, "b")
	os.Mkdir(dst, 0o755)
	q := job.New(job.Config{
		FS:     &badFS{bad: map[string]bool{"a.txt": true}},
		Volume: func(string) (platform.Volume, error) { return platform.Volume{ID: "v", Kind: platform.VolumeSSD}, nil },
	})
	t.Cleanup(func() { q.Close(5 * time.Second) })
	id := q.Add(job.Spec{Kind: job.Copy, Sources: []string{filepath.Join(root, "a.txt")}, Dest: dst})
	d := &jobViewDriver{t: t, q: q, id: id, th: theme.New("")}
	d.state(job.Done)
	d.frame()
	if d.v.tab != tabErrors {
		t.Fatalf("tab %d, want the errors", d.v.tab)
	}
	// The user may go back to Progress; the errors do not come up again.
	d.click(f32.Pt(20, float32(d.th.BarHeight)/2))
	d.frame()
	if d.v.tab != tabProgress {
		t.Fatalf("tab %d, want Progress", d.v.tab)
	}
	// Close sits where Abort was.
	y := float32(jobViewH) - 8 - float32(d.th.BarHeight)/2
	d.click(f32.Pt(jobViewW-8-45, y))
	if !d.v.closed {
		t.Fatal("Close not clicked")
	}
}

func TestJobViewRetry(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "a.txt"), []byte("a"), 0o644)
	dst := filepath.Join(root, "b")
	os.Mkdir(dst, 0o755)
	fsys := &badFS{bad: map[string]bool{"a.txt": true}}
	q := job.New(job.Config{
		FS:     fsys,
		Volume: func(string) (platform.Volume, error) { return platform.Volume{ID: "v", Kind: platform.VolumeSSD}, nil },
	})
	t.Cleanup(func() { q.Close(5 * time.Second) })
	id := q.Add(job.Spec{Kind: job.Copy, Sources: []string{filepath.Join(root, "a.txt")}, Dest: dst})
	d := &jobViewDriver{t: t, q: q, id: id, th: theme.New("")}
	d.state(job.Done)
	d.frame()
	// Retry failed sits where Skip was.
	y := float32(jobViewH) - 8 - float32(d.th.BarHeight)/2
	d.click(f32.Pt(8+20, y))
	if !d.v.retry {
		t.Fatal("Retry failed not clicked")
	}
	last, old := q.LastID(), q.Snapshot() // taken before the retry: sync must not close the window
	r := &jobWindows{}
	jw := &jobWindow{job: id, lane: "v"}
	r.open = []*jobWindow{jw}
	fsys.fix("a.txt")
	if !r.retry(id, q) {
		t.Fatal("nothing retried")
	}
	if jw.job == id || jw.lane != "" {
		t.Fatalf("window bound to job %d lane %q", jw.job, jw.lane)
	}
	if closing, _ := r.sync(old, last); len(closing) != 0 || jw.closing {
		t.Fatal("a snapshot older than the new job closed its window")
	}
	for _, i := range q.Snapshot() {
		if i.ID == id {
			t.Fatal("the retried job is still there")
		}
	}
	d.id = jw.job
	d.state(job.Done)
	if _, err := os.Stat(filepath.Join(dst, "a.txt")); err != nil {
		t.Fatalf("not copied on retry: %v", err)
	}
	if r.retry(jw.job, q) {
		t.Fatal("retried a job without errors")
	}
	// The retried job gone (cancelled, forgotten): even an empty snapshot
	// closes its window.
	q.Forget(jw.job)
	last = q.LastID()
	if closing, _ := r.sync(q.Snapshot(), last); len(closing) != 1 || closing[0] != jw {
		t.Fatal("the window of the vanished retry job stays open")
	}
}

func TestErrorNote(t *testing.T) {
	redo := &job.Item{Src: "x"}
	for e, want := range map[*job.Error]string{
		{Redo: redo}:              "",
		{Redo: redo, Asked: true}: " (skipped)",
		{}:                        " (cannot retry)",
		{Asked: true}:             " (skipped, cannot retry)",
	} {
		if got := errorNote(*e); got != want {
			t.Errorf("errorNote(%+v) = %q, want %q", *e, got, want)
		}
	}
}

func TestJobTexts(t *testing.T) {
	copying := job.Spec{Kind: job.Copy, Sources: []string{`C:\a\x.txt`}, Dest: `D:\b`}
	if s := jobTitle(job.Info{Spec: copying, State: job.Paused, Paused: true, Bytes: 100, BytesDone: 2}); s != "PAUSED: (2%) Copying – DuxNav" {
		t.Errorf("title %q", s)
	}
	if s := jobTitle(job.Info{Spec: copying, State: job.Running, Conflict: &job.Conflict{}}); !strings.HasPrefix(s, "QUESTION: ") {
		t.Errorf("title with a question %q", s)
	}
	if s := jobStateLine(job.Info{State: job.Running, Failure: &job.Failure{}}); !strings.Contains(s, "answer") {
		t.Errorf("failure state %q", s)
	}
	if from, to := jobFromTo(copying); from != `C:\a\x.txt` || to != `D:\b` {
		t.Errorf("from %q to %q", from, to)
	}
	if from, to := jobFromTo(job.Spec{Sources: []string{`C:\a\x`, `C:\a\y`}}); from != `2 items in C:\a` || to != "" {
		t.Errorf("from %q to %q", from, to)
	}
	ungrant, _ := job.UndoSpec([]job.UndoStep{{Op: job.UndoGrant, To: `C:\a`}})
	if from, to := jobFromTo(ungrant); from != `C:\a` || to != "" {
		t.Errorf("from %q to %q", from, to)
	}
	if s := jobTimes(job.Info{State: job.Running, Running: time.Unix(100, 0), Bytes: 1000, BytesDone: 400, Rate: 10}, time.Unix(131, 0)); s != "00:31 elapsed     01:00 remaining" {
		t.Errorf("times %q", s)
	}
	snap := []job.Info{
		{State: job.Running, Bytes: 1000, BytesDone: 250, Rate: 100},
		{State: job.Running, Bytes: 1000, BytesDone: 750, Rate: 100},
		{State: job.Done, Bytes: 5000},
	}
	if s := summarize(snap); s != "2 jobs · 50 % · 200 B/s" {
		t.Errorf("summary %q", s)
	}
	bad := job.Info{Spec: copying, State: job.Done, Errors: []job.Error{{Path: "x"}, {Path: "y"}},
		Running: time.Unix(100, 0), Ended: time.Unix(110, 0)}
	if s := summarize(append(snap, bad)); s != "2 jobs · 50 % · 200 B/s · 1 failed" {
		t.Errorf("summary with a failed job %q", s)
	}
	if s := summarize([]job.Info{bad}); s != "1 failed" {
		t.Errorf("summary of a failed job alone %q", s)
	}
	if s := jobTitle(bad); s != "ERRORS: Copying – DuxNav" {
		t.Errorf("title of a failed job %q", s)
	}
	if s := jobStateLine(bad); s != "Finished with 2 errors" {
		t.Errorf("state of a failed job %q", s)
	}
	bad.State = job.Cancelled
	if s := jobStateLine(bad); s != "Cancelled · 2 errors" {
		t.Errorf("state of a cancelled job %q", s)
	}
	if s := jobTimes(bad, time.Unix(500, 0)); s != "00:10 elapsed" {
		t.Errorf("times of an ended job %q", s)
	}
	busy := job.Info{State: job.Running, Running: time.Unix(100, 0), Bytes: 1000, BytesDone: 400, Rate: 10, DriveBusy: true}
	if s := jobStateLine(busy); !strings.Contains(s, "drive") {
		t.Errorf("state of a job waiting for a drive %q", s)
	}
	if s := jobTimes(busy, time.Unix(131, 0)); s != "00:31 elapsed" {
		t.Errorf("times of a job waiting for a drive %q", s)
	}
	slow := job.Info{State: job.Running, SystemBusy: true}
	if s := jobStateLine(slow); s != "Waiting for Windows…" {
		t.Errorf("state of a job waiting for the system %q", s)
	}
	slow.Cancelling = true
	if s := jobStateLine(slow); s != "Cancelling…" {
		t.Errorf("state of a job cancelled meanwhile %q", s)
	}
	gone := job.Info{State: job.Running, Spec: job.Spec{Kind: job.Copy}, Running: time.Unix(100, 0), Bytes: 1000, BytesDone: 400, Rate: 10,
		CurrentSize: 1000, Cancelling: true}
	if s := jobStateLine(gone); s != "Cancelling…" {
		t.Errorf("state of a cancelling job %q", s)
	}
	if s := jobTitle(gone); !strings.HasPrefix(s, "CANCELLING: ") {
		t.Errorf("title of a cancelling job %q", s)
	}
	if s := jobTimes(gone, time.Unix(131, 0)); s != "00:31 elapsed" || canSkip(gone) {
		t.Errorf("cancelling job: times %q, skip %v", s, canSkip(gone))
	}
	for d, want := range map[time.Duration]string{
		31 * time.Second:                          "00:31",
		356 * time.Second:                         "05:56",
		time.Hour + 2*time.Minute + 3*time.Second: "1:02:03",
	} {
		if got := formatClock(d); got != want {
			t.Errorf("formatClock(%v) = %q, want %q", d, got, want)
		}
	}
}

// jobViewDriver renders a jobView of one job through a real input router.
type jobViewDriver struct {
	t      *testing.T
	v      jobView
	q      *job.Queue
	id     int
	th     *theme.Theme
	router input.Router
	ops    op.Ops
}

const jobViewW, jobViewH = 600, 400

func (d *jobViewDriver) frame() {
	d.ops.Reset()
	gtx := layout.Context{
		Ops:         &d.ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(jobViewW, jobViewH)),
		Now:         time.Now(),
		Source:      d.router.Source(),
	}
	snap := d.q.Snapshot()
	k := slices.IndexFunc(snap, func(i job.Info) bool { return i.ID == d.id })
	if k < 0 {
		d.t.Fatalf("job %d gone", d.id)
	}
	d.v.Layout(gtx, d.th, d.q, snap[k], queued(snap, snap[k]))
	d.router.Frame(gtx.Ops)
}

func (d *jobViewDriver) click(p f32.Point) {
	d.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p},
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p},
	)
	d.frame()
}

// state waits until the job reaches want.
func (d *jobViewDriver) state(want job.State) {
	d.t.Helper()
	d.stateOf(d.id, want)
}

// stateOf waits until job id is in state want: a cancel, for one, takes
// effect in the job's goroutine.
func (d *jobViewDriver) stateOf(id int, want job.State) {
	d.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		for _, i := range d.q.Snapshot() {
			if i.ID == id && i.State == want {
				return
			}
		}
		if time.Now().After(deadline) {
			d.t.Fatalf("job %d did not become %v", id, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// newBlockedJob starts a recycle job that runs until it is cancelled.
func newBlockedJob(t *testing.T) (*job.Queue, int) {
	rec := &fakeRecycle{block: true}
	q := job.New(job.Config{
		FS:      local.FS{},
		Volume:  func(string) (platform.Volume, error) { return platform.Volume{ID: "v", Kind: platform.VolumeSSD}, nil },
		Recycle: rec.recycle,
	})
	t.Cleanup(func() { q.Close(5 * time.Second) })
	f := filepath.Join(t.TempDir(), "x.txt")
	os.WriteFile(f, []byte("x"), 0o644)
	return q, q.Add(job.Spec{Kind: job.Recycle, Sources: []string{f}})
}

func TestJobViewButtonsAndTabs(t *testing.T) {
	q, id := newBlockedJob(t)
	d := &jobViewDriver{t: t, q: q, id: id, th: theme.New("")}
	d.state(job.Running)
	d.frame()
	d.frame()

	// Buttons at the bottom: margin 8, height BarHeight, width 90.
	th := d.th
	y := float32(jobViewH) - 8 - float32(th.BarHeight)/2
	pause := f32.Pt(8+90+8+45, y) // right of Skip
	abort := f32.Pt(jobViewW-8-45, y)

	d.click(pause)
	d.state(job.Paused)
	d.frame()
	d.click(pause) // now "Resume"
	d.state(job.Running)
	d.frame()

	// The second tab is right of "Progress".
	d.click(f32.Pt(120, float32(th.BarHeight)/2))
	if d.v.tab != tabQueue {
		t.Fatal("Queue tab not selected")
	}
	d.click(f32.Pt(20, float32(th.BarHeight)/2))
	if d.v.tab != tabProgress {
		t.Fatal("Progress tab not selected")
	}

	d.click(abort)
	d.state(job.Cancelled)
}

func TestStatusBarOpensJobs(t *testing.T) {
	root := t.TempDir()
	d := newDriver(t)
	var opened []int
	d.u.onShowJob = func(id int, auto bool) {
		if auto {
			t.Errorf("job %d opened as automatic", id)
		}
		opened = append(opened, id)
	}
	d.useQueue(&fakeRecycle{block: true})
	d.u.Open(root)
	d.settle()
	f := filepath.Join(root, "x.txt")
	os.WriteFile(f, []byte("x"), 0o644)
	id := d.u.addJob(job.Spec{Kind: job.Recycle, Sources: []string{f}}, jobFollow{})
	d.u.jobs.summary = "1 job"
	d.frame()
	d.frame()
	// The jobs text sits right-aligned in the status bar at the bottom.
	y := float32(600) - float32(d.u.th.BarHeight)/2
	b := captureLog(t)
	dlog.SetLevel(dlog.Debug)
	for x := float32(995); x > 0 && len(opened) == 0; x -= 10 {
		d.click(f32.Pt(x, y))
	}
	if len(opened) == 0 {
		t.Logf("snap %+v summary %q dlg %v", d.u.jobs.q.Snapshot(), d.u.jobs.summary, d.u.dlg.IsOpen())
	}
	if !slices.Equal(opened, []int{id}) {
		t.Fatalf("opened = %v, want [%d]", opened, id)
	}
	if s := b.take(); !strings.Contains(s, "command: Jobs (mouse)") {
		t.Errorf("the click did not run Jobs:\n%s", s)
	}
	d.u.jobs.q.Cancel(id)
}

func TestAutoShowOpensOnce(t *testing.T) {
	root := t.TempDir()
	d := newDriver(t)
	var opened []int
	d.u.onShowJob = func(id int, auto bool) {
		if !auto {
			t.Errorf("job %d not opened as automatic", id)
		}
		opened = append(opened, id)
	}
	d.useQueue(&fakeRecycle{block: true})
	d.u.Open(root)
	d.settle()
	f := filepath.Join(root, "x.txt")
	os.WriteFile(f, []byte("x"), 0o644)
	id := d.u.addJob(job.Spec{Kind: job.Recycle, Sources: []string{f}}, jobFollow{})
	d.frame()
	if len(opened) != 0 {
		t.Fatal("opened at once")
	}
	time.Sleep(autoShowAfter + 100*time.Millisecond)
	d.frame()
	d.frame()
	if !slices.Equal(opened, []int{id}) {
		t.Fatalf("opened = %v, want [%d]", opened, id)
	}
	d.u.jobs.q.Cancel(id)
}

// TestJobWindowScreenshot renders a job window headlessly into a PNG when
// DUXNAV_SHOT_JOBS names the output file; DUXNAV_SHOT_JOBS_QUEUE=1 shows the
// Queue tab, DUXNAV_SHOT_JOBS_ERRORS=1 the errors of an ended job and
// DUXNAV_SHOT_JOBS_CONFLICT=1 a conflict question in the window.
func TestJobWindowScreenshot(t *testing.T) {
	out := os.Getenv("DUXNAV_SHOT_JOBS")
	if out == "" {
		t.Skip("set DUXNAV_SHOT_JOBS=<file.png> to render a job window")
	}
	const w, h = 750, 550 // 600×440 dp at 125 %
	win, err := headless.NewWindow(w, h)
	if err != nil {
		t.Skipf("headless rendering unavailable: %v", err)
	}
	defer win.Release()
	q, id := newBlockedJob(t)
	d := &jobViewDriver{t: t, q: q, id: id}
	d.state(job.Running)
	q.Pause(id)
	var v jobView
	if os.Getenv("DUXNAV_SHOT_JOBS_QUEUE") == "1" {
		v.tab = tabQueue
	}
	shotErrors := os.Getenv("DUXNAV_SHOT_JOBS_ERRORS") == "1"
	shotConflict := job.Conflict{Dst: `D:\Download\Some.Movie.2024.1080p.mkv`,
		SrcEntry: vfs.Entry{Size: 14_800_000_000, ModTime: time.Now().Unix()},
		DstEntry: vfs.Entry{Size: 9_100_000_000, ModTime: time.Now().Add(-48 * time.Hour).Unix()}}
	th := theme.New(platform.UIFont())
	var ops op.Ops
	for range 2 {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1.25, PxPerSp: 1.25}, Constraints: layout.Exact(image.Pt(w, h)), Now: time.Now()}
		snap := q.Snapshot()
		i := snap[slices.IndexFunc(snap, func(i job.Info) bool { return i.ID == id })]
		// A made-up file in progress and a queued job, to show all parts.
		i.Current, i.CurrentSize, i.CurrentDone = `C:\src\Some.Movie.2024.1080p.mkv`, 14_800_000_000, 387_000_000
		i.Running = time.Now().Add(-31 * time.Second)
		i.Lane = "v"
		if os.Getenv("DUXNAV_SHOT_JOBS_RUNNING") == "1" {
			i.State, i.Rate = job.Running, 55e6
		}
		i.Bytes, i.BytesDone = i.CurrentSize, i.CurrentDone
		i.History = nil
		for k := range 40 {
			v := float32(0)
			if k > 25 {
				v = 90e6 - float32(k-26)*3e6
			}
			i.History = append(i.History, v)
		}
		if os.Getenv("DUXNAV_SHOT_JOBS_CONFLICT") == "1" {
			i.State = job.Running
			i.Conflict = &shotConflict
		}
		if shotErrors {
			i.State, i.Ended, i.Current = job.Done, time.Now(), ""
			i.Errors = []job.Error{
				{Path: `C:\src\Some.Movie.2024.1080p.srt`, Err: os.ErrPermission, Asked: true},
				{Path: `C:\src\Extras\Making.Of.mkv`, Err: errors.New("The process cannot access the file because it is being used by another process.")},
			}
		}
		queue := []job.Info{{ID: 99, Lane: "v", State: job.Waiting, Spec: job.Spec{Kind: job.Copy, Sources: []string{`C:\src\Some.Movie.2024.1080p.nfo`}, Dest: `D:\Download`}}}
		v.Layout(gtx, th, q, i, queue)
		if err := win.Frame(&ops); err != nil {
			t.Fatal(err)
		}
	}
	img := image.NewRGBA(image.Rectangle{Max: image.Pt(w, h)})
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// holdFS holds the copy of files named "big*" until it is cancelled.
type holdFS struct{ local.FS }

func (f *holdFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	if strings.HasPrefix(filepath.Base(src), "big") {
		pr(500, 1000)
		<-ctx.Done()
		return ctx.Err()
	}
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

func TestJobViewSkip(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "a")
	os.MkdirAll(src, 0o755)
	os.WriteFile(filepath.Join(src, "big.bin"), []byte(strings.Repeat("x", 1000)), 0o644)
	os.WriteFile(filepath.Join(src, "small.txt"), []byte("s"), 0o644)
	dst := filepath.Join(root, "b")
	os.Mkdir(dst, 0o755)
	q := job.New(job.Config{
		FS:     &holdFS{},
		Volume: func(string) (platform.Volume, error) { return platform.Volume{ID: "v", Kind: platform.VolumeSSD}, nil },
		Slots:  func(platform.VolumeKind) int { return 1 },
	})
	t.Cleanup(func() { q.Close(5 * time.Second) })
	id := q.Add(job.Spec{Kind: job.Copy, Sources: []string{filepath.Join(src, "big.bin"), filepath.Join(src, "small.txt")}, Dest: dst})
	d := &jobViewDriver{t: t, q: q, id: id, th: theme.New("")}
	deadline := time.Now().Add(5 * time.Second)
	for {
		snap := q.Snapshot()
		if k := slices.IndexFunc(snap, func(i job.Info) bool { return i.ID == id }); k >= 0 && canSkip(snap[k]) && snap[k].CurrentDone == 500 { // held by holdFS
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("big file not started")
		}
		time.Sleep(5 * time.Millisecond)
	}
	d.frame()
	d.frame()
	d.click(f32.Pt(8+45, float32(jobViewH)-8-float32(d.th.BarHeight)/2))
	d.state(job.Done)
	if _, err := os.Stat(filepath.Join(dst, "small.txt")); err != nil {
		t.Fatal("rest of the job not done after Skip")
	}
	if _, err := os.Stat(filepath.Join(dst, "big.bin")); err == nil {
		t.Fatal("skipped file copied")
	}
}

func TestCanSkip(t *testing.T) {
	run := job.Info{Spec: job.Spec{Kind: job.Copy}, State: job.Running, CurrentSize: 10}
	if !canSkip(run) {
		t.Error("copy with a file: no skip")
	}
	for _, i := range []job.Info{
		{Spec: job.Spec{Kind: job.Recycle}, State: job.Running, CurrentSize: 10},
		{Spec: job.Spec{Kind: job.Copy}, State: job.Waiting, CurrentSize: 10},
		{Spec: job.Spec{Kind: job.Move}, State: job.Running},
	} {
		if canSkip(i) {
			t.Errorf("skip for %+v", i)
		}
	}
}

// The bar of the current item stays while the item has no size (a folder,
// the time between two files): only the byte count below it goes away.
func TestJobWindowItemBarStays(t *testing.T) {
	const w, h = 750, 550
	win, err := headless.NewWindow(w, h)
	if err != nil {
		t.Skipf("headless rendering unavailable: %v", err)
	}
	defer win.Release()
	q, id := newBlockedJob(t)
	th := theme.New(platform.UIFont())
	render := func(size int64) *image.RGBA {
		var v jobView
		var ops op.Ops
		var img *image.RGBA
		for range 2 {
			ops.Reset()
			gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1.25, PxPerSp: 1.25}, Constraints: layout.Exact(image.Pt(w, h)), Now: time.Now()}
			snap := q.Snapshot()
			i := snap[slices.IndexFunc(snap, func(i job.Info) bool { return i.ID == id })]
			i.State, i.Current, i.CurrentSize, i.CurrentDone = job.Running, `C:\src\Staffel 01`, size, 0
			v.Layout(gtx, th, q, i, nil)
			if err := win.Frame(&ops); err != nil {
				t.Fatal(err)
			}
		}
		img = image.NewRGBA(image.Rectangle{Max: image.Pt(w, h)})
		if err := win.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		return img
	}
	withSize, noSize := render(1000), render(0)
	// Texts differ (the byte count line), the bar does not: a missing bar
	// would differ over most of the width in each of its rows.
	for y := range h {
		c := 0
		for x := range w {
			if withSize.RGBAAt(x, y) != noSize.RGBAAt(x, y) {
				c++
			}
		}
		if c > w/4 {
			t.Fatalf("row %d: %d of %d px differ: the bar of the current item is gone without a size", y, c, w)
		}
	}
}

// TestAutoShowDueDelay: the delay of autoShowDue is a parameter (F9f).
func TestAutoShowDueDelay(t *testing.T) {
	t0 := time.Now()
	snap := []job.Info{{ID: 1, Spec: job.Spec{Kind: job.Copy}, State: job.Running, Started: t0}}
	shown := map[int]bool{}
	if due, next := autoShowDue(snap, t0.Add(time.Second), 3*time.Second, shown, nil); len(due) != 0 || !next.Equal(t0.Add(3*time.Second)) {
		t.Fatalf("3 s after 1 s: due %v, next %v", due, next.Sub(t0))
	}
	if due, _ := autoShowDue(snap, t0.Add(3*time.Second), 3*time.Second, shown, nil); !slices.Equal(due, []int{1}) {
		t.Fatalf("3 s after 3 s: due %v", due)
	}
	clear(shown)
	if due, _ := autoShowDue(snap, t0, 0, shown, nil); !slices.Equal(due, []int{1}) {
		t.Fatalf("now: due %v", due)
	}
}

// TestAutoOpenSetting: jobs.autoOpen sets when job windows open by
// themselves; never opens none (F9f).
func TestAutoOpenSetting(t *testing.T) {
	d, _ := setPanelDriver(t, `{"version": 1, "jobs": {"autoOpen": "nosuch"}}`)
	u := d.u
	x := u.toolbarTarget()
	must := func(line string) {
		t.Helper()
		if err := u.runCommandOn(d.gtx(), x, line, nil); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		d.settle()
	}
	t0 := time.Now()
	snap := []job.Info{{ID: 1, Spec: job.Spec{Kind: job.Copy}, State: job.Running, Started: t0}}
	due := func(at time.Duration) []int {
		u.jobs.autoShown = map[int]bool{}
		got, _ := u.autoOpenDue(snap, t0.Add(at))
		return got
	}
	if after, on := u.settings.Jobs.AutoOpenAfter(); !on || after != time.Second || len(due(time.Second)) != 1 {
		t.Fatalf("unknown value: %v %v", after, on)
	}
	must("Settings jobs.autoOpen=never")
	if got := due(time.Hour); len(got) != 0 {
		t.Fatalf("never: due %v", got)
	}
	must("Settings jobs.autoOpen=10s")
	if len(due(3*time.Second)) != 0 || len(due(10*time.Second)) != 1 {
		t.Fatal("10s: wrong")
	}
	must("Settings jobs.autoOpen=now")
	if len(due(0)) != 1 {
		t.Fatal("now: not due")
	}
	for _, want := range []string{"1s", "3s", "10s", "never", "now"} {
		must("Settings jobs.autoOpen=cycle")
		if got := u.settings.Jobs.AutoOpenMode(); got != want {
			t.Fatalf("cycle: %q, want %q", got, want)
		}
	}
}

// TestJobErrorsWrap: an entry of the error list is as high as its message
// and its path need in the width of the window; a short one has a row each.
func TestJobErrorsWrap(t *testing.T) {
	th := theme.New("")
	height := func(msg, path string) int {
		var v jobView
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(300, 2000))}
		v.layoutErrors(gtx, th, job.Info{Errors: []job.Error{{Path: path, Err: errors.New(msg), Redo: &job.Item{}}}})
		return v.errList.Position.Length
	}
	rh := int(th.RowHeight)
	short := height("no", `C:\a`)
	if short != 2*rh+rh/2 {
		t.Errorf("short entry %d high, want %d", short, 2*rh+rh/2)
	}
	if h := height(strings.Repeat("the reason goes on ", 10), `C:\a`); h < short+rh {
		t.Errorf("long message: %d high, short %d", h, short)
	}
	// A path without a blank breaks too.
	if h := height("no", `C:\`+strings.Repeat(`folder\`, 30)); h < short+rh {
		t.Errorf("long path: %d high, short %d", h, short)
	}
}
