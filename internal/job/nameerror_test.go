package job

import (
	"runtime"
	"testing"
)

// TestNameErrorText: the whole messages of names that are refused.
func TestNameErrorText(t *testing.T) {
	want := map[string]string{
		"":    "invalid name",
		".":   "invalid name",
		"..":  "invalid name",
		" \t": "invalid name: must not be blank",
		"a/b": "invalid name: '/' is not allowed",
	}
	if runtime.GOOS == "windows" {
		want["a\nb"] = `invalid name: '\n' is not allowed`
		want["a?b"] = "invalid name: '?' is not allowed"
		want["nul.txt"] = "invalid name: nul.txt is reserved by Windows"
	}
	for name, w := range want {
		if err := ValidName(name); err == nil || err.Error() != w {
			t.Errorf("%q: %v, want %s", name, err, w)
		}
	}
}
