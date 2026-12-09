package ui

import (
	"sync"
	"time"
)

// dropLookupWait is how long the drop thread waits for a query of the file
// system (volume, final path) before it takes a stand-in. Local disks answer
// well within it; an unreachable network share would hold the drag of the
// source until its timeout (half a minute and more).
var dropLookupWait = 50 * time.Millisecond

// lookup is one query of the file system and, once done is closed, its
// result.
type lookup struct {
	done chan struct{}
	val  string
	err  error
}

// lookups runs the queries of the drop target in the background, each key
// once. The drop thread waits for a result at most dropLookupWait.
type lookups struct {
	mu sync.Mutex
	m  map[string]*lookup
}

// get returns the result of f for key, started once in the background; ok
// is false if it is not there within dropLookupWait (a later call may have
// it).
func (ls *lookups) get(key string, f func() (string, error)) (val string, ok bool, err error) {
	ls.mu.Lock()
	lk := ls.m[key]
	if lk == nil {
		if ls.m == nil {
			ls.m = map[string]*lookup{}
		}
		lk = &lookup{done: make(chan struct{})}
		ls.m[key] = lk
		go func() {
			v, err := f()
			ls.mu.Lock()
			lk.val, lk.err = v, err
			ls.mu.Unlock()
			close(lk.done)
		}()
	}
	ls.mu.Unlock()
	select {
	case <-lk.done:
	default:
		t := time.NewTimer(dropLookupWait)
		defer t.Stop()
		select {
		case <-lk.done:
		case <-t.C:
			return "", false, nil
		}
	}
	ls.mu.Lock()
	defer ls.mu.Unlock()
	return lk.val, true, lk.err
}

// reset forgets the finished queries (at the end of a drag); running ones
// stay, so a new drag over an unreachable share does not start another.
func (ls *lookups) reset() {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	for k, lk := range ls.m {
		select {
		case <-lk.done:
			delete(ls.m, k)
		default:
		}
	}
}
