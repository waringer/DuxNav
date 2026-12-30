package i18n

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/language"

	"github.com/waringer/DuxNav/internal/i18n/po"
)

//go:embed lang/*.po
var embedded embed.FS

// Problem is a mistake in a file with translations. The text it is about
// stays English, or as in a file read before.
type Problem struct {
	File string
	Line int // 0 for none
	Text string
	// Whole: nothing of the file is used.
	Whole bool
}

func (p Problem) String() string {
	if p.Line == 0 {
		return p.File + ": " + p.Text
	}
	return fmt.Sprintf("%s:%d: %s", p.File, p.Line, p.Text)
}

// English is the language of the texts in the code.
const English = "en"

// Languages returns the languages DuxNav has: English and those of its
// files, by tag.
func Languages() []string {
	tags := []string{English}
	files, _ := embedded.ReadDir("lang")
	for _, f := range files {
		tags = append(tags, strings.TrimSuffix(f.Name(), ".po"))
	}
	slices.Sort(tags[1:])
	return slices.Compact(tags)
}

// Match returns the first of the languages prefs that DuxNav or user has, by
// its tag in Languages or user: "de" for "de-AT". It is English if there is
// none; what is no language is left out.
func Match(prefs []string, user Files) string {
	have := append(Languages(), user.Tags()...)
	for _, p := range prefs {
		t, err := language.Parse(p)
		if err != nil {
			continue
		}
		for _, l := range slices.Backward(chain(t)) {
			if slices.Contains(have, l) {
				return l
			}
		}
	}
	return English
}

// chain returns the languages whose texts t uses, the general one first.
func chain(t language.Tag) (tags []string) {
	for ; !t.IsRoot(); t = t.Parent() {
		tags = append(tags, t.String())
	}
	slices.Reverse(tags)
	return tags
}

// Load reads the translations for a language such as "de" or "pt-BR": those
// of DuxNav and the files of user, which may be nil. What pt-BR
// lacks comes from pt, and a file of the user goes before that of DuxNav
// for the same language. English without a file of its own is nil.
//
// It fails if tag is no language or has no file at all.
func Load(tag string, user Files) (*Catalog, []Problem, error) {
	builtIn, err := fs.Sub(embedded, "lang")
	if err != nil {
		return nil, nil, err
	}
	return load(tag, builtIn, user)
}

func load(tag string, builtIn fs.FS, user Files) (*Catalog, []Problem, error) {
	if tag == PseudoTag {
		return &Catalog{pseudo: true, tag: tag}, nil, nil
	}
	t, err := language.Parse(tag)
	if err != nil {
		return nil, nil, fmt.Errorf("language %q: %w", tag, err)
	}
	if t.IsRoot() {
		return nil, nil, fmt.Errorf("language %q: not a language", tag)
	}

	c := &Catalog{texts: map[key]translation{}, tag: t.String()}
	var problems []Problem
	found := false
	for _, l := range chain(t) {
		data, err := readFile(builtIn, l+".po")
		if !errors.Is(err, fs.ErrNotExist) {
			found = true
			problems = append(problems, c.addFile(File{"built-in " + l + ".po", data, err})...)
		}
		if f, ok := user[l]; ok {
			found = true
			problems = append(problems, c.addFile(f)...)
		}
	}
	if !found {
		if base, _ := t.Base(); base.String() == "en" {
			return nil, nil, nil
		}
		return nil, nil, fmt.Errorf("language %q: no translations", tag)
	}
	return c, problems, nil
}

func readFile(fsys fs.FS, name string) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readMost(f)
}

// add takes over the translations of a file. A mistake in its form leaves
// out the whole file, one in a translation only that.
func (c *Catalog) add(name string, data []byte) (problems []Problem) {
	report := func(line int, text string) { problems = append(problems, Problem{File: name, Line: line, Text: text}) }
	f, err := po.Parse(data)
	var rule *po.Rule
	if err == nil {
		rule, err = f.Rule()
	}
	if err != nil {
		var e *po.Error
		if errors.As(err, &e) {
			report(e.Line, e.Text)
		} else {
			report(0, err.Error())
		}
		problems[0].Whole = true
		return problems
	}
	for _, e := range f.Entries {
		if e.Obsolete || e.Fuzzy() || !slices.ContainsFunc(e.Str, func(s string) bool { return s != "" }) {
			continue
		}
		if err := CheckEntry(&e, rule); err != nil {
			report(e.Line, fmt.Sprintf("%q: %v", e.ID, err))
			continue
		}
		c.texts[key{e.Context, e.ID, e.Plural}] = translation{e.Str, rule}
	}
	return problems
}

// maxText is the length of the longest translation, in characters.
const maxText = 10_000

// CheckEntry fails if a plural form is missing, a placeholder does not fit or
// a translation is no text to show: too long, or with a control character
// (Windows takes no title with a zero in it).
func CheckEntry(e *po.Entry, rule *po.Rule) error {
	text := e.ID
	if e.Plural != "" {
		text = e.Plural
		if len(e.Str) != rule.Forms() {
			return fmt.Errorf("%d plural forms instead of %d", len(e.Str), rule.Forms())
		}
	}
	for i, s := range e.Str {
		if s == "" {
			return fmt.Errorf("the plural form %d is missing", i)
		}
		if n := utf8.RuneCountInString(s); n > maxText {
			return fmt.Errorf("%d characters, more than %d", n, maxText)
		}
		for _, r := range s {
			if unicode.IsControl(r) && r != '\n' && r != '\t' {
				return fmt.Errorf("the control character %U is not allowed", r)
			}
		}
		if err := CheckFormat(text, s); err != nil {
			return err
		}
	}
	return nil
}
