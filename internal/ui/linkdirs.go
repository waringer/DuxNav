package ui

import (
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/waringer/DuxNav/internal/app"
)

// resolveLink tells what a shortcut points to: a folder, a program or
// neither. It may block (tests replace it).
var resolveLink = app.ResolveLink

// linkPatience is how long a shortcut may take before another worker goes on
// with the rest (tests shorten it).
var linkPatience = 5 * time.Second

const (
	maxLinkWorkers = 4   // at most, hanging ones included
	maxLinkJobs    = 256 // waiting at most; the rest asks again in a later frame
)

// linkDir is what one shortcut points to.
type linkDir struct {
	to   app.LinkedTo
	done bool
}

// linkDirs knows the folders the shortcuts (.lnk) under a drag point to, so
// that a drop on such a shortcut goes into its folder. Resolving a shortcut
// may block (COM, a dead network path), so a worker of the drag does it; the
// cache lives for one drag. UI goroutine only.
type linkDirs struct {
	m    map[string]*linkDir
	q    *linkQueue
	pool linkPool
}

// linkPool is what the workers of all drags share.
type linkPool struct {
	mu      sync.Mutex
	workers int
	running map[string]bool // shortcuts being resolved
}

// linkQueue are the shortcuts of one drag to resolve, one after the other
// unless one hangs. Guarded by pool.mu.
type linkQueue struct {
	pool   *linkPool
	jobs   []linkJob
	active bool // a worker is at it, not counting hanging ones
	closed bool
}

type linkJob struct {
	lnk  string
	done func(to app.LinkedTo)
}

func isShortcut(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".lnk")
}

// dir returns the folder the shortcut lnk points to, or "" if it is not
// known (yet) or lnk points to no folder (see resolve).
func (c *linkDirs) dir(lnk string, post func(func())) string {
	to, _ := c.resolve(lnk, post)
	return to.Dir
}

// resolve returns what the shortcut lnk points to; ok is false while it
// is not known yet. An unknown shortcut is resolved in the background; post
// then delivers the result and asks for a frame.
func (c *linkDirs) resolve(lnk string, post func(func())) (to app.LinkedTo, ok bool) {
	e, ok := c.m[lnk]
	if ok && e.done {
		return e.to, true
	}
	if c.q == nil {
		c.q = &linkQueue{pool: &c.pool}
		c.m = map[string]*linkDir{}
	}
	c.pool.mu.Lock()
	defer c.pool.mu.Unlock()
	// A shortcut an earlier drag hangs at is not asked again before that
	// ended: it would cost another worker.
	if !ok && !c.pool.running[lnk] && len(c.q.jobs) < maxLinkJobs {
		e := &linkDir{}
		c.m[lnk] = e
		c.q.jobs = append(c.q.jobs, linkJob{lnk, func(to app.LinkedTo) {
			post(func() { e.to, e.done = to, true })
		}})
	}
	c.q.start()
	return app.LinkedTo{}, false
}

// reset forgets the shortcuts of the last drag (their folders may be gone
// by the next one); its worker ends.
func (c *linkDirs) reset() {
	if c.q != nil {
		c.pool.mu.Lock()
		c.q.closed, c.q.jobs = true, nil
		c.pool.mu.Unlock()
	}
	c.m, c.q = nil, nil
}

// start starts a worker if there is something to do, none is at it and
// there may be another one. pool.mu is held.
func (q *linkQueue) start() {
	if q.closed || q.active || len(q.jobs) == 0 || q.pool.workers >= maxLinkWorkers {
		return
	}
	q.active = true
	q.pool.workers++
	go q.work()
}

// work resolves the shortcuts of q until there is none left, the drag ended
// or another worker took over.
func (q *linkQueue) work() {
	p := q.pool
	p.mu.Lock()
	defer p.mu.Unlock()
	for len(q.jobs) > 0 { // none once closed
		j := q.jobs[0]
		q.jobs = q.jobs[1:]
		if p.running == nil {
			p.running = map[string]bool{}
		}
		p.running[j.lnk] = true
		ended, hung := false, false
		t := time.AfterFunc(linkPatience, func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			if !ended {
				hung, q.active = true, false
				q.start()
			}
		})
		p.mu.Unlock()
		to := resolveLink(j.lnk)
		t.Stop()
		p.mu.Lock()
		ended = true
		delete(p.running, j.lnk)
		if hung {
			p.workers--
		}
		p.mu.Unlock()
		j.done(to) // the frame it asks for starts a worker if there is one free now
		p.mu.Lock()
		if hung {
			return
		}
	}
	p.workers--
	q.active = false
}
