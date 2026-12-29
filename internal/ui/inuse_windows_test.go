package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/testtemp"
)

// inUseHint reports whether a rename hint says that something has the entry
// or one below it open, by the messages of the system in its language.
func inUseHint(hint string) bool {
	return strings.Contains(hint, windows.ERROR_SHARING_VIOLATION.Error()) ||
		strings.Contains(hint, windows.ERROR_ACCESS_DENIED.Error())
}

// A folder that is open, or has an open one below it, cannot be renamed:
// recognized by code (retryInUse) and by the message (enterWhileInUse).
func TestInUse(t *testing.T) {
	for _, open := range []string{"a", `a\inner`} {
		root := t.TempDir()
		a := filepath.Join(root, "a")
		if err := os.MkdirAll(filepath.Join(a, "inner"), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(filepath.Join(root, open))
		if err != nil {
			t.Fatal(err)
		}
		err = os.Rename(a, a+"2")
		f.Close()
		if !testtemp.Held(err) || !inUseHint(err.Error()) {
			t.Errorf("%s open: not in use: %v", open, err)
		}
	}
	if testtemp.Held(os.ErrNotExist) || inUseHint(os.ErrNotExist.Error()) {
		t.Error("ErrNotExist in use")
	}
}
