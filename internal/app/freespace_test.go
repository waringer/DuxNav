package app

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/testtemp"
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
	l.freeIn = map[string]freeResult{pathKey(l.Path): {gen: l.gen - 1, path: l.Path, free: 1, total: 2}}
	l.Update()
	if l.Free != 1000 {
		t.Errorf("free %d from an old load", l.Free)
	}
}

// slowDisk is a diskFree whose reads of the folder hang wait until answered.
type slowDisk struct {
	hang    atomic.Value // string: the folder that hangs
	answer  chan uint64
	reads   atomic.Int32 // of the hanging folder
	running atomic.Int32
}

func (s *slowDisk) read(path string) (uint64, uint64, error) {
	if h, _ := s.hang.Load().(string); h != path {
		return 1000, 5000, nil
	}
	s.reads.Add(1)
	s.running.Add(1)
	defer s.running.Add(-1)
	return <-s.answer, 5000, nil
}

// While a read hangs no second one starts for the folder, also after going
// elsewhere and back; its end starts one for all requests meanwhile.
func TestRefreshFreeHanging(t *testing.T) {
	a, b := makeTree(t, 1), makeTree(t, 1)
	h := newHarness(t)
	l := h.l
	s := &slowDisk{answer: make(chan uint64)}
	l.diskFree = s.read
	l.freeEvery = time.Millisecond
	l.Navigate(a)
	h.settle(t)

	s.hang.Store(l.Path)
	l.RefreshFree()
	h.waitFor(t, "the first read", func() bool { return s.reads.Load() == 1 })
	for range 5 {
		time.Sleep(2 * time.Millisecond)
		l.RefreshFree()
		l.Update()
	}
	time.Sleep(20 * time.Millisecond)
	if n := s.reads.Load(); n != 1 {
		t.Fatalf("%d reads at a time", n)
	}

	// Elsewhere and back: the loads read by themselves and must not hang.
	path := l.Path
	s.hang.Store("")
	l.Navigate(b)
	h.settle(t)
	l.Navigate(a)
	h.settle(t)
	s.hang.Store(path)
	time.Sleep(2 * time.Millisecond)
	l.RefreshFree()
	time.Sleep(20 * time.Millisecond)
	if n := s.reads.Load(); n != 1 {
		t.Fatalf("back in the folder: %d reads at a time", n)
	}

	s.answer <- 1 // of the old load: dropped, but the request is still open
	h.waitFor(t, "the second read", func() bool { return s.reads.Load() == 2 })
	if l.Free != 1000 {
		t.Errorf("free %d from an old load", l.Free)
	}
	s.answer <- 700
	h.waitFor(t, "free 700", func() bool { return l.Free == 700 })
	l.Update()
	time.Sleep(20 * time.Millisecond)
	if n := s.reads.Load(); n != 2 {
		t.Errorf("%d reads, want 2", n)
	}
}

// The same value redraws nothing; a failed read keeps the value and lets
// the next one start.
func TestRefreshFreeUnchanged(t *testing.T) {
	h := newHarness(t)
	l := h.l
	var reads atomic.Int32
	var fail atomic.Bool
	done := make(chan struct{}, 10)
	l.diskFree = func(string) (uint64, uint64, error) {
		reads.Add(1)
		defer func() { done <- struct{}{} }()
		if fail.Load() {
			return 0, 0, errors.New("no answer")
		}
		return 1000, 5000, nil
	}
	l.freeEvery = time.Millisecond
	l.Navigate(makeTree(t, 1))
	h.settle(t)
	<-done
	l.stopWatch() // a virus scanner touching the new files redraws too
	before := h.quiet(t)
	for i := range 3 {
		fail.Store(i == 1)
		time.Sleep(20 * time.Millisecond) // the interval, and the end of the last read
		l.RefreshFree()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("read %d did not start", i)
		}
	}
	time.Sleep(20 * time.Millisecond)
	l.Update()
	if n := h.redraws.Load() - before; n != 0 || l.Free != 1000 || l.Total != 5000 {
		t.Errorf("%d redraws, %d free of %d", n, l.Free, l.Total)
	}
}

// A Missing folder is not read; whether the folder lies on the network
// comes with the load.
func TestHasFreeSpace(t *testing.T) {
	root := makeTree(t, 1)
	h := newHarness(t)
	l := h.l
	var reads atomic.Int32
	l.diskFree = func(string) (uint64, uint64, error) { reads.Add(1); return 1000, 5000, nil }
	l.driveType = func(string) platform.DriveType { return platform.DriveNetwork }
	l.freeEvery = time.Millisecond
	l.Navigate(root)
	if l.HasFreeSpace(false) || l.HasFreeSpace(true) {
		t.Error("while loading")
	}
	h.settle(t)
	if l.HasFreeSpace(false) || !l.HasFreeSpace(true) || time.Since(l.FreeReadAt(true)) > 10*time.Second {
		t.Fatalf("loaded: local %v, network %v, read at %v", l.HasFreeSpace(false), l.HasFreeSpace(true), l.FreeReadAt(true))
	}
	if err := testtemp.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	l.Refresh()
	h.settle(t)
	h.waitFor(t, "Missing", func() bool { return l.Missing })
	n := reads.Load()
	time.Sleep(2 * time.Millisecond)
	l.RefreshFree()
	time.Sleep(20 * time.Millisecond)
	l.Update()
	if l.HasFreeSpace(true) || reads.Load() != n || l.Total != 0 {
		t.Errorf("Missing: %v, %d reads, total %d", l.HasFreeSpace(true), reads.Load()-n, l.Total)
	}
	l.drivesFor = func() []platform.Drive {
		return []platform.Drive{{Root: `C:\`, Type: platform.DriveFixed, Ready: true, Total: 2, Free: 1}, {Root: `N:\`, Type: platform.DriveNetwork, Disconnected: true}}
	}
	l.Navigate(ThisPC)
	h.settle(t)
	if !l.HasFreeSpace(false) || l.HasFreeSpace(true) {
		t.Errorf("This PC: local %v, network %v", l.HasFreeSpace(false), l.HasFreeSpace(true))
	}
}
