//go:build windows

package app

import (
	"slices"
	"testing"
)

// A blank before a path from the root does not belong to it, one before a
// name does.
func TestTypedPathBlanks(t *testing.T) {
	for in, want := range map[string]string{
		` \Windows`:   `\Windows`,
		`  /Windows`:  `/Windows`,
		` \Windows"`:  `\Windows`,
		` "\Windows"`: `\Windows`,
		` C:\x`:       `C:\x`,
		` \\nas\x`:    `\\nas\x`,
		` name`:       ` name`,
		` .\x`:        ` .\x`,
		`" name"`:     ` name`,
	} {
		if got := TypedPath(in); got != want {
			t.Errorf("TypedPath(%q) = %q, want %q", in, got, want)
		}
	}
	if loc, ok := Location(`D:\sub`, ` \Windows`); !ok || loc != `D:\Windows` {
		t.Errorf("Location = %q %v", loc, ok)
	}
}

// Names that only Unicode takes as the same are two for Windows: "ſ" and "s".
func TestNamesLikeWindows(t *testing.T) {
	l := newMemLister(files("ſ.txt", "É.txt"))
	if i := l.IndexOf("s.txt"); i >= 0 {
		t.Errorf("s.txt found as %q", l.Entry(i).Name)
	}
	if n := l.SelectNames(map[string]bool{"S.txt": true}); n != 0 {
		t.Errorf("S.txt selected %v", l.SelectedNames())
	}
	l.SetPlaceholders(1, files("s.txt", "é.TXT"))
	if l.IndexOf("s.txt") < 0 || l.Len() != 3 {
		t.Errorf("placeholders: %d rows, s.txt at %d", l.Len(), l.IndexOf("s.txt"))
	}
	if i := l.IndexOf("é.txt"); i < 0 || l.Entry(i).Name != "É.txt" {
		t.Errorf("é.txt at %d", i)
	}
	if n := l.SelectNames(map[string]bool{"é.TXT": true}); n != 1 || !slices.Equal(l.SelectedNames(), []string{"É.txt"}) {
		t.Errorf("é.TXT selected %v", l.SelectedNames())
	}
}
