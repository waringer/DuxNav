package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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
		if !slices.Equal(i.Undo, want) {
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

// helperLink is the helper's file system with a blockLink.
type helperLink struct {
	local.FS
	b *blockLink
}

func (h helperLink) Link(ctx context.Context, lnk, target string) error {
	return h.b.link(ctx, lnk, target)
}

// The same in the elevated helper.
func TestLinkCancelElevated(t *testing.T) {
	b := &blockLink{started: make(chan struct{}), late: context.Canceled}
	denied := func(context.Context, string, string) error { return os.ErrPermission }
	q := newQueue(t, Config{Link: denied, Elevate: pipeElevateFS(t, helperLink{b: b})})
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
