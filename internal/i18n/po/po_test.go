package po

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// full has every kind of line, in the form Bytes writes.
const full = `# Kopf
#
msgid ""
msgstr ""
"Language: de\n"
"Content-Type: text/plain; charset=UTF-8\n"
"Plural-Forms: nplurals=2; plural=(n != 1);\n"

# von Hand
#. for the menu
#: internal/ui/menus.go
#, fuzzy, go-format
#| msgid "Open it"
msgctxt "verb"
msgid "Open \"%s\"\t\\"
msgstr "„%s“ öffnen"

msgctxt ""
msgid "Open"
msgstr ""

msgid "%d item"
msgid_plural "%d items"
msgstr[0] "%d Eintrag"
msgstr[1] "%d Einträge"

msgid ""
"First\n"
"Second"
msgstr "one line\n"

# alt
#~| msgid "Older"
#~ msgctxt "x"
#~ msgid "Old"
#~ msgstr ""
#~ "Alt\n"
#~ "älter"

# am Ende
`

func parse(t *testing.T, s string) *File {
	t.Helper()
	f, err := Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestParse(t *testing.T) {
	f := parse(t, full)
	want := File{
		Header: Entry{Comments: []string{"Kopf", ""}, Line: 3, Str: []string{
			"Language: de\nContent-Type: text/plain; charset=UTF-8\nPlural-Forms: nplurals=2; plural=(n != 1);\n"}},
		Entries: []Entry{
			{Comments: []string{"von Hand"}, Extracted: []string{"for the menu"}, Refs: []string{"internal/ui/menus.go"},
				Flags: []string{"fuzzy", "go-format"}, Previous: []string{`msgid "Open it"`},
				Context: "verb", HasContext: true, ID: "Open \"%s\"\t\\", Str: []string{"„%s“ öffnen"}, Line: 14},
			{HasContext: true, ID: "Open", Str: []string{""}, Line: 18},
			{ID: "%d item", Plural: "%d items", Str: []string{"%d Eintrag", "%d Einträge"}, Line: 22},
			{ID: "First\nSecond", Str: []string{"one line\n"}, Line: 27},
			{Comments: []string{"alt"}, Previous: []string{`msgid "Older"`}, Context: "x", HasContext: true,
				ID: "Old", Str: []string{"Alt\nälter"}, Obsolete: true, Line: 34},
		},
		Trailing: Entry{Comments: []string{"am Ende"}},
	}
	if !reflect.DeepEqual(*f, want) {
		t.Errorf("got  %+v\nwant %+v", *f, want)
	}
	if !f.Entries[0].Fuzzy() || f.Entries[1].Fuzzy() {
		t.Error("Fuzzy")
	}
	if got := string(f.Bytes()); got != full {
		t.Errorf("Bytes:\n%s", got)
	}
	// The form of the file does not matter: Git writes CRLF, editors a BOM.
	if g := parse(t, "\uFEFF"+strings.ReplaceAll(full, "\n", "\r\n")); !reflect.DeepEqual(g, f) {
		t.Errorf("with BOM and CRLF: %+v", g)
	}
}

func TestEscapes(t *testing.T) {
	f := parse(t, `msgid "\a\b\f\v\r\x41\x4a\101\0011\\n"`+"\nmsgstr \"\\303\\274\"")
	if got, want := f.Entries[0].ID, "\a\b\f\v\rAJA\x011\\n"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if got := f.Entries[0].Str[0]; got != "ü" {
		t.Errorf("%q", got)
	}
	if out := string(f.Bytes()); !strings.Contains(out, `\a\b\f\v\rAJA\0011\\n`) {
		t.Errorf("written: %s", out)
	}
	if g := parse(t, string(f.Bytes())); g.Entries[0].ID != f.Entries[0].ID {
		t.Errorf("written and read: %q", g.Entries[0].ID)
	}
}

func TestParseErrors(t *testing.T) {
	for _, c := range []struct {
		src  string
		line int
		text string
	}{
		{"\nmsgid \"a\"\n", 2, "without msgstr"},
		{"msgctxt \"a\"\nmsgstr \"b\"", 2, "unexpected"},
		{"msgctxt \"a\"", 1, "without msgid"},
		{"msgid \"a\"\nmsgid \"b\"", 2, "unexpected"},
		{"msgid \"a\"\nmsgstr[0] \"b\"", 2, "unexpected"},
		{"msgid \"a\"\nmsgid_plural \"b\"\nmsgstr \"c\"", 3, "unexpected"},
		{"msgid \"a\"\nmsgid_plural \"b\"\nmsgstr[1] \"c\"", 3, "unexpected"},
		{"msgid \"a\"\nmsgid_plural \"b\"\nmsgstr[0] \"\"\nmsgstr[1] \"\"\nmsgstr[2] \"\"\nmsgstr[3] \"\"\nmsgstr[4] \"\"\nmsgstr[5] \"\"\nmsgstr[6] \"\"", 9, "unexpected"},
		{"msgid \"a\"\n# c\nmsgstr \"b\"", 2, "comment inside"},
		{"msgid \"a\"\n#~ msgstr \"b\"", 2, "obsolete"},
		{"msgid \"a\"\nmsgstr \"b\"\n#~ \"c\"", 3, "obsolete"},
		{"\"a\"", 1, "without a keyword"},
		{"msgid a", 1, "quotes"},
		{"msgid", 1, "quotes"},
		{"msgid \"a", 1, "without an end"},
		{"msgid \"a\\", 1, "without an end"},
		{"msgid \"a\" b", 1, "after the string"},
		{`msgid "\q"`, 1, "escape"},
		{`msgid "\x"`, 1, "escape"},
		{`msgid "\777"`, 1, "escape"},
		{"msgid \"a\"\nmsgstr \"\\377\"", 1, "UTF-8"},
		{"msgid \"a\"\nmsgstr \"\xff\"", 2, "UTF-8"},
		{"msgid \"a\"\nmsgstr \"\"\n\nmsgid \"a\"\nmsgstr \"\"", 4, "already in line 1"},
		{"msgid \"\"\nmsgid_plural \"b\"\nmsgstr[0] \"\"", 1, "header"},
		{"\nmsgid \"\"\nmsgstr \"Content-Type: text/plain; charset=ISO-8859-1\\n\"", 2, "iso-8859-1"},
		{strings.Repeat("#\n", MaxSize/2) + "#", 1, "larger"},
	} {
		_, err := Parse([]byte(c.src))
		var e *Error
		if !errors.As(err, &e) || e.Line != c.line || !strings.Contains(e.Text, c.text) {
			t.Errorf("%.80q: %v, want line %d: %s", c.src, err, c.line, c.text)
		}
	}
	// An obsolete entry may repeat a text, and so may one with an empty context.
	parse(t, "msgid \"a\"\nmsgstr \"\"\nmsgctxt \"\"\nmsgid \"a\"\nmsgstr \"\"")
	parse(t, "msgid \"a\"\nmsgstr \"\"\n#~ msgid \"a\"\n#~ msgstr \"\"\n#~ msgid \"a\"\n#~ msgstr \"\"")
}

// TestParseManyStrings: the time for a text grows with its length, not with its
// length times its lines.
func TestParseManyStrings(t *testing.T) {
	const n = MaxSize/4 - 10
	start := time.Now()
	f := parse(t, "msgid \"a\"\nmsgstr \"\"\n"+strings.Repeat("\"b\"\n", n))
	if s := f.Entries[0].Str[0]; s != strings.Repeat("b", n) {
		t.Errorf("%d characters, want %d", len(s), n)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %v", d)
	}
}

// TestRule compares the rules of gettext with the forms by hand.
func TestRule(t *testing.T) {
	const slavic = "n%10>=2 && n%10<=4 && (n%100<10 || n%100>=20) ? 1 : 2"
	for lang, c := range map[string]struct {
		rule  string
		forms map[int][]int // numbers by form
	}{
		"de": {"nplurals=2; plural=(n != 1);", map[int][]int{0: {1, -1}, 1: {0, 2, 11, 101}}},
		"ja": {"nplurals=1; plural=0;", map[int][]int{0: {0, 1, 2, 100}}},
		"pl": {"nplurals=3; plural=(n==1 ? 0 : " + slavic + ")", map[int][]int{
			0: {1}, 1: {2, 4, 22, 104, -3}, 2: {0, 5, 12, 14, 21, 112}}},
		"ru": {"nplurals=3; plural=(n%10==1 && n%100!=11 ? 0 : " + slavic + ");", map[int][]int{
			0: {1, 21, 101}, 1: {2, 23, 34}, 2: {0, 5, 11, 12, 111}}},
		"ar": {"nplurals=6; plural=n==0 ? 0 : n==1 ? 1 : n==2 ? 2 : n%100>=3 && n%100<=10 ? 3 : n%100>=11 ? 4 : 5;", map[int][]int{
			0: {0}, 1: {1}, 2: {2}, 3: {3, 10, 103}, 4: {11, 99, 111}, 5: {100, 102, 200}}},
		"operators": {"nplurals=6; plural=!n + (n*2-n)/n*0 + !(n < 1) * 2 + (n > 6 && n <= 7)", nil},
	} {
		r, err := ParseRule(c.rule)
		if lang == "operators" { // n = 0 divides by zero
			if err == nil {
				t.Error("division by zero passes")
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", lang, err)
			continue
		}
		if r.Forms() != len(c.forms) {
			t.Errorf("%s: %d forms", lang, r.Forms())
		}
		for form, ns := range c.forms {
			for _, n := range ns {
				if got := r.Form(n); got != form {
					t.Errorf("%s: form %d of %d, want %d", lang, got, n, form)
				}
			}
		}
	}
	r, err := ParseRule("nplurals=6; plural=n && 6/n*0 + (n*2-n)%2 + !(n < 2) * 2 + (n > 6 && n <= 7) + 4/2/2 - 1 || n == 9")
	if err != nil {
		t.Fatal(err)
	}
	for n, want := range map[int]int{0: 0, 1: 1, 2: 1, 7: 1, 9: 1} {
		if got := r.Form(n); got != want {
			t.Errorf("operators: form %d of %d, want %d", got, n, want)
		}
	}
	// The numbers of a rule beyond those tried.
	if r, err := ParseRule("nplurals=2; plural=n > 1000 ? 7 : 1"); err != nil || r.Form(2000) != 0 || r.Form(5) != 1 {
		t.Errorf("form out of range: %v", err)
	}
	if r, err := ParseRule("nplurals=2; plural=n > 1000 ? 1/0 : 1"); err != nil || r.Form(2000) != 0 {
		t.Errorf("division by zero later: %v", err)
	}
}

func TestRuleValues(t *testing.T) {
	for src, want := range map[string]int{
		"2 + 3 * 1": 5, "(2 + 3) * 1": 5, "7 - 2 - 1": 4, "8 / 2 / 2": 2, "7 % 4": 3, "2 * 3 - 1": 5,
		"1 < 2": 1, "2 < 1": 0, "2 <= 2": 1, "2 > 1": 1, "2 >= 3": 0, "2 == 2": 1, "2 != 2": 0,
		"!0": 1, "!5": 0, "!!5": 1, "0 || 3": 1, "0 && 1/0": 0, "1 || 1/0": 1, "3 && 2": 1,
		"1 ? 2 : 3": 2, "0 ? 2 : 0 ? 3 : 4": 4, "1 + 1 == 2": 1, "1 || 0 && 0": 1, "3 > 2 == 1": 1,
	} {
		r, err := ParseRule("nplurals=6; plural=" + src)
		if err != nil {
			t.Errorf("%s: %v", src, err)
		} else if got := r.Form(0); got != want {
			t.Errorf("%s = %d, want %d", src, got, want)
		}
	}
}

func TestRuleErrors(t *testing.T) {
	deep := func(n int) string { return strings.Repeat("(", n) + "0" + strings.Repeat(")", n) }
	for src, want := range map[string]string{
		"":                                                    "nplurals",
		"nplurals=0; plural=0;":                               "nplurals",
		"nplurals=7; plural=0;":                               "nplurals",
		"nplurals=INTEGER; plural=0":                          "nplurals",
		"nplurals=2;":                                         "missing",
		"nplurals=2; plural=":                                 "number",
		"nplurals=2; plural=x":                                "number",
		"nplurals=2; plural=n n":                              "unexpected",
		"nplurals=2; plural=(n":                               "without )",
		"nplurals=2; plural=n ? 1":                            "the : of a ?",
		"nplurals=2; plural=n":                                "no form for 2",
		"nplurals=2; plural=n != 1000 % n":                    "no form for 0",
		"nplurals=2; plural=n > 999 ? 2:0":                    "no form for 1000",
		"nplurals=1; plural=99999999999":                      "number",
		"nplurals=1; plural=" + deep(50):                      "deeply",
		"nplurals=1; plural=" + strings.Repeat("!", 60) + "1": "deeply",
		"nplurals=1; plural=0" + strings.Repeat("+0", maxRule/2+1): "long",
	} {
		if _, err := ParseRule(src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.60s: %v, want %s", src, err, want)
		}
	}
	if _, err := ParseRule("nplurals=1; plural=" + deep(40)); err != nil {
		t.Error(err)
	}
	f := parse(t, "\nmsgid \"\"\nmsgstr \"Plural-Forms: nplurals=9; plural=0;\\n\"")
	var e *Error
	if _, err := f.Rule(); !errors.As(err, &e) || e.Line != 2 {
		t.Errorf("rule of a file: %v", err)
	}
	if r, err := parse(t, "").Rule(); err != nil || r.Forms() != 2 || r.Form(1) != 0 || r.Form(0) != 1 {
		t.Errorf("rule by default: %v", err)
	}
}

// FuzzParse: no file makes Parse panic, and what it reads stays the same
// when written and read again. go test runs the seeds only.
func FuzzParse(f *testing.F) {
	f.Add([]byte(full))
	f.Add([]byte("#~| a\n#~ msgid \"\"\n#~ msgstr \"\\x41\\0\"\n#,,a , b\n#.\n#:x"))
	f.Fuzz(func(t *testing.T, data []byte) {
		a, err := Parse(data)
		if err != nil {
			return
		}
		_, _ = a.Rule()
		out := a.Bytes()
		b, err := Parse(out)
		if err != nil {
			t.Fatalf("%v in\n%s", err, out)
		}
		if again := b.Bytes(); !bytes.Equal(out, again) {
			t.Fatalf("first\n%s\nthen\n%s", out, again)
		}
		if len(a.Entries) != len(b.Entries) {
			t.Fatalf("%d entries, then %d", len(a.Entries), len(b.Entries))
		}
		for i := range a.Entries {
			x, y := a.Entries[i], b.Entries[i]
			x.Line, y.Line = 0, 0
			if !reflect.DeepEqual(x, y) {
				t.Fatalf("%+v, then %+v", x, y)
			}
		}
	})
}

// FuzzRule: no rule panics, and every form exists.
func FuzzRule(f *testing.F) {
	f.Add("nplurals=2; plural=(n != 1);", 1)
	f.Add("nplurals=3; plural=n%10==1 && n%100!=11 ? 0 : n/2 >= 2 || !n ? 1 : 2", -5)
	f.Fuzz(func(t *testing.T, s string, n int) {
		r, err := ParseRule(s)
		if err != nil {
			return
		}
		if got := r.Form(n); got < 0 || got >= r.Forms() {
			t.Fatalf("form %d of %d", got, r.Forms())
		}
	})
}
