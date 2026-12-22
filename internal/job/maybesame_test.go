package job

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// noAccess is a Config whose process may not look into the folder priv: no
// IDs, no resolved paths for it or for links that lead there.
func noAccess(priv string) Config {
	leads := func(p string) bool {
		if within(p, priv) {
			return true
		}
		t, err := os.Readlink(p)
		return err == nil && within(t, priv)
	}
	return Config{
		FileID: func(p string) (platform.FileIdentity, uint32, error) {
			if within(p, priv) {
				return platform.FileIdentity{}, 0, fs.ErrPermission
			}
			return platform.FileID(p)
		},
		FinalPath: func(p string) (string, error) {
			if leads(p) {
				return "", fs.ErrPermission
			}
			return platform.FinalPath(p)
		},
	}
}

// answered runs s and gives the answers to its questions, in order; each
// question must be of ErrMaybeSame. It wants one question per answer.
func answered(t *testing.T, q *Queue, s Spec, answers ...ErrorAction) Info {
	t.Helper()
	id := q.Add(s)
	var last *Failure
	for n, a := range answers {
		f := failure(t, q, id)
		for f == last { // the job has not taken the answer yet
			runtime.Gosched()
			f = failure(t, q, id)
		}
		last = f
		if !errors.Is(f.Err, ErrMaybeSame) || !f.CanForce || !f.CanRetry {
			t.Fatalf("question %d: %+v", n, f)
		}
		q.Answer(id, a)
	}
	return wait(t, q, id)
}

// TestMaybeSame: where the job may not see whether a link leads to the
// target, it does not replace the target unasked; the elevated helper can
// tell.
func TestMaybeSame(t *testing.T) {
	for _, k := range overwriteKinds {
		// The link leads to the target in priv, or to another file there.
		setup := func(t *testing.T, own bool) (cfg Config, s Spec, dst string) {
			root := t.TempDir()
			priv := filepath.Join(root, "priv")
			file := filepath.Join(priv, "x.txt")
			write(t, file, "data")
			dst = file
			if !own {
				dst = filepath.Join(root, "b", "x.txt")
				write(t, dst, "data")
			}
			src := filepath.Join(root, "a", "x.txt")
			symlink(t, file, src)
			cfg = noAccess(priv)
			if k.cross {
				cfg.Volume = byTop(root)
			}
			return cfg, Spec{Kind: k.kind, Sources: []string{src}, Dest: filepath.Dir(dst), Policy: Overwrite}, dst
		}
		kept := func(t *testing.T, i Info, dst string, want error, asked bool) {
			t.Helper()
			if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, want) || i.Errors[0].Asked != asked || i.Errors[0].Redo == nil {
				t.Errorf("errors %+v, want %v", i.Errors, want)
			}
			if fi, err := os.Lstat(dst); err != nil || !fi.Mode().IsRegular() {
				t.Fatalf("the target is gone: %v, %v", fi, err)
			}
			if _, err := os.Readlink(i.Spec.Sources[0]); err != nil {
				t.Errorf("the source is gone: %v", err)
			}
			if l := leftovers(t, filepath.Dir(dst)); len(l) > 0 {
				t.Errorf("left %v", l)
			}
		}
		replaced := func(t *testing.T, i Info, dst string) {
			t.Helper()
			noErrors(t, i)
			if _, err := os.Readlink(dst); err != nil {
				t.Errorf("not replaced: %v", err)
			}
		}
		t.Run(k.name+"/unasked", func(t *testing.T) {
			cfg, s, dst := setup(t, true)
			kept(t, run(t, newQueue(t, cfg), s), dst, ErrMaybeSame, false)
		})
		t.Run(k.name+"/skip", func(t *testing.T) {
			cfg, s, dst := setup(t, true)
			s.AskErrors = true
			kept(t, answered(t, newQueue(t, cfg), s, SkipError), dst, ErrMaybeSame, true)
		})
		t.Run(k.name+"/force", func(t *testing.T) {
			cfg, s, dst := setup(t, false)
			s.AskErrors = true
			replaced(t, answered(t, newQueue(t, cfg), s, Force), dst)
		})
		t.Run(k.name+"/helper, same", func(t *testing.T) {
			cfg, s, dst := setup(t, true)
			cfg.Elevate = pipeElevate(t)
			kept(t, answered(t, newQueue(t, cfg), s, RetryElevated), dst, errSameFile, false)
		})
		t.Run(k.name+"/helper, other", func(t *testing.T) {
			cfg, s, dst := setup(t, false)
			cfg.Elevate = pipeElevate(t)
			replaced(t, answered(t, newQueue(t, cfg), s, RetryElevated), dst)
		})
		t.Run(k.name+"/helper cannot tell", func(t *testing.T) {
			cfg, s, dst := setup(t, true)
			s.AskErrors = true
			cfg.Elevate = pipeElevateFS(t, deniedSame{})
			kept(t, answered(t, newQueue(t, cfg), s, RetryElevated, SkipError), dst, ErrMaybeSame, true)
		})
		t.Run(k.name+"/old helper", func(t *testing.T) {
			cfg, s, dst := setup(t, true)
			s.AskErrors = true
			cfg.Elevate = pipeElevateFS(t, struct{ elevate.FS }{local.FS{}})
			kept(t, answered(t, newQueue(t, cfg), s, RetryElevated, SkipError), dst, ErrMaybeSame, true)
		})
	}
}

// deniedSame is a helper that may not look either.
type deniedSame struct{ local.FS }

func (deniedSame) SameFile(string, string, bool) (bool, error) { return false, os.ErrPermission }

// TestMaybeSameFiles: ordinary files that differ in size or time are two,
// also where nothing else can be read; those that look the same are asked
// about.
func TestMaybeSameFiles(t *testing.T) {
	for _, k := range overwriteKinds {
		for _, differ := range []bool{true, false} {
			root := t.TempDir()
			src, dst := filepath.Join(root, "a", "x.txt"), filepath.Join(root, "b", "x.txt")
			write(t, src, "new")
			write(t, dst, "old")
			cfg := noAccess(root)
			if k.cross {
				cfg.Volume = byTop(root)
			}
			cfg.FS = sameTimeFS{}
			if differ {
				write(t, src, "newer")
			}
			i := run(t, newQueue(t, cfg), Spec{Kind: k.kind, Sources: []string{src}, Dest: filepath.Dir(dst), Policy: Overwrite})
			b, _ := os.ReadFile(dst)
			if differ {
				noErrors(t, i)
				if string(b) != "newer" {
					t.Errorf("%s: target reads %q", k.name, b)
				}
			} else if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, ErrMaybeSame) || string(b) != "old" {
				t.Errorf("%s: errors %v, target reads %q", k.name, i.Errors, b)
			}
		}
	}
}

// sameTimeFS reports the same times for every entry.
type sameTimeFS struct{ local.FS }

func (f sameTimeFS) Stat(dir, name string) (vfs.Entry, error) {
	e, err := f.FS.Stat(dir, name)
	e.ModTime, e.Created = 1, 1
	return e, err
}

// blindFS may not look into the folder priv or write to it.
type blindFS struct {
	local.FS
	priv string
}

func (f blindFS) Stat(dir, name string) (vfs.Entry, error) {
	e, err := f.FS.Stat(dir, name)
	if err == nil && within(dir, f.priv) {
		return vfs.Entry{}, fs.ErrPermission
	}
	return e, err
}

func (f blindFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	if within(dst, f.priv) {
		return fs.ErrPermission
	}
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

func (f blindFS) Rename(from, to string) error {
	if within(to, f.priv) {
		return fs.ErrPermission
	}
	return f.FS.Rename(from, to)
}

// TestUnreadableTarget: a target the job may not see is not taken for
// missing: once the job runs elevated, it is a conflict like any other.
func TestUnreadableTarget(t *testing.T) {
	for _, k := range overwriteKinds {
		for _, link := range []bool{false, true} {
			root := t.TempDir()
			priv := filepath.Join(root, "priv")
			src, dst := filepath.Join(root, "a", "x.txt"), filepath.Join(priv, "x.txt")
			write(t, dst, "data")
			want, policy := error(nil), Skip
			if link { // and it leads to the target
				symlink(t, dst, src)
				want, policy = errSameFile, Overwrite
			} else {
				write(t, src, "new")
			}
			cfg := noAccess(priv)
			cfg.FS, cfg.Elevate = blindFS{priv: priv}, pipeElevate(t)
			if k.cross {
				cfg.Volume = byTop(root)
			}
			q := newQueue(t, cfg)
			id := q.Add(Spec{Kind: k.kind, Sources: []string{src}, Dest: priv, Policy: policy})
			if f := failure(t, q, id); !f.CanElevate {
				t.Fatalf("%s: failure %+v", k.name, f)
			}
			q.Answer(id, RetryElevated)
			i := wait(t, q, id)
			if want == nil {
				noErrors(t, i)
			} else if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, want) {
				t.Errorf("%s, link %v: errors %v", k.name, link, i.Errors)
			}
			if b, err := os.ReadFile(dst); err != nil || string(b) != "data" {
				t.Errorf("%s, link %v: target reads %q, %v", k.name, link, b, err)
			}
		}
	}
}

// TestSnapshotErrors: snapshots share the errors of a job instead of
// copying them, and an older one does not change with further errors.
func TestSnapshotErrors(t *testing.T) {
	allocs := func(n int) float64 {
		j := undoJob()
		defer j.cancel()
		for range n {
			j.addError(Error{Path: "a", Err: errNoID})
		}
		return testing.AllocsPerRun(20, func() { j.info() })
	}
	if few, many := allocs(0), allocs(10_000); many > few {
		t.Errorf("a snapshot allocates %v times with 10000 errors, %v without", many, few)
	}
	j := undoJob()
	defer j.cancel()
	for range 5 { // leaves room in the slice
		j.addError(Error{Path: "a", Err: errNoID})
	}
	old := j.info().Errors
	mine := append(old, Error{Path: "mine"})
	j.addError(Error{Path: "b", Err: errNoID})
	if len(old) != 5 || mine[5].Path != "mine" || j.info().Errors[5].Path != "b" {
		t.Errorf("old %v, appended to it %v, now %v", old, mine, j.info().Errors)
	}
}
