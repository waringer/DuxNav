//go:build windows

package local

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// TestCopyProgressMeansCreated: without overwrite, progress is reported only
// once CopyFile has created dst. The job queue relies on it to tell the rest
// of its own failed copy from the file of someone else.
func TestCopyProgressMeansCreated(t *testing.T) { bothFS(t, testCopyProgressMeansCreated) }

func testCopyProgressMeansCreated(t *testing.T, f fullFS) {
	dir := t.TempDir()
	p := func(n string) string { return filepath.Join(dir, n) }
	for n, size := range map[string]int{"empty": 0, "small": 5, "big": 3 << 20, "there": 4, "locked": 3 << 20} {
		if err := os.WriteFile(p(n), make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	name, _ := winpath.UTF16(p("locked"))
	h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	for _, c := range []struct {
		src, dst string
		ok       bool
	}{
		{"empty", "new empty", true},
		{"small", "new small", true},
		{"big", "new big", true},
		{"empty", "there", false},
		{"small", "there", false},
		{"big", "there", false},
		{"locked", "there", false},
		{"locked", "new locked", false},
		{"missing", "there", false},
		{"big", filepath.Join("no folder", "x"), false},
	} {
		calls := 0
		err := f.CopyFile(context.Background(), p(c.src), p(c.dst), false, func(int64, int64) {
			if calls++; calls == 1 {
				if _, err := os.Lstat(p(c.dst)); err != nil {
					t.Errorf("%s to %s: progress before the target is there: %v", c.src, c.dst, err)
				}
			}
		})
		if (err == nil) != c.ok || (calls > 0) != c.ok {
			t.Errorf("%s to %s: %v, %d calls of progress", c.src, c.dst, err, calls)
		}
	}
	if fi, err := os.Stat(p("there")); err != nil || fi.Size() != 4 {
		t.Errorf("the existing target changed: %v, %v", fi, err)
	}
}
