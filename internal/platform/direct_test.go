package platform

import "testing"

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
