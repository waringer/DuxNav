package thumbs

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// put writes a file of n bytes that is age old, with its folders.
func put(t *testing.T, n int, age time.Duration, elem ...string) {
	t.Helper()
	p := filepath.Join(elem...)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-age)
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

// tree returns the files below dir (path with slashes → size).
func tree(t *testing.T, dir string) map[string]int64 {
	t.Helper()
	files := map[string]int64{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		files[filepath.ToSlash(rel)] = info.Size()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// The chosen folder already has a folder "v1" of somebody else: counting,
// pruning and Clear leave its files alone, also those with names similar to
// the cache files (Copilot and Meta reviews 2026-12-22).
func TestCacheForeignFiles(t *testing.T) {
	dir := t.TempDir()
	v := filepath.Join(dir, version)
	hex62 := strings.Repeat("0", 62)
	const old = 1000 * time.Hour // older than all cache files
	for _, name := range []string{
		"readme.txt",
		"12345.tmp",
		"ab" + hex62 + ".jpg", // not in its folder
		"photos/a.jpg",
		"photos/ab/ab" + hex62 + ".jpg",
		"photos/1.tmp",
		"AC/AC" + hex62 + ".jpg",
		"abc/ab" + hex62 + ".jpg",
		"ab/note.txt",
		"ab/foo.tmp",
		"ab/.tmp",
		"ab/duxnav-.tmp",
		"ab/duxnav-x.tmp",
		"ab/ab" + hex62[1:] + ".jpg",
		"ab/ab" + hex62 + "0.jpg",
		"ab/cd" + hex62 + ".jpg",
		"ab/ab" + hex62 + ".gif",
		"ab/ab" + hex62 + ".jpg.bak",
		"ab/ab" + hex62,
		"ab/ab" + strings.Repeat("A", 62) + ".jpg",
		"ab/ab" + strings.Repeat("g", 62) + ".jpg",
		"ab/ab" + strings.Repeat("1", 62) + ".jpg/inside.txt", // a folder
	} {
		put(t, 5000, old, v, filepath.FromSlash(name))
	}
	foreign := tree(t, v)

	c := Open(dir, 1<<30)
	c.wg.Wait()
	if c.Usage() != 0 {
		t.Errorf("counted %d bytes of foreign files", c.Usage())
	}
	fill(t, c, 10)
	finish(c)

	own := func() map[string]int64 {
		m := tree(t, v)
		maps.DeleteFunc(m, func(name string, _ int64) bool { _, ok := foreign[name]; return ok })
		return m
	}
	check := func(when string) {
		t.Helper()
		now := tree(t, v)
		for _, name := range slices.Sorted(maps.Keys(foreign)) {
			if now[name] != foreign[name] {
				t.Errorf("%s: %s is gone", when, name)
			}
		}
	}
	total := sum(own())
	if len(own()) != 10 {
		t.Fatalf("own files %v", own())
	}

	c = Open(dir, total/2)
	finish(c) // counts and prunes
	check("pruned")
	if left := own(); sum(left) > total/2 || len(left) == 0 || c.Usage() != sum(left) {
		t.Errorf("pruned: usage %d, limit %d, own %v", c.Usage(), total/2, left)
	}

	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	check("cleared")
	if left := own(); len(left) != 0 || c.Usage() != 0 {
		t.Errorf("cleared: usage %d, own %v", c.Usage(), left)
	}
}

// Temporary files left over go when they are old, with the prefix and as
// they were named before it; Clear removes the new ones too.
func TestCacheTempFiles(t *testing.T) {
	dir := t.TempDir()
	v := filepath.Join(dir, version)
	put(t, 10, 2*staleTemp, v, "duxnav-1.tmp")
	put(t, 10, 2*staleTemp, v, "ab", "duxnav-2.tmp")
	put(t, 10, 2*staleTemp, v, "ab", "3456.tmp")
	put(t, 10, 0, v, "duxnav-4.tmp")
	put(t, 10, 0, v, "ab", "duxnav-5.tmp")
	put(t, 10, 0, v, "ab", "6789.tmp")

	c := Open(dir, 1<<30)
	finish(c)
	got := slices.Sorted(maps.Keys(tree(t, v)))
	if want := []string{"ab/6789.tmp", "ab/duxnav-5.tmp", "duxnav-4.tmp"}; !slices.Equal(got, want) {
		t.Errorf("counted: left %v, want %v", got, want)
	}
	if c.Usage() != 0 {
		t.Errorf("usage %d", c.Usage())
	}
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	if left := tree(t, v); len(left) != 0 {
		t.Errorf("cleared: left %v", left)
	}
}

// The names store and usable give their temporary files are recognized.
func TestCacheTempNames(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), tempPattern)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	if name := filepath.Base(f.Name()); !isTemp(name, false) {
		t.Errorf("%s is not recognized", name)
	}
}

// Clear removes the folders of the cache that are empty afterwards; one
// with a foreign file stays, without an error.
func TestCacheClearFolders(t *testing.T) {
	c := Open(t.TempDir(), 1<<30)
	defer c.Close()
	name := strings.Repeat("0", 62) + ".jpg"
	put(t, 10, 0, c.Dir(), "ab", "ab"+name)
	put(t, 10, 0, c.Dir(), "cd", "cd"+name)
	put(t, 10, 0, c.Dir(), "cd", "mine.txt")
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(c.Dir(), "ab")); !os.IsNotExist(err) {
		t.Errorf("the empty folder is left: %v", err)
	}
	if left := tree(t, c.Dir()); len(left) != 1 || left["cd/mine.txt"] != 10 {
		t.Errorf("left %v", left)
	}
}

// A folder of the cache that is there in upper case is used by Windows; the
// files in it are of the cache.
func TestCacheUpperCaseFolder(t *testing.T) {
	dir := t.TempDir()
	put(t, 10, 0, dir, version, "AB", "ab"+strings.Repeat("0", 62)+".jpg")
	c := Open(dir, 1<<30)
	finish(c)
	if c.Usage() != 10 {
		t.Errorf("usage %d", c.Usage())
	}
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	if left := tree(t, c.Dir()); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

// Clear works when the folder of the cache was removed meanwhile.
func TestCacheClearMissing(t *testing.T) {
	c := Open(t.TempDir(), 1<<30)
	defer c.Close()
	c.wg.Wait()
	if err := os.Remove(c.Dir()); err != nil {
		t.Fatal(err)
	}
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.Dir()); err != nil {
		t.Error(err)
	}
}
