package theme

import (
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// TestProblemsKeepBackslash: the problems show the values as they are, not
// escaped as in Go source.
func TestProblemsKeepBackslash(t *testing.T) {
	id := uiicons.All[0]
	_, colors, err := Parse([]byte(`{"colors": {"bg": "a\\b"}}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ got, want string }{
		{iconProblem(id, `a\b.svg`), `"a\b.svg" is not a file`},
		{iconProblem(id, `a\b`), `"a\b" is not an SVG`},
		{iconProblem(id, `tabler:a\b`), `"tabler:a\b" is not a built-in`},
		{strings.Join(colors, "\n"), `"a\b" is not a color`},
	} {
		if !strings.Contains(c.got, c.want) {
			t.Errorf("%s, want %s", c.got, c.want)
		}
	}
}
