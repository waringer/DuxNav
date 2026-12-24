package elevation

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// exitEnv makes the test binary end with that code (TestMain), "hang" after
// a while: it stands in for the starter.
const exitEnv = "DUXNAV_TEST_ELEVATION_EXIT"

func exitAsTold(v string) {
	if v == "hang" {
		time.Sleep(20 * time.Second)
	}
	n, _ := strconv.Atoi(v)
	os.Exit(n)
}

func TestStartProgram(t *testing.T) {
	const prog = `C:\a b\p.exe`
	run := func(path, exit string) (args []string, err error) {
		err = startWith(func(a ...string) (windows.Handle, error) {
			args = a
			cmd := exec.Command(os.Args[0], "-test.run=^$")
			cmd.Env = append(os.Environ(), exitEnv+"="+exit)
			if err := cmd.Start(); err != nil {
				return 0, err
			}
			t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
			return windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(cmd.Process.Pid))
		}, path, "1-2")
		return args, err
	}
	if args, err := run(prog, "0"); err != nil || len(args) != 3 || args[0] != StartFlag || args[1] != prog || args[2] != "1-2" {
		t.Errorf("%q, %v", args, err)
	}
	if _, err := run(prog, fmt.Sprint(startFailed|5)); !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Errorf("access denied: %v", err)
	}
	if _, err := run(prog, fmt.Sprint(startOther)); !errors.Is(err, platform.ErrOtherProgram) {
		t.Errorf("another program: %v", err)
	}
	if _, err := run(prog, "2"); err == nil || !strings.Contains(err.Error(), "exit code 2") {
		t.Errorf("crash: %v", err)
	}
	for _, p := range []string{`p.exe`, `C:\a.txt`, `C:\p.exe.`, `C:\foo.\p.exe`, ``, `C:\100%\p.cmd`, `C:\p%x%.BAT`} {
		if args, err := run(p, "0"); err == nil || args != nil {
			t.Errorf("%q: %v, asked with %q", p, err, args)
		}
	}
	if args, err := run(`C:\100%\p.exe`, "0"); err != nil || len(args) != 3 {
		t.Errorf("%% in the path of a program: %q, %v", args, err)
	}
	if err := startWith(func(...string) (windows.Handle, error) {
		t.Error("asked without an ID")
		return 0, ErrDeclined
	}, prog, ""); err == nil || errors.Is(err, ErrDeclined) {
		t.Errorf("no ID: %v", err)
	}
	if err := startWith(func(...string) (windows.Handle, error) { return 0, ErrDeclined }, prog, "1-2"); !errors.Is(err, ErrDeclined) {
		t.Errorf("declined: %v", err)
	}
	old := startTimeout
	defer func() { startTimeout = old }()
	startTimeout = 100 * time.Millisecond
	if _, err := run(prog, "hang"); err == nil || !strings.Contains(err.Error(), "not started") {
		t.Errorf("hanging: %v", err)
	}
}

func TestRunStarter(t *testing.T) {
	old := runProgram
	defer func() { runProgram = old }()
	var got []string
	var fail error
	runProgram = func(file, id string) error {
		got = append(got, file, id)
		return fail
	}
	for _, args := range [][]string{nil, {"", "x"}, {`C:\p.exe`}, {`C:\p.exe`, ""}, {`p.exe`, "x"}, {`C:\a.txt`, "x"}, {`C:\p.exe.`, "x"},
		{`C:\foo.\p.exe`, "x"}, {`C:\p.exe`, "x", "y"}, {`C:\100%\p.cmd`, "x"}} {
		if code := RunStarter(args); code != startFailed|87 || len(got) > 0 {
			t.Errorf("%q: code %d, started %q", args, code, got)
		}
	}
	for _, c := range []struct {
		err  error
		code int
	}{
		{nil, 0},
		{&fs.PathError{Op: "start", Path: "p", Err: windows.ERROR_ACCESS_DENIED}, startFailed | 5},
		{&fs.PathError{Op: "start", Path: "p", Err: platform.ErrOtherProgram}, startOther},
		{winpath.ErrInexact, startFailed | 1003},
		{windows.Errno(startOther), startFailed | 1003},
		{windows.Errno(0), startFailed | 1003},
	} {
		got, fail = nil, c.err
		if code := RunStarter([]string{`C:\a b\p.cmd`, "x"}); code != c.code || len(got) != 2 || got[0] != `C:\a b\p.cmd` || got[1] != "x" {
			t.Errorf("%v: code %d, want %d, started %q", c.err, code, c.code, got)
		}
	}
}

// The folder is exchanged between the question and the start: the main process
// hears that nothing started. The files are no programs, so nothing could.
func TestStarterSwapped(t *testing.T) {
	root := t.TempDir()
	dir, evil := filepath.Join(root, "dir"), filepath.Join(root, "evil")
	for _, d := range []string{dir, evil} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "p.exe"), []byte("no program"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f, place, id, err := local.FS{}.OpenZone(filepath.Join(dir, "p.exe"))
	if !errors.Is(err, fs.ErrNotExist) || f != nil {
		t.Fatal(err)
	}
	if id == "" {
		t.Skip("no lasting IDs here")
	}
	if code := RunStarter([]string{place, id}); code != startFailed|int(windows.ERROR_EXE_MACHINE_TYPE_MISMATCH) {
		t.Errorf("unchanged: code %#x", code)
	}
	if err := os.Rename(dir, dir+"2"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(evil, dir); err != nil {
		t.Fatal(err)
	}
	if code := RunStarter([]string{place, id}); code != startOther {
		t.Errorf("exchanged: code %#x, want %#x", code, startOther)
	}
}
