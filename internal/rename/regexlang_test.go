package rename

import (
	"regexp/syntax"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/i18n"
)

// TestRegexMistakes: every mistake regexp/syntax knows has a translation of
// its own words; an unknown one stays as it is.
func TestRegexMistakes(t *testing.T) {
	c, _, err := i18n.Load(i18n.PseudoTag, nil)
	if err != nil {
		t.Fatal(err)
	}
	i18n.Use(c)
	t.Cleanup(func() { i18n.Use(nil) })
	for _, code := range []syntax.ErrorCode{syntax.ErrInvalidCharClass, syntax.ErrInvalidCharRange, syntax.ErrInvalidEscape,
		syntax.ErrInvalidNamedCapture, syntax.ErrInvalidPerlOp, syntax.ErrInvalidRepeatOp, syntax.ErrInvalidRepeatSize,
		syntax.ErrInvalidUTF8, syntax.ErrMissingBracket, syntax.ErrMissingParen, syntax.ErrMissingRepeatArgument,
		syntax.ErrTrailingBackslash, syntax.ErrUnexpectedParen, syntax.ErrNestingDepth, syntax.ErrLarge} {
		m := regexMistake(code)
		if m.Error() != string(code) || string(regexMistakes[code]) != string(code) || !strings.HasPrefix(i18n.ErrText(m), "[") {
			t.Errorf("%q: %q, %q", code, m.Error(), i18n.ErrText(m))
		}
	}
	if s := i18n.ErrText(regexMistake("new mistake")); s != "new mistake" {
		t.Errorf("an unknown mistake: %q", s)
	}
}
