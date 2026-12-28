package job

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/stage"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// originMarks are the marks stage.Stage gives for paths; empty ones for a
// path that is missing.
func originMarks(t *testing.T, paths ...string) []stage.Marks {
	t.Helper()
	var out []stage.Marks
	for _, p := range paths {
		m := stage.Marks{}
		filepath.WalkDir(p, func(e string, _ fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(p, e)
			if rel == "." {
				rel = ""
			}
			s, err := platform.Stamp(e)
			if err != nil {
				t.Fatal(err)
			}
			m[rel] = s
			return nil
		})
		out = append(out, m)
	}
	return out
}

// originConfig is config for originals of a staged move: what was staged could
// be read, so only removing it is denied, not its stamp.
func (f secretFS) originConfig(t *testing.T) Config {
	cfg := f.config(t)
	cfg.Stamp = platform.Stamp
	return cfg
}

// stagedMove is the Move of a drop from the locked folder secret of f: its
// sample is staged, readable, beside it.
func stagedMove(t *testing.T, secret, dst string) Spec {
	t.Helper()
	staging := filepath.Join(filepath.Dir(secret), "staged")
	sample(t, staging)
	s := Spec{Kind: Move, Dest: dst, Staged: staging, Policy: Skip}
	for _, n := range []string{"dir", "f.txt"} {
		s.Sources = append(s.Sources, filepath.Join(staging, n))
		s.Origins = append(s.Origins, filepath.Join(secret, n))
	}
	s.OriginMarks = originMarks(t, s.Origins...)
	return s
}

// TestDeniedOrigins: denied originals are asked about once, then the helper
// removes them all.
func TestDeniedOrigins(t *testing.T) {
	f, secret, dst := lockedDir(t)
	os.Chmod(filepath.Join(secret, "dir", "a.txt"), 0o444)
	q := newQueue(t, f.originConfig(t))
	s := stagedMove(t, secret, dst)
	id := q.Add(s)
	if g := failure(t, q, id); !g.CanElevate || g.Path != s.Origins[0] {
		t.Fatalf("failure %+v: want CanElevate for %s", g, s.Origins[0])
	}
	q.Answer(id, RetryElevated)
	noErrors(t, wait(t, q, id)) // a second question would never end
	if got := tree(t, secret); len(got) != 0 {
		t.Errorf("originals left: %v", got)
	}
	if got := tree(t, dst); !slices.Equal(got, sampleTree) {
		t.Errorf("moved %v", got)
	}
}

// TestDeniedOriginsKept: skipped, also after a declined UAC prompt, or
// cancelled in the question, the originals stay, each with one error if it
// was asked about.
func TestDeniedOriginsKept(t *testing.T) {
	for _, c := range []string{"skip", "declined", "cancel"} {
		t.Run(c, func(t *testing.T) {
			f, secret, dst := lockedDir(t)
			cfg := f.originConfig(t)
			if c == "declined" {
				cfg.Elevate = func(context.Context, elevate.Roots) (FS, func(), error) { return nil, nil, ErrElevationDeclined }
			}
			q := newQueue(t, cfg)
			s := stagedMove(t, secret, dst)
			s.Sources, s.Origins = s.Sources[:1], s.Origins[:1]
			id := q.Add(s)
			g := failure(t, q, id)
			switch c {
			case "declined":
				q.Answer(id, RetryElevated)
				for g.ElevateErr == nil {
					g = failure(t, q, id)
				}
				fallthrough
			case "skip":
				q.Answer(id, SkipError)
			case "cancel":
				q.Cancel(id)
			}
			i := wait(t, q, id)
			if len(i.Errors) != 1 || i.Errors[0].Path != s.Origins[0] || !errors.Is(i.Errors[0].Err, fs.ErrPermission) {
				t.Errorf("errors %v, want one for %s", i.Errors, s.Origins[0])
			}
			if got := tree(t, secret); !slices.Equal(got, sampleTree) {
				t.Errorf("originals changed: %v", got)
			}
			if !exists(filepath.Join(dst, "dir", "sub", "b.txt")) {
				t.Error("not moved")
			}
		})
	}
}

// TestDeniedOriginOfSkipped: a source that was not moved keeps its
// original, also when the job runs elevated.
func TestDeniedOriginOfSkipped(t *testing.T) {
	f, secret, dst := lockedDir(t)
	write(t, filepath.Join(dst, "f.txt"), "old")
	q := newQueue(t, f.originConfig(t))
	id := q.Add(stagedMove(t, secret, dst))
	failure(t, q, id)
	q.Answer(id, RetryElevated)
	noErrors(t, wait(t, q, id))
	if got := tree(t, secret); !slices.Equal(got, []string{"f.txt=f"}) {
		t.Errorf("originals left: %v, want f.txt only", got)
	}
}

// busyFS cannot remove files named busy, and is denied those named denied.
type busyFS struct{ local.FS }

var errBusy = errors.New("in use")

func (f busyFS) Remove(p string) error {
	switch filepath.Base(p) {
	case "busy":
		return errBusy
	case "denied":
		return &fs.PathError{Op: "remove", Path: p, Err: fs.ErrPermission}
	}
	return f.FS.Remove(p)
}

func (f busyFS) RemoveExact(p string) error { return f.Remove(p) }

// TestOriginErrors: only a missing right is asked about, also if another
// error comes first; the rest of the original goes. A missing original is
// no error.
func TestOriginErrors(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []string
		ask   bool
		left  []string
	}{
		{"gone", nil, false, nil},
		{"busy", []string{"a", "busy", "z"}, false, []string{"dir/", "dir/busy=x"}},
		{"busy and denied", []string{"busy", "denied", "z"}, true, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			staging, orig, dst := filepath.Join(root, "staged"), filepath.Join(root, "orig"), filepath.Join(root, "dst")
			sample(t, staging)
			os.Mkdir(dst, 0o755)
			for _, n := range c.files {
				write(t, filepath.Join(orig, "dir", n), "x")
			}
			q := newQueue(t, Config{FS: busyFS{}, Elevate: pipeElevate(t)})
			id := q.Add(Spec{Kind: Move, AskErrors: true, Sources: []string{filepath.Join(staging, "dir")}, Dest: dst,
				Staged: staging, Origins: []string{filepath.Join(orig, "dir")}, OriginMarks: originMarks(t, filepath.Join(orig, "dir"))})
			if c.ask {
				failure(t, q, id)
				q.Answer(id, RetryElevated)
			}
			i := wait(t, q, id)
			if c.left == nil {
				noErrors(t, i)
			} else if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, errBusy) {
				t.Errorf("errors %v, want one: %v", i.Errors, errBusy)
			}
			if got := tree(t, orig); !slices.Equal(got, c.left) {
				t.Errorf("left %v, want %v", got, c.left)
			}
		})
	}
}
