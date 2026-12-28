package local

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

func TestWriterBasics(t *testing.T) { bothFS(t, testWriterBasics) }

func testWriterBasics(t *testing.T, f fullFS) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := f.Mkdir(sub); err != nil {
		t.Fatal(err)
	}
	if err := f.Mkdir(sub); err == nil {
		t.Fatal("Mkdir of existing folder succeeded")
	}
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.txt")
	os.WriteFile(a, []byte("a"), 0o644)
	os.WriteFile(b, []byte("b"), 0o644)
	if err := f.Rename(a, b); err == nil {
		t.Fatal("Rename replaced an existing file")
	}
	if err := f.Rename(a, filepath.Join(sub, "c.txt")); err != nil {
		t.Fatal(err)
	}
	// A change of case only must work.
	if err := f.Rename(b, filepath.Join(dir, "B.txt")); err != nil {
		t.Fatal(err)
	}
	ro := filepath.Join(dir, "ro.txt")
	os.WriteFile(ro, []byte("r"), 0o444)
	if err := f.Remove(ro); err != nil {
		t.Fatal("read-only:", err)
	}
	if err := f.Remove(sub); err == nil {
		t.Fatal("Remove of non-empty folder succeeded")
	}
}

func TestCopyFile(t *testing.T) { bothFS(t, testCopyFile) }

func testCopyFile(t *testing.T, f fullFS) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.bin")
	data := bytes.Repeat([]byte("0123456789"), 300_000) // 3 MB
	os.WriteFile(src, data, 0o644)
	mt := time.Date(2020, 5, 6, 7, 8, 9, 0, time.UTC)
	os.Chtimes(src, mt, mt)

	dst := filepath.Join(dir, "dst.bin")
	var last, total int64
	if err := f.CopyFile(context.Background(), src, dst, false, func(d, t int64) { last, total = d, t }); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dst)
	if !bytes.Equal(got, data) {
		t.Fatal("content differs")
	}
	if last != int64(len(data)) || total != int64(len(data)) {
		t.Fatalf("progress %d/%d", last, total)
	}
	if fi, _ := os.Stat(dst); !fi.ModTime().Equal(mt) {
		t.Fatalf("mtime %v", fi.ModTime())
	}
	err := f.CopyFile(context.Background(), src, dst, false, nil)
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("copy onto existing: %v", err)
	}
	if runtime.GOOS == "windows" { // open for Linux: permission denied
		os.Chmod(dst, 0o444) // overwrite must also replace read-only files
	}
	if err := f.CopyFile(context.Background(), src, dst, true, nil); err != nil {
		t.Fatal("overwrite:", err)
	}

	// Cancelled from the progress callback: no partial file remains.
	ctx, cancel := context.WithCancel(context.Background())
	dst2 := filepath.Join(dir, "cancel.bin")
	err = f.CopyFile(ctx, src, dst2, false, func(int64, int64) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := os.Lstat(dst2); err == nil {
		t.Fatal("partial file left after cancel")
	}
}

func TestLongPaths(t *testing.T) { bothFS(t, testLongPaths) }

func testLongPaths(t *testing.T, f fullFS) {
	dir := t.TempDir()
	long := dir
	for len(long) < 300 {
		long = filepath.Join(long, strings.Repeat("x", 40))
		if err := f.Mkdir(long); err != nil {
			t.Fatal(err)
		}
	}
	src := filepath.Join(long, "a.txt")
	if err := os.WriteFile(src, []byte("long"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(long, "b.txt")
	if err := f.CopyFile(context.Background(), src, dst, false, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.Rename(dst, filepath.Join(long, "c.txt")); err != nil {
		t.Fatal(err)
	}
	if err := f.Remove(filepath.Join(long, "c.txt")); err != nil {
		t.Fatal(err)
	}
	if err := f.CopyMeta(dir, long); err != nil {
		t.Fatal(err)
	}
}

// RenameReplace replaces a read-only file; a cross-volume error of the
// system matches vfs.ErrCrossVolume.
func TestRenameReplace(t *testing.T) { bothFS(t, testRenameReplace) }

func testRenameReplace(t *testing.T, f fullFS) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	os.WriteFile(from, []byte("new"), 0o644)
	os.WriteFile(to, []byte("old"), 0o444)
	if err := f.Rename(from, to); err == nil {
		t.Fatal("Rename replaced")
	}
	if err := f.RenameReplace(from, to); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(to); string(got) != "new" {
		t.Fatalf("to holds %q", got)
	}
	if _, err := os.Stat(from); err == nil {
		t.Fatal("from still there")
	}
	if !errors.Is(&os.LinkError{Err: crossVolume{errors.New("x")}}, vfs.ErrCrossVolume) {
		t.Fatal("crossVolume does not match")
	}
}

// TestHardLink: HardLink gives a file a second name with the same content
// and fails on an existing target.
func TestHardLink(t *testing.T) { bothFS(t, testHardLink) }

func testHardLink(t *testing.T, f fullFS) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	if err := os.WriteFile(src, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.HardLink(src, dst); err != nil {
		t.Fatal(err)
	}
	a, _ := os.Stat(src)
	b, err := os.Stat(dst)
	if err != nil || !os.SameFile(a, b) {
		t.Fatalf("b.txt is no second name of a.txt: %v", err)
	}
	if err := f.HardLink(src, dst); err == nil {
		t.Fatal("existing target replaced")
	}
}

// A read-only file is flushed too and stays read-only: a move to another
// drive flushes its copies.
func TestFlushReadOnly(t *testing.T) { bothFS(t, testFlushReadOnly) }

func testFlushReadOnly(t *testing.T, f fullFS) {
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, []byte("x"), 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(p, 0o644) })
	if err := f.Flush(p); err != nil {
		t.Error(err)
	}
	if fi, err := os.Stat(p); err != nil || fi.Mode().Perm()&0o200 != 0 {
		t.Errorf("after Flush: %v, %v", fi.Mode(), err)
	}
}
