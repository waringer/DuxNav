//go:build windows

package shell

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Recycling puts the file into the developer's recycle bin, so it only runs
// on request.
func TestRecycle(t *testing.T) {
	if os.Getenv("DUXNAV_TEST_RECYCLE") == "" {
		t.Skip("set DUXNAV_TEST_RECYCLE=1 to put a temp file into the recycle bin")
	}
	l, _ := testLane(t)
	p := filepath.Join(t.TempDir(), "duxnav-recycle-test.txt")
	os.WriteFile(p, []byte("x"), 0o644)
	var orig, bin string
	if err := l.Recycle(context.Background(), []string{p}, 0, func(o, b string) { orig, bin = o, b }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("still there: %v", err)
	}
	t.Logf("recycled %q as %q", orig, bin)
	if orig != p || !strings.HasPrefix(filepath.Base(bin), "$R") {
		t.Fatalf("reported %q as %q", orig, bin)
	}
	// Take it back out as Undo does: the file and its $I entry.
	if err := os.Rename(bin, p); err != nil {
		t.Fatal(err)
	}
	info := filepath.Join(filepath.Dir(bin), "$I"+filepath.Base(bin)[2:])
	if err := os.Remove(info); err != nil {
		t.Fatal(err)
	}
}

// Cancelling stops the shell before the next path; a context cancelled
// before the worker runs touches nothing.
func TestRecycleCancel(t *testing.T) {
	if os.Getenv("DUXNAV_TEST_RECYCLE") == "" {
		t.Skip("set DUXNAV_TEST_RECYCLE=1 to put a temp file into the recycle bin")
	}
	l, _ := testLane(t)
	dir := t.TempDir()
	var paths []string
	for _, n := range []string{"duxnav-cancel-1.txt", "duxnav-cancel-2.txt"} {
		p := filepath.Join(dir, n)
		os.WriteFile(p, []byte("x"), 0o644)
		paths = append(paths, p)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := l.Recycle(ctx, paths, 0, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled before: %v", err)
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("touched although cancelled before: %v", err)
		}
	}

	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	var bins []string
	err := l.Recycle(ctx, paths, 0, func(_, bin string) {
		bins = append(bins, bin)
		cancel() // after the first
	})
	if !errors.Is(err, context.Canceled) || len(bins) != 1 {
		t.Fatalf("cancelled after the first: %v, %d recycled", err, len(bins))
	}
	if _, err := os.Stat(paths[1]); err != nil {
		t.Fatalf("the second was recycled too: %v", err)
	}
	// Take the first back out as Undo does.
	if err := os.Rename(bins[0], paths[0]); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(filepath.Dir(bins[0]), "$I"+filepath.Base(bins[0])[2:]))
}

// In a place without a recycle bin nothing is deleted. It needs such a
// folder, e.g. DUXNAV_TEST_NOBIN=\\wsl.localhost\Ubuntu\tmp.
func TestRecycleNoBin(t *testing.T) {
	base := os.Getenv("DUXNAV_TEST_NOBIN")
	if base == "" {
		t.Skip("set DUXNAV_TEST_NOBIN to a folder without a recycle bin")
	}
	l, _ := testLane(t)
	dir, err := os.MkdirTemp(base, "duxnav-nobin")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	file, sub := filepath.Join(dir, "a.txt"), filepath.Join(dir, "sub")
	os.WriteFile(file, []byte("x"), 0o644)
	os.Mkdir(sub, 0o755)
	os.WriteFile(filepath.Join(sub, "b.txt"), []byte("x"), 0o644)
	for _, paths := range [][]string{{file, sub}, {sub}} {
		if err := l.Recycle(context.Background(), paths, 0, func(o, _ string) { t.Errorf("%s is gone", o) }); !errors.Is(err, ErrNoBin) {
			t.Errorf("Recycle(%q) = %v, want ErrNoBin", paths, err)
		}
	}
	for _, p := range []string{file, filepath.Join(sub, "b.txt")} {
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
	}
}
