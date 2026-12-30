// Package po reads and writes translations as PO files, the format of
// gettext.
package po

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// MaxSize is the size of the largest file Parse takes.
const MaxSize = 4 << 20

// File is a PO file.
type File struct {
	Header   Entry   // the entry without a text; Str is nil if there is none
	Entries  []Entry // in the order of the file, the obsolete ones too
	Trailing Entry   // comments after the last entry
}

// Entry is a text with its translation.
type Entry struct {
	Comments  []string // "# ", of the translator
	Extracted []string // "#.", of the programmer
	Refs      []string // "#:", where the text is used
	Flags     []string // "#,", such as fuzzy
	Previous  []string // "#|", the text before it changed, as written

	Context    string
	HasContext bool // an empty context is not the same as none
	ID         string
	Plural     string   // "" for a text without plural forms
	Str        []string // the translation, one per plural form
	Obsolete   bool     // "#~", the text is used no more
	Line       int      // where the entry begins, without its comments
}

// Error is a mistake in a file.
type Error struct {
	Line int
	Text string
}

func (e *Error) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Text) }

// Fuzzy says whether the translation still has to be checked.
func (e *Entry) Fuzzy() bool { return slices.Contains(e.Flags, "fuzzy") }

// parser reads a file line by line.
type parser struct {
	file File
	seen map[[3]string]int // line of each entry
	line int

	cur   Entry
	begun bool            // cur has a keyword
	id    bool            // cur has a msgid
	field *string         // what a further string continues, nil if nothing
	text  strings.Builder // the text of field so far, see flush
}

func (p *parser) errorf(format string, args ...any) error {
	return &Error{p.line, fmt.Sprintf(format, args...)}
}

// Parse reads a file. A mistake makes it fail as a whole; the error is an
// *Error then.
func Parse(data []byte) (*File, error) {
	if len(data) > MaxSize {
		return nil, &Error{1, fmt.Sprintf("the file is larger than %d MiB", MaxSize>>20)}
	}
	data = bytes.TrimPrefix(data, []byte("\uFEFF"))
	p := &parser{seen: map[[3]string]int{}}
	for line := range strings.SplitSeq(string(data), "\n") {
		p.line++
		if !utf8.ValidString(line) {
			return nil, p.errorf("not UTF-8")
		}
		if err := p.parseLine(strings.TrimLeft(strings.TrimRight(line, "\r"), " \t")); err != nil {
			return nil, err
		}
	}
	if p.begun {
		if err := p.finish(); err != nil {
			return nil, err
		}
	}
	p.file.Trailing = p.cur
	if err := p.file.checkCharset(); err != nil {
		return nil, err
	}
	return &p.file, nil
}

func (p *parser) parseLine(s string) error {
	switch {
	case strings.Trim(s, " \t") == "":
		return nil
	case strings.HasPrefix(s, "#~|"):
		return p.comment(s[2:])
	case strings.HasPrefix(s, "#~"):
		if s = strings.Trim(s[2:], " \t"); s == "" {
			return nil
		}
		return p.statement(s, true)
	case s[0] == '#':
		return p.comment(s[1:])
	}
	return p.statement(strings.Trim(s, " \t"), false)
}

// comment takes a comment, without its #.
func (p *parser) comment(s string) error {
	if p.begun {
		if p.cur.Str == nil {
			return p.errorf("comment inside an entry")
		}
		if err := p.finish(); err != nil {
			return err
		}
	}
	list := &p.cur.Comments
	if s != "" {
		kind := s[0]
		switch kind {
		case '.':
			list = &p.cur.Extracted
		case ':':
			list = &p.cur.Refs
		case '|':
			list = &p.cur.Previous
		}
		if kind == ',' {
			for f := range strings.SplitSeq(s[1:], ",") {
				if f = strings.TrimSpace(f); f != "" {
					p.cur.Flags = append(p.cur.Flags, f)
				}
			}
			return nil
		}
		if list != &p.cur.Comments {
			s = s[1:]
		}
	}
	*list = append(*list, strings.TrimPrefix(s, " "))
	return nil
}

// statement takes a keyword with its string or a further string.
func (p *parser) statement(s string, obsolete bool) error {
	keyword, rest := s, ""
	if i := strings.IndexAny(s, " \t\""); i >= 0 {
		keyword, rest = s[:i], strings.TrimLeft(s[i:], " \t")
	}
	text, err := p.unquote(rest)
	if err != nil {
		return err
	}
	if keyword == "" {
		if p.field == nil {
			return p.errorf("string without a keyword")
		}
		if obsolete != p.cur.Obsolete {
			return p.errorf("only a part of the entry is obsolete")
		}
		p.text.WriteString(text)
		return nil
	}
	p.flush()

	if (keyword == "msgctxt" || keyword == "msgid") && p.cur.Str != nil {
		if err := p.finish(); err != nil {
			return err
		}
	}
	if !p.begun {
		p.begun, p.cur.Obsolete, p.cur.Line = true, obsolete, p.line
	}
	if obsolete != p.cur.Obsolete {
		return p.errorf("only a part of the entry is obsolete")
	}
	e := &p.cur
	switch {
	case keyword == "msgctxt" && !e.HasContext && !p.id:
		e.HasContext, p.field = true, &e.Context
	case keyword == "msgid" && !p.id:
		p.id, p.field = true, &e.ID
	case keyword == "msgid_plural" && p.id && e.Plural == "" && e.Str == nil:
		p.field = &e.Plural
	case keyword == "msgstr" && p.id && e.Plural == "" && e.Str == nil,
		p.id && e.Plural != "" && len(e.Str) < maxForms && keyword == fmt.Sprintf("msgstr[%d]", len(e.Str)):
		e.Str = append(e.Str, "")
		p.field = &e.Str[len(e.Str)-1]
	default:
		return p.errorf("unexpected %q", keyword)
	}
	p.text.WriteString(text)
	return nil
}

// flush stores the text of the current field, which its strings are collected
// for: adding each to the field would copy a long text once per line.
func (p *parser) flush() {
	if p.field != nil {
		*p.field, p.field = p.text.String(), nil
	}
	p.text.Reset()
}

// finish adds the current entry to the file.
func (p *parser) finish() error {
	p.flush()
	e := p.cur
	fail := func(text string) error { return &Error{e.Line, text} }
	if !p.id {
		return fail("entry without msgid")
	}
	if e.Str == nil {
		return fail("entry without msgstr")
	}
	for _, s := range append([]string{e.Context, e.ID, e.Plural}, e.Str...) {
		if !utf8.ValidString(s) {
			return fail("not UTF-8") // by an escape
		}
	}
	if !e.Obsolete {
		k := [3]string{e.Context, e.ID}
		if e.HasContext {
			k[2] = "c"
		}
		if line, ok := p.seen[k]; ok {
			return fail(fmt.Sprintf("%q is already in line %d", e.ID, line))
		}
		p.seen[k] = e.Line
	}
	if e.ID == "" && !e.HasContext && !e.Obsolete {
		if e.Plural != "" {
			return fail("header with plural forms")
		}
		p.file.Header = e
	} else {
		p.file.Entries = append(p.file.Entries, e)
	}
	p.cur, p.begun, p.id, p.field = Entry{}, false, false, nil
	return nil
}

// escapes are the letters after a backslash.
var escapes = map[byte]byte{'n': '\n', 't': '\t', 'r': '\r', 'a': '\a', 'b': '\b', 'f': '\f', 'v': '\v', '\\': '\\', '"': '"'}

// unquote returns the text of a string in quotes.
func (p *parser) unquote(s string) (string, error) {
	if s == "" || s[0] != '"' {
		return "", p.errorf("string in quotes expected")
	}
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		switch c := s[i]; c {
		default:
			b.WriteByte(c)
		case '"':
			if i != len(s)-1 {
				return "", p.errorf("text after the string")
			}
			return b.String(), nil
		case '\\':
			i++
			if i == len(s) {
				return "", p.errorf("string without an end")
			}
			if e, ok := escapes[s[i]]; ok {
				b.WriteByte(e)
				continue
			}
			base, digits, most := 8, s[i:], 3
			if s[i] == 'x' {
				base, digits, most = 16, s[i+1:], 2
			}
			v, n := 0, 0
			for n < most && n < len(digits) {
				d := strings.IndexByte("0123456789abcdef", digits[n]|0x20)
				if digits[n] < '0' || d < 0 || d >= base {
					break
				}
				v, n = v*base+d, n+1
			}
			if n == 0 || v > 0xff {
				return "", p.errorf("unknown escape \\%c", s[i])
			}
			b.WriteByte(byte(v))
			i += n
			if base == 8 {
				i--
			}
		}
	}
	return "", p.errorf("string without an end")
}

// Field returns a field of the header, such as Plural-Forms.
func (f *File) Field(name string) string {
	if len(f.Header.Str) == 0 {
		return ""
	}
	for line := range strings.SplitSeq(f.Header.Str[0], "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(k), name) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// checkCharset fails if the header names an encoding other than UTF-8.
func (f *File) checkCharset() error {
	_, charset, ok := strings.Cut(strings.ToLower(f.Field("Content-Type")), "charset=")
	switch charset = strings.TrimSpace(charset); {
	case !ok, charset == "utf-8", charset == "utf8", charset == "us-ascii", charset == "ascii":
		return nil
	}
	return &Error{f.Header.Line, fmt.Sprintf("the encoding is %q, not UTF-8", charset)}
}

// Bytes returns the file as text, with LF at the ends of the lines.
func (f *File) Bytes() []byte {
	var b bytes.Buffer
	if f.Header.Str != nil {
		f.Header.write(&b)
	}
	for i := range f.Entries {
		f.Entries[i].write(&b)
	}
	f.Trailing.write(&b)
	return b.Bytes()
}

// write adds e after an empty line; without Str it has only comments.
func (e *Entry) write(b *bytes.Buffer) {
	comments := len(e.Comments) + len(e.Extracted) + len(e.Refs) + len(e.Flags) + len(e.Previous)
	if e.Str == nil && comments == 0 {
		return
	}
	if b.Len() > 0 {
		b.WriteByte('\n')
	}
	prefix, previous := "", "#|"
	if e.Obsolete {
		prefix, previous = "#~ ", "#~|"
	}
	for _, c := range []struct {
		mark  string
		lines []string
	}{{"#", e.Comments}, {"#.", e.Extracted}, {"#:", e.Refs}} {
		writeComments(b, c.mark, c.lines)
	}
	if len(e.Flags) > 0 {
		writeComments(b, "#,", []string{strings.Join(e.Flags, ", ")})
	}
	writeComments(b, previous, e.Previous)
	if e.Str == nil {
		return
	}
	if e.HasContext {
		writeText(b, prefix, "msgctxt", e.Context)
	}
	writeText(b, prefix, "msgid", e.ID)
	if e.Plural == "" {
		writeText(b, prefix, "msgstr", e.Str[0])
		return
	}
	writeText(b, prefix, "msgid_plural", e.Plural)
	for i, s := range e.Str {
		writeText(b, prefix, fmt.Sprintf("msgstr[%d]", i), s)
	}
}

func writeComments(b *bytes.Buffer, mark string, lines []string) {
	for _, l := range lines {
		b.WriteString(mark)
		if l != "" {
			b.WriteString(" " + l)
		}
		b.WriteByte('\n')
	}
}

// writeText writes a text of several lines as one string per line.
func writeText(b *bytes.Buffer, prefix, keyword, s string) {
	b.WriteString(prefix + keyword + " ")
	if i := strings.IndexByte(s, '\n'); i >= 0 && i < len(s)-1 {
		b.WriteString("\"\"\n")
		for l := range strings.SplitAfterSeq(s, "\n") {
			if l != "" {
				b.WriteString(prefix + quote(l) + "\n")
			}
		}
		return
	}
	b.WriteString(quote(s) + "\n")
}

func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
next:
	for i := range len(s) {
		for letter, c := range escapes {
			if s[i] == c {
				b.WriteByte('\\')
				b.WriteByte(letter)
				continue next
			}
		}
		if s[i] < 0x20 || s[i] == 0x7f {
			fmt.Fprintf(&b, "\\%03o", s[i])
			continue
		}
		b.WriteByte(s[i])
	}
	b.WriteByte('"')
	return b.String()
}
