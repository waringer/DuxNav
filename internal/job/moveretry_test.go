package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// mergeSetup creates a/dir with a folder sub and files, and the folder dir in
// b with sub and a file of its own, to merge a/dir into.
func mergeSetup(t *testing.T) (root string, s Spec) {
	t.Helper()
	root = t.TempDir()
	write(t, filepath.Join(root, "a", "dir", "f.txt"), "f")
	write(t, filepath.Join(root, "a", "dir", "sub", "1.txt"), "1")
	write(t, filepath.Join(root, "a", "dir", "sub", "2.txt"), "2")
	write(t, filepath.Join(root, "b", "dir", "sub", "own.txt"), "own")
	return root, Spec{Kind: Move, Sources: []string{filepath.Join(root, "a", "dir")}, Dest: filepath.Join(root, "b")}
}

var merged = []string{"a/", "b/", "b/dir/", "b/dir/f.txt=f", "b/dir/sub/", "b/dir/sub/1.txt=1", "b/dir/sub/2.txt=2", "b/dir/sub/own.txt=own"}

// TestMergeMoveElevated: a move into an existing folder asks about a source
// folder that it may not list or, once empty, not remove, and goes on
// elevated.
func TestMergeMoveElevated(t *testing.T) {
	for _, op := range []string{"list", "remove"} {
		t.Run(op, func(t *testing.T) {
			root, s := mergeSetup(t)
			q := newQueue(t, Config{FS: &brokenFS{bad: "sub", ops: op}, Elevate: pipeElevate(t)})
			id := q.Add(s)
			f := failure(t, q, id)
			if !f.CanElevate || f.Path != filepath.Join(root, "a", "dir", "sub") {
				t.Fatalf("failure %+v", f)
			}
			q.Answer(id, RetryElevated)
			noErrors(t, wait(t, q, id))
			wantTree(t, root, merged...)
		})
	}
}

// TestMergeMoveSkipped: skipped, the source folder stays with an error, and
// "Retry failed" moves or removes it.
func TestMergeMoveSkipped(t *testing.T) {
	for _, op := range []string{"list", "remove"} {
		t.Run(op, func(t *testing.T) {
			root, s := mergeSetup(t)
			s.AskErrors = true
			fs := &brokenFS{bad: "sub", ops: op}
			q := newQueue(t, Config{FS: fs})
			id := q.Add(s)
			if f := failure(t, q, id); !f.CanRetry {
				t.Fatalf("failure %+v", f)
			}
			q.Answer(id, SkipError)
			i := wait(t, q, id)
			sub := filepath.Join(root, "a", "dir", "sub")
			if len(i.Errors) != 1 || i.Errors[0].Path != sub || i.Errors[0].Redo == nil {
				t.Fatalf("errors %+v", i.Errors)
			}
			if !exists(sub) {
				t.Fatal("the source folder is gone")
			}
			noErrors(t, retried(t, q, fs, i))
			// The folder above stays (empty), as after other errors.
			wantTree(t, root, slices.Insert(slices.Clone(merged), 1, "a/dir/")...)
		})
	}
}

// partFS lists dir in full but fails at the end, n times from the call after
// the first skip ones on.
type partFS struct {
	brokenFS
	dir     string
	skip, n atomic.Int32
}

func (f *partFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	if err := f.FS.List(ctx, dir, out); err != nil {
		return err
	}
	if dir == f.dir && f.skip.Add(-1) < 0 && f.n.Add(-1) >= 0 {
		return errors.New("server gone")
	}
	return nil
}

// TestMergeMoveListedInPart: what a failed list delivered does not count
// twice after Retry; the list that looks for what is left asks too, and
// without an answer the folder stays.
func TestMergeMoveListedInPart(t *testing.T) {
	for _, c := range []struct {
		name   string
		skip   int32
		answer ErrorAction
	}{
		{"before", 0, Retry},
		{"after", 1, Retry},
		{"after, skipped", 1, SkipError},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, s := mergeSetup(t)
			s.AskErrors = true
			sub := filepath.Join(root, "a", "dir", "sub")
			f := &partFS{dir: sub}
			f.skip.Store(c.skip)
			f.n.Store(1)
			q := newQueue(t, Config{FS: f})
			id := q.Add(s)
			if e := failure(t, q, id); e.Path != sub || !e.CanRetry {
				t.Fatalf("failure %+v", e)
			}
			q.Answer(id, c.answer)
			i := wait(t, q, id)
			if c.answer == Retry {
				noErrors(t, i)
				wantTree(t, root, merged...)
				return
			}
			if len(i.Errors) != 1 || !exists(sub) {
				t.Fatalf("errors %v, source left: %v", i.Errors, exists(sub))
			}
		})
	}
}

// TestRetryFailedKeepBoth: a move that copied its source under a numbered
// name and could not finish repeats the step with that name, not with the
// one of the file that was there.
func TestRetryFailedKeepBoth(t *testing.T) {
	setup := func(t *testing.T) (root string, s Spec, want Item) {
		root = t.TempDir()
		src, dest := filepath.Join(root, "a", "x.txt"), filepath.Join(root, "b")
		write(t, src, "data")
		write(t, filepath.Join(dest, "x.txt"), "foreign")
		return root, Spec{Kind: Move, Sources: []string{src}, Dest: dest}, Item{src, filepath.Join(dest, "x (2).txt")}
	}
	// start runs s, answering its conflict with Keep both.
	start := func(t *testing.T, q *Queue, s Spec) Info {
		t.Helper()
		id := q.Add(s)
		waitConflict(t, q, id)
		q.Resolve(id, Resolution{Policy: KeepBoth})
		return wait(t, q, id)
	}
	again := func(t *testing.T, q *Queue, i Info) int {
		t.Helper()
		id, ok := q.RetryFailed(i.ID)
		if !ok {
			t.Fatalf("nothing to retry: %v", i.Errors)
		}
		return id
	}
	redo := func(t *testing.T, i Info, want Item) {
		t.Helper()
		if len(i.Errors) != 1 || i.Errors[0].Redo == nil || *i.Errors[0].Redo != want {
			t.Fatalf("errors %+v, want redo %v", i.Errors, want)
		}
	}
	// finish repeats the whole move: it asks about the older copy.
	finish := func(t *testing.T, q *Queue, root string, i Info, want Item) {
		t.Helper()
		id := again(t, q, i)
		if c := waitConflict(t, q, id); c.Dst != want.Dst {
			t.Fatalf("conflict with %s, want %s", c.Dst, want.Dst)
		}
		q.Resolve(id, Resolution{Policy: Overwrite})
		noErrors(t, wait(t, q, id))
		wantTree(t, root, "a/", "b/", "b/x (2).txt=edited", "b/x.txt=foreign")
	}
	t.Run("source held", func(t *testing.T) {
		root, s, want := setup(t)
		f := &heldFS{}
		q := newQueue(t, Config{FS: f, Volume: byTop(root)})
		i := start(t, q, s)
		redo(t, i, Item{Src: want.Src})
		f.fixed.Store(true)
		noErrors(t, wait(t, q, again(t, q, i)))
		wantTree(t, root, "a/", "b/", "b/x (2).txt=data", "b/x.txt=foreign")
	})
	t.Run("source held, then changed", func(t *testing.T) {
		root, s, want := setup(t)
		f := &heldFS{}
		q := newQueue(t, Config{FS: f, Volume: byTop(root)})
		i := start(t, q, s)
		write(t, want.Src, "edited")
		f.fixed.Store(true)
		i = wait(t, q, again(t, q, i))
		redo(t, i, want)
		finish(t, q, root, i, want)
	})
	t.Run("source changed", func(t *testing.T) {
		root, s, want := setup(t)
		var once atomic.Bool
		q := newQueue(t, Config{Volume: byTop(root), FS: changeFS{t: t, change: func(t *testing.T, src string) {
			if once.CompareAndSwap(false, true) {
				write(t, src, "edited")
				later := time.Now().Add(time.Hour)
				os.Chtimes(src, later, later)
			}
		}}})
		i := start(t, q, s)
		redo(t, i, want)
		finish(t, q, root, i, want)
	})
	t.Run("not flushed", func(t *testing.T) {
		root, s, want := setup(t)
		q := newQueue(t, Config{FS: &flushFS{fail: true}, Volume: byTop(root)})
		redo(t, start(t, q, s), want)
	})
}
