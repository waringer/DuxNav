package config

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// The log moves aside while running, not only when opened, and two files
// stay at most.
func TestLogRotates(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cfg")
	SetDir(dir)
	t.Cleanup(func() { SetDir("") })
	l, err := OpenLog("x.log", 12)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 7 {
		fmt.Fprintf(l, "line%d\n", i) // 6 bytes each: one rotation per 2 lines
	}
	l.Close()
	cur, _ := os.ReadFile(filepath.Join(dir, "x.log"))
	old, _ := os.ReadFile(filepath.Join(dir, "x.log.1"))
	if string(cur) != "line6\n" || string(old) != "line4\nline5\n" {
		t.Fatalf("log %q, rotated %q", cur, old)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 2 {
		t.Fatalf("%d files", len(entries))
	}

	// A file over the limit from before moves aside on the first write.
	os.WriteFile(filepath.Join(dir, "x.log"), []byte("0123456789ab"), 0o644)
	l, err = OpenLog("x.log", 12)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(l, "new\n")
	l.Close()
	cur, _ = os.ReadFile(filepath.Join(dir, "x.log"))
	old, _ = os.ReadFile(filepath.Join(dir, "x.log.1"))
	if string(cur) != "new\n" || string(old) != "0123456789ab" {
		t.Fatalf("after reopen: log %q, rotated %q", cur, old)
	}
	if _, err := l.Write([]byte("x")); err == nil {
		t.Fatal("write after close")
	}
}
