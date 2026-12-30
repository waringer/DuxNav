package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// jobAction is an action of Jobs: whether it applies to job i of snap and
// what it does to it. One that needs an ID works on a single job only.
type jobAction struct {
	needsID bool
	applies func(i job.Info, snap []job.Info) bool
	do      func(u *Window, i job.Info, snap []job.Info)
}

// jobActionNames are the actions of Jobs (jobActions) as they are listed.
var jobActionNames = []string{"PAUSE", "RESUME", "ABORT", "SKIP", "RETRY", "START", "UP", "DOWN"}

// jobActions are the actions of Jobs, by argument.
var jobActions = map[string]jobAction{
	"PAUSE": {
		applies: func(i job.Info, _ []job.Info) bool { return jobActive(i) && !i.Paused },
		do:      func(u *Window, i job.Info, _ []job.Info) { u.jobs.q.Pause(i.ID) },
	},
	"RESUME": {
		applies: func(i job.Info, _ []job.Info) bool { return jobActive(i) && i.Paused },
		do:      func(u *Window, i job.Info, _ []job.Info) { u.jobs.q.Resume(i.ID) },
	},
	"ABORT": {
		applies: func(i job.Info, _ []job.Info) bool { return jobActive(i) },
		do:      func(u *Window, i job.Info, _ []job.Info) { u.jobs.q.Cancel(i.ID) },
	},
	"SKIP": {
		needsID: true,
		applies: func(i job.Info, _ []job.Info) bool { return canSkip(i) },
		do:      func(u *Window, i job.Info, _ []job.Info) { u.jobs.q.Skip(i.ID) },
	},
	"RETRY": {
		needsID: true,
		applies: func(i job.Info, _ []job.Info) bool { return canRetry(i) },
		do:      func(u *Window, i job.Info, _ []job.Info) { u.jw.retry(i.ID, u.jobs.q) },
	},
	"START": {
		needsID: true,
		applies: func(i job.Info, _ []job.Info) bool { return inQueue(i) },
		do: func(u *Window, i job.Info, _ []job.Info) {
			if u.jobs.q.StartNow(i.ID) {
				u.showJobNow(i.ID)
			}
		},
	},
	"UP":   moveAction(-1),
	"DOWN": moveAction(+1),
}

// moveAction moves a waiting job by dir places in its queue.
func moveAction(dir int) jobAction {
	return jobAction{
		needsID: true,
		applies: func(i job.Info, snap []job.Info) bool { return queueNeighbor(snap, i, dir) != 0 },
		do: func(u *Window, i job.Info, snap []job.Info) {
			if to := queueNeighbor(snap, i, dir); to != 0 {
				u.jobs.q.MoveQueued(i.ID, to)
			}
		},
	}
}

// inQueue reports whether job i has a place on the waiting list of its lane.
func inQueue(i job.Info) bool { return jobActive(i) && i.State == job.Waiting && i.Queued > 0 }

// queueNeighbor returns the job dir places behind (before if negative) job i
// in the queue of its lane, 0 if there is none.
func queueNeighbor(snap []job.Info, i job.Info, dir int) int {
	if !inQueue(i) {
		return 0
	}
	k := slices.IndexFunc(snap, func(o job.Info) bool {
		return inQueue(o) && o.Lane == i.Lane && o.Queued == i.Queued+dir
	})
	if k < 0 {
		return 0
	}
	return snap[k].ID
}

// logJobButton logs a button of a job window as the command it equals. The
// buttons control the queue themselves: a command would wait for the main
// window, and Abort has to work while that one is busy.
func logJobButton(what string, id int) {
	if dlog.Enabled(dlog.Debug) {
		logCommand(cmdTarget{via: viaButton}, fmt.Sprintf("Jobs %s ID=%d", what, id), nil)
	}
}

// jobActive reports whether job i runs or waits and was not cancelled.
func jobActive(i job.Info) bool { return !i.State.Finished() && !i.Cancelling }

// registerJobsCommand registers Jobs: it shows the job windows, as a click
// on the jobs in the status bar does, or controls jobs (jobActions): all or
// the one of ID. It works on the window, not on a tab.
func registerJobsCommand(r *command.Registry[*cmdCtx]) {
	r.Register(command.Spec[*cmdCtx]{
		Name: "Jobs",
		Args: append(flags(jobActionNames...),
			command.ArgSpec{Name: "ID", Kind: command.Int, Suggest: suggestJob}),
		CheckArgs: checkArgs(jobsArgs),
		Run:       runJobs,
		Enabled: func(c *cmdCtx, a command.Args) error {
			what, err := jobsArgs(a)
			if err != nil {
				return err
			}
			if what == "" {
				if !slices.ContainsFunc(c.u.jobSnapshot(), jobShowable) {
					return command.Disabled("Jobs")
				}
				return nil
			}
			// An unknown ID is not greyed out: running it says so.
			if is, _, err := c.u.jobsFor(what, a); err == nil && len(is) == 0 {
				return command.Disabled("Jobs " + what)
			}
			return nil
		},
	})
}

// jobsArgs checks the arguments of Jobs and returns its action, "" to show
// the windows.
func jobsArgs(a command.Args) (string, error) {
	if a.Len() == 0 {
		return "", nil
	}
	what, err := one("Jobs", a, jobActionNames...)
	if err == nil && jobActions[what].needsID && !a.Has("ID") {
		return "", errors.New("Jobs " + what + " needs ID=<n>")
	}
	return what, err
}

// jobSnapshot returns the jobs. Unlike u.queue() it does not start the queue.
func (u *Window) jobSnapshot() []job.Info {
	if u.jobs.q == nil {
		return nil
	}
	return u.jobs.q.Snapshot()
}

// jobsFor returns the jobs action what of Jobs a applies to: of all or only
// the one of ID, which must exist. snap are all jobs.
func (u *Window) jobsFor(what string, a command.Args) (is, snap []job.Info, err error) {
	snap = u.jobSnapshot()
	of := snap
	if a.Has("ID") {
		id := a.Int("ID")
		k := slices.IndexFunc(snap, func(i job.Info) bool { return i.ID == id })
		if k < 0 {
			return nil, nil, i18n.Errorf("no job %d", id)
		}
		of = snap[k : k+1]
	}
	for _, i := range of {
		if jobActions[what].applies(i, snap) {
			is = append(is, i)
		}
	}
	return is, snap, nil
}

func runJobs(c *cmdCtx, a command.Args) error {
	what, err := jobsArgs(a)
	if err != nil {
		return err
	}
	if what == "" {
		c.u.showJobs()
		return nil
	}
	is, snap, err := c.u.jobsFor(what, a)
	if err != nil {
		return err
	}
	do := func() {
		for _, i := range is {
			jobActions[what].do(c.u, i, snap)
		}
	}
	if what != "ABORT" || len(is) < 2 {
		do()
		return nil
	}
	// Only the jobs counted here are aborted, not those started meanwhile.
	c.u.ask(widget.Dialog{
		Title:   i18n.N(len(is), "Abort %d job?", "Abort %d jobs?", len(is)),
		Text:    i18n.T("What they have done so far stays."),
		Buttons: []string{i18n.T("Abort jobs"), i18n.T("Keep running")},
		Cancel:  1,
	}, 1, func(r widget.DialogResult) {
		if r.Button == 0 {
			do()
		}
	})
	return nil
}

// jobCandidates are the completions of ID of Jobs in line: the jobs the
// action there applies to (without one those that have not ended), by
// number, with what they do.
func (u *Window) jobCandidates(line, prefix string) []command.Candidate {
	applies := func(i job.Info, _ []job.Info) bool { return jobActive(i) }
	for _, w := range strings.Fields(line) {
		if act, ok := jobActions[strings.ToUpper(w)]; ok {
			applies = act.applies
			break
		}
	}
	var out []command.Candidate
	snap := u.jobSnapshot()
	for _, i := range snap {
		id := fmt.Sprint(i.ID)
		if !applies(i, snap) || !strings.HasPrefix(id, prefix) {
			continue
		}
		label := id + ": " + jobSummary(i)
		from, to := jobFromTo(i.Spec)
		if from != "" {
			label += " " + from
		}
		if to != "" {
			label += " → " + to
		}
		out = append(out, command.Candidate{Text: id + " ", Label: label})
	}
	return out
}

// jobShowable reports whether job i has a window to show (showJobs): it has
// not ended, or it is kept for its errors.
func jobShowable(i job.Info) bool { return !i.State.Finished() || failed(i) }
