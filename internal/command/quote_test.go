package command

import (
	"strings"
	"testing"
)

// TestMessagesKeepBackslash: messages show the values of a line as given,
// not escaped as in Go source.
func TestMessagesKeepBackslash(t *testing.T) {
	_, name := Parse(`C:\a\b`)
	_, enum := check(&ArgSpec{Kind: Enum, Values: []string{"on", "off"}}, `a\b`)
	_, num := check(&ArgSpec{Kind: Int}, `a\b`)
	for _, c := range []struct {
		err  error
		want string
	}{
		{name, `invalid command name "C:\a\b"`},
		{enum, `"a\b" is not one of on, off`},
		{num, `"a\b" is not a number`},
	} {
		if c.err == nil || !strings.Contains(c.err.Error(), c.want) {
			t.Errorf("%v, want %s", c.err, c.want)
		}
	}
}
