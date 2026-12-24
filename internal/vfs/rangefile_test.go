package vfs

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"testing"
)

// rangeFS is one file read in parts of max bytes at most.
type rangeFS struct {
	data  []byte
	mod   int64
	max   int
	reads int
	err   error
}

func (f *rangeFS) ReadRange(_ string, off int64, n int) (FileRange, error) {
	f.reads++
	if f.err != nil {
		return FileRange{}, f.err
	}
	rest := f.data[min(off, int64(len(f.data))):]
	return FileRange{Data: bytes.Clone(rest[:min(n, f.max, len(rest))]), Size: int64(len(f.data)), ModTime: f.mod}, nil
}

func setRangeBlock(t *testing.T, n int) {
	old := rangeBlock
	rangeBlock = n
	t.Cleanup(func() { rangeBlock = old })
}

// A RangeFile reads across blocks, also shorter ones than asked for, and
// reads each only once for a reader that goes on in small steps.
func TestRangeFile(t *testing.T) {
	setRangeBlock(t, 10)
	data := []byte("0123456789abcdefghijklmnopqrstuvwxyz")
	for _, m := range []int{10, 7} {
		src := &rangeFS{data: data, max: m}
		f, err := OpenRange(src, "x")
		if err != nil || f.Size() != 36 {
			t.Fatalf("OpenRange = %v, size %d", err, f.Size())
		}
		got, err := io.ReadAll(io.LimitReader(io.NewSectionReader(f, 0, f.Size()), 1000))
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("parts of %d: %q, %v", m, got, err)
		}
		if want := (36 + m - 1) / m; src.reads != want {
			t.Errorf("parts of %d: %d reads, want %d", m, src.reads, want)
		}
		b := make([]byte, 5)
		if n, err := f.ReadAt(b, 8); n != 5 || err != nil || string(b) != "89abc" {
			t.Errorf("back: %d %q %v", n, b, err)
		}
		if n, err := f.ReadAt(b, 34); n != 2 || err != io.EOF || string(b[:n]) != "yz" {
			t.Errorf("at the end: %d %q %v", n, b, err)
		}
		if n, err := f.ReadAt(b, 99); n != 0 || err != io.EOF {
			t.Errorf("behind the end: %d %v", n, err)
		}
		if _, err := f.ReadAt(b, -1); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("negative offset: %v", err)
		}
	}
	f, err := OpenRange(&rangeFS{max: 10}, "empty")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := f.ReadAt(make([]byte, 1), 0); n != 0 || err != io.EOF {
		t.Errorf("empty: %d %v", n, err)
	}
}

// Two versions of a file are never mixed; errors name the file as those of
// the system do.
func TestRangeFileErrors(t *testing.T) {
	setRangeBlock(t, 10)
	b := make([]byte, 5)
	for name, change := range map[string]func(*rangeFS){
		"time": func(s *rangeFS) { s.mod++ },
		"size": func(s *rangeFS) { s.data = append(s.data, 'x') },
		"cut":  func(s *rangeFS) { s.max = 0 },
	} {
		src := &rangeFS{data: make([]byte, 30), max: 10}
		f, err := OpenRange(src, "x")
		if err != nil {
			t.Fatal(err)
		}
		change(src)
		if _, err := f.ReadAt(b, 0); err != nil {
			t.Errorf("%s: the block read before: %v", name, err)
		}
		_, err = f.ReadAt(b, 20)
		if pe, ok := err.(*fs.PathError); !ok || pe.Path != "x" || !errors.Is(err, ErrChanged) {
			t.Errorf("%s: %v, want ErrChanged", name, err)
		}
	}
	gone := errors.New("gone")
	_, err := OpenRange(&rangeFS{err: gone}, "x")
	if pe, ok := err.(*fs.PathError); !ok || !errors.Is(pe, gone) {
		t.Errorf("OpenRange = %v", err)
	}
	pe := &fs.PathError{Op: "open", Path: "x", Err: gone}
	if _, err := OpenRange(&rangeFS{err: pe}, "x"); err != error(pe) {
		t.Errorf("wrapped twice: %v", err)
	}
}
