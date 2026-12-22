package samefile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
)

var errNoID = errors.New("no file IDs here")

// fake is a Checker on real links with the answers of the system for some
// paths replaced.
type fake struct {
	id, final map[string]error  // errors by path
	noID      bool              // no file has an ID
	to        map[string]string // final paths by path
}

func (f fake) checker(strict bool) Checker {
	return Checker{
		Strict: strict,
		FileID: func(p string) (platform.FileIdentity, uint32, error) {
			if err := f.id[p]; err != nil {
				return platform.FileIdentity{}, 0, err
			}
			if f.noID {
				return platform.FileIdentity{}, 0, errNoID
			}
			return platform.FileID(p)
		},
		FinalPath: func(p string) (string, error) {
			if err := f.final[p]; err != nil {
				return "", &fs.PathError{Op: "open", Path: p, Err: err}
			}
			if t, ok := f.to[p]; ok {
				return t, nil
			}
			return platform.FinalPath(p)
		},
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symbolic links not supported here: %v", err)
	}
}

func TestSame(t *testing.T) {
	root, err := platform.FinalPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	x, y, hard := filepath.Join(a, "x"), filepath.Join(b, "y"), filepath.Join(b, "hard")
	for _, d := range []string{a, b} {
		os.Mkdir(d, 0o755)
	}
	for _, p := range []string{x, y} {
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(x, hard); err != nil {
		t.Skipf("hard links not supported here: %v", err)
	}
	direct, chain, mid := filepath.Join(b, "direct"), filepath.Join(b, "chain"), filepath.Join(b, "mid")
	symlink(t, x, direct)
	symlink(t, x, mid)
	symlink(t, mid, chain)
	dead := filepath.Join(b, "dead")
	symlink(t, filepath.Join(root, "missing", "x"), dead)
	denied := fs.ErrPermission
	odd := errors.New("cannot be resolved")

	for _, c := range []struct {
		name     string
		src, dst string
		link     bool
		f        fake
		same     bool
		err      error // the answer is unknown
		strict   error // the same with Strict
	}{
		{name: "two files", src: x, dst: y},
		{name: "hard link", src: x, dst: hard, same: true},
		{name: "no IDs, one path", src: x, dst: x, f: fake{noID: true}, same: true},
		{name: "no IDs, two paths", src: x, dst: y, f: fake{noID: true}},
		{name: "ID denied, one path", src: x, dst: x, f: fake{id: map[string]error{x: denied}}, same: true},
		{name: "ID denied, two paths", src: x, dst: hard, f: fake{id: map[string]error{hard: denied}}, err: denied, strict: denied},
		{name: "folder denied", src: x, dst: y, f: fake{id: map[string]error{x: denied}, final: map[string]error{a: denied}}, err: denied, strict: denied},
		{name: "folder odd", src: x, dst: y, f: fake{noID: true, final: map[string]error{b: odd}}, err: odd, strict: odd},
		{name: "missing", src: filepath.Join(a, "no"), dst: y, strict: fs.ErrNotExist},

		{name: "link to the file", src: direct, dst: x, link: true, same: true},
		{name: "link elsewhere", src: direct, dst: y, link: true},
		{name: "chain, on the way", src: chain, dst: mid, link: true, same: true},
		{name: "dead link", src: dead, dst: y, link: true, strict: fs.ErrNotExist},
		{name: "end denied, target readable", src: direct, dst: x, link: true, f: fake{final: map[string]error{direct: denied}}, same: true},
		{name: "end denied, elsewhere", src: direct, dst: y, link: true, f: fake{final: map[string]error{direct: denied}}, err: denied, strict: denied},
		{name: "target denied", src: direct, dst: x, link: true,
			f:   fake{id: map[string]error{x: denied}, final: map[string]error{direct: denied, a: denied}},
			err: denied, strict: denied},
		{name: "end odd", src: direct, dst: y, link: true, f: fake{final: map[string]error{direct: odd}}, err: odd, strict: odd},
	} {
		for _, strict := range []bool{false, true} {
			want := c.err
			if strict {
				want = c.strict
			}
			same, err := c.f.checker(strict).Same(c.src, c.dst, c.link)
			if same != c.same || !errors.Is(err, want) || (err == nil) != (want == nil) {
				t.Errorf("%s, strict %v: %v, %v; want %v, %v", c.name, strict, same, err, c.same, want)
			}
			var pe *fs.PathError
			if errors.As(err, &pe) {
				t.Errorf("%s: %v names a path", c.name, err)
			}
		}
	}
}

// TestSameLoop: links that lead to each other end the search.
func TestSameLoop(t *testing.T) {
	dir := t.TempDir()
	a, b, y := filepath.Join(dir, "a"), filepath.Join(dir, "b"), filepath.Join(dir, "y")
	os.WriteFile(y, nil, 0o644)
	symlink(t, b, a)
	symlink(t, a, b)
	c := fake{}.checker(false)
	if same, err := c.Same(a, b, true); !same || err != nil {
		t.Errorf("onto the other link: %v, %v", same, err)
	}
	if same, err := c.Same(a, y, true); same || err == nil {
		t.Errorf("onto a file: %v, %v, want unknown", same, err)
	}
}
