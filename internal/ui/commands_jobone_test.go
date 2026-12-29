package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/job"
)

// laneDriver is a window with a running copy, held by fs, and n copies
// waiting behind it on its lane (ids[0] runs).
type laneDriver struct {
	*jobsDriver
	fs     *heldFS
	opened []int // windows opened for the user, not by themselves
}

func newLaneDriver(t *testing.T, n int) *laneDriver {
	d := &laneDriver{jobsDriver: &jobsDriver{uiDriver: newDriver(t)}, fs: &heldFS{open: make(chan struct{})}}
	d.u.onShowJob = func(id int, auto bool) {
		if !auto {
			d.opened = append(d.opened, id)
		}
	}
	d.useQueueFS(&fakeRecycle{}, d.fs)
	root := t.TempDir()
	dst := filepath.Join(root, "b")
	os.Mkdir(dst, 0o755)
	d.u.Open(root)
	d.settle()
	d.settleFocus()
	d.x = cmdTarget{p: d.u.pane(d.u.ws.Active)}
	for k := range n + 1 {
		f := filepath.Join(root, fmt.Sprintf("%d.txt", k))
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		id := d.u.addJob(job.Spec{Kind: job.Copy, Sources: []string{f}, Dest: dst}, jobFollow{})
		d.ids = append(d.ids, id)
		d.waitFor("job in its place", func() bool {
			i := jobInfo(d.u.jobs.q, id)
			return k == 0 && canSkip(i) && d.fs.held.Load() > 0 || k > 0 && i.Queued == k
		})
	}
	t.Cleanup(d.u.jobs.q.CancelAll)
	return d
}

// line is Jobs what for the k-th job.
func (d *jobsDriver) line(what string, k int) string {
	return fmt.Sprintf("Jobs %s ID=%d", what, d.ids[k])
}

func (d *laneDriver) disabled(want bool, lines ...string) {
	d.t.Helper()
	for _, line := range lines {
		if got := d.u.commandDisabled(d.x, line); got != want {
			d.t.Errorf("%s disabled: %v, want %v", line, got, want)
		}
	}
}

func (d *laneDriver) order() []int {
	var ids []int
	for _, i := range queued(d.u.jobs.q.Snapshot(), jobInfo(d.u.jobs.q, d.ids[0])) {
		ids = append(ids, i.ID)
	}
	return ids
}

// TestJobsMove moves a waiting job by one place, not past the ends.
func TestJobsMove(t *testing.T) {
	d := newLaneDriver(t, 3)
	a, b, c := d.ids[1], d.ids[2], d.ids[3]
	check := func(what string, want ...int) {
		t.Helper()
		if got := d.order(); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}
	d.disabled(true, d.line("UP", 0), d.line("DOWN", 0), d.line("START", 0), d.line("UP", 1), d.line("DOWN", 3))
	d.run(d.line("UP", 3))
	check("up", a, c, b)
	d.run(d.line("DOWN", 1))
	check("down", c, a, b)
	d.disabled(true, d.line("UP", 3), d.line("DOWN", 2))
}

// TestJobsStart starts a waiting job beside the running one and shows it.
func TestJobsStart(t *testing.T) {
	d := newLaneDriver(t, 2)
	d.run(d.line("START", 2))
	d.waitFor("started", func() bool { return jobInfo(d.u.jobs.q, d.ids[2]).State == job.Running })
	if !slices.Equal(d.opened, d.ids[2:]) {
		t.Errorf("opened %v, want %v", d.opened, d.ids[2:])
	}
	if got := d.order(); !slices.Equal(got, d.ids[1:2]) {
		t.Errorf("queue %v, want %v", got, d.ids[1:2])
	}
	d.disabled(true, d.line("START", 2))
}

// TestJobsSkip leaves out the file being copied; the job goes on.
func TestJobsSkip(t *testing.T) {
	d := newLaneDriver(t, 1)
	d.disabled(true, d.line("SKIP", 1))
	d.run(d.line("SKIP", 0))
	d.waitFor("next job runs", func() bool { return canSkip(jobInfo(d.u.jobs.q, d.ids[1])) })
	if i := jobInfo(d.u.jobs.q, d.ids[0]); i.ID != 0 && len(i.Errors) > 0 {
		t.Errorf("errors %+v", i.Errors)
	}
}

// TestJobsRetry repeats the failed steps of a job, in its window if it has
// one.
func TestJobsRetry(t *testing.T) {
	for _, window := range []bool{true, false} {
		t.Run(fmt.Sprintf("window=%v", window), func(t *testing.T) {
			d := &laneDriver{jobsDriver: &jobsDriver{uiDriver: newDriver(t)}}
			d.u.onShowJob = func(int, bool) {}
			fsys := &badFS{bad: map[string]bool{"a.txt": true}}
			d.useQueueFS(&fakeRecycle{}, fsys)
			root := t.TempDir()
			dst := filepath.Join(root, "b")
			os.Mkdir(dst, 0o755)
			f := filepath.Join(root, "a.txt")
			os.WriteFile(f, []byte("a"), 0o644)
			d.u.Open(root)
			d.settle()
			d.x = cmdTarget{p: d.u.pane(d.u.ws.Active)}
			id := d.u.jobs.q.Add(job.Spec{Kind: job.Copy, Sources: []string{f}, Dest: dst})
			d.ids = []int{id}
			d.waitFor("failed", func() bool { return canRetry(jobInfo(d.u.jobs.q, id)) })
			d.disabled(true, d.line("SKIP", 0), d.line("START", 0), d.line("ABORT", 0))
			line := "Jobs RETRY ID="
			if c := d.u.completeCmd(line, len(line)); len(c.Items) != 1 || !strings.Contains(c.Items[0].Label, "ERRORS") {
				t.Errorf("suggested %+v", c.Items)
			}
			jw := &jobWindow{job: id, lane: "v"}
			if window {
				d.u.jw.open = []*jobWindow{jw}
			}
			fsys.fix("a.txt")
			if d.u.commandDisabled(d.x, d.line("RETRY", 0)) {
				t.Fatal("RETRY is disabled")
			}
			if err := d.u.runCommandOn(d.gtx(), d.x, d.line("RETRY", 0), nil); err != nil {
				t.Fatal(err)
			}
			if got := d.u.jw.jobOf(jw); window == (got == id) {
				t.Errorf("window on job %d, retried %d", got, id)
			}
			d.u.jw.open = nil // it has no real window to redraw
			d.waitFor("copied", func() bool { return exists(filepath.Join(dst, "a.txt")) })
			if jobInfo(d.u.jobs.q, id).ID != 0 {
				t.Error("the retried job is still there")
			}
		})
	}
}

// TestJobsOneErrors: the actions on one job need its number.
func TestJobsOneErrors(t *testing.T) {
	d := newJobsDriver(t, 1)
	for _, what := range []string{"SKIP", "RETRY", "START", "UP", "DOWN"} {
		for line, want := range map[string]string{
			"Jobs " + what:            "Jobs " + what + " needs ID",
			"Jobs " + what + " ID=99": "no job 99",
		} {
			if d.u.commandDisabled(d.x, line) {
				t.Errorf("%s is disabled", line)
			}
			if err := d.u.runCommandOn(d.gtx(), d.x, line, nil); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %v, want %q", line, err, want)
			}
		}
	}
}

// TestJobsSuggestApplies suggests only the jobs the action applies to.
func TestJobsSuggestApplies(t *testing.T) {
	d := newLaneDriver(t, 3)
	for what, want := range map[string][]int{
		"PAUSE": d.ids, "RESUME": nil, "RETRY": nil, "SKIP": d.ids[:1],
		"START": d.ids[1:], "UP": d.ids[2:], "down": d.ids[1:3],
	} {
		line := "Jobs " + what + " ID="
		var got []int
		for _, it := range d.u.completeCmd(line, len(line)).Items {
			var id int
			fmt.Sscan(it.Text, &id)
			got = append(got, id)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", line, got, want)
		}
	}
}

// TestJobViewLog: the buttons of a job window log the command they equal.
func TestJobViewLog(t *testing.T) {
	d, ids := queueDriver(t)
	b := captureLog(t)
	dlog.SetLevel(dlog.Debug)
	want := func(what string, id int) {
		t.Helper()
		line := fmt.Sprintf("command: Jobs %s ID=%d (button)", what, id)
		if s := b.take(); strings.Count(s, line) != 1 {
			t.Errorf("want one %q in:\n%s", line, s)
		}
	}
	press := func(k int) { d.v.rowButtons(d.q, jobInfo(d.q, d.id))[k].press() }
	press(1)
	want("PAUSE", d.id)
	press(1)
	want("RESUME", d.id)
	d.moveBtn(0, true)
	want("DOWN", ids[0])
	d.moveBtn(1, false)
	want("UP", ids[0])
	d.rowBtn(2, 2)
	want("START", ids[2])
	d.rowBtn(1, 3)
	want("ABORT", ids[1])
	press(0)
	want("SKIP", d.id)
}
