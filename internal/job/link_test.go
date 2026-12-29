package job

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// blockLink is a Config.Link whose second call waits for the cancel and
// then answers with late.
type blockLink struct {
	calls   atomic.Int32
	started chan struct{}
	late    error
}

func (b *blockLink) link(ctx context.Context, lnk, _ string) error {
	if b.calls.Add(1) == 2 {
		close(b.started)
		<-ctx.Done()
		if b.late != nil {
			return b.late
		}
	}
	return os.WriteFile(lnk, nil, 0o644)
}

// After a cancel no further shortcuts are created and the hanging one is no
// error; what was created can be undone, also when it came after the
// cancel. The next job runs.
func TestLinkCancel(t *testing.T) {
	for _, late := range []error{context.Canceled, nil} {
		b := &blockLink{started: make(chan struct{}), late: late}
		q := newQueue(t, Config{Link: b.link})
		dest := t.TempDir()
		srcs := threeFiles(t)
		id := q.Add(Spec{Kind: Link, Sources: srcs, Dest: dest, AskErrors: true})
		<-b.started
		q.Cancel(id)
		i := wait(t, q, id)
		if n := b.calls.Load(); n != 2 || i.State != Cancelled || len(i.Errors) != 0 || i.Failure != nil {
			t.Errorf("%v: %d calls, state %v, errors %v", late, n, i.State, i.Errors)
		}
		want := []UndoStep{{Op: UndoRecycle, To: filepath.Join(dest, "a - Shortcut.lnk")}}
		if late == nil {
			want = append(want, UndoStep{Op: UndoRecycle, To: filepath.Join(dest, "b - Shortcut.lnk")})
		}
		if !slices.Equal(unstamped(i.Undo), want) {
			t.Errorf("%v: undo %v", late, i.Undo)
		}
		noErrors(t, run(t, q, Spec{Kind: Link, Sources: srcs[:1], Dest: dest}))
	}
}

// statGate makes the first Stat wait, for the name of a shortcut.
type statGate struct {
	local.FS
	once    *sync.Once
	started chan struct{}
	gate    chan struct{}
}

func (f statGate) Stat(dir, name string) (vfs.Entry, error) {
	f.once.Do(func() {
		close(f.started)
		<-f.gate
	})
	return f.FS.Stat(dir, name)
}

// A cancel while the name is looked up: not even that one is created.
func TestLinkCancelBefore(t *testing.T) {
	f := statGate{once: new(sync.Once), started: make(chan struct{}), gate: make(chan struct{})}
	b := &blockLink{started: make(chan struct{})}
	q := newQueue(t, Config{FS: f, Link: b.link})
	id := q.Add(Spec{Kind: Link, Sources: threeFiles(t), Dest: t.TempDir()})
	<-f.started
	q.Cancel(id)
	close(f.gate)
	if i := wait(t, q, id); b.calls.Load() != 0 || i.State != Cancelled {
		t.Errorf("%d calls, state %v", b.calls.Load(), i.State)
	}
}

// helperLink is what a lease of the helper is to the job, with a blockLink.
type helperLink struct {
	FS
	b *blockLink
}

func (h helperLink) Link(ctx context.Context, lnk, target string) error {
	return h.b.link(ctx, lnk, target)
}

// The same in the elevated helper.
func TestLinkCancelElevated(t *testing.T) {
	b := &blockLink{started: make(chan struct{}), late: context.Canceled}
	denied := func(context.Context, string, string) error { return os.ErrPermission }
	lease := pipeElevate(t)
	q := newQueue(t, Config{Link: denied, Elevate: func(ctx context.Context, roots elevate.Roots) (FS, func(), error) {
		fsys, release, err := lease(ctx, roots)
		return helperLink{fsys, b}, release, err
	}})
	id := q.Add(Spec{Kind: Link, Sources: threeFiles(t), Dest: t.TempDir()})
	failure(t, q, id)
	q.Answer(id, RetryElevated)
	<-b.started
	q.Cancel(id)
	i := wait(t, q, id)
	if n := b.calls.Load(); n != 2 || i.State != Cancelled || len(i.Errors) != 0 || len(i.Undo) != 1 {
		t.Errorf("%d calls, state %v, errors %v, undo %v", n, i.State, i.Errors, i.Undo)
	}
}

// A shortcut that takes a while says that the job waits for the system;
// not while the job asks about an error, and each call counts anew.
func TestLinkSystemBusy(t *testing.T) {
	old := sysWaitShown
	sysWaitShown = 200 * time.Millisecond
	t.Cleanup(func() { sysWaitShown = old })
	step := make(chan error)
	var calls atomic.Int32
	q := newQueue(t, Config{Link: func(context.Context, string, string) error { calls.Add(1); return <-step }})
	id := q.Add(Spec{Kind: Link, Sources: threeFiles(t)[:2], Dest: t.TempDir(), AskErrors: true})
	busy := func() bool { return snapshot(q, id).SystemBusy }
	until := func(what string, f func() bool) {
		t.Helper()
		for t0 := time.Now(); !f(); time.Sleep(2 * time.Millisecond) {
			if time.Since(t0) > 5*time.Second {
				t.Fatal(what)
			}
		}
	}
	until("first call", func() bool { return calls.Load() == 1 })
	if busy() {
		t.Error("busy at once")
	}
	until("not busy", busy)
	step <- errors.New("shell")
	until("no question", func() bool { return snapshot(q, id).Failure != nil })
	if busy() {
		t.Error("busy while it asks")
	}
	q.Answer(id, Retry)
	until("second call", func() bool { return calls.Load() == 2 })
	if busy() {
		t.Error("the time counts on in the retry")
	}
	until("not busy in the retry", busy)
	step <- nil
	until("third call", func() bool { return calls.Load() == 3 })
	if busy() {
		t.Error("the time counts on in the next shortcut")
	}
	step <- nil
	if i := wait(t, q, id); i.SystemBusy || i.State != Done {
		t.Errorf("ended: busy %v, state %v", i.SystemBusy, i.State)
	}
}

// TestHardLinks: a Link job of type LinkHard gives files a further name in
// Dest (numbered in the own folder); a folder and a file of another volume
// fail; the undo removes only the new name.
func TestHardLinks(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	src := filepath.Join(a, "x.txt")
	write(t, src, "data")
	os.Mkdir(b, 0o755)
	os.Mkdir(filepath.Join(a, "dir"), 0o755)
	q := newQueue(t, Config{
		Recycle: func(_ context.Context, ps []string, done func(string, string)) error {
			for _, p := range ps {
				if err := testtemp.Remove(p); err != nil {
					return err
				}
				done(p, "")
			}
			return nil
		},
	})
	i := run(t, q, Spec{Kind: Link, LinkType: LinkHard, Sources: []string{src}, Dest: b})
	noErrors(t, i)
	dst := filepath.Join(b, "x.txt")
	s, _ := os.Stat(src)
	d, err := os.Stat(dst)
	if err != nil || !os.SameFile(s, d) || !slices.Equal(i.Results, []string{dst}) {
		t.Fatalf("hard link %v, results %v", err, i.Results)
	}
	i2 := run(t, q, Spec{Kind: Link, LinkType: LinkHard, Sources: []string{src}, Dest: a})
	noErrors(t, i2)
	if n, err := os.Stat(filepath.Join(a, "x (2).txt")); err != nil || !os.SameFile(s, n) {
		t.Fatalf("numbered link: %v", err)
	}

	us, ok := UndoSpec(i.Undo)
	if !ok {
		t.Fatal("no undo")
	}
	noErrors(t, run(t, q, us))
	if _, err := os.Stat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("undo left %s: %v", dst, err)
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatalf("undo removed the source: %v", err)
	}

	f := run(t, q, Spec{Kind: Link, LinkType: LinkHard, Sources: []string{filepath.Join(a, "dir")}, Dest: b})
	if len(f.Errors) != 1 || !errors.Is(f.Errors[0].Err, errHardLinkDir) {
		t.Fatalf("folder: %v", f.Errors)
	}
	other := newQueue(t, Config{Volume: byTop(root)})
	f = run(t, other, Spec{Kind: Link, LinkType: LinkHard, Sources: []string{src}, Dest: b})
	if len(f.Errors) != 1 || !errors.Is(f.Errors[0].Err, errHardLinkVol) {
		t.Fatalf("other volume: %v", f.Errors)
	}
	if _, err := os.Stat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("linked across volumes")
	}
}

// linkRecFS records the symbolic links and junctions it is asked for and
// creates an empty file under each name instead.
type linkRecFS struct {
	local.FS
	fail  atomic.Bool // fail every call
	mu    sync.Mutex
	calls []string
}

func (f *linkRecFS) rec(s, dst string) error {
	if f.fail.Load() {
		return errors.New("failed")
	}
	f.mu.Lock()
	f.calls = append(f.calls, s)
	f.mu.Unlock()
	return os.WriteFile(dst, nil, 0o644)
}
func (f *linkRecFS) Symlink(target, dst string, dir bool) error {
	return f.rec(fmt.Sprintf("symlink %s -> %s dir=%v", filepath.Base(dst), target, dir), dst)
}
func (f *linkRecFS) Junction(target, dst string) error {
	return f.rec(fmt.Sprintf("junction %s -> %s", filepath.Base(dst), target), dst)
}

// TestSymlinksAndJunctions: symbolic links point to the full path of the
// source or, with Relative, to the path from the link's folder; folders get
// folder links. Junctions only to local folders. Names as hard links.
func TestSymlinksAndJunctions(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	src, dir := filepath.Join(a, "x.txt"), filepath.Join(a, "dir")
	write(t, src, "data")
	os.Mkdir(dir, 0o755)
	os.Mkdir(b, 0o755)
	write(t, filepath.Join(b, "x.txt"), "taken")
	fsys := &linkRecFS{}
	q := newQueue(t, Config{FS: fsys})

	i := run(t, q, Spec{Kind: Link, LinkType: LinkSymbolic, Sources: []string{src, dir}, Dest: b})
	noErrors(t, i)
	run(t, q, Spec{Kind: Link, LinkType: LinkSymbolic, Relative: true, Sources: []string{src}, Dest: b})
	i2 := run(t, q, Spec{Kind: Link, LinkType: LinkJunction, Sources: []string{dir}, Dest: b})
	noErrors(t, i2)
	rel := filepath.Join("..", "a", "x.txt")
	want := []string{
		"symlink x (2).txt -> " + src + " dir=false",
		"symlink dir -> " + dir + " dir=true",
		"symlink x (3).txt -> " + rel + " dir=false",
		"junction dir (2) -> " + dir,
	}
	if !slices.Equal(fsys.calls, want) {
		t.Fatalf("calls\n%q\nwant\n%q", fsys.calls, want)
	}
	if !slices.Equal(i2.Results, []string{filepath.Join(b, "dir (2)")}) || len(i2.Undo) != 1 || i2.Undo[0].Op != UndoRecycle {
		t.Fatalf("results %v, undo %v", i2.Results, i2.Undo)
	}

	f := run(t, q, Spec{Kind: Link, LinkType: LinkJunction, Sources: []string{src}, Dest: b})
	if len(f.Errors) != 1 || !errors.Is(f.Errors[0].Err, errJunctionFile) {
		t.Fatalf("junction to a file: %v", f.Errors)
	}
	net := newQueue(t, Config{FS: fsys, Volume: func(string) (platform.Volume, error) {
		return platform.Volume{ID: "n", Kind: platform.VolumeNetwork}, nil
	}})
	f = run(t, net, Spec{Kind: Link, LinkType: LinkJunction, Sources: []string{dir}, Dest: b})
	if len(f.Errors) != 1 || !errors.Is(f.Errors[0].Err, errJunctionNet) {
		t.Fatalf("junction to a network folder: %v", f.Errors)
	}
	if got := len(fsys.calls); got != len(want) {
		t.Fatalf("%d further calls", got-len(want))
	}

	// "Retry failed" keeps the type and Relative.
	fsys.fail.Store(true)
	f = run(t, q, Spec{Kind: Link, LinkType: LinkSymbolic, Relative: true, Sources: []string{src}, Dest: b})
	if len(f.Errors) != 1 {
		t.Fatalf("errors %v", f.Errors)
	}
	fsys.fail.Store(false)
	id, ok := q.RetryFailed(f.ID)
	if !ok {
		t.Fatal("not repeated")
	}
	noErrors(t, wait(t, q, id))
	if got := fsys.calls[len(fsys.calls)-1]; got != "symlink x (4).txt -> "+rel+" dir=false" {
		t.Fatalf("retry: %s", got)
	}
}

func TestLinkTarget(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("drive letters")
	}
	for _, c := range []struct {
		src, dir string
		rel      bool
		want     string
	}{
		{`C:\a\x.txt`, `C:\b`, false, `C:\a\x.txt`},
		{`C:\a\x.txt`, `C:\b`, true, `..\a\x.txt`},
		{`C:\a\x.txt`, `c:\a`, true, `x.txt`},
		{`D:\a\x.txt`, `C:\b`, true, `D:\a\x.txt`},
		{`\\srv\s\x.txt`, `C:\b`, true, `\\srv\s\x.txt`},
	} {
		if got := linkTarget(c.src, c.dir, c.rel); got != c.want {
			t.Errorf("linkTarget(%q, %q, %v) = %q, want %q", c.src, c.dir, c.rel, got, c.want)
		}
	}
}
