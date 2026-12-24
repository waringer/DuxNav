package elevate

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// watchFS watches with the changes the test sends, in WithBackup or not.
type watchFS struct {
	backupFS
	opened, ran *atomic.Int32 // OpenWatch within WithBackup, run outside of it
	running     *atomic.Int32
	sent        *atomic.Int32 // changes the receiver is done with
	changes     chan vfs.Changes
	fail        error // of run, once changes is closed
}

func newWatchFS() watchFS {
	n := func() *atomic.Int32 { return new(atomic.Int32) }
	return watchFS{backupFS{&recordFS{}, new(atomic.Bool), n(), n(), n()}, n(), n(), n(), n(), make(chan vfs.Changes), nil}
}

func (f watchFS) OpenWatch(dir string, _ func(string) error) (func(context.Context, func(vfs.Changes)) error, error) {
	if dir == tp("dir")+sepOf()+"bad" {
		return nil, errors.New("cannot watch")
	}
	if f.in.Load() {
		f.opened.Add(1)
	}
	return func(ctx context.Context, out func(vfs.Changes)) error {
		if !f.in.Load() {
			f.ran.Add(1)
		}
		f.running.Add(1)
		defer f.running.Add(-1)
		for {
			select {
			case c, ok := <-f.changes:
				if !ok {
					return f.fail
				}
				out(c)
				f.sent.Add(1)
			case <-ctx.Done():
				return nil
			}
		}
	}, nil
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 1000 {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timeout: ", what)
}

func readLease(t *testing.T, fsys FS) *Lease {
	t.Helper()
	l, err := pair(t, fsys).c.LeaseRead([]string{tp("dir")})
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// watching starts l.Watch and waits until it runs in the helper.
func watching(t *testing.T, f watchFS, l *Lease, out func(vfs.Changes)) (cancel func(), ended chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	ended = make(chan error, 1)
	go func() { ended <- l.Watch(ctx, tp("dir"), out) }()
	eventually(t, "watching", func() bool { return f.running.Load() == 1 })
	return cancel, ended
}

func wantEnd(t *testing.T, what string, ended chan error, want error) {
	t.Helper()
	select {
	case err := <-ended:
		if !errors.Is(err, want) || (err == nil) != (want == nil) {
			t.Errorf("%s: Watch = %v, want %v", what, err, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("%s: Watch did not end", what)
	}
}

// The folder is opened with the rights of WithBackup, the wait is without
// them.
func TestWatch(t *testing.T) {
	f := newWatchFS()
	l := readLease(t, f)
	got := make(chan vfs.Changes, 1)
	cancel, ended := watching(t, f, l, func(c vfs.Changes) { got <- c })
	if f.opened.Load() != 1 || f.ran.Load() != 1 {
		t.Errorf("opened with the rights %d times, run without %d, want 1 and 1", f.opened.Load(), f.ran.Load())
	}
	f.changes <- vfs.Changes{Names: []string{"a", "b"}}
	if c := <-got; fmt.Sprint(c) != "{[a b] false}" {
		t.Errorf("changes %v", c)
	}
	f.changes <- vfs.Changes{Overflow: true}
	if c := <-got; !c.Overflow || c.Names != nil {
		t.Errorf("changes %v, want an overflow", c)
	}
	cancel()
	wantEnd(t, "cancelled", ended, nil)
	eventually(t, "end in the helper", func() bool { return f.running.Load() == 0 })
}

// Only a lease for reading watches, and only its folders.
func TestWatchRefused(t *testing.T) {
	f := newWatchFS()
	job := pair(t, f)
	l, err := job.c.LeaseRead([]string{tp("dir")})
	if err != nil {
		t.Fatal(err)
	}
	watch := func(l *Lease, dir string) error {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		return l.Watch(ctx, dir, nil)
	}
	if err := watch(job, tp("dir")); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("under the lease of a job: %v", err)
	}
	if err := watch(l, tp("other")); !errors.Is(err, ErrOutsideJob) {
		t.Errorf("outside: %v, want ErrOutsideJob", err)
	}
	if err := watch(l, tp("dir")+sepOf()+"bad"); err == nil || err.Error() != "cannot watch" {
		t.Errorf("not opened: %v", err)
	}
	if err := watch(readLease(t, struct{ FS }{&recordFS{}}), tp("dir")); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("without WatchOpener: %v", err)
	}
	if err := readLease(t, struct{ FS }{&recordFS{}}).List(t.Context(), tp("dir"), nil); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("List without ListChecker: %v", err)
	}
	if n := f.running.Load() + f.ran.Load(); n != 0 {
		t.Errorf("%d watches ran", n)
	}
}

// The helper reports the next changes only when the receiver is done with
// the last. The receiver may call the lease meanwhile, however many changes
// follow, and so may others.
func TestWatchWaitsForReceiver(t *testing.T) {
	f := newWatchFS()
	l := readLease(t, f)
	hold, got := make(chan struct{}), make(chan struct{}, 200)
	watching(t, f, l, func(vfs.Changes) {
		got <- struct{}{}
		<-hold
		if err := l.List(t.Context(), tp("dir"), nil); err != nil {
			t.Errorf("List while receiving: %v", err)
		}
	})
	send := func() bool {
		select {
		case f.changes <- vfs.Changes{Names: []string{"x"}}:
			return true
		case <-time.After(5 * time.Second):
			return false
		}
	}
	send()
	<-got
	time.Sleep(50 * time.Millisecond)
	if f.sent.Load() != 0 {
		t.Error("the helper did not wait for the receiver")
	}
	if err := l.List(t.Context(), tp("dir"), nil); err != nil { // another caller
		t.Error(err)
	}
	close(hold)
	for i := range 100 {
		if !send() {
			t.Fatalf("stuck after %d changes", i)
		}
	}
	eventually(t, "all changes", func() bool { return f.sent.Load() == 101 })
}

// A watch ends with its lease, not with another; also one whose receiver is
// busy.
func TestWatchEndsWithLease(t *testing.T) {
	f := newWatchFS()
	l := readLease(t, f)
	other, err := l.c.LeaseRead([]string{tp("dir")})
	if err != nil {
		t.Fatal(err)
	}
	hold, got := make(chan struct{}), make(chan struct{}, 1)
	_, ended := watching(t, f, l, func(vfs.Changes) { got <- struct{}{}; <-hold })
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}
	(&Lease{c: l.c, id: 0}).Close() // no lease: ends nothing
	f.changes <- vfs.Changes{Names: []string{"x"}}
	<-got
	if f.running.Load() != 1 {
		t.Fatal("ended with another lease")
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "end in the helper", func() bool { return f.running.Load() == 0 })
	close(hold)
	wantEnd(t, "lease closed", ended, nil)
}

func TestWatchFails(t *testing.T) {
	f := newWatchFS()
	f.fail = vfs.ErrCrossVolume // any error with an identity
	l := readLease(t, f)
	_, ended := watching(t, f, l, nil)
	close(f.changes)
	wantEnd(t, "run failed", ended, vfs.ErrCrossVolume)

	f = newWatchFS()
	l = readLease(t, f)
	_, ended = watching(t, f, l, nil)
	l.c.Close()
	wantEnd(t, "connection closed", ended, ErrGone)
	eventually(t, "end in the helper", func() bool { return f.running.Load() == 0 })
}
