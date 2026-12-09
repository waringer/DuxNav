package job

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
)

// nestedSpec is a bulk rename in a tree written to dir: a folder before the
// entries in it, a subfolder, a ring in the depth and a folder that keeps
// its name.
func nestedSpec(t *testing.T, dir string) Spec {
	t.Helper()
	for _, n := range []string{"sub/a", "sub/b", "sub/in/c", "keep/d", "e"} {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, p, n)
	}
	s := Spec{Kind: BulkRename, Dest: dir}
	for _, r := range [][2]string{
		{"sub", "dir"}, {"sub/a", "b"}, {"sub/b", "a"}, {"sub/in/c", "z"},
		{"sub/in", "out"}, {"keep/d", "y"}, {"e", "x"},
	} {
		s.Sources = append(s.Sources, filepath.Join(dir, filepath.FromSlash(r[0])))
		s.Names = append(s.Names, r[1])
	}
	return s
}

var nestedBefore = []string{"e=e", "keep/", "keep/d=keep/d", "sub/", "sub/a=sub/a", "sub/b=sub/b", "sub/in/", "sub/in/c=sub/in/c"}

// A folder and entries in it: all get their names; results and undo steps
// give the final places in the order of the sources, and the undo restores
// everything (and can be taken back itself).
func TestBulkRenameNested(t *testing.T) {
	dir := t.TempDir()
	q := newQueue(t, Config{FS: &bulkFS{}})
	spec := nestedSpec(t, dir)
	i := run(t, q, spec)
	noErrors(t, i)
	after := []string{"dir/", "dir/a=sub/b", "dir/b=sub/a", "dir/out/", "dir/out/z=sub/in/c", "keep/", "keep/y=keep/d", "x=e"}
	if got := tree(t, dir); !slices.Equal(got, after) {
		t.Fatalf("tree %v, want %v", got, after)
	}
	var want []string
	for _, n := range []string{"dir", "dir/b", "dir/a", "dir/out/z", "dir/out", "keep/y", "x"} {
		want = append(want, filepath.Join(dir, filepath.FromSlash(n)))
	}
	if !slices.Equal(i.Results, want) {
		t.Errorf("results %v, want %v", i.Results, want)
	}
	if len(i.Undo) != len(want) {
		t.Fatalf("undo %v", i.Undo)
	}
	for k, u := range i.Undo {
		if u.Op != UndoRename || u.From != spec.Sources[k] || u.To != want[k] {
			t.Errorf("undo %d: %+v, want %s → %s", k, u, spec.Sources[k], want[k])
		}
	}
	for _, d := range []string{"sub", "dir", "dir/out", "keep"} {
		if p := filepath.Join(dir, filepath.FromSlash(d)); !slices.Contains(i.Touched, p) {
			t.Errorf("%s not touched: %v", d, i.Touched)
		}
	}

	s, _ := UndoSpec(i.Undo)
	u := run(t, q, s)
	noErrors(t, u)
	if got := tree(t, dir); !slices.Equal(got, nestedBefore) {
		t.Fatalf("after undo %v, want %v", got, nestedBefore)
	}
	s, _ = UndoSpec(u.Undo)
	noErrors(t, run(t, q, s))
	if got := tree(t, dir); !slices.Equal(got, after) {
		t.Fatalf("undo taken back %v, want %v", got, after)
	}
}

// An error in the last level, and a cancel there, roll back the levels
// before it too.
func TestBulkRenameNestedRollback(t *testing.T) {
	dir := t.TempDir()
	fsys := &bulkFS{fail: func(from, to string) error {
		if from == "e" { // the last one
			return os.ErrPermission
		}
		return nil
	}}
	q := newQueue(t, Config{FS: fsys})
	i := run(t, q, nestedSpec(t, dir))
	if got := tree(t, dir); !slices.Equal(got, nestedBefore) {
		t.Fatalf("tree %v, want %v", got, nestedBefore)
	}
	if !errors.Is(i.Errors[0].Err, os.ErrPermission) || !hasErr(i, ErrRolledBack) || len(i.Undo) != 0 {
		t.Errorf("errors %v, undo %v", i.Errors, i.Undo)
	}

	// Two renames in the last level, 6 with the temporary name below it.
	for _, after := range []int{7, 8} {
		dir := t.TempDir()
		fsys := &bulkFS{}
		q := newQueue(t, Config{FS: fsys})
		var id int
		var once sync.Once
		ready := make(chan struct{})
		fsys.hook = func(n int) {
			if n == after {
				once.Do(func() { <-ready; q.Cancel(id) })
			}
		}
		id = q.Add(nestedSpec(t, dir))
		close(ready)
		i := wait(t, q, id)
		if got := tree(t, dir); !slices.Equal(got, nestedBefore) {
			t.Fatalf("cancel after %d: tree %v, want %v", after, got, nestedBefore)
		}
		if i.State != Cancelled || len(i.Undo) != 0 || len(i.Errors) != 0 {
			t.Errorf("cancel after %d: state %v, undo %v, errors %v", after, i.State, i.Undo, i.Errors)
		}
	}
}
