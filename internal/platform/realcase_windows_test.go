//go:build windows

package platform

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The folders of a path come in the case they are stored in, the drive
// letter upper case; a missing part leaves the rest as given.
func TestRealCase(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "CaseTest", "SubDir")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	root = RealCase(root) // the temp folder itself may differ in case
	real = filepath.Join(root, "CaseTest", "SubDir")
	lower := strings.ToLower(real)
	if got := RealCase(lower); got != real {
		t.Errorf("RealCase(%q) = %q, want %q", lower, got, real)
	}
	if got := RealCase(strings.ToLower(root[:3])); got != strings.ToUpper(root[:3]) {
		t.Errorf("drive root = %q", got)
	}
	missing := filepath.Join(strings.ToLower(filepath.Join(root, "CaseTest")), "gone", "Deeper")
	want := filepath.Join(root, "CaseTest", "gone", "Deeper")
	if got := RealCase(missing); got != want {
		t.Errorf("RealCase(%q) = %q, want %q", missing, got, want)
	}
}

// A junction keeps its own name; it is not resolved to its target.
func TestRealCaseJunction(t *testing.T) {
	root := RealCase(t.TempDir())
	target := filepath.Join(root, "Target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	j := filepath.Join(root, "MyJunction")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", j, target).CombinedOutput(); err != nil {
		t.Skipf("mklink: %v %s", err, out)
	}
	if got := RealCase(strings.ToLower(j)); got != j {
		t.Errorf("RealCase = %q, want %q", got, j)
	}
}

// The share name comes as the server lists it, the server name stays as
// given; from a part whose stored name differs in more than the case (a
// short name) on, the path stays as given.
func TestRealCaseShare(t *testing.T) {
	find := func(p string) (string, bool) {
		switch strings.ToLower(filepath.Base(p)) {
		case "docs":
			return "Docs", true
		case "progra~1":
			return "Program Files", true
		}
		return "", false
	}
	shares := func(server string) ([]string, error) {
		if server != "nas" {
			t.Errorf("server %q", server)
		}
		return []string{"Daten", "Media"}, nil
	}
	for _, c := range []struct{ in, want string }{
		{`\\nas\daten`, `\\nas\Daten`},
		{`\\nas\daten\docs`, `\\nas\Daten\Docs`},
		{`\\nas\c$\docs`, `\\nas\c$\Docs`},
		{`\\nas\daten\progra~1\docs`, `\\nas\Daten\progra~1\docs`},
		{`c:\docs\x`, `C:\Docs\x`},
	} {
		if got := realCase(c.in, find, shares); got != c.want {
			t.Errorf("realCase(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	failing := func(string) ([]string, error) { return nil, errors.New("unreachable") }
	if got := realCase(`\\nas\daten\docs`, find, failing); got != `\\nas\daten\Docs` {
		t.Errorf("unreachable server: %q", got)
	}
}

// Names count as the same only where Windows says so ("ſ" is no "s"), and a
// share with exactly the name given goes before one that differs in case.
func TestRealCaseLikeWindows(t *testing.T) {
	names := []string{"ſhare", "Share", "Daten", "daten"}
	shares := func(string) ([]string, error) { return names, nil }
	find := func(p string) (string, bool) { return "ſub", true }
	for _, c := range []struct{ in, want string }{
		{`\\nas\share`, `\\nas\Share`},
		{`\\nas\daten`, `\\nas\daten`},
		{`\\nas\DATEN`, `\\nas\Daten`},
		{`C:\sub`, `C:\sub`},
	} {
		if got := realCase(c.in, find, shares); got != c.want {
			t.Errorf("realCase(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
