package app

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/rename"
	"github.com/waringer/DuxNav/internal/vfs"
)

// matcher matches names case-insensitively without allocating per name.
// Without wildcards it is a substring match; with '*' or '?' (or when
// forced) the whole name must match the pattern.
type matcher struct {
	pat  []rune // folded
	wild bool
}

func newMatcher(s string, forceWild bool) matcher {
	m := matcher{wild: forceWild || strings.ContainsAny(s, "*?")}
	for _, r := range s {
		if r != '*' && r != '?' {
			r = foldRune(r)
		}
		m.pat = append(m.pat, r)
	}
	return m
}

func (m *matcher) empty() bool { return len(m.pat) == 0 }

func (m *matcher) match(name string) bool {
	if len(m.pat) == 0 {
		return true
	}
	if m.wild {
		return wildMatch(m.pat, name)
	}
	for s := name; s != ""; {
		if hasFoldPrefix(s, m.pat) {
			return true
		}
		_, n := decodeFold(s)
		s = s[n:]
	}
	return false
}

func decodeFold(s string) (rune, int) {
	if s[0] < utf8.RuneSelf {
		return foldRune(rune(s[0])), 1
	}
	r, n := utf8.DecodeRuneInString(s)
	return foldRune(r), n
}

func hasFoldPrefix(s string, pat []rune) bool {
	for _, p := range pat {
		if s == "" {
			return false
		}
		r, n := decodeFold(s)
		if r != p {
			return false
		}
		s = s[n:]
	}
	return true
}

// wildMatch matches the folded pattern p ('*', '?') against the whole of s.
func wildMatch(p []rune, s string) bool {
	pi, si := 0, 0
	starP, starS := -1, 0
	for si < len(s) {
		r, n := decodeFold(s[si:])
		switch {
		case pi < len(p) && (p[pi] == '?' || p[pi] == r):
			pi++
			si += n
		case pi < len(p) && p[pi] == '*':
			starP, starS = pi, si
			pi++
		case starP >= 0:
			_, sn := decodeFold(s[starS:])
			starS += sn
			pi, si = starP+1, starS
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

// viewFilter decides which entries are shown.
type viewFilter struct {
	m   matcher
	vis Visibility
	adv AdvFilter
	now int64 // the time relative times of adv count from
}

// Visibility says which entries with the hidden or the system attribute are
// shown. An entry with both attributes needs both.
type Visibility struct {
	Hidden, System bool
}

// ShowAll shows everything.
var ShowAll = Visibility{Hidden: true, System: true}

// Shows reports whether e is shown.
func (v Visibility) Shows(e *vfs.Entry) bool {
	return (v.Hidden || !e.IsHiddenAttr()) && (v.System || !e.IsSystem())
}

func (f *viewFilter) active() bool { return !f.m.empty() || f.vis != ShowAll || !f.adv.Empty() }

func (f *viewFilter) keep(e *vfs.Entry) bool {
	if !f.vis.Shows(e) {
		return false
	}
	if !f.adv.Empty() && !f.adv.keep(e, f.now) {
		return false
	}
	return f.m.match(e.DisplayName())
}

// filterIDs returns the ids of order that pass f, in order.
func filterIDs(order []int32, es []vfs.Entry, f viewFilter) []int32 {
	if !f.active() {
		return append([]int32(nil), order...)
	}
	out := make([]int32, 0, len(order))
	for _, id := range order {
		if f.keep(&es[id]) {
			out = append(out, id)
		}
	}
	return out
}

// Pattern selects entries by name for SelectPattern: a wildcard pattern
// matched against the whole name, or a regular expression with the prefix
// "re:". Both are case-insensitive.
type Pattern struct {
	m  matcher
	re *regexp.Regexp
	// stem also lets the name without its extension match (NAME of
	// filters and searches without wildcards, see ParseNamePattern).
	stem bool
}

// ParseNamePattern parses the NAME of a filter or search: as
// ParsePattern, but a pattern without "re:", '*' and '?' also matches the
// name without its extension ("claude" matches "claude.exe").
func ParseNamePattern(s string) (Pattern, error) {
	p, err := ParsePattern(s)
	if err == nil && p.re == nil && !strings.ContainsAny(s, "*?") {
		p.stem = true
	}
	return p, err
}

// ParsePattern parses a selection pattern.
func ParsePattern(s string) (Pattern, error) {
	if rest, ok := strings.CutPrefix(s, "re:"); ok {
		re, err := regexp.Compile("(?i)" + rest)
		if err != nil {
			return Pattern{}, i18n.Errorf("invalid regular expression: %w", rename.RegexError(err))
		}
		return Pattern{re: re}, nil
	}
	if s == "" {
		return Pattern{}, i18n.Errorf("empty pattern")
	}
	return Pattern{m: newMatcher(s, true)}, nil
}

// Match reports whether name matches.
func (p *Pattern) Match(name string) bool {
	if p.re != nil {
		return p.re.MatchString(name)
	}
	if p.m.match(name) {
		return true
	}
	if p.stem {
		if dot := strings.LastIndexByte(name, '.'); dot > 0 {
			return p.m.match(name[:dot])
		}
	}
	return false
}
