package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// inUse reports whether err is a sharing violation: something has the file
// open for a moment. Compared by code, not by its (localized) text.
func inUse(err error) bool { return errors.Is(err, windows.ERROR_SHARING_VIOLATION) }

// inUseText is the system's message for a sharing violation, in the
// system's language, as a rename hint shows it.
func inUseText() string { return windows.ERROR_SHARING_VIOLATION.Error() }

// A file another handle holds without sharing: removing it is recognized
// as in use, by code and by the message.
func TestInUse(t *testing.T) {
	p := filepath.Join(t.TempDir(), "held.txt")
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	u, _ := windows.UTF16PtrFromString(p)
	h, err := windows.CreateFile(u, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	err = os.Remove(p)
	if !inUse(err) || !strings.Contains(err.Error(), inUseText()) {
		t.Fatalf("not in use: %v", err)
	}
	if inUse(os.ErrNotExist) {
		t.Fatal("ErrNotExist in use")
	}
}
