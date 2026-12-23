package ui

import (
	"testing"

	"github.com/waringer/DuxNav/internal/app"
)

// FROM rooted without drive (\x) starts at the root of the drive of the
// tab; relative is in the folder of the tab.
func TestResolveFrom(t *testing.T) {
	t.Setenv("DUXNAV_FROM", `E:\env`)
	for _, c := range []struct{ path, from, want string }{
		{`D:\a\b`, `\`, `D:\`},
		{`D:\a\b`, `\x`, `D:\x`},
		{`\\srv\share\a`, `\x`, `\\srv\share\x`},
		{`D:\a\b`, `x`, `D:\a\b\x`},
		{`D:\a\b`, ``, `D:\a\b`},
		{`D:\a\b`, `E:\x`, `E:\x`},
		{`D:\a\b`, `\\srv\share`, `\\srv\share`},
		{app.ThisPC, `\x`, ``},
		{`D:\a\b`, `C:x`, ``},
		{`D:\a\b`, `%DUXNAV_FROM%\x`, `E:\env\x`},
		{`D:\a\b`, ` E:\x`, `E:\x`},
		{`D:\a\b`, `"E:\x y"`, `E:\x y`},
		{`D:\a\b`, ` x`, `D:\a\b\ x`},
	} {
		got, err := resolveFrom(&app.Lister{Path: c.path}, c.from)
		if got != c.want || (err != nil) != (c.want == "") {
			t.Errorf("tab %q, FROM=%q: %q, %v, want %q", c.path, c.from, got, err, c.want)
		}
	}
}
