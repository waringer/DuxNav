//go:build windows

package shell

import (
	"context"
	"sync"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
)

// ErrNotResponding is returned for a call that hangs in the shell.
var ErrNotResponding = i18n.Errorf("the shell is not responding")

// maxLost is how many workers of a lane may hang at a time.
const maxLost = 4

// Lane runs calls into the shell one after the other on a worker, which it
// replaces if a call hangs: the worker is given up (its thread ends once the
// call returns) and the next call gets a new one.
type Lane struct {
	onHang func(bool)
	turn   chan struct{} // holds an element while a call has the worker
	stop   chan struct{} // closed by Stop

	mu     sync.Mutex
	w      *Worker // nil before the first call and after a hang
	lost   map[*Worker]bool
	closed bool
}

// NewLane returns a lane; its worker starts with the first call. onHang (may
// be nil) is called with true when the first worker is given up, and with
// false when the last of these has returned; it must not block.
func NewLane(onHang func(bool)) *Lane {
	return &Lane{
		onHang: onHang,
		turn:   make(chan struct{}, 1),
		stop:   make(chan struct{}),
		lost:   map[*Worker]bool{},
	}
}

// patience says how long a call may go on without an answer.
type patience struct {
	idle   time.Duration // without progress; 0: for ever
	answer time.Duration // the caller waits that long after its ctx ended
	giveUp time.Duration // the worker is given up that long after ctx ended
}

// run calls f on the worker once the calls before it are done. It returns
// nil if f ended, ctx.Err() if ctx ended first, and ErrNotResponding if f
// reported no progress for p.idle: f may then still run, so what it writes
// may only be read after nil.
func (l *Lane) run(ctx context.Context, p patience, f func(ctx context.Context, progress func())) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case l.turn <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	case <-l.stop:
		return ErrClosed
	}
	w, err := l.worker()
	if err != nil {
		<-l.turn
		return err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	progress := func() {}
	if p.idle > 0 {
		t := time.AfterFunc(p.idle, func() { cancel(ErrNotResponding) })
		progress = func() { t.Reset(p.idle) }
		defer t.Stop()
	}
	done := make(chan struct{})
	if !w.do(func() { defer close(done); f(ctx, progress) }) {
		<-l.turn
		return ErrClosed
	}
	select {
	case <-done:
		<-l.turn
		return nil
	case <-w.done: // the thread ended, maybe with the call still queued
		<-l.turn
		select {
		case <-done:
			return nil
		default:
			return ErrClosed
		}
	case <-ctx.Done():
	}
	if context.Cause(ctx) == ErrNotResponding {
		l.giveUp(w, done)
		<-l.turn
		return ErrNotResponding
	}
	go func() {
		select {
		case <-done:
		case <-time.After(p.giveUp):
			l.giveUp(w, done)
		}
		<-l.turn
	}()
	select {
	case <-done:
	case <-time.After(p.answer):
	}
	return ctx.Err()
}

// worker returns the worker, starting it first if needed.
func (l *Lane) worker() (*Worker, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil, ErrClosed
	}
	if l.w == nil {
		if len(l.lost) >= maxLost {
			return nil, ErrNotResponding
		}
		w, err := NewWorker()
		if err != nil {
			return nil, err
		}
		l.w = w
	}
	return l.w, nil
}

// giveUp lets w go, which runs a call that hangs until done.
func (l *Lane) giveUp(w *Worker, done <-chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.w == w {
		l.w = nil
	}
	w.Stop()
	l.lost[w] = true
	if len(l.lost) == 1 && l.onHang != nil {
		l.onHang(true)
	}
	go func() {
		<-done
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(l.lost, w)
		if len(l.lost) == 0 && l.onHang != nil {
			l.onHang(false)
		}
	}()
}

// Stop ends the worker after its call and takes no more calls.
func (l *Lane) Stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return
	}
	l.closed = true
	close(l.stop)
	if l.w != nil {
		l.w.Stop()
	}
}

// Wait waits for the worker to end after Stop, for at most d; a worker given
// up ends with the process.
func (l *Lane) Wait(d time.Duration) {
	l.mu.Lock()
	w := l.w
	l.mu.Unlock()
	if w != nil {
		w.Wait(d)
	}
}
