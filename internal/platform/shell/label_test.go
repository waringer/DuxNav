package shell

import "testing"

// The access keys of Windows go, a doubled "&" stays as one.
func TestPlainLabel(t *testing.T) {
	for in, want := range map[string]string{
		"Open wit&h":     "Open with",
		"&Open":          "Open",
		"Tom && Jerry":   "Tom & Jerry",
		"Sa&ve && close": "Save & close",
		"plain":          "plain",
		"end&":           "end",
		"":               "",
	} {
		if got := plainLabel(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
