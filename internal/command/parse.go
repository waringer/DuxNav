// Package command parses and runs command lines such as
//
//	Go PATH="C:\Program Files" NEWTAB
//	Select PATTERN=*.go
//
// A line is a command name followed by arguments: KEY=value pairs, bare
// flags and positional values, in any order. Double quotes allow spaces in
// a value, "" inside quotes is a literal quote; a backslash has no special
// meaning (Windows paths). Placeholders such as {dest} are replaced after
// parsing, per value (see Expand). The package knows nothing of the UI: the
// commands and the context they run in are registered by the caller.
package command

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/waringer/DuxNav/internal/i18n"
)

// Arg is one argument of a call. Key is the upper-cased name of a KEY=value
// argument and empty for a bare word (a flag or a positional value).
type Arg struct {
	Key    string
	Value  string
	Quoted bool // the value had quotes or placeholders: never a flag
	Pos    int  // byte offset of the argument in the line
}

// Call is a parsed command line.
type Call struct {
	Name string
	Args []Arg
	Line string
}

// Error is a syntax or usage error, with the column it refers to (1-based,
// in runes; 0 if it is about the line as a whole).
type Error struct {
	Col int
	Err error
}

func (e *Error) Error() string {
	if e.Col > 0 {
		return fmt.Sprintf("%v at %d", e.Err, e.Col)
	}
	return e.Err.Error()
}

func (e *Error) Unwrap() error { return e.Err }

// ErrText is the text in the language of the interface. A mistake in the
// line is told in English, as the names of the commands are, and then as a
// whole; what only does not hold where the line runs is translated
// (i18n.Errorf).
func (e *Error) ErrText() string {
	if _, _, ok := i18n.Parts(e.Err); !ok {
		return e.Error()
	}
	if e.Col > 0 {
		return i18n.Tf("%v at %d", e.Err, e.Col)
	}
	return i18n.ErrText(e.Err)
}

// errAt returns an Error for byte offset pos of line.
func errAt(line string, pos int, format string, a ...any) *Error {
	return atPos(line, pos, fmt.Errorf(format, a...))
}

// atPos returns err as an Error for byte offset pos of line.
func atPos(line string, pos int, err error) *Error {
	return &Error{Col: utf8.RuneCountInString(line[:pos]) + 1, Err: err}
}

// token is one whitespace-separated word of a line, quotes removed.
type token struct {
	text   string
	pos    int
	quoted bool
	eq     int // index in text of the first '=' outside quotes, or -1
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' }

// tokenize splits line into words.
func tokenize(line string) ([]token, error) {
	var toks []token
	i := 0
	for {
		for i < len(line) && isSpace(line[i]) {
			i++
		}
		if i >= len(line) {
			return toks, nil
		}
		t := token{pos: i, eq: -1}
		var b strings.Builder
		depth := 0 // open placeholders: spaces in them do not split
		for i < len(line) && (depth > 0 || !isSpace(line[i])) {
			c := line[i]
			if c != '"' {
				switch {
				case c == '=' && t.eq < 0 && !t.quoted && depth == 0:
					t.eq = b.Len()
				case c == '{' && i+1 < len(line) && line[i+1] == '{':
					b.WriteString("{{") // a literal {, for Expand
					i += 2
					continue
				case c == '{':
					depth++
				case c == '}' && depth > 0:
					depth--
				}
				b.WriteByte(c)
				i++
				continue
			}
			start := i
			t.quoted = true
			i++
			for {
				if i >= len(line) {
					return nil, errAt(line, start, "unterminated quote")
				}
				if line[i] == '"' {
					if i+1 < len(line) && line[i+1] == '"' {
						b.WriteByte('"')
						i += 2
						continue
					}
					i++
					break
				}
				b.WriteByte(line[i])
				i++
			}
		}
		t.text = b.String()
		toks = append(toks, t)
	}
}

// isIdent reports whether s is a name: a letter, then letters, digits or _.
func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if !letter && (i == 0 || c != '_' && (c < '0' || c > '9')) {
			return false
		}
	}
	return true
}

// isKey reports whether s is the key of an argument: names (isIdent)
// joined by dots, such as a path of settings.json ("appearance.theme").
func isKey(s string) bool {
	for p := range strings.SplitSeq(s, ".") {
		if !isIdent(p) {
			return false
		}
	}
	return true
}

// Parse parses one command line.
func Parse(line string) (Call, error) {
	toks, err := tokenize(line)
	if err != nil {
		return Call{}, err
	}
	if len(toks) == 0 {
		return Call{}, &Error{Err: errors.New("empty command")}
	}
	name := toks[0]
	if name.quoted || !isIdent(name.text) {
		return Call{}, errAt(line, name.pos, `invalid command name "%s"`, name.text)
	}
	c := Call{Name: name.text, Line: line}
	for _, t := range toks[1:] {
		a := Arg{Value: t.text, Quoted: t.quoted, Pos: t.pos}
		if t.eq > 0 && isKey(t.text[:t.eq]) {
			a.Key, a.Value = strings.ToUpper(t.text[:t.eq]), t.text[t.eq+1:]
		}
		c.Args = append(c.Args, a)
	}
	return c, nil
}

// ParseScript parses several lines, one command each; empty lines and lines
// starting with // are skipped. An error names the line (1-based).
func ParseScript(text string) ([]Call, error) {
	var calls []Call
	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if s := strings.TrimSpace(line); s == "" || strings.HasPrefix(s, "//") {
			continue
		}
		c, err := Parse(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", n+1, err)
		}
		calls = append(calls, c)
	}
	return calls, nil
}
