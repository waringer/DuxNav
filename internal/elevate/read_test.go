package elevate

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// memFile is a file in memory.
type memFile struct {
	*bytes.Reader
	closed *atomic.Int32
}

func (f memFile) Close() error               { f.closed.Add(1); return nil }
func (f memFile) Stat() (fs.FileInfo, error) { return memInfo{size: f.Size()}, nil }

type memInfo struct {
	fs.FileInfo
	size int64
}

func (i memInfo) Size() int64      { return i.size }
func (memInfo) ModTime() time.Time { return time.Unix(5, 7) }

// readFS serves data as every file; real is where it says the file lies ("":
// at its path).
type readFS struct {
	*recordFS
	data           []byte
	real           string
	in             *atomic.Bool
	opened, closed *atomic.Int32
	noRights       *atomic.Int32 // opened without the rights of WithBackup
}

func newReadFS(data []byte) *readFS {
	return &readFS{recordFS: &recordFS{}, data: data, in: new(atomic.Bool), opened: new(atomic.Int32), closed: new(atomic.Int32), noRights: new(atomic.Int32)}
}

func (f *readFS) WithBackup(g func()) { f.in.Store(true); defer f.in.Store(false); g() }

func (f *readFS) OpenRead(path string) (vfs.ReadFile, string, error) {
	f.opened.Add(1)
	if !f.in.Load() {
		f.noRights.Add(1)
	}
	if f.real != "" {
		path = f.real
	}
	return memFile{bytes.NewReader(f.data), f.closed}, path, nil
}

// A lease for reading reads parts of the files in its folders, with the
// rights of WithBackup, maxRead bytes at once.
func TestReadRange(t *testing.T) {
	data := make([]byte, maxRead+100)
	for i := range data {
		data[i] = byte(i % 251)
	}
	f := newReadFS(data)
	l := readLease(t, f)
	p := tp("dir") + sepOf() + "x"
	for _, c := range []struct {
		off     int64
		n, want int
	}{
		{0, 10, 10}, {maxRead, 10, 10}, {maxRead + 95, 10, 5}, {maxRead + 100, 10, 0}, {maxRead + 500, 10, 0},
		{0, 0, 0}, {50, 1 << 40, maxRead},
	} {
		r, err := l.ReadRange(p, c.off, c.n)
		if err != nil || len(r.Data) != c.want || r.Size != int64(len(data)) || r.ModTime != 5e9+7 {
			t.Errorf("%d from %d: %d bytes of %d, time %d, %v", c.n, c.off, len(r.Data), r.Size, r.ModTime, err)
			continue
		}
		if c.want > 0 && !bytes.Equal(r.Data, data[c.off:c.off+int64(c.want)]) {
			t.Errorf("%d from %d: wrong bytes", c.n, c.off)
		}
	}
	if f.noRights.Load() != 0 {
		t.Error("opened without the rights of WithBackup")
	}
	for _, c := range [][2]int{{-1, 5}, {0, -5}} {
		if _, err := l.ReadRange(p, int64(c[0]), c[1]); err == nil {
			t.Errorf("%v: no error", c)
		}
	}
	if o, c := f.opened.Load(), f.closed.Load(); o != 7 || c != o {
		t.Errorf("%d opened, %d closed", o, c)
	}
	// Through the reader of the viewer.
	rf, err := vfs.OpenRange(l, p)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(io.NewSectionReader(rf, 0, rf.Size())); err != nil || !bytes.Equal(got, data) {
		t.Errorf("whole file: %d bytes, %v", len(got), err)
	}
}

// Contents are read only under a lease for reading and only in its folders,
// also if the path leads elsewhere once the file is opened.
func TestReadRangeRefused(t *testing.T) {
	f := newReadFS([]byte("secret"))
	job := pair(t, f)
	p := tp("dir") + sepOf() + "x"
	if _, err := job.ReadRange(p, 0, 5); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("under the lease of a job: %v", err)
	}
	l := readLease(t, f)
	if _, err := l.ReadRange(tp("other"), 0, 5); !errors.Is(err, ErrOutsideJob) {
		t.Errorf("outside: %v, want ErrOutsideJob", err)
	}
	if n := f.opened.Load(); n != 0 {
		t.Errorf("%d files opened", n)
	}
	f.real = tp("other") // swapped after the check
	if r, err := l.ReadRange(p, 0, 5); !errors.Is(err, ErrOutsideJob) || len(r.Data) != 0 {
		t.Errorf("swapped: %q, %v, want ErrOutsideJob", r.Data, err)
	}
	if f.opened.Load() != 1 || f.closed.Load() != 1 {
		t.Error("the swapped file stays open")
	}
	if _, err := readLease(t, struct{ FS }{&recordFS{}}).ReadRange(p, 0, 5); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("without ReadOpener: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := l.ReadRange(p, 0, 5); !errors.Is(err, ErrNotLeased) {
		t.Errorf("after Close: %v", err)
	}
}
