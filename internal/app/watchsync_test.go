package app

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// watched counts the registered watches per folder (local.WatchActive, set
// in TestMain).
var watched struct {
	mu sync.Mutex
	n  map[string]int
}

func watchActive(dir string, on bool) {
	watched.mu.Lock()
	defer watched.mu.Unlock()
	if watched.n == nil {
		watched.n = map[string]int{}
	}
	k := strings.ToLower(filepath.Clean(dir))
	if on {
		watched.n[k]++
	} else {
		watched.n[k]--
	}
}

// waitWatched waits until n watches of dir are registered: changes before
// that are never reported.
func waitWatched(t *testing.T, dir string, n int) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(time.Millisecond) {
		watched.mu.Lock()
		got := watched.n[strings.ToLower(filepath.Clean(dir))]
		watched.mu.Unlock()
		if got >= n {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("%d watches of %s, want %d", got, dir, n)
		}
	}
}
