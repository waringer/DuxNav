package shell

import (
	"errors"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
)

// TestExactDeleteOtherLetter: "ſ" is not the item "s".
func TestExactDeleteOtherLetter(t *testing.T) {
	dir := exactTree(t, "s")
	x := &exactDelete{paths: indexPaths([]string{dir + `\s`})}
	defer x.release()
	if x.before(dir+"\\\u017f") || !errors.Is(x.err, platform.ErrNotThere) {
		t.Errorf("held %q, %v", x.at, x.err)
	}
	for _, tt := range []struct {
		path, dir string
		want      bool
	}{
		{`C:\A\b`, `c:\a`, true},
		{`C:\a`, `C:\a`, false},
		{`C:\ab`, `C:\a`, false},
		{"C:\\\u017f\\b", `C:\s`, false},
		{"C:\\\u2c6f\\b", "C:\\\u0250", true},
	} {
		if got := below(tt.path, tt.dir); got != tt.want {
			t.Errorf("below(%+q, %+q) = %v", tt.path, tt.dir, got)
		}
	}
}
