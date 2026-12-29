package local

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

func anywhere(string) error { return nil }

// startOpenWatch watches dir with OpenWatch, opened with the backup
// privilege like in the helper, and returns once the changes are recorded.
func startOpenWatch(t *testing.T, dir string, out func(vfs.Changes)) (cancel func(), ended chan error) {
	t.Helper()
	on := make(chan struct{}, 2)
	WatchActive = func(_ string, is bool) {
		if is {
			on <- struct{}{}
		}
	}
	var run func(context.Context, func(vfs.Changes)) error
	var err error
	platform.WithBackup(func() { run, err = FS{}.OpenWatch(dir, anywhere) })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ended = make(chan error, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ended <- run(ctx, out)
	}()
	t.Cleanup(func() { cancel(); <-done; WatchActive = nil })
	select {
	case <-on:
	case err := <-ended:
		t.Fatalf("the watch ended: %v", err)
	}
	return cancel, ended
}

// awaitNames waits until the changes in got named all of names.
func awaitNames(t *testing.T, got chan vfs.Changes, names ...string) {
	t.Helper()
	missing := map[string]bool{}
	for _, n := range names {
		missing[n] = true
	}
	deadline := time.After(5 * time.Second)
	for len(missing) > 0 {
		select {
		case c := <-got:
			if c.Overflow {
				t.Fatal("unexpected overflow")
			}
			for _, n := range c.Names {
				delete(missing, n)
			}
		case <-deadline:
			t.Fatalf("not reported: %v", missing)
		}
	}
}

func awaitEnd(t *testing.T, ended chan error) error {
	t.Helper()
	select {
	case err := <-ended:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("the watch did not end")
		return nil
	}
}

func TestOpenWatch(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ä dir")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	got := make(chan vfs.Changes, 100)
	cancel, ended := startOpenWatch(t, dir, func(c vfs.Changes) { got <- c })
	a, b := filepath.Join(dir, "a ü.txt"), filepath.Join(dir, "b.txt")
	must(os.WriteFile(a, nil, 0o644))
	must(os.Mkdir(filepath.Join(dir, "sub"), 0o755))
	awaitNames(t, got, "a ü.txt", "sub")
	must(os.WriteFile(a, []byte("more"), 0o644))
	awaitNames(t, got, "a ü.txt")
	must(os.Rename(a, b))
	awaitNames(t, got, "a ü.txt", "b.txt")
	must(os.Remove(b))
	awaitNames(t, got, "b.txt")

	cancel()
	if err := awaitEnd(t, ended); err != nil {
		t.Errorf("cancelled: %v", err)
	}
	// The folder is open no more: one that is cannot be opened alone.
	p, err := windows.UTF16PtrFromString(dir)
	must(err)
	h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatalf("still open: %v", err)
	}
	windows.CloseHandle(h)
}

// A folder that is deleted ends its watch with an error, and is gone then.
func TestOpenWatchDeleted(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "gone")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	_, ended := startOpenWatch(t, dir, func(vfs.Changes) {})
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := awaitEnd(t, ended); err == nil {
		t.Error("no error")
	}
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Lstat = %v", err)
	}
	if _, err := (FS{}).OpenWatch(dir, anywhere); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("OpenWatch of a missing folder = %v", err)
	}
}

// Changes that come without a pause are reported while they come.
func TestOpenWatchSteady(t *testing.T) {
	dir := t.TempDir()
	got := make(chan vfs.Changes, 1000)
	startOpenWatch(t, dir, func(c vfs.Changes) { got <- c })
	f, start := filepath.Join(dir, "log"), time.Now()
	for i := 0; len(got) < 4; i++ {
		if time.Since(start) > 20*time.Second {
			t.Fatalf("%d reports in %v", len(got), time.Since(start))
		}
		if err := os.WriteFile(f, fmt.Append(nil, i), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// They are collected, not reported one by one.
	if d := time.Since(start); d < 3*WatchDebounce {
		t.Errorf("%d reports in %v", len(got), d)
	}
}

// More changes than Windows keeps while the receiver is busy are an
// overflow; the watch goes on.
func TestOpenWatchOverflow(t *testing.T) {
	dir := t.TempDir()
	got, hold := make(chan vfs.Changes, 1000), make(chan struct{})
	startOpenWatch(t, dir, func(c vfs.Changes) { got <- c; <-hold })
	long := strings.Repeat("x", 200)
	write := func(name string) {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("first")
	awaitNames(t, got, "first")
	for i := range 2 * watchBuffer / (2 * len(long)) {
		write(fmt.Sprint(long, i))
	}
	close(hold)
	deadline := time.After(5 * time.Second)
	for lost := false; !lost; {
		select {
		case c := <-got:
			lost = c.Overflow
		case <-deadline:
			t.Fatal("no overflow")
		}
	}
	for len(got) > 0 {
		<-got
	}
	write("last")
	for seen := false; !seen; {
		select {
		case c := <-got:
			for _, n := range c.Names {
				seen = seen || n == "last"
			}
		case <-deadline:
			t.Fatal("nothing after the overflow")
		}
	}
}
