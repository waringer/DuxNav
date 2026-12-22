//go:build windows

package shell

import (
	"errors"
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
