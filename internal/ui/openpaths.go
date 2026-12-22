package ui

import (
	"path/filepath"
	"time"

	"github.com/waringer/DuxNav/internal/app"
)

// resolveLimit is how long openPaths waits for the drives of its paths (a
// variable for the tests).
var resolveLimit = 2 * time.Second

// pathTarget is what a path from outside shows: a folder and, if the path
// is a file, its name for the cursor.
type pathTarget struct {
	dir, name string
}

// resolvePaths finds out which of paths are files. It reads the disk: not
// on the UI goroutine. A path that cannot be read, or whose drive does not
// answer within resolveLimit, counts as a folder: the lister loading it
// finds out the rest.
func resolvePaths(paths []string) []pathTarget {
	type answer struct {
		i    int
		file bool
	}
	out := make([]pathTarget, len(paths))
	answers := make(chan answer, len(paths)) // late ones do not block
	stat, open := statPath, 0
	for i, p := range paths {
		out[i].dir = p
		if app.IsPseudo(p) {
			continue
		}
		open++
		go func() {
			fi, err := stat(p)
			answers <- answer{i, err == nil && !fi.IsDir()}
		}()
	}
	limit := time.NewTimer(resolveLimit)
	defer limit.Stop()
	for ; open > 0; open-- {
		select {
		case a := <-answers:
			if p := paths[a.i]; a.file {
				out[a.i] = pathTarget{filepath.Dir(p), filepath.Base(p)}
			}
		case <-limit.C:
			return out
		}
	}
	return out
}

// openPaths shows paths (command line arguments) in tabs of the pane that is
// active now, see showPaths, once it is known which of them are files. The
// paths of several calls show in the order of the calls: each waits for the
// one before, which takes at most resolveLimit. opened is the tab that was
// opened for the first path already, or nil.
func (u *Window) openPaths(paths []string, opened *app.Lister) {
	if len(paths) == 0 {
		return
	}
	idx, prev, done := u.ws.Active, u.openDone, make(chan struct{})
	u.openDone = done
	go func() {
		defer close(done)
		ts := resolvePaths(paths)
		if prev != nil {
			<-prev
		}
		u.post(func() { u.showPaths(idx, ts, opened) })
	}()
}

// showPaths shows each of ts in a tab of pane idx, or of the active one if
// that is no longer shown: the tab that shows the folder already (W1b), else
// a new one. New tabs come behind the current one in the order of ts. The
// last of ts becomes current, the others load when shown. With opened (see
// openPaths) the first of ts has its tab. The focus stays with the user who
// went to the other pane meanwhile.
func (u *Window) showPaths(idx int, ts []pathTarget, opened *app.Lister) {
	if !u.ws.Visible(idx) {
		idx = u.ws.Active
	}
	pane := u.ws.Panes[idx]
	src, after := pane.Lister(), pane.Current
	var first pathTarget
	if opened != nil {
		first, ts = ts[0], ts[1:]
	}
	for n, t := range ts {
		last := n == len(ts)-1
		i := openTab(pane.Tabs, t.dir)
		if i < 0 && opened != nil && app.SamePath(t.dir, first.dir) &&
			app.SamePath(opened.Path, filepath.Join(first.dir, first.name)) {
			i = pane.Index(opened) // still loading: its path is the file
		}
		if i < 0 {
			l := u.addTab(idx, t.dir, after, last, src)
			after++
			if t.name != "" {
				l.Reveal(filepath.Join(t.dir, t.name))
			}
			continue
		}
		if last {
			u.ws.SelectTab(idx, i) // loads a deferred tab
		}
		switch l := pane.Tabs[i]; {
		case t.name == "":
		case l.Deferred():
			l.Reveal(filepath.Join(t.dir, t.name))
		default: // the folder is shown: no history entry
			l.SelectWhenAppears([]string{t.name})
		}
	}
	if idx == u.ws.Active {
		u.focusList = true
	}
}

// openRemote brings the window to the front and opens the paths of a later
// start (none: just the window) as openPaths does.
func (u *Window) openRemote(paths []string) {
	u.focusList = true
	if u.hook != nil {
		u.hook.activate()
	}
	u.openPaths(paths, nil)
}

// openTab returns the index of the tab that shows path, or -1.
func openTab(tabs []*app.Lister, path string) int {
	path = filepath.Clean(path)
	for i, l := range tabs {
		if app.SamePath(filepath.Clean(l.Path), path) {
			return i
		}
	}
	return -1
}
