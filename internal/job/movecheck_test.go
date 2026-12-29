package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// changeFS changes the source after copying it, as a program writing it
// during the copy would.
type changeFS struct {
	local.FS
	change func(t *testing.T, src string)
	t      *testing.T
}

func (f changeFS) CopyFile(ctx context.Context, src, dst string, overwrite bool, progress func(done, total int64)) error {
	err := f.FS.CopyFile(ctx, src, dst, overwrite, progress)
	if err == nil {
		f.change(f.t, src)
	}
	return err
}

// flushFS counts the flushes; with fail they fail.
type flushFS struct {
	local.FS
	n    atomic.Int32
	fail bool
}

func (f *flushFS) Flush(path string) error {
	f.n.Add(1)
	if f.fail {
		return errors.New("flush failed")
	}
	return f.FS.Flush(path)
}

// TestMoveKeepsChangedSource: a move between volumes keeps a source that
// changed while it was copied (written, touched, or replaced by a save
// through a rename), reports it with the move to repeat, and leaves the
// copy with a step of Undo that removes it.
func TestMoveKeepsChangedSource(t *testing.T) {
	old := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, c := range []struct {
		name   string
		change func(t *testing.T, src string)
		want   string
	}{
		{"written", func(t *testing.T, src string) {
			f, err := os.OpenFile(src, os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				t.Error(err)
				return
			}
			f.WriteString("+more")
			f.Close()
		}, "data+more"},
		{"touched", func(t *testing.T, src string) {
			if err := os.Chtimes(src, old.Add(time.Hour), old.Add(time.Hour)); err != nil {
				t.Error(err)
			}
		}, "data"},
		{"replaced", func(t *testing.T, src string) {
			tmp := src + ".tmp"
			os.WriteFile(tmp, []byte("data"), 0o644)
			os.Chtimes(tmp, old, old)
			if err := testtemp.Rename(tmp, src); err != nil {
				t.Error(err)
			}
		}, "data"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			src, dest := filepath.Join(root, "a", "x.txt"), filepath.Join(root, "b")
			write(t, src, "data")
			os.Chtimes(src, old, old)
			os.MkdirAll(dest, 0o755)
			q := newQueue(t, Config{FS: changeFS{change: c.change, t: t}, Volume: byTop(root)})
			i := run(t, q, Spec{Kind: Move, Sources: []string{src}, Dest: dest})
			if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, errSourceChanged) || i.Errors[0].Redo == nil {
				t.Fatalf("errors %v", i.Errors)
			}
			wantTree(t, root, "a/", "a/x.txt="+c.want, "b/", "b/x.txt=data")
			dst := filepath.Join(dest, "x.txt")
			if len(i.Undo) != 1 || i.Undo[0].Op != UndoRecycle || i.Undo[0].To != dst {
				t.Fatalf("undo %+v", i.Undo)
			}
		})
	}
}

// TestMoveFlushes: a move between volumes writes each copy to the disk
// before it removes the source; a copy does not.
func TestMoveFlushes(t *testing.T) {
	for _, c := range []struct {
		kind Kind
		n    int32
		want []string
	}{
		{Move, 2, []string{"a/", "b/", "b/x.txt=x", "b/y.txt=y"}},
		{Copy, 0, []string{"a/", "a/x.txt=x", "a/y.txt=y", "b/", "b/x.txt=x", "b/y.txt=y"}},
	} {
		t.Run(c.kind.String(), func(t *testing.T) {
			root := t.TempDir()
			a, dest := filepath.Join(root, "a"), filepath.Join(root, "b")
			write(t, filepath.Join(a, "x.txt"), "x")
			write(t, filepath.Join(a, "y.txt"), "y")
			os.MkdirAll(dest, 0o755)
			fsys := &flushFS{}
			q := newQueue(t, Config{FS: fsys, Volume: byTop(root)})
			noErrors(t, run(t, q, Spec{Kind: c.kind, Sources: []string{filepath.Join(a, "x.txt"), filepath.Join(a, "y.txt")}, Dest: dest}))
			if n := fsys.n.Load(); n != c.n {
				t.Fatalf("%d flushes, want %d", n, c.n)
			}
			wantTree(t, root, c.want...)
		})
	}
}

// TestMoveFlushFails: a copy that cannot be written to the disk keeps its
// source.
func TestMoveFlushFails(t *testing.T) {
	root := t.TempDir()
	src, dest := filepath.Join(root, "a", "x.txt"), filepath.Join(root, "b")
	write(t, src, "data")
	os.MkdirAll(dest, 0o755)
	q := newQueue(t, Config{FS: &flushFS{fail: true}, Volume: byTop(root)})
	i := run(t, q, Spec{Kind: Move, Sources: []string{src}, Dest: dest})
	if len(i.Errors) != 1 {
		t.Fatalf("errors %v", i.Errors)
	}
	wantTree(t, root, "a/", "a/x.txt=data", "b/", "b/x.txt=data")
}
