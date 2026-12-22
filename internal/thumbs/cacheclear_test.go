package thumbs

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// Clear waits until counting has closed the folder, and counting does not
// add the files it removed: Windows does not remove a folder that is open
// (CI 2026-12-18).
func TestCacheClearWhileCounting(t *testing.T) {
	dir := t.TempDir()
	c := Open(dir, 1<<30)
	fill(t, c, 3)
	c.Close()

	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	duringWalk = func() {
		once.Do(func() {
			f, err := os.Open(c.Dir()) // as listing the folder does
			if err != nil {
				t.Error(err)
			}
			close(started)
			<-release
			f.Close()
		})
	}
	tries := clearTries
	clearTries = 1 // trying again must not be needed here
	t.Cleanup(func() { duringWalk, clearTries = nil, tries })

	c2 := Open(dir, 1<<30)
	defer c2.Close()
	<-started
	done := make(chan error, 1)
	go func() { done <- c2.Clear() }()
	select {
	case err := <-done:
		t.Errorf("Clear did not wait: %v", err)
		close(release)
	case <-time.After(50 * time.Millisecond):
		close(release)
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	c2.Close()
	if files := cacheFiles(t, c2); len(files) != 0 || c2.Usage() != 0 {
		t.Errorf("usage %d, files %v", c2.Usage(), files)
	}
}

// Another program has a folder or a file of the cache open for a moment:
// Clear tries again. (The folder "v1" itself is never removed.)
func TestCacheClearFolderInUse(t *testing.T) {
	for _, what := range []string{"folder", "file"} {
		t.Run(what, func(t *testing.T) {
			c := Open(t.TempDir(), 1<<30)
			defer c.Close()
			name := fill(t, c, 1)[0]
			p := filepath.Join(c.Dir(), name[:2])
			if what == "file" {
				p = filepath.Join(p, name)
			}
			f, err := os.Open(p)
			if err != nil {
				t.Fatal(err)
			}
			time.AfterFunc(50*time.Millisecond, func() { f.Close() })
			if err := c.Clear(); err != nil {
				t.Fatal(err)
			}
			if entries, err := os.ReadDir(c.Dir()); err != nil || len(entries) != 0 {
				t.Errorf("left %v, %v", entries, err)
			}
		})
	}
}
