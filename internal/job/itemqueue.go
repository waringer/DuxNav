package job

import (
	"context"
	"sync"
)

// itemQueue is an unbounded FIFO of scanned items: the scan pushes without
// ever waiting, so it counts a whole tree ahead of the copy or delete that
// takes the items one by one.
type itemQueue struct {
	mu     sync.Mutex
	items  []item
	head   int
	closed bool
	wake   chan struct{} // one pending signal for a waiting pop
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

// push appends it; it never blocks.
func (q *itemQueue) push(it item) {
	q.mu.Lock()
	q.items = append(q.items, it)
	q.mu.Unlock()
	q.signal()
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
		if q.head < len(q.items) {
			it := q.items[q.head]
			q.items[q.head] = item{} // let the taken item go
			q.head++
			if q.head == len(q.items) { // drained: reuse the array from the start
				q.items, q.head = q.items[:0], 0
			} else if q.head >= 1024 && q.head*2 >= len(q.items) {
				q.items = append(q.items[:0:0], q.items[q.head:]...)
				q.head = 0
			}
			q.mu.Unlock()
			return it, true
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
