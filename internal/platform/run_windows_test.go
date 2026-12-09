//go:build windows

package platform

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestJoinArgs(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"a", "b"}, `a b`},
		{[]string{`C:\My Files\x.txt`}, `"C:\My Files\x.txt"`},
		{[]string{`say "hi"`}, `"say \"hi\""`},
		{[]string{`C:\dir with space\`}, `"C:\dir with space\\"`},
		{[]string{""}, `""`},
	} {
		got := JoinArgs(c.args)
		if got != c.want {
			t.Errorf("JoinArgs(%q) = %s, want %s", c.args, got, c.want)
		}
		// Windows splits it back into the same values.
		back, err := windows.DecomposeCommandLine("prog.exe " + got)
		if err != nil {
			t.Fatal(err)
		}
		if len(back) != len(c.args)+1 {
			t.Errorf("%s splits into %q", got, back)
			continue
		}
		for i, a := range c.args {
			if back[i+1] != a {
				t.Errorf("%s: value %d = %q, want %q", got, i, back[i+1], a)
			}
		}
	}
}
