//go:build windows

package update

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// A stage of which a program holds a file is not installed after Discard:
// os.RemoveAll removes the rest, stage.json too. The next Discard removes what
// is left. The file held comes before stage.json in the folder.
func TestDiscardHeld(t *testing.T) {
	dir := writeStage(t, knownFiles())
	held := filepath.Join(dir, "Alpha", ExeName)
	if err := os.Mkdir(filepath.Dir(held), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(held, []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := windows.UTF16PtrFromString(held)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	err = Discard(dir)
	_, lerr := Load(dir)
	_, serr := os.Stat(held)
	windows.CloseHandle(h)
	if err == nil || serr != nil {
		t.Fatalf("the file was not held: %v, %v", err, serr)
	}
	if !errors.Is(lerr, os.ErrNotExist) {
		t.Errorf("the stage is still there: %v", lerr)
	}
	if err := Discard(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("left: %v", err)
	}
}
