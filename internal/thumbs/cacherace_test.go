package thumbs

import (
	"sync"
	"testing"
	"time"
)

// hold makes the first walk of the given kind wait until release is
// called; started is closed when it waits.
func hold(t *testing.T, pruning bool) (started <-chan struct{}, release func()) {
	t.Helper()
	s := make(chan struct{})
	r := make(chan struct{})
	var once sync.Once
	afterWalk = func(p bool) {
		if p != pruning {
			return
		}
		once.Do(func() {
			close(s)
			<-r
		})
	}
	var rel sync.Once
	release = func() { rel.Do(func() { close(r) }) }
	t.Cleanup(func() {
		release()
		afterWalk = nil
	})
	return s, release
}

// waitUsage waits until the cache counted want bytes.
func waitUsage(t *testing.T, c *Cache, want int64) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); c.Usage() != want; {
		if time.Now().After(end) {
			t.Fatalf("usage %d, want %d", c.Usage(), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Files written while pruning start another pruning if the cache is above
// the limit again.
func TestCachePruneWhileWriting(t *testing.T) {
	dir := t.TempDir()
	c := Open(dir, 1<<30)
	fill(t, c, 10)
	c.Close()
	limit := sum(cacheFiles(t, c))

	started, release := hold(t, true)
	c2 := Open(dir, limit)
	defer c2.Close()
	waitUsage(t, c2, limit)
	fill(t, c2, 1) // above the limit: pruning starts and waits
	<-started
	fill(t, c2, 5)
	release()
	c2.Close()
	if got := sum(cacheFiles(t, c2)); got > limit {
		t.Fatalf("%d bytes left, limit %d", got, limit)
	}
	if c2.Usage() != sum(cacheFiles(t, c2)) {
		t.Errorf("usage %d, files %d", c2.Usage(), sum(cacheFiles(t, c2)))
	}
}

// Files written while counting after Open are not lost from the usage.
func TestCacheCountWhileWriting(t *testing.T) {
	dir := t.TempDir()
	c := Open(dir, 1<<30)
	fill(t, c, 5)
	c.Close()

	started, release := hold(t, false)
	c2 := Open(dir, 1<<30)
	defer c2.Close()
	<-started
	fill(t, c2, 5)
	release()
	c2.Close()
	if got := sum(cacheFiles(t, c2)); c2.Usage() < got {
		t.Fatalf("usage %d, files %d", c2.Usage(), got)
	}
}
