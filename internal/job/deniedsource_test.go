package job

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// secretFS denies everything below dir, like a folder that only
// administrators may open; dir itself can be seen.
type secretFS struct {
	local.FS
	dir string
}

func (f secretFS) check(paths ...string) error {
	for _, p := range paths {
		if within(p, f.dir) && !samePath(p, f.dir) {
			return &fs.PathError{Op: "open", Path: p, Err: fs.ErrPermission}
		}
	}
	return nil
}

func (f secretFS) Stat(dir, name string) (vfs.Entry, error) {
	if err := f.check(filepath.Join(dir, name)); err != nil {
		return vfs.Entry{}, err
	}
	return f.FS.Stat(dir, name)
}

func (f secretFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	if err := f.check(filepath.Join(dir, "x")); err != nil {
		return err
	}
	return f.FS.List(ctx, dir, out)
}

func (f secretFS) Remove(p string) error {
	if err := f.check(p); err != nil {
		return err
	}
	return f.FS.Remove(p)
}

func (f secretFS) RemoveExact(p string) error {
	if err := f.check(p); err != nil {
		return err
	}
	return f.FS.RemoveExact(p)
}

func (f secretFS) Rename(from, to string) error {
	if err := f.check(from, to); err != nil {
		return err
	}
	return f.FS.Rename(from, to)
}

func (f secretFS) HardLink(src, dst string) error {
	if err := f.check(src, dst); err != nil {
		return err
	}
	return f.FS.HardLink(src, dst)
}

func (f secretFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	if err := f.check(src, dst); err != nil {
		return err
	}
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

// config is that of a queue whose process has the rights of f only.
func (f secretFS) config(t *testing.T) Config {
	return Config{FS: f, Elevate: pipeElevate(t), Stamp: noStamp, FinalPath: func(p string) (string, error) {
		r, err := platform.FinalPath(p)
		if cerr := f.check(p, r); cerr != nil {
			return "", cerr
		}
		return r, err
	}}
}

// lockedDir creates the folder secret with sampleTree in it, which only the
// helper may open, and an empty folder dst beside it.
func lockedDir(t *testing.T) (f secretFS, secret, dst string) {
	t.Helper()
	root := t.TempDir()
	if r, err := platform.FinalPath(root); err == nil {
		root = r // the names FinalPath returns are compared
	}
	secret, dst = filepath.Join(root, "secret"), filepath.Join(root, "dst")
	sample(t, secret)
	if err := os.Mkdir(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	return secretFS{dir: secret}, secret, dst
}

// TestDeniedSource: a source in a folder this process may not open is asked
// about once, and the rest of the job runs elevated.
func TestDeniedSource(t *testing.T) {
	for _, c := range []struct {
		name  string
		spec  Spec
		cross bool
	}{
		{"copy", Spec{Kind: Copy}, false},
		{"move", Spec{Kind: Move}, false},
		{"move between volumes", Spec{Kind: Move}, true},
		{"delete", Spec{Kind: Delete}, false},
		{"link", Spec{Kind: Link, LinkType: LinkHard}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, secret, dst := lockedDir(t)
			cfg := f.config(t)
			if c.cross {
				cfg.Volume = byTop(filepath.Dir(secret))
			}
			q := newQueue(t, cfg)
			s := c.spec
			s.Sources = []string{filepath.Join(secret, "dir"), filepath.Join(secret, "f.txt")}
			if s.Kind == Link {
				s.Sources = s.Sources[1:]
			}
			if s.Kind != Delete {
				s.Dest = dst
			}
			// Without AskErrors too: the answer may be to run elevated.
			id := q.Add(s)
			if g := failure(t, q, id); !g.CanElevate || !g.CanRetry || g.Path != s.Sources[0] {
				t.Fatalf("failure %+v: want CanElevate for %s", g, s.Sources[0])
			}
			q.Answer(id, RetryElevated)
			i := wait(t, q, id)
			noErrors(t, i)
			if !i.Elevated {
				t.Error("Info.Elevated not set")
			}
			left, got := fmt.Sprint(tree(t, secret)), fmt.Sprint(tree(t, dst))
			all, none := fmt.Sprint(sampleTree), fmt.Sprint([]string(nil))
			switch s.Kind {
			case Copy:
				if left != all || got != all {
					t.Errorf("left %s, copied %s", left, got)
				}
			case Move:
				if left != none || got != all {
					t.Errorf("left %s, moved %s", left, got)
				}
			case Delete:
				if left != none {
					t.Errorf("left %s", left)
				}
			case Link:
				a, _ := os.Stat(s.Sources[0])
				b, err := os.Stat(filepath.Join(dst, "f.txt"))
				if err != nil || !os.SameFile(a, b) {
					t.Errorf("no hard link: %v", err)
				}
			}
		})
	}
}

// TestDeniedSourceSkipped: skipped, also after a declined UAC prompt, a
// denied source stays with an error, and nothing else happens.
func TestDeniedSourceSkipped(t *testing.T) {
	for _, declined := range []bool{false, true} {
		for _, kind := range []Kind{Copy, Move, Delete} {
			f, secret, dst := lockedDir(t)
			before := tree(t, filepath.Dir(secret))
			cfg := f.config(t)
			el := &fakeElevate{err: errors.New("declined")}
			cfg.Elevate = el.get
			q := newQueue(t, cfg)
			src := filepath.Join(secret, "dir")
			id := q.Add(Spec{Kind: kind, AskErrors: true, Sources: []string{src}, Dest: dst})
			g := failure(t, q, id)
			if declined {
				q.Answer(id, RetryElevated)
				for g.ElevateErr == nil {
					waitAnswered(t, q, id, &Failure{})
					g = failure(t, q, id)
				}
			}
			q.Answer(id, SkipError)
			i := wait(t, q, id)
			if len(i.Errors) != 1 || i.Errors[0].Path != src || !errors.Is(i.Errors[0].Err, fs.ErrPermission) || i.Elevated {
				t.Errorf("%v, declined %v: errors %v, elevated %v", kind, declined, i.Errors, i.Elevated)
			}
			if got := tree(t, filepath.Dir(secret)); !slices.Equal(got, before) {
				t.Errorf("%v, declined %v: changed to %v", kind, declined, got)
			}
		}
	}
}

// TestMissingSourceNoRetry: a source that is gone cannot be retried; rights
// would not help.
func TestMissingSourceNoRetry(t *testing.T) {
	root := t.TempDir()
	el := &fakeElevate{}
	q := newQueue(t, Config{Elevate: el.get})
	for _, s := range []Spec{{Kind: Copy, Dest: root}, {Kind: Delete}, {Kind: Link, LinkType: LinkHard, Dest: root}} {
		s.AskErrors, s.Sources = true, []string{filepath.Join(root, "gone")}
		id := q.Add(s)
		if f := failure(t, q, id); f.CanRetry || f.CanElevate {
			t.Errorf("%v: failure %+v", s.Kind, f)
		}
		q.Answer(id, SkipError)
		wait(t, q, id)
	}
}

// noIntoFS is a helper that cannot tell where paths lead.
type noIntoFS struct{ local.FS }

// TestDeniedFolderUnchecked: a folder of which nobody can tell whether the
// target lies in it is not copied, and the job does not ask for ever.
func TestDeniedFolderUnchecked(t *testing.T) {
	f, secret, dst := lockedDir(t)
	cfg := f.config(t)
	cfg.Elevate = func(context.Context, elevate.Roots) (FS, func(), error) { return noIntoFS{}, func() {}, nil }
	q := newQueue(t, cfg)
	id := q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(secret, "dir")}, Dest: dst})
	failure(t, q, id)
	q.Answer(id, RetryElevated)
	i := wait(t, q, id)
	if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, errUnsupported) {
		t.Errorf("errors %v", i.Errors)
	}
	if got := tree(t, dst); len(got) != 0 {
		t.Errorf("copied %v", got)
	}
}

// TestDeniedFolderItself: the denied folder is the source itself. It can be
// seen in its folder, but not opened to check where it lies; that is asked
// about, too.
func TestDeniedFolderItself(t *testing.T) {
	for _, kind := range []Kind{Copy, Move} {
		f, secret, dst := lockedDir(t)
		cfg := f.config(t)
		final := cfg.FinalPath
		cfg.FinalPath = func(p string) (string, error) {
			if samePath(p, secret) {
				return "", &fs.PathError{Op: "open", Path: p, Err: fs.ErrPermission}
			}
			return final(p)
		}
		q := newQueue(t, cfg)
		id := q.Add(Spec{Kind: kind, Sources: []string{secret}, Dest: dst})
		if g := failure(t, q, id); !g.CanElevate || g.Path != secret {
			t.Fatalf("%v: failure %+v: want CanElevate", kind, g)
		}
		q.Answer(id, RetryElevated)
		noErrors(t, wait(t, q, id))
		if got := fmt.Sprint(tree(t, filepath.Join(dst, "secret"))); got != fmt.Sprint(sampleTree) {
			t.Errorf("%v: got %s", kind, got)
		}
		if _, err := os.Stat(secret); (err == nil) != (kind == Copy) {
			t.Errorf("%v: source: %v", kind, err)
		}
	}
}
