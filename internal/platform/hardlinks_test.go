package platform

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// TestLinkCount checks the number of names of a file as hard links are
// added and removed.
func TestLinkCount(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(a, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := func(n uint32) {
		t.Helper()
		got, err := LinkCount(a)
		if err != nil || got != n {
			t.Fatalf("LinkCount = %d, %v; want %d", got, err, n)
		}
	}
	want(1)
	for _, n := range []string{"b.txt", "c.txt"} {
		if err := os.Link(a, filepath.Join(dir, n)); err != nil {
			t.Skipf("hard links not supported here: %v", err)
		}
	}
	want(3)
	if err := os.Remove(filepath.Join(dir, "c.txt")); err != nil {
		t.Fatal(err)
	}
	want(2)
	if _, err := LinkCount(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("no error for a missing file")
	}
}

// TestHardLinkNames: the other names of a file, as full paths, without the
// asked one; limit caps them.
func TestHardLinkNames(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only on Windows")
	}
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(a, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := HardLinkNames(a, 10); err != nil || len(got) != 0 {
		t.Fatalf("one name: %v, %v", got, err)
	}
	for _, d := range []string{"s1", "s2"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	b, c := filepath.Join(dir, "s1", "b.txt"), filepath.Join(dir, "s2", "c.txt")
	for _, n := range []string{b, c} {
		if err := os.Link(a, n); err != nil {
			t.Skipf("hard links not supported here: %v", err)
		}
	}
	// TempDir may be a short (8.3) path; compare the final paths.
	long := func(p string) string {
		r, err := filepath.EvalSymlinks(p)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ToLower(r)
	}
	got, err := HardLinkNames(b, 10)
	if err != nil {
		t.Fatal(err)
	}
	var norm []string
	for _, g := range got {
		norm = append(norm, long(g))
	}
	slices.Sort(norm)
	if want := []string{long(a), long(c)}; !slices.Equal(norm, want) {
		t.Fatalf("names of b: %v, want %v", norm, want)
	}
	if got, _ := HardLinkNames(b, 1); len(got) != 1 {
		t.Fatalf("max 1: %v", got)
	}
}

// TestFileID: two names of a file have the same identity, another file
// another one; the number of names comes along.
func TestFileID(t *testing.T) {
	dir := t.TempDir()
	a, b, c := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt"), filepath.Join(dir, "c.txt")
	for _, p := range []string{a, c} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(a, b); err != nil {
		t.Skipf("hard links not supported here: %v", err)
	}
	ia, na, err := FileID(a)
	if err != nil {
		t.Fatal(err)
	}
	ib, nb, _ := FileID(b)
	ic, nc, _ := FileID(c)
	if ia != ib || na != 2 || nb != 2 {
		t.Fatalf("a %v %d, b %v %d", ia, na, ib, nb)
	}
	if ic == ia || nc != 1 {
		t.Fatalf("c %v %d like a %v", ic, nc, ia)
	}
	if _, _, err := FileID(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("no error for a missing file")
	}
}
