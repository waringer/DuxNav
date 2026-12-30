package rename

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/waringer/DuxNav/internal/i18n"
)

// SyntaxError is a mistake in a pattern; Col is the 1-based column (in
// characters) where the placeholder starts.
type SyntaxError struct {
	Col int
	Err error // the mistake
}

func (e *SyntaxError) Error() string { return fmt.Sprintf("column %d: %v", e.Col, e.Err) }

// ErrText is the error in the language of the interface (i18n.ErrText).
func (e *SyntaxError) ErrText() string { return i18n.Tf("column %d: %v", e.Col, e.Err) }

func (e *SyntaxError) Unwrap() error { return e.Err }

func errAt(src string, i int, err error) error {
	return &SyntaxError{Col: utf8.RuneCountInString(src[:i]) + 1, Err: err}
}

type segKind uint8

const (
	segText segKind = iota
	segName
	segExt
	segCounter
	segDate
	segParent
	segSize
)

type segment struct {
	kind  segKind
	text  string // segText: the text; segDate: the layout
	width int    // segCounter: digits, 0 for none
	// segCounter: the value of the first item and the step to the next.
	start, step int64
}

// defaultDate is the layout of {date} without one.
const defaultDate = "2006-01-02"

// maxWidth is the largest number of digits {counter:N} accepts.
const maxWidth = 20

// maxCounter is the largest start and step of {counter}, also negated;
// with it the counter of millions of items still fits an int64.
const maxCounter = 1_000_000_000

// The limits of the settings of the steps, for the schema of the rename
// presets.
const (
	MaxDigits  = maxWidth   // the digits of a number
	MaxCounter = maxCounter // start and step of a number, also negated
	MaxPos     = maxAt      // a position or a count of characters
)

// The mistakes of start and step of {counter} and the Number step.
var (
	errStart = i18n.Errorf("start must be a number from %d to %d", -maxCounter, maxCounter)
	errStep  = i18n.Errorf("step must be a number from %d to %d other than 0", -maxCounter, maxCounter)
)

// validStart and validStep report whether start and step are in range; a
// step of 0 would give every item the same number.
func validStart(n int64) bool { return n >= -maxCounter && n <= maxCounter }
func validStep(n int64) bool  { return validStart(n) && n != 0 }

// formatCounter writes n with at least width digits; a negative number
// has its minus before the leading zeros ("-007").
func formatCounter(n int64, width int) string {
	s := strconv.FormatInt(n, 10)
	digits, sign := s, ""
	if n < 0 {
		digits, sign = s[1:], "-"
	}
	if len(digits) < width {
		digits = strings.Repeat("0", width-len(digits)) + digits
	}
	return sign + digits
}

// Hint is a placeholder for completions: Text is inserted, Label explains
// it. Text ending in ":" leaves the placeholder open for its argument.
type Hint struct {
	Text  string
	Label i18n.Msg
}

// Hints are the placeholders of a pattern.
var Hints = []Hint{
	{"{name}", "{name} – name without extension"},
	{"{ext}", "{ext} – extension with its dot"},
	{"{counter}", "{counter} – position in the list, from 1"},
	{"{counter:", "{counter:digits:start:step} – e.g. {counter:3:10:5}, parts may be empty"},
	{"{date}", "{date} – modification date (2006-01-02)"},
	{"{date:", "{date:layout} – modification time in a Go layout"},
	{"{parent}", "{parent} – name of the folder"},
	{"{size}", "{size} – size in bytes, empty for folders"},
}

// Pattern is the step that builds the whole new name from text and
// placeholders: {name} and {ext} (with its dot) of the name so far,
// {counter} or {counter:DIGITS:START:STEP} (each part may be empty;
// position counted from START, default 1, by STEP, default 1, with at
// least DIGITS digits), {date} or
// {date:LAYOUT} (modification time, Go layout), {parent} and {size}.
// "{{" is a literal "{"; a "}" outside a placeholder is literal.
type Pattern struct {
	src  string
	segs []segment
}

// NewPattern parses src.
func NewPattern(src string) (*Pattern, error) {
	p := &Pattern{src: src}
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			p.segs = append(p.segs, segment{kind: segText, text: text.String()})
			text.Reset()
		}
	}
	for i := 0; i < len(src); i++ {
		c := src[i]
		if c != '{' {
			text.WriteByte(c)
			continue
		}
		if i+1 < len(src) && src[i+1] == '{' {
			text.WriteByte('{')
			i++
			continue
		}
		end := strings.IndexByte(src[i:], '}')
		if end < 0 {
			return nil, errAt(src, i, i18n.Errorf("unterminated placeholder"))
		}
		seg, err := parsePlaceholder(src[i+1 : i+end])
		if err != nil {
			return nil, errAt(src, i, err)
		}
		flush()
		p.segs = append(p.segs, seg)
		i += end
	}
	flush()
	return p, nil
}

// parsePlaceholder parses what stands between the braces.
func parsePlaceholder(body string) (seg segment, err error) {
	name, arg, hasArg := strings.Cut(body, ":")
	name = strings.ToLower(name)
	switch name {
	case "counter":
		seg.kind, seg.start, seg.step = segCounter, 1, 1
		if hasArg {
			err = parseCounter(&seg, body, arg)
		}
		return seg, err
	case "date":
		seg.kind, seg.text = segDate, defaultDate
		if hasArg {
			if arg == "" {
				return seg, i18n.Errorf("{date:}: the layout is empty")
			}
			seg.text = arg
		}
		return seg, nil
	case "name":
		seg.kind = segName
	case "ext":
		seg.kind = segExt
	case "parent":
		seg.kind = segParent
	case "size":
		seg.kind = segSize
	default:
		return seg, i18n.Errorf("unknown placeholder {%s}", body)
	}
	if hasArg {
		return seg, i18n.Errorf("{%s} takes no argument", name)
	}
	return seg, nil
}

// parseCounter reads DIGITS:START:STEP of {counter:…} into seg; empty
// parts keep their default.
func parseCounter(seg *segment, body, arg string) error {
	parts := strings.Split(arg, ":")
	if len(parts) > 3 {
		return i18n.Errorf("{%s}: at most digits:start:step", body)
	}
	if parts[0] != "" {
		n, err := strconv.Atoi(parts[0])
		if err != nil || n < 1 || n > maxWidth {
			return i18n.Errorf("{%s}: digits must be a number from 1 to %d", body, maxWidth)
		}
		seg.width = n
	}
	if len(parts) > 1 && parts[1] != "" {
		n, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil || !validStart(n) {
			return i18n.Errorf("{%s}: %v", body, errStart)
		}
		seg.start = n
	}
	if len(parts) > 2 && parts[2] != "" {
		n, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil || !validStep(n) {
			return i18n.Errorf("{%s}: %v", body, errStep)
		}
		seg.step = n
	}
	return nil
}

// String returns the pattern as it was written.
func (p *Pattern) String() string { return p.src }

// Apply builds the new name.
func (p *Pattern) Apply(c *Ctx, name string) string {
	stem, ext := Split(name, c.Item.Dir)
	var b strings.Builder
	for _, s := range p.segs {
		switch s.kind {
		case segText:
			b.WriteString(s.text)
		case segName:
			b.WriteString(stem)
		case segExt:
			b.WriteString(ext)
		case segCounter:
			b.WriteString(formatCounter(s.start+int64(c.Index)*s.step, s.width))
		case segDate:
			b.WriteString(c.Item.ModTime.Format(s.text))
		case segParent:
			b.WriteString(c.Item.Parent)
		case segSize:
			if !c.Item.Dir {
				b.WriteString(strconv.FormatInt(c.Item.Size, 10))
			}
		}
	}
	return b.String()
}
