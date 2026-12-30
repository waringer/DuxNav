package rename

import (
	"errors"
	"regexp"
	"regexp/syntax"
	"strconv"

	"github.com/waringer/DuxNav/internal/i18n"
)

// Scope is the part of a name a step works on.
type Scope uint8

const (
	ScopeWhole Scope = iota // the whole name
	ScopeName               // the name without the extension
	ScopeExt                // the extension with its dot (see Split)
)

// ReplaceOptions are the switches of a Replace step.
type ReplaceOptions struct {
	Regex     bool // find is a regular expression (RE2), repl may use $1, $name, ${name}; $12 takes only digits naming an existing group
	MatchCase bool // else upper and lower case match each other
	First     bool // only the first match, else all
	Scope     Scope
}

// Replace is a step that finds text in the name and replaces it.
type Replace struct {
	re   *regexp.Regexp // nil: find was empty, the step keeps names
	repl string
	o    ReplaceOptions
}

// NewReplace makes a find/replace step. Without Regex, find and repl are
// taken literally. An empty find makes a step that changes nothing; an
// invalid regular expression is an error starting with "regex: ".
func NewReplace(find, repl string, o ReplaceOptions) (*Replace, error) {
	r := &Replace{repl: repl, o: o}
	if find == "" {
		return r, nil
	}
	expr := find
	if !o.Regex {
		expr = regexp.QuoteMeta(find)
	}
	if !o.MatchCase {
		expr = "(?i)" + expr
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		var se *syntax.Error
		if errors.As(err, &se) {
			return nil, i18n.Errorf("regex: %v: `%s`", regexMistake(se.Code), se.Expr)
		}
		return nil, i18n.Errorf("regex: %w", err)
	}
	r.re = re
	if o.Regex {
		r.repl = braceGroupNumbers(repl, re.NumSubexp())
	}
	return r, nil
}

// regexMistake is what is wrong with a regular expression.
type regexMistake syntax.ErrorCode

func (m regexMistake) Error() string { return string(m) }

// ErrText is the mistake in the language of the interface (i18n.ErrText).
func (m regexMistake) ErrText() string {
	if t, ok := regexMistakes[syntax.ErrorCode(m)]; ok {
		return i18n.T(t)
	}
	return string(m)
}

// regexError is an error of package regexp with a translation.
type regexError struct{ err *syntax.Error }

func (e regexError) Error() string { return e.err.Error() }
func (e regexError) Unwrap() error { return e.err }

// ErrText is the error in the language of the interface (i18n.ErrText).
func (e regexError) ErrText() string {
	return regexMistake(e.err.Code).ErrText() + ": `" + e.err.Expr + "`"
}

// RegexError is err of regexp.Compile as an error that can be shown in the
// language of the interface; its Error stays the same.
func RegexError(err error) error {
	if se, ok := errors.AsType[*syntax.Error](err); ok {
		return regexError{se}
	}
	return err
}

// regexMistakes are the mistakes package regexp/syntax knows, in its words.
var regexMistakes = map[syntax.ErrorCode]i18n.Msg{
	syntax.ErrInvalidCharClass:      "invalid character class",
	syntax.ErrInvalidCharRange:      "invalid character class range",
	syntax.ErrInvalidEscape:         "invalid escape sequence",
	syntax.ErrInvalidNamedCapture:   "invalid named capture",
	syntax.ErrInvalidPerlOp:         "invalid or unsupported Perl syntax",
	syntax.ErrInvalidRepeatOp:       "invalid nested repetition operator",
	syntax.ErrInvalidRepeatSize:     "invalid repeat count",
	syntax.ErrInvalidUTF8:           "invalid UTF-8",
	syntax.ErrMissingBracket:        "missing closing ]",
	syntax.ErrMissingParen:          "missing closing )",
	syntax.ErrMissingRepeatArgument: "missing argument to repetition operator",
	syntax.ErrTrailingBackslash:     "trailing backslash at end of expression",
	syntax.ErrUnexpectedParen:       "unexpected )",
	syntax.ErrNestingDepth:          "expression nests too deeply",
	syntax.ErrLarge:                 "expression too large",
}

// braceGroupNumbers turns $12 into ${12}, ${1}2 or similar so that a group
// number takes only as many digits as name an existing group (at least
// one): Go reads "$2_" as the group named "2_" and "$20" as group 20, users
// with two groups mean group 2 and "_" or "0". ${…} and $name stay as they
// are.
func braceGroupNumbers(repl string, groups int) string {
	var b []byte
	for i := 0; i < len(repl); i++ {
		c := repl[i]
		if c != '$' || i+1 >= len(repl) {
			b = append(b, c)
			continue
		}
		n := repl[i+1]
		if n == '$' {
			b = append(b, '$', '$')
			i++
			continue
		}
		if n < '0' || n > '9' {
			b = append(b, c)
			continue
		}
		j := i + 2
		for j < len(repl) && repl[j] >= '0' && repl[j] <= '9' {
			if v, err := strconv.Atoi(repl[i+1 : j+1]); err != nil || v > groups {
				break
			}
			j++
		}
		b = append(b, "${"...)
		b = append(b, repl[i+1:j]...)
		b = append(b, '}')
		i = j - 1
	}
	return string(b)
}

// Apply replaces the matches in the part of name the scope names.
func (r *Replace) Apply(c *Ctx, name string) string {
	if r.re == nil {
		return name
	}
	switch r.o.Scope {
	case ScopeName:
		stem, ext := Split(name, c.Item.Dir)
		return r.replace(stem) + ext
	case ScopeExt:
		stem, ext := Split(name, c.Item.Dir)
		if ext == "" {
			return name
		}
		return stem + r.replace(ext)
	}
	return r.replace(name)
}

func (r *Replace) replace(s string) string {
	if !r.o.First {
		if r.o.Regex {
			return r.re.ReplaceAllString(s, r.repl)
		}
		return r.re.ReplaceAllLiteralString(s, r.repl)
	}
	loc := r.re.FindStringSubmatchIndex(s)
	if loc == nil {
		return s
	}
	repl := []byte(r.repl)
	if r.o.Regex {
		repl = r.re.ExpandString(nil, r.repl, s, loc)
	}
	return s[:loc[0]] + string(repl) + s[loc[1]:]
}
