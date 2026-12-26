package ui

import (
	"slices"
	"sync"
	"time"

	gioapp "gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/ui/theme"
)

// Job windows: each long job gets a window of its own, owned by the main
// window (it stays above it and is minimized with it). A window shows its
// job on the Progress tab and the jobs waiting behind it on the same target
// volume (lane) on the Queue tab. When its job ends, the window takes over
// the next job of the lane, else it closes. A job that ended with errors
// keeps its window (Errors tab) until it is closed, which forgets the job.
//
// Each window runs on its own goroutine with its own theme (the shaper is
// not safe for concurrent use). It reads the queue through Snapshot and
// controls it through the queue's thread-safe methods; which job it shows is
// decided on the UI goroutine of the main window (syncJobWindows) and read
// under jobWindows.mu.

// autoShowAfter is how long a long-running job runs before its window opens
// by itself, unless jobs.autoOpen says otherwise (F9f).
const autoShowAfter = time.Second

// cascade is the offset of a further window opened while others are open.
const cascade = 32

// jobWindows is the registry of open job windows.
type jobWindows struct {
	mu    sync.Mutex
	open  []*jobWindow
	moved *jobWindow // last moved window, its placement is saved
	// Questions answered in any window (keys of jobQuestion): the snapshot
	// may still show them until the job has taken the answer.
	answered map[any]bool
}

// markAnswered notes that question key was answered. Any goroutine.
func (r *jobWindows) markAnswered(key any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.answered == nil {
		r.answered = map[any]bool{}
	}
	r.answered[key] = true
}

// isAnswered reports whether question key was answered. Any goroutine.
func (r *jobWindows) isAnswered(key any) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.answered[key]
}

// pruneAnswered forgets answered questions no job in snap waits for anymore.
func (r *jobWindows) pruneAnswered(snap []job.Info) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.answered) == 0 {
		return
	}
	pending := map[any]bool{}
	for _, i := range snap {
		if k := questionKey(i); k != nil {
			pending[k] = true
		}
	}
	for k := range r.answered {
		if !pending[k] {
			delete(r.answered, k)
		}
	}
}

// jobWindow is one open job window. job, lane, hook and closing are
// guarded by jobWindows.mu.
type jobWindow struct {
	w       *gioapp.Window
	job     int
	lane    string
	hook    windowHook
	closing bool // its job ended without a successor
}

// jobOf returns the job shown by jw.
func (r *jobWindows) jobOf(jw *jobWindow) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return jw.job
}

// byJob returns the window showing job id, if any.
func (r *jobWindows) byJob(id int) *jobWindow {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, jw := range r.open {
		if jw.job == id && !jw.closing {
			return jw
		}
	}
	return nil
}

// laneShown reports whether a window shows a job of lane.
func (r *jobWindows) laneShown(lane string) bool {
	if lane == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, jw := range r.open {
		if jw.lane == lane && !jw.closing {
			return true
		}
	}
	return false
}

// invalidate redraws all windows. Any goroutine.
func (r *jobWindows) invalidate() {
	r.mu.Lock()
	ws := slices.Clone(r.open)
	r.mu.Unlock()
	for _, jw := range ws {
		jw.w.Invalidate()
	}
}

// placement returns the placement of the last moved open window, else nil.
func (r *jobWindows) placement() *WindowPlacement {
	r.mu.Lock()
	jw := r.moved
	var h windowHook
	if jw != nil {
		h = jw.hook
	}
	r.mu.Unlock()
	if h == nil {
		return nil
	}
	return h.placement()
}

// closeAll closes all windows (on exit).
func (r *jobWindows) closeAll() {
	r.mu.Lock()
	ws := slices.Clone(r.open)
	r.mu.Unlock()
	for _, jw := range ws {
		jw.close()
	}
}

// close closes the window without waiting for it. Window.Perform waits for
// the window's thread, which may itself wait for the main window's thread (an
// owned window activates its owner, for example); that thread does not pump
// messages while the main window's goroutine is in a frame, so a synchronous
// close from there could hang both windows.
func (jw *jobWindow) close() {
	go jw.w.Perform(system.ActionClose)
}

// remove drops jw after its window was destroyed.
func (r *jobWindows) remove(jw *jobWindow) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.open = slices.DeleteFunc(r.open, func(o *jobWindow) bool { return o == jw })
	if r.moved == jw {
		r.moved = nil
	}
}

// retry starts a job for the failed steps of job id (job.Queue.RetryFailed)
// and binds the window showing id, if any, to it; under r.mu, so that sync
// never sees a window without its job. It reports whether a job was started.
func (r *jobWindows) retry(id int, q *job.Queue) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	next, ok := q.RetryFailed(id)
	if !ok {
		return false
	}
	for _, jw := range r.open {
		if jw.job == id && !jw.closing {
			jw.job, jw.lane = next, ""
		}
	}
	return true
}

// syncJobWindows hands each window whose job ended over to the next job of
// its lane (successor), or closes it. A window whose job ended with errors
// stays on it to show them; the next job of the lane gets a window of its
// own. It keeps the lanes current.
func (u *Window) syncJobWindows(snap []job.Info, last int) {
	closing, open := u.jw.sync(snap, last)
	for _, jw := range closing {
		jw.close()
	}
	for _, i := range open {
		u.showJob(i, true)
	}
	u.jw.invalidate()
}

// sync is syncJobWindows on the registry: it rebinds windows and returns
// those to close and the jobs that need a window of their own. last is
// job.Queue.LastID read before snap was taken: a window bound to a later
// job (retry) is skipped, snap is older than its job.
func (r *jobWindows) sync(snap []job.Info, last int) (closing []*jobWindow, open []job.Info) {
	r.mu.Lock()
	defer r.mu.Unlock()
	bound := func(id int) bool {
		for _, jw := range r.open {
			if jw.job == id && !jw.closing {
				return true
			}
		}
		return false
	}
	for _, jw := range r.open {
		if jw.closing || jw.job > last {
			continue
		}
		i := slices.IndexFunc(snap, func(i job.Info) bool { return i.ID == jw.job })
		if i >= 0 && !snap[i].State.Finished() {
			if snap[i].Lane != "" {
				jw.lane = snap[i].Lane
			}
			continue
		}
		if i >= 0 && failed(snap[i]) {
			lane := jw.lane
			jw.lane = "" // the lane goes on without this window
			if next, ok := successor(snap, lane, bound); ok &&
				!slices.ContainsFunc(open, func(o job.Info) bool { return o.ID == next }) {
				open = append(open, snap[slices.IndexFunc(snap, func(i job.Info) bool { return i.ID == next })])
			}
			continue
		}
		if next, ok := successor(snap, jw.lane, bound); ok {
			jw.job = next
			continue
		}
		jw.closing = true
		closing = append(closing, jw)
	}
	return closing, open
}

// successor is the job a window of lane takes over: an unfinished job of
// the lane not shown elsewhere (bound), running ones first, then the first waiting (queueOrder).
func successor(snap []job.Info, lane string, bound func(int) bool) (int, bool) {
	if lane == "" {
		return 0, false
	}
	best := -1
	for k, i := range snap {
		if i.Lane != lane || i.State.Finished() || bound(i.ID) {
			continue
		}
		if best < 0 || (snap[best].State == job.Waiting && i.State != job.Waiting) ||
			((snap[best].State == job.Waiting) == (i.State == job.Waiting) && queueOrder(i, snap[best]) < 0) {
			best = k
		}
	}
	if best < 0 {
		return 0, false
	}
	return snap[best].ID, true
}

// showJobs opens windows for the unfinished jobs that have none (jobs
// waiting behind a shown one of their lane excepted) and brings all job
// windows to the front. It is the command Jobs.
func (u *Window) showJobs() {
	if u.jobs.q == nil {
		return
	}
	snap := u.jobs.q.Snapshot()
	// Running jobs first: the jobs waiting behind them need no window.
	slices.SortStableFunc(snap, func(a, b job.Info) int {
		return boolCmp(a.State == job.Waiting, b.State == job.Waiting)
	})
	for _, i := range snap {
		if jobShowable(i) {
			u.showJob(i, false)
		}
	}
	u.jw.mu.Lock()
	ws := slices.Clone(u.jw.open)
	u.jw.mu.Unlock()
	for _, jw := range ws {
		u.jw.mu.Lock()
		h := jw.hook
		u.jw.mu.Unlock()
		if h != nil {
			h.activate()
		}
	}
}

func boolCmp(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// showJob opens a window for job i unless it has one or waits behind a
// shown job of its lane. An automatic open (auto) gives the keyboard focus
// back to the main window.
func (u *Window) showJob(i job.Info, auto bool) {
	if u.jw.byJob(i.ID) != nil || (i.State == job.Waiting && u.jw.laneShown(i.Lane)) {
		return
	}
	u.openJobWindow(i, auto)
}

// showJobNow opens the window of job id, started at once from a queue
// (job.Queue.StartNow), with the focus. The snapshot may still show it
// waiting on the lane of a shown job.
func (u *Window) showJobNow(id int) {
	if u.jobs.q == nil || u.jw.byJob(id) != nil {
		return
	}
	snap := u.jobs.q.Snapshot()
	if k := slices.IndexFunc(snap, func(i job.Info) bool { return i.ID == id }); k >= 0 && !snap[k].State.Finished() {
		u.openJobWindow(snap[k], false)
	}
}

// openJobWindow opens a window for job i; see showJob.
func (u *Window) openJobWindow(i job.Info, auto bool) {
	if u.onShowJob != nil { // tests
		u.onShowJob(i.ID, auto)
		return
	}
	if !u.jobWindows {
		return
	}
	w := new(gioapp.Window)
	w.Option(gioapp.Title(jobTitle(i)), gioapp.Size(unit.Dp(600), unit.Dp(440)))
	jw := &jobWindow{w: w, job: i.ID, lane: i.Lane}
	u.jw.mu.Lock()
	n := len(u.jw.open)
	u.jw.open = append(u.jw.open, jw)
	u.jw.mu.Unlock()
	var place *WindowPlacement
	if p := u.jobPlacement; p != nil {
		c := *p
		c.X += n * cascade
		c.Y += n * cascade
		c.Maximized = false
		place = &c
	}
	go u.runJobWindow(jw, u.queue(), place, auto, u.hwnd())
}

// runJobWindow is the event loop of a job window.
func (u *Window) runJobWindow(jw *jobWindow, q *job.Queue, place *WindowPlacement, auto bool, owner uintptr) {
	r := &u.jw
	w := jw.w
	face := u.jobFace()
	th := theme.New(face)
	colors := u.jobColors()
	th.SetColors(colors)
	size := u.jobTextSize()
	th.SetTextSize(size)
	icons := u.iconOverrides.Load()
	th.Icons = th.Icons.With(icons)
	view := jobView{reg: r}
	var ops op.Ops
	title := ""
	var caption theme.Colors // the colors of the title bar, once hooked
	attached := false
	// Redraw every second for the elapsed time. A timer, not an InvalidateCmd:
	// executing that while events are queued makes Gio's router replay them,
	// and clicks got lost.
	tick := time.NewTicker(time.Second)
	done := make(chan struct{})
	defer func() {
		tick.Stop()
		close(done)
	}()
	go func() {
		for {
			select {
			case <-tick.C:
				w.Invalidate()
			case <-done:
				return
			}
		}
	}()
	for {
		switch e := w.Event().(type) {
		case gioapp.DestroyEvent:
			r.mu.Lock()
			h, id := jw.hook, jw.job
			r.mu.Unlock()
			r.remove(jw)
			var p *WindowPlacement
			front := false
			if h != nil {
				p = h.placement()
				if c, ok := h.(interface{ closedInFront() bool }); ok {
					front = c.closedInFront()
				}
			}
			u.post(func() {
				if p != nil {
					u.jobPlacement = p
					u.moved.Store(true)
				}
				// Closed in front although the hook brought this window to
				// the front first (win.Hook.ClosedInFront): the focus went
				// to another program.
				if front && u.hook != nil {
					u.hook.activate()
				}
				// Closing the window of an ended job forgets it (its errors
				// were seen); a running job goes on without a window.
				u.forgetJob(id)
			})
			return
		case gioapp.FrameEvent:
			// The theme of the main window (applyTheme), read here: th
			// belongs to this goroutine.
			if c := u.jobColors(); c != colors {
				colors = c
				th.SetColors(c)
			}
			r.mu.Lock()
			h := jw.hook
			r.mu.Unlock()
			syncCaption(h, colors, &caption)
			if s := u.jobTextSize(); s != size {
				size = s
				th.SetTextSize(s)
			}
			if f := u.jobFace(); f != face {
				face = f
				th.SetFace(f)
			}
			if o := u.iconOverrides.Load(); o != icons {
				icons = o
				th.Icons = th.Icons.With(o) // a set of this goroutine
			}
			gtx := gioapp.NewContext(&ops, e)
			snap := q.Snapshot()
			id := r.jobOf(jw)
			k := slices.IndexFunc(snap, func(i job.Info) bool { return i.ID == id })
			if k >= 0 {
				i := snap[k]
				// Not w.Option(gioapp.Title): Gio's Configure also shows and
				// activates the window, which waits for the owner's thread;
				// with the main window waiting for this one (closing it) both
				// hung. The hook sets the title asynchronously.
				if t := jobTitle(i); t != title {
					r.mu.Lock()
					h := jw.hook
					r.mu.Unlock()
					if s, ok := h.(interface{ setTitle(string) }); ok {
						title = t
						s.setTitle(t)
					}
				}
				view.Layout(gtx, th, q, i, queued(snap, i))
			} else {
				theme.Fill(gtx, th.Bg, gtx.Constraints.Max)
			}
			e.Frame(gtx.Ops)
			if view.closed {
				view.closed = false
				w.Perform(system.ActionClose)
			}
			if started := view.started; len(started) > 0 {
				view.started = nil
				u.post(func() {
					for _, id := range started {
						u.showJobNow(id)
					}
				})
			}
			if view.retry {
				view.retry = false
				if r.retry(id, q) {
					view.tab = tabProgress
					w.Invalidate()
					u.post(u.jobsChanged)
				}
			}
			if view.raise { // a question waits in this window
				r.mu.Lock()
				h := jw.hook
				r.mu.Unlock()
				if h != nil { // else in a later frame, once attached
					view.raise = false
					h.activate()
				}
			}
		default:
			if attached {
				continue
			}
			h := attachHook(e, func() {
				r.mu.Lock()
				r.moved = jw
				r.mu.Unlock()
				u.moved.Store(true) // the session saves the placement
				u.invalidate()
			})
			if h == nil {
				continue
			}
			attached = true
			if o, ok := h.(interface{ setOwner(uintptr) }); ok && owner != 0 {
				o.setOwner(owner)
			}
			if place != nil {
				h.setPlacement(*place)
			}
			syncCaption(h, colors, &caption)
			r.mu.Lock()
			jw.hook = h
			r.mu.Unlock()
			if auto {
				// Gio activates every new window; an automatic open gives the
				// focus back so typing goes on in the main window. Not if the job
				// asks a question: that is answered here.
				u.post(func() {
					if u.hook != nil && !u.jobAsks(r.jobOf(jw)) {
						u.hook.activate()
					}
				})
			}
		}
	}
}

// queued returns the jobs waiting behind i on its lane, oldest first.
func queued(snap []job.Info, i job.Info) []job.Info {
	var w []job.Info
	if i.Lane == "" {
		return nil
	}
	for _, o := range snap {
		if o.ID != i.ID && o.Lane == i.Lane && o.State == job.Waiting {
			w = append(w, o)
		}
	}
	slices.SortFunc(w, queueOrder)
	return w
}

// queueOrder orders jobs by their place on the waiting list of their lane
// (job.Info.Queued); jobs not on it yet come last, the oldest first.
func queueOrder(a, b job.Info) int {
	switch {
	case a.Queued == b.Queued:
		return a.ID - b.ID
	case a.Queued == 0:
		return 1
	case b.Queued == 0:
		return -1
	}
	return a.Queued - b.Queued
}

// autoShowJobs opens the windows of long-running jobs (autoShowDue) and
// schedules a frame for the next one becoming due.
func (u *Window) autoShowJobs(gtx layout.Context) {
	q := u.jobs.q
	if q == nil || q.Active() == 0 {
		return
	}
	if u.jobs.autoShown == nil {
		u.jobs.autoShown = map[int]bool{}
	}
	snap := q.Snapshot()
	// A job asking in the main window gets no window meanwhile: the question
	// would be covered by it or move into it. After the answer the job gets
	// autoShowAfter again, so a job that then ends at once opens none.
	if u.jobs.quiet == nil {
		u.jobs.quiet = map[int]time.Time{}
	}
	if u.jobs.asking != nil {
		u.jobs.quiet[u.jobs.askingID] = gtx.Now
	}
	for id := range u.jobs.tabAsks { // asking in a tab (U3d)
		u.jobs.quiet[id] = gtx.Now
	}
	for id := range u.jobs.quiet {
		if !slices.ContainsFunc(snap, func(i job.Info) bool { return i.ID == id }) {
			delete(u.jobs.quiet, id)
		}
	}
	due, next := u.autoOpenDue(snap, gtx.Now)
	for _, id := range due {
		if k := slices.IndexFunc(snap, func(i job.Info) bool { return i.ID == id }); k >= 0 {
			u.showJob(snap[k], true)
		}
	}
	u.wakeAt(next)
}

// autoOpenDue is autoShowDue with the delay of jobs.autoOpen (F9f): none
// with never. Jobs ending with errors still open their windows (jobDone).
func (u *Window) autoOpenDue(snap []job.Info, now time.Time) (due []int, next time.Time) {
	after, on := u.settings.Jobs.AutoOpenAfter()
	if !on {
		return nil, time.Time{}
	}
	return autoShowDue(snap, now, after, u.jobs.autoShown, u.jobs.quiet)
}

// autoOpenLaneWait is how long the window of a copy or move that still checks
// its sources waits for the job to run or to join the queue of its drive
// (job.Info.Lane): behind a shown job it needs no window. A check that hangs
// shows the job after all.
const autoOpenLaneWait = 5 * time.Second

// autoShowDue returns the jobs in snap that became due for a window at now:
// long-running kinds of jobs unfinished after (jobs.autoOpen) once
// they were queued, not due before. Due jobs are marked in shown; jobs gone from
// snap are forgotten. next is when the next job becomes due (zero if none).
// quiet (may be nil) moves the start of a job later, e.g. to the answer of
// a question asked in the main window. A copy or move whose drive is not known
// yet waits for it, up to autoOpenLaneWait.
func autoShowDue(snap []job.Info, now time.Time, after time.Duration, shown map[int]bool, quiet map[int]time.Time) (due []int, next time.Time) {
	present := map[int]bool{}
	for _, i := range snap {
		present[i.ID] = true
		if i.State.Finished() || shown[i.ID] {
			continue
		}
		switch i.Spec.Kind {
		case job.Copy, job.Move, job.Delete, job.Recycle, job.Undo, job.BulkRename, job.Restore, job.Grant:
		default:
			continue
		}
		from := i.Started
		if t := quiet[i.ID]; t.After(from) {
			from = t
		}
		wait := after
		if i.State == job.Waiting && i.Lane == "" && (i.Spec.Kind == job.Copy || i.Spec.Kind == job.Move) {
			wait = max(wait, autoOpenLaneWait)
		}
		at := from.Add(wait)
		if !now.Before(at) {
			shown[i.ID] = true
			due = append(due, i.ID)
		} else if next.IsZero() || at.Before(next) {
			next = at
		}
	}
	for id := range shown {
		if !present[id] {
			delete(shown, id)
		}
	}
	return due, next
}

// wakeAt redraws the main window at t (zero: nothing to do). It uses a
// timer rather than an op.InvalidateCmd: executing that early in a frame
// while events are queued makes Gio's router replay them, and a click on the
// status bar got lost.
func (u *Window) wakeAt(t time.Time) {
	if t.IsZero() || t.Equal(u.jobs.wakeAt) {
		return
	}
	u.jobs.wakeAt = t
	if u.jobs.wake != nil {
		u.jobs.wake.Stop()
	}
	u.jobs.wake = time.AfterFunc(time.Until(t), u.invalidate)
}

// jobAsks reports whether job id waits for an answer.
func (u *Window) jobAsks(id int) bool {
	if u.jobs.q == nil {
		return false
	}
	for _, i := range u.jobs.q.Snapshot() {
		if i.ID == id {
			return questionKey(i) != nil
		}
	}
	return false
}
