package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

var errOdd = errors.New("disk on fire")

// firstFS replaces the first copy, and the look at and the removal of the
// entry at dst while they are set.
type firstFS struct {
	local.FS
	dst    string
	copies atomic.Int32
	first  func(ctx context.Context, dst string, progress func(done, total int64)) error
	down   error // Stat of dst fails with it until fixed
	stuck  bool  // dst cannot be removed until fixed
	fixed  atomic.Bool
}

func (f *firstFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	if f.copies.Add(1) == 1 && f.first != nil {
		return f.first(ctx, dst, pr)
	}
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

func (f *firstFS) Stat(dir, name string) (vfs.Entry, error) {
	if f.down != nil && !f.fixed.Load() && filepath.Join(dir, name) == f.dst {
		return vfs.Entry{}, f.down
	}
	return f.FS.Stat(dir, name)
}

func (f *firstFS) Remove(p string) error {
	if f.stuck && !f.fixed.Load() && p == f.dst {
		return errOdd
	}
	return f.FS.Remove(p)
}

// retrySetup creates the source a/x.txt and the empty folder b.
func retrySetup(t *testing.T) (src, dst string) {
	root := t.TempDir()
	src, dst = filepath.Join(root, "a", "x.txt"), filepath.Join(root, "b", "x.txt")
	write(t, src, "new")
	os.MkdirAll(filepath.Dir(dst), 0o755)
	return src, dst
}

// copyAsk is a copy of src to the folder of dst that asks about everything.
func copyAsk(src, dst string) Spec {
	return Spec{Kind: Copy, AskErrors: true, Sources: []string{src}, Dest: filepath.Dir(dst), Policy: Ask}
}

// retryUnreachable copies onto an existing file that cannot be reached at
// first (Stat and copy fail with down) and is there again for the retry.
func retryUnreachable(t *testing.T, down error, elevated bool) {
	src, dst := retrySetup(t)
	write(t, dst, "old")
	f := &firstFS{dst: dst, down: down, first: func(context.Context, string, func(int64, int64)) error { return down }}
	cfg := Config{FS: f}
	if elevated {
		cfg.FS, cfg.Elevate = blindFS{priv: filepath.Dir(dst)}, pipeElevateFS(t, f)
	}
	q := newQueue(t, cfg)
	id := q.Add(copyAsk(src, dst))
	fl := failure(t, q, id)
	if elevated {
		q.Answer(id, RetryElevated)
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
			if i := snapshot(q, id); i.Failure != nil && i.Elevated {
				fl = i.Failure
				break
			}
			if time.Now().After(end) {
				t.Fatal("no question of the elevated job")
			}
		}
	}
	if !fl.CanRetry {
		t.Fatalf("failure %+v", fl)
	}
	f.fixed.Store(true)
	q.Answer(id, Retry)
	waitConflict(t, q, id)
	q.Resolve(id, Resolution{Policy: Skip})
	noErrors(t, wait(t, q, id))
	wantTree(t, filepath.Dir(dst), "x.txt=old")
}

// TestRetryUnreadableTarget: a target that cannot be read for another reason
// than a missing right is not taken for missing either.
func TestRetryUnreadableTarget(t *testing.T) { retryUnreachable(t, errOdd, false) }

// TestRetryForeignTarget: after a failed copy, a file at the target that the
// job did not create is a conflict like any other.
func TestRetryForeignTarget(t *testing.T) {
	for _, during := range []bool{false, true} { // it comes while the question is open
		for _, p := range []Policy{Skip, Overwrite} {
			src, dst := retrySetup(t)
			f := &firstFS{first: func(_ context.Context, dst string, _ func(int64, int64)) error {
				if !during {
					write(t, dst, "foreign")
				}
				return errOdd // the source in use, say
			}}
			q := newQueue(t, Config{FS: f})
			id := q.Add(copyAsk(src, dst))
			failure(t, q, id)
			if during {
				write(t, dst, "foreign")
			}
			wantTree(t, filepath.Dir(dst), "x.txt=foreign")
			q.Answer(id, Retry)
			waitConflict(t, q, id)
			q.Resolve(id, Resolution{Policy: p})
			i := wait(t, q, id)
			noErrors(t, i)
			want := map[Policy]string{Skip: "x.txt=foreign", Overwrite: "x.txt=new"}[p]
			wantTree(t, filepath.Dir(dst), want)
			if len(i.Undo) != 0 || i.FilesDone != 1 {
				t.Errorf("during %v, %v: undo %v, %d files done", during, p, i.Undo, i.FilesDone)
			}
		}
	}
}

// TestRetryOwnRest: what a failed copy of the job leaves is gone before the
// question; the retry copies without a conflict. If it cannot be removed,
// the job asks.
func TestRetryOwnRest(t *testing.T) {
	for _, stuck := range []bool{false, true} {
		src, dst := retrySetup(t)
		f := &firstFS{dst: dst, stuck: stuck, first: func(_ context.Context, dst string, pr func(int64, int64)) error {
			write(t, dst, "pa")
			pr(2, 3)
			return errOdd
		}}
		q := newQueue(t, Config{FS: f})
		id := q.Add(copyAsk(src, dst))
		failure(t, q, id)
		if exists(dst) != stuck {
			t.Errorf("stuck %v: rest there: %v", stuck, exists(dst))
		}
		f.fixed.Store(true)
		q.Answer(id, Retry)
		if stuck {
			waitConflict(t, q, id)
			q.Resolve(id, Resolution{Policy: Overwrite})
		}
		i := wait(t, q, id)
		noErrors(t, i)
		wantTree(t, filepath.Dir(dst), "x.txt=new")
		if i.BytesDone != 3 || i.FilesDone != 1 {
			t.Errorf("stuck %v: %d bytes, %d files done", stuck, i.BytesDone, i.FilesDone)
		}
	}
}

// TestSkipKeepsForeign: Queue.Skip before the copy created its target leaves
// a file of someone else there.
func TestSkipKeepsForeign(t *testing.T) {
	src, dst := retrySetup(t)
	started := make(chan struct{})
	q := newQueue(t, Config{FS: &firstFS{first: func(ctx context.Context, dst string, _ func(int64, int64)) error {
		write(t, dst, "foreign")
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}}})
	id := q.Add(copyAsk(src, dst))
	<-started
	q.Skip(id)
	noErrors(t, wait(t, q, id))
	wantTree(t, filepath.Dir(dst), "x.txt=foreign")
}

// TestRetryHardLinks: the retry of the first name of a file does not wait
// for itself; the other name becomes a link to the copy.
func TestRetryHardLinks(t *testing.T) {
	root := t.TempDir()
	a, dest := filepath.Join(root, "a"), filepath.Join(root, "b")
	linked(t, filepath.Join(a, "d", "x.txt"), "data", filepath.Join(a, "d", "y.txt"))
	os.MkdirAll(dest, 0o755)
	q := newQueue(t, Config{FS: &firstFS{first: func(context.Context, string, func(int64, int64)) error { return errOdd }}})
	id := q.Add(Spec{Kind: Copy, AskErrors: true, Sources: []string{filepath.Join(a, "d")}, Dest: dest, KeepHardLinks: true})
	failure(t, q, id)
	q.Answer(id, Retry)
	noErrors(t, wait(t, q, id))
	wantTree(t, dest, "d/", "d/x.txt=data", "d/y.txt=data")
	sameFile(t, 2, filepath.Join(dest, "d", "x.txt"), filepath.Join(dest, "d", "y.txt"))
}

// TestRetryReplaceAsksOnce: once the user let the job replace the target, a
// failed copy does not ask about the conflict again.
func TestRetryReplaceAsksOnce(t *testing.T) {
	src, dst := retrySetup(t)
	write(t, dst, "old")
	q := newQueue(t, Config{FS: &firstFS{first: func(_ context.Context, dst string, pr func(int64, int64)) error {
		write(t, dst, "pa")
		pr(2, 3)
		return errOdd
	}}})
	id := q.Add(copyAsk(src, dst))
	waitConflict(t, q, id)
	q.Resolve(id, Resolution{Policy: Overwrite})
	failure(t, q, id)
	if b, _ := os.ReadFile(dst); string(b) != "old" {
		t.Fatalf("target reads %q", b)
	}
	q.Answer(id, Retry)
	noErrors(t, wait(t, q, id)) // hangs if it asks
	wantTree(t, filepath.Dir(dst), "x.txt=new")
}
