//go:build windows

package local

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// twins makes a folder with the pairs foo and "foo.", a.txt and "a.txt.",
// b and "b ": Win32 takes the second of each for the first unless the path
// has the long form.
func twins(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	long := `\\?\` + dir + `\`
	for _, n := range []string{"foo", "foo.", "b", "b "} {
		if err := os.Mkdir(long+n, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(long+n+`\in[`+n+`]`, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for n, s := range map[string]string{"a.txt": "plain", "a.txt.": "with the dot"} {
		if err := os.WriteFile(long+n, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { os.RemoveAll(`\\?\` + dir) }) // TempDir cannot remove these names
	return dir
}

func TestExactNamesRead(t *testing.T) {
	dir := twins(t)
	var f FS
	for _, n := range []string{"foo", "foo.", "b", "b "} {
		got, _, err := collect(t, f, filepath.Join(dir, n))
		if err != nil || len(got) != 1 || got[0].Name != "in["+n+"]" {
			t.Errorf("List(%q) = %+v, %v", n, got, err)
		}
		e, err := f.Stat(filepath.Join(dir, n), "in["+n+"]")
		if err != nil || e.Name != "in["+n+"]" {
			t.Errorf("Stat in %q = %+v, %v", n, e, err)
		}
	}
	for n, size := range map[string]int64{"a.txt": 5, "a.txt.": 12} {
		if e, err := f.Stat(dir, n); err != nil || e.Size != size || e.Name != n {
			t.Errorf("Stat(%q) = %+v, %v; want size %d", n, e, err, size)
		}
		r, err := f.Open(filepath.Join(dir, n))
		if err != nil {
			t.Errorf("Open(%q): %v", n, err)
			continue
		}
		buf := make([]byte, 64)
		if k, _ := r.Read(buf); int64(k) != size {
			t.Errorf("Open(%q) reads %q", n, buf[:k])
		}
		r.Close()
	}
	// What is not there is not its twin, and the error names the path given.
	missing := filepath.Join(dir, "foo..")
	if _, err := f.Stat(dir, "foo.."); !os.IsNotExist(err) || err.(*os.PathError).Path != missing {
		t.Errorf("Stat of a missing name = %v", err)
	}
	if _, _, err := collect(t, f, missing); !os.IsNotExist(err) || err.(*os.PathError).Path != missing {
		t.Errorf("List of a missing name = %v", err)
	}
}

func TestExactNamesWrite(t *testing.T) { bothFS(t, testExactNamesWrite) }

func testExactNamesWrite(t *testing.T, f fullFS) {
	dir := twins(t)
	size := func(p string) int64 {
		fi, err := os.Lstat(`\\?\` + filepath.Join(dir, p))
		if err != nil {
			return -1
		}
		return fi.Size()
	}
	if err := f.Create(filepath.Join(dir, "foo.", "new"), []byte("x")); err != nil || size(`foo.\new`) != 1 || size(`foo\new`) != -1 {
		t.Errorf("Create in foo.: %v; there %d, in foo %d", err, size(`foo.\new`), size(`foo\new`))
	}
	if err := f.HardLink(filepath.Join(dir, "a.txt."), filepath.Join(dir, "foo.", "link.")); err != nil || size(`foo.\link.`) != 12 {
		t.Errorf("HardLink: %v; size %d", err, size(`foo.\link.`))
	}
	if err := f.CopyFile(context.Background(), filepath.Join(dir, "a.txt."), filepath.Join(dir, "foo.", "copy."), false, nil); err != nil || size(`foo.\copy.`) != 12 {
		t.Errorf("CopyFile: %v; size %d", err, size(`foo.\copy.`))
	}
	if err := f.InheritACL(filepath.Join(dir, "foo.", "copy.")); err != nil {
		t.Errorf("InheritACL: %v", err)
	}
	if err := f.Remove(filepath.Join(dir, "a.txt.")); err != nil || size("a.txt.") != -1 || size("a.txt") != 5 {
		t.Errorf("Remove: %v; a.txt has %d", err, size("a.txt"))
	}
}

func TestExactNamesWatch(t *testing.T) {
	dir := twins(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	active := make(chan struct{})
	WatchActive = func(_ string, on bool) {
		if on {
			close(active)
		}
	}
	got := make(chan vfs.Changes, 8)
	ended := make(chan error, 1)
	go func() { ended <- FS{}.Watch(ctx, filepath.Join(dir, "foo."), func(c vfs.Changes) { got <- c }) }()
	defer func() { cancel(); <-ended; WatchActive = nil }()
	select {
	case <-active:
	case <-ctx.Done():
		t.Fatal("not watched")
	}
	os.WriteFile(`\\?\`+dir+`\foo.\seen`, nil, 0o644)
	select {
	case c := <-got:
		if c.Overflow || len(c.Names) != 1 || c.Names[0] != "seen" {
			t.Errorf("changes %+v", c)
		}
	case <-ctx.Done():
		t.Error("no change reported for foo.")
	}
}

// Links to "foo." lead there, not to foo next to it.
func TestExactNamesLinks(t *testing.T) { bothFS(t, testExactNamesLinks) }

func testExactNamesLinks(t *testing.T, f fullFS) {
	dir := twins(t)
	dot := filepath.Join(dir, "foo.")
	check := func(name, target string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if _, err := os.Stat(filepath.Join(p, "in[foo.]")); err != nil {
			des, _ := os.ReadDir(p)
			t.Errorf("%s does not show foo.: %v; it holds %v", name, err, des)
		}
		if got, err := os.Readlink(p); err != nil || got != target {
			t.Errorf("%s: Readlink = %q, %v; want %q", name, got, err, target)
		}
	}
	if err := f.Junction(dot, filepath.Join(dir, "junction")); err != nil {
		t.Fatal(err)
	}
	check("junction", dot)

	err := f.Symlink(dot, filepath.Join(dir, "absolute"), true)
	if errors.Is(err, fs.ErrPermission) {
		t.Skip("no right to create symbolic links:", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	check("absolute", dot)
	if err := f.Symlink("foo.", filepath.Join(dir, "relative"), true); err != nil {
		t.Fatal(err)
	}
	check("relative", "foo.")
}
