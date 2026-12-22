//go:build windows

package platform

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// A program or working folder "foo." must not start as foo; the error names
// the path at fault. None of the programs exists, so that nothing starts
// without the check.
func TestStartInexact(t *testing.T) {
	dir := t.TempDir()
	prog := filepath.Join(dir, "gone.exe")
	for _, c := range []struct{ file, dir string }{
		{file: prog + ".", dir: dir},
		{file: prog + " ", dir: dir},
		{file: prog + "."},
		{file: filepath.Join(dir, "foo.", "gone.exe"), dir: dir},
		{file: filepath.Join(dir, "foo ", "gone.exe"), dir: dir},
		{file: prog, dir: filepath.Join(dir, "foo.")},
		{file: prog, dir: filepath.Join(dir, "foo ")},
		{file: prog, dir: filepath.Join(dir, "foo.", "sub")},
		{file: "duxnav-gone.exe", dir: filepath.Join(dir, "foo.")},
	} {
		bad := c.dir
		if winpath.Inexact(c.file) {
			bad = c.file
		}
		for name, start := range map[string]func() error{
			"Run":       func() error { return Run(c.file, []string{"a"}, c.dir, false, 0) },
			"RunParams": func() error { return RunParams(c.file, "a", c.dir, false, 0) },
			"Start":     func() error { return Start(c.file, []string{"a"}, c.dir) },
		} {
			err := start()
			var pe *fs.PathError
			if !errors.Is(err, winpath.ErrInexact) || !errors.As(err, &pe) || pe.Path != bad {
				t.Errorf("%s(%q) in %q = %v, want ErrInexact for %q", name, c.file, c.dir, err, bad)
			}
		}
	}
	// Ordinary paths are not refused: they fail because the program is gone.
	for name, err := range map[string]error{
		"RunParams": RunParams(prog, "", dir, false, 0),
		"Start":     Start(prog, nil, dir),
	} {
		if err == nil || errors.Is(err, winpath.ErrInexact) {
			t.Errorf("%s of a missing program = %v", name, err)
		}
	}
}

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
	// A shortcut to a.txt. must not point to a.txt.
	for _, target := range []string{dot, filepath.Join(dir, "x.", "in")} {
		lnk := filepath.Join(dir, "to dot.lnk")
		if err := CreateLink(context.Background(), lnk, target); !errors.Is(err, winpath.ErrInexact) {
			got, _ := LinkTarget(lnk)
			t.Errorf("CreateLink to %q = %v; it points to %q", target, err, got)
		}
		if _, err := os.Lstat(lnk); err == nil {
			t.Errorf("a shortcut to %q was created", target)
		}
		os.Remove(lnk)
	}
}
