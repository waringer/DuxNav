package job

import (
	"runtime"
	"strings"
	"testing"
)

// TestValidNameMessage: the refused character is shown as it is, one that
// cannot be seen escaped.
func TestValidNameMessage(t *testing.T) {
	want := map[string]string{"a\nb": `'\n' is not allowed`, "a/b": `'/' is not allowed`}
	if runtime.GOOS == "windows" {
		want[`a\b`] = `: '\' is not allowed`
	}
	for name, w := range want {
		if err := ValidName(name); err == nil || !strings.Contains(err.Error(), w) {
			t.Errorf("%q: %v, want %s", name, err, w)
		}
	}
}
