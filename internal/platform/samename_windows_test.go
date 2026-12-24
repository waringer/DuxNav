package platform

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// TestExactOtherLetter: a junction whose target differs from it only in a letter
// that Go folds and Windows does not ("ſ" and "s") leads elsewhere.
func TestExactOtherLetter(t *testing.T) {
	top := t.TempDir()
	real, link := filepath.Join(top, "Windows"), filepath.Join(top, "Window\u017f")
	keep := put(t, filepath.Join(real, "sub", "f"))
	junction(t, link, real)
	if err := RemoveExact(filepath.Join(link, "sub", "f")); !errors.Is(err, ErrNotThere) || !there(keep) {
		t.Errorf("RemoveExact: %v, file still there: %v", err, there(keep))
	}
	open := func(p string) error {
		h, err := openExact(p, windows.READ_CONTROL)
		if err == nil {
			windows.CloseHandle(h)
		}
		return err
	}
	if err := open(filepath.Join(link, "sub")); !errors.Is(err, ErrNotThere) {
		t.Errorf("openExact: %v", err)
	}
	if err := open(filepath.Join(top, "WINDOWS", "SUB")); err != nil {
		t.Errorf("openExact in another case: %v", err)
	}
}

// TestHardLinkNamesOtherLetter: the other name of a file is listed though it
// differs only in such a letter.
func TestHardLinkNamesOtherLetter(t *testing.T) {
	top := t.TempDir()
	f, other := put(t, filepath.Join(top, "s")), filepath.Join(top, "\u017f")
	if err := os.Link(f, other); err != nil {
		t.Skip(err)
	}
	names, err := HardLinkNames(f, 10)
	if err != nil || len(names) != 1 || filepath.Base(names[0]) != "\u017f" {
		t.Errorf("%+q, %v", names, err)
	}
}
