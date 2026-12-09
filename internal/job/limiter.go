package job

import (
	"context"
	"slices"
	"sync"

	"github.com/waringer/DuxNav/internal/platform"
)

// limiter bounds the parallel file operations per volume, across all jobs.
type limiter struct {
	slots func(platform.VolumeKind) int
	mu    sync.Mutex
	sems  map[string]chan struct{}
}

func newLimiter(slots func(platform.VolumeKind) int) *limiter {
	return &limiter{slots: slots, sems: map[string]chan struct{}{}}
}

func (l *limiter) sem(v platform.Volume) chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	s, ok := l.sems[v.ID]
	if !ok {
		s = make(chan struct{}, max(l.slots(v.Kind), 1))
		l.sems[v.ID] = s
	}
	return s
}

// acquire takes one slot on each distinct volume, always in the same order
// so two operations never wait for each other's second slot.
func (l *limiter) acquire(ctx context.Context, vols ...platform.Volume) (func(), error) {
	vols = slices.Clone(vols)
	slices.SortFunc(vols, func(a, b platform.Volume) int {
		switch {
		case a.ID < b.ID:
			return -1
		case a.ID > b.ID:
			return 1
		}
		return 0
	})
	vols = slices.CompactFunc(vols, func(a, b platform.Volume) bool { return a.ID == b.ID })
	var held []chan struct{}
	release := func() {
		for _, s := range held {
			<-s
		}
	}
	for _, v := range vols {
		s := l.sem(v)
		select {
		case s <- struct{}{}:
			held = append(held, s)
		case <-ctx.Done():
			release()
			return nil, ctx.Err()
		}
	}
	return release, nil
}

// width is the number of parallel operations a job between the volumes may
// use.
func (l *limiter) width(vols ...platform.Volume) int {
	n := 0
	for _, v := range vols {
		if s := max(l.slots(v.Kind), 1); n == 0 || s < n {
			n = s
		}
	}
	return max(n, 1)
}
