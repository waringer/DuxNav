//go:build windows

package elevation

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/vfs"
)

// The test binary is its own helper: started with helperEnv set, TestMain
// runs RunHelper instead of the tests (without UAC: not elevated).
const helperEnv = "DUXNAV_TEST_ELEVATION_HELPER"

func TestMain(m *testing.M) {
	if v := os.Getenv(exitEnv); v != "" {
		exitAsTold(v)
	}
	if mode := os.Getenv(helperEnv); mode != "" {
		args := os.Args[len(os.Args)-2:]
		if mode == "badtoken" {
			args[1] = strings.Repeat("0", len(args[1]))
		}
		if mode == "badargs" {
			args = args[:1]
		}
		fsys := helperMode(mode) // also sets what RunHelper calls
		os.Exit(RunHelper(args, func() elevate.FS { return fsys }))
	}
	os.Exit(m.Run())
}

// started records the helper processes a test started.
type started struct {
	t     *testing.T
	exe   string // "": the test binary
	procs []*os.Process
}

// start returns a starter running the test binary as helper in mode; with
// foreign it hands back a handle of another process than the helper.
func (s *started) start(mode string, foreign bool) starter {
	return func(pipe, token string) (windows.Handle, error) {
		exe := s.exe
		if exe == "" {
			exe = os.Args[0]
		}
		cmd := exec.Command(exe, "-test.run=^$", HelperFlag, pipe, token)
		cmd.Env = append(os.Environ(), helperEnv+"="+mode)
		if err := cmd.Start(); err != nil {
			return 0, err
		}
		s.procs = append(s.procs, cmd.Process)
		pid := uint32(cmd.Process.Pid)
		if foreign {
			pid = windows.GetCurrentProcessId()
		}
		return windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	}
}

// waitExit waits until every helper started has ended.
func (s *started) waitExit(within time.Duration) {
	s.t.Helper()
	for _, p := range s.procs {
		done := make(chan struct{})
		go func() {
			p.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(within):
			p.Kill()
			s.t.Errorf("helper %d did not end", p.Pid)
		}
	}
}

func TestHelperRoundTrip(t *testing.T) {
	s := &started{t: t}
	cl, err := launchWith(context.Background(), s.start("ok", false))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	c, err := cl.Lease(elevate.FixRoots(nil, []string{dir}))
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if e, err := c.Stat(dir, "a.txt"); err != nil || e.Size != 1 {
		t.Fatalf("Stat = %+v, %v", e, err)
	}
	if err := c.Remove(p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("a.txt still there: %v", err)
	}
	// A copy with progress over the real pipe (overlapped in both
	// directions: progress and acknowledgements cross).
	big, dst := filepath.Join(dir, "big.bin"), filepath.Join(dir, "sub", "big.bin")
	if err := os.WriteFile(big, make([]byte, 8<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.Mkdir(filepath.Join(dir, "sub")); err != nil {
		t.Fatal(err)
	}
	calls := 0
	if err := c.CopyFile(context.Background(), big, dst, false, func(done, total int64) { calls++ }); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(dst); err != nil || fi.Size() != 8<<20 {
		t.Fatalf("copy: %v, %v", fi, err)
	}
	if calls == 0 {
		t.Error("no progress over the pipe")
	}
	if err := c.Remove(filepath.Join(filepath.Dir(dir), "x")); !errors.Is(err, elevate.ErrOutsideJob) {
		t.Errorf("Remove outside the lease = %v, want ErrOutsideJob", err)
	}
	cl.Close()
	s.waitExit(10 * time.Second)
}

func TestHelperBadToken(t *testing.T) {
	s := &started{t: t}
	if c, err := launchWith(context.Background(), s.start("badtoken", false)); err == nil {
		c.Close()
		t.Fatal("a helper with the wrong token was accepted")
	}
	s.waitExit(10 * time.Second)
}

func TestHelperForeignProcess(t *testing.T) {
	s := &started{t: t}
	if c, err := launchWith(context.Background(), s.start("ok", true)); err == nil {
		c.Close()
		t.Fatal("a client other than the process started was accepted")
	}
	s.waitExit(10 * time.Second)
}

func TestHelperNeverConnects(t *testing.T) {
	old := connectTimeout
	connectTimeout = 300 * time.Millisecond
	defer func() { connectTimeout = old }()
	start := func(pipe, token string) (windows.Handle, error) {
		// A process that lives on without connecting: this one.
		return windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, windows.GetCurrentProcessId())
	}
	if _, err := launchWith(context.Background(), start); err == nil {
		t.Fatal("launch without a client succeeded")
	}
}

func TestManagerIdle(t *testing.T) {
	s := &started{t: t}
	m := &Manager{Idle: func() time.Duration { return 200 * time.Millisecond }, launch: func(ctx context.Context) (*elevate.Client, error) {
		return launchWith(ctx, s.start("ok", false))
	}}
	defer m.Close()
	_, release, err := m.Get(context.Background(), elevate.FixRoots(nil, []string{`C:\`}))
	if err != nil {
		t.Fatal(err)
	}
	_, release2, err := m.Get(context.Background(), elevate.FixRoots(nil, []string{`C:\`}))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.procs) != 1 {
		t.Fatalf("%d helpers started, want 1", len(s.procs))
	}
	release()
	time.Sleep(400 * time.Millisecond)
	if !m.Running() {
		t.Fatal("the helper ended while a job still leased it")
	}
	release2()
	release2() // twice is harmless
	s.waitExit(5 * time.Second)
	if m.Running() {
		t.Fatal("the manager still reports the helper")
	}
	// The next Get starts a new helper.
	if _, release, err = m.Get(context.Background(), elevate.FixRoots(nil, []string{`C:\`})); err != nil {
		t.Fatal(err)
	}
	release()
	if len(s.procs) != 2 {
		t.Fatalf("%d helpers started, want 2", len(s.procs))
	}
}

// A folder opened as admin keeps the helper, over the real pipe; its file
// system lists and cannot be used to write.
func TestManagerGetRead(t *testing.T) {
	s := &started{t: t}
	m := &Manager{Idle: func() time.Duration { return 100 * time.Millisecond }, launch: func(ctx context.Context) (*elevate.Client, error) {
		return launchWith(ctx, s.start("ok", false))
	}}
	defer m.Close()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	p, release, err := m.GetRead(context.Background(), []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	n := 0
	if err := p.List(context.Background(), dir, func(b []vfs.Entry) { n += len(b) }); err != nil || n != 1 {
		t.Fatalf("List = %d entries, %v", n, err)
	}
	if w, ok := p.(vfs.Writer); !ok || !errors.Is(w.Mkdir(filepath.Join(dir, "x")), elevate.ErrReadOnly) {
		t.Error("the lease can write")
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r, err := p.(vfs.RangeReader).ReadRange(filepath.Join(dir, "a.txt"), 3, 100); err != nil || string(r.Data) != "tent" {
		t.Errorf("ReadRange = %q, %v", r.Data, err)
	}
	// It watches too, and answers other calls meanwhile. When the watch is
	// registered is not known here: change until it reports.
	ctx, cancel := context.WithCancel(context.Background())
	got, ended := make(chan vfs.Entry, 100), make(chan error, 1)
	go func() {
		ended <- p.(vfs.Watcher).Watch(ctx, dir, func(c vfs.Changes) {
			for _, n := range c.Names {
				if e, err := p.Stat(dir, n); err == nil {
					got <- e
				}
			}
		})
	}()
	for i, seen := 0, false; !seen; i++ {
		if i == 50 {
			t.Fatal("no change reported")
		}
		if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("xy"), 0o644); err != nil {
			t.Fatal(err)
		}
		select {
		case e := <-got:
			seen = e.Name == "b.txt"
		case <-time.After(200 * time.Millisecond):
		}
	}
	cancel()
	select {
	case err := <-ended:
		if err != nil {
			t.Errorf("Watch = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Watch did not end")
	}
	release()
	s.waitExit(5 * time.Second)

	// Given up before its turn: no prompt.
	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	if _, _, err := m.GetRead(ctx, []string{dir}); !errors.Is(err, context.Canceled) || len(s.procs) != 1 {
		t.Errorf("GetRead given up = %v, %d helpers", err, len(s.procs))
	}
}

func TestManagerDeclined(t *testing.T) {
	m := &Manager{Idle: func() time.Duration { return time.Minute }, launch: func(context.Context) (*elevate.Client, error) { return nil, ErrDeclined }}
	if _, _, err := m.Get(context.Background(), elevate.FixRoots(nil, []string{`C:\`})); !errors.Is(err, ErrDeclined) {
		t.Fatalf("Get = %v, want ErrDeclined", err)
	}
}

func TestPickOwner(t *testing.T) {
	const self, other = 10, 20
	if got := pickOwner(0x111, self, self, 0x222); got != 0x111 {
		t.Errorf("our foreground window (a job window): owner %#x, want it", got)
	}
	if got := pickOwner(0x111, other, self, 0x222); got != 0x222 {
		t.Errorf("another program in front: owner %#x, want the main window", got)
	}
	if got := pickOwner(0, 0, self, 0x222); got != 0x222 {
		t.Errorf("no foreground window: owner %#x, want the main window", got)
	}
}
