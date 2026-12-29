package local

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs"
)

// TestListedFolderNotHeld: a folder can be renamed and deleted while it is
// listed. Deleted, it is reported as missing, not as empty.
func TestListedFolderNotHeld(t *testing.T) {
	for _, name := range []string{"d", "dots.", strings.Repeat("long", 60)} {
		for _, del := range []bool{false, true} {
			root := `\\?\` + t.TempDir()
			dir := filepath.Join(root, name)
			for _, n := range []string{"a", "b", "c"} {
				if err := os.MkdirAll(filepath.Join(dir, n), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			n := 0
			err := FS{Batch: 1}.List(context.Background(), strings.TrimPrefix(dir, `\\?\`), func(es []vfs.Entry) {
				if n += len(es); n != 1 {
					return
				}
				var err error
				if del {
					err = os.RemoveAll(dir)
				} else {
					err = os.Rename(dir, filepath.Join(root, "new"))
				}
				if err != nil {
					t.Errorf("%.8s: while listed: %v", name, err)
				}
			})
			if del != errors.Is(err, fs.ErrNotExist) || !del && (err != nil || n != 3) {
				t.Errorf("%.8s, deleted %v: %d entries, %v", name, del, n, err)
			}
			os.RemoveAll(filepath.Join(root, "new")) // TempDir cannot remove all these names
			os.RemoveAll(dir)
		}
	}
}

// TestOpenDirDeleted: a folder deleted before the first entry was read.
func TestOpenDirDeleted(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "d")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	d, err := openDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if deleted(d) {
		t.Error("deleted too early")
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if !deleted(d) {
		t.Error("not seen as deleted")
	}
}

// TestOpenDirFile: a file cannot be listed, as with os.Open.
func TestOpenDirFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := collect(t, FS{}, p); err == nil {
		t.Errorf("listed a file: %v", err)
	}
	if _, _, err := collect(t, FS{}, p+"2"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
}
