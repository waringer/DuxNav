package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// TestJobsCommand shows the job windows with Jobs: from the command, with
// Ctrl+J in the list and in the tree, and while the tab asks a question.
func TestJobsCommand(t *testing.T) {
	d := newDriver(t)
	u := d.u
	var opened []int
	u.onShowJob = func(id int, auto bool) {
		if !auto {
			opened = append(opened, id)
		}
	}
	d.useQueue(&fakeRecycle{block: true})
	root := t.TempDir()
	u.Open(root)
	d.settle()
	d.settleFocus()
	f := filepath.Join(root, "x.txt")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	x := cmdTarget{p: u.pane(u.ws.Active)}
	if !u.commandDisabled(x, "Jobs") {
		t.Error("Jobs is enabled without a job")
	}
	id := u.addJob(job.Spec{Kind: job.Recycle, Sources: []string{f}}, jobFollow{})
	defer u.jobs.q.Cancel(id)
	shown := func(what string) {
		t.Helper()
		if !slices.Equal(opened, []int{id}) {
			t.Errorf("%s: opened = %v, want [%d]", what, opened, id)
		}
		opened = nil
	}
	run := func(line string) {
		t.Helper()
		if u.commandDisabled(x, line) {
			t.Errorf("%s is disabled", line)
		}
		if err := u.runCommandOn(d.gtx(), x, line, nil); err != nil {
			t.Errorf("%s: %v", line, err)
		}
	}
	run("Jobs")
	shown("command")
	d.key("J", key.ModShortcut)
	shown("Ctrl+J in the list")
	run("Focus TREE")
	d.settle()
	if !u.tree.focused {
		t.Fatal("the tree has no focus")
	}
	d.key("J", key.ModShortcut)
	shown("Ctrl+J in the tree")
	u.askTab(u.lister(), widget.Dialog{Title: "Q", Buttons: []string{"OK"}}, 0, nil)
	run("Jobs")
	shown("question in the tab")
}

// TestJobsCommandNoQueue checks that asking whether Jobs can run does not
// start the queue.
func TestJobsCommandNoQueue(t *testing.T) {
	d := newDriver(t)
	d.u.Open(t.TempDir())
	d.settle()
	if d.u.jobs.q != nil {
		t.Fatal("a queue from the start")
	}
	if !d.u.commandDisabled(cmdTarget{p: d.u.pane(0)}, "Jobs") {
		t.Error("Jobs is enabled without a queue")
	}
	if d.u.jobs.q != nil {
		t.Error("the check started a queue")
	}
}

// TestJobsEnabled: jobs that run, wait or ended with errors can be shown.
func TestJobsEnabled(t *testing.T) {
	for _, c := range []struct {
		name string
		snap []job.Info
		want bool
	}{
		{"none", nil, false},
		{"done", []job.Info{{State: job.Done}}, false},
		{"waiting", []job.Info{{State: job.Waiting}}, true},
		{"running", []job.Info{{State: job.Done}, {State: job.Running}}, true},
		{"errors", []job.Info{{State: job.Done, Errors: []job.Error{{}}}}, true},
	} {
		if got := slices.ContainsFunc(c.snap, jobShowable); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// jobsDriver is a window with n jobs that run until they are cancelled.
type jobsDriver struct {
	*uiDriver
	x   cmdTarget
	ids []int
}

func newJobsDriver(t *testing.T, n int) *jobsDriver {
	d := &jobsDriver{uiDriver: newDriver(t)}
	d.u.onShowJob = func(int, bool) {}
	d.useQueue(&fakeRecycle{block: true})
	d.u.Open(t.TempDir())
	d.settle()
	d.settleFocus()
	d.x = cmdTarget{p: d.u.pane(d.u.ws.Active)}
	for range n {
		d.add()
	}
	t.Cleanup(d.u.jobs.q.CancelAll)
	return d
}

// add starts another job.
func (d *jobsDriver) add() int {
	d.t.Helper()
	f := filepath.Join(d.t.TempDir(), "x.txt")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		d.t.Fatal(err)
	}
	id := d.u.addJob(job.Spec{Kind: job.Recycle, Sources: []string{f}}, jobFollow{})
	d.ids = append(d.ids, id)
	return id
}

func (d *jobsDriver) run(line string) {
	d.t.Helper()
	if d.u.commandDisabled(d.x, line) {
		d.t.Errorf("%s is disabled", line)
	}
	if err := d.u.runCommandOn(d.gtx(), d.x, line, nil); err != nil {
		d.t.Errorf("%s: %v", line, err)
	}
	d.frame()
}

// want checks per job whether it is paused (p), cancelled (x) or neither
// (-). A cancelled job may have ended and be gone.
func (d *jobsDriver) want(what, states string) {
	d.t.Helper()
	got := ""
	for _, id := range d.ids {
		switch i := jobInfo(d.u.jobs.q, id); {
		case i.ID == 0 || i.Cancelling || i.State.Finished():
			got += "x"
		case i.Paused:
			got += "p"
		default:
			got += "-"
		}
	}
	if got != states {
		d.t.Errorf("%s: %s, want %s", what, got, states)
	}
}

// TestJobsPauseResume holds and continues all jobs, or the one of ID.
func TestJobsPauseResume(t *testing.T) {
	d := newJobsDriver(t, 3)
	disabled := func(line string, want bool) {
		t.Helper()
		if got := d.u.commandDisabled(d.x, line); got != want {
			t.Errorf("%s disabled: %v, want %v", line, got, want)
		}
	}
	one := func(what string) string { return fmt.Sprintf("Jobs %s ID=%d", what, d.ids[1]) }
	disabled("Jobs RESUME", true)
	disabled(one("RESUME"), true)
	d.run(one("PAUSE"))
	d.want("pause one", "-p-")
	disabled(one("PAUSE"), true)
	disabled("Jobs PAUSE", false)
	d.run("Jobs PAUSE")
	d.want("pause all", "ppp")
	disabled("Jobs PAUSE", true)
	d.run(one("RESUME"))
	d.want("resume one", "p-p")
	d.run("Jobs RESUME")
	d.want("resume all", "---")
}

// TestJobsAbort: one job is aborted at once, several only after a question,
// and then only those running when it was asked.
func TestJobsAbort(t *testing.T) {
	d := newJobsDriver(t, 3)
	d.run(fmt.Sprintf("Jobs ABORT ID=%d", d.ids[0]))
	if d.u.dlg.IsOpen() {
		t.Fatal("asked for one job")
	}
	d.want("abort one", "x--")
	d.run("Jobs ABORT")
	if !d.u.dlg.IsOpen() || d.u.dlg.Title != "Abort 2 jobs?" {
		t.Fatalf("no question: %q", d.u.dlg.Title)
	}
	d.want("while asking", "x--")
	d.key(key.NameReturn, 0) // default: keep running
	d.want("keep running", "x--")
	d.run("Jobs ABORT")
	d.key(key.NameEscape, 0)
	if d.u.dlg.IsOpen() {
		t.Fatal("Esc left the question open")
	}
	d.want("Esc", "x--")
	d.run("Jobs ABORT")
	d.add()
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.want("abort all", "xxx-")
	d.waitFor("one job left", func() bool { return d.u.jobs.q.Active() == 1 })
	d.run("Jobs ABORT")
	if d.u.dlg.IsOpen() {
		t.Fatal("asked for the only job")
	}
	d.want("abort the last", "xxxx")
	d.waitFor("no job left", func() bool { return d.u.jobs.q.Active() == 0 })
	if !d.u.commandDisabled(d.x, "Jobs ABORT") {
		t.Error("Jobs ABORT is enabled without a job")
	}
}

// TestJobsErrors: an unknown job is an error, not greyed out; the arguments
// that do not go together are refused.
func TestJobsErrors(t *testing.T) {
	d := newJobsDriver(t, 1)
	for line, want := range map[string]string{
		"Jobs PAUSE ID=99":  "no job 99",
		"Jobs RESUME ID=99": "no job 99",
		"Jobs ABORT ID=99":  "no job 99",
		"Jobs PAUSE ABORT":  "exclude each other",
		"Jobs ID=1":         "Jobs needs one of",
	} {
		if d.u.commandDisabled(d.x, line) {
			t.Errorf("%s is disabled", line)
		}
		if err := d.u.runCommandOn(d.gtx(), d.x, line, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", line, err, want)
		}
	}
	d.want("after the errors", "-")
}

// TestJobsSuggestID suggests the jobs that have not ended, with what they do.
func TestJobsSuggestID(t *testing.T) {
	d := newJobsDriver(t, 2)
	d.run(fmt.Sprintf("Jobs PAUSE ID=%d", d.ids[1]))
	line := "Jobs ABORT ID="
	c := d.u.completeCmd(line, len(line))
	if len(c.Items) != 2 {
		t.Fatalf("items %+v", c.Items)
	}
	for k, it := range c.Items {
		if it.Text != fmt.Sprintf("%d ", d.ids[k]) || !strings.HasPrefix(it.Label, fmt.Sprintf("%d: ", d.ids[k])) ||
			!strings.Contains(it.Label, "x.txt") || strings.Contains(it.Label, "PAUSED") != (k == 1) {
			t.Errorf("item %+v", it)
		}
	}
	line += fmt.Sprint(d.ids[1])
	if c := d.u.completeCmd(line, len(line)); len(c.Items) != 1 {
		t.Errorf("%s: %+v", line, c.Items)
	}
}

// TestJobViewResumeWaiting: a job paused while it waits shows it and can be
// resumed with the same button.
func TestJobViewResumeWaiting(t *testing.T) {
	d, ids := queueDriver(t)
	press := func(label string) {
		t.Helper()
		b := d.v.rowButtons(d.q, jobInfo(d.q, ids[0]))[1]
		if b.label != label {
			t.Fatalf("button %q, want %q", b.label, label)
		}
		b.press()
	}
	press("Pause")
	i := jobInfo(d.q, ids[0])
	if !i.Paused || i.State != job.Waiting {
		t.Fatalf("paused %v, state %v", i.Paused, i.State)
	}
	if s := jobStateLine(i); s != "Paused" {
		t.Errorf("state line %q", s)
	}
	if s := jobTitle(i); !strings.HasPrefix(s, "PAUSED: ") {
		t.Errorf("title %q", s)
	}
	if s := queueCount(i); !strings.HasSuffix(s, " · Paused") {
		t.Errorf("queue row %q", s)
	}
	press("Resume")
	if i := jobInfo(d.q, ids[0]); i.Paused || strings.Contains(queueCount(i), "Paused") {
		t.Error("still paused")
	}
}
