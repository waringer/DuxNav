package ui

import (
	"runtime"
	"sync"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/clip"
)

// clipPatience limits a clipboard call from the moment it is queued: reading
// waits for the program that owns the data (a variable for tests).
var clipPatience = 10 * time.Second

var errClipStuck = i18n.Errorf("the clipboard is not responding")

// clipQueue runs the blocking clipboard calls (read, write, clear) one
// after another off the UI thread: OpenClipboard waits up to 200 ms while
// another program holds the clipboard, and the UI must never wait. One
// queue keeps the order (Ctrl+C, then Ctrl+V reads what was written), and
// its goroutine is locked to its thread, since a thread that opens the
// clipboard must close it. Available and Sequence do not block and stay on
// the UI thread.
//
// When a call hangs (clipPatience), the ones waiting fail with it and are
// not made up for later; further ones fail at once until it returns. There
// is no other thread for them: the hanging one has the clipboard open.
type clipQueue struct {
	mu      sync.Mutex
	jobs    []*clipCall
	running bool
	stuck   bool // the running call is past its deadline
}

// clipCall is one call. run does it and returns what to do with the result
// (nil: nothing); late: the call was reported as failed meanwhile. failed
// reports that. A call without failed is our own (not asked for by the
// user): it is neither reported nor dropped.
type clipCall struct {
	run    func() (apply func(late bool))
	failed func()
	queued time.Time
}

var clipJobs clipQueue

// onClip queues the clipboard call run, see clipCall; apply runs on the UI
// thread. It never blocks.
func (u *Window) onClip(run func() (apply func(late bool))) {
	clipJobs.add(&clipCall{
		run: func() func(bool) {
			apply := run()
			if apply == nil {
				return nil
			}
			return func(late bool) { u.post(func() { apply(late) }) }
		},
		failed: func() { u.post(func() { u.showError(i18n.T("Clipboard"), i18n.ErrText(errClipStuck)) }) },
	})
}

// clearClip clears the clipboard if it still is the one of seq.
func clearClip(seq uint32) {
	clipJobs.add(&clipCall{run: func() func(bool) { osClip.ClearIf(seq); return nil }})
}

func (q *clipQueue) add(c *clipCall) {
	c.queued = time.Now()
	q.mu.Lock()
	if q.stuck && c.failed != nil {
		q.mu.Unlock()
		c.failed()
		return
	}
	q.jobs = append(q.jobs, c)
	start := !q.running
	q.running = true
	q.mu.Unlock()
	if start {
		go q.run()
	}
}

// clipBusy reports whether clipboard calls are queued or running: what
// Available says may be about to change (a copy not yet written).
func clipBusy() bool {
	q := &clipJobs
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.running
}

func (q *clipQueue) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for {
		q.mu.Lock()
		if len(q.jobs) == 0 {
			q.running = false
			q.mu.Unlock()
			return
		}
		c := q.jobs[0]
		q.jobs = q.jobs[1:]
		q.mu.Unlock()
		q.call(c)
	}
}

// call runs c, for which it waits without limit; past the deadline it and
// the waiting calls are reported as failed, once.
func (q *clipQueue) call(c *clipCall) {
	wait := clipPatience
	if c.failed != nil {
		wait -= time.Since(c.queued)
	}
	ended := false
	t := time.AfterFunc(wait, func() {
		q.mu.Lock()
		if ended {
			q.mu.Unlock()
			return
		}
		q.stuck = true
		failed := c.failed
		var own []*clipCall
		for _, w := range q.jobs {
			switch {
			case w.failed == nil:
				own = append(own, w)
			case failed == nil:
				failed = w.failed
			}
		}
		q.jobs = own
		q.mu.Unlock()
		if failed != nil {
			failed()
		}
	})
	apply := c.run()
	t.Stop()
	q.mu.Lock()
	ended = true
	late := q.stuck
	q.stuck = false
	q.mu.Unlock()
	if apply != nil {
		apply(late)
	}
}

// clipboardAPI is the system clipboard for files, text and images. Tests
// replace osClip with a fake so that they never touch the real one.
type clipboardAPI interface {
	Available() clip.Content
	Sequence() uint32
	ReadFiles() (paths []string, move bool, err error)
	WriteFiles(paths []string, cut bool) error
	ClearIf(seq uint32)
	ReadText() (string, error)
	ReadImage() ([]byte, error)
}

// osClip is the clipboard the UI uses.
var osClip clipboardAPI = sysClipboard{}

// sysClipboard is the clipboard of the operating system.
type sysClipboard struct{}

func (sysClipboard) Available() clip.Content                   { return clip.Available() }
func (sysClipboard) Sequence() uint32                          { return clip.Sequence() }
func (sysClipboard) ReadFiles() ([]string, bool, error)        { return clip.ReadFiles() }
func (sysClipboard) WriteFiles(paths []string, cut bool) error { return clip.WriteFiles(paths, cut) }
func (sysClipboard) ClearIf(seq uint32)                        { clip.ClearIf(seq) }
func (sysClipboard) ReadText() (string, error)                 { return clip.ReadText() }
func (sysClipboard) ReadImage() ([]byte, error)                { return clip.ReadImage() }
