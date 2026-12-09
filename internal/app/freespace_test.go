package app

import (
	"sync/atomic"
	"testing"
	"time"
)

// RefreshFree rereads the free space in the background, keeps the entries,
// and reads at most once per interval; the last request is not lost.
func TestRefreshFree(t *testing.T) {
	root := makeTree(t, 3)
	h := newHarness(t)
	l := h.l
	var free, reads atomic.Uint64
	free.Store(1000)
	l.diskFree = func(string) (uint64, uint64, error) {
		reads.Add(1)
		return free.Load(), 5000, nil
	}
	l.freeEvery = 300 * time.Millisecond
	l.Navigate(root)
	h.settle(t)
	if l.Free != 1000 {
		t.Fatalf("after load: free %d", l.Free)
	}
	l.Click(1, false, false)
	cursor, n := l.Cursor, reads.Load()

	free.Store(900)
	l.freeAt = time.Time{} // a long time since the last read
	l.RefreshFree()
	h.waitFor(t, "free 900", func() bool { return l.Free == 900 })
	if reads.Load() != n+1 {
		t.Errorf("reads %d, want %d", reads.Load(), n+1)
	}
	if l.Cursor != cursor || !l.IsSelected(1) || l.Loading {
		t.Errorf("the list was reloaded: cursor %d (was %d), selected %v", l.Cursor, cursor, l.IsSelected(1))
	}

	// Within the interval: no read yet, one later for all requests.
	free.Store(800)
	l.RefreshFree()
	l.RefreshFree()
	h.l.Update()
	if l.Free != 900 || reads.Load() != n+1 {
		t.Errorf("within the interval: free %d, reads %d", l.Free, reads.Load())
	}
	h.waitFor(t, "free 800", func() bool { return l.Free == 800 })
	if reads.Load() != n+2 {
		t.Errorf("reads %d, want %d", reads.Load(), n+2)
	}
}

// The result of a read for a folder left meanwhile is dropped.
func TestRefreshFreeOtherFolder(t *testing.T) {
	root := makeTree(t, 1)
	h := newHarness(t)
	l := h.l
	l.diskFree = func(string) (uint64, uint64, error) { return 1000, 5000, nil }
	l.Navigate(root)
	h.settle(t)
	l.freeIn = &freeResult{gen: l.gen - 1, path: root, free: 1, total: 2}
	l.Update()
	if l.Free != 1000 {
		t.Errorf("free %d from an old load", l.Free)
	}
}
