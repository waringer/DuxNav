package job

import (
	"context"
	"path/filepath"
	"sync"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// scanDir is what the scanned entries of one folder have in common, stored
// once per folder: the queue may hold millions of entries.
type scanDir struct {
	src, dst string // the folder; dst is "" for a delete
	root     string // see item
	sv       platform.Volume
	top      bool // src and dst are the entry itself, one of the sources
}

// queued is an item as the queue holds it: without paths of its own.
type queued struct {
	in *scanDir
	e  vfs.Entry
}

// queuedTop returns the queued form of the source it.
func queuedTop(it item) queued {
	return queued{&scanDir{src: it.src, dst: it.dst, root: it.root, sv: it.sv, top: true}, it.e}
}

// item returns the item with its full paths.
func (e *queued) item() item {
	d := e.in
	it := item{src: d.src, dst: d.dst, e: e.e, root: d.root, top: d.top, sv: d.sv}
	if !d.top {
		it.src = filepath.Join(d.src, e.e.Name)
		if d.dst != "" {
			it.dst = filepath.Join(d.dst, e.e.Name)
		}
	}
	return it
}

// queueBlockLen keeps a block below 32 KB, the largest size the allocator
// serves from its size classes.
const queueBlockLen = 500

type queueBlock struct {
	items [queueBlockLen]queued
	next  *queueBlock
}

// itemQueue is an unbounded FIFO of scanned items: the scan pushes without
// ever waiting, so it counts a whole tree ahead of the copy or delete that
// takes the items one by one. It grows by blocks, so nothing is copied, and
// lets go of each block once its items are taken.
type itemQueue struct {
	mu          sync.Mutex
	first, last *queueBlock // nil if nothing was pushed since the last block was taken
	head, tail  int         // next to take in first, next free in last
	n           int         // items waiting
	closed      bool
	wake        chan struct{} // one pending signal for a waiting pop
}

func newItemQueue() *itemQueue {
	return &itemQueue{wake: make(chan struct{}, 1)}
}

func (q *itemQueue) signal() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// push appends e; it never blocks.
func (q *itemQueue) push(e queued) {
	q.mu.Lock()
	switch {
	case q.last == nil:
		q.first = &queueBlock{}
		q.last, q.head, q.tail = q.first, 0, 0
	case q.tail == queueBlockLen:
		q.last.next = &queueBlock{}
		q.last, q.tail = q.last.next, 0
	}
	q.last.items[q.tail] = e
	q.tail++
	q.n++
	q.mu.Unlock()
	q.signal()
}

// take removes the first item; the queue is locked and not empty.
func (q *itemQueue) take() queued {
	b := q.first
	e := b.items[q.head]
	b.items[q.head] = queued{} // let the taken item go
	q.head++
	q.n--
	switch {
	case q.head == queueBlockLen:
		q.first, q.head = b.next, 0
		if q.first == nil {
			q.last = nil
		}
	case q.n == 0: // drained: reuse the block from the start
		q.head, q.tail = 0, 0
	}
	return e
}

// close marks the end: pop returns the rest, then false.
func (q *itemQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.signal()
}

// pop waits for the next item. It returns false once the queue is closed
// and empty, or when ctx ends.
func (q *itemQueue) pop(ctx context.Context) (item, bool) {
	for {
		q.mu.Lock()
		if q.n > 0 {
			e := q.take()
			q.mu.Unlock()
			return e.item(), true
		}
		closed := q.closed
		q.mu.Unlock()
		if closed {
			return item{}, false
		}
		select {
		case <-q.wake:
		case <-ctx.Done():
			return item{}, false
		}
	}
}
