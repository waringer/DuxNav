package ui

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// runCall is one start of a program by Run.
type runCall struct {
	file  string
	args  []string
	dir   string
	admin bool
	// direct: started without the shell (DIRECT)
	direct bool
}

// holdRun replaces runProgram: it records the starts and returns what
// result gives (nil: success).
func holdRun(t *testing.T, result func() error) (calls func() []runCall) {
	t.Helper()
	var mu sync.Mutex
	var got []runCall
	old := runProgram
	t.Cleanup(func() { runProgram = old })
	runProgram = func(file string, args []string, dir string, admin, direct bool, _ uintptr) error {
		mu.Lock()
		got = append(got, runCall{file, slices.Clone(args), dir, admin, direct})
		mu.Unlock()
		if result != nil {
			return result()
		}
		return nil
	}
	return func() []runCall {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(got)
	}
}

// runDriver is a driver on a folder with the files names.
func runDriver(t *testing.T, names ...string) (*uiDriver, string) {
	t.Helper()
	root := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(root, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	return d, root
}

// TestRunCommand: Run passes the program, the parameters one by one, the
// working folder (default: the lister's) and ADMIN; relative paths with a
// folder part start at the lister, a bare name stays.
func TestRunCommand(t *testing.T) {
	d, root := runDriver(t, "a b.txt", "c.txt")
	calls := holdRun(t, nil)
	run := func(line string) runCall {
		t.Helper()
		n := len(calls())
		d.runReported(line)
		d.waitFor(line, func() bool { return len(calls()) == n+1 })
		if d.u.dlg.IsOpen() {
			t.Fatalf("%s: dialog %q", line, d.u.dlg.Text)
		}
		return calls()[n]
	}
	same := func(a, b []string) bool { return slices.Equal(a, b) || len(a) == 0 && len(b) == 0 }

	c := run(`Run PATH=x.exe a "b c"`)
	if c.file != "x.exe" || !same(c.args, []string{"a", "b c"}) || !app.SamePath(c.dir, root) || c.admin {
		t.Fatalf("plain: %+v", c)
	}
	c = run(`Run PATH=tools\x.exe DIR=sub ADMIN`)
	if !app.SamePath(c.file, filepath.Join(root, "tools", "x.exe")) || !app.SamePath(c.dir, filepath.Join(root, "sub")) || !c.admin || len(c.args) != 0 {
		t.Fatalf("relative: %+v", c)
	}
	abs := filepath.Join(root, "sub")
	c = run(`Run PATH=%WINDIR%\notepad.exe DIR=` + command.Quote(abs))
	if want := filepath.Join(os.Getenv("WINDIR"), "notepad.exe"); os.Getenv("WINDIR") != "" && !strings.EqualFold(c.file, want) || !app.SamePath(c.dir, abs) {
		t.Fatalf("variable: %+v", c)
	}

	l := d.u.lister()
	l.SelectAll()
	d.frame()
	c = run("Run PATH=x.exe -n {selpaths}")
	want := []string{"-n"}
	for i := range l.Len() {
		if l.IsSelected(i) {
			want = append(want, l.Join(l.Entry(i).Name))
		}
	}
	if !same(c.args, want) || len(want) != 4 {
		t.Fatalf("{selpaths}: %q, want %q", c.args, want)
	}

	l.Navigate(app.ThisPC)
	d.settle()
	c = run("Run PATH=x.exe")
	if c.dir != "" || c.file != "x.exe" || c.direct {
		t.Fatalf("This PC: %+v", c)
	}

	// DIRECT reaches the start, parameters like -d stay parameters
	l.Navigate(root)
	d.settle()
	c = run(`Run PATH=wt.exe DIRECT "-d" {source}`)
	if !c.direct || c.admin || c.file != "wt.exe" || !same(c.args, []string{"-d", root}) || !app.SamePath(c.dir, root) {
		t.Fatalf("DIRECT: %+v", c)
	}
}

// TestRunErrors: PATH is required (also in keymap.json); a declined UAC
// prompt shows nothing, another error a dialog.
func TestRunErrors(t *testing.T) {
	if err := commands.Validate("Run notepad.exe"); err == nil {
		t.Fatal("Run without PATH validates")
	}
	if err := commands.Validate("Run PATH=notepad.exe {selpaths} DIR={source} ADMIN"); err != nil {
		t.Fatalf("valid line: %v", err)
	}
	if err := commands.Validate("Run PATH=wt.exe DIRECT -d {source}"); err != nil {
		t.Fatalf("DIRECT line: %v", err)
	}
	if err := commands.Validate("Run PATH=wt.exe DIRECT ADMIN"); err == nil {
		t.Fatal("DIRECT with ADMIN validates")
	}
	d, _ := runDriver(t)
	var fail error
	calls := holdRun(t, func() error { return fail })
	fail = platform.ErrDeclined
	d.runReported("Run PATH=x.exe ADMIN")
	d.waitFor("declined", func() bool { return len(calls()) == 1 })
	d.settle()
	if d.tq().IsOpen() {
		t.Fatalf("declined: dialog %q", d.tq().Text)
	}
	fail = errors.New("not found")
	d.runReported("Run PATH=nope.exe")
	d.waitFor("error dialog", func() bool { return d.tq().IsOpen() })
	if !strings.Contains(d.tq().Text, "Run: nope.exe: not found") {
		t.Fatalf("dialog %q", d.tq().Text)
	}
	d.key(key.NameEscape, 0)
}

// TestRunInexact: the dialog for a refused start (a name that ends with a
// dot) names the program once and a refused working folder besides it.
func TestRunInexact(t *testing.T) {
	d, root := runDriver(t, "a.txt", "b.txt")
	d.setRunEachAsk(0)
	var fail error // set before each line runs
	holdRun(t, func() error { return fail })
	prog, dir := filepath.Join(root, "foo.", "x.exe"), filepath.Join(root, "foo.")
	d.selectFiles("a.txt", "b.txt")
	for _, c := range []struct {
		line, op, path, want string
	}{
		{"Run PATH=" + command.Quote(prog), "start", prog, "Run: start " + prog + ": " + winpath.ErrInexact.Error()},
		{"Run PATH=x.exe DIR=" + command.Quote(dir), "start in", dir, "Run: x.exe: start in " + dir + ": " + winpath.ErrInexact.Error()},
		{"Run EACH PATH=" + command.Quote(prog) + " {file}", "start", prog, "Run: start " + prog + ": " + winpath.ErrInexact.Error() + " (0 of 2 started)"},
	} {
		fail = &fs.PathError{Op: c.op, Path: c.path, Err: winpath.ErrInexact}
		d.runReported(c.line)
		d.waitFor("error dialog", func() bool { return d.tq().IsOpen() })
		if _, got, _ := strings.Cut(d.tq().Text, "\n"); got != c.want {
			t.Errorf("%s: dialog %q, want %q", c.line, got, c.want)
		}
		d.key(key.NameEscape, 0)
		d.settle()
	}
}

// TestRunUIThread: the program starts in the background, not on the UI
// thread (it may block, e.g. on a network path).
func TestRunUIThread(t *testing.T) {
	d, _ := runDriver(t)
	release := make(chan struct{})
	var blocked atomic.Bool
	calls := holdRun(t, func() error {
		select {
		case <-release:
		case <-time.After(2 * time.Second):
			blocked.Store(true) // only if nothing released it: called synchronously
		}
		return nil
	})
	d.runReported("Run PATH=x.exe")
	close(release)
	d.waitFor("start", func() bool { return len(calls()) >= 1 })
	d.settle()
	if blocked.Load() {
		t.Fatal("Run started the program on the UI thread")
	}
}

// TestPathCompletesFiles: PATH of Open and Run suggests files too, DIR of
// Run folders only.
func TestPathCompletesFiles(t *testing.T) {
	for _, c := range []struct {
		line  string
		files bool
	}{
		{"Open PATH=", true},
		{"Open ", true},
		{"Run PATH=", true},
		{"Run PATH=x.exe DIR=", false},
	} {
		q := commands.Complete(c.line, len(c.line)).Path
		if q == nil || q.Files != c.files {
			t.Errorf("%q: path query %+v, want files %v", c.line, q, c.files)
		}
	}
}

// selectFiles selects names in the active lister.
func (d *uiDriver) selectFiles(names ...string) {
	d.t.Helper()
	set := map[string]bool{}
	for _, n := range names {
		set[n] = true
	}
	if n := d.u.lister().SelectNames(set); n != len(names) {
		d.t.Fatalf("selected %d of %q", n, names)
	}
	d.frame()
}

// setRunEachAsk sets lister.runEachAsk for the test.
func (d *uiDriver) setRunEachAsk(n int) { d.u.settings.Lister.RunEachAsk = &n }

// TestRunEach: EACH starts once per item with the placeholders of that
// item, in the order of the list; the first error stops the rest and
// tells how many started; a declined UAC prompt stops silently.
func TestRunEach(t *testing.T) {
	d, root := runDriver(t, "a.txt", "b.txt", "c.txt")
	d.setRunEachAsk(0)
	// result is set before each line runs (its starts run later in a
	// goroutine).
	result := func() error { return nil }
	calls := holdRun(t, func() error { return result() })
	d.selectFiles("a.txt", "b.txt", "c.txt")

	d.runReported("Run EACH PATH=x.exe {file} {selpaths} DIR={dir}")
	d.waitFor("three starts", func() bool { return len(calls()) == 3 })
	for i, name := range []string{"a.txt", "b.txt", "c.txt"} {
		c, full := calls()[i], filepath.Join(root, name)
		if !slices.Equal(c.args, []string{full, full}) || !app.SamePath(c.dir, root) {
			t.Errorf("start %d: %+v", i, c)
		}
	}
	if d.tq().IsOpen() {
		t.Fatalf("dialog %q", d.tq().Text)
	}

	for _, c := range []struct {
		err    error
		dialog string
	}{
		{errors.New("broken"), "Run: x.exe: broken (1 of 3 started)"},
		{platform.ErrDeclined, ""},
	} {
		before, k := len(calls()), 0
		result = func() error {
			if k++; k == 2 {
				return c.err
			}
			return nil
		}
		d.runReported("Run EACH PATH=x.exe {file}")
		d.waitFor("second start", func() bool { return len(calls()) >= before+2 })
		d.settle()
		if c.dialog != "" {
			d.waitFor("error dialog", func() bool { return d.tq().IsOpen() })
		}
		if got := len(calls()) - before; got != 2 {
			t.Errorf("%v: %d starts", c.err, got)
		}
		if d.tq().IsOpen() != (c.dialog != "") || c.dialog != "" && !strings.Contains(d.tq().Text, c.dialog) {
			t.Errorf("%v: dialog %v %q", c.err, d.tq().IsOpen(), d.tq().Text)
		}
		if d.tq().IsOpen() {
			d.key(key.NameEscape, 0)
		}
	}
}

// TestRunEachAsk: from the number of items of lister.runEachAsk on, Run
// EACH asks first: Cancel starts nothing, Start all; 0 never asks, without
// EACH it never asks.
func TestRunEachAsk(t *testing.T) {
	d, _ := runDriver(t, "a.txt", "b.txt", "c.txt")
	calls := holdRun(t, nil)
	d.selectFiles("a.txt", "b.txt", "c.txt")

	d.setRunEachAsk(2)
	d.runReported("Run EACH PATH=x.exe {file}")
	if !d.tq().IsOpen() || !strings.Contains(d.tq().Text, "Start x.exe for 3 files?") {
		t.Fatalf("no question: %v %q", d.tq().IsOpen(), d.tq().Text)
	}
	d.key(key.NameEscape, 0)
	d.settle()
	if len(calls()) != 0 || d.tq().IsOpen() {
		t.Fatalf("Cancel: %d starts, dialog %v", len(calls()), d.tq().IsOpen())
	}
	d.runReported("Run EACH PATH=x.exe {file}")
	d.key(key.NameReturn, 0)
	d.waitFor("Start", func() bool { return len(calls()) == 3 })

	d.runReported("Run PATH=x.exe {selpaths}")
	d.waitFor("without EACH", func() bool { return len(calls()) == 4 })
	if d.tq().IsOpen() {
		t.Fatalf("without EACH: dialog %q", d.tq().Text)
	}

	d.setRunEachAsk(0)
	d.runReported("Run EACH PATH=x.exe {file}")
	d.waitFor("never ask", func() bool { return len(calls()) == 7 })
	if d.tq().IsOpen() {
		t.Fatalf("0: dialog %q", d.tq().Text)
	}
}

// TestRunEachSetting: lister.runEachAsk defaults to 10; the panel offers
// never, the steps and a value of the file.
func TestRunEachSetting(t *testing.T) {
	var s app.Settings
	if got := s.Lister.RunEachAskFrom(); got != 10 {
		t.Fatalf("default %d", got)
	}
	values, labels := runEachAskOptions(&s)
	if !slices.Equal(values, []string{"0", "2", "5", "10", "25", "100"}) || labels[0] != "Never" {
		t.Fatalf("options %q %q", values, labels)
	}
	seven := 7
	s.Lister.RunEachAsk = &seven
	values, labels = runEachAskOptions(&s)
	if values[len(values)-1] != "7" || labels[len(labels)-1] != "From 7 files (settings.json)" {
		t.Fatalf("file value: %q %q", values, labels)
	}
	var def settingDef
	for _, d := range settingDefs {
		if d.path == "lister.runEachAsk" {
			def = d
		}
	}
	if def.jsonValue == nil || def.jsonValue("25") != 25 {
		t.Fatal("not saved as a number")
	}
	def.set(&s, "0")
	if s.Lister.RunEachAskFrom() != 0 || def.get(&s) != "0" {
		t.Fatalf("never: %v", s.Lister.RunEachAsk)
	}
}
