package platform

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// A path with spaces is one parameter as a program sees it, or there is no
// way to open the file.
func TestAdminOpenerOneParameter(t *testing.T) {
	holdDirect(t, nil)
	for _, c := range []struct {
		command, file, param string // param "": refused
	}{
		{`C:\w\NOTEPAD.EXE %1`, `C:\a b\c -d x.py`, `C:\a b\c -d x.py`},
		{`C:\w\NOTEPAD.EXE "%1"`, `C:\a b\x.py`, `C:\a b\x.py`},
		{`C:\w\NOTEPAD.EXE`, `C:\a b\x.py`, `C:\a b\x.py`},
		{`C:\w\NOTEPAD.EXE /l:"%1"`, `C:\a b\x.py`, `/l:C:\a b\x.py`},
		{`C:\w\NOTEPAD.EXE /l:%1`, `C:\a b\x.py`, ``},
		{`C:\w\NOTEPAD.EXE /l:%1`, `C:\ab\x.py`, `/l:C:\ab\x.py`},
		{`C:\w\NOTEPAD.EXE "%W" "%1"`, `C:\a b.py`, ``}, // "\\?\C:\" would not end there
	} {
		commandOf = func(string) (string, string) { return `C:\w\NOTEPAD.EXE`, c.command }
		_, params, err := AdminOpener(c.file)
		if c.param == "" {
			if !errors.Is(err, errLoosePath) || params != "" {
				t.Errorf("%s: %q, %v", c.command, params, err)
			}
			continue
		}
		args, err2 := windows.DecomposeCommandLine("n.exe " + params)
		if err != nil || err2 != nil || len(args) != 2 || args[1] != c.param {
			t.Errorf("%s: %q, %v, %v", c.command, args, err, err2)
		}
	}
}

func TestAdminOpener(t *testing.T) {
	holdDirect(t, nil)
	for _, c := range []struct{ exe, command, file, params string }{
		{`C:\e\n.exe`, `"C:\e\n.exe" "%1"`, `C:\a b\x.txt`, `"C:\a b\x.txt"`},
		{`C:\e f\n.exe`, `C:\e f\n.exe "%1"`, `C:\x.txt`, `"C:\x.txt"`},
		{`C:\my.exe dir\n.exe`, `C:\my.exe dir\n.exe "%1"`, `C:\x.txt`, `"C:\x.txt"`},
		{`C:\e\n.exe`, ` "C:\e\n.exe" "%1"`, `C:\x.txt`, `"C:\x.txt"`},
		{`C:\e\mpv.exe`, `mpv.exe -- "%L"`, `C:\x.txt`, `-- "C:\x.txt"`},
		{`C:\e\n.exe`, `C:\other way\n.EXE /l:"%1"`, `C:\x.txt`, `/l:"C:\x.txt"`},
		{`C:\e\n.exe`, `n "%1"`, `C:\x.txt`, `"C:\x.txt"`},
		{`C:\e\n.exe`, `"C:\e\n.exe" -File "%1" %*` + "\r\n", `C:\x.txt`, `-File "C:\x.txt"`},
		{`C:\e\n.exe`, `"C:\e\n.exe"`, `C:\x.txt`, `"C:\x.txt"`},
		{`C:\e\n.exe`, `"C:\e\n.exe" "%1"`, `C:\100%1 %L.txt`, `"C:\100%1 %L.txt"`},
	} {
		commandOf = func(string) (string, string) { return c.exe, c.command }
		exe, params, err := AdminOpener(c.file)
		if exe != c.exe || strings.TrimSpace(params) != c.params || err != nil {
			t.Errorf("%s: %q %q %v, want %q", c.command, exe, params, err, c.params)
		}
	}
	for _, c := range [][2]string{{"", ""}, {"%1", `"%1" /S`}, {`C:\w\p.dll`, `rundll32.exe C:\w\p.dll,F %1`}, {"n.exe", `n.exe "%1"`}} {
		commandOf = func(string) (string, string) { return c[0], c[1] }
		if exe, _, err := AdminOpener(`C:\x.txt`); err == nil || !strings.Contains(err.Error(), ".txt files") {
			t.Errorf("%q: %q, %v", c[1], exe, err)
		}
	}
	commandOf = func(string) (string, string) { return `C:\e\n.exe`, `n.exe "%1"` }
	if _, _, err := AdminOpener(`C:\x.txt.`); !errors.Is(err, winpath.ErrInexact) || !strings.Contains(err.Error(), whyAdmin.Error()) {
		t.Errorf("inexact: %v", err)
	}
}
