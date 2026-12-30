package command

import (
	"errors"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/i18n"
)

// TestComplete: names in the first word, flags and KEY= of the arguments
// not given yet, Enum values after KEY=; the replaced range is the word or
// the value at the caret.
func TestComplete(t *testing.T) {
	r := testRegistry()
	for _, tc := range []struct {
		line     string
		caret    int // -1: end of line
		from, to int
		texts    string // the candidates' texts, joined by |
	}{
		{"", -1, 0, 0, "Go |Run |Set "},
		{"g", -1, 0, 1, "Go "},
		{"GO", -1, 0, 2, "Go "},
		{"go ", -1, 3, 3, "UP |NEWTAB |PATH="},
		{"go n", -1, 3, 4, "NEWTAB "},
		{"Go UP ", -1, 6, 6, "NEWTAB |PATH="},
		{"Go up path=x ", -1, 13, 13, "NEWTAB "},
		{"Go UP ", 3, 3, 5, "UP|NEWTAB|PATH="}, // the word itself counts not as given
		{"Go  UP", 3, 3, 3, "NEWTAB|PATH="},    // a space follows: no second one
		{"Set VIEW=", -1, 9, 9, "details |list "},
		{"Set view=L", -1, 9, 10, "list "},
		{"Set VIEW=d x", 10, 9, 10, "details"},
		{"Set N=", -1, 0, 0, ""},
		{"Set VIEW=\"d", -1, 0, 0, ""},
		{"Go PATH={dest} ", 9, 8, 14, "{source}|{dest}|{file}|{name}|{ext}|{dir}|{prompt:"}, // the whole placeholder
		{"Go PATH={dest} ", -1, 15, 15, "UP |NEWTAB "},                                      // PATH with a placeholder counts as given
		{"Go PATH=a{name}b ", 16, 0, 0, ""},                                                 // closed: nothing
		{"Foo ", -1, 0, 0, ""},
		{"Run \"a b", -1, 0, 0, ""},
		{"Run \"a b\" ", -1, 10, 10, "FILES="},
	} {
		caret := tc.caret
		if caret < 0 {
			caret = len(tc.line)
		}
		c := r.Complete(tc.line, caret)
		var texts []string
		for _, it := range c.Items {
			texts = append(texts, it.Text)
		}
		got := strings.Join(texts, "|")
		if got != tc.texts || got != "" && (c.From != tc.from || c.To != tc.to) {
			t.Errorf("%q at %d: [%d,%d) %q, want [%d,%d) %q", tc.line, caret, c.From, c.To, got, tc.from, tc.to, tc.texts)
		}
	}
	if c := r.Complete("Set ", 4); c.Items[0].Label != "VIEW=details|list" || c.Items[1].Label != "N=<n>" {
		t.Errorf("labels %+v", c.Items)
	}
}

// TestCompletePath: the value of a Path argument (after KEY= or
// positional) is a PathQuery, unquoted up to the caret, even in quotes;
// after a leading {source} or {dest} it is relative to that (Var), other
// placeholders get none.
func TestCompletePath(t *testing.T) {
	r := testRegistry()
	for _, tc := range []struct {
		line     string
		caret    int // -1: end of line
		value    string
		from, to int
		files    bool
		texts    string // the other candidates' texts, joined by |
		none     bool   // no PathQuery
		vr       string // PathQuery.Var
	}{
		{line: `Run {dest}`, caret: -1, value: "", from: 10, to: 10, files: true, vr: "dest"},
		{line: `Go PATH={dest}`, caret: -1, value: "", from: 14, to: 14, vr: "dest"},
		{line: `Go PATH={DEST}\Do`, caret: -1, value: `\Do`, from: 14, to: 17, vr: "dest"},
		{line: `Run {source}\a x`, caret: 14, value: `\a`, from: 12, to: 14, files: true, vr: "source"},
		{line: `Run {dest}"\My D`, caret: -1, value: `\My D`, from: 10, to: 16, files: true, vr: "dest"},
		{line: `Run {file}\x`, caret: -1, none: true},
		{line: `Run x{dest}\x`, caret: -1, none: true}, // not at the start
		{line: `Run "{dest}\x`, caret: -1, none: true}, // quoted before it
		{line: `Go PATH=C:\Wi`, caret: -1, value: `C:\Wi`, from: 8, to: 13},
		{line: `Go PATH=C:\Wi x`, caret: 10, value: `C:`, from: 8, to: 13},
		{line: `Run F`, caret: -1, value: "F", from: 4, to: 5, files: true, texts: "FILES="},
		{line: `Run `, caret: -1, value: "", from: 4, to: 4, files: true, texts: "FILES="},
		{line: `Run FILES=a`, caret: -1, value: "a", from: 10, to: 11, files: true},
		{line: `Run "C:\Program Files\Mi`, caret: -1, value: `C:\Program Files\Mi`, from: 4, to: 24, files: true},
		{line: `Run "C:\a b\"cd`, caret: -1, value: `C:\a b\cd`, from: 4, to: 15, files: true},
		{line: `Go PATH="a""b`, caret: -1, value: `a"b`, from: 8, to: 13},
		{line: `Run "a{{b"`, caret: -1, value: `a{b`, from: 4, to: 10, files: true},
		{line: `Run "{dest}"`, caret: -1, none: true},
		{line: `Go a`, caret: -1, none: true}, // Go here has no positional
		{line: `Set VIEW=`, caret: -1, none: true, texts: "details |list "},
		{line: `"Run" x`, caret: 2, none: true},
	} {
		caret := tc.caret
		if caret < 0 {
			caret = len(tc.line)
		}
		c := r.Complete(tc.line, caret)
		var texts []string
		for _, it := range c.Items {
			texts = append(texts, it.Text)
		}
		if got := strings.Join(texts, "|"); got != tc.texts {
			t.Errorf("%q: candidates %q, want %q", tc.line, got, tc.texts)
		}
		switch q := c.Path; {
		case tc.none && q != nil:
			t.Errorf("%q: path query %+v, want none", tc.line, *q)
		case tc.none:
		case q == nil:
			t.Errorf("%q: no path query", tc.line)
		case q.Value != tc.value || q.From != tc.from || q.To != tc.to || q.Files != tc.files || q.Var != tc.vr:
			t.Errorf("%q: path query %+v, want %q [%d,%d) files %v var %q", tc.line, *q, tc.value, tc.from, tc.to, tc.files, tc.vr)
		}
	}
}

// TestCompletePlaceholders: after an open { in a value the placeholders
// that fit there; {sel} and {selpaths} only alone as a positional value.
func TestCompletePlaceholders(t *testing.T) {
	r := testRegistry()
	const single = "{source}|{dest}|{file}|{name}|{ext}|{dir}|{prompt:"
	for _, tc := range []struct {
		line     string
		caret    int // -1: end of line
		from, to int
		texts    string
	}{
		{"Run {", -1, 4, 5, "{source}|{dest}|{sel} |{selpaths} |{file}|{name}|{ext}|{dir}|{prompt:"},
		{"Run {s", -1, 4, 6, "{source}|{sel} |{selpaths} "},
		{"Run {s x", 6, 4, 6, "{source}|{sel}|{selpaths}"}, // a space follows
		{"Run FILES={", -1, 10, 11, single},
		{"Run a{", -1, 5, 6, single}, // not alone
		{"Go PATH={", -1, 8, 9, single},
		{"Go PATH={DE", -1, 8, 11, "{dest}"},
		{"Go PATH={de}", 11, 8, 12, "{dest}"}, // the closing brace is replaced too
		{"Go PATH={dest}\\{n", -1, 15, 17, "{name}"},
		{"Go PATH={pro", -1, 8, 12, "{prompt:"},
		{"Set VIEW={", -1, 9, 10, single},
		{"Set N={", -1, 6, 7, single},
		{"Set {", -1, 0, 0, ""},               // no positional value
		{"Go {", -1, 0, 0, ""},                // neither here
		{"{", -1, 0, 0, ""},                   // the command name
		{"Go PATH={{", -1, 0, 0, ""},          // a literal {
		{"Go PATH=a{{b{", -1, 12, 13, single}, // after a literal {
		{"Go PATH={prompt:", -1, 0, 0, ""},
		{"Go PATH={prompt:X", -1, 0, 0, ""},
		{"Go PATH={prompt:X|{", -1, 0, 0, ""},
		{"Go PATH={dest}", -1, 0, 0, ""}, // closed: paths, no placeholders
	} {
		caret := tc.caret
		if caret < 0 {
			caret = len(tc.line)
		}
		c := r.Complete(tc.line, caret)
		var texts []string
		for _, it := range c.Items {
			texts = append(texts, it.Text)
		}
		got := strings.Join(texts, "|")
		if got != tc.texts || got != "" && (c.From != tc.from || c.To != tc.to) {
			t.Errorf("%q at %d: [%d,%d) %q, want [%d,%d) %q", tc.line, caret, c.From, c.To, got, tc.from, tc.to, tc.texts)
		}
	}
	if c := r.Complete("Go PATH={de", 11); len(c.Items) != 1 || c.Items[0].Label != "{dest} – folder of the other lister" {
		t.Errorf("label: %+v", c.Items)
	}
}

// TestCompleteRaw: a Raw value suggests its own placeholders, never those
// of the line.
func TestCompleteRaw(t *testing.T) {
	r := testRegistry()
	r.Register(Spec[*fakeCtx]{
		Name: "Ren",
		Args: []ArgSpec{
			{Name: "PATTERN", Kind: String, Raw: true, Placeholders: func() []Candidate {
				return []Candidate{{Text: "{name}"}, {Text: "{counter}"}, {Text: "{counter:"}}
			}},
			{Name: "BARE", Kind: Path, Raw: true},
		},
	})
	for _, tc := range []struct {
		line     string
		from, to int
		texts    string
	}{
		{`Ren PATTERN="{`, 13, 14, "{name}|{counter}|{counter:"},
		{`Ren PATTERN="x_{co`, 15, 18, "{counter}|{counter:"},
		{`Ren PATTERN={n`, 12, 14, "{name}"},
		{`Ren PATTERN="{s`, 0, 0, ""}, // no {source}
		{`Ren BARE={`, 0, 0, ""},      // none of its own, none of the line
		{`Ren BARE={source}\`, 0, 0, ""},
	} {
		c := r.Complete(tc.line, len(tc.line))
		var texts []string
		for _, it := range c.Items {
			texts = append(texts, it.Text)
		}
		got := strings.Join(texts, "|")
		if got != tc.texts || got != "" && (c.From != tc.from || c.To != tc.to) || c.Path != nil {
			t.Errorf("%q: [%d,%d) %q path %v, want [%d,%d) %q", tc.line, c.From, c.To, got, c.Path, tc.from, tc.to, tc.texts)
		}
	}
}

func TestPathValue(t *testing.T) {
	for _, tc := range []struct {
		p    string
		dir  bool
		want string
	}{
		{`C:\Windows\`, true, `C:\Windows\`},
		{`C:\Program Files\`, true, `"C:\Program Files\"`},
		{`a.txt`, false, `a.txt `},
		{`my file.txt`, false, `"my file.txt" `},
		{`a"b`, true, `"a""b"`},
		{`a{b}`, true, `"a{{b}"`},
		{`a=b`, true, `"a=b"`},
	} {
		if got := PathValue(tc.p, tc.dir); got != tc.want {
			t.Errorf("PathValue(%q, %v) = %q, want %q", tc.p, tc.dir, got, tc.want)
		}
	}
}

func TestSyntax(t *testing.T) {
	r := testRegistry()
	for name, want := range map[string]string{
		"go":  "Go [UP] [NEWTAB] [PATH=<path>]",
		"Set": "Set [VIEW=details|list] [N=<n>]",
		"Run": "Run [FILES=<path>] [<path>…]",
		"Foo": "",
	} {
		if got := r.Syntax(name); got != want {
			t.Errorf("Syntax(%s) = %q, want %q", name, got, want)
		}
	}
}

// TestCompleteSuggest: after KEY= of an argument with Suggest, the value
// is a ValueQuery for the owner, unquoted up to the caret, even in quotes;
// other arguments get none.
func TestCompleteSuggest(t *testing.T) {
	r := &Registry[*fakeCtx]{}
	r.Register(Spec[*fakeCtx]{
		Name: "Preset",
		Args: []ArgSpec{{Name: "APPLY", Kind: String, Suggest: "preset"}, {Name: "PATTERN", Kind: String}},
	})
	for _, tc := range []struct {
		line     string
		want     *ValueQuery
		from, to int
	}{
		{"Preset APPLY=", &ValueQuery{Key: "preset", Arg: "APPLY", From: 13, To: 13}, 13, 13},
		{"Preset apply=Wi", &ValueQuery{Key: "preset", Arg: "APPLY", Value: "Wi", From: 13, To: 15}, 13, 15},
		{`Preset APPLY="My pr`, &ValueQuery{Key: "preset", Arg: "APPLY", Value: "My pr", From: 13, To: 19}, 13, 19},
		{"Preset PATTERN=", nil, 0, 0},
		{"Preset ", nil, 7, 7},
	} {
		c := r.Complete(tc.line, len(tc.line))
		switch {
		case tc.want == nil && c.Values != nil:
			t.Errorf("%q: values %+v", tc.line, c.Values)
		case tc.want != nil && (c.Values == nil || *c.Values != *tc.want || c.From != tc.from || c.To != tc.to):
			t.Errorf("%q: [%d,%d) %+v, want %+v", tc.line, c.From, c.To, c.Values, tc.want)
		}
	}
}

// TestCompletePlaceholdersTranslated: the list explains the placeholders in
// the language of the interface and puts in the same ones.
func TestCompletePlaceholdersTranslated(t *testing.T) {
	r := testRegistry()
	en := r.Complete("Go PATH={", len("Go PATH={"))
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	i18n.Use(c)
	defer i18n.Use(nil)
	de := r.Complete("Go PATH={", len("Go PATH={"))
	if len(de.Items) == 0 || len(de.Items) != len(en.Items) {
		t.Fatalf("%d items, %d in English", len(de.Items), len(en.Items))
	}
	for i, it := range de.Items {
		if it.Text != en.Items[i].Text || it.Label == en.Items[i].Label {
			t.Errorf("%+v, in English %+v", it, en.Items[i])
		}
	}
	if it := de.Items[0]; it.Label != "{source} – Ordner des aktiven Listers" {
		t.Errorf("%+v", it)
	}
}

// TestErrorTranslated: what does not hold where a line runs is translated
// with its position, a mistake in the line is not, not even in parts.
func TestErrorTranslated(t *testing.T) {
	c, _, err := i18n.Load("de", nil)
	if err != nil {
		t.Fatal(err)
	}
	i18n.Use(c)
	defer i18n.Use(nil)
	for _, tc := range []struct {
		err  *Error
		want string
	}{
		{atPos("Run {file}", 4, i18n.Errorf("no file for {%s}", "file")), "keine Datei für {file} (Position 5)"},
		{&Error{Err: i18n.Errorf("no folder for {source}")}, "kein Ordner für {source}"},
		{errAt("Foo", 0, "unknown command %q", "Foo"), `unknown command "Foo" at 1`},
		{&Error{Err: errors.New("empty command")}, "empty command"},
	} {
		if got := i18n.ErrText(tc.err); got != tc.want {
			t.Errorf("%q, want %q", got, tc.want)
		}
	}
}
