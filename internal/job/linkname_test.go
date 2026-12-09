//go:build windows

package job

import "testing"

func TestLinkName(t *testing.T) {
	for src, want := range map[string]string{
		`C:\Users\me\Docs`:     "Docs",
		`C:\`:                  "C",
		`\\srv`:                "srv",
		`\\srv\share`:          "share",
		`\\10.21.3.2\eSATA`:    "eSATA",
		`\\srv\share\sub`:      "sub",
		`\\10.21.3.2`:          "10.21.3.2",
		`C:\Users\me\file.txt`: "file.txt",
	} {
		if got := linkName(src); got != want {
			t.Errorf("linkName(%q) = %q, want %q", src, got, want)
		}
	}
}
