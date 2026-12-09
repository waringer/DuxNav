package vfs

import "testing"

func TestSplitUNC(t *testing.T) {
	cases := []struct {
		p, server, share string
		ok               bool
	}{
		{`\\srv`, "srv", "", true},
		{`\\srv\`, "srv", "", true},
		{`\\srv\share`, "srv", "share", true},
		{`\\srv\share\a\b`, "srv", "share", true},
		{`\\?\C:\x`, "", "", false},
		{`\\.\PhysicalDrive0`, "", "", false},
		{`\\.srv\x`, ".srv", "x", true},
		{`\\`, "", "", false},
		{`C:\x`, "", "", false},
		{`//srv/share`, "", "", false},
	}
	for _, c := range cases {
		s, sh, ok := SplitUNC(c.p)
		if s != c.server || sh != c.share || ok != c.ok {
			t.Errorf("SplitUNC(%q) = %q, %q, %v", c.p, s, sh, ok)
		}
	}
}
