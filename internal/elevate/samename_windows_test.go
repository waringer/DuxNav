package elevate

import (
	"errors"
	"slices"
	"testing"
)

// TestRootsOtherLetter: a lease for "Windows" does not open "Windowſ", neither
// by its name nor through a link; both together are two roots.
func TestRootsOtherLetter(t *testing.T) {
	const s, long = `C:\Windows`, "C:\\Window\u017f"
	final := linkedTo(map[string]string{long: s})
	for _, tt := range []struct {
		name, path  string
		roots, real []string
		ok          bool
	}{
		{"itself", `c:\WINDOWS\x`, []string{s}, []string{s}, true},
		{"by its name", long + `\x`, []string{s}, []string{s, long}, false},
		{"through a link", long + `\in\x`, []string{long + `\in`}, []string{long + `\in`}, false},
	} {
		err := checkRequest(request{Op: opMkdir, Path: tt.path}, &folders{roots: tt.roots, real: tt.real}, final)
		if tt.ok != (err == nil) || !tt.ok && !errors.Is(err, ErrOutsideJob) {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
	r := fixRoots(nil, []string{s, long, `c:\windows`}, final)
	if want := []string{s, long}; !slices.Equal(r.Names(), want) {
		t.Errorf("roots %+q", r.Names())
	}
	if got := r.At(long + `\x`); got != s+`\x` {
		t.Errorf("%+q leads to %+q", long+`\x`, got)
	}
}

// TestRootsOtherLength: upper and lower case may differ in length.
func TestRootsOtherLength(t *testing.T) {
	const lower, upper = "D:\\\u0250", "D:\\\u2c6f"
	if !inRoots(upper+`\f`, []string{lower}) || !inRoots(lower+`\f`, []string{upper}) || inRoots(upper+"f", []string{lower}) {
		t.Error("inRoots")
	}
	if got := (movedPaths{{`C:\j`, lower}}).named(upper + `\f`); got != `C:\j\f` {
		t.Errorf("named %+q", got)
	}
}
