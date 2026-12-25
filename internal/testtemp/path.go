package testtemp

import (
	"path/filepath"
	"strings"
)

// Path returns the made-up Windows path win (`X:\dir\file`) as an absolute
// path of this system: itself on Windows, /X/dir/file elsewhere. It is for
// paths in test data that no test looks for on the disk. A path without a
// drive letter, a share (`\\srv\share`) among them, stays as it is: it has
// no counterpart.
func Path(win string) string {
	return toPath(win, filepath.Separator)
}

// toPath is Path for a system with the separator sep.
func toPath(win string, sep rune) string {
	if sep == '\\' || len(win) < 3 || win[1:3] != `:\` {
		return win
	}
	p := "/" + win[:1] + strings.ReplaceAll(win[2:], `\`, "/")
	if len(win) == 3 { // the root: no separator at the end
		return p[:2]
	}
	return p
}
