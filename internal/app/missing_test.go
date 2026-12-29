package app

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs"
)

// wantMissing fails unless the lister shows path as Missing: no entries,
// no message, no watcher.
func wantMissing(t *testing.T, l *Lister, path string) {
	t.Helper()
	if !l.Missing || l.Path != path || l.Message != "" || l.Len() != 0 || l.watchCancel != nil {
		t.Fatalf("missing %v, path %q (want %q), message %q, rows %d, watching %v",
			l.Missing, l.Path, path, l.Message, l.Len(), l.watchCancel != nil)
	}
}

// A restored location that is gone stays the location, shown as Missing,
// with no history.
func TestRestoreMissing(t *testing.T) {
	root := makeTree(t, 1)
	h := newHarness(t)
	gone := filepath.Join(root, "beta", "gone", "deeper")
	h.l.Restore(gone)
	h.settle(t)
	wantMissing(t, h.l, gone)
	if h.l.CanBack() {
		t.Fatal("restore must not create history")
	}
}

// A tab of a restored session that is gone is Missing once shown.
func TestDeferMissing(t *testing.T) {
	root := makeTree(t, 1)
	h := newHarness(t)
	gone := filepath.Join(root, "gone")
	h.l.Defer(gone)
	h.l.Resume()
	h.settle(t)
	wantMissing(t, h.l, gone)
}

// A tab whose folder went while it was hidden is Missing when shown again;
// Retry (Refresh) after the folder is back shows it and watches again.
func TestResumeMissingRetry(t *testing.T) {
	root := makeTree(t, 1)
	h := newHarness(t)
	inner := filepath.Join(root, "beta", "inner")
	if err := os.WriteFile(filepath.Join(inner, "a.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	h.l.Navigate(inner)
	h.settle(t)
	h.l.Suspend()
	if err := testtemp.RemoveAll(inner); err != nil {
		t.Fatal(err)
	}
	h.l.Resume()
	h.settle(t)
	wantMissing(t, h.l, inner)

	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	h.l.Refresh()
	h.settle(t)
	if h.l.Missing || h.l.Path != inner || h.l.Message != "" || h.l.watchCancel == nil {
		t.Fatalf("retry: missing %v, path %q, message %q, watching %v", h.l.Missing, h.l.Path, h.l.Message, h.l.watchCancel != nil)
	}
}

// The folder shown, deleted by another program, becomes Missing.
func TestWatchMissing(t *testing.T) {
	root := makeTree(t, 1)
	h := newHarness(t)
	inner := filepath.Join(root, "beta", "inner")
	h.l.Navigate(inner)
	h.settle(t)
	if err := testtemp.Remove(inner); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "Missing", func() bool { return h.l.Missing && !h.l.Loading })
	wantMissing(t, h.l, inner)
}

// Up from a Missing location opens the nearest parent that exists, with
// the folder it came from selected if it is there, and no history.
func TestUpFromMissing(t *testing.T) {
	root := makeTree(t, 1)
	h := newHarness(t)
	beta := filepath.Join(root, "beta")
	h.l.Restore(filepath.Join(beta, "gone", "deeper"))
	h.settle(t)
	h.l.Up()
	h.settle(t)
	if h.l.Missing || h.l.Path != beta || h.l.Message != "" || h.l.CanBack() {
		t.Fatalf("up: missing %v, path %q, message %q, back %v", h.l.Missing, h.l.Path, h.l.Message, h.l.CanBack())
	}

	gone := filepath.Join(beta, "gone")
	h.l.Restore(gone)
	h.settle(t)
	wantMissing(t, h.l, gone)
	if err := os.Mkdir(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	h.l.Up()
	h.settle(t)
	if e, ok := h.l.CursorEntry(); h.l.Path != beta || !ok || e.Name != "gone" {
		t.Fatalf("up: path %q, cursor %v %v", h.l.Path, ok, e)
	}
}

// Without its drive, a Missing location goes up to This PC.
func TestMissingDrive(t *testing.T) {
	home := `C:\home`
	f := denyFS{dirs: map[string][]vfs.Entry{home: {{Name: "x.txt"}}}, deny: map[string]bool{}}
	h := newDenyHarness(t, f, home)
	h.l.drivesFor = func() []platform.Drive { return nil }
	gone := `Q:\a\b`
	h.l.Restore(gone)
	h.settle(t)
	wantMissing(t, h.l, gone)
	h.l.Up()
	h.settle(t)
	if h.l.Path != ThisPC || h.l.Missing || h.l.Message != "" {
		t.Fatalf("up: path %q, missing %v, message %q", h.l.Path, h.l.Missing, h.l.Message)
	}
}

// deniedTree is X:\home with the folder sub and a file; sub is denied.
func deniedTree() (f denyFS, home, sub string) {
	home = filepath.Join(string(filepath.Separator)+"x", "home")
	if filepath.Separator == '\\' {
		home = `X:\home`
	}
	sub = filepath.Join(home, "sub")
	return denyFS{
		dirs: map[string][]vfs.Entry{home: {dirE("a"), dirE("sub"), fileE("x.txt", 1)}, sub: {fileE("y.txt", 1)}},
		deny: map[string]bool{sub: true},
	}, home, sub
}

// A folder without the rights to list it is Denied at its own path, as the
// first location and in a tab shown later; Retry lists it once it may.
func TestRestoreDenied(t *testing.T) {
	for name, open := range map[string]func(l *Lister, path string){
		"restore": func(l *Lister, path string) { l.Restore(path) },
		"defer":   func(l *Lister, path string) { l.Defer(path); l.Resume() },
	} {
		f, _, sub := deniedTree()
		h := &harness{dirty: make(chan struct{}, 1)}
		h.l = NewLister(f, h.wake)
		h.l.diskFree = func(string) (uint64, uint64, error) { return 0, 0, nil }
		open(h.l, sub)
		h.settle(t)
		wantMissing(t, h.l, sub)
		if !h.l.Denied || h.l.CanBack() {
			t.Fatalf("%s: denied %v, back %v", name, h.l.Denied, h.l.CanBack())
		}

		h.l.Refresh()
		h.settle(t)
		wantMissing(t, h.l, sub)
		delete(f.deny, sub)
		h.l.Refresh()
		h.settle(t)
		if h.l.Missing || h.l.Denied || h.l.Path != sub || h.l.Len() != 1 {
			t.Fatalf("%s: retry: missing %v, denied %v, path %q, rows %d", name, h.l.Missing, h.l.Denied, h.l.Path, h.l.Len())
		}
	}
}

// The folder shown loses its rights: Denied with the next load. Up opens
// the parent with the cursor on the folder, or shows that as Denied too.
func TestUpFromDenied(t *testing.T) {
	f, home, sub := deniedTree()
	delete(f.deny, sub)
	h := newDenyHarness(t, f, sub)
	f.deny[sub] = true
	h.l.Refresh()
	h.settle(t)
	wantMissing(t, h.l, sub)
	if !h.l.Denied {
		t.Fatal("refresh: not denied")
	}

	h.l.Up()
	h.settle(t)
	if e, ok := h.l.CursorEntry(); h.l.Path != home || h.l.Missing || !ok || e.Name != "sub" || h.l.CanBack() {
		t.Fatalf("up: path %q, missing %v, cursor %v %v, back %v", h.l.Path, h.l.Missing, ok, e, h.l.CanBack())
	}

	h.l.Navigate(sub)
	h.settle(t)
	f.deny[home] = true
	h.l.Up()
	h.settle(t)
	wantMissing(t, h.l, home)
	if !h.l.Denied {
		t.Fatal("up to a denied parent: not denied")
	}
}

// partFS denies the listing of every folder after its first entry.
type partFS struct{ denyFS }

func (f partFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	out([]vfs.Entry{fileE("first.txt", 1)})
	return &fs.PathError{Op: "readdir", Path: dir, Err: fs.ErrPermission}
}

// A listing denied after its first entries keeps them, with a message.
func TestDeniedAfterEntries(t *testing.T) {
	f, home, sub := deniedTree()
	h := newDenyHarness(t, f, home)
	h.l.fs = partFS{f}
	h.l.Navigate(sub)
	// The entry is shown before the listing ends, or with it.
	h.settle(t)
	if h.l.Path != sub || h.l.Missing || h.l.Denied || h.l.Len() != 1 || h.l.Message == "" {
		t.Fatalf("path %q, missing %v, denied %v, rows %d, message %q", h.l.Path, h.l.Missing, h.l.Denied, h.l.Len(), h.l.Message)
	}
}

// A folder deleted by a job while its tab was hidden still opens the
// nearest parent when shown, not Missing.
func TestRemovedSuspendedFallsBack(t *testing.T) {
	root := makeTree(t, 1)
	h := newHarness(t)
	beta, inner := filepath.Join(root, "beta"), filepath.Join(root, "beta", "inner")
	h.l.Navigate(inner)
	h.settle(t)
	h.l.Suspend()
	if err := testtemp.RemoveAll(inner); err != nil {
		t.Fatal(err)
	}
	h.l.removed(newGoneIndex([]string{inner}))
	h.l.Resume()
	h.settle(t)
	if h.l.Missing || h.l.Path != beta || h.l.Message != "" {
		t.Fatalf("resume: missing %v, path %q, message %q", h.l.Missing, h.l.Path, h.l.Message)
	}
}
