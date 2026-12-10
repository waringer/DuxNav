package config

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// crashDirEnv tells the test binary run by TestLogCrashOutput to crash
// into a log in that directory.
const crashDirEnv = "DUXNAV_TEST_CRASH_DIR"

// The report of a panic lands in the log, also after it moved aside, and
// the runtime's handle does not keep it from moving.
func TestLogCrashOutput(t *testing.T) {
	if dir := os.Getenv(crashDirEnv); dir != "" {
		SetDir(dir)
		l, err := OpenLog("x.log", 12)
		if err != nil {
			os.Exit(3)
		}
		l.CrashOutput()
		fmt.Fprint(l, "before\n")
		fmt.Fprint(l, "moved aside\n") // rotates
		panic("test crash")
	}
	dir := filepath.Join(t.TempDir(), "cfg")
	cmd := exec.Command(os.Args[0], "-test.run=^TestLogCrashOutput$")
	cmd.Env = append(os.Environ(), crashDirEnv+"="+dir)
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "test crash") {
		t.Fatalf("child did not crash: %v\n%s", err, out)
	}
	cur, _ := os.ReadFile(filepath.Join(dir, "x.log"))
	old, _ := os.ReadFile(filepath.Join(dir, "x.log.1"))
	if string(old) != "before\n" {
		t.Errorf("rotated %q, want %q", old, "before\n")
	}
	if !strings.HasPrefix(string(cur), "moved aside\n") || !strings.Contains(string(cur), "panic: test crash") {
		t.Errorf("log %q lacks the crash report", cur)
	}
}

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
