package rename

import (
	"fmt"
	"strings"
	"unicode"
)

// CaseMode is how a Case step changes upper and lower case.
type CaseMode uint8

const (
	CaseKeep     CaseMode = iota // as it is
	CaseLower                    // all lower case
	CaseUpper                    // all upper case
	CaseWords                    // each word starts upper case, the rest lower
	CaseSentence                 // the first letter upper case, the rest lower
)

// Case is a step that changes upper and lower case, separately for the
// name and the extension.
type Case struct{ name, ext CaseMode }

// NewCase makes a Case step; the extension knows only Keep, Lower and Upper.
func NewCase(name, ext CaseMode) (*Case, error) {
	if name > CaseSentence {
		return nil, fmt.Errorf("unknown case %d", name)
	}
	if ext > CaseUpper {
		return nil, fmt.Errorf("unknown case %d for the extension", ext)
	}
	return &Case{name: name, ext: ext}, nil
}

// Apply changes the case of the name and of the extension.
func (s *Case) Apply(c *Ctx, name string) string {
	stem, ext := Split(name, c.Item.Dir)
	return changeCase(stem, s.name) + changeCase(ext, s.ext)
}

func changeCase(s string, m CaseMode) string {
	switch m {
	case CaseLower:
		return strings.ToLower(s)
	case CaseUpper:
		return strings.ToUpper(s)
	case CaseWords:
		return titleWords(s)
	case CaseSentence:
		return sentence(s)
	}
	return s
}

// inWord reports whether r continues a word: letters, digits and the
// apostrophe ("don't" is one word).
func inWord(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'' || r == '’'
}

// titleWords makes the first character of each word upper case (title
// case) and the rest lower case; a word that starts with a digit has no
// upper case letter ("2ND" becomes "2nd").
func titleWords(s string) string {
	var b strings.Builder
	start := true
	for _, r := range s {
		switch {
		case !inWord(r):
			start = true
		case start && (r == '\'' || r == '’'):
			// a word does not start with an apostrophe ("'quoted'")
		case start:
			r = unicode.ToTitle(r)
			start = false
		default:
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// sentence makes the first letter upper case (title case) and the rest
// lower case.
func sentence(s string) string {
	var b strings.Builder
	first := true
	for _, r := range s {
		if first && unicode.IsLetter(r) {
			r = unicode.ToTitle(r)
			first = false
		} else {
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}
