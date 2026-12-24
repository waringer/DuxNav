package thumbs

import (
	"image/png"
	"io"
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
	finish(c)
	limit := sum(cacheFiles(t, c))

	started, release := hold(t, true)
	c2 := Open(dir, limit)
	defer c2.Close()
	waitUsage(t, c2, limit)
	fill(t, c2, 1) // above the limit: pruning starts and waits
	<-started
	fill(t, c2, 5)
	release()
	finish(c2)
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
	finish(c)

	started, release := hold(t, false)
	c2 := Open(dir, 1<<30)
	defer c2.Close()
	<-started
	fill(t, c2, 5)
	release()
	finish(c2)
	if got := sum(cacheFiles(t, c2)); c2.Usage() < got {
		t.Fatalf("usage %d, files %d", c2.Usage(), got)
	}
}

// A thumbnail that is made while the cache is cleared is not stored: the
// cache is empty afterwards and its usage 0 (ChatGPT review 2026-12-17).
func TestCacheClearWhileMaking(t *testing.T) {
	c := Open(t.TempDir(), 1<<30)
	defer c.Close()
	waitUsage(t, c, 0)
	src := t.TempDir()
	img := quad(200, 100)
	p := write(t, src, "a.png", encoded(t, func(w io.Writer) error { return png.Encode(w, img) }))

	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	beforeStore = func() {
		once.Do(func() {
			close(started)
			<-release
		})
	}
	t.Cleanup(func() { beforeStore = nil })

	done := make(chan error)
	go func() {
		_, err := c.Get(p, 1, time.Now(), 128)
		done <- err
	}()
	<-started
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if files := cacheFiles(t, c); len(files) != 0 || c.Usage() != 0 {
		t.Fatalf("usage %d, files %v", c.Usage(), files)
	}
	// Made again afterwards, it is stored.
	if _, err := c.Get(p, 1, time.Now(), 128); err != nil {
		t.Fatal(err)
	}
	if files := cacheFiles(t, c); len(files) != 1 || c.Usage() != sum(files) {
		t.Fatalf("again: usage %d, files %v", c.Usage(), files)
	}
}
