package stage

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
)

// fakeTemp makes a fresh folder the temp folder for one test.
func fakeTemp(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	old := tempDir
	tempDir = func() string { return tmp }
	t.Cleanup(func() { tempDir = old })
	return tmp
}

func write(t *testing.T, p, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestVolatile(t *testing.T) {
	tmp := fakeTemp(t)
	own := filepath.Join(tmp, prefix+"1", "1", "0", "a")
	for _, c := range []struct {
		paths []string
		want  bool
	}{
		{nil, false},
		{[]string{filepath.Join(tmp, "7zE1", "a")}, true},
		{[]string{filepath.Join(tmp, "7zE1", "a"), filepath.Join(tmp, "b")}, true},
		{[]string{filepath.Join(tmp, "7zE1", "a"), filepath.Join(filepath.Dir(tmp), "x")}, false},
		{[]string{tmp}, false}, // the temp folder itself
		{[]string{tmp + "x" + string(filepath.Separator) + "a"}, false},
		{[]string{own}, false}, // staged already
	} {
		if got := Volatile(c.paths); got != c.want {
			t.Errorf("Volatile(%q) = %v, want %v", c.paths, got, c.want)
		}
	}
}

// TestStageOutlivesSource stages files as an archiver offers them, removes
// the originals as the archiver does and checks that the staged copies are
// whole.
func TestStageOutlivesSource(t *testing.T) {
	tmp := fakeTemp(t)
	src := filepath.Join(tmp, "7zE1")
	write(t, filepath.Join(src, "a.txt"), "aaa")
	write(t, filepath.Join(src, "d", "sub", "b.txt"), "bbb")
	write(t, filepath.Join(src, "d", "ro.txt"), "ro")
	if err := os.Chmod(filepath.Join(src, "d", "ro.txt"), 0o444); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(tmp, "7zE2", "a.txt") // the same name as a source
	write(t, other, "other")
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(src, "d"), old, old); err != nil {
		t.Fatal(err)
	}

	sources := []string{filepath.Join(src, "a.txt"), filepath.Join(src, "d"), other}
	staged, marks, dir, err := Stage(sources)
	if err != nil {
		t.Fatal(err)
	}
	for i, rels := range [][]string{{""}, {"", "ro.txt", "sub", filepath.Join("sub", "b.txt")}, {""}} {
		if got := slices.Sorted(maps.Keys(marks[i])); !slices.Equal(got, rels) {
			t.Errorf("marks of %q: %q, want %q", sources[i], got, rels)
		}
		for rel, m := range marks[i] { // linking changed nothing
			if now, err := platform.Stamp(filepath.Join(sources[i], rel)); err != nil || m != now {
				t.Errorf("mark %q of %q: %+v, now %+v, %v", rel, sources[i], m, now, err)
			}
		}
	}
	if len(staged) != len(sources) {
		t.Fatalf("staged %d of %d", len(staged), len(sources))
	}
	for i, s := range staged {
		if filepath.Base(s) != filepath.Base(sources[i]) {
			t.Errorf("staged %q as %q", sources[i], s)
		}
		if _, ok := below(s, dir); !ok {
			t.Errorf("staged %q outside %q", s, dir)
		}
	}
	if Volatile(staged) {
		t.Error("staged paths count as volatile")
	}

	// The archiver cleans up (read-only files too).
	os.Chmod(filepath.Join(src, "d", "ro.txt"), 0o644)
	if err := os.RemoveAll(src); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Dir(other)); err != nil {
		t.Fatal(err)
	}

	for p, want := range map[string]string{
		staged[0]:                                "aaa",
		filepath.Join(staged[1], "sub", "b.txt"): "bbb",
		filepath.Join(staged[1], "ro.txt"):       "ro",
		staged[2]:                                "other",
	} {
		got, err := os.ReadFile(p)
		if err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", p, got, err, want)
		}
	}
	if fi, err := os.Stat(staged[1]); err != nil || !fi.ModTime().Equal(old) {
		t.Errorf("staged folder time %v, %v; want %v", fi.ModTime(), err, old)
	}

	// A second drop gets a folder of its own.
	write(t, filepath.Join(tmp, "7zE3", "c"), "c")
	_, _, dir2, err := Stage([]string{filepath.Join(tmp, "7zE3", "c")})
	if err != nil || dir2 == dir {
		t.Fatalf("second stage %q, %v", dir2, err)
	}

	// Read-only files go too (an archive's .git folder has them).
	if err := os.Chmod(filepath.Join(staged[1], "ro.txt"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := Remove(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("%s still there: %v", dir, err)
	}
	root := filepath.Dir(dir)
	if _, err := os.Stat(root); err != nil {
		t.Errorf("process folder removed while a drop is staged: %v", err)
	}
	if err := Remove(dir2); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Errorf("empty process folder %s still there: %v", root, err)
	}
}

func TestStageMissingSourceLeavesNothing(t *testing.T) {
	tmp := fakeTemp(t)
	write(t, filepath.Join(tmp, "7zE1", "a"), "a")
	_, _, _, err := Stage([]string{filepath.Join(tmp, "7zE1", "a"), filepath.Join(tmp, "7zE1", "gone")})
	if err == nil {
		t.Fatal("no error for a missing source")
	}
	if _, err := os.Stat(filepath.Join(tmp, prefix+strconv.Itoa(os.Getpid()))); !os.IsNotExist(err) {
		t.Errorf("staging folder left behind: %v", err)
	}
}

// TestCopyFileKeepsReadOnly checks that the copy fallback (no hard links)
// keeps a read-only original read-only, as the hard link path does.
func TestCopyFileKeepsReadOnly(t *testing.T) {
	tmp := t.TempDir()
	from := filepath.Join(tmp, "ro.txt")
	write(t, from, "ro")
	if err := os.Chmod(from, 0o444); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(from)
	if err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(tmp, "copy.txt")
	if err := copyFile(from, to); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(from, 0o644); os.Chmod(to, 0o644) })
	got, err := os.Lstat(to)
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode().Perm() != fi.Mode().Perm() {
		t.Errorf("copy mode %v, want %v", got.Mode().Perm(), fi.Mode().Perm())
	}
}

func TestSweep(t *testing.T) {
	tmp := fakeTemp(t)
	dead := filepath.Join(tmp, prefix+"2147483000") // no such process
	mine := filepath.Join(tmp, prefix+strconv.Itoa(os.Getpid()))
	foreign := filepath.Join(tmp, prefix+"x")
	// Not a process ID: negative, 0, beyond uint32 (once wrapped around
	// to a dead process and removed).
	negative := filepath.Join(tmp, prefix+"-1")
	zero := filepath.Join(tmp, prefix+"0")
	tooLarge := filepath.Join(tmp, prefix+"4294967297")
	for _, d := range []string{dead, mine, foreign, negative, zero, tooLarge} {
		write(t, filepath.Join(d, "1", "0", "f"), "f")
	}
	if err := Sweep(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dead); !os.IsNotExist(err) {
		t.Errorf("folder of a dead process stays: %v", err)
	}
	for _, d := range []string{mine, foreign, negative, zero, tooLarge} {
		if _, err := os.Stat(d); err != nil {
			t.Errorf("%s removed: %v", d, err)
		}
	}
}
