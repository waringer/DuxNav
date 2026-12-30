package app

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
)

// maxShortcutName is the longest name (without ".url") of an internet
// shortcut made from a page title, in runes.
const maxShortcutName = 100

// ErrBadURL: a dropped link that is no web address DuxNav makes a shortcut
// of (empty, several lines, javascript: or data:).
var ErrBadURL = i18n.Errorf("not a link to a web page")

// InternetShortcut returns the file name and content of an internet
// shortcut (.url, as Explorer makes them) to rawURL: named after title,
// else the host, else "Link"; the content is ASCII, other characters of
// the address are percent-encoded.
func InternetShortcut(rawURL, title string) (name string, data []byte, err error) {
	raw := strings.TrimSpace(rawURL)
	if raw == "" || strings.ContainsAny(raw, "\r\n") {
		return "", nil, ErrBadURL
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return "", nil, ErrBadURL
	}
	switch strings.ToLower(u.Scheme) {
	case "javascript", "data":
		return "", nil, ErrBadURL
	}
	addr := asciiURL(u.String())
	//i18n:skip the name of a file
	for _, n := range []string{title, u.Hostname(), "Link"} {
		if n = shortcutName(n); n != "" {
			name = n + ".url"
			if job.ValidName(name) == nil {
				break
			}
			name = ""
		}
	}
	if name == "" {
		name = "Link.url"
	}
	return name, []byte("[InternetShortcut]\r\nURL=" + addr + "\r\n"), nil
}

// asciiURL percent-encodes the bytes of s outside printable ASCII.
func asciiURL(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c <= ' ' || c >= 0x7f {
			fmt.Fprintf(&b, "%%%02X", c)
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// shortcutName makes a file name stem of s: characters Windows does not
// allow in names become "_", white space is collapsed, spaces and dots at
// the ends go, and it is cut to maxShortcutName runes.
func shortcutName(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		switch {
		case unicode.IsSpace(r):
			space = true
			continue
		case r < 32 || r == 0x7f || strings.ContainsRune(`<>:"/\|?*`, r):
			r = '_'
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	n := []rune(b.String())
	if len(n) > maxShortcutName {
		n = n[:maxShortcutName]
	}
	return strings.Trim(string(n), " .")
}
