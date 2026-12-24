package thumbs

import (
	"testing"
	"time"
)

// stopsWhile calls Stop and fails if it does not return while a walk
// hangs until release.
func stopsWhile(t *testing.T, c *Cache, release func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.Stop()
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		release()
		<-done
		t.Fatal("Stop waited for the disk")
	}
}

// filled is a folder with a cache of n thumbnails; it returns their size.
func filled(t *testing.T, n int) (dir string, size int64) {
	t.Helper()
	dir = t.TempDir()
	c := Open(dir, 1<<30)
	fill(t, c, n)
	finish(c)
	return dir, sum(cacheFiles(t, c))
}

// Stop does not wait for counting; the counting neither goes on nor starts
// a pruning afterwards. The next Open counts and prunes as usual.
func TestCacheStopWhileCounting(t *testing.T) {
	dir, total := filled(t, 10)
	started, release := hold(t, false)
	c := Open(dir, total/2)
	<-started
	stopsWhile(t, c, release)
	release()
	c.Close()
	if left := cacheFiles(t, c); len(left) != 10 {
		t.Errorf("%d of 10 files left: pruned after Stop", len(left))
	}
	if c.Usage() != 0 {
		t.Errorf("usage %d taken over after Stop", c.Usage())
	}

	c = Open(dir, total/2)
	finish(c)
	if got := sum(cacheFiles(t, c)); got > total/2 || got == 0 || c.Usage() != got {
		t.Errorf("opened again: %d bytes, limit %d, usage %d", got, total/2, c.Usage())
	}
}

// Stop does not wait for pruning, which removes nothing afterwards.
func TestCacheStopWhilePruning(t *testing.T) {
	dir, total := filled(t, 10)
	started, release := hold(t, true)
	c := Open(dir, total/2)
	<-started // the files are listed, none is removed yet
	stopsWhile(t, c, release)
	release()
	c.Close()
	if left := cacheFiles(t, c); len(left) != 10 {
		t.Errorf("%d of 10 files left after Stop", len(left))
	}
	again := false
	afterWalk = func(bool) { again = true }
	c.SetLimit(1)
	c.Close()
	if left := cacheFiles(t, c); again || len(left) != 10 {
		t.Errorf("pruning started after Stop: %v, %d of 10 files left", again, len(left))
	}
}

// Listing the files ends after Stop too.
func TestCacheStopEndsWalk(t *testing.T) {
	dir, _ := filled(t, 3)
	c := Open(dir, 1<<30)
	c.wg.Wait()
	if n := len(c.walk(c.gen)); n != 3 {
		t.Fatalf("%d files before", n)
	}
	c.Stop()
	if n := len(c.walk(c.gen)); n != 0 {
		t.Errorf("%d files listed after Stop", n)
	}
}

// A Clear while pruning ends the pruning: it does not go through the rest
// of its list.
func TestCacheClearEndsPruning(t *testing.T) {
	dir, total := filled(t, 10)
	started, release := hold(t, true)
	c := Open(dir, total/2)
	defer c.Close()
	<-started
	c.mu.Lock()
	c.gen++ // what Clear does first
	c.mu.Unlock()
	release()
	c.wg.Wait()
	if left := cacheFiles(t, c); len(left) != 10 {
		t.Errorf("%d of 10 files left", len(left))
	}
}
