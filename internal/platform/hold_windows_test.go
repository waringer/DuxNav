package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// TestHoldEntry: the folder of a held entry and those above stay where they
// are, the entry itself can go; it is told from another one afterwards.
func TestHoldEntry(t *testing.T) {
	top := t.TempDir()
	up := filepath.Join(top, "up")
	dir := filepath.Join(up, "dir")
	os.MkdirAll(filepath.Join(dir, "folder"), 0o755)
	for _, n := range []string{"f", "other"} {
		os.WriteFile(filepath.Join(dir, n), nil, 0o644)
	}
	for _, n := range []string{"f", "folder"} {
		h, err := HoldEntry(filepath.Join(dir, n))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{dir, up} {
			if err := os.Rename(p, p+"2"); err == nil {
				t.Errorf("%s was renamed", p)
				os.Rename(p+"2", p)
			}
		}
		gone := filepath.Join(top, n)
		if err := os.Rename(filepath.Join(dir, n), gone); err != nil {
			t.Fatal(err)
		}
		if !h.Became(gone) {
			t.Errorf("%s is not recognized", n)
		}
		if h.Became(filepath.Join(dir, "other")) {
			t.Errorf("another entry is taken for %s", n)
		}
		h.Close()
	}
	if err := os.Rename(dir, dir+"2"); err != nil {
		t.Errorf("still held: %v", err)
	}
	if err := os.Symlink(dir+"2", dir); err == nil {
		if _, err := HoldEntry(filepath.Join(dir, "other")); !errors.Is(err, ErrNotThere) {
			t.Errorf("behind a symbolic link: %v", err)
		}
	}
	if _, err := HoldEntry(filepath.Join(dir+"2", "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
	if err := os.Rename(dir+"2", dir+"3"); err != nil {
		t.Errorf("held after an error: %v", err)
	}
	if _, err := HoldEntry(`C:\`); err == nil {
		t.Error("a drive has no folder above")
	}
}
