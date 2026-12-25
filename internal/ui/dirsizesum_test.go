package ui

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// partFS may not list the folder locked.
type partFS struct {
	local.FS
	locked string
}

func (f partFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	if app.SamePath(dir, f.locked) {
		return &fs.PathError{Op: "open", Path: dir, Err: fs.ErrPermission}
	}
	return f.FS.List(ctx, dir, out)
}

// The selection total is a lower bound, as the size of the folder is, if parts
// of a selected folder could not be read.
func TestStatusIncompleteSize(t *testing.T) {
	root := t.TempDir()
	locked := filepath.Join(root, "part", "locked")
	if err := os.MkdirAll(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "part", "f"), make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	d.useSizes(partFS{locked: locked})
	l := d.u.lister()
	l.Click(l.IndexOf("part"), false, false)
	l.CalcSizes()
	d.waitFor("the size", func() bool { ds, ok := l.DirSize(l.IndexOf("part")); return ok && ds.Done && l.SelBytes > 0 })
	if s := d.u.status(l).Left; !strings.Contains(s, "≥ 2.0 KB / 2.0 KB") {
		t.Fatalf("status %q", s)
	}
}
