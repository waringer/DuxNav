package shell

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

func exactTree(t *testing.T, names ...string) string {
	t.Helper()
	dir, err := platform.FinalPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		p := filepath.Join(dir, n)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func free(t *testing.T, dir string) {
	t.Helper()
	if err := os.Rename(dir, dir+"-x"); err != nil {
		t.Errorf("%s is still held: %v", dir, err)
		return
	}
	os.Rename(dir+"-x", dir)
}

// TestExactDelete plays the shell: each entry is held for its turn only, and
// what is not at its place ends the operation.
func TestExactDelete(t *testing.T) {
	dir := exactTree(t, `a\1`, `a\d\in`, `b\2`, `b\3`, `other`)
	in := func(n string) string { return filepath.Join(dir, n) }
	x := &exactDelete{paths: indexPaths([]string{in(`a\d`), in(`a\d\in`), in(`a\1`), in(`b\2`)})}
	defer x.release()
	if !x.before(strings.ToUpper(in(`a\d`))) {
		t.Fatal(x.err)
	}
	if err := os.Rename(in("a"), in("a2")); err == nil {
		t.Fatal("not held")
	}
	// Parts of the entry are its own, also one that is in the list itself: its
	// folder must not be held now.
	if !x.before(in(`a\d\in`)) || x.at != in(`a\d`) || !x.after(in(`a\d\in`), "", true) || x.held == nil {
		t.Fatalf("a part: %v, holds %q", x.err, x.at)
	}
	if !x.after(in(`a\d`), "", true) || x.held != nil {
		t.Fatal("still held after its turn")
	}
	free(t, in("a"))
	// The shell failed: nothing to compare.
	if !x.before(in(`a\1`)) || !x.after(in(`a\1`), in("other"), false) || x.err != nil {
		t.Errorf("failed item: %v", x.err)
	}
	// It moved the right one.
	if !x.before(in(`a\1`)) {
		t.Fatal(x.err)
	}
	os.Rename(in(`a\1`), in("bin"))
	if !x.after(in(`a\1`), in("bin"), true) || x.err != nil {
		t.Errorf("the entry itself: %v", x.err)
	}
	// It moved another one.
	if !x.before(in(`b\2`)) {
		t.Fatal(x.err)
	}
	var pe *os.PathError
	if x.after(in(`b\2`), in("other"), true) || !errors.Is(x.err, platform.ErrOtherEntry) || !errors.As(x.err, &pe) || pe.Path != in(`b\2`) {
		t.Errorf("another entry: %v", x.err)
	}
	free(t, in("b"))
	if x.before(in(`b\2`)) {
		t.Error("goes on after the error")
	}
	// An item nobody asked for, and one behind a junction.
	x = &exactDelete{paths: indexPaths([]string{in(`b\2`)})}
	if x.before(in(`b\3`)) || !errors.Is(x.err, platform.ErrNotThere) {
		t.Errorf("not in the list: %v", x.err)
	}
	os.Rename(in("b"), in("b-old"))
	if err := (local.FS{}).Junction(in("b-old"), in("b")); err != nil {
		t.Fatal(err)
	}
	x = &exactDelete{paths: indexPaths([]string{in(`b\2`)})}
	if x.before(in(`b\2`)) || !errors.Is(x.err, platform.ErrNotThere) {
		t.Errorf("behind a junction: %v", x.err)
	}
}

// TestPathIndex: the shell's path leads to the given one, as sameName has it.
func TestPathIndex(t *testing.T) {
	x := indexPaths([]string{`C:\Dir\a.txt`, `c:\dir\A.TXT`, `C:\Dir\sub\`, `C:\Dir\s`, "C:\\Dir\\\u0250"})
	for path, want := range map[string]string{
		`C:\Dir\a.txt`:       `C:\Dir\a.txt`,
		`c:\dir\A.TXT`:       `C:\Dir\a.txt`, // the first of two
		`C:\DIR\Sub`:         `C:\Dir\sub\`,
		"C:\\dir\\\u2c6f":    "C:\\Dir\\\u0250",
		"C:\\Dir\\\u017f":    "", // no "s"
		`C:\Dir`:             "",
		`C:\Dir\sub\in it`:   "",
		`C:\Dir\another.txt`: "",
	} {
		if got, ok := x.find(path); got != want || ok != (want != "") {
			t.Errorf("find(%+q) = %+q, %v, want %+q", path, got, ok, want)
		}
	}
}

// BenchmarkPathIndex finds each of 10,000 paths once.
func BenchmarkPathIndex(b *testing.B) {
	paths := make([]string, 10000)
	for i := range paths {
		paths[i] = fmt.Sprintf(`C:\Users\someone\Documents\Projects\holiday pictures\IMG_%05d.jpg`, i)
	}
	for b.Loop() {
		x := indexPaths(paths)
		for _, p := range paths {
			if _, ok := x.find(p); !ok {
				b.Fatal(p)
			}
		}
	}
}

// TestSinkAsksExact: the sink stops the shell before an item exactDelete
// refuses.
func TestSinkAsksExact(t *testing.T) {
	s := newDeleteSink(context.Background(), nil)
	defer s.close()
	s.exact = &exactDelete{}
	if hr := sinkPreDeleteItem(s.ptr(), 0x282, 0); hr != copyEngineUserCancelled || s.noBin {
		t.Fatalf("%#x, noBin %v", hr, s.noBin)
	}
}

// binned takes what a test put into the recycle bin out again.
func binned(t *testing.T, bin string) {
	name, ok := strings.CutPrefix(filepath.Base(bin), "$R")
	if !ok || !strings.Contains(bin, `\$Recycle.Bin\`) {
		t.Errorf("not in the recycle bin: %q", bin)
		return
	}
	os.RemoveAll(bin)
	os.Remove(filepath.Join(filepath.Dir(bin), "$I"+name))
}

// TestRecycleExact: the real shell recycles entries whose folders are held; a
// junction in place of a folder stops it, before or while it works.
func TestRecycleExact(t *testing.T) {
	if os.Getenv("DUXNAV_TEST_RECYCLE") == "" {
		t.Skip("set DUXNAV_TEST_RECYCLE=1 to put temp files into the recycle bin")
	}
	l, _ := testLane(t)
	dir := exactTree(t, `a\duxnav-1`, `a\duxnav-d\in`, `b\duxnav-2`, `c\duxnav-3`, `out\duxnav-3`)
	in := func(n string) string { return filepath.Join(dir, n) }
	swap := func() {
		os.Rename(in("c"), in("c-old"))
		if err := (local.FS{}).Junction(in("out"), in("c")); err != nil {
			t.Error(err)
		}
	}
	var got []string
	paths := []string{in(`a\duxnav-1`), in(`a\duxnav-d`), in(`b\duxnav-2`), in(`c\duxnav-3`)}
	err := l.RecycleExact(context.Background(), paths, 0, func(orig, bin string) {
		binned(t, bin)
		if got = append(got, orig); len(got) == 3 {
			swap()
		}
	})
	if !errors.Is(err, platform.ErrNotThere) || strings.Join(got, "|") != strings.Join(paths[:3], "|") {
		t.Errorf("%v, recycled %q", err, got)
	}
	for _, p := range []string{`out\duxnav-3`, `c-old\duxnav-3`} {
		if _, err := os.Stat(in(p)); err != nil {
			t.Error(err)
		}
	}
	free(t, in("a"))
	// The folder and a file in it: the file is gone with the folder.
	dir = exactTree(t, `a\duxnav-d\duxnav-in`)
	got = nil
	err = l.RecycleExact(context.Background(), []string{in(`a\duxnav-d`), in(`a\duxnav-d\duxnav-in`)}, 0, func(orig, bin string) {
		binned(t, bin)
		got = append(got, orig)
	})
	t.Logf("folder and file: %v, %q", err, got)
	if len(got) == 0 || got[0] != in(`a\duxnav-d`) {
		t.Errorf("folder with a file in the list, too: %v, %q", err, got)
	}
}
