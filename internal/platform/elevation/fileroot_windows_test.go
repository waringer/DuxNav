//go:build windows

package elevation

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// TestHelperTellsFile: "Open as admin" on a path that may be a file relies on
// this: the lease for it tells that it is one, and the same helper then lists
// its folder under a lease of its own.
func TestHelperTellsFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := helperClient(t, "ok")
	l, err := c.LeaseRead([]string{file})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.List(context.Background(), file, func([]vfs.Entry) {}); err == nil || platform.IsNetworkError(err) {
		t.Errorf("List of the file: %v", err)
	}
	if e, err := l.Stat(dir, "f.txt"); err != nil || e.IsDir() || e.Name != "f.txt" {
		t.Errorf("Stat = %+v, %v", e, err)
	}
	if err := l.List(context.Background(), dir, func([]vfs.Entry) {}); err == nil {
		t.Error("the lease for the file lists its folder")
	}
	of, err := c.LeaseRead([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	if err := of.List(context.Background(), dir, func(es []vfs.Entry) { n += len(es) }); err != nil || n != 1 {
		t.Errorf("List of the folder: %d entries, %v", n, err)
	}
}
