package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// TestHelperFSChecksPlaces: the elevated helper serves the file system that is
// not led elsewhere by a junction.
func TestHelperFSChecksPlaces(t *testing.T) {
	dir := t.TempDir()
	out, j := filepath.Join(dir, "out"), filepath.Join(dir, "j")
	os.Mkdir(out, 0o755)
	if err := (local.FS{}).Junction(out, j); err != nil {
		t.Fatal(err)
	}
	if err := newHelperFS().Mkdir(filepath.Join(j, "new")); !errors.Is(err, platform.ErrNotThere) {
		t.Errorf("Mkdir = %v, want ErrNotThere", err)
	}
	src := filepath.Join(dir, "f")
	os.WriteFile(src, nil, 0o644)
	if err := newHelperFS().CopyFile(context.Background(), src, filepath.Join(j, "f"), false, nil); !errors.Is(err, platform.ErrNotThere) {
		t.Errorf("CopyFile = %v, want ErrNotThere", err)
	}
	if os.Getenv("DUXNAV_TEST_RECYCLE") == "" {
		return // a broken helper would put the file into the recycle bin
	}
	os.WriteFile(filepath.Join(out, "duxnav-f"), nil, 0o644)
	if err := newHelperFS().(elevate.Recycler).Recycle(context.Background(), []string{filepath.Join(j, "duxnav-f")}, 0, nil); !errors.Is(err, platform.ErrNotThere) {
		t.Errorf("Recycle = %v, want ErrNotThere", err)
	}
}
