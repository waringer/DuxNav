package job

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// unreadFS fails to read the entry at path with err while broken is set.
type unreadFS struct {
	local.FS
	path   string
	err    error
	broken atomic.Bool
}

func (f *unreadFS) Stat(dir, name string) (vfs.Entry, error) {
	if f.broken.Load() && filepath.Join(dir, name) == f.path {
		return vfs.Entry{}, f.err
	}
	return f.FS.Stat(dir, name)
}

// nextFailure waits for a question after old, also about the same path.
func nextFailure(t *testing.T, q *Queue, id int, old *Failure) *Failure {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if f := snapshot(q, id).Failure; f != nil && f != old {
			return f
		}
	}
	t.Fatal("no further question")
	return nil
}

// noBinUnreadable: an entry without a recycle bin that cannot be read when
// the job is about to ask about it is reported, not taken for gone.
func noBinUnreadable(t *testing.T, down error) {
	for _, c := range []struct {
		name   string
		noAsk  bool
		del    bool // DeleteNoBin
		answer ErrorAction
	}{
		{"retry", false, false, Retry},
		{"retry, DeleteNoBin", false, true, Retry},
		{"skip", false, false, SkipError},
		{"unasked", true, true, SkipError},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := threeFiles(t)[0]
			f := &unreadFS{path: p, err: down}
			var calls atomic.Int32
			q := newQueue(t, Config{FS: f, Recycle: func(context.Context, []string, func(string, string)) error {
				f.broken.Store(calls.Add(1) == 2) // after the look before the second call
				return ErrNoBin
			}})
			id := q.Add(Spec{Kind: Recycle, AskErrors: !c.noAsk, DeleteNoBin: c.del, Sources: []string{p}})
			if !c.noAsk {
				fl := failure(t, q, id)
				if !errors.Is(fl.Err, down) || !fl.CanRetry || fl.CanDelete {
					t.Fatalf("failure %+v", fl)
				}
				if c.answer == Retry {
					f.broken.Store(false)
				}
				q.Answer(id, c.answer)
				if c.answer == Retry && !c.del {
					if fl = nextFailure(t, q, id, fl); !fl.CanDelete {
						t.Fatalf("failure %+v", fl)
					}
					q.Answer(id, DeletePermanently)
				}
			}
			i := wait(t, q, id)
			stays := c.answer != Retry
			if exists(p) != stays || (len(i.Errors) == 1) != stays || i.Files != 1 || i.FilesDone != 1 {
				t.Errorf("there %v, errors %v, %d of %d", exists(p), i.Errors, i.FilesDone, i.Files)
			}
			if stays && len(i.Errors) == 1 && (!errors.Is(i.Errors[0].Err, down) || i.Errors[0].Redo == nil) {
				t.Errorf("error %+v", i.Errors[0])
			}
		})
	}
}

// recycleUnreadable: an entry that neither the shell can recycle nor the job
// can read is reported, with the reason why it cannot be read.
func recycleUnreadable(t *testing.T, down error) {
	for _, c := range []struct {
		ask bool
		a   ErrorAction
	}{{true, Retry}, {true, SkipError}, {false, SkipError}} {
		a := c.a
		srcs := threeFiles(t)
		p := srcs[1]
		f := &unreadFS{path: p, err: down}
		f.broken.Store(true)
		bin := t.TempDir()
		rec := binRecycle(bin)
		q := newQueue(t, Config{FS: f, Recycle: func(ctx context.Context, ps []string, done func(string, string)) error {
			if f.broken.Load() && slices.Contains(ps, p) {
				return errors.New("shell")
			}
			return rec(ctx, ps, done)
		}})
		id := q.Add(Spec{Kind: Recycle, AskErrors: c.ask, Sources: srcs})
		if c.ask {
			fl := failure(t, q, id)
			if !errors.Is(fl.Err, down) || !fl.CanRetry {
				t.Fatalf("failure %+v", fl)
			}
			why := Error{Path: p, Err: down}.Reason().Error() + " (recycle bin: shell)"
			if fl.Reason().Error() != why || !strings.Contains(fl.Error.Error(), why) || strings.Count(fl.Error.Error(), p) != 1 {
				t.Errorf("message %q, error %q", fl.Reason().Error(), fl.Error.Error())
			}
			f.broken.Store(a != Retry)
			q.Answer(id, a)
		}
		i := wait(t, q, id)
		stays := a != Retry
		if exists(p) != stays || (len(i.Errors) == 1) != stays || i.Files != 3 || i.FilesDone != 3 {
			t.Errorf("%+v: there %v, errors %v, %d of %d", c, exists(p), i.Errors, i.FilesDone, i.Files)
		}
		if exists(srcs[0]) || exists(srcs[2]) {
			t.Errorf("%+v: the others are still there", c)
		}
	}
}

func TestNoBinUnreadable(t *testing.T) {
	t.Run("denied", func(t *testing.T) { noBinUnreadable(t, fs.ErrPermission) })
	t.Run("odd", func(t *testing.T) { noBinUnreadable(t, errOdd) })
}

func TestRecycleUnreadable(t *testing.T) {
	t.Run("denied", func(t *testing.T) { recycleUnreadable(t, fs.ErrPermission) })
	t.Run("odd", func(t *testing.T) { recycleUnreadable(t, errOdd) })
}

// TestUnreadErrorOnce: what the shell says is left out if it is the same, and
// does not repeat the path.
func TestUnreadErrorOnce(t *testing.T) {
	shell := &fs.PathError{Op: "recycle", Path: "x", Err: fs.ErrPermission}
	if m := (Error{Path: "x", Err: unreadError("x", fs.ErrPermission, shell)}).Error(); m != "Access denied: x" {
		t.Errorf("both denied: %q", m)
	}
	if m := (Error{Path: "x", Err: unreadError("x", errOdd, &fs.PathError{Op: "recycle", Path: "x", Err: errOdd})}).Error(); m != "x: disk on fire" {
		t.Errorf("both the same: %q", m)
	}
	shell.Err = errors.New("in use")
	if m := (Error{Path: "x", Err: unreadError("x", errOdd, shell)}).Error(); m != "x: disk on fire (recycle bin: in use)" {
		t.Errorf("path in the shell's error: %q", m)
	}
}

// TestRestoreUnreadable: an entry in the recycle bin that cannot be read is
// asked about, not called gone, for Restore and for an Undo.
func TestRestoreUnreadable(t *testing.T) {
	for _, down := range []error{fs.ErrPermission, errOdd} {
		for _, kind := range []Kind{Restore, Undo} {
			for _, c := range []struct {
				ask bool
				a   ErrorAction
			}{{true, Retry}, {true, SkipError}, {false, SkipError}} {
				_, bin, items := binSetup(t, "f.txt")
				f := &unreadFS{path: items[0].Src, err: down}
				f.broken.Store(true)
				q := newQueue(t, Config{FS: f})
				s := RestoreSpec(items)
				if kind == Undo {
					s, _ = UndoSpec([]UndoStep{{Op: UndoRestore, From: items[0].Dst, To: items[0].Src}})
				}
				s.AskErrors = c.ask
				id := q.Add(s)
				if c.ask {
					fl := failure(t, q, id)
					why := Error{Err: down}.Reason().Error() + " (in the recycle bin)"
					if !errors.Is(fl.Err, down) || !fl.CanRetry || fl.Path != items[0].Dst || fl.Reason().Error() != why {
						t.Fatalf("%v: failure %+v", kind, fl)
					}
					f.broken.Store(c.a != Retry)
					q.Answer(id, c.a)
				}
				i := wait(t, q, id)
				back := c.a == Retry
				if exists(items[0].Dst) != back || (len(i.Errors) == 0) != back || i.Files != 1 || i.FilesDone != 1 {
					t.Errorf("%v %+v: errors %v, %d of %d", kind, c, i.Errors, i.FilesDone, i.Files)
				}
				if back {
					continue
				}
				// Readable again, the failed step can be repeated.
				f.broken.Store(false)
				again, ok := q.RetryFailed(id)
				if !ok {
					t.Fatalf("%v: cannot be repeated: %+v", kind, i.Errors)
				}
				noErrors(t, wait(t, q, again))
				if !exists(items[0].Dst) || len(tree(t, bin)) != 0 {
					t.Errorf("%v: not restored, bin %v", kind, tree(t, bin))
				}
			}
		}
	}
}

// TestRestoreUnreadableElevated: with rights the entry can be restored.
func TestRestoreUnreadableElevated(t *testing.T) {
	_, _, items := binSetup(t, "f.txt")
	f := &unreadFS{path: items[0].Src, err: fs.ErrPermission}
	f.broken.Store(true)
	q := newQueue(t, Config{FS: f, Elevate: pipeElevateFS(t, local.FS{})})
	id := q.Add(RestoreSpec(items))
	if fl := failure(t, q, id); !fl.CanElevate {
		t.Fatalf("failure %+v", fl)
	}
	q.Answer(id, RetryElevated)
	noErrors(t, wait(t, q, id))
	if !exists(items[0].Dst) {
		t.Error("not restored")
	}
}

// TestRecycleUnreadableElevated: what may not be read can be recycled
// elevated, whatever the shell calls the error.
func TestRecycleUnreadableElevated(t *testing.T) {
	p := threeFiles(t)[0]
	f := &unreadFS{path: p, err: fs.ErrPermission}
	f.broken.Store(true)
	q := newQueue(t, Config{
		FS:      f,
		Recycle: func(context.Context, []string, func(string, string)) error { return errors.New("shell") },
		Elevate: pipeElevateFS(t, binFS{rec: binRecycle(t.TempDir())}),
	})
	id := q.Add(Spec{Kind: Recycle, Sources: []string{p}})
	if fl := failure(t, q, id); !fl.CanElevate {
		t.Fatalf("failure %+v", fl)
	}
	q.Answer(id, RetryElevated)
	i := wait(t, q, id)
	noErrors(t, i)
	if exists(p) || len(i.Undo) != 1 {
		t.Errorf("there %v, undo %v", exists(p), i.Undo)
	}
}

// TestRecycleUnreadableWorks: an entry the job cannot read may still go to
// the recycle bin; nothing is asked then.
func TestRecycleUnreadableWorks(t *testing.T) {
	srcs := threeFiles(t)
	f := &unreadFS{path: srcs[1], err: fs.ErrPermission}
	f.broken.Store(true)
	rec := binRecycle(t.TempDir())
	var calls atomic.Int32
	q := newQueue(t, Config{FS: f, Recycle: func(ctx context.Context, ps []string, done func(string, string)) error {
		if calls.Add(1) == 1 {
			return errors.New("shell")
		}
		return rec(ctx, ps, done)
	}})
	noErrors(t, run(t, q, Spec{Kind: Recycle, Sources: srcs}))
	for _, p := range srcs {
		if exists(p) {
			t.Errorf("%s is still there", p)
		}
	}
}

// TestRecycleGone: what is really gone is no error, neither from the start
// nor when it went while the job asked.
func TestRecycleGone(t *testing.T) {
	srcs := threeFiles(t)
	testtemp.Remove(srcs[0])
	var calls atomic.Int32
	q := newQueue(t, Config{Recycle: func(context.Context, []string, func(string, string)) error {
		calls.Add(1)
		return errors.New("in use")
	}})
	id := q.Add(Spec{Kind: Recycle, AskErrors: true, Sources: srcs[:2]})
	if fl := failure(t, q, id); fl.Path != srcs[1] {
		t.Fatalf("failure %+v", fl)
	}
	testtemp.Remove(srcs[1])
	q.Answer(id, Retry)
	i := wait(t, q, id) // hangs if it asks again
	noErrors(t, i)
	if n := calls.Load(); n != 2 || i.Files != 2 || i.FilesDone != 2 {
		t.Errorf("%d calls, %d of %d", n, i.FilesDone, i.Files)
	}
}

// TestBinRecordUnreadable: an item in the recycle bin that cannot be read
// keeps its record.
func TestBinRecordUnreadable(t *testing.T) {
	for _, kind := range []Kind{Delete, Restore} {
		_, bin, items := binSetup(t, "f.txt", "dir") // dir: without a readable item nothing is restored
		f := &unreadFS{path: items[0].Src, err: fs.ErrPermission}
		f.broken.Store(true)
		s := Spec{Kind: Delete, Bin: true, Sources: []string{items[0].Src}}
		if kind == Restore {
			write(t, items[0].Dst, "another")
			s = RestoreSpec(items)
		}
		i := run(t, newQueue(t, Config{FS: f}), s)
		if len(i.Errors) != 1 || !exists(items[0].Src) || !exists(binInfo(items[0].Src)) {
			t.Errorf("%v: errors %v, bin %v", kind, i.Errors, tree(t, bin))
		}
	}
}
