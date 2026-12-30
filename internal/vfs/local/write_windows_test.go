//go:build windows

package local

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/i18n"
)

func TestCopyDirLinkJunction(t *testing.T) { bothFS(t, testCopyDirLinkJunction) }

func testCopyDirLinkJunction(t *testing.T, f fullFS) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	os.Mkdir(target, 0o755)
	os.WriteFile(filepath.Join(target, "x.txt"), []byte("x"), 0o644)
	j := filepath.Join(dir, "junction")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", j, target).CombinedOutput(); err != nil {
		t.Skipf("mklink: %v %s", err, out)
	}
	dst := filepath.Join(dir, "copy")
	if err := f.CopyDirLink(j, dst); err != nil {
		t.Fatal(err)
	}
	got, err := os.Readlink(dst)
	if err != nil || !filepath.IsAbs(got) {
		t.Fatalf("readlink: %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dst, "x.txt")); err != nil {
		t.Fatal("junction copy does not lead to the target:", err)
	}
	// Removing the link must not touch the target.
	if err := f.Remove(dst); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(target, "x.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestCopyMetaHidden(t *testing.T) { bothFS(t, testCopyMetaHidden) }

func testCopyMetaHidden(t *testing.T, f fullFS) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "dst")
	os.Mkdir(src, 0o755)
	os.Mkdir(dst, 0o755)
	p, _ := windows.UTF16PtrFromString(src)
	windows.SetFileAttributes(p, windows.FILE_ATTRIBUTE_HIDDEN)
	mt := time.Date(2019, 1, 2, 3, 4, 5, 0, time.UTC)
	os.Chtimes(src, mt, mt)
	if err := f.CopyMeta(src, dst); err != nil {
		t.Fatal(err)
	}
	q, _ := windows.UTF16PtrFromString(dst)
	a, _ := windows.GetFileAttributes(q)
	if a&windows.FILE_ATTRIBUTE_HIDDEN == 0 {
		t.Fatal("hidden not copied")
	}
	if fi, _ := os.Stat(dst); !fi.ModTime().Equal(mt) {
		t.Fatalf("mtime %v", fi.ModTime())
	}
}

// TestJunction: a junction shows the contents of its target and reads back
// as link to it; an existing name fails.
func TestJunction(t *testing.T) { bothFS(t, testJunction) }

func testJunction(t *testing.T, f fullFS) {
	dir := t.TempDir()
	target, j := filepath.Join(dir, "target"), filepath.Join(dir, "j")
	os.Mkdir(target, 0o755)
	os.WriteFile(filepath.Join(target, "x.txt"), []byte("x"), 0o644)
	if err := f.Junction(target, j); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(j, "x.txt")); err != nil || string(b) != "x" {
		t.Fatalf("contents through the junction: %q %v", b, err)
	}
	if got, err := os.Readlink(j); err != nil || got != target {
		t.Fatalf("Readlink = %q %v, want %q", got, err, target)
	}
	fi, err := os.Lstat(j)
	if err != nil || fi.Mode()&os.ModeIrregular == 0 && fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("no reparse point: %v %v", fi.Mode(), err)
	}
	if err := f.Junction(target, j); !errors.Is(err, os.ErrExist) {
		t.Fatalf("existing name: %v", err)
	}
	if err := f.Junction("rel", filepath.Join(dir, "k")); err == nil {
		t.Fatal("relative junction target accepted")
	}
}

// TestSymlink: file and folder links, absolute and relative; skipped
// without the right to create them (no developer mode, not elevated).
func TestSymlink(t *testing.T) { bothFS(t, testSymlink) }

func testSymlink(t *testing.T, f fullFS) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644)
	os.Mkdir(filepath.Join(dir, "d"), 0o755)
	err := f.Symlink(filepath.Join(dir, "a.txt"), filepath.Join(dir, "abs.txt"), false)
	if errors.Is(err, fs.ErrPermission) {
		t.Skip("no right to create symbolic links:", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "abs.txt")); err != nil || string(b) != "a" {
		t.Fatalf("absolute link: %q %v", b, err)
	}
	if err := f.Symlink("a.txt", filepath.Join(dir, "rel.txt"), false); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.Readlink(filepath.Join(dir, "rel.txt")); got != "a.txt" {
		t.Fatalf("relative target %q", got)
	}
	if err := f.Symlink("d", filepath.Join(dir, "dl"), true); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(dir, "dl")); err != nil || !fi.IsDir() {
		t.Fatalf("folder link: %v", err)
	}
	if err := f.Symlink("a.txt", filepath.Join(dir, "rel.txt"), false); !errors.Is(err, os.ErrExist) {
		t.Fatalf("existing name: %v", err)
	}
}

// TestSymlinkPrivilegeError: the missing privilege is a permission error
// (so "Retry as admin" is offered).
func TestSymlinkPrivilegeError(t *testing.T) {
	err := &os.LinkError{Op: "symlink", Err: symlinkErr(windows.ERROR_PRIVILEGE_NOT_HELD)}
	if !errors.Is(err, fs.ErrPermission) || !errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD) {
		t.Fatalf("%v is no permission error", err)
	}
	c, _, lerr := i18n.Load("de", nil)
	if lerr != nil {
		t.Fatal(lerr)
	}
	if got, want := i18n.ErrText(errSymlinkPrivilege), "symbolic links need developer mode or administrator rights"; got != want || errSymlinkPrivilege.Error() != want {
		t.Errorf("text %q", got)
	}
	i18n.Use(c)
	defer i18n.Use(nil)
	if got := i18n.ErrText(errSymlinkPrivilege); got != "symbolische Links brauchen den Entwicklermodus oder Administratorrechte" {
		t.Errorf("German: %q", got)
	}
}
