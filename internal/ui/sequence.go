package ui

import (
	"errors"
	"slices"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// seqKey identifies the button or menu item a sequence runs for: each runs
// at most one sequence at a time and is greyed out meanwhile.
type seqKey struct {
	bar, button int
	item        string // path of the item in the button's menu, "" for the button
}

// ctxMenuBar is seqKey.bar of the own entries of the context menu
// (contextmenu.json); button is the index of the entry.
const ctxMenuBar = -1

// pinned reports whether the lines of key run on the entries its menu was
// opened for (the context menu), not on the lister active at their turn.
func (k seqKey) pinned() bool { return k.bar == ctxMenuBar }

// seqState is where a sequence stands with its current line.
type seqState uint8

const (
	seqReady    seqState = iota // run the next line in the next frame
	seqRunning                  // the line runs (background check, prompts)
	seqSettled                  // the command of the line has finished
	seqWaitUI                   // a dialog, menu or input it opened is open
	seqWaitJobs                 // the jobs it started run
)

// cmdSeq are the command lines of a button running one after the other.
// Each line runs on the lister active at its turn, once the line before has
// finished: its command (background check, prompts), the dialog, menu or
// input it opened, and the jobs it or that dialog started. A command error
// ends the sequence with a dialog. It ends silently when a line has nothing
// to do, a prompt is cancelled, a dialog closes without starting a job, or
// a job is cancelled or has errors (its window shows them).
type cmdSeq struct {
	key     seqKey
	lines   []string
	next    int // index of the line to run next
	state   seqState
	jobs    map[int]bool // running jobs of the current line
	started int          // jobs the current line started
	// target is where every line runs if the sequence is pinned (see
	// seqKey.pinned), else nil: the lister active at the line's turn.
	target *cmdTarget
	via    string // where the lines come from (cmdTarget.via)
}

// runLines runs command lines c of button key on the active lister: a
// single line like a key, several as a sequence.
func (u *Window) runLines(gtx layout.Context, key seqKey, c cmdLines) {
	u.runLinesOn(gtx, key, c, nil, viaToolbar)
}

// runLinesOn is runLines; a non-nil target is where the lines run instead,
// via is where they come from (cmdTarget.via).
func (u *Window) runLinesOn(gtx layout.Context, key seqKey, c cmdLines, target *cmdTarget, via string) {
	if len(c) == 1 {
		x := u.toolbarTarget()
		if target != nil {
			x = *target
		}
		x.via = via
		u.runReported(gtx, x, c[0])
		u.focusBack(x)
		return
	}
	if u.seqRunning(key) {
		return // greyed out
	}
	s := &cmdSeq{key: key, lines: c, jobs: map[int]bool{}, target: target, via: via}
	u.seqs = append(u.seqs, s)
	u.stepLine(gtx, s)
}

// seqRunning reports whether button key runs a sequence.
func (u *Window) seqRunning(key seqKey) bool {
	return slices.ContainsFunc(u.seqs, func(s *cmdSeq) bool { return s.key == key })
}

// endSeq ends sequence s (nil: none) without running further lines.
func (u *Window) endSeq(s *cmdSeq) {
	if s == nil {
		return
	}
	u.seqs = slices.DeleteFunc(u.seqs, func(t *cmdSeq) bool { return t == s })
	u.invalidate() // its button is no longer greyed
}

// seqLive reports whether s still runs.
func (u *Window) seqLive(s *cmdSeq) bool { return slices.Contains(u.seqs, s) }

// stepSequences moves the sequences on. It runs at the start of a frame:
// the outcome of a line may arrive later through u.post, without a gtx.
func (u *Window) stepSequences(gtx layout.Context) {
	for _, s := range slices.Clone(u.seqs) {
		if s.state == seqSettled {
			s.state = seqWaitJobs
			if u.uiOpen() {
				s.state = seqWaitUI
			}
		}
		if s.state == seqWaitUI && !u.uiOpen() {
			if s.started == 0 {
				u.endSeq(s) // closed without a job: cancelled
				continue
			}
			s.state = seqWaitJobs
		}
		if s.state == seqWaitJobs && len(s.jobs) == 0 {
			if s.next == len(s.lines) {
				u.endSeq(s)
				continue
			}
			if u.seqLister(s).Loading {
				continue // a line went to a folder: the next one runs there once it is loaded
			}
			s.state = seqReady
		}
		if s.state == seqReady {
			u.stepLine(gtx, s)
		}
	}
}

// seqLister returns the lister the next line of s runs on.
func (u *Window) seqLister(s *cmdSeq) *app.Lister {
	if s.target != nil {
		return s.target.p.l
	}
	return u.lister()
}

// stepLine runs the next line of sequence s.
func (u *Window) stepLine(gtx layout.Context, s *cmdSeq) {
	line := s.lines[s.next]
	s.next++
	s.state, s.started = seqRunning, 0
	x := u.toolbarTarget()
	if s.target != nil {
		x = *s.target
	}
	x.via = s.via
	done := func(err error) {
		if err != nil && !isDisabled(err) {
			u.cmdError(x, line, err)
		}
		if !u.seqLive(s) || s.state != seqRunning {
			return
		}
		if err != nil {
			u.endSeq(s)
			return
		}
		s.state = seqSettled
		u.invalidate()
	}
	u.jobOwner = s
	err := u.runCommandOn(gtx, x, line, done)
	u.jobOwner = nil
	if !errors.Is(err, errPending) {
		done(err)
	}
	u.focusBack(x)
}

// uiOpen reports whether a dialog, menu, panel or input is open that a line
// may have opened: the sequence waits until it is closed.
func (u *Window) uiOpen() bool {
	tv := u.view(u.lister())
	return u.dlg.IsOpen() || tv.ask.dlg.IsOpen() || u.menu.IsOpen() || u.panelShown() ||
		tv.cmdBar.Open || tv.promptBar.Open || tv.crumb.Editing || tv.pattern.Open || tv.list.Renaming()
}

// seqForJob returns the sequence a job added now belongs to: the one whose
// line is running, else one waiting for its dialog or input (a job from
// there), else nil.
func (u *Window) seqForJob() *cmdSeq {
	if s := u.jobOwner; s != nil {
		if u.seqLive(s) {
			return s
		}
		return nil
	}
	for _, s := range u.seqs {
		if s.state == seqWaitUI || s.state == seqSettled {
			return s
		}
	}
	return nil
}

// jobAdded records job id as started by the current line of s.
func (s *cmdSeq) jobAdded(id int) {
	s.jobs[id] = true
	s.started++
}

// seqJobDone takes job i of sequence s off its list: a cancelled job or one
// with errors (also skipped ones) ends the sequence silently, the job
// window shows them. A skipped conflict is no error.
func (u *Window) seqJobDone(s *cmdSeq, i job.Info) {
	if !u.seqLive(s) || !s.jobs[i.ID] {
		return
	}
	delete(s.jobs, i.ID)
	if i.State == job.Cancelled || len(i.Errors) > 0 {
		u.endSeq(s)
		return
	}
	u.invalidate()
}

// focusBack gives the focus back to the list after a click ran a command
// on x, unless the command opened an input there.
func (u *Window) focusBack(x cmdTarget) {
	if !u.inputOpen(x.p.tv) {
		u.focusList = true
	}
}

// inputOpen reports whether a command opened an input that holds the
// focus: taking it back to the list would close it (the command bar, the
// prompt and the rename editor end when they lose the focus).
func (u *Window) inputOpen(tv *tabView) bool {
	return tv.cmdBar.Open || tv.promptBar.Open || tv.crumb.Editing || tv.pattern.Open ||
		tv.list.Renaming() || u.tree.focusReq
}

// linesItem adds menu item it that runs command lines c of button key on
// x: a single line as cmdItem does, several as a sequence, greyed out by
// the first line and while the button runs one.
func (u *Window) linesItem(b *menuBuilder, it widget.MenuItem, x cmdTarget, key seqKey, c cmdLines) {
	if len(c) == 1 {
		u.cmdItem(b, it, x, c[0])
		return
	}
	it.Disabled = it.Disabled || u.commandDisabled(x, c.first()) || u.seqRunning(key)
	var target *cmdTarget
	if key.pinned() {
		target = &x
	}
	b.add(it, func(gtx layout.Context) { u.runLinesOn(gtx, key, c, target, viaMenu) })
}
