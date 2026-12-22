//go:build windows

package shell

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/waringer/DuxNav/internal/platform/com"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// The shell would recycle foo for "foo.": no item, so nothing is touched.
func TestShellItemInexact(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) }) // TempDir cannot remove these names
	for _, n := range []string{"foo", "foo."} {
		if err := os.Mkdir(`\\?\`+filepath.Join(dir, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	done, err := com.InitSTA()
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	item, err := shellItem(filepath.Join(dir, "foo"))
	if err != nil {
		t.Fatalf("foo: %v", err)
	}
	com.Release(item)
	if item, err := shellItem(filepath.Join(dir, "foo.")); !errors.Is(err, winpath.ErrInexact) {
		if err == nil {
			com.Release(item)
		}
		t.Errorf("foo.: %v, want ErrInexact", err)
	}
	if pidl, err := com.ParseName(filepath.Join(dir, "foo.")); !errors.Is(err, winpath.ErrInexact) {
		com.Free(pidl)
		t.Errorf("ParseName of foo.: %v, want ErrInexact", err)
	}
}

// A folder the shell cannot recycle because of a name in it stays whole, and
// the error is "not found" (the job looks for such names then). Nothing gets
// into the recycle bin unless that changes.
func TestRecycleInexactInside(t *testing.T) {
	if os.Getenv("DUXNAV_TEST_RECYCLE") == "" {
		t.Skip("set DUXNAV_TEST_RECYCLE=1 to try to recycle a temp folder")
	}
	l, _ := testLane(t)
	for _, n := range []string{"foo.", "foo "} {
		base := t.TempDir()
		t.Cleanup(func() { os.RemoveAll(`\\?\` + base) })
		dir := filepath.Join(base, "duxnav-inexact")
		in := `\\?\` + dir + `\sub\` + n
		if err := os.MkdirAll(in, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := l.Recycle(context.Background(), []string{dir}, 0, nil); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%q: %v, want not found", n, err)
		}
		if _, err := os.Lstat(in); err != nil {
			t.Errorf("%q: %v", n, err)
		}
	}
}
