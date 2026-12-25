package platform

import (
	"errors"
	"path/filepath"
	"testing"
)

// The path stays one parameter; what the command says is kept if it does
// that already or the path has no spaces.
func TestQuoteFile(t *testing.T) {
	spaced, plain := filepath.FromSlash("X:/a b/c d.txt"), filepath.FromSlash("X:/ab/cd.txt")
	for _, c := range []struct{ tmpl, spaced string }{ // "": refused
		{`"%1"`, `"%1"`},
		{`%1`, `"%1"`},
		{`/p %1`, `/p "%1"`},
		{`%1 /p`, `"%1" /p`},
		{"/a\t%L\t/p", "/a\t\"%L\"\t/p"},
		{`%V %0 %u`, `"%V" "%0" "%u"`},
		{`/l:"%1"`, `/l:"%1"`},
		{`"/l:%1"`, `"/l:%1"`},
		{`/l:%1`, ``},
		{`x,%1`, ``},
		{`%1,x`, ``},
		{`"x"%1`, ``},
		{`\"%1\"`, ``},
		{`"\"%1\""`, `"\"%1\""`},
		{`"a" %1`, `"a" "%1"`},
		{`"x\\" %1`, `"x\\" "%1"`},
		{`%w`, `"%w"`},
		{`"%W" "%1"`, `"%W" "%1"`},
		{`/d:%W`, ``},
		{`/x`, `/x`},
		{``, ``},
		{`"%1" %*`, `"%1" %*`},
		{`100%% %2 %q %1`, `100%% %2 %q "%1"`},
		{`50%`, `50%`},
	} {
		got, err := quoteFile(c.tmpl, spaced)
		if refuse := c.spaced == "" && c.tmpl != ""; got != c.spaced || errors.Is(err, errLoosePath) != refuse {
			t.Errorf("%s: %s, %v, want %q", c.tmpl, got, err, c.spaced)
		}
		if got, err := quoteFile(c.tmpl, plain); got != c.tmpl || err != nil {
			t.Errorf("%s without spaces: %s, %v", c.tmpl, got, err)
		}
	}
}

func TestRunsFiles(t *testing.T) {
	for name, want := range map[string]bool{
		"WScript.exe": true, "regedit.EXE": true, "python3.12.exe": true, "pythonw.exe": true, "AutoHotkey64.exe": true, "cmd": true,
		"notepad++.exe": false, "powershell_ise.exe": false, "pyramid.exe": false, "cmder.exe": false, "": false,
	} {
		if RunsFiles(name) != want {
			t.Errorf("%q: %v", name, !want)
		}
	}
}

func TestExpandCommand(t *testing.T) {
	const f = `X:\foo\a b.txt`
	for _, c := range [][2]string{
		{`"C:\n.exe" "%1"`, `"C:\n.exe" "X:\foo\a b.txt"`},
		{`"C:\n.exe" "%1" %*`, `"C:\n.exe" "X:\foo\a b.txt" -p`},
		{`m.exe -- "%L"`, `m.exe -- "X:\foo\a b.txt"`},
		{`n.exe /x`, `n.exe /x "X:\foo\a b.txt"`},
		{`r.exe a.dll,Show %1`, `r.exe a.dll,Show X:\foo\a b.txt`},
		{`n.exe "%1" %2 100%% %q`, `n.exe "X:\foo\a b.txt"  100% %q`},
		{`n.exe "%1" 50%`, `n.exe "X:\foo\a b.txt" 50%`},
	} {
		if got := expandCommand(c[0], f, "-p"); got != c[1] {
			t.Errorf("%s\n got %s\nwant %s", c[0], got, c[1])
		}
	}
	if got := expandCommand(`n.exe "%1" %*`, f, ""); got != `n.exe "X:\foo\a b.txt"` {
		t.Errorf("without parameters: %s", got)
	}
}
