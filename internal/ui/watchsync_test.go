package ui

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/waringer/DuxNav/internal/app"
)

// watched counts the registered watches per folder (local.WatchActive, set
// in TestMain).
var watched struct {
	mu sync.Mutex
	n  map[string]int
}

func watchKey(dir string) string { return strings.ToLower(filepath.Clean(dir)) }

func watchActive(dir string, on bool) {
	watched.mu.Lock()
	defer watched.mu.Unlock()
	if watched.n == nil {
		watched.n = map[string]int{}
	}
	if on {
		watched.n[watchKey(dir)]++
	} else {
		watched.n[watchKey(dir)]--
	}
}

// unwatched tells whether a shown lister of a folder is not watched yet:
// the watch starts in a goroutine after loading, and changes before it are
// never reported. Both panes may show the same folder, each with its watch.
func (d *uiDriver) unwatched() bool {
	want := map[string]int{}
	for i, p := range d.u.ws.Panes {
		l := p.Lister()
		if !d.u.ws.Visible(i) || l.Missing || app.IsPseudo(l.Path) {
			continue
		}
		if fi, err := os.Stat(l.Path); err != nil || !fi.IsDir() {
			continue
		}
		want[watchKey(l.Path)]++
	}
	watched.mu.Lock()
	defer watched.mu.Unlock()
	for k, n := range want {
		if watched.n[k] < n {
			return true
		}
	}
	return false
}
