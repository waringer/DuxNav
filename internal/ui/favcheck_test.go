package ui

import (
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// hangFavStat makes favStat hang for the path stored in hang until the
// test ends and counts the calls per path.
func hangFavStat(t *testing.T, hang *atomic.Value) (calls func(string) int) {
	gate := make(chan struct{})
	var mu sync.Mutex
	n := map[string]int{}
	favStat = func(p string) (os.FileInfo, error) {
		mu.Lock()
		n[p]++
		mu.Unlock()
		if h, _ := hang.Load().(string); p == h {
			<-gate
		}
		return os.Stat(p)
	}
	t.Cleanup(func() {
		close(gate)
		favStat = os.Stat
	})
	return func(p string) int {
		mu.Lock()
		defer mu.Unlock()
		return n[p]
	}
}

// A folder still being checked is not checked again when the page is
// shown once more.
func TestFavCheckOnce(t *testing.T) {
	var hang atomic.Value
	calls := hangFavStat(t, &hang)
	d, dirs := favPageDriver(t)
	d.waitFor("first check", func() bool { return len(favDoc{d.u}.st().checking) == 0 })
	hang.Store(dirs["alpha"])
	before := calls(dirs["alpha"])
	doc := favDoc{d.u}
	doc.shown()
	doc.shown()
	d.frames(200 * time.Millisecond)
	if n := calls(dirs["alpha"]) - before; n != 1 {
		t.Fatalf("alpha checked %d times, want 1", n)
	}
}

// A share that does not answer holds up only its own row: a missing
// folder turns red meanwhile.
func TestFavCheckNoWait(t *testing.T) {
	var hang atomic.Value
	hangFavStat(t, &hang)
	d, dirs := favPageDriver(t)
	d.waitFor("first check", func() bool { return len(favDoc{d.u}.st().checking) == 0 })
	hang.Store(dirs["alpha"])
	st := favDoc{d.u}.st()
	st.missing = nil
	favDoc{d.u}.shown()
	d.waitFor("gone red", func() bool { return st.missing[dirs["gone"]] })
	if !st.checking[dirs["alpha"]] {
		t.Fatal("alpha is not being checked")
	}
}
