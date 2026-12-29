package job

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/testtemp"
)

// wantMoved checks Info.Moved: pairs of from and to, relative to root.
func wantMoved(t *testing.T, root string, i Info, pairs ...string) {
	t.Helper()
	var got []string
	for _, m := range i.Moved {
		for _, p := range []string{m.Src, m.Dst} {
			rel, err := filepath.Rel(root, p)
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, filepath.ToSlash(rel))
		}
	}
	if !slices.Equal(got, pairs) {
		t.Errorf("moved %v, want %v", got, pairs)
	}
}

// TestMovedRename: a rename and its Undo report the folder; a move on the
// volume too, but no files.
func TestMovedRename(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "dir", "f.txt"), "f")
	write(t, filepath.Join(root, "a", "g.txt"), "g")
	os.Mkdir(filepath.Join(root, "b"), 0o755)
	q := newQueue(t, Config{})
	i := run(t, q, Spec{Kind: Rename, Sources: []string{filepath.Join(root, "a", "dir")}, Names: []string{"new"}})
	noErrors(t, i)
	wantMoved(t, root, i, "a/dir", "a/new")
	s, _ := UndoSpec(i.Undo)
	i = run(t, q, s)
	noErrors(t, i)
	wantMoved(t, root, i, "a/new", "a/dir")
	i = run(t, q, Spec{Kind: Move, Sources: []string{filepath.Join(root, "a", "dir"), filepath.Join(root, "a", "g.txt")}, Dest: filepath.Join(root, "b")})
	noErrors(t, i)
	wantMoved(t, root, i, "a/dir", "b/dir")
}

// TestMovedAcrossVolumes: folders copied to another volume are reported
// once their source is gone; one with a file that stayed is not, although
// Undo has a step for it. A copy reports none.
func TestMovedAcrossVolumes(t *testing.T) {
	setup := func(t *testing.T) (string, Spec) {
		root := t.TempDir()
		write(t, filepath.Join(root, "a", "dir", "ok", "1.txt"), "1")
		write(t, filepath.Join(root, "a", "dir", "sub", "bad.txt"), "2")
		os.Mkdir(filepath.Join(root, "b"), 0o755)
		return root, Spec{Kind: Move, Sources: []string{filepath.Join(root, "a", "dir")}, Dest: filepath.Join(root, "b")}
	}
	root, s := setup(t)
	q := newQueue(t, Config{Volume: byTop(root)})
	c := s
	c.Kind = Copy
	i := run(t, q, c)
	noErrors(t, i)
	wantMoved(t, root, i)
	if err := testtemp.RemoveAll(filepath.Join(root, "b", "dir")); err != nil {
		t.Fatal(err)
	}
	i = run(t, q, s)
	noErrors(t, i)
	if len(i.Moved) > 1 { // siblings come as the system lists them, their parent last
		slices.SortFunc(i.Moved[:len(i.Moved)-1], func(a, b Item) int { return strings.Compare(a.Src, b.Src) })
	}
	wantMoved(t, root, i, "a/dir/ok", "b/dir/ok", "a/dir/sub", "b/dir/sub", "a/dir", "b/dir")

	root, s = setup(t)
	fs := &brokenFS{bad: "bad.txt", ops: "copy"}
	q = newQueue(t, Config{FS: fs, Volume: byTop(root)})
	i = run(t, q, s)
	if len(i.Errors) != 1 || len(i.Undo) == 0 || !exists(filepath.Join(root, "a", "dir", "sub")) {
		t.Fatalf("errors %v, undo %v", i.Errors, i.Undo)
	}
	wantMoved(t, root, i, "a/dir/ok", "b/dir/ok")

	// Cancelled at a question, all sources stay but the files moved.
	root, s = setup(t)
	s.AskErrors = true
	q = newQueue(t, Config{FS: &brokenFS{bad: "bad.txt", ops: "copy"}, Volume: byTop(root)})
	id := q.Add(s)
	failure(t, q, id)
	q.Cancel(id)
	i = wait(t, q, id)
	if i.State != Cancelled || !exists(filepath.Join(root, "a", "dir", "ok")) {
		t.Fatalf("state %v", i.State)
	}
	wantMoved(t, root, i)
}

// TestMovedMerged: folders merged into others are reported when they are
// gone, also by the retry that removes them.
func TestMovedMerged(t *testing.T) {
	root, s := mergeSetup(t)
	i := run(t, newQueue(t, Config{}), s)
	noErrors(t, i)
	wantMoved(t, root, i, "a/dir/sub", "b/dir/sub", "a/dir", "b/dir")

	root, s = mergeSetup(t)
	fs := &brokenFS{bad: "sub", ops: "remove"}
	q := newQueue(t, Config{FS: fs})
	i = run(t, q, s)
	if len(i.Errors) != 1 {
		t.Fatalf("errors %v", i.Errors)
	}
	wantMoved(t, root, i)
	i = retried(t, q, fs, i)
	noErrors(t, i)
	wantMoved(t, root, i, "a/dir/sub", "b/dir/sub")
}

// TestMovedConflict: a file skipped in a merge keeps its folder where it is.
func TestMovedConflict(t *testing.T) {
	root, s := mergeSetup(t)
	write(t, filepath.Join(root, "b", "dir", "f.txt"), "old")
	s.Policy = Skip
	i := run(t, newQueue(t, Config{}), s)
	noErrors(t, i)
	wantMoved(t, root, i, "a/dir/sub", "b/dir/sub")
}

// TestMovedLink: a link to a folder counts as one, on the volume and
// across.
func TestMovedLink(t *testing.T) {
	for _, across := range []bool{false, true} {
		root := t.TempDir()
		for _, n := range []string{"a", "b", "target"} {
			os.Mkdir(filepath.Join(root, n), 0o755)
		}
		if err := os.Symlink(filepath.Join(root, "target"), filepath.Join(root, "a", "link")); err != nil {
			t.Skip(err)
		}
		cfg := Config{}
		if across {
			cfg.Volume = byTop(root)
		}
		i := run(t, newQueue(t, cfg), Spec{Kind: Move, Sources: []string{filepath.Join(root, "a", "link")}, Dest: filepath.Join(root, "b")})
		noErrors(t, i)
		wantMoved(t, root, i, "a/link", "b/link")
	}
}
