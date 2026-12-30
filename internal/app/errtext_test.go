package app

import (
	"errors"
	"testing"

	"github.com/waringer/DuxNav/internal/i18n"
)

// filterErrors are texts a criterion refuses, and why.
var filterErrors = []struct{ key, text, why string }{
	{"NAME", "re:(", "invalid regular expression: error parsing regexp: missing closing ): `(?i)(`"},
	{"SIZE", "abc", `invalid size "abc"`},
	{"MODIFIED", "abc", `invalid date or age "abc" (YYYY-MM-DD or 12h, 7d, 2w, 3m, 1y)`},
	{"CREATED", "abc", `invalid date or age "abc" (YYYY-MM-DD or 12h, 7d, 2w, 3m, 1y)`},
	{"ATTR", "+q", `unknown attribute "q" (r, h, s, a)`},
	{"EXT", "a:b", `invalid extension "a:b"`},
	{"SHOW", "some", `expected all, files or folders, not "some"`},
}

// TestFilterErrorText: the message names the criterion.
func TestFilterErrorText(t *testing.T) {
	for _, c := range filterErrors {
		var f AdvFilter
		if err := f.Set(c.key, c.text); err == nil || err.Error() != c.key+": "+c.why {
			t.Errorf("%s=%s: %v, want %s", c.key, c.text, err, c.why)
		}
	}
	var f AdvFilter
	if err := f.Set("SIEZ", "1"); err == nil || err.Error() != `unknown filter "SIEZ"` {
		t.Errorf("unknown key: %v", err)
	}
}

// TestSearchErrorText: the message of a location that is no search, for a
// command and in place of the list.
func TestSearchErrorText(t *testing.T) {
	for _, c := range []struct{ rest, why string }{
		{`abc`, `expected KEY=value at "abc"`},
		{`FROM="C:\x`, "FROM: missing closing quote"},
		{`FROM="C:\x"y`, "FROM: blank expected after the quote"},
		{`FROM=C:\x"`, "FROM: stray quote"},
		{`CASE=yes case=no`, "CASE given twice"},
		{`CONTAINS=`, "CONTAINS needs a text"},
		{`HIDDEN=1`, `HIDDEN: expected yes or no, not "1"`},
		{`FOO=1`, `unknown part "FOO"`},
		{`HIDDEN=yes`, "FROM is missing"},
		{`FROM=C:\x CASE=yes`, "CASE needs CONTAINS"},
		{`FROM=x`, `FROM must be a folder, not "x"`},
	} {
		p := SearchRoot + `\` + c.rest
		if _, err := ParseSearchPath(p); err == nil || err.Error() != "search: "+c.why {
			t.Errorf("%s: %v, want %s", c.rest, err, c.why)
		}
		if got := searchError(p, errors.New("x")).Error(); got != "Invalid search: "+c.why {
			t.Errorf("%s: shown %q, want %s", c.rest, got, c.why)
		}
	}
	// An error of a criterion keeps the name of the criterion.
	p := SearchRoot + `\FROM="` + t.TempDir() + `" SHOW=some`
	const why = `SHOW: expected all, files or folders, not "some"`
	if _, err := ParseSearchPath(p); err == nil || err.Error() != "search: "+why {
		t.Errorf("criterion: %v", err)
	}
	if got := searchError(p, errors.New("x")).Error(); got != "Invalid search: "+why {
		t.Errorf("criterion: shown %q", got)
	}
	if _, err := ParseSearchPath(`C:\a`); err == nil || err.Error() != `not a search: "C:\a"` {
		t.Errorf("no search: %v", err)
	}
}

// TestFilterErrorGerman: the reasons in German, also in place of the list
// of a search that is none; what is wrong with its form stays English.
func TestFilterErrorGerman(t *testing.T) {
	useLanguage(t, "de")
	for _, c := range [][3]string{
		{"NAME", "re:(", "NAME: ungültiger regulärer Ausdruck: schließende ) fehlt: `(?i)(`"},
		{"SHOW", "some", "SHOW: erwartet: all, files oder folders, nicht „some“"},
		{"SIZE", "abc", "SIZE: ungültige Größe „abc“"},
		{"ATTR", "+ä", "ATTR: unbekanntes Attribut „ä“ (r, h, s, a)"},
	} {
		var f AdvFilter
		if s := i18n.ErrText(f.Set(c[0], c[1])); s != c[2] {
			t.Errorf("%s=%s: %q, want %q", c[0], c[1], s, c[2])
		}
	}
	bad := SearchRoot + `\FROM="` + t.TempDir() + `" SIZE=abc`
	if s := i18n.ErrText(searchError(bad, errors.New("x"))); s != "Ungültige Suche: SIZE: ungültige Größe „abc“" {
		t.Errorf("criterion: %q", s)
	}
	if s := i18n.ErrText(searchError(SearchRoot+`\FOO=1`, errors.New("x"))); s != `Ungültige Suche: unknown part "FOO"` {
		t.Errorf("form: %q", s)
	}
	if s := i18n.ErrText(errGrown); s != "die Datei ist während der Suche über die Größengrenze gewachsen" {
		t.Errorf("grown: %q", s)
	}
}
