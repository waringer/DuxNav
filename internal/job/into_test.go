package job

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// fakeFinal resolves paths as if link were a junction to target; paths
// that do not exist are fs.ErrNotExist, fail is returned for bad.
func fakeFinal(link, target, bad string, fail error) func(string) (string, error) {
	return func(p string) (string, error) {
		if samePath(p, bad) {
			return "", fail
		}
		if within(p, link) {
			rel, _ := filepath.Rel(link, p)
			p = filepath.Join(target, rel)
		}
		if _, err := os.Lstat(p); err != nil {
			return "", err
		}
		return filepath.Clean(p), nil
	}
}

// A target that does not exist yet below a junction into the source is
// found through the nearest existing parent (R2).
func TestIntoJunctionNewTarget(t *testing.T) {
	root := t.TempDir()
	a, link := filepath.Join(root, "a"), filepath.Join(root, "j")
	write(t, filepath.Join(a, "x.txt"), "x")
	os.Mkdir(link, 0o755) // stands for the junction; the fake resolves it
	before := tree(t, root)
	q := newQueue(t, Config{FinalPath: fakeFinal(link, a, "", nil)})
	for _, k := range []Kind{Copy, Move} {
		i := run(t, q, Spec{Kind: k, Sources: []string{a}, Dest: filepath.Join(link, "new", "deeper")})
		if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, errIntoItself) {
			t.Fatalf("%v: errors %v", k, i.Errors)
		}
	}
	if got := tree(t, root); !slices.Equal(got, before) {
		t.Fatalf("changed: %v, was %v", got, before)
	}
}

// A path that cannot be resolved is an error that can be retried; nothing
// is copied on a guess (R2).
func TestIntoResolveError(t *testing.T) {
	root := t.TempDir()
	a, dst := filepath.Join(root, "a"), filepath.Join(root, "dst")
	write(t, filepath.Join(a, "x.txt"), "x")
	os.Mkdir(dst, 0o755)
	denied := &fs.PathError{Op: "open", Path: a, Err: fs.ErrPermission}
	q := newQueue(t, Config{FinalPath: fakeFinal("", "", a, denied)})
	i := run(t, q, Spec{Kind: Copy, Sources: []string{a}, Dest: dst})
	if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, fs.ErrPermission) || i.Errors[0].Redo == nil {
		t.Fatalf("errors %v", i.Errors)
	}
	if got := tree(t, dst); len(got) != 0 {
		t.Fatalf("copied: %v", got)
	}
}
