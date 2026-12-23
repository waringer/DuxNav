package job

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// lockedFS denies replacing files, like those of a running program, until
// fixed is set, and counts how often it did.
type lockedFS struct {
	local.FS
	fixed  atomic.Bool
	denied atomic.Int32
}

func (f *lockedFS) RenameReplace(from, to string) error {
	if !f.fixed.Load() {
		f.denied.Add(1)
		return os.ErrPermission
	}
	return f.FS.RenameReplace(from, to)
}

// waitDenied waits until f denied n files in all and the steps had the time
// to queue up for their question.
func (f *lockedFS) waitDenied(t *testing.T, n int32) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); f.denied.Load() < n; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d files denied, want %d", f.denied.Load(), n)
		}
	}
	time.Sleep(100 * time.Millisecond)
	if got := f.denied.Load(); got != n {
		t.Fatalf("%d files denied, want %d", got, n)
	}
}

var lockedNames = []string{"1.txt", "2.txt", "3.txt", "4.txt"}

// replaceLocked starts a copy that replaces lockedNames in the folder dst,
// all at the same time.
func replaceLocked(t *testing.T, cfg Config) (q *Queue, id int, dst string) {
	t.Helper()
	root := t.TempDir()
	src, dst := filepath.Join(root, "a"), filepath.Join(root, "b")
	s := Spec{Kind: Copy, Dest: dst, Policy: Overwrite, AskErrors: true}
	for _, n := range lockedNames {
		write(t, filepath.Join(src, n), "new")
		write(t, filepath.Join(dst, n), "old")
		s.Sources = append(s.Sources, filepath.Join(src, n))
	}
	cfg.Slots = func(platform.VolumeKind) int { return len(lockedNames) }
	q = newQueue(t, cfg)
	return q, q.Add(s), dst
}

// TestRetryWaiting: files failed in parallel wait for their question. Once
// the cause is gone, one Retry is enough for all of them.
func TestRetryWaiting(t *testing.T) {
	n := int32(len(lockedNames))
	check := func(t *testing.T, q *Queue, id int, dst string) {
		t.Helper()
		q.Answer(id, Retry)
		noErrors(t, wait(t, q, id))
		for _, name := range lockedNames {
			if b, err := os.ReadFile(filepath.Join(dst, name)); err != nil || string(b) != "new" {
				t.Errorf("%s: %q, %v; want it replaced", name, b, err)
			}
		}
	}
	t.Run("plain", func(t *testing.T) {
		f := &lockedFS{}
		q, id, dst := replaceLocked(t, Config{FS: f})
		f.waitDenied(t, n)
		failure(t, q, id)
		f.fixed.Store(true)
		check(t, q, id, dst)
	})
	t.Run("elevated", func(t *testing.T) {
		user, helper := &lockedFS{}, &lockedFS{}
		get := func(context.Context, []string) (FS, func(), error) { return helper, func() {}, nil }
		q, id, dst := replaceLocked(t, Config{FS: user, Elevate: get})
		user.waitDenied(t, n)
		failure(t, q, id)
		q.Answer(id, RetryElevated)
		// In use: denied to administrators too. Some of the others may still
		// wait with the error from before.
		for f := failure(t, q, id); f.CanElevate; f = failure(t, q, id) {
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(100 * time.Millisecond)
		helper.fixed.Store(true)
		check(t, q, id, dst)
	})
}

// TestRetryWaitingStillBroken: a Retry repeats each step at most once, then
// the job asks again. Which one is asked about first is open: the step just
// repeated may fail again before the waiting ones had their turn.
func TestRetryWaitingStillBroken(t *testing.T) {
	n := int32(len(lockedNames))
	f := &lockedFS{}
	q, id, _ := replaceLocked(t, Config{FS: f})
	f.waitDenied(t, n)
	answer := func(a ErrorAction) {
		t.Helper()
		failure(t, q, id)
		q.Answer(id, a)
		time.Sleep(100 * time.Millisecond)
	}
	const retries = 3
	for range retries {
		before := f.denied.Load()
		answer(Retry)
		if f.denied.Load() == before {
			t.Fatal("Retry repeated nothing")
		}
	}
	answer(SkipError)
	answer(SkipAllErrors)
	if i := wait(t, q, id); len(i.Errors) != int(n) {
		t.Fatalf("errors %v, want %d", i.Errors, n)
	}
	if got, most := f.denied.Load(), n*(1+retries); got > most {
		t.Errorf("%d attempts, want at most %d", got, most)
	}
}

// questionFS denies replacing 1.txt and holds the copy of 2.txt until open
// is closed.
type questionFS struct {
	local.FS
	open chan struct{}
}

func (f *questionFS) RenameReplace(from, to string) error {
	if filepath.Base(to) == "1.txt" {
		return os.ErrPermission
	}
	return f.FS.RenameReplace(from, to)
}

func (f *questionFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	if filepath.Base(src) == "2.txt" {
		select {
		case <-f.open:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

// TestQuestionHoldsNoOthers: while the job asks about an error, only steps
// that have a question themselves wait. Of two workers one asks about 1.txt;
// the other copies 2.txt until then, so 3.txt surely comes after the question.
func TestQuestionHoldsNoOthers(t *testing.T) {
	// start returns the job once it has asked about 1.txt; answer, if not nil,
	// answers the conflict of 1.txt before.
	start := func(t *testing.T, p Policy, answer *Resolution) (q *Queue, id int, dst string) {
		t.Helper()
		root := t.TempDir()
		src, dst := filepath.Join(root, "a"), filepath.Join(root, "b")
		s := Spec{Kind: Copy, Dest: dst, Policy: p, AskErrors: true}
		for _, n := range []string{"1.txt", "2.txt", "3.txt"} {
			write(t, filepath.Join(src, n), "new")
			s.Sources = append(s.Sources, filepath.Join(src, n))
		}
		write(t, filepath.Join(dst, "1.txt"), "old")
		write(t, filepath.Join(dst, "3.txt"), "old")
		f := &questionFS{open: make(chan struct{})}
		q = newQueue(t, Config{FS: f, Slots: func(platform.VolumeKind) int { return 2 }})
		id = q.Add(s)
		if answer != nil {
			waitConflict(t, q, id)
			q.Resolve(id, *answer)
		}
		failure(t, q, id)
		close(f.open)
		return q, id, dst
	}
	// waitDone waits until n files are done, with the question still open.
	waitDone := func(t *testing.T, q *Queue, id int, n int64) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); snapshot(q, id).FilesDone < n; time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%d files done while asking, want %d", snapshot(q, id).FilesDone, n)
			}
		}
		if snapshot(q, id).Failure == nil {
			t.Fatal("the question is gone")
		}
	}
	check := func(t *testing.T, q *Queue, id int, dst string) {
		t.Helper()
		if i := wait(t, q, id); len(i.Errors) != 1 {
			t.Errorf("errors %v, want the one of 1.txt", i.Errors)
		}
		for n, want := range map[string]string{"1.txt": "old", "2.txt": "new", "3.txt": "new"} {
			if b, err := os.ReadFile(filepath.Join(dst, n)); err != nil || string(b) != want {
				t.Errorf("%s: %q, %v; want %q", n, b, err, want)
			}
		}
	}
	t.Run("overwrite", func(t *testing.T) {
		q, id, dst := start(t, Overwrite, nil)
		waitDone(t, q, id, 2)
		q.Answer(id, SkipError)
		check(t, q, id, dst)
	})
	t.Run("overwrite all", func(t *testing.T) {
		q, id, dst := start(t, Ask, &Resolution{Policy: Overwrite, All: true})
		waitDone(t, q, id, 2)
		q.Answer(id, SkipError)
		check(t, q, id, dst)
	})
	t.Run("one question at a time", func(t *testing.T) {
		q, id, dst := start(t, Ask, &Resolution{Policy: Overwrite})
		waitDone(t, q, id, 1)
		time.Sleep(100 * time.Millisecond) // 3.txt gets to its question
		if i := snapshot(q, id); i.Conflict != nil || i.Failure == nil {
			t.Fatalf("conflict %v, failure %v; want only the failure", i.Conflict, i.Failure)
		}
		q.Answer(id, SkipError)
		if c := waitConflict(t, q, id); filepath.Base(c.Dst) != "3.txt" {
			t.Fatalf("conflict about %s, want 3.txt", c.Dst)
		}
		q.Resolve(id, Resolution{Policy: Overwrite})
		check(t, q, id, dst)
	})
}
