//go:build windows

package local

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// mkSymlink creates a link, or skips the test without the right to.
func mkSymlink(t *testing.T, target, link string, dir bool) {
	t.Helper()
	err := FS{}.Symlink(target, link, dir)
	if errors.Is(err, fs.ErrPermission) {
		t.Skip("no right to create symbolic links:", err)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// age gives the link or folder path old times and makes it hidden and
// read-only.
func age(t *testing.T, path string) {
	t.Helper()
	h, err := openReparse(path, windows.FILE_WRITE_ATTRIBUTES)
	if err != nil {
		t.Fatal(err)
	}
	old := windows.NsecToFiletime(time.Date(2019, 1, 2, 3, 4, 5, 0, time.UTC).UnixNano())
	err = windows.SetFileTime(h, &old, &old, &old)
	windows.CloseHandle(h)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := winpath.UTF16(path)
	if err := windows.SetFileAttributes(p, windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_READONLY); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { windows.SetFileAttributes(p, windows.FILE_ATTRIBUTE_NORMAL) })
}

// wantSameLink checks that dst is the same link as src, with its times and
// attributes.
func wantSameLink(t *testing.T, src, dst string) {
	t.Helper()
	a, err := readReparse(src)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := readReparse(dst); err != nil || !bytes.Equal(a, b) {
		t.Errorf("reparse data of the copy: %x, %v\nwant %x", b, err, a)
	}
	var fa [2]windows.Win32FileAttributeData
	for i, path := range []string{src, dst} {
		p, _ := winpath.UTF16(path)
		if err := windows.GetFileAttributesEx(p, windows.GetFileExInfoStandard, (*byte)(unsafe.Pointer(&fa[i]))); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { windows.SetFileAttributes(p, windows.FILE_ATTRIBUTE_NORMAL) })
	}
	if fa[0].FileAttributes != fa[1].FileAttributes {
		t.Errorf("attributes %#x, want %#x", fa[1].FileAttributes, fa[0].FileAttributes)
	}
	if fa[0].LastWriteTime != fa[1].LastWriteTime || fa[0].CreationTime != fa[1].CreationTime {
		t.Errorf("times %v, want %v", fa[1], fa[0])
	}
}

func names(t *testing.T, dir string) string {
	t.Helper()
	des, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, de := range des {
		out = append(out, de.Name())
	}
	return strings.Join(out, " ")
}

// denySymlinks lets this process create no symbolic links, as without
// developer mode; api: not by CreateSymbolicLink either.
func denySymlinks(t *testing.T, api bool) {
	set, create, cp := setReparse, createSymbolicLink, copyFileEx
	t.Cleanup(func() { setReparse, createSymbolicLink, copyFileEx = set, create, cp })
	setReparse = func(windows.Handle, []byte) error { return windows.ERROR_PRIVILEGE_NOT_HELD }
	// With the privilege (as administrator) the real one copies links.
	copyFileEx = func(_, _ *uint16, _, _ uintptr) error { return windows.ERROR_PRIVILEGE_NOT_HELD }
	if api {
		createSymbolicLink = func(_, _ *uint16, _ uint32) error { return windows.ERROR_PRIVILEGE_NOT_HELD }
	}
}

// TestCopySymlink: file and folder links are copied as they are: an
// absolute, relative, missing or prefixed target, below a long path.
func TestCopySymlink(t *testing.T) { bothFS(t, testCopySymlink) }

func testCopySymlink(t *testing.T, f fullFS) {
	dir := t.TempDir()
	long := filepath.Join(dir, strings.Repeat("a", 150), strings.Repeat("b", 150))
	if err := os.MkdirAll(long, 0o755); err != nil {
		t.Fatal(err)
	}
	for i, target := range []string{filepath.Join(dir, "x"), `..\x`, `no\where`, `\\?\` + filepath.Join(dir, "x"), `\x`, `\\srv\share\x`} {
		for _, d := range []bool{false, true} {
			for _, to := range []string{dir, long} {
				n := string(rune('a'+i)) + map[bool]string{false: "f", true: "d"}[d] + map[bool]string{false: "l", true: "s"}[to == dir]
				src, dst := filepath.Join(long, n), filepath.Join(to, n+" copy")
				mkSymlink(t, target, src, d)
				age(t, src)
				var err error
				if d {
					err = f.CopyDirLink(src, dst)
				} else {
					err = f.CopyFile(context.Background(), src, dst, false, nil)
				}
				if err != nil {
					t.Errorf("%q, folder %v: %v", target, d, err)
					continue
				}
				wantSameLink(t, src, dst)
			}
		}
	}
}

// TestCopySymlinkExisting: an existing file or link stays without
// overwrite and is replaced with it, protected ones too. A link to nowhere
// is not followed.
func TestCopySymlinkExisting(t *testing.T) { bothFS(t, testCopySymlinkExisting) }

func testCopySymlinkExisting(t *testing.T, f fullFS) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	mkSymlink(t, "target", src, false)
	for _, kind := range []string{"file", "protected", "link"} {
		if kind == "link" {
			mkSymlink(t, "nowhere", dst, false)
		} else {
			os.WriteFile(dst, []byte("old"), 0o644)
		}
		if kind == "protected" {
			age(t, dst)
		}
		if err := f.CopyFile(context.Background(), src, dst, false, nil); !errors.Is(err, os.ErrExist) {
			t.Errorf("%s: %v, want ErrExist", kind, err)
		}
		if got := names(t, dir); got != "dst src" {
			t.Errorf("%s: left %s", kind, got)
		}
		if to, _ := os.Readlink(dst); to == "target" {
			t.Errorf("%s: replaced without overwrite", kind)
		}
		if err := f.CopyFile(context.Background(), src, dst, true, nil); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
		wantSameLink(t, src, dst)
		if got := names(t, dir); got != "dst src" {
			t.Errorf("%s: left %s", kind, got)
		}
		if err := f.Remove(dst); err != nil {
			t.Fatal(err)
		}
	}
}

// TestCopySymlinkDenied: without any right to create links the copy fails
// as a permission error (so "Retry as admin" is offered), leaves nothing
// behind and an existing target as it was.
func TestCopySymlinkDenied(t *testing.T) { bothFS(t, testCopySymlinkDenied) }

func testCopySymlinkDenied(t *testing.T, f fullFS) {
	dir := t.TempDir()
	p := func(n string) string { return filepath.Join(dir, n) }
	mkSymlink(t, "target", p("f"), false)
	mkSymlink(t, "target", p("d"), true)
	if err := f.CopyFile(context.Background(), p("f"), p("probe"), false, nil); err != nil {
		t.Fatal(err)
	}
	os.Remove(p("probe"))
	os.WriteFile(p("old"), []byte("old"), 0o644)
	age(t, p("old"))
	denySymlinks(t, true)
	for what, err := range map[string]error{
		"file":      f.CopyFile(context.Background(), p("f"), p("new"), false, nil),
		"overwrite": f.CopyFile(context.Background(), p("f"), p("old"), true, nil),
		"folder":    f.CopyDirLink(p("d"), p("new")),
	} {
		if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), errSymlinkPrivilege.Error()) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if got := names(t, dir); got != "d f old" {
		t.Errorf("left %s", got)
	}
	if b, err := os.ReadFile(p("old")); err != nil || string(b) != "old" {
		t.Errorf("target: %q, %v", b, err)
	}
	q, _ := winpath.UTF16(p("old"))
	if a, _ := windows.GetFileAttributes(q); a&windows.FILE_ATTRIBUTE_READONLY == 0 || a&windows.FILE_ATTRIBUTE_HIDDEN == 0 {
		t.Errorf("attributes of the target: %#x", a)
	}
}

// TestCopySymlinkPrivileged: with the symlink privilege CopyFileEx copies
// the link itself, but not its attributes, creation and access time; they
// follow.
func TestCopySymlinkPrivileged(t *testing.T) {
	cp := copyFileEx
	t.Cleanup(func() { copyFileEx = cp })
	copyFileEx = func(src, dst *uint16, _, _ uintptr) error {
		target, err := os.Readlink(windows.UTF16PtrToString(src))
		if err != nil {
			return err
		}
		to := windows.UTF16PtrToString(dst)
		os.Remove(to)
		return FS{}.Symlink(target, to, false)
	}
	var f FS
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	mkSymlink(t, "target", src, false)
	age(t, src)
	os.WriteFile(filepath.Join(dir, "old"), []byte("old"), 0o644)
	for dst, overwrite := range map[string]bool{"new": false, "old": true} {
		dst = filepath.Join(dir, dst)
		if err := f.CopyFile(context.Background(), src, dst, overwrite, nil); err != nil {
			t.Fatal(err)
		}
		wantSameLink(t, src, dst)
	}
}

// TestCopyDirSymlinkByAPI: where the reparse data may not be written but
// CreateSymbolicLink works (elevated without developer mode), that is used.
func TestCopyDirSymlinkByAPI(t *testing.T) {
	var f FS
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	mkSymlink(t, `..\target`, src, true)
	age(t, src)
	denySymlinks(t, false)
	if err := f.CopyDirLink(src, dst); err != nil {
		t.Fatal(err)
	}
	wantSameLink(t, src, dst)
}

// TestCopyJunctionMeta: a copied junction keeps its times and attributes.
func TestCopyJunctionMeta(t *testing.T) { bothFS(t, testCopyJunctionMeta) }

func testCopyJunctionMeta(t *testing.T, f fullFS) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	if err := f.Junction(dir, src); err != nil {
		t.Fatal(err)
	}
	age(t, src)
	if err := f.CopyDirLink(src, dst); err != nil {
		t.Fatal(err)
	}
	wantSameLink(t, src, dst)
}
