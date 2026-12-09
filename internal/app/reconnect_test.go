package app

import (
	"context"
	"io/fs"
	"slices"
	"sync"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// reconnectFS fails to list the folders in fail with their error and
// records the folders it was asked to list.
type reconnectFS struct {
	denyFS
	fail map[string]error
	seen *listLog
}

type listLog struct {
	mu   sync.Mutex
	dirs []string
}

func (f reconnectFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	if f.seen != nil {
		f.seen.mu.Lock()
		f.seen.dirs = append(f.seen.dirs, dir)
		f.seen.mu.Unlock()
	}
	if err := f.fail[dir]; err != nil {
		return err
	}
	return f.denyFS.List(ctx, dir, out)
}

func (l *listLog) listed() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.dirs)
}

// newUnreachableHarness returns a lister on home whose file system fails
// gone with err.
func newUnreachableHarness(t *testing.T, home, gone string, err error) (*harness, reconnectFS) {
	t.Helper()
	f := reconnectFS{denyFS{dirs: map[string][]vfs.Entry{home: {{Name: "x.txt"}}, gone: {{Name: "y.txt"}}}},
		map[string]error{gone: err}, &listLog{}}
	h := &harness{dirty: make(chan struct{}, 1)}
	h.l = NewLister(f, func() {
		select {
		case h.dirty <- struct{}{}:
		default:
		}
	})
	h.l.diskFree = func(string) (uint64, uint64, error) { return 0, 0, nil }
	h.l.drivesFor = func() []platform.Drive { return nil }
	h.l.Navigate(home)
	h.settle(t)
	return h, f
}

// A drive that could not be reconnected is shown as not reachable with the
// reason, not as a missing folder, even when the reason is "the network
// path was not found"; Retry lists it once it is back, Up opens This PC at
// once without trying the parents.
func TestRestoreUnreachable(t *testing.T) {
	home, gone := `C:\home`, `M:\a`
	rerr := &platform.ReconnectError{Drive: "M:", Remote: `\\srv\share`, Err: fs.ErrNotExist}
	h, f := newUnreachableHarness(t, home, gone, rerr)

	h.l.Restore(gone)
	h.settle(t)
	if !h.l.Missing || h.l.Unreachable != rerr.Error() || h.l.Path != gone || h.l.Message != "" {
		t.Fatalf("restore: missing %v, unreachable %q, path %q, message %q", h.l.Missing, h.l.Unreachable, h.l.Path, h.l.Message)
	}
	h.l.Refresh()
	h.settle(t)
	if !h.l.Missing || h.l.Unreachable == "" || h.l.Message != "" {
		t.Fatalf("retry: missing %v, unreachable %q, message %q", h.l.Missing, h.l.Unreachable, h.l.Message)
	}
	delete(f.fail, gone)
	h.l.Refresh()
	h.settle(t)
	if h.l.Missing || h.l.Unreachable != "" || h.l.Len() != 1 {
		t.Fatalf("retry when back: missing %v, unreachable %q, %d entries", h.l.Missing, h.l.Unreachable, h.l.Len())
	}

	f.fail[gone] = rerr
	h.l.Refresh()
	h.settle(t)
	back := h.l.CanBack()
	h.l.Up()
	h.settle(t)
	if h.l.Path != ThisPC || h.l.CanBack() != back || h.l.Message != "" {
		t.Fatalf("up: path %q, history changed %v, message %q", h.l.Path, h.l.CanBack() != back, h.l.Message)
	}
	if slices.Contains(f.seen.listed(), `M:\`) {
		t.Errorf("up tried the parent: listed %v", f.seen.listed())
	}
}

// Navigating to a location that is not reachable shows it as not reachable
// too, no dialog; Back returns to where the lister was.
func TestNavigateUnreachable(t *testing.T) {
	home, gone := `C:\home`, `M:\a`
	rerr := &platform.ReconnectError{Drive: "M:", Remote: `\\srv\share`, Err: fs.ErrNotExist}
	h, _ := newUnreachableHarness(t, home, gone, rerr)
	h.l.Navigate(gone)
	h.settle(t)
	if !h.l.Missing || h.l.Unreachable != rerr.Error() || h.l.Path != gone || h.l.Message != "" {
		t.Fatalf("navigate: missing %v, unreachable %q, path %q, message %q", h.l.Missing, h.l.Unreachable, h.l.Path, h.l.Message)
	}
	h.l.Back()
	h.settle(t)
	if h.l.Missing || h.l.Path != home || h.l.Message != "" {
		t.Errorf("back: missing %v, path %q, message %q", h.l.Missing, h.l.Path, h.l.Message)
	}
}

func TestUnreachableTitle(t *testing.T) {
	for p, want := range map[string]string{
		`U:\x`: "Drive not connected", `\\srv\share\x`: "Server not reachable", `\\srv`: "Server not reachable",
	} {
		if got := UnreachableTitle(p); got != want {
			t.Errorf("UnreachableTitle(%q) = %q, want %q", p, got, want)
		}
	}
}
