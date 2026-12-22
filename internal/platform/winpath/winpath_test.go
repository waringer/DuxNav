package winpath

import (
	"errors"
	"runtime"
	"testing"
)

func TestExact(t *testing.T) {
	windows := runtime.GOOS == "windows"
	for _, c := range [][2]string{ // want "": unchanged
		{`C:\a\foo.`, `\\?\C:\a\foo.`},
		{`C:\a\foo `, `\\?\C:\a\foo `},
		{`C:\a\foo.\b.txt`, `\\?\C:\a\foo.\b.txt`},
		{`C:/a/foo./b`, `\\?\C:\a\foo.\b`},
		{`C:\a\...`, `\\?\C:\a\...`},
		{`\\srv\share\foo.`, `\\?\UNC\srv\share\foo.`},
		{`C:\a\foo`, ``},
		{`C:\a.b\.git\x y`, ``},
		{`C:\a\.`, ``},
		{`C:\a\..\b`, ``},
		{`C:\`, ``},
		{`C:`, ``},
		{`\\srv\share\foo`, ``},
		{`\\srv`, ``},
		{`\\?\C:\a\foo.`, ``},
		{`\\.\pipe\x.`, ``},
		{`foo.`, ``},
		{`https://example.com/foo.`, ``},
		{`::{645FF040-5081-101B-9F08-00AA002F954E}`, ``},
		{``, ``},
	} {
		want := c[1]
		if want == "" || !windows {
			want = c[0]
		}
		if got := Exact(c[0]); got != want {
			t.Errorf("Exact(%q) = %q, want %q", c[0], got, want)
		}
	}
	for p, want := range map[string]bool{`C:\a\foo.`: true, `\\?\C:\a\foo.`: true, `\\?\UNC\srv\share\foo `: true, `C:\a\foo`: false} {
		if err := Check("test", p); errors.Is(err, ErrInexact) != (want && windows) {
			t.Errorf("Check(%q) = %v", p, err)
		}
	}
}

func TestLoose(t *testing.T) {
	if runtime.GOOS != "windows" {
		if got := Loose("/a/b. "); got != "/a/b." {
			t.Errorf("Loose = %q", got)
		}
		return
	}
	for in, want := range map[string]string{
		`C:\a\foo.`:         `C:\a\foo`,
		`C:\a\foo . `:       `C:\a\foo`,
		`C:\a.\b \c.txt. `:  `C:\a\b \c.txt`,
		`\\srv\share\foo. `: `\\srv\share\foo`,
		`C:\a\foo`:          `C:\a\foo`,
		`C:\`:               `C:\`,
		`\\?\C:\a\foo.`:     `\\?\C:\a\foo.`,
		`foo.`:              `foo.`,
	} {
		if got := Loose(in); got != want {
			t.Errorf("Loose(%q) = %q, want %q", in, got, want)
		}
	}
}
