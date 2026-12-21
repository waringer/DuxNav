package app

import (
	"strings"
	"testing"
)

// TestMessagesKeepBackslash: messages show what was given, not escaped as
// in Go source.
func TestMessagesKeepBackslash(t *testing.T) {
	msg := func(err error) string {
		if err == nil {
			return "no error"
		}
		return err.Error()
	}
	search := func(rest string) string {
		_, err := ParseSearchPath(SearchRoot + `\` + rest)
		return msg(err)
	}
	filter := func(key, text string) string {
		var f AdvFilter
		return msg(f.Set(key, text))
	}
	from := FormatSearchPath(SearchQuery{From: t.TempDir(), Contains: `a\b`})
	for _, c := range []struct{ name, got, want string }{
		{"no search", msg(func() error { _, err := ParseSearchPath(`C:\a`); return err }()), `"C:\a"`},
		{"no term", search(`a\b`), `"a\b"`},
		{"yes or no", search(`HIDDEN=a\b`), `"a\b"`},
		{"part", search(`a\b=1`), `"A\B"`},
		{"from", search(`FROM=a\b`), `"a\b"`},
		{"label", SearchLabel(from), `containing "a\b"`},
		{"filter", filter(`a\b`, ""), `"a\b"`},
		{"ext", filter("EXT", `a\b`), `"a\b"`},
		{"show", filter("SHOW", `a\b`), `"a\b"`},
		{"size", filter("SIZE", `a\b`), `"a\b"`},
		{"modified", filter("MODIFIED", `a\b`), `"a\b"`},
		{"attr", filter("ATTR", `a\`), `"a\"`},
		{"attr letter", filter("ATTR", `+\`), `"\"`},
	} {
		if !strings.Contains(c.got, c.want) {
			t.Errorf("%s: %s, want %s", c.name, c.got, c.want)
		}
	}
}
