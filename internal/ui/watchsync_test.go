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

// watchConfig starts the watcher of the configuration until the test ends
// and waits until it is registered: changes before that are never reported.
func (d *uiDriver) watchConfig() {
	d.t.Helper()
	k := watchKey(filepath.Dir(d.u.settingsPath))
	count := func() int {
		watched.mu.Lock()
		defer watched.mu.Unlock()
		return watched.n[k]
	}
	before := count()
	d.t.Cleanup(d.u.watchConfig())
	d.waitFor("the watch of the configuration", func() bool { return count() > before })
}

// unwatched tells whether a shown lister of a folder is not watched yet:
// the watch starts in a goroutine after loading, and changes before it are
// never reported. Both panes may show the same folder, each with its watch.
// A folder that cannot be watched is not waited for. Limit: a watch that
// was just stopped counts until its goroutine ends, so a lister that shows
// the same folder again may pass as watched a moment too early.
func (d *uiDriver) unwatched() bool {
	want := map[string]int{}
	for i, p := range d.u.ws.Panes {
		l := p.Lister()
		if !d.u.ws.Visible(i) || l.Missing || l.WatchFailed || app.IsPseudo(l.Path) {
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
