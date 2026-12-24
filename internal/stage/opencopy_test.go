package stage

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

func noProgress(int64) {}

func source(name, data string) Source {
	return Source{Name: name, Data: strings.NewReader(data), Size: int64(len(data)), ModTime: time.Unix(1e9, 0)}
}

// wantEmpty fails if the temp folder holds anything.
func wantEmpty(t *testing.T, what string) {
	t.Helper()
	if es, err := os.ReadDir(tempDir()); err != nil || len(es) > 0 {
		t.Errorf("%s: %v stays, %v", what, es, err)
	}
	if len(copies) > 0 {
		t.Errorf("%s: %v still noted", what, copies)
	}
}

// A copy has the name, contents and time of the original and is read-only;
// each has a folder of its own, and RemoveCopies removes them all.
func TestOpenCopy(t *testing.T) {
	fakeTemp(t)
	big := strings.Repeat("0123456789", copyBlock/4)
	var paths []string
	for _, c := range []struct{ name, data string }{{"a.txt", "one"}, {"a.txt", big}, {"empty", ""}, {"dot.", "x"}} {
		var last int64
		p, err := OpenCopy(t.Context(), source(c.name, c.data), func(n int64) {
			if n <= last {
				t.Errorf("%s: progress %d after %d", c.name, n, last)
			}
			last = n
		})
		if err != nil {
			t.Fatal(err)
		}
		if last != int64(len(c.data)) {
			t.Errorf("%s: progress ends at %d of %d", c.name, last, len(c.data))
		}
		if b, err := winpath.ReadFile(p); err != nil || string(b) != c.data {
			t.Errorf("%s: %d bytes, %v", c.name, len(b), err)
		}
		fi, err := winpath.Lstat(p)
		if err != nil || fi.Name() != c.name || !fi.ModTime().Equal(time.Unix(1e9, 0)) || fi.Mode().Perm()&0o222 != 0 {
			t.Errorf("%s: %v, %v", c.name, fi, err)
		}
		if f, err := winpath.OpenFile(p, os.O_WRONLY, 0); err == nil && os.Getuid() != 0 {
			f.Close()
			t.Errorf("%s can be written", c.name)
		}
		paths = append(paths, p)
	}
	if filepath.Dir(paths[0]) == filepath.Dir(paths[1]) {
		t.Error("two copies in one folder")
	}
	if err := RemoveCopies(); err != nil {
		t.Fatal(err)
	}
	wantEmpty(t, "removed")
	if err := RemoveCopies(); err != nil {
		t.Errorf("nothing to remove: %v", err)
	}
}

// Whatever goes wrong, no copy stays behind.
func TestOpenCopyFails(t *testing.T) {
	fakeTemp(t)
	gone := errors.New("gone")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	short := source("a", "abc")
	short.Size = 5
	two := source("a", strings.Repeat("x", 2*copyBlock))
	broken := source("a", "abc")
	broken.Data = io.MultiReader(strings.NewReader("ab"), iotest.ErrReader(gone))
	for _, c := range []struct {
		what     string
		src      Source
		progress func(int64)
		want     error
	}{
		{"cut off", short, noProgress, io.ErrUnexpectedEOF},
		{"read error", broken, noProgress, gone},
		{"cancelled", two, func(int64) { cancel() }, context.Canceled}, // the last one: ends ctx
	} {
		if p, err := OpenCopy(ctx, c.src, c.progress); p != "" || !errors.Is(err, c.want) {
			t.Errorf("%s: %q, %v, want %v", c.what, p, err, c.want)
		}
		wantEmpty(t, c.what)
	}

	old := diskFree
	t.Cleanup(func() { diskFree = old })
	diskFree = func(string) (uint64, uint64, error) { return 2, 10, nil }
	read := source("a", "abc")
	if _, err := OpenCopy(t.Context(), read, noProgress); !errors.Is(err, ErrNoSpace) {
		t.Errorf("full: %v", err)
	}
	if _, err := OpenCopy(t.Context(), source("a", "ab"), noProgress); err != nil {
		t.Errorf("just enough: %v", err)
	}
}

// Sweep removes the copies of dead processes, also read-only ones, and
// keeps those of running ones.
func TestSweepCopies(t *testing.T) {
	tmp := fakeTemp(t)
	mine, err := OpenCopy(t.Context(), source("a", "x"), noProgress)
	if err != nil {
		t.Fatal(err)
	}
	const gone = openPrefix + "2147483000" // no such process
	dead := []string{gone, gone + "-ABC234"}
	kept := []string{openPrefix + "x", openPrefix + "x-ABC", openPrefix + "-1", gone + "-", gone + "-A B", gone + "-ABC-1",
		openPrefix + strconv.Itoa(os.Getppid()) + "-ABC"}
	for _, n := range slices.Concat(dead, kept) {
		d := filepath.Join(tmp, n)
		write(t, filepath.Join(d, "1", "f"), "f")
		if err := os.Chmod(filepath.Join(d, "1", "f"), 0o400); err != nil {
			t.Fatal(err)
		}
	}
	if err := Sweep(); err != nil {
		t.Fatal(err)
	}
	for _, n := range dead {
		if _, err := os.Stat(filepath.Join(tmp, n)); !os.IsNotExist(err) {
			t.Errorf("%s, of a dead process, stays: %v", n, err)
		}
	}
	if _, err := os.Stat(mine); err != nil {
		t.Errorf("own copy removed: %v", err)
	}
	for _, n := range kept {
		if _, err := os.Stat(filepath.Join(tmp, n, "1", "f")); err != nil {
			t.Errorf("%s removed: %v", n, err)
		}
	}
}

// fakeRandom makes the folder of the next copies dir.
func fakeRandom(t *testing.T) (dir string) {
	t.Helper()
	old := randomName
	randomName = func() string { return "TAKEN" }
	t.Cleanup(func() { randomName = old })
	return filepath.Join(tempDir(), openPrefix+strconv.Itoa(os.Getpid())+"-TAKEN")
}

// A folder that somebody else made under the name is not used, nor removed.
func TestOpenCopyTaken(t *testing.T) {
	fakeTemp(t)
	dir := fakeRandom(t)
	write(t, filepath.Join(dir, "other"), "x")
	if p, err := OpenCopy(t.Context(), source("a", "secret"), noProgress); p != "" || !errors.Is(err, fs.ErrExist) {
		t.Errorf("%q, %v; want fs.ErrExist", p, err)
	}
	if err := RemoveCopies(); err != nil {
		t.Error(err)
	}
	if es, err := os.ReadDir(dir); err != nil || len(es) != 1 || es[0].Name() != "other" {
		t.Errorf("the folder holds %v, %v", es, err)
	}
}
