package job

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/testtemp"
)

// removeRecycle is a recycle bin that deletes.
func removeRecycle(_ context.Context, ps []string, done func(orig, bin string)) error {
	for _, p := range ps {
		if err := testtemp.RemoveAll(p); err != nil {
			return err
		}
		done(p, "")
	}
	return nil
}

// binRecycle is a recycle bin in the folder bin: it moves each path there
// as $R… with a record $I… next to it, as Windows does.
func binRecycle(bin string) func(context.Context, []string, func(orig, bin string)) error {
	n := 0
	return func(_ context.Context, ps []string, done func(orig, bin string)) error {
		for _, p := range ps {
			n++
			name := fmt.Sprintf("%06d%s", n, filepath.Ext(p))
			r := filepath.Join(bin, "$R"+name)
			if err := testtemp.Rename(p, r); err != nil {
				return err
			}
			os.WriteFile(filepath.Join(bin, "$I"+name), []byte(p), 0o644)
			done(p, r)
		}
		return nil
	}
}

// undone takes back the job i and returns the Undo job.
func undone(t *testing.T, q *Queue, i Info) Info {
	t.Helper()
	s, ok := UndoSpec(i.Undo)
	if !ok {
		t.Fatalf("nothing to undo: %+v", i)
	}
	return run(t, q, s)
}

func TestUndo(t *testing.T) {
	two := func(src string) []string { return []string{filepath.Join(src, "dir"), filepath.Join(src, "f.txt")} }
	setup := func(t *testing.T) (root, src, dst string) {
		root = t.TempDir()
		src, dst = filepath.Join(root, "a"), filepath.Join(root, "b")
		sample(t, src)
		os.Mkdir(dst, 0o755)
		return root, src, dst
	}
	t.Run("rename", func(t *testing.T) {
		root := t.TempDir()
		write(t, filepath.Join(root, "x.txt"), "x")
		q := newQueue(t, Config{})
		i := run(t, q, Spec{Kind: Rename, Sources: []string{filepath.Join(root, "x.txt")}, Names: []string{"y.txt"}})
		want := []UndoStep{{Op: UndoMove, From: filepath.Join(root, "x.txt"), To: filepath.Join(root, "y.txt")}}
		if !slices.Equal(unstamped(i.Undo), want) {
			t.Fatalf("undo %+v", i.Undo)
		}
		noErrors(t, undone(t, q, i))
		if got := tree(t, root); !slices.Equal(got, []string{"x.txt=x"}) {
			t.Fatalf("%v", got)
		}
	})
	t.Run("mkdir", func(t *testing.T) {
		root := t.TempDir()
		os.Mkdir(filepath.Join(root, "a"), 0o755)
		q := newQueue(t, Config{})
		i := run(t, q, Spec{Kind: Mkdir, Dest: root, Names: []string{filepath.Join("a", "b", "c")}})
		if len(i.Undo) != 2 {
			t.Fatalf("undo %+v", i.Undo)
		}
		noErrors(t, undone(t, q, i))
		if got := tree(t, root); !slices.Equal(got, []string{"a/"}) {
			t.Fatalf("%v", got)
		}
	})
	t.Run("mkdir not empty", func(t *testing.T) {
		root := t.TempDir()
		q := newQueue(t, Config{})
		i := run(t, q, Spec{Kind: Mkdir, Dest: root, Names: []string{"d"}})
		write(t, filepath.Join(root, "d", "x.txt"), "x")
		u := undone(t, q, i)
		if len(u.Errors) != 1 || u.Errors[0].Redo == nil {
			t.Fatalf("errors %+v", u.Errors)
		}
		if got := tree(t, root); !slices.Equal(got, []string{"d/", "d/x.txt=x"}) {
			t.Fatalf("%v", got)
		}
	})
	t.Run("create and link", func(t *testing.T) {
		root := t.TempDir()
		write(t, filepath.Join(root, "t.txt"), "t")
		q := newQueue(t, Config{Recycle: removeRecycle, Link: func(_ context.Context, lnk, _ string) error { return os.WriteFile(lnk, nil, 0o644) }})
		noErrors(t, undone(t, q, run(t, q, Spec{Kind: Create, Dest: root, Names: []string{"n.txt"}, Data: []byte("n")})))
		noErrors(t, undone(t, q, run(t, q, Spec{Kind: Link, Dest: root, Sources: []string{filepath.Join(root, "t.txt")}})))
		if got := tree(t, root); !slices.Equal(got, []string{"t.txt=t"}) {
			t.Fatalf("%v", got)
		}
	})
	t.Run("copy", func(t *testing.T) {
		_, src, dst := setup(t)
		q := newQueue(t, Config{Recycle: removeRecycle})
		i := run(t, q, Spec{Kind: Copy, Sources: two(src), Dest: dst})
		// The new folder as a whole, not its contents.
		want := []UndoStep{{Op: UndoRecycle, To: filepath.Join(dst, "dir")}, {Op: UndoRecycle, To: filepath.Join(dst, "f.txt")}}
		if !slices.Equal(unstamped(i.Undo), want) {
			t.Fatalf("undo %+v", i.Undo)
		}
		noErrors(t, undone(t, q, i))
		if got := tree(t, dst); len(got) != 0 {
			t.Fatalf("dst %v", got)
		}
		if got := tree(t, src); !slices.Equal(got, sampleTree) {
			t.Fatalf("src %v", got)
		}
	})
	t.Run("copy merged", func(t *testing.T) {
		_, src, dst := setup(t)
		write(t, filepath.Join(dst, "dir", "a.txt"), "old")
		write(t, filepath.Join(dst, "dir", "x.txt"), "x")
		q := newQueue(t, Config{Recycle: removeRecycle})
		i := run(t, q, Spec{Kind: Copy, Sources: two(src), Dest: dst, Policy: Overwrite})
		noErrors(t, undone(t, q, i))
		// What was there stays; the overwritten file keeps the copy.
		if got := tree(t, dst); !slices.Equal(got, []string{"dir/", "dir/a.txt=a", "dir/x.txt=x"}) {
			t.Fatalf("dst %v", got)
		}
	})
	t.Run("move rename", func(t *testing.T) {
		_, src, dst := setup(t)
		q := newQueue(t, Config{})
		i := run(t, q, Spec{Kind: Move, Sources: two(src), Dest: dst})
		if len(i.Undo) != 2 {
			t.Fatalf("undo %+v", i.Undo)
		}
		noErrors(t, undone(t, q, i))
		if got := tree(t, src); !slices.Equal(got, sampleTree) {
			t.Fatalf("src %v", got)
		}
		if got := tree(t, dst); len(got) != 0 {
			t.Fatalf("dst %v", got)
		}
	})
	t.Run("move merged", func(t *testing.T) {
		_, src, dst := setup(t)
		write(t, filepath.Join(dst, "dir", "x.txt"), "x")
		q := newQueue(t, Config{})
		i := run(t, q, Spec{Kind: Move, Sources: two(src), Dest: dst})
		noErrors(t, i)
		if _, err := os.Stat(filepath.Join(src, "dir")); err == nil {
			t.Fatal("the merged source folder is still there")
		}
		noErrors(t, undone(t, q, i))
		// The source folder comes back, the target keeps what it had.
		if got := tree(t, src); !slices.Equal(got, sampleTree) {
			t.Fatalf("src %v", got)
		}
		if got := tree(t, dst); !slices.Equal(got, []string{"dir/", "dir/x.txt=x"}) {
			t.Fatalf("dst %v", got)
		}
	})
	t.Run("move across volumes", func(t *testing.T) {
		root, src, dst := setup(t)
		q := newQueue(t, Config{Volume: byTop(root)})
		i := run(t, q, Spec{Kind: Move, Sources: two(src), Dest: dst})
		want := []UndoStep{{Op: UndoMove, From: filepath.Join(src, "dir"), To: filepath.Join(dst, "dir")}, {Op: UndoMove, From: filepath.Join(src, "f.txt"), To: filepath.Join(dst, "f.txt")}}
		if !slices.Equal(unstamped(i.Undo), want) {
			t.Fatalf("undo %+v", i.Undo)
		}
		noErrors(t, undone(t, q, i))
		if got := tree(t, src); !slices.Equal(got, sampleTree) {
			t.Fatalf("src %v", got)
		}
		if got := tree(t, dst); len(got) != 0 {
			t.Fatalf("dst %v", got)
		}
	})
	t.Run("move source left", func(t *testing.T) {
		root, src, dst := setup(t)
		fsys := &brokenFS{bad: "b.txt", ops: "remove"}
		q := newQueue(t, Config{FS: fsys, Volume: byTop(root), Recycle: removeRecycle})
		i := run(t, q, Spec{Kind: Move, Sources: two(src), Dest: dst})
		if len(i.Errors) != 1 || !slices.Contains(unstamped(i.Undo), UndoStep{Op: UndoRecycle, To: filepath.Join(dst, "dir", "sub", "b.txt")}) {
			t.Fatalf("errors %v undo %+v", i.Errors, i.Undo)
		}
		// The copy of the file left at the source goes first; then the
		// folder moves back without a conflict.
		noErrors(t, undone(t, q, i))
		if got := tree(t, src); !slices.Equal(got, sampleTree) {
			t.Fatalf("src %v", got)
		}
		if got := tree(t, dst); len(got) != 0 {
			t.Fatalf("dst %v", got)
		}
	})
	t.Run("cancelled", func(t *testing.T) {
		_, src, dst := setup(t)
		q := newQueue(t, Config{Recycle: removeRecycle})
		id := q.Add(Spec{Kind: Copy, Sources: two(src), Dest: dst})
		q.Cancel(id)
		i := wait(t, q, id)
		// Whatever was copied before the cancellation can be taken back.
		if len(i.Undo) > 0 {
			noErrors(t, undone(t, q, i))
		}
		if got := tree(t, dst); len(got) != 0 {
			t.Fatalf("dst %v", got)
		}
	})
	t.Run("recycle", func(t *testing.T) {
		root, src, _ := setup(t)
		bin := filepath.Join(root, "bin")
		os.Mkdir(bin, 0o755)
		q := newQueue(t, Config{Recycle: binRecycle(bin)})
		i := run(t, q, Spec{Kind: Recycle, Sources: two(src)})
		if len(i.Undo) != 2 || i.Undo[0].Op != UndoRestore || i.Undo[0].From != filepath.Join(src, "dir") {
			t.Fatalf("undo %+v", i.Undo)
		}
		if i.Files != 2 || i.FilesDone != 2 {
			t.Fatalf("progress %d/%d", i.FilesDone, i.Files)
		}
		testtemp.RemoveAll(src) // the folder of the entries is gone too
		noErrors(t, undone(t, q, i))
		if got := tree(t, src); !slices.Equal(got, sampleTree) {
			t.Fatalf("src %v", got)
		}
		if got := tree(t, bin); len(got) != 0 {
			t.Fatalf("bin %v", got)
		}
	})
	t.Run("recycle bin emptied", func(t *testing.T) {
		root, src, _ := setup(t)
		bin := filepath.Join(root, "bin")
		os.Mkdir(bin, 0o755)
		q := newQueue(t, Config{Recycle: binRecycle(bin)})
		i := run(t, q, Spec{Kind: Recycle, Sources: two(src)})
		testtemp.Remove(i.Undo[1].To) // f.txt
		u := undone(t, q, i)
		if len(u.Errors) != 1 || !errors.Is(u.Errors[0].Err, errNotInBin) || u.Errors[0].Path != filepath.Join(src, "f.txt") {
			t.Fatalf("errors %+v", u.Errors)
		}
		if got := tree(t, src); !slices.Equal(got, sampleTree[:len(sampleTree)-1]) {
			t.Fatalf("src %v", got)
		}
	})
	t.Run("recycle place taken", func(t *testing.T) {
		root, src, _ := setup(t)
		bin := filepath.Join(root, "bin")
		os.Mkdir(bin, 0o755)
		q := newQueue(t, Config{Recycle: binRecycle(bin)})
		i := run(t, q, Spec{Kind: Recycle, Sources: []string{filepath.Join(src, "f.txt")}})
		write(t, filepath.Join(src, "f.txt"), "new")
		s, _ := UndoSpec(i.Undo)
		s.Policy = Skip
		noErrors(t, run(t, q, s))
		// The new file stays, the old one stays in the recycle bin.
		if got := tree(t, src); !slices.Contains(got, "f.txt=new") {
			t.Fatalf("src %v", got)
		}
		if got := tree(t, bin); len(got) != 2 {
			t.Fatalf("bin %v", got)
		}
	})
	t.Run("deleted for good", func(t *testing.T) {
		_, src, _ := setup(t)
		q := newQueue(t, Config{Recycle: removeRecycle})
		i := run(t, q, Spec{Kind: Recycle, Sources: two(src)})
		if len(i.Undo) != 0 || i.FilesDone != 2 {
			t.Fatalf("undo %+v, %d done", i.Undo, i.FilesDone)
		}
	})
	t.Run("nothing", func(t *testing.T) {
		if _, ok := UndoSpec(nil); ok {
			t.Fatal("an undo without steps")
		}
	})
}

func TestCompactUndo(t *testing.T) {
	p := testtemp.Path
	mv := func(to string) UndoStep { return UndoStep{Op: UndoMove, From: "x", To: p(to)} }
	rec := func(to string) UndoStep { return UndoStep{Op: UndoRecycle, To: p(to)} }
	rm := func(to string) UndoStep { return UndoStep{Op: UndoRmdir, To: p(to)} }
	got := compactUndo([]UndoStep{
		mv(`D:\a`), mv(`D:\a\b`), mv(`D:\a`), // within, again
		rec(`D:\a\c`),            // another kind: stays
		rec(`D:\ab`),             // only a common prefix
		rm(`D:\n`), rm(`D:\n\m`), // folders to remove all stay
	})
	want := []UndoStep{mv(`D:\a`), rec(`D:\a\c`), rec(`D:\ab`), rm(`D:\n`), rm(`D:\n\m`)}
	if !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
	// Renames all stay: a folder and an entry in it.
	want = []UndoStep{{Op: UndoRename, From: p(`D:\b`), To: p(`D:\n`)}, {Op: UndoRename, From: p(`D:\b\c`), To: p(`D:\n\m`)}}
	if got := compactUndo(want); !slices.Equal(got, want) {
		t.Fatalf("renames: %+v", got)
	}
}

func TestBinInfo(t *testing.T) {
	p := testtemp.Path
	if got := binInfo(p(`C:\$Recycle.Bin\S-1\$Rabc.txt`)); got != p(`C:\$Recycle.Bin\S-1\$Iabc.txt`) {
		t.Fatalf("%q", got)
	}
	if got := binInfo(p(`C:\x\abc.txt`)); got != "" {
		t.Fatalf("%q", got)
	}
}

func TestDeepestFirst(t *testing.T) {
	p := testtemp.Path
	got := deepestFirst([]string{p(`C:\a`), p(`C:\a\b\c`), p(`C:\a\b`)})
	if !slices.Equal(got, []string{p(`C:\a\b\c`), p(`C:\a\b`), p(`C:\a`)}) {
		t.Fatalf("%v", got)
	}
}

// unstamped returns steps without their stamps, for comparing paths.
func unstamped(steps []UndoStep) []UndoStep {
	out := slices.Clone(steps)
	for k := range out {
		out[k].Stamp = nil
	}
	return out
}
