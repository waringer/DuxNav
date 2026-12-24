package elevation

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// logFS logs each Mkdir, as the platform code in the helper does; "die" ends
// the process.
type logFS struct{ local.Exact }

func (f logFS) Mkdir(path string) error {
	if filepath.Base(path) == "die" {
		os.Exit(77)
	}
	dlog.Errorf("made %s", filepath.Base(path))
	return f.Exact.Mkdir(path)
}

type logBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *logBuffer) text() string {
	dlog.Flush(5 * time.Second)
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// wait waits until want is logged.
func (b *logBuffer) wait(t *testing.T, want string) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !strings.Contains(b.text(), want); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("logged %q, want %q", b.text(), want)
		}
	}
}

func captureLog(t *testing.T) *logBuffer {
	t.Helper()
	dlog.Flush(time.Second)
	b := &logBuffer{}
	out, flags := log.Writer(), log.Flags()
	log.SetOutput(b)
	log.SetFlags(0)
	t.Cleanup(func() {
		dlog.Flush(time.Second)
		log.SetOutput(out)
		log.SetFlags(flags)
	})
	return b
}

// TestHelperLog: lines of the helper arrive over the real pipe, also those
// right before it ends with its last lease; a normal end logs nothing.
func TestHelperLog(t *testing.T) {
	b := captureLog(t)
	s := &started{t: t}
	m := &Manager{Idle: func() time.Duration { return 0 }, launch: func(ctx context.Context) (*elevate.Client, error) {
		return launchWith(ctx, s.start("ok", false))
	}}
	defer m.Close()
	dir := t.TempDir()
	f, release, err := m.Get(context.Background(), elevate.FixRoots(nil, []string{dir}))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Mkdir(filepath.Join(dir, "new")); err != nil {
		t.Fatal(err)
	}
	release()
	if got := b.text(); got != "helper: made new\n" {
		t.Errorf("logged %q", got)
	}
	s.waitExit(10 * time.Second)
	time.Sleep(200 * time.Millisecond) // logExit
	if got := b.text(); strings.Contains(got, "exit code") {
		t.Errorf("a normal end logged %q", got)
	}
}

// TestHelperExitCode: how the helper failed is logged, before it connected
// and after.
func TestHelperExitCode(t *testing.T) {
	b := captureLog(t)
	s := &started{t: t}
	if c, err := launchWith(context.Background(), s.start("badargs", false)); err == nil {
		c.Close()
		t.Fatal("a helper that ended was accepted")
	} else if !strings.Contains(err.Error(), "exit code 10") {
		t.Errorf("error %q without the exit code", err)
	}
	b.wait(t, "before it connected (exit code 10)")

	c, err := launchWith(context.Background(), s.start("ok", false))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	l, err := c.Lease(elevate.FixRoots(nil, []string{dir}))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Mkdir(filepath.Join(dir, "die")); err == nil {
		t.Error("Mkdir succeeded in a helper that ended")
	}
	b.wait(t, "the helper ended with exit code 77")
}
