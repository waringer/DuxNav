//go:build windows

package app

import (
	"os"
	"path/filepath"
	"testing"
)

// Folders whose name ends with a dot or a space open themselves, not the
// one without it. If there is no such entry, the path is Missing, however
// the lister got there: it never turns to the neighbor.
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
	for _, name := range []string{"one.", "one ", "one. ", `one.\in[one]`, `one\in[one] `} {
		path := filepath.Join(root, name)
		for how, open := range map[string]func(){
			"navigate": func() { l.Navigate(path) },
			"back":     func() { l.Navigate(path); h.settle(t); l.Navigate(root); h.settle(t); l.Back() },
			"restore":  func() { l.Restore(path) },
			"new tab":  func() { l.restore(path, true) },
		} {
			open()
			h.settle(t)
			if !l.Missing || l.Path != path {
				t.Errorf("%s %q: missing %v, path %q, message %q", how, name, l.Missing, l.Path, l.Message)
			}
		}
	}
}

// A path typed for a favorite keeps the space at its end: "foo " is another
// folder than foo.
func TestCheckPathExact(t *testing.T) {
	var f Favorites
	for _, p := range []string{`C:\foo `, `C:\foo.`, `C:\foo`} {
		if got, err := f.CheckPath(p, -1); err != nil || got != p {
			t.Errorf("CheckPath(%q) = %q, %v", p, got, err)
		}
	}
}
