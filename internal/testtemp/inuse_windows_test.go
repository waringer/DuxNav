package testtemp

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// TestHeldFolder: a folder that is open, itself or one below it, can be
// renamed and removed once it is closed.
func TestHeldFolder(t *testing.T) {
	for _, open := range []string{"a", `a\s\deep`} {
		for name, do := range map[string]func(p string) error{
			"rename": func(p string) error { return Rename(p, p+"2") },
			"remove": RemoveAll,
		} {
			t.Run(name+" "+open, func(t *testing.T) {
				root := t.TempDir()
				a := filepath.Join(root, "a")
				if err := os.MkdirAll(filepath.Join(a, "s", "deep"), 0o755); err != nil {
					t.Fatal(err)
				}
				f, err := os.Open(filepath.Join(root, open))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(a, a+"-x"); !Held(err) {
					t.Errorf("os.Rename while open: %v", err)
				}
				time.AfterFunc(100*time.Millisecond, func() { f.Close() })
				if err := do(a); err != nil {
					t.Error(err)
				}
				if _, err := os.Lstat(a); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("still there: %v", err)
				}
			})
		}
	}
}

// TestRetryOtherErrors: an error that waiting does not change is returned at
// once, as is the last one when the time is up.
func TestRetryOtherErrors(t *testing.T) {
	n := 0
	err := Retry(func() error { n++; return windows.ERROR_PATH_NOT_FOUND })
	if n != 1 || err != windows.ERROR_PATH_NOT_FOUND {
		t.Errorf("%d calls, %v", n, err)
	}
	n = 0
	err = Retry(func() error {
		if n++; n < 3 {
			return &os.PathError{Op: "remove", Path: "x", Err: windows.ERROR_DIR_NOT_EMPTY}
		}
		return windows.ERROR_FILE_NOT_FOUND
	})
	if n != 3 || err != windows.ERROR_FILE_NOT_FOUND {
		t.Errorf("%d calls, %v", n, err)
	}
}
