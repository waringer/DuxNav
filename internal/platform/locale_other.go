//go:build !windows

package platform

import (
	"os"
	"strings"
)

// UserLocale returns the locale of the collation settings (LC_ALL,
// LC_COLLATE, LANG) as a BCP 47 tag ("de-DE"), or "" if none is set.
func UserLocale() string {
	for _, v := range []string{"LC_ALL", "LC_COLLATE", "LANG"} {
		if s := os.Getenv(v); s != "" {
			return posixLocaleTag(s)
		}
	}
	return ""
}

// posixLocaleTag turns "de_DE.UTF-8@euro" into "de-DE"; "C" and "POSIX"
// give "".
func posixLocaleTag(s string) string {
	if i := strings.IndexAny(s, ".@"); i >= 0 {
		s = s[:i]
	}
	if s == "C" || s == "POSIX" {
		return ""
	}
	return strings.ReplaceAll(s, "_", "-")
}
