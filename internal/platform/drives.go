package platform

import (
	"sync"
	"time"
)

const (
	driveWait  = time.Second            // how long Drives waits for a drive
	driveGrace = 2 * time.Second        // how long a late answer counts as fresh
	driveDelay = 200 * time.Millisecond // from a late answer to its notification
)

// driveCall is a running or finished query of one drive. done is closed
// once d and end are set.
type driveCall struct {
	start, end time.Time
	done       chan struct{}
	d          Drive
	late       bool // somebody did not wait for it
}

func (c *driveCall) finished() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

// driveQueries asks the drives side by side, each at most once at a time:
// the query of a drive may hang for as long as the program behind it does.
type driveQueries struct {
	query       func(Drive) Drive // completes a drive of known Root and Type
	notify      func()            // a drive given up on has answered
	wait, grace time.Duration
	delay       time.Duration

	mu     sync.Mutex
	calls  map[string]*driveCall // by root: running, or finished late
	labels map[string]string     // by root: as last answered
}

func newDriveQueries(query func(Drive) Drive, notify func()) *driveQueries {
	return &driveQueries{query: query, notify: notify, wait: driveWait, grace: driveGrace, delay: driveDelay,
		calls: map[string]*driveCall{}, labels: map[string]string{}}
}

// all completes ds, whose Root and Type are set. A drive that does not
// answer in time comes back as Pending, at once if it has been asked for
// long already.
func (q *driveQueries) all(ds []Drive) []Drive {
	since := time.Now()
	calls := make([]*driveCall, len(ds))
	for i, d := range ds {
		calls[i] = q.ask(d)
	}
	out := make([]Drive, len(ds))
	for i, d := range ds {
		calls[i] = q.await(calls[i], d, since)
	}
	for i, d := range ds {
		// Again for each: one may have answered while others were waited for.
		out[i] = q.take(calls[i], d)
	}
	return out
}

// ask returns the query of d that runs or just answered late, else a new
// one.
func (q *driveQueries) ask(d Drive) *driveCall {
	q.mu.Lock()
	defer q.mu.Unlock()
	if c := q.calls[d.Root]; c != nil && (!c.finished() || time.Since(c.end) < q.grace) {
		return c
	}
	c := &driveCall{start: time.Now(), done: make(chan struct{}), d: d}
	q.calls[d.Root] = c
	go q.run(c)
	return c
}

func (q *driveQueries) run(c *driveCall) {
	d := q.query(c.d)
	q.mu.Lock()
	c.d, c.end = d, time.Now()
	q.labels[d.Root] = d.Label
	late := c.late
	if !late {
		delete(q.calls, d.Root)
	}
	close(c.done)
	q.mu.Unlock()
	if late {
		// Not at once: who gave up on it may not have shown that yet.
		time.AfterFunc(q.delay, q.notify)
	}
}

// await waits for c, the query of d, and returns the one to take the result
// of. An answer to a query from before since is asked again: the drive may
// have changed meanwhile.
func (q *driveQueries) await(c *driveCall, d Drive, since time.Time) *driveCall {
	for {
		end := since.Add(q.wait)
		if e := c.start.Add(q.wait); e.Before(end) {
			end = e
		}
		t := time.NewTimer(time.Until(end))
		select {
		case <-c.done:
			t.Stop()
		case <-t.C:
			if !c.finished() {
				return c
			}
		}
		if c.late || !c.start.Before(since) {
			return c
		}
		c = q.ask(d)
	}
}

// take returns the result of c, the query of d, or d as Pending.
func (q *driveQueries) take(c *driveCall, d Drive) Drive {
	q.mu.Lock()
	defer q.mu.Unlock()
	if c.finished() {
		return c.d
	}
	c.late = true
	d.Pending, d.Label = true, q.labels[d.Root]
	return d
}
