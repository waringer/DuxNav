package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// linkedFile makes a folder with a long name in a temp folder, and in it
// Long file name.txt with the second name other.txt.
func linkedFile(t *testing.T) (dir, name string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "Folder with a long name")
	name = "Long file name.txt"
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(dir, name), filepath.Join(dir, "other.txt")); err != nil {
		t.Skipf("hard links not supported here: %v", err)
	}
	return dir, name
}

// wantOther checks that path has other as its only other name.
func wantOther(t *testing.T, path, other string) {
	t.Helper()
	got, err := HardLinkNames(path, 10)
	if err != nil || !slices.EqualFunc(got, []string{other}, strings.EqualFold) {
		t.Errorf("HardLinkNames(%q) = %q, %v; want %q", path, got, err, other)
	}
}

// Asked through a junction, a file is not one of its own other names.
func TestHardLinkNamesJunction(t *testing.T) {
	dir, name := linkedFile(t)
	j := filepath.Join(filepath.Dir(dir), "junction")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", j, dir).CombinedOutput(); err != nil {
		t.Skipf("mklink: %v %s", err, out)
	}
	wantOther(t, filepath.Join(j, name), filepath.Join(dir, "other.txt"))
}

// Nor is it when asked by a path with short names, as with a TEMP of
// C:\Users\RUNNER~1\...
func TestHardLinkNamesShort(t *testing.T) {
	dir, name := linkedFile(t)
	file := filepath.Join(dir, name)
	in, err := windows.UTF16PtrFromString(file)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, windows.MAX_PATH)
	n, err := windows.GetShortPathName(in, &buf[0], uint32(len(buf)))
	if err != nil || int(n) >= len(buf) {
		t.Fatalf("GetShortPathName: %d, %v", n, err)
	}
	short := windows.UTF16ToString(buf[:n])
	if strings.EqualFold(short, file) {
		t.Skip("no 8.3 names on this volume")
	}
	wantOther(t, short, filepath.Join(dir, "other.txt"))
}

// A hard link of a symbolic link is another name of the link, not of its
// target.
func TestHardLinkNamesSymlink(t *testing.T) {
	dir, name := linkedFile(t)
	a, b := filepath.Join(dir, "link a"), filepath.Join(dir, "link b")
	if err := os.Symlink(name, a); err != nil {
		t.Skipf("symbolic links not allowed here: %v", err)
	}
	if err := os.Link(a, b); err != nil {
		t.Skipf("no hard link of a symbolic link here: %v", err)
	}
	wantOther(t, a, b)
}

// TestHardLinkNamesLong: names longer than 1024 characters, as the first one
// and as a further one.
func TestHardLinkNamesLong(t *testing.T) {
	deep := t.TempDir()
	short := filepath.Join(deep, "short.txt")
	for range 6 {
		deep = filepath.Join(deep, strings.Repeat("d", 200))
	}
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	a, b := filepath.Join(deep, "a.txt"), filepath.Join(deep, "b.txt")
	if err := os.WriteFile(a, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{short, b} {
		if err := os.Link(a, p); err != nil {
			t.Skipf("hard links not supported here: %v", err)
		}
	}
	for path, want := range map[string][]string{a: {b, short}, short: {a, b}} {
		got, err := HardLinkNames(path, 10)
		slices.Sort(got)
		slices.Sort(want)
		if err != nil || !slices.EqualFunc(got, want, strings.EqualFold) {
			t.Errorf("%d names, %v; want %d", len(got), err, len(want))
		}
	}
}
