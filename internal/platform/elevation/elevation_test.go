package elevation

import (
	"context"
	"net"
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
	m := &Manager{Idle: time.Minute, owner: func() uintptr { return 7 }, launch: func(context.Context) (*elevate.Client, error) {
		a, b := net.Pipe()
		go elevate.Serve(b, f)
		return elevate.NewClient(a), nil
	}}
	defer m.Close()
	fsys, release, err := m.Get(context.Background())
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
	if err := r.Recycle(context.Background(), []string{"a"}, nil); err != nil {
		t.Fatal(err)
	}
	if o := <-f.owner; o != 7 {
		t.Fatalf("owner %d, want 7", o)
	}
	if _, ok := fsys.(elevate.Linker); !ok {
		t.Errorf("%T has no Link", fsys)
	}
}
