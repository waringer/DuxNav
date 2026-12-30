package ui

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
)

// Commands that check something in the background (cmdCtx.later) show that
// they run and do not start twice (F11k). All of this lives on the UI thread.

// cmdRun is a line submitted in the command bar or the prompt bar: only its
// own outcome closes the bar or shows there, and Esc cancels it.
type cmdRun struct {
	start     time.Time
	waiting   bool // its outcome is still to come
	cancelled bool // by Esc: its outcome is dropped
	woken     bool // a redraw at busyCursorDelay was asked for
}

// runningInfo is the info line of a bar whose line runs.
const runningInfo i18n.Msg = "Running… Esc cancels"

// active reports whether r (nil: none) waits for its outcome.
func (r *cmdRun) active() bool { return r != nil && r.waiting }

// runInfo returns the info line of the bar of r: runningInfo once r has
// waited for busyCursorDelay at now, else info.
func (u *Window) runInfo(r *cmdRun, now time.Time, info string) string {
	if !r.active() {
		return info
	}
	if rest := r.start.Add(busyCursorDelay).Sub(now); rest > 0 {
		if !r.woken {
			r.woken = true
			u.wakeAfter(rest)
		}
		return info
	}
	return i18n.T(runningInfo)
}

// cancelRun drops the outcome of r, whose bar in tv was closed by Esc. What
// its check does in the background goes on.
func (u *Window) cancelRun(tv *tabView, r *cmdRun) {
	r.waiting, r.cancelled = false, true
	tv.waiting = slices.DeleteFunc(tv.waiting, func(w *waitingCmd) bool { return w.run == r })
	u.invalidate()
}

// barRun is the line that runs for the open command or prompt bar of tv, nil
// if none: the bar shows it.
func (u *Window) barRun(tv *tabView) *cmdRun {
	switch {
	case tv.cmdBar.Open && tv.cmdRun.active():
		return tv.cmdRun
	case tv.promptBar.Open && u.prompt != nil && u.prompt.x.p.tv == tv && u.prompt.run.active():
		return u.prompt.run
	}
	return nil
}

// waitingCmd is a command waiting for its background check, with what it
// works on.
type waitingCmd struct {
	line         string
	answers      map[string]string
	items        []string
	entry        string
	tree         bool
	node         *app.Node
	source, dest string // the folders of both listers
	start        time.Time
	run          *cmdRun // nil if not from a bar
}

// same reports whether w and o do the same.
func (w *waitingCmd) same(o *waitingCmd) bool {
	return w.line == o.line && w.entry == o.entry && w.tree == o.tree && w.node == o.node &&
		w.source == o.source && w.dest == o.dest &&
		maps.Equal(w.answers, o.answers) && slices.Equal(w.items, o.items)
}

// errStillRunning is returned for a command that waits already; there is
// nothing to do then (command.ErrDisabled).
type errStillRunning string

func (e errStillRunning) Error() string        { return string(e) + " is still running" }
func (e errStillRunning) ErrText() string      { return i18n.Tf("%s is still running", string(e)) }
func (e errStillRunning) Is(target error) bool { return target == command.ErrDisabled }

// beginWaiting notes at the tab of c that its command waits; end takes it
// off again. It fails if the same command waits there already.
func (c *cmdCtx) beginWaiting() (end func(), err error) {
	dest, _ := c.Dest()
	w := &waitingCmd{line: c.line, answers: c.answers, items: c.Items(), entry: c.entry, tree: c.tree, node: c.node,
		source: c.p.l.Path, dest: dest, start: time.Now(), run: c.run}
	tv := c.u.view(c.p.l)
	if slices.ContainsFunc(tv.waiting, w.same) {
		name, _, _ := strings.Cut(strings.TrimSpace(c.line), " ")
		return nil, errStillRunning(name)
	}
	tv.waiting = append(tv.waiting, w)
	c.u.invalidate()
	return func() {
		tv.waiting = slices.DeleteFunc(tv.waiting, func(o *waitingCmd) bool { return o == w })
		c.u.invalidate()
	}, nil
}

// waitShown returns the command that has waited longest in tab l, for
// busyCursorDelay at least at now, leaving out that of skip (nil: none);
// like loadShown.
func (u *Window) waitShown(l *app.Lister, now time.Time, skip *cmdRun) (*waitingCmd, bool) {
	tv := u.view(l)
	i := slices.IndexFunc(tv.waiting, func(w *waitingCmd) bool { return skip == nil || w.run != skip })
	if i < 0 {
		return nil, false
	}
	w := tv.waiting[i]
	if rest := w.start.Add(busyCursorDelay).Sub(now); rest > 0 {
		if s := &tv.loading; !s.waitWoken.Equal(w.start) {
			s.waitWoken = w.start
			u.wakeAfter(rest)
		}
		return nil, false
	}
	return w, true
}
