package local

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
)

// TestExactCopiesLinksWithoutAdmin: only links that are copied are written
// without administrator rights; if that is not possible, nothing is left.
func TestExactCopiesLinksWithoutAdmin(t *testing.T) {
	t.Cleanup(func() { withoutAdmin = platform.WithoutAdmin })
	dir := t.TempDir()
	in := func(n string) string { return filepath.Join(dir, n) }
	calls := 0
	withoutAdmin = func(f func()) error { calls++; return platform.WithoutAdmin(f) }
	x := Exact{}
	made := func(name string, err error, want int) {
		t.Helper()
		if err != nil || calls != want {
			t.Errorf("%s: %v, %d calls, want %d", name, err, calls, want)
		}
		calls = 0
	}
	made("junction", x.Junction(dir, in("j")), 0)
	made("copy of it", x.CopyDirLink(in("j"), in("j2")), 1)
	if to, err := os.Readlink(in("j2")); err != nil || to != dir {
		t.Errorf("the copy leads to %q, %v", to, err)
	}
	links := x.Symlink("j", in("s"), false) == nil
	if links {
		calls = 0
		made("copy of a file link", x.CopyFile(context.Background(), in("s"), in("s2"), false, nil), 1)
		made("copy over a link", x.CopyFile(context.Background(), in("s"), in("s2"), true, nil), 1)
	}
	bad := errors.New("no token")
	withoutAdmin = func(func()) error { return bad }
	if err := x.CopyDirLink(in("j"), in("j3")); !errors.Is(err, bad) {
		t.Errorf("CopyDirLink = %v, want %v", err, bad)
	}
	if links {
		if err := x.CopyFile(context.Background(), in("s"), in("j3"), false, nil); !errors.Is(err, bad) {
			t.Errorf("CopyFile = %v, want %v", err, bad)
		}
	}
	if _, err := os.Lstat(in("j3")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("something is left: %v", err)
	}
}
