package local

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
)

// OpenZone reads the mark of a downloaded file, through a link that of its
// target, and tells where the file lies.
func TestOpenZone(t *testing.T) {
	dir := t.TempDir()
	p, plain := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	for name, data := range map[string]string{p: "text", p + ":Zone.Identifier": "mark", p + ":other": "no", plain: "text"} {
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Skip("no streams here:", err)
		}
	}
	want, err := platform.FinalPath(p)
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{p}
	if link := filepath.Join(dir, "link.txt"); os.Symlink(p, link) == nil {
		paths = append(paths, link)
	} else {
		t.Log("symbolic links not supported here")
	}
	id := ""
	for _, path := range paths {
		f, real, got, err := FS{}.OpenZone(path)
		if err != nil {
			t.Fatal(err)
		}
		if id == "" {
			id = got
		}
		b := make([]byte, 4)
		if _, err := f.ReadAt(b, 0); err != nil || string(b) != "mark" || real != want || got == "" || got != id {
			t.Errorf("%s: %q of %s (%q), %v; want %s (%q)", path, b, real, got, err, want, id)
		}
		f.Close()
	}
	// Without a mark the file is known all the same.
	f, real, other, err := FS{}.OpenZone(plain)
	if f != nil || !errors.Is(err, fs.ErrNotExist) || filepath.Base(real) != "b.txt" || other == "" || other == id {
		t.Errorf("no mark: %v, %s (%q), %v", f, real, other, err)
	}
	if _, real, got, err := (FS{}).OpenZone(filepath.Join(dir, "missing")); !errors.Is(err, fs.ErrNotExist) || real != "" || got != "" {
		t.Errorf("missing: %s (%q), %v", real, got, err)
	}
	if f, _, _, err := (FS{}).OpenZone(dir); err == nil {
		f.Close()
		t.Error("opened that of a folder")
	}
	// The ID stays with the file.
	moved := filepath.Join(dir, "c.txt")
	if err := os.Rename(p, moved); err != nil {
		t.Fatal(err)
	}
	f, _, got, err := FS{}.OpenZone(moved)
	if err != nil || got != id {
		t.Fatalf("moved: %q, %v; want %q", got, err, id)
	}
	f.Close()
	// Nor does a program that keeps others from the file matter.
	name, _ := windows.UTF16PtrFromString(moved)
	h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	f, _, got, err = FS{}.OpenZone(moved)
	if err != nil || got != id {
		t.Fatalf("locked: %q, %v; want %q", got, err, id)
	}
	f.Close()
}
