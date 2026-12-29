package local

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// watchStarted is called before a watch starts; the function it returns waits
// until the watch is registered: changes before that are never reported.
func watchStarted(t *testing.T) (wait func()) {
	on := make(chan struct{}, 8)
	was := WatchActive
	WatchActive = func(_ string, is bool) {
		if is {
			on <- struct{}{}
		}
	}
	return func() {
		t.Helper()
		select {
		case <-on:
		case <-time.After(20 * time.Second):
			t.Fatal("the watch did not start")
		}
		WatchActive = was
	}
}

func TestWatchReportsChanges(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "old.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	got := make(chan vfs.Changes, 16)
	done := make(chan error, 1)
	active := watchStarted(t)
	go func() { done <- FS{}.Watch(ctx, dir, func(c vfs.Changes) { got <- c }) }()
	active()

	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "old.txt"), filepath.Join(dir, "renamed.txt")); err != nil {
		t.Fatal(err)
	}

	seen := map[string]bool{}
	deadline := time.After(5 * time.Second)
	for !(seen["new.txt"] && seen["old.txt"] && seen["renamed.txt"]) {
		select {
		case c := <-got:
			if c.Overflow {
				t.Fatal("unexpected overflow")
			}
			for _, n := range c.Names {
				seen[n] = true
			}
		case <-deadline:
			t.Fatalf("missing changes, seen %v", seen)
		}
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Watch returned %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Watch did not stop on cancel")
	}
}

func TestWatchMissingDir(t *testing.T) {
	err := FS{}.Watch(context.Background(), filepath.Join(t.TempDir(), "missing"), func(vfs.Changes) {})
	if err == nil {
		t.Fatal("expected an error for a missing directory")
	}
}

func TestStat(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := FS{}.Stat(dir, "f.txt")
	if err != nil || e.Size != 3 || e.IsDir() {
		t.Fatalf("file: %+v %v", e, err)
	}
	e, err = FS{}.Stat(dir, "sub")
	if err != nil || !e.IsDir() || e.Size != 0 {
		t.Fatalf("dir: %+v %v", e, err)
	}
	// Stat must agree with List.
	var listed []vfs.Entry
	if err := (FS{}).List(context.Background(), dir, func(b []vfs.Entry) { listed = append(listed, b...) }); err != nil {
		t.Fatal(err)
	}
	for _, le := range listed {
		se, _ := FS{}.Stat(dir, le.Name)
		if se != le {
			t.Errorf("Stat %+v != List %+v", se, le)
		}
	}
	if _, err := (FS{}).Stat(dir, "nope"); !os.IsNotExist(err) {
		t.Fatalf("missing: %v", err)
	}
}

// TestWatchNetworkDir checks that watching DUXNAV_TEST_WATCH (e.g. a folder
// on a network drive) runs for two seconds without an error. Read-only.
func TestWatchNetworkDir(t *testing.T) {
	dir := os.Getenv("DUXNAV_TEST_WATCH")
	if dir == "" {
		t.Skip("set DUXNAV_TEST_WATCH=<folder> to run")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := (FS{}).Watch(ctx, dir, func(vfs.Changes) {}); err != nil {
		t.Fatalf("watch %s: %v", dir, err)
	}
}
