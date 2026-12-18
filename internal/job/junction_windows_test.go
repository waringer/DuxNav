package job

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func junction(t *testing.T, link, target string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Skipf("mklink: %v %s", err, out)
	}
}

// A folder is not copied or moved into itself through a junction that
// leads back into it (Ri).
func TestIntoItselfThroughJunction(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a")
	os.MkdirAll(filepath.Join(a, "sub"), 0o755)
	write(t, filepath.Join(a, "x.txt"), "x")
	j := filepath.Join(root, "j")
	junction(t, j, a)
	before := tree(t, a)

	q := newQueue(t, Config{})
	for _, dest := range []string{j, filepath.Join(j, "sub"), filepath.Join(j, "new")} {
		for _, k := range []Kind{Copy, Move} {
			i := run(t, q, Spec{Kind: k, Sources: []string{a}, Dest: dest})
			if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, errIntoItself) {
				t.Fatalf("%v into %s: errors %v", k, dest, i.Errors)
			}
		}
	}
	if got := tree(t, a); !slices.Equal(got, before) {
		t.Fatalf("source changed: %v, was %v", got, before)
	}

	// A copy of the junction's target next to it still works.
	other := filepath.Join(root, "other")
	os.Mkdir(other, 0o755)
	noErrors(t, run(t, q, Spec{Kind: Copy, Sources: []string{j}, Dest: other}))
}
