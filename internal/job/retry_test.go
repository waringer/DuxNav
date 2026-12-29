package job

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// brokenFS fails the operations in ops ("copy remove mkdir rename list")
// on entries named bad until fixed is set.
type brokenFS struct {
	local.FS
	bad, ops string
	fixed    atomic.Bool
}

func (f *brokenFS) broken(op, p string) bool {
	return !f.fixed.Load() && filepath.Base(p) == f.bad && strings.Contains(f.ops, op)
}

func (f *brokenFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	if f.broken("copy", src) {
		return os.ErrPermission
	}
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

func (f *brokenFS) Remove(p string) error {
	if f.broken("remove", p) {
		return os.ErrPermission
	}
	return f.FS.Remove(p)
}

func (f *brokenFS) Mkdir(p string) error {
	if f.broken("mkdir", p) {
		return os.ErrPermission
	}
	return f.FS.Mkdir(p)
}

func (f *brokenFS) Rename(from, to string) error {
	if f.broken("rename", from) {
		return os.ErrPermission
	}
	return f.FS.Rename(from, to)
}

func (f *brokenFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	if f.broken("list", dir) {
		return os.ErrPermission
	}
	return f.FS.List(ctx, dir, out)
}

// retried fixes fs, retries the failed steps of i and returns the new job.
func retried(t *testing.T, q *Queue, fs *brokenFS, i Info) Info {
	t.Helper()
	fs.fixed.Store(true)
	id, ok := q.RetryFailed(i.ID)
	if !ok {
		t.Fatalf("nothing to retry: %v", i.Errors)
	}
	if slices.ContainsFunc(q.Snapshot(), func(s Info) bool { return s.ID == i.ID }) {
		t.Fatal("the retried job is still there")
	}
	return wait(t, q, id)
}

func TestRetryFailed(t *testing.T) {
	sources := func(src string) []string { return []string{filepath.Join(src, "dir"), filepath.Join(src, "f.txt")} }
	setup := func(t *testing.T) (src, dst string) {
		root := t.TempDir()
		src, dst = filepath.Join(root, "a"), filepath.Join(root, "b")
		sample(t, src)
		os.Mkdir(dst, 0o755)
		return src, dst
	}
	t.Run("copy file", func(t *testing.T) {
		src, dst := setup(t)
		fs := &brokenFS{bad: "b.txt", ops: "copy"}
		q := newQueue(t, Config{FS: fs})
		i := run(t, q, Spec{Kind: Copy, Sources: sources(src), Dest: dst})
		want := Item{filepath.Join(src, "dir", "sub", "b.txt"), filepath.Join(dst, "dir", "sub", "b.txt")}
		if len(i.Errors) != 1 || i.Errors[0].Redo == nil || *i.Errors[0].Redo != want {
			t.Fatalf("errors %+v", i.Errors)
		}
		r := retried(t, q, fs, i)
		noErrors(t, r)
		if got := tree(t, dst); !slices.Equal(got, sampleTree) {
			t.Fatalf("dst %v", got)
		}
		if r.Files != 1 || !slices.Equal(r.Results, []string{want.Dst}) || r.Spec.Dest != dst ||
			!slices.Equal(r.Spec.Sources, []string{want.Src}) {
			t.Fatalf("retry %+v", r)
		}
	})
	t.Run("copy folder", func(t *testing.T) {
		src, dst := setup(t)
		fs := &brokenFS{bad: "sub", ops: "mkdir"}
		q := newQueue(t, Config{FS: fs})
		i := run(t, q, Spec{Kind: Copy, Sources: sources(src), Dest: dst})
		if len(i.Errors) != 1 || slices.Contains(tree(t, dst), "dir/sub/") {
			t.Fatalf("errors %v, dst %v", i.Errors, tree(t, dst))
		}
		noErrors(t, retried(t, q, fs, i))
		if got := tree(t, dst); !slices.Equal(got, sampleTree) {
			t.Fatalf("dst %v", got)
		}
	})
	t.Run("copy unlisted folder", func(t *testing.T) {
		src, dst := setup(t)
		fs := &brokenFS{bad: "sub", ops: "list"}
		q := newQueue(t, Config{FS: fs})
		i := run(t, q, Spec{Kind: Copy, Sources: sources(src), Dest: dst})
		if len(i.Errors) != 1 {
			t.Fatalf("errors %v", i.Errors)
		}
		noErrors(t, retried(t, q, fs, i))
		if got := tree(t, dst); !slices.Equal(got, sampleTree) {
			t.Fatalf("dst %v", got)
		}
	})
	t.Run("move source left", func(t *testing.T) {
		src, dst := setup(t)
		fs := &brokenFS{bad: "b.txt", ops: "remove"}
		q := newQueue(t, Config{FS: fs, Volume: byTop(filepath.Dir(src))})
		i := run(t, q, Spec{Kind: Move, Sources: sources(src), Dest: dst})
		if len(i.Errors) != 1 || *i.Errors[0].Redo != (Item{Src: filepath.Join(src, "dir", "sub", "b.txt")}) {
			t.Fatalf("errors %+v", i.Errors)
		}
		// The copy exists: no conflict question, only the source goes.
		noErrors(t, retried(t, q, fs, i))
		if got := tree(t, dst); !slices.Equal(got, sampleTree) {
			t.Fatalf("dst %v", got)
		}
		// The folders kept for it stay (empty).
		if got := tree(t, src); !slices.Equal(got, []string{"dir/", "dir/sub/"}) {
			t.Fatalf("src %v", got)
		}
	})
	t.Run("move rename", func(t *testing.T) {
		src, dst := setup(t)
		fs := &brokenFS{bad: "f.txt", ops: "rename"}
		q := newQueue(t, Config{FS: fs})
		i := run(t, q, Spec{Kind: Move, Sources: sources(src), Dest: dst})
		if len(i.Errors) != 1 {
			t.Fatalf("errors %v", i.Errors)
		}
		noErrors(t, retried(t, q, fs, i))
		if got := tree(t, dst); !slices.Equal(got, sampleTree) {
			t.Fatalf("dst %v", got)
		}
		if got := tree(t, src); len(got) != 0 {
			t.Fatalf("src %v", got)
		}
	})
	t.Run("delete", func(t *testing.T) {
		root := t.TempDir()
		sample(t, root)
		fs := &brokenFS{bad: "b.txt", ops: "remove"}
		q := newQueue(t, Config{FS: fs})
		i := run(t, q, Spec{Kind: Delete, Sources: sources(root)})
		if len(i.Errors) != 1 || *i.Errors[0].Redo != (Item{Src: filepath.Join(root, "dir")}) {
			t.Fatalf("errors %+v", i.Errors)
		}
		noErrors(t, retried(t, q, fs, i))
		if got := tree(t, root); len(got) != 0 {
			t.Fatalf("left %v", got)
		}
	})
	t.Run("recycle", func(t *testing.T) {
		root := t.TempDir()
		write(t, filepath.Join(root, "x.txt"), "x")
		write(t, filepath.Join(root, "y.txt"), "y")
		var broken atomic.Bool
		broken.Store(true)
		q := newQueue(t, Config{Recycle: func(_ context.Context, ps []string, _ func(string, string)) error {
			for _, p := range ps {
				if broken.Load() && filepath.Base(p) == "y.txt" {
					return os.ErrPermission
				}
			}
			for _, p := range ps {
				testtemp.Remove(p)
			}
			return nil
		}})
		i := run(t, q, Spec{Kind: Recycle, Sources: []string{filepath.Join(root, "x.txt"), filepath.Join(root, "y.txt")}})
		// One error for the source that is left, not one for the whole call.
		if len(i.Errors) != 1 || i.Errors[0].Path != filepath.Join(root, "y.txt") || i.Errors[0].Redo == nil {
			t.Fatalf("errors %+v", i.Errors)
		}
		broken.Store(false)
		id, ok := q.RetryFailed(i.ID)
		if !ok {
			t.Fatal("nothing to retry")
		}
		noErrors(t, wait(t, q, id))
		if got := tree(t, root); len(got) != 0 {
			t.Fatalf("left %v", got)
		}
	})
	t.Run("not repeatable", func(t *testing.T) {
		root := t.TempDir()
		os.Mkdir(filepath.Join(root, "d"), 0o755)
		q := newQueue(t, Config{})
		i := run(t, q, Spec{Kind: Copy, Sources: []string{filepath.Join(root, "d")}, Dest: filepath.Join(root, "d")})
		if len(i.Errors) != 1 || i.Errors[0].Redo != nil {
			t.Fatalf("errors %+v", i.Errors)
		}
		if _, ok := q.RetryFailed(i.ID); ok {
			t.Fatal("retried an error without Redo")
		}
		if !slices.ContainsFunc(q.Snapshot(), func(s Info) bool { return s.ID == i.ID }) {
			t.Fatal("the job was dropped")
		}
	})
}

func TestRedoItems(t *testing.T) {
	it := func(src, dst string) Item { return Item{testtemp.Path(src), testtemp.Path(dst)} }
	e := func(src, dst string) Error { i := it(src, dst); return Error{Redo: &i} }
	got := redoItems([]Error{
		e(`C:\a\x`, `D:\x`),
		e(`C:\a\x\y`, `D:\x\y`), // within the first
		e(`C:\a\x`, `D:\x`),     // again
		e(`C:\a\x\z`, ``),       // a removal is not covered by a copy
		e(`C:\a\x\z\w`, ``),     // within that removal
		e(`C:\a\xy`, `D:\xy`),   // only a common prefix
		{},                      // no Redo
	})
	want := []Item{it(`C:\a\x`, `D:\x`), it(`C:\a\x\z`, ``), it(`C:\a\xy`, `D:\xy`)}
	if !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestCopyItems(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "a"), filepath.Join(root, "b")
	sample(t, src)
	os.Mkdir(dst, 0o755)
	q := newQueue(t, Config{})
	noErrors(t, run(t, q, Spec{Kind: Copy, Dest: dst, Items: []Item{
		{filepath.Join(src, "f.txt"), filepath.Join(dst, "g.txt")},
		{filepath.Join(src, "dir", "sub"), filepath.Join(dst, "s")},
	}}))
	if got := tree(t, dst); !slices.Equal(got, []string{"g.txt=f", "s/", "s/b.txt=b"}) {
		t.Fatalf("dst %v", got)
	}
}
