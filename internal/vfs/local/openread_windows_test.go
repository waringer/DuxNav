package local

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// OpenRead opens exactly the entry named and does not keep others from
// deleting it.
func TestOpenReadExact(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{"a": "plain", "a.": "dotted"} {
		if err := os.WriteFile(winpath.Long(filepath.Join(dir, name)), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := filepath.Join(dir, "a") + "."
	f, real, err := FS{}.OpenRead(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b := make([]byte, 6)
	if _, err := f.ReadAt(b, 0); err != nil || string(b) != "dotted" || filepath.Base(real) != "a." {
		t.Errorf("read %q of %s, %v", b, real, err)
	}
	if err := winpath.Remove(p); err != nil {
		t.Errorf("deleting it while open: %v", err)
	}
}
