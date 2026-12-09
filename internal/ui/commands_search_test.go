package ui

import (
	"testing"

	"github.com/waringer/DuxNav/internal/app"
)

// FROM rooted without drive (\x) starts at the root of the drive of the
// tab; relative is in the folder of the tab.
func TestResolveFrom(t *testing.T) {
	for _, c := range []struct{ path, from, want string }{
		{`D:\a\b`, `\`, `D:\`},
		{`D:\a\b`, `\x`, `D:\x`},
		{`\\srv\share\a`, `\x`, `\\srv\share\x`},
		{`D:\a\b`, `x`, `D:\a\b\x`},
		{`D:\a\b`, ``, `D:\a\b`},
		{`D:\a\b`, `E:\x`, `E:\x`},
		{`D:\a\b`, `\\srv\share`, `\\srv\share`},
		{app.ThisPC, `\x`, ``},
	} {
		if got := resolveFrom(&app.Lister{Path: c.path}, c.from); got != c.want {
			t.Errorf("tab %q, FROM=%q: %q, want %q", c.path, c.from, got, c.want)
		}
	}
}
