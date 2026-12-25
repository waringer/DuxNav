package testtemp

import (
	"path/filepath"
	"testing"
)

func TestPath(t *testing.T) {
	for win, slash := range map[string]string{
		`X:\r\sub dir\a.go`: "/X/r/sub dir/a.go",
		`X:\r`:              "/X/r",
		`X:\`:               "/X",
		`\\srv\share`:       `\\srv\share`,
		`a\b`:               `a\b`,
		"":                  "",
	} {
		if got := toPath(win, '/'); got != slash {
			t.Errorf("%q: %q, want %q", win, got, slash)
		}
		if got := toPath(win, '\\'); got != win {
			t.Errorf("%q on Windows: %q", win, got)
		}
	}
	if p := Path(`X:\r`); !filepath.IsAbs(p) {
		t.Errorf("%q is not absolute", p)
	}
}
