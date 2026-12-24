package thumbs

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// cacheFiles returns the files below the folder of c (name → size).
func cacheFiles(t *testing.T, c *Cache) map[string]int64 {
	t.Helper()
	files := map[string]int64{}
	filepath.WalkDir(c.Dir(), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			info, _ := d.Info()
			files[filepath.Base(p)] = info.Size()
		}
		return nil
	})
	return files
}

func sum(files map[string]int64) int64 {
	var n int64
	for _, s := range files {
		n += s
	}
	return n
}

func stats(c *Cache) string {
	h, m := c.Stats()
	return fmt.Sprintf("%d/%d", h, m)
}

// A second Get comes from the disk; another size or time of the file is
// another thumbnail. Opaque ones are JPEG, transparent ones PNG; a hit
// renews the time of an old cache file.
func TestCacheHits(t *testing.T) {
	src := t.TempDir()
	c := Open(t.TempDir(), 1<<30)
	defer c.Close()
	if c.Err() != nil || c.Dir() == "" {
		t.Fatal(c.Err())
	}
	// Counting ends first: a file written meanwhile may be counted twice, and
	// the usage is compared exactly below.
	c.wg.Wait()
	p := write(t, src, "a.png", encoded(t, func(w io.Writer) error { return png.Encode(w, quad(400, 200)) }))
	mod := time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC)
	for i, want := range []string{"0/1", "1/1"} {
		img, err := c.Get(p, 1000, mod, 100)
		if err != nil || img.Bounds() != image.Rect(0, 0, 100, 50) || stats(c) != want {
			t.Fatalf("get %d: %v %v, stats %s", i, img.Bounds(), err, stats(c))
		}
	}
	c.Get(p, 1000, mod.Add(time.Second), 100)
	c.Get(p, 1001, mod, 100)
	c.Get(p, 1000, mod, 200)
	if stats(c) != "1/4" {
		t.Fatalf("stats %s", stats(c))
	}
	k := key(p, 1000, mod, 100)
	jpg := filepath.Join(c.Dir(), k[:2], k+".jpg")
	if _, err := os.Stat(jpg); err != nil {
		t.Fatal(err)
	}

	old := time.Now().Add(-3 * 24 * time.Hour)
	os.Chtimes(jpg, old, old)
	c.Get(p, 1000, mod, 100)
	if st, _ := os.Stat(jpg); time.Since(st.ModTime()) > time.Hour {
		t.Errorf("hit did not renew the time: %v", st.ModTime())
	}

	tp := image.NewNRGBA(image.Rect(0, 0, 50, 50))
	tp.SetNRGBA(1, 1, color.NRGBA{0xff, 0, 0, 0xff})
	q := write(t, src, "t.png", encoded(t, func(w io.Writer) error { return png.Encode(w, tp) }))
	c.Get(q, 1, mod, 100)
	k = key(q, 1, mod, 100)
	if _, err := os.Stat(filepath.Join(c.Dir(), k[:2], k+".png")); err != nil {
		t.Fatal(err)
	}
	if got, want := c.Usage(), sum(cacheFiles(t, c)); got != want {
		t.Errorf("usage %d, files %d", got, want)
	}
}

// A damaged file is remembered and not decoded again; a too large one and
// a missing one are not.
func TestCacheFailures(t *testing.T) {
	src := t.TempDir()
	c := Open(t.TempDir(), 1<<30)
	defer c.Close()
	mod := time.Now()
	bad := write(t, src, "bad.jpg", []byte("damaged"))
	for i, want := range []string{"0/1", "1/1"} {
		if _, err := c.Get(bad, 7, mod, 100); !errors.Is(err, ErrUnsupported) || stats(c) != want {
			t.Fatalf("damaged %d: %v, stats %s", i, err, stats(c))
		}
	}
	k := key(bad, 7, mod, 100)
	if _, err := os.Stat(filepath.Join(c.Dir(), k[:2], k+".err")); err != nil {
		t.Fatal(err)
	}

	big := write(t, src, "big.png", pngHeader(20000, 20000))
	missing := filepath.Join(src, "missing.png")
	for i := range 2 {
		if _, err := c.Get(big, 50, mod, 100); !errors.Is(err, ErrTooLarge) {
			t.Fatalf("too large %d: %v", i, err)
		}
		if _, err := c.Get(missing, 50, mod, 100); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("missing %d: %v", i, err)
		}
	}
	if stats(c) != "1/5" || len(cacheFiles(t, c)) != 1 {
		t.Fatalf("stats %s, files %v", stats(c), cacheFiles(t, c))
	}
}

// finish waits until counting and pruning are done, also a pruning that
// counting starts, then closes c (Close alone ends them early).
func finish(c *Cache) {
	c.wg.Wait()
	c.Close()
}

// fill makes n thumbnails of different files and gives their cache files
// the times now-n … now-1 hours (the first one is the oldest); it returns
// their names in that order.
func fill(t *testing.T, c *Cache, n int) []string {
	t.Helper()
	src := t.TempDir()
	var names []string
	now := time.Now()
	for i := range n {
		img := quad(200+i, 100)
		p := write(t, src, fmt.Sprintf("%d.png", i), encoded(t, func(w io.Writer) error { return png.Encode(w, img) }))
		if _, err := c.Get(p, int64(i), now, 128); err != nil {
			t.Fatal(err)
		}
		k := key(p, int64(i), now, 128)
		at := now.Add(time.Duration(i-n) * time.Hour)
		if err := os.Chtimes(filepath.Join(c.Dir(), k[:2], k+".jpg"), at, at); err != nil {
			t.Fatal(err)
		}
		names = append(names, k+".jpg")
	}
	return names
}

// A smaller limit removes the oldest files down to 90 % of it; a new Open
// counts the files that are left.
func TestCachePrune(t *testing.T) {
	dir := t.TempDir()
	c := Open(dir, 1<<30)
	names := fill(t, c, 20)
	files := cacheFiles(t, c)
	total := sum(files)
	limit := total / 2
	c.SetLimit(limit)
	finish(c)

	left := cacheFiles(t, c)
	if sum(left) > limit/10*9 || len(left) == 0 {
		t.Fatalf("left %d bytes in %d files, limit %d", sum(left), len(left), limit)
	}
	// The newest are left: no file is older than one removed.
	removedSeen := false
	for _, n := range slices.Backward(names) {
		_, ok := left[n]
		if !ok {
			removedSeen = true
		} else if removedSeen {
			t.Fatalf("%s is left although a newer one was removed (left %d of %d)", n, len(left), len(names))
		}
	}
	if c.Usage() != sum(left) {
		t.Errorf("usage %d, files %d", c.Usage(), sum(left))
	}

	// Writing beyond the limit prunes as well.
	c2 := Open(dir, limit)
	finish(c2)
	if c2.Usage() != sum(left) {
		t.Errorf("counted %d, files %d", c2.Usage(), sum(left))
	}
	c3 := Open(dir, limit)
	fill(t, c3, 20)
	finish(c3)
	if got := sum(cacheFiles(t, c3)); got > limit {
		t.Errorf("after writing: %d bytes, limit %d", got, limit)
	}
}

// Clear removes everything; the thumbnails are made again.
func TestCacheClear(t *testing.T) {
	c := Open(t.TempDir(), 1<<30)
	defer c.Close()
	fill(t, c, 3)
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	if c.Usage() != 0 || len(cacheFiles(t, c)) != 0 {
		t.Fatalf("usage %d, files %v", c.Usage(), cacheFiles(t, c))
	}
	fill(t, c, 1)
	if _, made := c.Stats(); made != 4 || len(cacheFiles(t, c)) != 1 {
		t.Fatalf("made %d, files %v", made, cacheFiles(t, c))
	}
}

// A folder that cannot be used gives Err; the thumbnails are still made.
// Without a folder there is no error.
func TestCacheUnusable(t *testing.T) {
	file := write(t, t.TempDir(), "file", []byte("x"))
	src := t.TempDir()
	p := write(t, src, "a.png", encoded(t, func(w io.Writer) error { return png.Encode(w, quad(40, 20)) }))
	for _, c := range []*Cache{Open(file, 1<<30), Open("", 1<<30)} {
		img, err := c.Get(p, 1, time.Now(), 100)
		if err != nil || img.Bounds().Dx() != 40 || c.Dir() != "" {
			t.Fatalf("get: %v %v", img, err)
		}
		c.Close()
	}
	if c := Open(file, 1); c.Err() == nil || !strings.Contains(c.Err().Error(), "thumbnail cache") {
		t.Fatalf("err %v", c.Err())
	}
	if c := Open("", 1); c.Err() != nil {
		t.Fatalf("without folder: %v", c.Err())
	}
}

// Two caches on the same folder (two processes) at the same time.
func TestCacheShared(t *testing.T) {
	dir, src := t.TempDir(), t.TempDir()
	var paths []string
	for i := range 10 {
		img := quad(100+i, 50)
		paths = append(paths, write(t, src, fmt.Sprintf("%d.png", i), encoded(t, func(w io.Writer) error { return png.Encode(w, img) })))
	}
	a, b := Open(dir, 1<<30), Open(dir, 1<<30)
	mod := time.Now()
	var wg sync.WaitGroup
	errs := make(chan error, 80)
	for g := range 8 {
		c := a
		if g%2 == 1 {
			c = b
		}
		wg.Go(func() {
			for i, p := range paths {
				img, err := c.Get(p, int64(i), mod, 64)
				if err == nil && img.Bounds().Dx() != 64 {
					err = fmt.Errorf("%s: %v", p, img.Bounds())
				}
				if err != nil {
					errs <- err
				}
			}
		})
	}
	wg.Wait()
	finish(a)
	finish(b)
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	files := cacheFiles(t, a)
	for n := range files {
		if !strings.HasSuffix(n, ".jpg") {
			t.Errorf("left over: %s", n)
		}
	}
	if len(files) != 10 {
		t.Errorf("%d files", len(files))
	}
}

func TestDirOf(t *testing.T) {
	cfg, cache := filepath.Join("C:", "cfg"), filepath.Join("C:", "local", "DuxNav")
	abs, _ := filepath.Abs(filepath.Join("x", "thumbs"))
	for setting, want := range map[string]string{
		"":                               filepath.Join(cache, "thumbs"),
		"cache":                          filepath.Join(cfg, "cache"),
		filepath.Join("..", "th"):        filepath.Join("C:", "th"),
		abs:                              abs,
		abs + string(filepath.Separator): abs,
	} {
		if got := DirOf(setting, cfg, cache); got != want {
			t.Errorf("%q: %q, want %q", setting, got, want)
		}
	}
}
