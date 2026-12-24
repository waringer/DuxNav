package elevate

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs"
)

// zoneFS has the mark "mark" on every file, or fails with err; real and id are
// known all the same, unless lost is set.
type zoneFS struct {
	*readFS
	err  error
	lost bool
}

func (f zoneFS) OpenZone(path string) (vfs.ReadFile, string, string, error) {
	r, real, err := newReadZone(f.readFS).OpenRead(path)
	if f.err == nil {
		return r, real, "id", err
	}
	r.Close()
	if f.lost {
		return nil, "", "", f.err
	}
	return nil, real, "id", f.err
}

// newReadZone is f with the mark as contents and the same counters.
func newReadZone(f *readFS) *readFS {
	c := *f
	c.data = []byte("mark")
	return &c
}

// The mark of a file is read under the conditions of its contents.
func TestReadZone(t *testing.T) {
	f := newReadFS([]byte("contents"))
	p := tp("dir") + sepOf() + "x"
	l := readLease(t, zoneFS{readFS: f})
	if r, err := l.ReadZone(p); err != nil || string(r.Data) != "mark" || r.Place != p || r.ID != "id" {
		t.Errorf("ReadZone = %+v, %v", r, err)
	}
	if r, err := l.ReadRange(p, 0, 100); err != nil || string(r.Data) != "contents" || r.Place+r.ID != "" {
		t.Errorf("ReadRange = %+v, %v", r, err)
	}
	if f.noRights.Load() != 0 || f.opened.Load() != 2 || f.closed.Load() != 2 {
		t.Errorf("%d opened, %d without rights, %d closed", f.opened.Load(), f.noRights.Load(), f.closed.Load())
	}

	if _, err := l.ReadZone(tp("other")); !errors.Is(err, ErrOutsideJob) {
		t.Errorf("outside: %v", err)
	}
	if _, err := pair(t, zoneFS{readFS: f}).ReadZone(p); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("under the lease of a job: %v", err)
	}
	if n := f.opened.Load(); n != 2 {
		t.Errorf("%d opened", n)
	}
	// Nothing comes back of a file outside, also not that it has no mark.
	f.real = tp("other")
	for _, zerr := range []error{nil, fs.ErrNotExist, fs.ErrPermission} {
		if r, err := readLease(t, zoneFS{readFS: f, err: zerr}).ReadZone(p); !errors.Is(err, ErrOutsideJob) || len(r.Data) != 0 || r.Place+r.ID != "" {
			t.Errorf("swapped, %v: %+v, %v", zerr, r, err)
		}
	}
	f.real = ""

	none := &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
	if r, err := readLease(t, zoneFS{readFS: f, err: none}).ReadZone(p); err != nil || r.Data != nil || r.Place != p || r.ID != "id" {
		t.Errorf("no mark: %+v, %v", r, err)
	}
	if r, err := readLease(t, zoneFS{readFS: f, err: fs.ErrPermission}).ReadZone(p); !errors.Is(err, fs.ErrPermission) || r.Place != p || r.ID != "id" {
		t.Errorf("mark denied: %+v, %v", r, err)
	}
	if r, err := readLease(t, zoneFS{readFS: f, err: none, lost: true}).ReadZone(p); !errors.Is(err, fs.ErrNotExist) || r.Place+r.ID != "" {
		t.Errorf("no file: %+v, %v", r, err)
	}
	if _, err := readLease(t, struct{ FS }{&recordFS{}}).ReadZone(p); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("without ZoneOpener: %v", err)
	}
	if windowsPaths {
		for _, s := range []string{":secret", ":Zone.Identifier"} {
			if _, err := l.ReadRange(p+s, 0, 10); !errors.Is(err, ErrDevicePath) {
				t.Errorf("stream %s: %v", s, err)
			}
		}
	}
}
