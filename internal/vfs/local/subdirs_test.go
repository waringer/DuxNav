package local

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
)

func TestHasSubdirs(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	mk := func(p string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(root, p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	touch := func(p string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, p), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk("empty")
	mk("files")
	touch("files/a.txt")
	mk("late")
	for i := range 600 {
		touch(filepath.Join("late", "f"+strconv.Itoa(i)))
	}
	mk("late/zz")
	mk("nested/sub")

	for _, c := range []struct {
		dir  string
		want bool
	}{{"empty", false}, {"files", false}, {"late", true}, {"nested", true}} {
		got, err := FS{}.HasSubdirs(ctx, filepath.Join(root, c.dir))
		if err != nil || got != c.want {
			t.Errorf("%s: %v, %v; want %v", c.dir, got, err, c.want)
		}
	}
	if _, err := (FS{}).HasSubdirs(ctx, filepath.Join(root, "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
}

// A folder holding only a mount point or junction to a folder has subfolders
// (the tree shows an expander), a link to a file does not count.
func TestHasSubdirsJunction(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "file.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	link := func(dir, name, to string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, name)
		if runtime.GOOS == "windows" {
			if out, err := exec.Command("cmd", "/c", "mklink", "/J", p, to).CombinedOutput(); err != nil {
				t.Skipf("no junction: %v %s", err, out)
			}
			return
		}
		if err := os.Symlink(to, p); err != nil {
			t.Skipf("no symlink: %v", err)
		}
	}
	link(filepath.Join(root, "holder"), "j", target)
	if got, err := (FS{}).HasSubdirs(context.Background(), filepath.Join(root, "holder")); err != nil || !got {
		t.Errorf("junction to a folder: %v, %v; want true", got, err)
	}
	if runtime.GOOS != "windows" { // mklink /J cannot point to a file
		link(filepath.Join(root, "onlyfile"), "l", file)
		if got, err := (FS{}).HasSubdirs(context.Background(), filepath.Join(root, "onlyfile")); err != nil || got {
			t.Errorf("link to a file: %v, %v; want false", got, err)
		}
	}
}
