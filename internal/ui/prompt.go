package ui

import (
	"errors"
	"image"
	"maps"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// promptState is a command line waiting for the answer to one of its
// {prompt:…} placeholders. The prompt bar of the target's pane asks; the
// prompts of a line are asked one after the other.
type promptState struct {
	x       cmdTarget
	line    string
	answers map[string]string // given so far, by label
	label   string            // the prompt asked now
	done    func(error)       // gets the outcome once the line has run
	owner   *cmdSeq           // sequence the line runs in, nil if none
	run     *cmdRun           // the line with the answer submitted last, nil: none
}

// runAnswered runs line on x with the answers given so far. ctxDone gets
// the outcome of a command finishing in the background; done is the
// caller's, kept for the prompts still to come.
func (u *Window) runAnswered(gtx layout.Context, x cmdTarget, line string, answers map[string]string, done, ctxDone func(error)) error {
	if u.blockedByQuestion(x, line) {
		return notHere(strings.Fields(line)[0]) // the tab waits for an answer (U3b)
	}
	err := commands.Run(&cmdCtx{cmdTarget: x, u: u, gtx: gtx, done: ctxDone, answers: answers, owner: u.jobOwner, line: line}, line)
	if dlog.Enabled(dlog.Debug) {
		logCommand(x, line, err)
	}
	var pe *command.PromptError
	if errors.As(err, &pe) {
		u.askPrompt(x, line, answers, pe, done)
		return errPending
	}
	return err
}

// askPrompt opens the prompt bar of x's pane for prompt pe of line. An open
// command bar there closes: the line moved on to the prompt.
func (u *Window) askPrompt(x cmdTarget, line string, answers map[string]string, pe *command.PromptError, done func(error)) {
	tv := x.p.tv
	old := u.prompt
	if old != nil && old.x.p.tv != tv {
		old.x.p.tv.promptBar.Close()
	}
	if old != nil && old.owner != u.jobOwner && !old.run.active() {
		u.endSeq(old.owner) // its line is dropped
	}
	tv.cmdBar.Close()
	u.prompt = &promptState{x: x, line: line, answers: answers, label: pe.Label, done: done, owner: u.jobOwner}
	tv.promptPending = false
	tv.promptBar.Show(pe.Default)
	u.invalidate()
}

// layoutPromptBar draws the prompt bar of pane p. A submitted answer is
// used at the start of the next frame (runPromptBar). Esc or losing the
// focus closes the bar and drops the line; one that runs already is only
// cancelled by Esc.
func (u *Window) layoutPromptBar(gtx layout.Context, p paneParts) layout.Dimensions {
	tv := p.tv
	st := u.prompt
	if !tv.promptBar.Open || st == nil || st.x.p.tv != tv {
		tv.promptBar.Close()
		return layout.Dimensions{}
	}
	tv.promptBar.Info = u.runInfo(st.run, gtx.Now, "")
	if s, ok := tv.promptBar.Layout(gtx, u.th, st.label+":"); ok {
		tv.promptText, tv.promptPending = s, true
		gtx.Execute(op.InvalidateCmd{})
	}
	if !tv.promptBar.Open {
		u.prompt = nil
		if st.run.active() {
			if tv.promptBar.Left() != widget.LeaveEscape {
				return layout.Dimensions{} // promptDone ends it
			}
			u.cancelRun(tv, st.run)
		}
		u.endSeq(st.owner) // cancelled: nothing runs, nothing is reported
		return layout.Dimensions{}
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, tv.promptBar.Height(gtx, u.th))}
}

// runPromptBar runs the line of the prompt bar of pane p again with the
// submitted answer: it asks the next prompt, runs or shows why it failed
// below the input, which stays. While the line runs, Enter does nothing.
func (u *Window) runPromptBar(gtx layout.Context, p paneParts) {
	tv := p.tv
	if !tv.promptPending {
		return
	}
	tv.promptPending = false
	st := u.prompt
	if st == nil || st.x.p.tv != tv || !tv.promptBar.Open || st.run.active() {
		return
	}
	answers := maps.Clone(st.answers)
	if answers == nil {
		answers = map[string]string{}
	}
	answers[st.label] = tv.promptText
	st.answers = answers
	tv.promptBar.Hint = "" // of the answer before
	run := &cmdRun{start: gtx.Now, waiting: true}
	st.run = run
	x := st.x
	x.run = run
	finish := func(err error) { u.promptDone(tv, st, err) }
	u.jobOwner = st.owner // jobs of the line belong to its sequence
	err := u.runAnswered(gtx, x, st.line, answers, st.done, finish)
	u.jobOwner = nil
	if !errors.Is(err, errPending) {
		finish(err) // else the next prompt asks, or the background check runs
	}
}

// promptDone ends the line of prompt st with outcome err: an error shows
// below the input, which stays; success closes the bar and tells the
// caller of the line.
func (u *Window) promptDone(tv *tabView, st *promptState, err error) {
	defer u.invalidate()
	st.run.waiting = false
	open := tv.promptBar.Open && u.prompt == st
	if err != nil {
		if open {
			tv.promptBar.Hint = i18n.ErrText(err)
			return
		}
		if !isDisabled(err) { // closed while the check ran
			u.cmdError(st.x, st.line, err)
		}
		u.endSeq(st.owner)
		return
	}
	if u.prompt == st {
		u.prompt = nil
	}
	if open {
		tv.promptBar.Close()
		// Back to the list, unless the command moved the focus elsewhere.
		if !tv.crumb.Editing && !u.tree.focusReq && !tv.pattern.Open && !tv.list.Renaming() {
			u.focusList = true
		}
	}
	if st.done != nil {
		st.done(nil)
	}
}

// logCommand writes command line, run on x with outcome err, to the log
// at level Debug: where it came from, and why it failed at once.
func logCommand(x cmdTarget, line string, err error) {
	s := "command: " + line
	if x.via != "" {
		s += " (" + x.via + ")"
	}
	var pe *command.PromptError
	switch {
	case err == nil, errors.Is(err, errPending):
	case errors.As(err, &pe):
		s += ": asks " + pe.Label
	default:
		s += ": failed: " + err.Error()
	}
	dlog.Debugf("%s", s)
}
