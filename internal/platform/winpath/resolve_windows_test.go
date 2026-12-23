package winpath

import "testing"

func TestResolve(t *testing.T) {
	for _, c := range []struct{ base, p, want string }{ // want "": not ok
		{`D:\a`, `x`, `D:\a\x`},
		{`D:\a`, `x\y.`, `D:\a\x\y.`},
		{`D:\a`, `foo. `, `D:\a\foo. `},
		{`D:\a`, `..\x`, `D:\x`},
		{`D:\a`, ``, `D:\a`},
		{`D:\a`, `\`, `D:\`},
		{`D:\a`, `\x`, `D:\x`},
		{`D:\a`, `/x/`, `D:\x`},
		{`D:\a`, `\foo.\p.exe`, `D:\foo.\p.exe`},
		{`D:\`, `x`, `D:\x`},
		{`\\srv\share\a`, `x`, `\\srv\share\a\x`},
		{`\\srv\share\a`, `\x`, `\\srv\share\x`},
		{`D:\a`, `E:\foo.`, `E:\foo.`},
		{`D:\a`, `\\srv\share\x `, `\\srv\share\x `},
		{`D:\a`, `\\srv`, `\\srv`},
		{`D:\a`, `\\?\C:\foo.`, `\\?\C:\foo.`},
		{`D:\a`, `E:`, `E:\`},
		{``, `E:`, `E:\`},
		{``, `E:\x`, `E:\x`},
		{`D:\a`, `D:x`, ``},
		{`D:\a`, `E:foo.\x`, ``},
		{``, `x`, ``},
		{``, `\x`, ``},
		{`::{645FF040-5081-101B-9F08-00AA002F954E}`, `x`, ``},
	} {
		got, ok := Resolve(c.base, c.p)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("Resolve(%q, %q) = %q, %v, want %q", c.base, c.p, got, ok, c.want)
		}
	}
}
