package platform

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// holdProgram keeps StartProgram from starting anything and returns what
// would have.
func holdProgram(t *testing.T) (got *[]started, opts *startOptions) {
	t.Helper()
	got, opts = &[]started{}, &startOptions{}
	old := createProcess
	t.Cleanup(func() { createProcess = old })
	createProcess = func(app, line, dir string, o startOptions) error {
		*got, *opts = append(*got, started{app, line, dir}), o
		return nil
	}
	return got, opts
}

// What starts is the file itself or the cmd.exe of Windows, whatever the
// environment and the file types of the user say.
func TestStartProgramLine(t *testing.T) {
	t.Setenv("ComSpec", `C:\evil\cmd.exe`)
	t.Setenv("SystemRoot", os.Getenv("SystemRoot"))
	cmd := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	oldCommand := commandOf
	defer func() { commandOf = oldCommand }()
	commandOf = func(ext string) (string, string) {
		t.Errorf("asked the file type %s", ext)
		return `C:\evil\e.exe`, `"C:\evil\e.exe" "%1"`
	}
	got, opts := holdProgram(t)
	dir := filepath.Join(t.TempDir(), "a & b")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.Setenv("SystemRoot", `C:\evil`)
	for _, name := range []string{"p.exe", "P.EXE", "100%.exe", "p.com", "p.bat", "p.cmd", "P.CMD"} {
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		*got = nil
		want := started{file, `"` + file + `"`, dir}
		if isBatch(name) {
			want = started{cmd, `"` + cmd + `" /d /e:on /v:off /s /c ""` + file + `""`, dir}
		}
		if err := StartProgram(file, idAt(t, file)); err != nil || len(*got) != 1 {
			t.Errorf("%s: %v, started %q", name, err, *got)
			continue
		}
		if g := (*got)[0]; !strings.EqualFold(g.app, want.app) || !strings.EqualFold(g.line, want.line) || g.dir != want.dir {
			t.Errorf("%s:\n got %q\nwant %q", name, g, want)
		}
		if (opts.hold != 0) != isBatch(name) {
			t.Errorf("%s: holds %v", name, opts.hold)
		}
		opts.hold = 0
		if want := (startOptions{flags: windows.CREATE_NEW_CONSOLE, show: windows.SW_SHOWNORMAL}); *opts != want {
			t.Errorf("%s: options %+v, want %+v", name, *opts, want)
		}
		if c := os.Getenv("ComSpec"); !strings.EqualFold(c, cmd) {
			t.Errorf("%s: ComSpec %q", name, c)
		}
	}
}

func TestStartProgramRefuses(t *testing.T) {
	t.Setenv("ComSpec", os.Getenv("ComSpec"))
	got, _ := holdProgram(t)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "d.cmd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "100%.cmd"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]error{
		"none.cmd": windows.ERROR_FILE_NOT_FOUND, "d.cmd": windows.ERROR_ACCESS_DENIED,
		"100%.cmd": batchError{}, "p.cmd.": winpath.ErrInexact, "p.exe ": winpath.ErrInexact,
	} {
		if err := StartProgram(filepath.Join(dir, "x")[:len(dir)+1]+name, "id"); !errors.Is(err, want) || len(*got) != 0 {
			t.Errorf("%q: %v, want %v, started %q", name, err, want, *got)
		}
	}
	for path, ok := range map[string]bool{
		`C:\a&b^c!\p.cmd`: true, `C:\100%\p.exe`: true, `C:\100%\p.com`: true,
		`C:\100%\p.cmd`: false, `C:\p%x%.BAT`: false, "C:\\a\"b\\p.cmd": false, "C:\\a\nb\\p.cmd": false,
	} {
		if err := CheckBatch(path); (err == nil) != ok {
			t.Errorf("CheckBatch(%q) = %v", path, err)
		}
	}
}

// Windows' own errors for programs that are none or not there.
func TestStartProgramFails(t *testing.T) {
	t.Setenv("ComSpec", os.Getenv("ComSpec"))
	noWindow(t)
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.exe")
	if err := os.WriteFile(bad, []byte("no program"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "d.exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]windows.Errno{
		"none.exe": windows.ERROR_FILE_NOT_FOUND, "bad.exe": windows.ERROR_EXE_MACHINE_TYPE_MISMATCH, "d.exe": windows.ERROR_ACCESS_DENIED,
	} {
		file := filepath.Join(dir, name)
		id := "id"
		if name == "bad.exe" {
			id = idAt(t, file)
		}
		if err := StartProgram(file, id); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", name, err, want)
		}
	}
}

// noWindow lets StartProgram really start, but without a window.
func noWindow(t *testing.T) {
	old := createProcess
	t.Cleanup(func() { createProcess = old })
	createProcess = func(app, line, dir string, o startOptions) error {
		return old(app, line, dir, startOptions{flags: windows.CREATE_NO_WINDOW, hold: o.hold})
	}
}

// cmd runs exactly the batch file, whatever is in its path; what the batch
// file runs through ComSpec is the cmd.exe of Windows too.
func TestStartProgramBatch(t *testing.T) {
	t.Setenv("ComSpec", `C:\none\cmd.exe`)
	t.Setenv("x", "expanded")
	noWindow(t)
	root := t.TempDir()
	for _, name := range []string{
		`plain`, `a b`, `a & b (1)`, `a&b`, `a^b`, `a!x!b`, `(a)`, `a,b;c=d`, `'a' @ {b}`, `ä ß €`,
	} {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(dir, name+".cmd")
		// Written under another name first: out.txt is there only complete.
		script := "@echo off\r\nfor /f %%i in ('echo ran') do echo %%i>out.tmp\r\nren out.tmp out.txt\r\n"
		if err := os.WriteFile(file, []byte(script), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := StartProgram(file, idAt(t, file)); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var out []byte
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			var err error
			if out, err = os.ReadFile(filepath.Join(dir, "out.txt")); err == nil {
				break
			}
		}
		if strings.TrimSpace(string(out)) != "ran" {
			t.Fatalf("%s: wrote %q", name, out)
		}
	}
	time.Sleep(200 * time.Millisecond) // cmd leaves the folders
}

// idAt is the HandleID of the file path.
func idAt(t *testing.T, path string) string {
	t.Helper()
	h, err := OpenFile(path, windows.FILE_READ_ATTRIBUTES)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	id := HandleID(h)
	if id == "" {
		t.Skip("no lasting IDs here")
	}
	return id
}

// programDir makes the folder dir with the programs p.exe and p.cmd.
func programDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"p.exe", "p.cmd"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Only the file asked about starts, not one that took its place since.
func TestStartProgramSwapped(t *testing.T) {
	t.Setenv("ComSpec", os.Getenv("ComSpec"))
	got, _ := holdProgram(t)
	for _, name := range []string{"p.exe", "p.cmd"} {
		for _, how := range []string{"folder", "junction", "junction to itself"} {
			root := t.TempDir()
			dir, evil := filepath.Join(root, "dir"), filepath.Join(root, "evil")
			programDir(t, dir)
			programDir(t, evil)
			file := filepath.Join(dir, name)
			id := idAt(t, file)
			if err := os.Rename(dir, dir+"2"); err != nil {
				t.Fatal(err)
			}
			switch how {
			case "folder":
				if err := os.Rename(evil, dir); err != nil {
					t.Fatal(err)
				}
			case "junction":
				junction(t, dir, evil)
			default: // the right file, but others may move the link
				junction(t, dir, dir+"2")
			}
			if err := StartProgram(file, id); !errors.Is(err, ErrOtherProgram) || len(*got) != 0 {
				t.Errorf("%s, %s: %v, started %q", name, how, err, *got)
			}
			if err := StartProgram(filepath.Join(dir+"2", name), id); err != nil || len(*got) != 1 {
				t.Errorf("%s at its new place: %v, started %q", name, err, *got)
			}
			*got = nil
		}
		dir := t.TempDir()
		programDir(t, dir)
		if err := StartProgram(filepath.Join(dir, name), ""); !errors.Is(err, ErrOtherProgram) || len(*got) != 0 {
			t.Errorf("%s without an ID: %v, started %q", name, err, *got)
		}
	}
}

// From the check until the program runs nobody can put another one there; one
// being written does not start.
func TestStartProgramHolds(t *testing.T) {
	t.Setenv("ComSpec", os.Getenv("ComSpec"))
	old := createProcess
	defer func() { createProcess = old }()
	up := filepath.Join(t.TempDir(), "up")
	dir := filepath.Join(up, "dir")
	programDir(t, dir)
	for _, name := range []string{"p.exe", "p.cmd"} {
		file := filepath.Join(dir, name)
		id := idAt(t, file)
		ran := false
		createProcess = func(string, string, string, startOptions) error {
			ran = true
			for _, p := range []string{file, dir, up} {
				if err := os.Rename(p, p+"2"); err == nil {
					t.Errorf("%s: %s was renamed", name, p)
					os.Rename(p+"2", p)
				}
			}
			if f, err := os.OpenFile(file, os.O_WRONLY, 0); err == nil {
				f.Close()
				t.Errorf("%s: open for writing", name)
			}
			return nil
		}
		if err := StartProgram(file, id); err != nil || !ran {
			t.Errorf("%s: %v, ran %v", name, err, ran)
		}
		f, err := os.OpenFile(file, os.O_WRONLY, 0)
		if err != nil {
			t.Fatalf("%s is still held: %v", name, err)
		}
		ran = false
		if err := StartProgram(file, id); !errors.Is(err, windows.ERROR_SHARING_VIOLATION) || ran {
			t.Errorf("%s being written: %v, ran %v", name, err, ran)
		}
		f.Close()
	}
	if err := os.Rename(up, up+"2"); err != nil {
		t.Errorf("still held: %v", err)
	}
}

// A running batch file keeps its folder in place also after it left it, but not
// for the programs it started, and it may delete itself.
func TestStartProgramBatchHolds(t *testing.T) {
	t.Setenv("ComSpec", os.Getenv("ComSpec"))
	noWindow(t)
	root := t.TempDir()
	dir, out := filepath.Join(root, "dir"), filepath.Join(root, "out")
	for _, d := range []string{dir, out} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	wait := func(what string, f func() bool) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); !f(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("no " + what)
			}
		}
	}
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
	in := func(name string) string { return filepath.Join(out, name) }
	file := filepath.Join(dir, "p.cmd")
	// The ping started last outlives the batch file.
	script := "@echo off\r\ncd /d \"" + out + "\"\r\necho x>left\r\n:wait\r\nif not exist go ping -n 2 127.0.0.1 >nul & goto wait\r\n" +
		"start \"\" /b ping -n 6 127.0.0.1 >nul\r\necho x>ended\r\n"
	if err := os.WriteFile(file, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := StartProgram(file, idAt(t, file)); err != nil {
		t.Fatal(err)
	}
	wait("start", func() bool { return exists(in("left")) })
	time.Sleep(300 * time.Millisecond) // cmd is in the loop, the file closed between the lines
	for range 20 {
		if err := os.Rename(dir, dir+"2"); err == nil {
			os.Rename(dir+"2", dir)
			t.Error("the folder of a running batch file was renamed")
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	os.WriteFile(in("go"), nil, 0o644)
	wait("end", func() bool { return exists(in("ended")) })
	ended := time.Now()
	wait("release", func() bool { return os.Rename(dir, dir+"2") == nil })
	if d := time.Since(ended); d > 3*time.Second {
		t.Errorf("held for %v by a program it started", d)
	}

	self := filepath.Join(root, "self.cmd")
	if err := os.WriteFile(self, []byte("@del \"%~f0\"\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := StartProgram(self, idAt(t, self)); err != nil {
		t.Fatal(err)
	}
	wait("deletion of itself", func() bool { return !exists(self) })
	time.Sleep(5 * time.Second) // the last ping leaves the folder
}
