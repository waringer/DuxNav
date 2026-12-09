package app

import (
	"io/fs"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
)

// ERROR_BAD_NETPATH (53), which Go reads as not found, shows a share as
// not reachable with the OS text as the reason; a folder not found
// (ERROR_PATH_NOT_FOUND, 3) stays Missing without a reason.
func TestRestoreUnreachableErrno(t *testing.T) {
	home, gone := `C:\home`, `\\srv\share\a`
	netErr := &fs.PathError{Op: "open", Path: gone, Err: syscall.Errno(53)}
	h, _ := newUnreachableHarness(t, home, gone, netErr)
	h.l.Restore(gone)
	h.settle(t)
	if !h.l.Missing || h.l.Unreachable != syscall.Errno(53).Error() {
		t.Fatalf("errno 53: missing %v, unreachable %q; want %q", h.l.Missing, h.l.Unreachable, syscall.Errno(53).Error())
	}

	// Local, so that describeError reads no link over the network.
	gone = filepath.Join(t.TempDir(), "a")
	h, _ = newUnreachableHarness(t, home, gone, &fs.PathError{Op: "open", Path: gone, Err: syscall.Errno(3)})
	h.l.Restore(gone)
	h.settle(t)
	if !h.l.Missing || h.l.Unreachable != "" {
		t.Errorf("errno 3: missing %v, unreachable %q", h.l.Missing, h.l.Unreachable)
	}
}

// Go up from a folder not found stops at a parent that fails with a
// network error (Go reads 53 as not found too) and opens This PC, without
// trying the parents above it.
func TestUpStopsAtNetworkError(t *testing.T) {
	root := t.TempDir() // local: describeError reads no link over the network
	mid := filepath.Join(root, "a")
	gone := filepath.Join(mid, "b")
	h, f := newUnreachableHarness(t, `C:\home`, mid, &fs.PathError{Op: "open", Path: mid, Err: syscall.Errno(53)})
	h.l.Restore(gone)
	h.settle(t)
	if !h.l.Missing || h.l.Unreachable != "" {
		t.Fatalf("restore: missing %v, unreachable %q", h.l.Missing, h.l.Unreachable)
	}
	h.l.Up()
	h.settle(t)
	if h.l.Path != ThisPC || h.l.Message != "" {
		t.Fatalf("up: path %q, message %q", h.l.Path, h.l.Message)
	}
	if slices.Contains(f.seen.listed(), root) {
		t.Errorf("up went past the network error: listed %v", f.seen.listed())
	}
}
