//go:build windows

package local

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestCopyDirLinkJunction(t *testing.T) {
	var f FS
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

func TestCopyMetaHidden(t *testing.T) {
	var f FS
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
