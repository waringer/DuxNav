package app

import (
	"context"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// stepFS lists slow in steps: the first entry after first, the end after
// rest; other folders at once.
type stepFS struct {
	local.FS
	slow        string
	first, rest chan struct{}
}

func (f stepFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	if filepath.Base(dir) == "denied" {
		return &fs.PathError{Op: "open", Path: dir, Err: fs.ErrPermission}
	}
	if dir != f.slow {
		return f.FS.List(ctx, dir, out)
	}
	for i, gate := range []chan struct{}{f.first, f.rest} {
		select {
		case <-gate:
		case <-ctx.Done():
			return ctx.Err()
		}
		if i == 0 {
			out([]vfs.Entry{{Name: "a.txt"}})
		}
	}
	return nil
}

// Opening names the target until its first entry comes, not after that
// while the load goes on; a reload of the shown folder never.
func TestListerOpening(t *testing.T) {
	root := makeTree(t, 1)
	slow := filepath.Join(root, "slow")
	f := stepFS{slow: slow, first: make(chan struct{}), rest: make(chan struct{})}
	h := newHarness(t)
	h.l.fs = f
	h.l.Navigate(root)
	h.settle(t)
	if p, ok := h.l.Opening(); ok {
		t.Fatalf("loaded: opening %q", p)
	}

	h.l.Navigate(slow)
	h.l.Update()
	if p, ok := h.l.Opening(); !ok || p != slow {
		t.Fatalf("before the first entry: opening %q, %v", p, ok)
	}
	close(f.first)
	h.waitFor(t, "the first entry", func() bool { return h.l.Path == slow })
	if p, ok := h.l.Opening(); ok || !h.l.Loading {
		t.Fatalf("after the first entry: opening %q, loading %v", p, h.l.Loading)
	}
	close(f.rest)
	h.settle(t)

	// The gates stay open: hold the next listing with new ones.
	f.first, f.rest = make(chan struct{}), make(chan struct{})
	h.l.fs = f
	h.l.Refresh()
	h.l.Update()
	if p, ok := h.l.Opening(); ok || !h.l.Loading {
		t.Fatalf("refresh: opening %q, loading %v", p, h.l.Loading)
	}
	close(f.first)
	close(f.rest)
	h.settle(t)

	// A failed navigation keeps the folder: nothing is being opened.
	h.l.Navigate(filepath.Join(root, "denied"))
	h.settle(t)
	if p, ok := h.l.Opening(); ok || h.l.Path != slow || h.l.Message == "" {
		t.Fatalf("failed: opening %q, path %q, message %q", p, h.l.Path, h.l.Message)
	}
}
