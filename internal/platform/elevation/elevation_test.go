package elevation

import (
	"context"
	"net"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// ownerFS records the owner window of a Recycle.
type ownerFS struct {
	local.FS
	owner chan uintptr
}

func (f ownerFS) Recycle(_ context.Context, paths []string, owner uintptr, done func(orig, bin string)) error {
	f.owner <- owner
	return nil
}

// TestManagerRecycleOwner: the helper's file system recycles with the
// window the manager picks as owner.
func TestManagerRecycleOwner(t *testing.T) {
	f := ownerFS{owner: make(chan uintptr, 1)}
	m := &Manager{Idle: func() time.Duration { return time.Minute }, owner: func() uintptr { return 7 }, launch: func(context.Context) (*elevate.Client, error) {
		a, b := net.Pipe()
		go elevate.Serve(b, f, "")
		return elevate.NewClient(a), nil
	}}
	defer m.Close()
	fsys, release, err := m.Get(context.Background(), elevate.FixRoots(nil, []string{testRoot}))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	r, ok := fsys.(interface {
		Recycle(ctx context.Context, paths []string, done func(orig, bin string)) error
	})
	if !ok {
		t.Fatalf("%T has no Recycle(ctx, paths, done)", fsys)
	}
	if err := r.Recycle(context.Background(), []string{testRoot + "a"}, nil); err != nil {
		t.Fatal(err)
	}
	if o := <-f.owner; o != 7 {
		t.Fatalf("owner %d, want 7", o)
	}
	if _, ok := fsys.(interface {
		Link(ctx context.Context, lnk, target string) error
	}); !ok {
		t.Errorf("%T has no Link", fsys)
	}
}

// TestManagerIdleSetting: Idle is read at the end of each lease; 0 ends
// the helper with the last lease, and a later change applies to the next.
func TestManagerIdleSetting(t *testing.T) {
	var idle atomic.Int64
	var started atomic.Int32
	m := &Manager{Idle: func() time.Duration { return time.Duration(idle.Load()) }, launch: func(context.Context) (*elevate.Client, error) {
		started.Add(1)
		a, b := net.Pipe()
		go elevate.Serve(b, local.FS{}, "")
		return elevate.NewClient(a), nil
	}}
	defer m.Close()
	get := func() func() {
		t.Helper()
		_, release, err := m.Get(context.Background(), elevate.FixRoots(nil, []string{testRoot}))
		if err != nil {
			t.Fatal(err)
		}
		return release
	}
	release := get()
	release()
	if m.Running() {
		t.Fatal("Idle 0: the helper still runs after the last lease")
	}
	idle.Store(int64(time.Hour))
	release = get()
	release2 := get()
	release()
	if !m.Running() {
		t.Fatal("the helper ended while a job still leased it")
	}
	release2()
	if !m.Running() {
		t.Fatal("Idle 1 h: the helper ended at once")
	}
	idle.Store(0)
	get()() // the changed value applies to this lease's end
	if m.Running() {
		t.Fatal("Idle changed to 0: the helper still runs")
	}
	if n := started.Load(); n != 2 {
		t.Errorf("%d helpers started, want 2 (the last lease used the running one)", n)
	}
}

// testRoot is a root the helper accepts on this system.
var testRoot = map[bool]string{true: `C:\`, false: "/"}[runtime.GOOS == "windows"]
