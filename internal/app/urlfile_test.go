package app

import (
	"errors"
	"runtime"
	"strings"
	"testing"
)

// TestInternetShortcut: name from the title, the host or "Link", made a
// valid file name; ASCII content with CRLF; no shortcuts to scripts.
func TestInternetShortcut(t *testing.T) {
	for _, c := range []struct {
		url, title, name, addr string
	}{
		{"https://example.com/a?b=1", "Example Domain", "Example Domain.url", "https://example.com/a?b=1"},
		{"https://example.com/", "", "example.com.url", "https://example.com/"},
		{"https://example.com/", "  \t ", "example.com.url", "https://example.com/"},
		{"mailto:someone@example.com", "", "Link.url", "mailto:someone@example.com"},
		{"https://example.com/", `a/b\c: d*e?"f"<g>|h`, "a_b_c_ d_e__f__g__h.url", "https://example.com/"},
		{"https://example.com/", "Title...  ", "Title.url", "https://example.com/"},
		{"https://example.com/", "line\none\x01", "line one_.url", "https://example.com/"},
		{"https://de.wikipedia.org/wiki/Straße?q=ä", "Straße", "Straße.url", "https://de.wikipedia.org/wiki/Stra%C3%9Fe?q=%C3%A4"},
		{"https://example.com/", strings.Repeat("x", 150), strings.Repeat("x", 100) + ".url", "https://example.com/"},
	} {
		name, data, err := InternetShortcut(c.url, c.title)
		if err != nil {
			t.Errorf("%q: %v", c.url, err)
			continue
		}
		if name != c.name {
			t.Errorf("%q, %q: name %q, want %q", c.url, c.title, name, c.name)
		}
		if want := "[InternetShortcut]\r\nURL=" + c.addr + "\r\n"; string(data) != want {
			t.Errorf("%q: content %q, want %q", c.url, data, want)
		}
	}
	if runtime.GOOS == "windows" {
		if name, _, _ := InternetShortcut("https://example.com/", "CON"); name != "example.com.url" {
			t.Errorf("reserved title: %q", name)
		}
	}
	for _, bad := range []string{"", "  ", "javascript:alert(1)", "JavaScript:x", "data:text/html,x", "no scheme", "https://a/\nhttps://b/"} {
		if _, _, err := InternetShortcut(bad, "t"); !errors.Is(err, ErrBadURL) {
			t.Errorf("%q: %v, want ErrBadURL", bad, err)
		}
	}
}
