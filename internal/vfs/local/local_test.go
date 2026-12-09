package local

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs"
)

func collect(t *testing.T, f FS, dir string) ([]vfs.Entry, int, error) {
	t.Helper()
	var all []vfs.Entry
	batches := 0
	err := f.List(context.Background(), dir, func(b []vfs.Entry) {
		batches++
		all = append(all, b...)
	})
	return all, batches, err
}

func TestListCounts(t *testing.T) {
	for _, n := range []int{0, 1, 2500} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			dir := t.TempDir()
			for i := range n {
				if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%05d.txt", i)), []byte("x"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			got, batches, err := collect(t, FS{Batch: 1000}, dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != n {
				t.Fatalf("got %d entries, want %d", len(got), n)
			}
			if want := (n + 999) / 1000; batches != want {
				t.Fatalf("got %d batches, want %d", batches, want)
			}
		})
	}
}

func TestListEntryFields(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, _, err := collect(t, FS{}, dir)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]vfs.Entry{}
	for _, e := range got {
		byName[e.Name] = e
	}
	f, d := byName["file.txt"], byName["sub"]
	if f.IsDir() || f.Size != 5 || f.ModTime == 0 {
		t.Errorf("file entry wrong: %+v", f)
	}
	if !d.IsDir() || d.Size != 0 {
		t.Errorf("dir entry wrong: %+v", d)
	}
	if runtime.GOOS == "windows" {
		if f.Created == 0 || f.Created > f.ModTime+1 {
			t.Errorf("created %d, modified %d", f.Created, f.ModTime)
		}
	} else if f.Created != 0 {
		t.Errorf("created %d off Windows", f.Created)
	}
}

func TestListCancel(t *testing.T) {
	dir := t.TempDir()
	for i := range 50 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%02d", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	batches := 0
	err := FS{Batch: 10}.List(ctx, dir, func([]vfs.Entry) {
		batches++
		cancel()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if batches != 1 {
		t.Fatalf("got %d batches after cancel, want 1", batches)
	}
}

func TestListMissing(t *testing.T) {
	_, _, err := collect(t, FS{}, filepath.Join(t.TempDir(), "nope"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err = %v, want ErrNotExist", err)
	}
}

func TestListLongPath(t *testing.T) {
	dir := t.TempDir()
	p := dir
	for len(p) < 300 {
		p = filepath.Join(p, strings.Repeat("d", 40))
	}
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Skipf("long paths not supported here: %v", err)
	}
	if err := os.WriteFile(filepath.Join(p, "deep.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got, _, err := collect(t, FS{}, p)
	if err != nil || len(got) != 1 {
		t.Fatalf("got %d entries, err %v", len(got), err)
	}
}
