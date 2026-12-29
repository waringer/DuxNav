package job

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// binSetup recycles the paths of sample(src) named by names into a fake
// recycle bin and returns the items to restore them ($R → original).
func binSetup(t *testing.T, names ...string) (src, bin string, items []Item) {
	t.Helper()
	root := t.TempDir()
	src, bin = filepath.Join(root, "a"), filepath.Join(root, "bin")
	sample(t, src)
	os.Mkdir(bin, 0o755)
	var paths []string
	for _, n := range names {
		paths = append(paths, filepath.Join(src, n))
	}
	i := run(t, newQueue(t, Config{Recycle: binRecycle(bin)}), Spec{Kind: Recycle, Sources: paths})
	noErrors(t, i)
	for _, u := range i.Undo {
		items = append(items, Item{Src: u.To, Dst: u.From})
	}
	return src, bin, items
}

func TestRestore(t *testing.T) {
	t.Run("restore and undo", func(t *testing.T) {
		src, bin, items := binSetup(t, "dir", "f.txt")
		testtemp.RemoveAll(src) // the original folder is gone too: made again
		s := RestoreSpec(items)
		if s.Kind != Restore || !slices.Equal(s.Sources, []string{filepath.Join(src, "dir"), filepath.Join(src, "f.txt")}) || s.Dest != src {
			t.Fatalf("spec %+v", s)
		}
		i := run(t, newQueue(t, Config{}), s)
		noErrors(t, i)
		if got := tree(t, src); !slices.Equal(got, sampleTree) {
			t.Fatalf("src %v", got)
		}
		if got := tree(t, bin); len(got) != 0 {
			t.Fatalf("bin %v", got)
		}
		want := []UndoStep{{Op: UndoRecycle, To: filepath.Join(src, "dir")}, {Op: UndoRecycle, To: filepath.Join(src, "f.txt")}}
		if !slices.Equal(unstamped(i.Undo), want) {
			t.Fatalf("undo %+v", i.Undo)
		}
		// Taken back, both are in the recycle bin again, with records.
		noErrors(t, undone(t, newQueue(t, Config{Recycle: binRecycle(bin)}), i))
		if got := tree(t, src); len(got) != 0 {
			t.Fatalf("src after undo %v", got)
		}
		if got := tree(t, bin); !slices.Contains(got, "$R000002.txt=f") || !slices.Contains(got, "$R000001/sub/b.txt=b") {
			t.Fatalf("bin after undo %v", got)
		}
	})
	t.Run("not in the bin", func(t *testing.T) {
		src, _, items := binSetup(t, "f.txt")
		testtemp.Remove(items[0].Src)
		i := run(t, newQueue(t, Config{}), RestoreSpec(items))
		if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, errNotInBin) || i.Errors[0].Path != filepath.Join(src, "f.txt") {
			t.Fatalf("errors %+v", i.Errors)
		}
	})
	t.Run("merged folder", func(t *testing.T) {
		src, bin, items := binSetup(t, "dir")
		write(t, filepath.Join(src, "dir", "other.txt"), "o")
		i := run(t, newQueue(t, Config{}), RestoreSpec(items))
		noErrors(t, i)
		if got := tree(t, bin); len(got) != 0 {
			t.Fatalf("bin %v", got)
		}
		// Taking back recycles what came back, not the folder that was there.
		for _, u := range i.Undo {
			if u.Op != UndoRecycle || filepath.Dir(u.To) != filepath.Join(src, "dir") {
				t.Fatalf("undo %+v", i.Undo)
			}
		}
		if slices.ContainsFunc(i.Undo, func(u UndoStep) bool { return filepath.Base(u.To) == "other.txt" }) || len(i.Undo) != 3 {
			t.Fatalf("undo %+v", i.Undo)
		}
	})
	t.Run("retry", func(t *testing.T) {
		src, bin, items := binSetup(t, "dir")
		testtemp.RemoveAll(src)
		write(t, src, "in the way") // the original folder cannot be made
		q := newQueue(t, Config{})
		i := run(t, q, RestoreSpec(items))
		if len(i.Errors) != 1 || i.Errors[0].Redo == nil {
			t.Fatalf("errors %+v", i.Errors)
		}
		testtemp.Remove(src)
		id, ok := q.RetryFailed(i.ID)
		if !ok {
			t.Fatal("not repeated")
		}
		r := wait(t, q, id)
		noErrors(t, r)
		if r.RetryOf != i.ID || !r.RetryAll {
			t.Fatalf("retry of %d, all %v", r.RetryOf, r.RetryAll)
		}
		if r.Spec.Kind != Restore || !slices.Equal(r.Spec.Sources, []string{filepath.Join(src, "dir")}) {
			t.Fatalf("spec %+v", r.Spec)
		}
		if got := tree(t, bin); len(got) != 0 {
			t.Fatalf("bin %v", got)
		}
	})
}

// With Keep both the entry restored under a new name takes the rights of
// its folder and its record goes, both for Restore and for an Undo.
func TestRestoreKeepBoth(t *testing.T) {
	for _, kind := range []Kind{Restore, Undo} {
		src, bin, items := binSetup(t, "f.txt")
		write(t, filepath.Join(src, "f.txt"), "new")
		s := RestoreSpec(items)
		if kind == Undo {
			s, _ = UndoSpec([]UndoStep{{Op: UndoRestore, From: items[0].Dst, To: items[0].Src}})
		}
		s.Policy = KeepBoth
		got := make(chan string, 4)
		noErrors(t, run(t, newQueue(t, Config{FS: aclFS{local.FS{}, got}}), s))
		kept := filepath.Join(src, "f (2).txt")
		select {
		case g := <-got:
			if g != kept {
				t.Errorf("%v: InheritACL(%s), want %s", kind, g, kept)
			}
		default:
			t.Errorf("%v: no rights taken", kind)
		}
		if b := tree(t, bin); len(b) != 0 {
			t.Errorf("%v: bin %v", kind, b)
		}
		if a := tree(t, src); !slices.Contains(a, "f.txt=new") || !slices.Contains(a, "f (2).txt=f") {
			t.Errorf("%v: src %v", kind, a)
		}
	}
}
