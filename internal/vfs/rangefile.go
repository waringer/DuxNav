package vfs

import (
	"errors"
	"io"
	"io/fs"
	"sync"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
)

// ReadFile is a file open for reading.
type ReadFile interface {
	io.ReaderAt
	io.Closer
	Stat() (fs.FileInfo, error)
}

// rangeBlock is how much a RangeFile reads at once (a variable for tests).
var rangeBlock = 1 << 20

// ErrChanged is returned by a RangeFile if the file is another version than
// at the start.
var ErrChanged = i18n.Errorf("the file changed while it was read")

// RangeFile reads a file of a RangeReader as an io.ReaderAt. It keeps the
// last block read, for readers that go on in small steps. Its errors besides
// io.EOF name the file (*fs.PathError).
type RangeFile struct {
	src  RangeReader
	path string
	size int64
	mod  int64

	mu  sync.Mutex
	off int64 // of buf
	buf []byte
}

// OpenRange returns the file path of src and reads its first block. It may
// block, as its ReadAt.
func OpenRange(src RangeReader, path string) (*RangeFile, error) {
	f := &RangeFile{src: src, path: path}
	r, err := src.ReadRange(path, 0, rangeBlock)
	if err != nil {
		return nil, f.err(err)
	}
	f.size, f.mod, f.buf = r.Size, r.ModTime, r.Data
	return f, nil
}

// Size is the size of the file when it was opened.
func (f *RangeFile) Size() int64 { return f.size }

// ModTime is when the file was changed last, when it was opened.
func (f *RangeFile) ModTime() time.Time { return time.Unix(0, f.mod) }

// ReadAt is that of io.ReaderAt.
func (f *RangeFile) ReadAt(b []byte, off int64) (int, error) {
	if off < 0 {
		return 0, f.err(fs.ErrInvalid)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for n < len(b) {
		at := off + int64(n)
		if at >= f.size {
			return n, io.EOF
		}
		if at < f.off || at >= f.off+int64(len(f.buf)) {
			if err := f.fill(at); err != nil {
				return n, f.err(err)
			}
		}
		n += copy(b[n:], f.buf[at-f.off:])
	}
	return n, nil
}

// fill reads the block from off, which lies in the file. The caller holds mu.
func (f *RangeFile) fill(off int64) error {
	r, err := f.src.ReadRange(f.path, off, rangeBlock)
	if err != nil {
		return err
	}
	if r.Size != f.size || r.ModTime != f.mod || len(r.Data) == 0 {
		return ErrChanged
	}
	f.off, f.buf = off, r.Data
	return nil
}

// err returns err as a *fs.PathError.
func (f *RangeFile) err(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return err
	}
	return &fs.PathError{Op: "read", Path: f.path, Err: err}
}
