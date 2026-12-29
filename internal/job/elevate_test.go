package job

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// denyFS denies removing anything, like a folder only administrators may
// change.
type denyFS struct{ local.FS }

func (denyFS) Remove(string) error      { return os.ErrPermission }
func (denyFS) RemoveExact(string) error { return os.ErrPermission }

// fakeElevate hands out the real file system as the helper's and counts
// the starts and releases.
type fakeElevate struct {
	calls, releases atomic.Int32
	err             error
}

func (f *fakeElevate) get(ctx context.Context, _ elevate.Roots) (FS, func(), error) {
	f.calls.Add(1)
	if f.err != nil {
		return nil, nil, f.err
	}
	return local.FS{}, func() { f.releases.Add(1) }, nil
}

func TestRetryElevated(t *testing.T) {
	root := t.TempDir()
	sample(t, root)
	el := &fakeElevate{}
	q := newQueue(t, Config{FS: denyFS{}, Elevate: el.get})
	id := q.Add(Spec{Kind: Delete, AskErrors: true, Sources: []string{filepath.Join(root, "dir"), filepath.Join(root, "f.txt")}})
	f := failure(t, q, id)
	if !f.CanElevate || !f.CanRetry {
		t.Fatalf("failure %+v: want CanElevate", f)
	}
	q.Answer(id, RetryElevated)
	// The files denied in parallel are retried unasked: no further question.
	i := wait(t, q, id)
	noErrors(t, i)
	if got := tree(t, root); len(got) != 0 {
		t.Fatalf("left %v", got)
	}
	if !i.Elevated {
		t.Error("Info.Elevated not set")
	}
	if el.calls.Load() != 1 || el.releases.Load() != 1 {
		t.Errorf("Elevate called %d times, released %d times; want 1, 1", el.calls.Load(), el.releases.Load())
	}
}

func TestRetryElevatedDeclined(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "f.txt")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	el := &fakeElevate{err: errors.New("elevation declined")}
	q := newQueue(t, Config{FS: denyFS{}, Elevate: el.get})
	id := q.Add(Spec{Kind: Delete, AskErrors: true, Sources: []string{p}})
	if f := failure(t, q, id); f.ElevateErr != nil {
		t.Fatalf("ElevateErr %v before trying", f.ElevateErr)
	}
	q.Answer(id, RetryElevated)
	deadline := time.Now().Add(10 * time.Second)
	var f *Failure
	for f == nil || f.ElevateErr == nil {
		if time.Now().After(deadline) {
			t.Fatal("no question again after the declined elevation")
		}
		time.Sleep(5 * time.Millisecond)
		f = failure(t, q, id)
	}
	if !f.CanElevate {
		t.Error("the question asked again cannot elevate any more")
	}
	q.Answer(id, SkipError)
	i := wait(t, q, id)
	if len(i.Errors) != 1 || i.Elevated {
		t.Fatalf("errors %v, elevated %v; want one error, not elevated", i.Errors, i.Elevated)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("f.txt is gone: %v", err)
	}
}

func TestCanElevate(t *testing.T) {
	root := t.TempDir()
	sample(t, root)
	el := &fakeElevate{}
	// Without Config.Elevate a delete cannot run elevated.
	q2 := newQueue(t, Config{FS: failFS{bad: "b.txt"}})
	id := q2.Add(Spec{Kind: Delete, AskErrors: true, Sources: []string{filepath.Join(root, "dir")}})
	if f := failure(t, q2, id); f.CanElevate {
		t.Error("a delete offers to run elevated without Config.Elevate")
	}
	q2.Cancel(id)
	wait(t, q2, id)
	// Another error than a missing right does not either.
	q3 := newQueue(t, Config{FS: notFoundFS{}, Elevate: el.get})
	id = q3.Add(Spec{Kind: Delete, AskErrors: true, Sources: []string{filepath.Join(root, "f.txt")}})
	if f := failure(t, q3, id); f.CanElevate {
		t.Error("a not-found error offers to run elevated")
	}
	q3.Cancel(id)
	wait(t, q3, id)
}

type notFoundFS struct{ local.FS }

func (notFoundFS) Remove(string) error      { return os.ErrNotExist }
func (notFoundFS) RemoveExact(string) error { return os.ErrNotExist }

// writeDenyFS denies creating, copying, renaming and removing, like a
// folder only administrators may change.
type writeDenyFS struct{ local.FS }

func (writeDenyFS) Mkdir(string) error          { return os.ErrPermission }
func (writeDenyFS) Rename(string, string) error { return os.ErrPermission }
func (writeDenyFS) Remove(string) error         { return os.ErrPermission }
func (writeDenyFS) RemoveExact(string) error    { return os.ErrPermission }
func (writeDenyFS) Create(string, []byte) error { return os.ErrPermission }
func (writeDenyFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	return &os.LinkError{Op: "copy", Old: src, New: dst, Err: os.ErrPermission}
}

// pipeElevate hands out the helper's file system over the elevate
// protocol, as the real helper does (without a process).
func pipeElevate(t *testing.T) func(context.Context, elevate.Roots) (FS, func(), error) {
	return pipeElevateFS(t, local.FS{})
}

// pipeElevateFS is pipeElevate with fsys on the helper's side. Each job
// leases the helper on its roots, as the elevation manager does: a path
// outside them fails the test's job.
func pipeElevateFS(t *testing.T, fsys elevate.FS) func(context.Context, elevate.Roots) (FS, func(), error) {
	a, b := net.Pipe()
	served := make(chan struct{})
	go func() {
		defer close(served)
		elevate.Serve(b, fsys, "S-1-5-21-7") // the UserSID of grantQueue
		b.Close()
	}()
	c := elevate.NewClient(a)
	t.Cleanup(func() {
		c.Close()
		<-served
	})
	return func(_ context.Context, roots elevate.Roots) (FS, func(), error) {
		l, err := c.Lease(roots)
		if err != nil {
			return nil, nil, err
		}
		return clientFS{l}, func() { l.Close() }, nil
	}
}

// clientFS is the client side as the elevation manager hands it out: the
// recycle bin without an owner window.
type clientFS struct{ *elevate.Lease }

func (c clientFS) Recycle(ctx context.Context, paths []string, done func(orig, bin string)) error {
	return c.Lease.Recycle(ctx, paths, 0, done)
}

// binFS is the helper's file system with a recycle bin in a folder (see
// binRecycle).
type binFS struct {
	local.FS
	rec func(context.Context, []string, func(orig, bin string)) error
}

func (f binFS) Recycle(ctx context.Context, paths []string, _ uintptr, done func(orig, bin string)) error {
	return f.rec(ctx, paths, done)
}

func deniedRecycle(context.Context, []string, func(string, string)) error { return os.ErrPermission }

func TestRetryElevatedCopy(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "a"), filepath.Join(root, "b")
	sample(t, src)
	os.Mkdir(dst, 0o755)
	q := newQueue(t, Config{FS: writeDenyFS{}, Elevate: pipeElevate(t)})
	id := q.Add(Spec{Kind: Copy, AskErrors: true, Sources: []string{filepath.Join(src, "dir"), filepath.Join(src, "f.txt")}, Dest: dst})
	f := failure(t, q, id)
	if !f.CanElevate {
		t.Fatalf("failure %+v: want CanElevate", f)
	}
	q.Answer(id, RetryElevated)
	i := wait(t, q, id)
	noErrors(t, i)
	if got := fmt.Sprint(tree(t, dst)); got != fmt.Sprint(sampleTree) {
		t.Fatalf("copied %s, want %s", got, fmt.Sprint(sampleTree))
	}
	if !i.Elevated {
		t.Error("Info.Elevated not set")
	}
}

func TestRetryElevatedMove(t *testing.T) {
	for _, cross := range []bool{false, true} {
		root := t.TempDir()
		src, dst := filepath.Join(root, "a"), filepath.Join(root, "b")
		sample(t, src)
		os.Mkdir(dst, 0o755)
		cfg := Config{FS: writeDenyFS{}, Elevate: pipeElevate(t)}
		if cross {
			cfg.Volume = byTop(root) // a and b on different volumes: copy, then remove
		}
		q := newQueue(t, cfg)
		id := q.Add(Spec{Kind: Move, AskErrors: true, Sources: []string{filepath.Join(src, "dir"), filepath.Join(src, "f.txt")}, Dest: dst})
		if f := failure(t, q, id); !f.CanElevate {
			t.Fatalf("cross %v: failure %+v: want CanElevate", cross, f)
		}
		q.Answer(id, RetryElevated)
		i := wait(t, q, id)
		noErrors(t, i)
		if got := fmt.Sprint(tree(t, dst)); got != fmt.Sprint(sampleTree) {
			t.Fatalf("cross %v: moved %s, want %s", cross, got, fmt.Sprint(sampleTree))
		}
		if left := tree(t, src); len(left) != 0 {
			t.Fatalf("cross %v: left %v", cross, left)
		}
	}
}

// TestRetryElevatedWriters: creating a folder or file and renaming ask
// about a missing right even without AskErrors, and run elevated after
// "Retry as admin".
func TestRetryElevatedWriters(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "old.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		spec Spec
		want string
	}{
		{"mkdir", Spec{Kind: Mkdir, Dest: root, Names: []string{`n\m`}}, `n\m`},
		{"create", Spec{Kind: Create, Dest: root, Names: []string{"c.txt"}, Data: []byte("c")}, "c.txt"},
		{"rename", Spec{Kind: Rename, Sources: []string{filepath.Join(root, "old.txt")}, Names: []string{"new.txt"}}, "new.txt"},
	} {
		q := newQueue(t, Config{FS: writeDenyFS{}, Elevate: pipeElevate(t)})
		id := q.Add(c.spec)
		if f := failure(t, q, id); !f.CanElevate || !f.CanRetry {
			t.Fatalf("%s: failure %+v: want CanElevate", c.name, f)
		}
		q.Answer(id, RetryElevated)
		i := wait(t, q, id)
		noErrors(t, i)
		if _, err := os.Stat(filepath.Join(root, c.want)); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if !i.Elevated {
			t.Errorf("%s: Info.Elevated not set", c.name)
		}
	}
}

// TestRenameDeniedSkip: skipping the question leaves the error for the
// rename editor.
func TestRenameDeniedSkip(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "old.txt")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	q := newQueue(t, Config{FS: writeDenyFS{}, Elevate: pipeElevate(t)})
	id := q.Add(Spec{Kind: Rename, Sources: []string{p}, Names: []string{"new.txt"}})
	failure(t, q, id)
	q.Answer(id, SkipError)
	i := wait(t, q, id)
	if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, os.ErrPermission) {
		t.Fatalf("errors %v, want access denied", i.Errors)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("old.txt is gone: %v", err)
	}
}

// TestMkdirNotDeniedNoQuestion: other errors than a missing right still
// only go to the error list.
func TestMkdirNotDeniedNoQuestion(t *testing.T) {
	root := t.TempDir()
	q := newQueue(t, Config{FS: mkdirFailFS{}, Elevate: pipeElevate(t)})
	id := q.Add(Spec{Kind: Mkdir, Dest: root, Names: []string{"n"}})
	i := wait(t, q, id)
	if len(i.Errors) != 1 || i.Errors[0].Asked {
		t.Fatalf("errors %v, want one not asked", i.Errors)
	}
}

type mkdirFailFS struct{ local.FS }

func (mkdirFailFS) Mkdir(string) error { return errors.New("disk on fire") }

// TestRetryElevatedLink: a denied shortcut is created by the helper.
func TestRetryElevatedLink(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("shortcut files (.lnk) are Windows only")
	}
	root := t.TempDir()
	sample(t, root)
	denied := func(context.Context, string, string) error { return os.ErrPermission }
	pipe := pipeElevate(t)
	q := newQueue(t, Config{Link: denied, Elevate: func(ctx context.Context, r elevate.Roots) (FS, func(), error) {
		f, done, err := pipe(ctx, r)
		if err != nil {
			return nil, nil, err
		}
		return linkFS{f.(clientFS)}, done, nil
	}})
	id := q.Add(Spec{Kind: Link, Sources: []string{filepath.Join(root, "f.txt")}, Dest: filepath.Join(root, "dir")})
	if f := failure(t, q, id); !f.CanElevate {
		t.Fatalf("failure %+v: want CanElevate", f)
	}
	q.Answer(id, RetryElevated)
	i := wait(t, q, id)
	noErrors(t, i)
	if got, err := os.ReadFile(filepath.Join(root, "dir", "f.txt - Shortcut.lnk")); err != nil || !strings.EqualFold(string(got), filepath.Join(root, "f.txt")) {
		t.Fatalf("shortcut to %q, %v", got, err)
	}
}

// linkFS creates shortcuts without the shell of the machine, which may take
// long to answer: files with the target as contents. (TestLink in elevate
// tests Lease.Link.)
type linkFS struct{ clientFS }

func (f linkFS) Link(_ context.Context, lnk, target string) error {
	return f.Create(lnk, []byte(target))
}

// TestRetryElevatedLinkUnsupported: a helper without shortcuts reports
// that instead of retrying the denied Config.Link for ever.
func TestRetryElevatedLinkUnsupported(t *testing.T) {
	root := t.TempDir()
	sample(t, root)
	denied := func(context.Context, string, string) error { return os.ErrPermission }
	el := &fakeElevate{}
	q := newQueue(t, Config{Link: denied, Elevate: el.get})
	id := q.Add(Spec{Kind: Link, Sources: []string{filepath.Join(root, "f.txt")}, Dest: filepath.Join(root, "dir")})
	failure(t, q, id)
	q.Answer(id, RetryElevated)
	i := wait(t, q, id)
	if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, errUnsupported) {
		t.Fatalf("errors %v, want not supported", i.Errors)
	}
}

// TestRetryElevatedRecycle: a denied recycle bin asks even without
// AskErrors and then recycles in the helper; the Undo step has the path
// in the helper's recycle bin.
func TestRetryElevatedRecycle(t *testing.T) {
	root := t.TempDir()
	sample(t, root)
	bin := filepath.Join(root, "bin")
	os.Mkdir(bin, 0o755)
	q := newQueue(t, Config{Recycle: deniedRecycle, Elevate: pipeElevateFS(t, binFS{rec: binRecycle(bin)})})
	p := filepath.Join(root, "f.txt")
	id := q.Add(Spec{Kind: Recycle, Sources: []string{p}})
	if f := failure(t, q, id); !f.CanElevate {
		t.Fatalf("failure %+v: want CanElevate", f)
	}
	q.Answer(id, RetryElevated)
	i := wait(t, q, id)
	noErrors(t, i)
	r := filepath.Join(bin, "$R000001.txt")
	if want := []UndoStep{{Op: UndoRestore, From: p, To: r}}; !slices.Equal(unstamped(i.Undo), want) {
		t.Fatalf("undo %+v, want %+v", i.Undo, want)
	}
	if _, err := os.Stat(r); err != nil {
		t.Fatal(err)
	}
}

// TestRetryElevatedRecycleUnsupported: a helper without a recycle bin
// reports that instead of retrying the denied Config.Recycle for ever.
func TestRetryElevatedRecycleUnsupported(t *testing.T) {
	root := t.TempDir()
	sample(t, root)
	el := &fakeElevate{}
	q := newQueue(t, Config{Recycle: deniedRecycle, Elevate: el.get})
	id := q.Add(Spec{Kind: Recycle, Sources: []string{filepath.Join(root, "f.txt")}})
	failure(t, q, id)
	q.Answer(id, RetryElevated)
	i := wait(t, q, id)
	if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, errUnsupported) {
		t.Fatalf("errors %v, want not supported", i.Errors)
	}
}

// TestRetryElevatedUndo: taking back a copy (into the recycle bin) and a
// move (back) in a protected folder asks once and then runs elevated.
func TestRetryElevatedUndo(t *testing.T) {
	for _, kind := range []Kind{Copy, Move} {
		root := t.TempDir()
		src, dst, bin := filepath.Join(root, "a"), filepath.Join(root, "b"), filepath.Join(root, "bin")
		sample(t, src)
		os.Mkdir(dst, 0o755)
		os.Mkdir(bin, 0o755)
		i := run(t, newQueue(t, Config{}), Spec{Kind: kind, Sources: []string{filepath.Join(src, "dir"), filepath.Join(src, "f.txt")}, Dest: dst})
		noErrors(t, i)
		s, ok := UndoSpec(i.Undo)
		if !ok {
			t.Fatalf("%v: nothing to undo", kind)
		}
		q := newQueue(t, Config{FS: writeDenyFS{}, Recycle: deniedRecycle, Elevate: pipeElevateFS(t, binFS{rec: binRecycle(bin)})})
		id := q.Add(s)
		if f := failure(t, q, id); !f.CanElevate {
			t.Fatalf("%v: failure %+v: want CanElevate", kind, f)
		}
		q.Answer(id, RetryElevated)
		u := wait(t, q, id) // a second question would not end
		noErrors(t, u)
		if !u.Elevated {
			t.Errorf("%v: Info.Elevated not set", kind)
		}
		if left := tree(t, dst); len(left) != 0 {
			t.Errorf("%v: left in b: %v", kind, left)
		}
		if kind == Move {
			if got := fmt.Sprint(tree(t, src)); got != fmt.Sprint(sampleTree) {
				t.Errorf("moved back %s, want %s", got, fmt.Sprint(sampleTree))
			}
		}
	}
}

// deniedFS is an elevated file system that is denied all the same.
func (f *fakeElevate) getDenied(ctx context.Context, _ elevate.Roots) (FS, func(), error) {
	f.calls.Add(1)
	return denyFS{}, func() {}, nil
}

// TestRetryFailedAsksAgain: "Retry failed" of a job that ran elevated
// starts a job that is not elevated and asks again.
func TestRetryFailedAsksAgain(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "f.txt")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	el := &fakeElevate{}
	q := newQueue(t, Config{FS: denyFS{}, Elevate: el.getDenied})
	id := q.Add(Spec{Kind: Delete, AskErrors: true, Sources: []string{p}})
	failure(t, q, id)
	q.Answer(id, RetryElevated)
	// Denied in the helper too: asked once more, without "Retry as admin".
	deadline := time.Now().Add(10 * time.Second)
	for f := failure(t, q, id); f.CanElevate; f = failure(t, q, id) {
		if time.Now().After(deadline) {
			t.Fatalf("elevated failure %+v offers to elevate", f)
		}
		time.Sleep(5 * time.Millisecond)
	}
	q.Answer(id, SkipError)
	if i := wait(t, q, id); !i.Elevated || len(i.Errors) != 1 {
		t.Fatalf("elevated %v, errors %v; want elevated with one error", i.Elevated, i.Errors)
	}
	id2, ok := q.RetryFailed(id)
	if !ok {
		t.Fatal("nothing to retry")
	}
	if f := failure(t, q, id2); !f.CanElevate {
		t.Fatalf("retry: failure %+v: want CanElevate", f)
	}
	for _, i := range q.Snapshot() {
		if i.ID == id2 && i.Elevated {
			t.Error("the retry runs elevated at once")
		}
	}
	q.Cancel(id2)
	wait(t, q, id2)
}

// TestUndoRestoreInheritsACL: an entry restored out of the recycle bin
// takes the rights of its folder again (moving it back kept those of the
// recycle bin), also through the helper.
func TestUndoRestoreInheritsACL(t *testing.T) {
	for _, elevated := range []bool{false, true} {
		root := t.TempDir()
		sample(t, root)
		bin := filepath.Join(root, "bin")
		os.Mkdir(bin, 0o755)
		p := filepath.Join(root, "f.txt")
		i := run(t, newQueue(t, Config{Recycle: binRecycle(bin)}), Spec{Kind: Recycle, Sources: []string{p}})
		noErrors(t, i)
		s, _ := UndoSpec(i.Undo)
		got := make(chan string, 4)
		cfg := Config{FS: aclFS{local.FS{}, got}}
		if elevated {
			// Moving back is denied; the helper restores and sets the rights.
			cfg = Config{FS: writeDenyFS{}, Elevate: pipeElevateFS(t, aclFS{local.FS{}, got})}
		}
		q := newQueue(t, cfg)
		id := q.Add(s)
		if elevated {
			failure(t, q, id)
			q.Answer(id, RetryElevated)
		}
		noErrors(t, wait(t, q, id))
		select {
		case g := <-got:
			if g != p {
				t.Errorf("elevated %v: InheritACL(%s), want %s", elevated, g, p)
			}
		default:
			t.Errorf("elevated %v: the restored file keeps the rights of the recycle bin", elevated)
		}
		if _, err := os.Stat(p); err != nil {
			t.Errorf("elevated %v: %v", elevated, err)
		}
	}
}

// aclFS is local.FS recording InheritACL.
type aclFS struct {
	local.FS
	got chan string
}

func (f aclFS) InheritACL(path string) error {
	f.got <- path
	return nil
}
