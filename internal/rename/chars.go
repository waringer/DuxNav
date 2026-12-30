package rename

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/waringer/DuxNav/internal/i18n"
)

// The character steps Remove, Insert and Trim work on the part of a name
// their scope names. Unlike Replace they see the extension without its
// dot: positions count from its first character and the dot stays.

// inScope applies f to the part of name scope names; a name without an
// extension is unchanged by ScopeExt.
func inScope(c *Ctx, name string, scope Scope, f func(string) string) string {
	switch scope {
	case ScopeName:
		stem, ext := Split(name, c.Item.Dir)
		return f(stem) + ext
	case ScopeExt:
		stem, ext := Split(name, c.Item.Dir)
		if ext == "" {
			return name
		}
		return stem + "." + f(ext[1:])
	}
	return f(name)
}

func checkScope(s Scope) error {
	if s > ScopeExt {
		return fmt.Errorf("unknown scope %d", s)
	}
	return nil
}

// Remove is a step that removes Count characters (runes) at a position.
type Remove struct {
	Count, At int
	FromEnd   bool // At counts from the end: 0 removes the last characters
	Scope     Scope
}

// NewRemove checks the values of a Remove step.
func NewRemove(r Remove) (*Remove, error) {
	switch {
	case r.Count < 0 || r.Count > maxAt:
		return nil, i18n.Errorf("count must be a number from 0 to %d", maxAt)
	case r.At < 0 || r.At > maxAt:
		return nil, i18n.Errorf("position must be a number from 0 to %d", maxAt)
	}
	if err := checkScope(r.Scope); err != nil {
		return nil, err
	}
	return &r, nil
}

// Apply removes the characters; what lies beyond an end is not there to
// remove.
func (r *Remove) Apply(c *Ctx, name string) string {
	return inScope(c, name, r.Scope, func(s string) string {
		n := utf8.RuneCountInString(s)
		from := min(r.At, n)
		to := min(from+r.Count, n)
		if r.FromEnd {
			to = n - from
			from = max(to-r.Count, 0)
		}
		return s[:byteOffset(s, from)] + s[byteOffset(s, to):]
	})
}

// Insert is a step that inserts Text at a position.
type Insert struct {
	Text    string
	At      int
	FromEnd bool // At counts from the end: 0 appends
	Scope   Scope
}

// NewInsert checks the values of an Insert step.
func NewInsert(i Insert) (*Insert, error) {
	if i.At < 0 || i.At > maxAt {
		return nil, i18n.Errorf("position must be a number from 0 to %d", maxAt)
	}
	if err := checkScope(i.Scope); err != nil {
		return nil, err
	}
	return &i, nil
}

// Apply inserts the text; a position beyond the end is the end (from the
// end: the start).
func (i *Insert) Apply(c *Ctx, name string) string {
	if i.Text == "" {
		return name
	}
	return inScope(c, name, i.Scope, func(s string) string {
		k := runeOffset(s, i.At, i.FromEnd)
		return s[:k] + i.Text + s[k:]
	})
}

// Trim is a step that removes white space and the characters of Chars at
// the start and/or the end.
type Trim struct {
	Chars      string
	Start, End bool
	Scope      Scope
}

// NewTrim checks the values of a Trim step.
func NewTrim(t Trim) (*Trim, error) {
	if err := checkScope(t.Scope); err != nil {
		return nil, err
	}
	return &t, nil
}

// Apply trims the part of the name.
func (t *Trim) Apply(c *Ctx, name string) string {
	if !t.Start && !t.End {
		return name
	}
	cut := func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(t.Chars, r) }
	return inScope(c, name, t.Scope, func(s string) string {
		if t.Start {
			s = strings.TrimLeftFunc(s, cut)
		}
		if t.End {
			s = strings.TrimRightFunc(s, cut)
		}
		return s
	})
}

// byteOffset is the byte offset in s after k runes (k at most their count).
func byteOffset(s string, k int) int {
	i := 0
	for ; k > 0; k-- {
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	return i
}
