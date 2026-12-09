//go:build windows

package com

import "testing"

func TestOneFolder(t *testing.T) {
	for _, c := range []struct {
		paths []string
		want  bool
	}{
		{[]string{`C:\a\x.txt`}, true},
		{[]string{`C:\a\x.txt`, `c:\A\y.txt`}, true},
		{[]string{`C:\a\x.txt`, `C:\a\sub\y.txt`}, false},
		{[]string{`C:\`, `D:\`}, false},
	} {
		if got := OneFolder(c.paths); got != c.want {
			t.Errorf("%v: %v", c.paths, got)
		}
	}
}
