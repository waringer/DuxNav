package job

import (
	"slices"

	"github.com/waringer/DuxNav/internal/platform"
)

// lane lets the copies to one volume run one after another, in the order
// of its waiting list (MoveQueued changes it). It is guarded by Queue.mu.
type lane struct {
	busy bool
	wait []*job        // waiting, in order
	wake chan struct{} // closed and replaced on every change
}

// changed renumbers the waiting jobs (Info.Queued) and wakes them.
func (l *lane) changed() {
	for k, j := range l.wait {
		j.queuePos.Store(int32(k + 1))
	}
	close(l.wake)
	l.wake = make(chan struct{})
}

// remove takes j off the waiting list.
func (l *lane) remove(j *job) {
	l.wait = slices.DeleteFunc(l.wait, func(w *job) bool { return w == j })
	j.queuePos.Store(0)
}

// enterLane waits until no other job copies to the volume and j is the
// first in its waiting list.
func (j *job) enterLane(v platform.Volume) (func(), bool) {
	j.mu.Lock()
	j.lane = v.ID
	j.mu.Unlock()
	q := j.q
	q.mu.Lock()
	l, ok := q.lanes[v.ID]
	if !ok {
		l = &lane{wake: make(chan struct{})}
		q.lanes[v.ID] = l
	}
	l.wait = append(l.wait, j)
	l.changed()
	q.mu.Unlock()
	q.changed()
	for {
		q.mu.Lock()
		if j.bypass { // StartNow: in parallel, the lane stays as it is
			q.mu.Unlock()
			return func() {}, true
		}
		if !l.busy && l.wait[0] == j {
			l.busy = true
			l.remove(j)
			l.changed()
			q.mu.Unlock()
			return func() {
				q.mu.Lock()
				l.busy = false
				l.changed()
				q.mu.Unlock()
			}, true
		}
		wake := l.wake
		q.mu.Unlock()
		select {
		case <-wake:
		case <-j.ctx.Done():
			q.mu.Lock()
			l.remove(j)
			l.changed()
			q.mu.Unlock()
			q.changed()
			return nil, false
		}
	}
}

// MoveQueued moves the job id, waiting on a lane, to the place of target,
// waiting on the same lane: behind it if id was before it, else before it.
// It reports whether both were waiting there.
func (q *Queue) MoveQueued(id, target int) bool {
	q.mu.Lock()
	moved := false
	for _, l := range q.lanes {
		from := slices.IndexFunc(l.wait, func(j *job) bool { return j.id == id })
		to := slices.IndexFunc(l.wait, func(j *job) bool { return j.id == target })
		if from < 0 || to < 0 {
			continue
		}
		if from != to {
			j := l.wait[from]
			l.wait = slices.Delete(l.wait, from, from+1)
			l.wait = slices.Insert(l.wait, to, j) // to is target's old index
			l.changed()
		}
		moved = true
		break
	}
	q.mu.Unlock()
	if moved {
		q.changed()
	}
	return moved
}

// StartNow lets the job id, waiting on a lane, run at once in parallel to
// the job running there. It leaves the lane (Info.Lane becomes empty) and
// is not held back by the limit of parallel operations per volume either.
// It reports whether id was waiting on a lane.
func (q *Queue) StartNow(id int) bool {
	q.mu.Lock()
	var started *job
	for _, l := range q.lanes {
		k := slices.IndexFunc(l.wait, func(j *job) bool { return j.id == id })
		if k < 0 {
			continue
		}
		started = l.wait[k]
		started.bypass = true
		l.remove(started)
		l.changed()
		break
	}
	q.mu.Unlock()
	if started == nil {
		return false
	}
	started.mu.Lock()
	started.lane = ""
	started.mu.Unlock()
	q.changed()
	return true
}
