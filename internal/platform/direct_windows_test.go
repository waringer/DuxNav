package platform

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

type started struct{ app, line, dir string }

// holdDirect keeps programs from starting without the shell and returns
// what would have; .txt files have the program C:\e\n.exe, .scr files are
// programs, others have none. fail is what starting returns.
func holdDirect(t *testing.T, fail error) *[]started {
	t.Helper()
	var got []started
	oldCreate, oldCommand := createProcess, commandOf
	t.Cleanup(func() {
		createProcess, commandOf = oldCreate, oldCommand
		SetStartDirect(false)
	})
	createProcess = func(app, line, dir string, _ startOptions) error {
		got = append(got, started{app, line, dir})
		return fail
	}
	commandOf = func(ext string) (string, string) {
		switch ext {
		case ".txt":
			return `C:\e\n.exe`, `"C:\e\n.exe" "%1"`
		case ".scr":
			return "%1", `"%1" /S`
		}
		return "", ""
	}
	return &got
}

// inexactDir returns a folder with the empty files names (in folders), its
// path and its exact form, both without a separator at the end.
func inexactDir(t *testing.T, names ...string) (dir, long string) {
	t.Helper()
	dir = t.TempDir()
	long = `\\?\` + dir
	t.Cleanup(func() { os.RemoveAll(long) }) // TempDir cannot remove these names
	for _, n := range names {
		p := long + `\` + n
		if err := os.MkdirAll(p[:strings.LastIndex(p, `\`)], 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, long
}

// Every way to open or start "foo." asks the setting: off, nothing starts
// and the reason names the way out; on, the program starts with the exact
// path, in a folder Windows can use.
func TestStartDirect(t *testing.T) {
	names := []string{`bar.txt.`, `foo.\p.exe`, `foo.\in\a.txt`, `p.exe.`, `s.scr `, `x.cmd.`, `none.`, `z.zzz.`}
	dir, long := inexactDir(t, names...)
	got := holdDirect(t, nil)
	p := func(n string) string { return dir + `\` + n }
	open := func(n string) func() error { return func() error { return Open(p(n)) } }
	for _, c := range []struct {
		name  string
		start func() error
		want  started
		err   string // with the setting on
	}{
		{"open a document", open(`bar.txt.`), started{`C:\e\n.exe`, `"C:\e\n.exe" "` + long + `\bar.txt."`, `C:\e`}, ""},
		{"open a document in foo.", open(`foo.\in\a.txt`), started{`C:\e\n.exe`, `"C:\e\n.exe" "` + long + `\foo.\in\a.txt"`, `C:\e`}, ""},
		{"open a program", open(`foo.\p.exe`), started{long + `\foo.\p.exe`, `"` + long + `\foo.\p.exe"`, dir}, ""},
		{"open a screen saver", open(`s.scr `), started{long + `\s.scr `, `"` + long + `\s.scr " /S`, dir}, ""},
		{"Run", func() error { return Run(p(`p.exe.`), []string{"a b"}, `C:\w`, false, 0) },
			started{long + `\p.exe.`, `"` + long + `\p.exe." "a b"`, `C:\w`}, ""},
		{"Run a document", func() error { return Run(p(`bar.txt.`), []string{"-r"}, `C:\w`, false, 0) },
			started{`C:\e\n.exe`, `"C:\e\n.exe" "` + long + `\bar.txt."`, `C:\w`}, ""},
		{"RunParams", func() error { return RunParams(p(`p.exe.`), `/x "y"`, "", false, 0) },
			started{long + `\p.exe.`, `"` + long + `\p.exe." /x "y"`, dir}, ""},
		{"Start", func() error { return Start(p(`p.exe.`), []string{"a"}, `C:\w`) },
			started{long + `\p.exe.`, `"` + long + `\p.exe." a`, `C:\w`}, ""},
		{"admin", func() error { return Run(p(`p.exe.`), nil, "", true, 0) }, started{}, whyAdmin.Error()},
		{"working folder", func() error { return Run(p(`p.exe.`), nil, p(`foo.`), false, 0) }, started{}, whyFolder.Error()},
		{"batch", open(`x.cmd.`), started{}, whyBatch.Error()},
		{"folder", open(`foo.`), started{}, whyDir.Error()},
		{"no extension", open(`none.`), started{}, "without an extension"},
		{"no program", open(`z.zzz.`), started{}, ".zzz files"},
	} {
		SetStartDirect(false)
		*got = nil
		err := c.start()
		if !errors.Is(err, winpath.ErrInexact) || len(*got) != 0 || !strings.Contains(err.Error(), whyOff.Error()) {
			t.Errorf("%s, off: %v, started %q", c.name, err, *got)
		}
		SetStartDirect(true)
		*got = nil
		err = c.start()
		if c.err != "" {
			if !errors.Is(err, winpath.ErrInexact) || len(*got) != 0 || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: %v, started %q", c.name, err, *got)
			}
			continue
		}
		if err != nil || len(*got) != 1 || (*got)[0] != c.want {
			t.Errorf("%s: %v\n got %q\nwant %q", c.name, err, *got, c.want)
		}
	}
	// Gone: not found, whatever there is without the dot.
	if err := Open(p(`p.exe..`)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
}

// Windows' own error comes back with the program as people write it.
func TestStartDirectError(t *testing.T) {
	dir, _ := inexactDir(t, `p.exe.`)
	holdDirect(t, windows.ERROR_ELEVATION_REQUIRED)
	SetStartDirect(true)
	err := Open(dir + `\p.exe.`)
	if !errors.Is(err, windows.ERROR_ELEVATION_REQUIRED) || strings.Contains(err.Error(), `\\?\`) || !strings.Contains(err.Error(), dir) {
		t.Errorf("%v", err)
	}
}

// PassPaths: a parameter that is an existing "foo." is refused or passed in
// the exact form; texts and other paths stay.
func TestPassPaths(t *testing.T) {
	dir, long := inexactDir(t, `foo.`, `ok`)
	t.Cleanup(func() { SetStartDirect(false) })
	args := []string{"Hello.", dir + `\gone.`, dir + `\ok`, long + `\foo.`, "-x " + dir + `\foo.`}
	for _, on := range []bool{false, true} {
		SetStartDirect(on)
		if got, err := PassPaths(args); err != nil || strings.Join(got, "|") != strings.Join(args, "|") {
			t.Errorf("%v: %q, %v", on, got, err)
		}
	}
	args = []string{"a", dir + `\foo.`}
	if got, err := PassPaths(args); err != nil || got[0] != "a" || got[1] != long+`\foo.` || args[1] != dir+`\foo.` {
		t.Errorf("on: %q, %v (given %q)", got, err, args)
	}
	SetStartDirect(false)
	if _, err := PassPaths(args); !errors.Is(err, winpath.ErrInexact) || !strings.Contains(err.Error(), whyOff.Error()) {
		t.Errorf("off: %v", err)
	}
	for name, start := range map[string]func() error{
		"Run":   func() error { return Run(dir+`\none.exe`, args, dir, false, 0) },
		"Start": func() error { return Start(dir+`\none.exe`, args, dir) },
	} {
		if err := start(); !errors.Is(err, winpath.ErrInexact) {
			t.Errorf("%s with foo.: %v", name, err)
		}
	}
}

func TestStartDir(t *testing.T) {
	for in, want := range map[string]string{
		`C:\a\p.exe`: `C:\a`, `C:\a\foo.\p.exe`: `C:\a`, `C:\a\foo.\b\p.exe`: `C:\a`, `C:\foo \p.exe`: `C:\`,
	} {
		if got := StartDir(in); got != want {
			t.Errorf("StartDir(%q) = %q, want %q", in, got, want)
		}
	}
}

// commandOf asks Windows; what is there depends on the machine, but not
// that .exe files are their own program and unknown types have none.
func TestCommandOf(t *testing.T) {
	if _, c := commandOf(".exe"); !strings.HasPrefix(c, `"%1"`) {
		t.Errorf(".exe: %q", c)
	}
	for _, ext := range []string{"", ".duxnav-unknown"} {
		if e, c := commandOf(ext); e != "" || c != "" {
			t.Errorf("%q: %q, %q", ext, e, c)
		}
	}
}

// Run and Open look into a shortcut: an inexact target or working folder in
// it never gets to the shell. The shortcuts do not exist (they cannot be
// made), so that nothing can start by mistake.
func TestStartShortcut(t *testing.T) {
	dir, long := inexactDir(t, `p.exe.`, `foo.\in`, `ok.exe`)
	got := holdDirect(t, nil)
	t.Cleanup(func() { readShortcut = ReadLink })
	lnk := dir + `\none.lnk`
	target := Link{Target: dir + `\p.exe.`, Args: `/l "x y"`, Dir: `C:\l`}
	noDir := Link{Target: dir + `\p.exe.`}
	admin := Link{Target: dir + `\p.exe.`, Admin: true}
	badDir := Link{Target: dir + `\ok.exe`, Dir: dir + `\foo.`}
	run := func(file, dir string, admin bool) func() error {
		return func() error { return Run(file, []string{"a b"}, dir, admin, 0) }
	}
	for _, c := range []struct {
		name     string
		link     Link
		start    func() error
		want     started
		off, err string // the reason with the setting off, and on
	}{
		{"Run", target, run(lnk, `C:\w`, false), started{long + `\p.exe.`, `"` + long + `\p.exe." /l "x y" "a b"`, `C:\l`}, whyOff.Error(), ""},
		{"Run, no folder in it", noDir, run(lnk, `C:\w`, false), started{long + `\p.exe.`, `"` + long + `\p.exe." "a b"`, `C:\w`}, whyOff.Error(), ""},
		{"Run, bare name", noDir, run("none.lnk", dir, false), started{long + `\p.exe.`, `"` + long + `\p.exe." "a b"`, dir}, whyOff.Error(), ""},
		{"RunParams", target, func() error { return RunParams(lnk, "", "", false, 0) }, started{long + `\p.exe.`, `"` + long + `\p.exe." /l "x y"`, `C:\l`}, whyOff.Error(), ""},
		{"Open", target, func() error { return Open(lnk) }, started{long + `\p.exe.`, `"` + long + `\p.exe." /l "x y"`, `C:\l`}, whyOff.Error(), ""},
		{"ADMIN", target, run(lnk, `C:\w`, true), started{}, whyOff.Error(), whyAdmin.Error()},
		{"admin in it", admin, run(lnk, `C:\w`, false), started{}, whyOff.Error(), whyAdmin.Error()},
		{"folder in it", badDir, run(lnk, `C:\w`, false), started{}, whyFolder.Error(), whyFolder.Error()},
	} {
		readShortcut = func(p string) (Link, error) {
			if p != lnk {
				t.Errorf("%s: read %q", c.name, p)
			}
			return c.link, nil
		}
		for _, on := range []bool{false, true} {
			SetStartDirect(on)
			*got = nil
			why := c.off
			if on {
				why = c.err
			}
			err := c.start()
			if why != "" {
				if !errors.Is(err, winpath.ErrInexact) || len(*got) != 0 || !strings.Contains(err.Error(), why) {
					t.Errorf("%s, %v: %v, started %q", c.name, on, err, *got)
				}
			} else if err != nil || len(*got) != 1 || (*got)[0] != c.want {
				t.Errorf("%s: %v\n got %q\nwant %q", c.name, err, *got, c.want)
			}
		}
	}
	// No shortcut: not even looked at.
	readShortcut = func(p string) (Link, error) { t.Errorf("read %q", p); return target, nil }
	for _, f := range []string{dir + `\ok.exe`, "https://x/y.lnk", `sub\y.lnk`} {
		if done, err := startShortcut(f, "", dir, false); done || err != nil {
			t.Errorf("%s: done %v, %v", f, done, err)
		}
	}
}

// A shortcut to an ordinary target is one for the shell.
func TestStartShortcutOrdinary(t *testing.T) {
	dir, _ := inexactDir(t, `ok.txt`)
	lnk := filepath.Join(dir, "l.lnk")
	if err := CreateLink(context.Background(), lnk, dir+`\ok.txt`); err != nil {
		t.Fatal(err)
	}
	if done, err := startShortcut(lnk, "", "", false); done || err != nil {
		t.Errorf("done %v, %v", done, err)
	}
}

// A bare name like "l.lnk." is the entry of that name in the working folder,
// never one for the shell, which would start l.lnk.
func TestStartShortcutInexactName(t *testing.T) {
	t.Cleanup(func() { SetStartDirect(false) })
	old := readShortcut
	t.Cleanup(func() { readShortcut = old })
	readShortcut = func(p string) (Link, error) { return Link{Target: `C:\w\ok.txt`}, nil }
	dir, _ := inexactDir(t, `ok.txt`)
	for _, name := range []string{"l.lnk.", "l.lnk "} {
		SetStartDirect(false)
		if done, err := startShortcut(name, "", dir, false); !done || err == nil || !strings.Contains(err.Error(), whyOff.Error()) {
			t.Errorf("%q: done %v, %v", name, done, err)
		}
		SetStartDirect(true)
		if done, err := startShortcut(name, "", dir, true); !done || err == nil || !strings.Contains(err.Error(), whyAdmin.Error()) {
			t.Errorf("%q as admin: done %v, %v", name, done, err)
		}
		if done, err := startShortcut(name, "", dir, false); !done || !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%q, directly: done %v, %v", name, done, err)
		}
	}
}

// TestDirectReasonsGerman: why a program is not started is shown in the
// language of the interface, naming the setting as it is called there; the
// error itself stays English for the log.
func TestDirectReasonsGerman(t *testing.T) {
	t.Cleanup(func() { i18n.Use(nil); SetStartDirect(false) })
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	i18n.Use(c)
	setting := i18n.T("Start directly")
	for _, x := range []struct {
		name   string
		direct bool
		want   string
	}{
		{"x.txt.", false, "erlaube „" + setting + "“"},
		{"x.cmd.", true, "eine Batchdatei kann nicht ohne die Shell gestartet werden"},
		{"none.", true, "für eine Datei ohne Endung gibt es kein Programm"},
		{"z.zzz.", true, "für .zzz-Dateien ist kein Programm bekannt"},
	} {
		holdDirect(t, nil)
		SetStartDirect(x.direct)
		dir, _ := inexactDir(t, x.name)
		err := Open(dir + `\` + x.name)
		got := i18n.ErrText(err)
		if !errors.Is(err, winpath.ErrInexact) || !strings.Contains(got, x.want) || !strings.Contains(got, "die Windows-Shell") {
			t.Errorf("%s: %q", x.name, got)
		}
		if s := err.Error(); !strings.Contains(s, "the Windows shell cannot address") || strings.Contains(s, setting) {
			t.Errorf("%s: the log says %q", x.name, s)
		}
	}
}
