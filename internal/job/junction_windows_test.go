package job

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/testtemp"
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

// TestMoveJunctionOverItsTarget: a junction does not replace the junction
// it leads to, which would leave one that leads to itself; a junction to
// the same folder does.
func TestMoveJunctionOverItsTarget(t *testing.T) {
	root := t.TempDir()
	real, dst := filepath.Join(root, "real"), filepath.Join(root, "b", "l")
	write(t, filepath.Join(real, "x.txt"), "x")
	os.MkdirAll(filepath.Join(root, "a"), 0o755)
	os.MkdirAll(filepath.Join(root, "b"), 0o755)
	junction(t, dst, real)
	src := filepath.Join(root, "a", "l")
	junction(t, src, dst)
	spec := Spec{Kind: Move, Sources: []string{src}, Dest: filepath.Join(root, "b"), Policy: Overwrite}
	i := run(t, newQueue(t, Config{}), spec)
	if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, errSameFile) {
		t.Errorf("errors %v", i.Errors)
	}
	if got, err := os.Readlink(dst); err != nil || !samePath(got, real) {
		t.Fatalf("target leads to %q, %v", got, err)
	}
	if err := testtemp.Remove(src); err != nil {
		t.Fatal(err)
	}
	junction(t, src, real)
	noErrors(t, run(t, newQueue(t, Config{}), spec))
	if !exists(filepath.Join(dst, "x.txt")) || exists(src) {
		t.Error("junction to the same folder not moved")
	}
}

// TestOverwriteLinkBehindLinks: Windows resolves a relative link from the
// path it is reached by behind a junction, from the real one behind a
// symbolic link; a file that only the other reading names is replaced.
func TestOverwriteLinkBehindLinks(t *testing.T) {
	for _, c := range []struct {
		name     string
		junction bool
		dst      string // where the link leads to
		other    string
	}{
		{"junction", true, "top", `deep\top`},
		{"symlink", false, `deep\top`, "top"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			for _, d := range []string{c.dst, c.other} {
				write(t, filepath.Join(root, d, "l"), "data")
			}
			symlink(t, `..\top\l`, filepath.Join(root, "deep", "real", "l"))
			way := filepath.Join(root, "way")
			if c.junction {
				junction(t, way, filepath.Join(root, "deep", "real"))
			} else {
				symlink(t, `deep\real`, way)
			}
			src := filepath.Join(way, "l")
			refused(t, root, src, filepath.Join(root, c.dst, "l"), Config{})
			noErrors(t, run(t, newQueue(t, Config{}), Spec{Kind: Copy, Sources: []string{src}, Dest: filepath.Join(root, c.other), Policy: Overwrite}))
		})
	}
}

// TestOverwriteLinkOnTheWayBehindSymlink: the link replaced is neither the
// source nor the end, and named from the real folder of the source.
func TestOverwriteLinkOnTheWayBehindSymlink(t *testing.T) {
	root := t.TempDir()
	file, dst := filepath.Join(root, "file"), filepath.Join(root, "deep", "top", "l")
	write(t, file, "data")
	symlink(t, file, dst)
	symlink(t, `..\top\l`, filepath.Join(root, "deep", "real", "l"))
	symlink(t, `deep\real`, filepath.Join(root, "way"))
	refused(t, root, filepath.Join(root, "way", "l"), dst, Config{})
}
