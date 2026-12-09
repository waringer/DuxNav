package theme

import (
	"image/color"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestTokens: every field of Colors is a token, in lowerCamelCase, with a
// help text; Token and setToken find each.
func TestTokens(t *testing.T) {
	toks := Tokens()
	if n := reflect.TypeFor[Colors]().NumField(); len(toks) != n {
		t.Fatalf("%d tokens for %d fields", len(toks), n)
	}
	if toks[0] != "bg" || !slices.Contains(toks, "contrastFg") || !slices.Contains(toks, "cursorInactive") {
		t.Fatalf("tokens %q", toks)
	}
	for i, tok := range toks {
		if TokenHelp[tok] == "" {
			t.Errorf("%s: no help", tok)
		}
		var c Colors
		v := color.NRGBA{R: uint8(i + 1), A: 0xff}
		if !setToken(&c, tok, v) {
			t.Fatalf("%s: not set", tok)
		}
		if got, ok := c.Token(tok); !ok || got != FormatColor(v) {
			t.Errorf("%s: %q %v", tok, got, ok)
		}
		if reflect.ValueOf(c).Field(i).Interface() != v {
			t.Errorf("%s: set field %d wrong", tok, i)
		}
	}
	if len(TokenHelp) != len(toks) {
		t.Errorf("help for %d tokens, there are %d", len(TokenHelp), len(toks))
	}
	if _, ok := DarkColors().Token("nope"); ok {
		t.Error("unknown token found")
	}
}

// TestParseColor: #rrggbb is opaque, #rrggbbaa has alpha; anything else is
// no color.
func TestParseColor(t *testing.T) {
	for s, want := range map[string]color.NRGBA{
		"#1e1E1e":   {R: 0x1e, G: 0x1e, B: 0x1e, A: 0xff},
		"#00000080": {A: 0x80},
		"#C00000ff": {R: 0xc0, A: 0xff},
	} {
		if got, ok := ParseColor(s); !ok || got != want {
			t.Errorf("%s: %v %v", s, got, ok)
		}
	}
	for _, s := range []string{"", "1e1e1e", "#fff", "#1e1e1g", "#1e1e1e1", "#+1e1e1e", "red"} {
		if c, ok := ParseColor(s); ok {
			t.Errorf("%q is %v", s, c)
		}
	}
	if FormatColor(color.NRGBA{R: 0xc0, A: 0xff}) != "#c00000" || FormatColor(color.NRGBA{A: 0x80}) != "#00000080" {
		t.Error("FormatColor")
	}
}

// TestParse: the colors start from the base; good entries count, faulty
// ones are left out and named; a file that is no object or names an
// unknown base cannot be used.
func TestParse(t *testing.T) {
	f, ps, err := Parse([]byte(`{
		// JSONC
		"$schema": "../../schemas/theme.schema.json",
		"version": 1,
		"name": "Mine",
		"base": "light",
		"colors": {"fgDir": "#c00000", "overlay": "#00000040", "nope": "#000000", "bg": "#12", "fg": 7},
		"extra": true,
	}`))
	if err != nil {
		t.Fatal(err)
	}
	want := LightColors()
	want.FgDir = color.NRGBA{R: 0xc0, A: 0xff}
	want.Overlay = color.NRGBA{A: 0x40}
	if f.Name != "Mine" || f.Base != Light || f.Colors != want {
		t.Fatalf("file %q %q %+v", f.Name, f.Base, f.Colors)
	}
	got := strings.Join(ps, "\n")
	for _, w := range []string{"colors.nope: there is no such color", `colors.bg: "#12" is not a color`, "colors.fg: 7 is not a color", "extra: unknown field"} {
		if !strings.Contains(got, w) {
			t.Errorf("problems lack %q:\n%s", w, got)
		}
	}
	if len(ps) != 4 {
		t.Errorf("%d problems:\n%s", len(ps), got)
	}

	f, ps, err = Parse([]byte(`{"colors": {"bg": "#010203"}}`))
	want = DarkColors()
	want.Bg = color.NRGBA{R: 1, G: 2, B: 3, A: 0xff}
	if err != nil || len(ps) != 0 || f.Base != Dark || f.Name != "" || f.Colors != want {
		t.Fatalf("no base: %v %q %q %+v", err, ps, f.Base, f.Colors)
	}

	if _, ps, _ := Parse([]byte(`{"name": 3, "colors": []}`)); len(ps) != 2 {
		t.Errorf("name and colors of the wrong type: %q", ps)
	}
	for _, data := range []string{`{`, `[]`, `{"base": "neon"}`, `{"base": 1}`, `{"version": 99}`} {
		if _, _, err := Parse([]byte(data)); err == nil {
			t.Errorf("%s: no error", data)
		}
	}
}

// TestParseIcons: icons takes Tabler names and SVG files in the folder by
// the IDs of the UI icons; other entries are left out with a problem.
func TestParseIcons(t *testing.T) {
	f, ps, err := Parse([]byte(`{"icons": {
		"nav.favorite": "tabler:heart",
		"nav.back": "icons/./back.SVG",
		"nav.up": "tabler:nope",
		"nav.forward": "../x.svg",
		"tab.new": "C:/x.svg",
		"tab.close": "/x.svg",
		"tab.locked": "x.png",
		"menu.copy": "a\\x.svg",
		"menu.cut": 7,
		"nope": "tabler:star"
	}}`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"nav.favorite": "tabler:heart", "nav.back": "icons/back.SVG"}
	if !reflect.DeepEqual(f.Icons, want) {
		t.Fatalf("icons %v", f.Icons)
	}
	for _, w := range []string{
		`icons.nav.up: "tabler:nope" is not a built-in icon`,
		`icons.nav.forward: "../x.svg" is not a file in the theme's folder`,
		`icons.tab.new: "C:/x.svg" is not a file`,
		`icons.tab.close: "/x.svg" is not a file`,
		`icons.tab.locked: "x.png" is not an SVG file`,
		`icons.menu.copy: "a\\x.svg" is not a file`,
		"icons.menu.cut: 7 is not a file name",
		"icons.nope: there is no such icon",
	} {
		if !slices.ContainsFunc(ps, func(p string) bool { return strings.HasPrefix(p, w) }) {
			t.Errorf("no problem %q in %q", w, ps)
		}
	}
	if len(ps) != 8 {
		t.Errorf("%d problems: %q", len(ps), ps)
	}
	if _, ps, _ := Parse([]byte(`{"icons": []}`)); len(ps) != 1 || ps[0] != "icons: [] is not an object" {
		t.Errorf("icons not an object: %q", ps)
	}
}
