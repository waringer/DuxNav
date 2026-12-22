//go:build windows

package app

import (
	"os"
	"path/filepath"
	"testing"
)

// Folders whose name ends with a dot or a space open themselves, not the
// one without it; a typed path with a dot or space too many still finds its
// folder or file.
func TestListerExactNames(t *testing.T) {
	root := t.TempDir()
	long := `\\?\` + root + `\`
	t.Cleanup(func() { os.RemoveAll(`\\?\` + root) }) // TempDir cannot remove these names
	for _, n := range []string{"foo", "foo.", "foo ", "one"} {
		if err := os.Mkdir(long+n, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(long+n+`\in[`+n+`]`, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := newHarness(t)
	l := h.l
	for _, n := range []string{"foo", "foo.", "foo "} {
		l.Navigate(root)
		h.settle(t)
		l.Activate(l.IndexOf(n))
		h.settle(t)
		if l.Path != filepath.Join(root, n) || l.Len() != 1 || l.IndexOf("in["+n+"]") != 0 {
			t.Errorf("%q: path %q message %q names %v", n, l.Path, l.Message, viewNames(l))
		}
	}
	for _, typed := range []string{"one.", "one ", "one. "} {
		l.Navigate(filepath.Join(root, typed))
		h.settle(t)
		if l.Path != filepath.Join(root, "one") || l.IndexOf("in[one]") != 0 {
			t.Errorf("typed %q: path %q message %q", typed, l.Path, l.Message)
		}
	}
	l.Navigate(filepath.Join(root, "one", "in[one] "))
	h.settle(t)
	if e, ok := l.CursorEntry(); l.Path != filepath.Join(root, "one") || !ok || e.Name != "in[one]" {
		t.Errorf("typed file: path %q message %q", l.Path, l.Message)
	}
	// A restored tab does not turn into another folder.
	l.Restore(filepath.Join(root, "one."))
	h.settle(t)
	if !l.Missing || l.Path != filepath.Join(root, "one.") {
		t.Errorf("restored: missing %v, path %q", l.Missing, l.Path)
	}
}
