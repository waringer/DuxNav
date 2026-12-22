// Package job runs file operations (copy, move, delete, ...) as jobs in a
// queue: in the background, with progress, pause, cancellation, conflict
// questions and an I/O limit per volume. It knows nothing about the UI; the
// UI reads snapshots and is told about changes through callbacks.
package job

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/stage"
	"github.com/waringer/DuxNav/internal/vfs"
)

// FS is what the queue needs from a provider. The one of an elevated helper
// process stands in for it once a job runs elevated (Config.Elevate).
type FS interface {
	vfs.Provider
	vfs.Writer
}

// Config wires a queue to the platform.
type Config struct {
	FS FS
	// Elevate returns the file system of the elevated helper, starting it
	// (with a UAC prompt) if needed; release ends the job's use of it. The
	// helper accepts only paths in roots and below them (Spec.roots). nil:
	// jobs cannot run elevated.
	Elevate func(ctx context.Context, roots []string) (fsys FS, release func(), err error)
	// Volume identifies the volume of a path (platform.VolumeOf).
	Volume func(path string) (platform.Volume, error)
	// FinalPath resolves junctions and links on the way to an existing
	// path (platform.FinalPath); used to refuse copying a folder into
	// itself through a junction, or a file by a link to it.
	FinalPath func(path string) (string, error)
	// FileID and Stamp read the identity of an entry and its state
	// (platform.FileID, platform.Stamp), without following a link.
	FileID func(path string) (platform.FileIdentity, uint32, error)
	Stamp  func(path string) (platform.FileStamp, error)
	// Recycle moves paths into the recycle bin; nil: not supported. It
	// calls done for each of paths that is gone, with its path in the
	// recycle bin ("" if it was deleted permanently). It returns ErrNoBin
	// instead of deleting a path that cannot go there.
	Recycle func(ctx context.Context, paths []string, done func(orig, bin string)) error
	// Link creates the shortcut lnk to target; nil: not supported. It must
	// return soon after ctx ends.
	Link func(ctx context.Context, lnk, target string) error
	// Slots is the number of parallel file operations a volume takes.
	Slots func(platform.VolumeKind) int
	// OnChange is called after changes, at most about ten times a second,
	// from a queue goroutine.
	OnChange func()
	// OnDone is called once for each finished job, from its goroutine.
	OnDone func(Info)
}

// ErrDeclined is returned by Config.Recycle when the user declined a
// question of the system (delete permanently what does not fit into the
// recycle bin?). The paths it left stay where they are, without an error.
// It is the same error as the elevated helper's.
var ErrDeclined = elevate.ErrDeclined

// ErrNoBin is returned by Config.Recycle when one of the paths cannot go to
// the recycle bin; that one is left. It is the same error as the elevated
// helper's.
var ErrNoBin = elevate.ErrNoBin

// DefaultSlots: SSDs take parallel I/O well, spinning and removable disks
// do not, network shares are limited by latency rather than the device.
func DefaultSlots(k platform.VolumeKind) int {
	switch k {
	case platform.VolumeSSD:
		return 8
	case platform.VolumeNetwork:
		return 4
	}
	return 1
}

// Queue runs jobs.
type Queue struct {
	cfg Config
	lim *limiter

	mu     sync.Mutex
	jobs   []*job
	nextID int
	lanes  map[string]*lane // one running copy per target volume
	closed bool             // Close began: no job starts any more

	wg    sync.WaitGroup
	dirty chan struct{}
	stop  chan struct{}
	once  sync.Once
}

// New starts a queue.
func New(cfg Config) *Queue {
	if cfg.Volume == nil {
		cfg.Volume = platform.VolumeOf
	}
	if cfg.FinalPath == nil {
		cfg.FinalPath = platform.FinalPath
	}
	if cfg.FileID == nil {
		cfg.FileID = platform.FileID
	}
	if cfg.Stamp == nil {
		cfg.Stamp = platform.Stamp
	}
	if cfg.Slots == nil {
		cfg.Slots = DefaultSlots
	}
	q := &Queue{
		cfg:   cfg,
		lim:   newLimiter(cfg.Slots),
		lanes: map[string]*lane{},
		dirty: make(chan struct{}, 1),
		stop:  make(chan struct{}),
	}
	go q.notifier()
	return q
}

// Add queues a job and returns its ID; after Close began no job starts
// and it returns 0.
func (q *Queue) Add(s Spec) int { return q.add(s, 0) }

// add queues a job; a finished job replace (if not 0) is dropped at the
// same time.
func (q *Queue) add(s Spec, replace int) int {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		dlog.Printf("jobs: not started, the queue is closed: %v", s.Kind)
		return 0
	}
	ctx, cancel := context.WithCancel(context.Background())
	q.nextID++
	j := &job{q: q, id: q.nextID, spec: s, ctx: ctx, cancel: cancel, policy: s.Policy,
		answer: make(chan Resolution, 1), errAnswer: make(chan ErrorAction, 1), started: time.Now()}
	q.jobs = append(q.jobs, j)
	q.wg.Add(1) // before Close can go on to wait
	var unstage []string
	if replace != 0 {
		unstage = q.forgetLocked(replace)
	}
	q.mu.Unlock()
	if dlog.Enabled(dlog.Debug) {
		logStart(j.id, s)
	}
	removeStaged(unstage)
	go j.run()
	q.changed()
	return j.id
}

func (q *Queue) find(id int) *job {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.id == id {
			return j
		}
	}
	return nil
}

// Pause holds a job between files (and within large ones).
func (q *Queue) Pause(id int) {
	if j := q.find(id); j != nil {
		j.setPaused(true)
	}
}

// Resume continues a paused job.
func (q *Queue) Resume(id int) {
	if j := q.find(id); j != nil {
		j.setPaused(false)
	}
}

// Cancel stops a job. Entries already done stay done; a file being copied
// is removed again.
func (q *Queue) Cancel(id int) {
	if j := q.find(id); j != nil {
		j.cancel()
		marksSeq.Add(1)
		q.changed()
	}
}

// CancelAll cancels every job.
func (q *Queue) CancelAll() {
	q.mu.Lock()
	jobs := append([]*job(nil), q.jobs...)
	q.mu.Unlock()
	for _, j := range jobs {
		j.cancel()
	}
	marksSeq.Add(1)
	q.changed()
}

// Resolve answers the pending conflict of a job.
func (q *Queue) Resolve(id int, r Resolution) {
	j := q.find(id)
	if j == nil || r.Policy == Ask {
		return
	}
	select {
	case j.answer <- r:
	default:
	}
}

// Answer answers the pending failure of a job.
func (q *Queue) Answer(id int, a ErrorAction) {
	if j := q.find(id); j != nil {
		select {
		case j.errAnswer <- a:
		default:
		}
	}
}

// Snapshot returns all jobs, oldest first, finished ones included.
func (q *Queue) Snapshot() []Info {
	q.mu.Lock()
	jobs := append([]*job(nil), q.jobs...)
	q.mu.Unlock()
	out := make([]Info, len(jobs))
	for i, j := range jobs {
		out[i] = j.info()
	}
	return out
}

// LastID returns the ID of the newest job ever added (0: none). Read before
// Snapshot, every job up to it that the snapshot lacks is gone.
func (q *Queue) LastID() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.nextID
}

// Active returns the number of jobs that have not finished.
func (q *Queue) Active() int {
	n := 0
	for _, i := range q.Snapshot() {
		if !i.State.Finished() {
			n++
		}
	}
	return n
}

// Forget drops the finished job id from the snapshots; unfinished jobs stay.
func (q *Queue) Forget(id int) {
	q.mu.Lock()
	n := len(q.jobs)
	unstage := q.forgetLocked(id)
	gone := len(q.jobs) < n
	q.mu.Unlock()
	removeStaged(unstage)
	if gone {
		q.changed()
	}
}

// forgetLocked drops the finished job id and returns the staging folders
// no job uses any longer. q.mu is held.
func (q *Queue) forgetLocked(id int) (unstage []string) {
	var gone []*job
	q.jobs = slices.DeleteFunc(q.jobs, func(j *job) bool {
		if j.id == id && j.state().Finished() {
			gone = append(gone, j)
			return true
		}
		return false
	})
	for _, g := range gone {
		dir := g.spec.Staged
		if dir == "" || slices.ContainsFunc(q.jobs, func(j *job) bool { return j.spec.Staged == dir }) {
			continue
		}
		unstage = append(unstage, dir)
	}
	return unstage
}

// removeStaged removes staging folders in the background.
func removeStaged(dirs []string) {
	for _, d := range dirs {
		go stage.Remove(d)
	}
}

// RetryFailed starts a job that repeats the failed steps (Error.Redo) of
// the finished job id and forgets id; the new job takes its place in the
// snapshots at once. It reports false if id has not finished or nothing
// of it can be repeated.
func (q *Queue) RetryFailed(id int) (int, bool) {
	old := q.find(id)
	if old == nil {
		return 0, false
	}
	i := old.info()
	if !i.State.Finished() {
		return 0, false
	}
	items := redoItems(i.Errors)
	if len(items) == 0 {
		return 0, false
	}
	s := Spec{Kind: i.Spec.Kind, Dest: i.Spec.Dest, Policy: i.Spec.Policy, AskErrors: i.Spec.AskErrors, Staged: i.Spec.Staged, Bin: i.Spec.Bin, LinkType: i.Spec.LinkType, Relative: i.Spec.Relative, KeepHardLinks: i.Spec.KeepHardLinks, DeleteNoBin: i.Spec.DeleteNoBin}
	if s.Kind == Restore {
		r := RestoreSpec(items)
		r.Policy, r.AskErrors = s.Policy, s.AskErrors
		nid := q.add(r, id)
		return nid, nid != 0
	}
	if s.Kind == Undo {
		u, ok := UndoSpec(redoSteps(i.Spec.Undo, items))
		if !ok {
			return 0, false
		}
		u.Policy, u.AskErrors, u.DeleteNoBin = s.Policy, s.AskErrors, s.DeleteNoBin
		nid := q.add(u, id)
		return nid, nid != 0
	}
	for _, it := range items {
		s.Sources = append(s.Sources, it.Src)
	}
	if s.Kind == Copy || s.Kind == Move {
		s.Items = items
	}
	nid := q.add(s, id)
	return nid, nid != 0
}

// redoSteps returns the steps of an Undo that items (its Redo items)
// repeat: a step of its own with its stamp, checked again; an entry within
// the To of a step, a step of the same kind for it, unchecked.
func redoSteps(steps []UndoStep, items []Item) []UndoStep {
	var out []UndoStep
	for _, it := range items {
		for _, u := range steps {
			if samePath(u.To, it.Src) {
				out = append(out, u)
				break
			}
			if (u.Op == UndoMove || u.Op == UndoRecycle) && within(it.Src, u.To) {
				out = append(out, UndoStep{Op: u.Op, From: it.Dst, To: it.Src})
				break
			}
		}
	}
	return out
}

// redoItems returns the Redo items of errs without duplicates and without
// items within another one of the same sort (copy or removal).
func redoItems(errs []Error) []Item {
	var all []Item
	for _, e := range errs {
		if e.Redo != nil {
			all = append(all, *e.Redo)
		}
	}
	var out []Item
	for k, it := range all {
		covered := false
		for n, o := range all {
			if n == k || (o.Dst == "") != (it.Dst == "") || !within(it.Src, o.Src) {
				continue
			}
			// o covers it unless they are the same entry and it comes first.
			if !samePath(it.Src, o.Src) || n < k {
				covered = true
				break
			}
		}
		if !covered {
			out = append(out, it)
		}
	}
	return out
}

// Wait waits until all jobs have ended or the timeout passed and reports
// whether they ended.
func (q *Queue) Wait(timeout time.Duration) bool {
	done := make(chan struct{})
	go func() { q.wg.Wait(); close(done) }()
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

// Close cancels all jobs, waits for them (at most timeout) and stops the
// queue. It removes the staging folders of the jobs only when all ended: a
// job still running may read from them; stage.Sweep removes them on the next
// start. No job starts after Close began (Add returns 0).
func (q *Queue) Close(timeout time.Duration) {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.CancelAll()
	ended := q.Wait(timeout)
	q.once.Do(func() { close(q.stop) })
	if !ended {
		dlog.Printf("jobs: still running after %v; staging folders are left for the next start", timeout)
		return
	}
	q.mu.Lock()
	var dirs []string
	for _, j := range q.jobs {
		if d := j.spec.Staged; d != "" && !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	q.mu.Unlock()
	for _, d := range dirs {
		stage.Remove(d)
	}
}

func (q *Queue) changed() {
	select {
	case q.dirty <- struct{}{}:
	default:
	}
}

// notifier calls OnChange after changes (throttled) and, while jobs run,
// regularly for the throughput.
func (q *Queue) notifier() {
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-q.stop:
			return
		case <-q.dirty:
		case now := <-tick.C:
			if !q.updateRates(now) {
				continue
			}
		}
		if q.cfg.OnChange != nil {
			q.cfg.OnChange()
		}
		select {
		case <-q.stop:
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// updateRates smooths the throughput of running jobs and reports whether
// any job runs.
func (q *Queue) updateRates(now time.Time) bool {
	q.mu.Lock()
	jobs := append([]*job(nil), q.jobs...)
	q.mu.Unlock()
	running := false
	for _, j := range jobs {
		if j.state() != Running {
			continue
		}
		running = true
		done := j.bytesDone.Load()
		j.mu.Lock()
		if !j.lastTick.IsZero() {
			inst := float64(done-j.lastBytes) / now.Sub(j.lastTick).Seconds()
			if j.rate == 0 {
				j.rate = inst
			} else {
				j.rate = 0.7*j.rate + 0.3*inst
			}
		}
		j.lastTick, j.lastBytes = now, done
		j.sample(now)
		j.mu.Unlock()
	}
	return running
}

// job is the state of one job. Counters are atomic; the rest is guarded
// by mu.
type job struct {
	q      *Queue
	id     int
	spec   Spec
	ctx    context.Context
	cancel context.CancelFunc

	files, filesDone, bytes, bytesDone atomic.Int64
	scanning                           atomic.Bool
	queuePos                           atomic.Int32 // place on the waiting list of the lane (Info.Queued)
	bypass                             bool         // StartNow: runs past its lane and the limiter (guarded by Queue.mu)
	slotWaits, slotHolds               atomic.Int32 // workers waiting for or holding limiter slots
	sysSince                           atomic.Int64 // waits for the system since (Unix ns); 0: not waiting

	askMu     sync.Mutex // one question (conflict or failure) at a time
	errAnswer chan ErrorAction
	answer    chan Resolution
	big       sync.Mutex  // large files one after another
	shared    sharedFiles // Spec.KeepHardLinks: files with more names, by identity
	claimMu   sync.Mutex
	claimed   map[string]chan struct{} // targets a worker is writing, closed when done

	mu        sync.Mutex
	st        State
	paused    bool
	resume    chan struct{}
	policy    Policy
	conflict  *Conflict
	failure   *Failure
	skipErrs  bool          // SkipAllErrors was chosen
	noSkip    bool          // failures cannot be skipped (Failure.NoSkip)
	delMore   bool          // more entries wait to be asked about (Failure.CanDeleteAll)
	delAll    bool          // DeleteAll was chosen
	current   string        // shown while no file is in work: what was reported last
	curSize   int64         // of current (files only)
	curDone   int64         // of curSize
	active    []*activeFile // files being copied, the oldest first; that one is shown
	lane      string
	running   time.Time
	errs      []Error    // only appended to: snapshots share it
	undo      []UndoStep // like results and touched not changed once the job ended (info)
	undoAt    stepIndex  // finds the steps of undo while the job runs
	results   []string
	removed   map[string]bool // sources of a staged move the job removed (pathKey)
	touched   []string
	started   time.Time
	ended     time.Time
	rate      float64
	lastTick  time.Time
	lastBytes int64
	history   []float32
	histHead  int                        // oldest value once history is full (ring buffer)
	histAt    time.Time                  // when the next value is due
	inflight  map[int]context.CancelFunc // files being copied (Skip)
	flightSeq int
	elevated  FS     // the helper's file system after RetryElevated, nil before
	unlease   func() // ends the use of the helper (Config.Elevate)
	marks     marks  // tops of a copy or move that are not done (Queue.Marks)

	touchedKeys map[string]bool // pathKey of each of touched, while the job runs
}

func (j *job) state() State {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.st
}

func (j *job) info() Info {
	j.mu.Lock()
	defer j.mu.Unlock()
	st := j.st
	if st == Running && j.paused {
		st = Paused
	}
	current, curSize, curDone := j.current, j.curSize, j.curDone
	if len(j.active) > 0 {
		f := j.active[0]
		current, curSize, curDone = f.path, f.size, f.done.Load()
	}
	i := Info{
		ID: j.id, Spec: j.spec, State: st, Scanning: j.scanning.Load(),
		Files: j.files.Load(), FilesDone: j.filesDone.Load(),
		Bytes: j.bytes.Load(), BytesDone: j.bytesDone.Load(),
		Current: current, CurrentSize: curSize, CurrentDone: curDone, Rate: j.rate,
		Errors: j.errs[:len(j.errs):len(j.errs)], Conflict: j.conflict, Failure: j.failure,
		Started: j.started, Running: j.running, Ended: j.ended, Lane: j.lane, Queued: int(j.queuePos.Load()),
		DriveBusy:  j.slotWaits.Load() > 0 && j.slotHolds.Load() == 0,
		SystemBusy: j.systemBusy(),
		Cancelling: j.ctx.Err() != nil && !st.Finished(),
		History:    j.historyCopy(), Elevated: j.elevated != nil,
	}
	if st.Finished() {
		// Not copied, and not given out before: a job of many files has as
		// many steps, and the UI takes snapshots all the time.
		i.Results, i.Touched, i.Undo = j.results, j.touched, j.undo
	}
	return i
}

func (j *job) setState(s State) {
	j.mu.Lock()
	j.st = s
	if s == Running && j.running.IsZero() {
		j.running = time.Now()
	}
	if s.Finished() {
		j.ended = time.Now()
		j.current = ""
		marksSeq.Add(1) // Marks leaves it out now
	}
	after, errs := j.ended.Sub(j.started), len(j.errs)
	j.mu.Unlock()
	if s.Finished() && dlog.Enabled(dlog.Debug) {
		dlog.Debugf("job %d: %v after %v, %d of %d files, %d errors", j.id, s, after.Round(time.Millisecond), j.filesDone.Load(), j.files.Load(), errs)
	}
	j.q.changed()
}

func (j *job) setPaused(p bool) {
	j.mu.Lock()
	if p != j.paused {
		j.paused = p
		if p {
			j.resume = make(chan struct{})
		} else {
			close(j.resume)
		}
	}
	j.mu.Unlock()
	j.q.changed()
}

// slotWaitShown is how long a job waits for a slot before Info.DriveBusy
// is reported.
const slotWaitShown = 200 * time.Millisecond

// acquire takes the limiter slots of vols for one operation under ctx.
// A job started with Queue.StartNow takes none: the user asked for it to
// run at once.
func (j *job) acquire(ctx context.Context, vols ...platform.Volume) (func(), error) {
	j.q.mu.Lock()
	bypass := j.bypass
	j.q.mu.Unlock()
	if bypass {
		return func() {}, ctx.Err()
	}
	j.slotWaits.Add(1)
	// Report a wait that lasts (Info.DriveBusy), not every slot taken.
	busy := time.AfterFunc(slotWaitShown, j.q.changed)
	release, err := j.q.lim.acquire(ctx, vols...)
	if err == nil {
		j.slotHolds.Add(1)
	}
	j.slotWaits.Add(-1)
	if !busy.Stop() {
		j.q.changed()
	}
	if err != nil {
		return nil, err
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			release()
			j.slotHolds.Add(-1)
		})
	}, nil
}

func (j *job) isPaused() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.paused
}

// gate blocks while the job is paused and returns the cancellation error.
func (j *job) gate() error { return j.gateCtx(j.ctx) }

// gateCtx is gate for work under ctx (a file that can be skipped).
func (j *job) gateCtx(ctx context.Context) error {
	for {
		j.mu.Lock()
		p, ch := j.paused, j.resume
		j.mu.Unlock()
		if !p {
			return ctx.Err()
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// fail reports an error of an entry that cannot be tried again at once;
// with Spec.AskErrors the job waits until it is answered. redo repeats the
// step in a later job (Error.Redo); the zero Item: it cannot be repeated.
func (j *job) fail(path string, err error, redo Item) {
	j.report(path, err, false, redo)
}

// retry reports an error of an operation that can be repeated and tells
// whether to repeat it.
func (j *job) retry(path string, err error, redo Item) bool {
	return j.report(path, err, true, redo)
}

func (j *job) report(path string, err error, canRetry bool, redo Item) bool {
	return j.ask(path, err, canRetry, false, redo) == Retry
}

// ask reports the error err of path, asking about it if the job asks. It
// returns how to go on with the step: Retry (canRetry; also elevated by now),
// with canForce Force (DeletePermanently for what cannot be recycled), or
// SkipError: not at all.
func (j *job) ask(path string, err error, canRetry, canForce bool, redo Item) ErrorAction {
	if j.ctx.Err() != nil && errors.Is(err, context.Canceled) {
		return SkipError // not an error of the entry
	}
	// Denied before the job ran elevated (a step running in parallel to the
	// one that asked): the helper tries again unasked.
	deniedBefore := func() bool {
		return canRetry && j.isElevated() && errors.Is(err, fs.ErrPermission) && !fromHelper(err)
	}
	again := func() ErrorAction {
		if j.ctx.Err() != nil {
			return SkipError
		}
		return Retry
	}
	if deniedBefore() {
		return again()
	}
	e := Error{Path: path, Err: err}
	if redo.Src != "" {
		e.Redo = &redo
	}
	// Without AskErrors a missing right is asked about all the same: the
	// answer may be to run elevated.
	ask := j.spec.AskErrors || j.canElevate(err, canRetry)
	j.mu.Lock()
	ask = ask && !j.skipErrs
	j.mu.Unlock()
	if ask {
		j.askMu.Lock()
		defer j.askMu.Unlock()
		j.mu.Lock()
		ask = !j.skipErrs // Skip all may have been chosen meanwhile
		j.mu.Unlock()
		if deniedBefore() { // the question before ours made the job elevated
			return again()
		}
	}
	if !ask {
		j.addError(e)
		return SkipError
	}
	j.mu.Lock()
	noSkip, more := j.noSkip, j.delMore
	j.mu.Unlock()
	f := &Failure{Error: e, CanRetry: canRetry, NoSkip: noSkip, CanElevate: j.canElevate(err, canRetry), CanForce: canForce}
	if canForce && cannotRecycle(err) {
		f.CanForce, f.CanDelete, f.CanDeleteAll = false, true, more
	}
	var a ErrorAction
	for {
		select { // a stale answer
		case <-j.errAnswer:
		default:
		}
		j.mu.Lock()
		j.failure = f
		j.mu.Unlock()
		j.q.changed()
		select {
		case a = <-j.errAnswer:
		case <-j.ctx.Done():
			a = SkipError
		}
		if a != RetryElevated || !f.CanElevate || j.ctx.Err() != nil {
			break
		}
		// The question goes while the UAC prompt is shown.
		j.mu.Lock()
		j.failure = nil
		j.mu.Unlock()
		j.q.changed()
		eerr := j.elevate()
		if eerr == nil {
			return Retry
		}
		g := *f
		g.ElevateErr = eerr
		f = &g // asked again, with the reason
	}
	j.mu.Lock()
	j.failure = nil
	if a == SkipAllErrors {
		j.skipErrs = true
	}
	if a == DeleteAll && f.CanDeleteAll {
		j.delAll = true
		a = DeletePermanently
	}
	j.mu.Unlock()
	if (a == Force && f.CanForce || a == DeletePermanently && f.CanDelete) && j.ctx.Err() == nil {
		j.q.changed()
		return a
	}
	if a == Retry && canRetry && j.ctx.Err() == nil {
		j.q.changed()
		return a
	}
	if j.ctx.Err() == nil {
		e.Asked = true
		j.addError(e)
	} else {
		j.q.changed()
	}
	return SkipError
}

func (j *job) addError(e Error) {
	j.mu.Lock()
	j.errs = append(j.errs, e)
	j.mu.Unlock()
	j.q.changed()
}

func (j *job) setCurrent(p string) { j.setCurrentFile(p, 0) }

// setCurrentFile shows the entry p of size bytes as current while no file
// is being copied (beginFile).
func (j *job) setCurrentFile(p string, size int64) {
	j.mu.Lock()
	j.current, j.curSize, j.curDone = p, size, 0
	j.mu.Unlock()
	j.q.changed()
}

// activeFile is a file being copied.
type activeFile struct {
	path string
	size int64
	done atomic.Int64 // bytes copied
}

// beginFile adds the file p of size bytes to those being copied. Of these
// the oldest is shown as current: workers waiting for their turn and files
// passing by meanwhile do not replace it.
func (j *job) beginFile(p string, size int64) *activeFile {
	f := &activeFile{path: p, size: size}
	j.mu.Lock()
	j.active = append(j.active, f)
	j.mu.Unlock()
	j.q.changed()
	return f
}

// endFile removes f from the files being copied. After the last one it
// stays shown until something else is reported.
func (j *job) endFile(f *activeFile) {
	j.mu.Lock()
	j.active = slices.DeleteFunc(j.active, func(a *activeFile) bool { return a == f })
	j.current, j.curSize, j.curDone = f.path, f.size, f.done.Load()
	j.mu.Unlock()
	j.q.changed()
}

func (j *job) addResult(p string) {
	j.mu.Lock()
	j.results = append(j.results, p)
	j.mu.Unlock()
}

func (j *job) touch(dirs ...string) {
	j.mu.Lock()
	for _, d := range dirs {
		k := pathKey(d)
		if j.touchedKeys[k] {
			continue
		}
		if j.touchedKeys == nil {
			j.touchedKeys = map[string]bool{}
		}
		j.touchedKeys[k] = true
		j.touched = append(j.touched, d)
	}
	j.mu.Unlock()
}

// resolve decides about an existing target, asking if the policy says so.
// The result is Overwrite, Skip or KeepBoth.
func (j *job) resolve(src string, se vfs.Entry, dst string, de vfs.Entry) Policy {
	j.askMu.Lock()
	defer j.askMu.Unlock()
	j.mu.Lock()
	p := j.policy
	j.mu.Unlock()
	if p == Ask {
		select { // a stale answer from an earlier question
		case <-j.answer:
		default:
		}
		j.mu.Lock()
		j.conflict = &Conflict{Src: src, Dst: dst, SrcEntry: se, DstEntry: de}
		j.mu.Unlock()
		j.q.changed()
		var r Resolution
		select {
		case r = <-j.answer:
		case <-j.ctx.Done():
			r = Resolution{Policy: Skip}
		}
		j.mu.Lock()
		j.conflict = nil
		if r.All {
			j.policy = r.Policy
		}
		j.mu.Unlock()
		j.q.changed()
		p = r.Policy
	}
	switch p {
	case IfNewer:
		if se.ModTime > de.ModTime {
			return Overwrite
		}
		return Skip
	case IfLarger:
		if se.Size > de.Size {
			return Overwrite
		}
		return Skip
	}
	return p
}

// HistoryStep is the time between two values of Info.History.
const HistoryStep = time.Second

// HistoryMax is the most values Info.History keeps: the last 30 minutes.
// Older ones are dropped (ring buffer); the graph shows only the latest
// minutes anyway.
const HistoryMax = 1800

// sample records the rate once per HistoryStep (j.mu held).
func (j *job) sample(now time.Time) {
	if now.Before(j.histAt) {
		return
	}
	if j.histAt.IsZero() {
		j.histAt = now
	}
	j.histAt = j.histAt.Add(HistoryStep)
	if len(j.history) < HistoryMax {
		j.history = append(j.history, float32(j.rate))
		return
	}
	j.history[j.histHead] = float32(j.rate)
	j.histHead = (j.histHead + 1) % HistoryMax
}

// historyCopy returns the history oldest first (j.mu held).
func (j *job) historyCopy() []float32 {
	h := make([]float32, 0, len(j.history))
	h = append(h, j.history[j.histHead:]...)
	return append(h, j.history[:j.histHead]...)
}

// Skip stops the files the job is copying right now; they are left out like
// a skipped conflict (no error, a move keeps the source). Other operations
// and jobs between files are not affected.
func (q *Queue) Skip(id int) {
	if j := q.find(id); j != nil {
		j.mu.Lock()
		for _, c := range j.inflight {
			c()
		}
		j.mu.Unlock()
	}
}

// fileCtx returns a context for copying one file that Skip can cancel, and
// a function to call when the file is done.
func (j *job) fileCtx() (context.Context, func()) {
	ctx, cancel := context.WithCancel(j.ctx)
	j.mu.Lock()
	if j.inflight == nil {
		j.inflight = map[int]context.CancelFunc{}
	}
	j.flightSeq++
	n := j.flightSeq
	j.inflight[n] = cancel
	j.mu.Unlock()
	return ctx, func() {
		j.mu.Lock()
		delete(j.inflight, n)
		j.mu.Unlock()
		cancel()
	}
}

// logStart writes the start of job id with spec s to the log at level
// Debug.
func logStart(id int, s Spec) {
	line := fmt.Sprintf("job %d: %v, %d sources", id, s.Kind, len(s.Sources))
	if len(s.Names) > 0 {
		line += fmt.Sprintf(", %d names", len(s.Names))
	}
	if s.Dest != "" {
		line += " -> " + s.Dest
	}
	dlog.Debugf("%s", line)
}
