//go:build windows

package platform

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// Calls on "a.txt." must not answer for a.txt next to it.
func TestExactNames(t *testing.T) {
	dir := t.TempDir()
	long := `\\?\` + dir + `\`
	t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) }) // TempDir cannot remove these names
	for _, n := range []string{"a.txt", "a.txt."} {
		if err := os.WriteFile(long+n, []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(long+"a.txt.", long+"other"); err != nil {
		t.Fatal(err)
	}
	plain, dot := filepath.Join(dir, "a.txt"), filepath.Join(dir, "a.txt.")

	a, _, errA := FileID(plain)
	b, n, errB := FileID(dot)
	if errA != nil || errB != nil || a == b || n != 2 {
		t.Errorf("FileID: %v (%v), %v (%v) with %d names", a, errA, b, errB, n)
	}
	if s, err := Stamp(dot); err != nil || s.Size != 6 {
		t.Errorf("Stamp = %+v, %v", s, err)
	}
	if p, err := FinalPath(dot); err != nil || filepath.Base(p) != "a.txt." || strings.HasPrefix(p, `\\?\`) {
		t.Errorf("FinalPath = %q, %v", p, err)
	}
	if names, err := HardLinkNames(dot, 5); err != nil || len(names) != 1 || names[0] != filepath.Join(filepath.Dir(names[0]), "other") || strings.HasPrefix(names[0], `\\?\`) {
		t.Errorf("HardLinkNames = %q, %v", names, err)
	}
	if err := InheritACL(filepath.Join(dir, "other.")); err == nil {
		t.Error("InheritACL took other. for other")
	}

	// A shortcut "in" x. must not land in x.
	os.Mkdir(long+"x", 0o755)
	os.Mkdir(long+"x.", 0o755)
	if err := CreateLink(context.Background(), filepath.Join(dir, "x.", "l.lnk"), plain); !errors.Is(err, winpath.ErrInexact) {
		t.Errorf("CreateLink = %v", err)
	}
	if _, err := os.Lstat(long + `x\l.lnk`); err == nil {
		t.Error("the shortcut is in x")
	}
}
