//go:build windows

package icons

import (
	"os"
	"path/filepath"
	"testing"
)

// The OS loader resolves icons inside files by their index.
func TestOSFileIconKey(t *testing.T) {
	l := OS()
	done, err := l.Thread()
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	imageres := filepath.Join(os.Getenv("SystemRoot"), "System32", "imageres.dll")
	if k := FileIconKey(imageres, 0); k.Res != 1 || k.Path != imageres || k.Dir {
		t.Fatalf("key %+v", k)
	}
	a, err := l.Index(FileIconKey(imageres, 2))
	if err != nil {
		t.Fatal(err)
	}
	b, err := l.Index(FileIconKey(imageres, 3))
	if err != nil || a == b {
		t.Fatalf("ids %d %d: %v", a, b, err)
	}
	item, err := l.Index(ItemKey(imageres, false)) // the file's own icon, not a Res lookup
	if err != nil || item == b {
		t.Fatalf("item id %d: %v", item, err)
	}
	if _, err := l.Index(FileIconKey(filepath.Join(t.TempDir(), "gone.dll"), 0)); err == nil {
		t.Error("missing file: no error")
	}
}
