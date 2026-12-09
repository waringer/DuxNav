package dump

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWriteGoroutines(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 5, 14, 3, 7, 0, time.Local)
	path, err := WriteGoroutines(dir, now, "DuxNav test")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "goroutines-20261205-140307.txt"); path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.HasPrefix(s, "DuxNav test\n\n") || !strings.Contains(s, "goroutine ") || !strings.Contains(s, "TestWriteGoroutines") {
		t.Fatalf("content %.300q", s)
	}

	// The same second again: a counter, the first file stays.
	for n, want := range []string{"goroutines-20261205-140307-2.txt", "goroutines-20261205-140307-3.txt"} {
		p, err := WriteGoroutines(dir, now, "again")
		if err != nil {
			t.Fatal(err)
		}
		if p != filepath.Join(dir, want) {
			t.Fatalf("call %d: path = %q, want %s", n+2, p, want)
		}
	}
	if b2, _ := os.ReadFile(path); string(b2) != s {
		t.Fatal("the first dump was changed")
	}
}

func TestWriteGoroutinesError(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	if p, err := WriteGoroutines(dir, time.Now(), ""); err == nil {
		t.Fatalf("no error for a missing folder, path %q", p)
	}
}

// TestNewest: the newest dump by the time and the counter in the name,
// not by the order of the names (-10 after -9); other files do not count.
func TestNewest(t *testing.T) {
	dir := t.TempDir()
	if p, err := Newest(dir); p != "" || err != nil {
		t.Fatalf("empty: %q, %v", p, err)
	}
	at := time.Date(2026, 12, 5, 14, 3, 7, 0, time.Local)
	names := []string{Name(at, 1), Name(at, 9), Name(at, 10), Name(at.Add(-time.Hour), 50),
		"goroutines-20261205-150000-x.txt", "goroutines-29991231-235959.log", "other.txt"}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if p, err := Newest(dir); err != nil || p != filepath.Join(dir, Name(at, 10)) {
		t.Fatalf("Newest = %q, %v", p, err)
	}
	if _, err := Newest(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("no error for a missing folder")
	}
}
