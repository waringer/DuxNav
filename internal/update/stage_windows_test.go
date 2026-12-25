package update

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// holdEnv makes TestHoldProcess wait until its standard input closes.
const holdEnv = "DUXNAV_TEST_HOLD"

// TestHoldProcess is no test of its own: startOld runs it in a process.
func TestHoldProcess(t *testing.T) {
	if os.Getenv(holdEnv) == "" {
		t.Skip("only as a child process")
	}
	os.Stdout.WriteString("ready\n")
	io.Copy(io.Discard, os.Stdin)
}

// startOld runs a copy of the test program as exe.old and returns exe and a
// function that ends the process.
func startOld(t *testing.T) (exe string, end func()) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	exe = filepath.Join(t.TempDir(), ExeName)
	// The program must end in .exe to start; it is renamed while it runs,
	// as Install does.
	if err := copyFile(self, exe); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestHoldProcess$")
	cmd.Env = append(os.Environ(), holdEnv+"=1")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := false
	end = func() {
		if !ended {
			ended = true
			in.Close()
			cmd.Wait()
		}
	}
	t.Cleanup(end)
	if _, err := io.ReadFull(out, make([]byte, len("ready\n"))); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(exe, exe+".old"); err != nil {
		t.Fatal(err)
	}
	return exe, end
}

// Cleanup waits for the old executable to end: after Update it still does
// when the new one starts.
func TestCleanupRunning(t *testing.T) {
	exe, end := startOld(t)
	if err := os.Remove(exe + ".old"); err == nil {
		t.Fatal("a running executable could be removed, the test shows nothing")
	}
	done := make(chan struct{})
	go func() {
		Cleanup(exe)
		close(done)
	}()
	time.Sleep(300 * time.Millisecond)
	end()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Cleanup does not return")
	}
	if _, err := os.Stat(exe + ".old"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("exe.old is left: %v", err)
	}
}

// Cleanup gives up on an executable that keeps running.
func TestCleanupGivesUp(t *testing.T) {
	old := cleanupTimeout
	cleanupTimeout = 300 * time.Millisecond
	defer func() { cleanupTimeout = old }()
	exe, _ := startOld(t)
	start := time.Now()
	Cleanup(exe)
	if d := time.Since(start); d < cleanupTimeout || d > 5*time.Second {
		t.Errorf("gave up after %v", d)
	}
	if _, err := os.Stat(exe + ".old"); err != nil {
		t.Errorf("exe.old: %v", err)
	}
}

// TestInstallOldRunning: an exe.old that still runs (a second DuxNav, started
// before the last update) does not keep the next one from being installed;
// Cleanup removes it once it has ended.
func TestInstallOldRunning(t *testing.T) {
	exe, end := startOld(t)
	if err := os.WriteFile(exe, []byte("current"), 0o755); err != nil {
		t.Fatal(err)
	}
	st, _ := stageFor(t, exe, [2]string{ExeName, "new exe"})
	if err := st.Install(exe); err != nil {
		t.Fatal(err)
	}
	if a, b := readFile(t, exe), readFile(t, exe+".old"); a != "new exe" || b != "current" {
		t.Errorf("exe %q, exe.old %q", a, b)
	}
	end()
	Cleanup(exe)
	es, err := os.ReadDir(filepath.Dir(exe))
	if err != nil || len(es) != 1 {
		t.Errorf("left %v, %v", es, err)
	}
}
