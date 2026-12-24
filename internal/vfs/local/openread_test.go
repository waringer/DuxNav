package local

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
)

// OpenRead opens files only and tells where they really lie.
func TestOpenRead(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(p, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	want, err := platform.FinalPath(p)
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{p}
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(p, link); err != nil {
		t.Logf("symbolic links not supported here: %v", err)
	} else {
		paths = append(paths, link)
	}
	for _, path := range paths {
		f, real, err := FS{}.OpenRead(path)
		if err != nil {
			t.Fatal(err)
		}
		b := make([]byte, 3)
		if n, err := f.ReadAt(b, 1); n != 3 || err != nil || string(b) != "ell" {
			t.Errorf("%s: %q, %v", path, b, err)
		}
		if fi, err := f.Stat(); err != nil || fi.Size() != 5 {
			t.Errorf("%s: Stat %v", path, err)
		}
		if real != want {
			t.Errorf("%s lies at %s, want %s", path, real, want)
		}
		f.Close()
	}
	if f, _, err := (FS{}).OpenRead(dir); err == nil {
		f.Close()
		t.Error("opened a folder")
	}
	if _, _, err := (FS{}).OpenRead(filepath.Join(dir, "missing")); !os.IsNotExist(err) {
		t.Errorf("missing: %v", err)
	}
}
