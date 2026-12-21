package ui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
)

// openPathsTree makes the folders a, b and c, each with the files 1.txt to
// 3.txt.
func openPathsTree(t *testing.T) (root, a, b, c string) {
	t.Helper()
	root = t.TempDir()
	a, b, c = filepath.Join(root, "a"), filepath.Join(root, "b"), filepath.Join(root, "c")
	for _, dir := range []string{a, b, c} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, n := range []string{"1.txt", "2.txt", "3.txt"} {
			if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return root, a, b, c
}

// openPathsDriver is a window whose active pane shows root (current) and,
// never loaded, a.
func openPathsDriver(t *testing.T, root, a string) *uiDriver {
	t.Helper()
	d := newDriver(t)
	d.u.Open(root)
	d.u.ws.AddTab(0, a, -1, false)
	d.settle()
	return d
}

// waitTabs waits until the active pane has the tabs want with current in
// front, loaded.
func (d *uiDriver) waitTabs(current int, want ...string) {
	d.t.Helper()
	p := d.u.ws.Panes[d.u.ws.Active]
	deadline := time.Now().Add(10 * time.Second)
	for !slices.Equal(tabPathsUI(p), want) || p.Current != current {
		if time.Now().After(deadline) {
			d.t.Fatalf("tabs %q current %d, want %q current %d", tabPathsUI(p), p.Current, want, current)
		}
		time.Sleep(5 * time.Millisecond)
		d.frame()
	}
	d.settle()
	if got := tabPathsUI(p); !slices.Equal(got, want) || p.Current != current {
		d.t.Fatalf("settled: tabs %q current %d, want %q current %d", got, p.Current, want, current)
	}
}

// cursorIs checks the entry under the cursor of the active lister.
func (d *uiDriver) cursorIs(name string) {
	d.t.Helper()
	if e, ok := d.u.lister().CursorEntry(); !ok || e.Name != name {
		d.t.Fatalf("cursor on %+v, want %q", e, name)
	}
}

// TestStartOpenFolder: a start path that a tab of the session shows makes
// that tab current; a file does so too and gets the cursor (F11e).
func TestStartOpenFolder(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	root, a, b, _ := openPathsTree(t)
	d := openPathsDriver(t, root, a)
	if err := config.Save(sessionFile, d.u.Snapshot()); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, path string
		current    int
		tabs       []string
		cursor     string
	}{
		{"folder", a, 1, []string{root, a}, "1.txt"},
		{"file", filepath.Join(a, "2.txt"), 1, []string{root, a}, "2.txt"},
		{"file of a folder not open", filepath.Join(b, "3.txt"), 1, []string{root, b, a}, "3.txt"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := newDriver(t)
			d.u.Start([]string{c.path}, "home-not-used")
			d.waitTabs(c.current, c.tabs...)
			d.cursorIs(c.cursor)
		})
	}
}

// TestStartWithoutSessionPaths: both panes show the first path, the others
// become tabs of the active one.
func TestStartWithoutSessionPaths(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	_, a, b, c := openPathsTree(t)
	d := newDriver(t)
	d.u.Start([]string{filepath.Join(a, "2.txt"), b, c}, "home-not-used")
	d.waitFor("the tabs", func() bool { return len(d.u.ws.Panes[0].Tabs) == 3 })
	d.waitTabs(2, a, b, c)
	if p := d.u.ws.Panes[1]; len(p.Tabs) != 1 || p.Lister().Path != a {
		t.Fatalf("other pane: %q", tabPathsUI(p))
	}
}

// TestOpenRemoteFile: the folder of a file is a new tab, or the tab that
// shows it, loaded or not; there the cursor moves without a history entry.
func TestOpenRemoteFile(t *testing.T) {
	root, a, b, _ := openPathsTree(t)
	d := openPathsDriver(t, root, a)
	u := d.u
	u.openRemote([]string{filepath.Join(b, "2.txt")})
	d.waitTabs(1, root, b, a)
	d.cursorIs("2.txt")
	u.openRemote([]string{filepath.Join(a, "3.txt")}) // never loaded
	d.waitTabs(2, root, b, a)
	d.cursorIs("3.txt")
	u.openRemote([]string{filepath.Join(a, "2.txt")}) // the current tab
	d.waitFor("the cursor", func() bool { e, ok := u.lister().CursorEntry(); return ok && e.Name == "2.txt" })
	u.openRemote([]string{filepath.Join(b, "3.txt")}) // loaded before
	d.waitTabs(1, root, b, a)
	d.cursorIs("3.txt")
	for _, l := range u.ws.Panes[0].Tabs {
		if l.CanBack() {
			t.Errorf("history entry in %s", l.Path)
		}
	}
}

// TestOpenRemoteSeveral: each path is a tab behind the current one in the
// order given; only the last, the current one, loads.
func TestOpenRemoteSeveral(t *testing.T) {
	root, a, b, c := openPathsTree(t)
	d := openPathsDriver(t, root, a)
	p := d.u.ws.Panes[0]
	// a is open; b comes twice.
	d.u.openRemote([]string{b, a, filepath.Join(b, "2.txt"), c})
	d.waitTabs(2, root, b, c, a)
	if !p.Tabs[1].Deferred() || !p.Tabs[3].Deferred() {
		t.Fatal("a tab in the background loaded")
	}
	d.u.ws.SelectTab(0, 1)
	d.settle()
	d.cursorIs("2.txt")
	// The last one is open already.
	d.u.openRemote([]string{c, root})
	d.waitTabs(0, root, b, c, a)
}

// TestOpenRemoteHangs: a drive that does not answer holds neither the
// window nor the tab for longer than resolveLimit.
func TestOpenRemoteHangs(t *testing.T) {
	root, a, b, _ := openPathsTree(t)
	d := openPathsDriver(t, root, a)
	f := &fakeHook{}
	d.u.hook = f
	hold := make(chan struct{})
	old := resolveLimit
	resolveLimit = 200 * time.Millisecond
	statPath = func(p string) (os.FileInfo, error) {
		if app.SamePath(p, b) {
			<-hold
		}
		return os.Stat(p)
	}
	t.Cleanup(func() {
		close(hold)
		statPath, resolveLimit = os.Stat, old
	})
	start := time.Now()
	d.u.openRemote([]string{filepath.Join(a, "3.txt"), b})
	if took := time.Since(start); f.activated != 1 || took >= resolveLimit {
		t.Fatalf("the window waits for the drive: activated %d after %v", f.activated, took)
	}
	d.waitTabs(1, root, b, a)
	d.u.ws.SelectTab(0, 2)
	d.settle()
	d.cursorIs("3.txt") // the answer for a counted
}
