package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// protectedFS is the disk without the rights for deny and what lies below.
type protectedFS struct {
	local.FS
	deny string
}

func (f protectedFS) refuse(path string) error {
	if _, in := movedPath(path, f.deny, f.deny); in {
		return &fs.PathError{Op: "open", Path: path, Err: fs.ErrPermission}
	}
	return nil
}

func (f protectedFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	if err := f.refuse(dir); err != nil {
		return err
	}
	return f.FS.List(ctx, dir, out)
}

func (f protectedFS) Stat(dir, name string) (vfs.Entry, error) {
	if err := f.refuse(dir); err != nil {
		return vfs.Entry{}, err
	}
	return f.FS.Stat(dir, name)
}

func (f protectedFS) Watch(ctx context.Context, dir string, out func(vfs.Changes)) error {
	if err := f.refuse(dir); err != nil {
		return err
	}
	return f.FS.Watch(ctx, dir, out)
}

// watchedFS is the disk with all rights; it counts its watches, which end
// with an error when failing is closed.
type watchedFS struct {
	local.FS
	mu      sync.Mutex
	running map[string]int
	failing chan struct{}
}

func (f *watchedFS) Watch(ctx context.Context, dir string, out func(vfs.Changes)) error {
	add := func(n int) { f.mu.Lock(); f.running[dir] += n; f.mu.Unlock() }
	add(1)
	defer add(-1)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- f.FS.Watch(ctx, dir, out) }()
	select {
	case err := <-ended:
		return err
	case <-f.failing:
		cancel()
		<-ended
		return ErrAdminEnded
	}
}

func (f *watchedFS) watches(dir string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.running[dir]
}

// watchedTree shows sub, opened as admin and watched; deep lies below it.
func watchedTree(t *testing.T) (h *harness, a *adminHelper, w *watchedFS, sub, deep string) {
	t.Helper()
	sub = filepath.Join(t.TempDir(), "sub")
	deep = filepath.Join(sub, "deep")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	h = newHarness(t)
	h.l.fs = protectedFS{deny: sub}
	w = &watchedFS{running: map[string]int{}, failing: make(chan struct{})}
	a = &adminHelper{fs: w}
	h.l.OpenAdmin = a.open
	h.l.Navigate(sub)
	h.settle(t)
	wantMissing(t, h.l, sub)
	h.l.RetryAsAdmin()
	h.settle(t)
	h.waitWatching(t)
	return h, a, w, sub, deep
}

// Changes in a folder opened as admin and those below appear by
// themselves; the watch ends when the tab is hidden, leaves or is closed.
func TestWatchAsAdmin(t *testing.T) {
	h, a, w, sub, deep := watchedTree(t)
	l := h.l
	only := func(dir string) {
		t.Helper()
		for _, d := range []string{sub, deep} {
			want := 0
			if d == dir {
				want = 1
			}
			h.waitFor(t, "watches of "+filepath.Base(d), func() bool { return w.watches(d) == want })
		}
		if l.WatchFailed {
			t.Fatal("WatchFailed")
		}
	}
	only(sub)
	l.Navigate(deep)
	h.settle(t)
	h.waitWatching(t)
	only(deep)

	l.Suspend()
	only("")
	if err := os.WriteFile(filepath.Join(deep, "hidden.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	l.Resume()
	h.settle(t)
	if l.IndexOf("hidden.txt") < 0 {
		t.Error("a change while hidden is missing")
	}
	h.waitWatching(t)
	only(deep)

	l.Navigate(filepath.Dir(sub))
	h.settle(t)
	only("")
	h.waitWatching(t) // with the own rights again
	a.want(t, "left", 1, 1)

	l.Navigate(sub)
	h.settle(t)
	l.RetryAsAdmin()
	h.settle(t)
	only(sub)
	l.Close()
	only("")
	a.want(t, "closed", 2, 2)
}

// When the helper ends, the list stays, not watched; the next load shows
// the notice, without a prompt.
func TestWatchAsAdminEnds(t *testing.T) {
	h, a, w, sub, _ := watchedTree(t)
	close(w.failing)
	h.waitFor(t, "WatchFailed", func() bool { return h.l.WatchFailed })
	if h.l.Missing || h.l.Len() != 1 || !h.l.AsAdmin() {
		t.Fatalf("missing %v, rows %d", h.l.Missing, h.l.Len())
	}
	h.l.grant.fs = errListFS{err: ErrAdminEnded}
	h.l.Refresh()
	h.settle(t)
	wantMissing(t, h.l, sub)
	if !h.l.CanRetryAsAdmin() {
		t.Error("cannot be tried again")
	}
	a.want(t, "ended", 1, 1)
}

// The folder opened as admin, deleted by another program, becomes Missing.
// Its watch may end with an error, as that of the helper does.
func TestWatchAsAdminDeleted(t *testing.T) {
	h, a, w, sub, _ := watchedTree(t)
	if err := testtemp.RemoveAll(sub); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(sub); errors.Is(err, fs.ErrNotExist) {
		close(w.failing)
	}
	h.waitFor(t, "Missing", func() bool { return h.l.Missing && !h.l.Loading })
	wantMissing(t, h.l, sub)
	if h.l.Denied {
		t.Error("denied, want not found")
	}
	a.want(t, "deleted", 1, 0)
}
