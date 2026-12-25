package job

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// linked writes path with data and gives it the further names names.
func linked(t *testing.T, path, data string, names ...string) {
	t.Helper()
	write(t, path, data)
	for _, n := range names {
		os.MkdirAll(filepath.Dir(n), 0o755)
		if err := os.Link(path, n); err != nil {
			t.Skipf("hard links not supported here: %v", err)
		}
	}
}

// fileID returns the identity and number of names of path.
func fileID(t *testing.T, path string) (platform.FileIdentity, uint32) {
	t.Helper()
	id, n, err := platform.FileID(path)
	if err != nil {
		t.Fatal(err)
	}
	return id, n
}

// sameFile fails unless all paths are names of one file with want names.
func sameFile(t *testing.T, want uint32, paths ...string) {
	t.Helper()
	id, _ := fileID(t, paths[0])
	for _, p := range paths {
		if got, n := fileID(t, p); got != id || n != want {
			t.Fatalf("%s: %v with %d names, want %v with %d", p, got, n, id, want)
		}
	}
}

// TestKeepHardLinks: with Spec.KeepHardLinks the names of a file copied
// by the job are hard links in the target, even with many names and
// parallel workers; a name outside stays out. Without it, each name is a
// copy of its own.
func TestKeepHardLinks(t *testing.T) {
	for _, keep := range []bool{true, false} {
		t.Run(fmt.Sprint(keep), func(t *testing.T) {
			root := t.TempDir()
			src, dst := filepath.Join(root, "a", "dir"), filepath.Join(root, "b")
			var more []string
			for i := range 8 {
				more = append(more, filepath.Join(src, "m", fmt.Sprintf("n%d.txt", i)))
			}
			linked(t, filepath.Join(src, "a.txt"), "a", append(more, filepath.Join(src, "sub", "b.txt"))...)
			linked(t, filepath.Join(root, "o.txt"), "c", filepath.Join(src, "c.txt"))
			os.Mkdir(dst, 0o755)
			q := newQueue(t, Config{})
			noErrors(t, run(t, q, Spec{Kind: Copy, Sources: []string{src}, Dest: dst, KeepHardLinks: keep}))
			d := filepath.Join(dst, "dir")
			names := []string{filepath.Join(d, "a.txt"), filepath.Join(d, "sub", "b.txt")}
			for i := range 8 {
				names = append(names, filepath.Join(d, "m", fmt.Sprintf("n%d.txt", i)))
			}
			for _, p := range names {
				if b, err := os.ReadFile(p); err != nil || string(b) != "a" {
					t.Fatalf("%s: %q %v", p, b, err)
				}
			}
			if keep {
				sameFile(t, uint32(len(names)), names...)
			} else {
				for _, p := range names {
					sameFile(t, 1, p)
				}
			}
			sameFile(t, 1, filepath.Join(d, "c.txt"))
			sameFile(t, 2, filepath.Join(root, "o.txt"), filepath.Join(src, "c.txt"))
		})
	}
}

// keepFailFS fails HardLink, and CopyFile while failCopy is set.
type keepFailFS struct {
	local.FS
	noLinks  bool
	failCopy *atomic.Bool
}

func (f keepFailFS) HardLink(src, dst string) error {
	if f.noLinks {
		return errors.New("no hard links here")
	}
	return f.FS.HardLink(src, dst)
}

func (f keepFailFS) CopyFile(ctx context.Context, src, dst string, overwrite bool, progress func(done, total int64)) error {
	if f.failCopy != nil && f.failCopy.Load() {
		return errors.New("failed")
	}
	return f.FS.CopyFile(ctx, src, dst, overwrite, progress)
}

// TestKeepHardLinksFallback: a target without hard links gets copies,
// without errors; so does a further name whose first was skipped.
func TestKeepHardLinksFallback(t *testing.T) {
	setup := func(t *testing.T) (root, a, b, dst string) {
		root = t.TempDir()
		a, b, dst = filepath.Join(root, "a", "a.txt"), filepath.Join(root, "a", "b.txt"), filepath.Join(root, "b")
		linked(t, a, "a", b)
		os.Mkdir(dst, 0o755)
		return
	}
	t.Run("no links", func(t *testing.T) {
		_, a, b, dst := setup(t)
		q := newQueue(t, Config{FS: keepFailFS{noLinks: true}})
		noErrors(t, run(t, q, Spec{Kind: Copy, Sources: []string{a, b}, Dest: dst, KeepHardLinks: true}))
		if got := tree(t, dst); !slices.Equal(got, []string{"a.txt=a", "b.txt=a"}) {
			t.Fatalf("target %v", got)
		}
		sameFile(t, 1, filepath.Join(dst, "a.txt"))
		sameFile(t, 1, filepath.Join(dst, "b.txt"))
	})
	t.Run("first skipped", func(t *testing.T) {
		_, a, b, dst := setup(t)
		write(t, filepath.Join(dst, "a.txt"), "old")
		q := newQueue(t, Config{})
		noErrors(t, run(t, q, Spec{Kind: Copy, Sources: []string{a, b}, Dest: dst, Policy: Skip, KeepHardLinks: true}))
		if got := tree(t, dst); !slices.Equal(got, []string{"a.txt=old", "b.txt=a"}) {
			t.Fatalf("target %v", got)
		}
		sameFile(t, 1, filepath.Join(dst, "b.txt"))
	})
	t.Run("overwrite", func(t *testing.T) {
		_, a, b, dst := setup(t)
		write(t, filepath.Join(dst, "b.txt"), "old")
		q := newQueue(t, Config{Slots: func(platform.VolumeKind) int { return 1 }})
		noErrors(t, run(t, q, Spec{Kind: Copy, Sources: []string{a, b}, Dest: dst, Policy: Overwrite, KeepHardLinks: true}))
		sameFile(t, 2, filepath.Join(dst, "a.txt"), filepath.Join(dst, "b.txt"))
	})
	t.Run("network source", func(t *testing.T) {
		_, a, b, dst := setup(t)
		net := func(string) (platform.Volume, error) {
			return platform.Volume{ID: "n", Kind: platform.VolumeNetwork}, nil
		}
		q := newQueue(t, Config{Volume: net})
		noErrors(t, run(t, q, Spec{Kind: Copy, Sources: []string{a, b}, Dest: dst, KeepHardLinks: true}))
		sameFile(t, 1, filepath.Join(dst, "a.txt"))
		sameFile(t, 1, filepath.Join(dst, "b.txt"))
	})
}

// TestKeepHardLinksUndoRetry: Undo takes back every name made; "Retry
// failed" keeps KeepHardLinks.
func TestKeepHardLinksUndoRetry(t *testing.T) {
	root := t.TempDir()
	a, b, dst, bin := filepath.Join(root, "a", "a.txt"), filepath.Join(root, "a", "b.txt"), filepath.Join(root, "b"), filepath.Join(root, "bin")
	linked(t, a, "a", b)
	os.Mkdir(dst, 0o755)
	os.Mkdir(bin, 0o755)
	fail := new(atomic.Bool)
	fail.Store(true)
	q := newQueue(t, Config{FS: keepFailFS{failCopy: fail}, Recycle: binRecycle(bin)})
	i := run(t, q, Spec{Kind: Copy, Sources: []string{a, b}, Dest: dst, KeepHardLinks: true})
	if len(i.Errors) != 2 {
		t.Fatalf("errors %v", i.Errors)
	}
	fail.Store(false)
	id, ok := q.RetryFailed(i.ID)
	if !ok {
		t.Fatal("not repeated")
	}
	r := wait(t, q, id)
	noErrors(t, r)
	if !r.Spec.KeepHardLinks {
		t.Fatal("retry without KeepHardLinks")
	}
	sameFile(t, 2, filepath.Join(dst, "a.txt"), filepath.Join(dst, "b.txt"))
	noErrors(t, undone(t, q, r))
	if got := tree(t, dst); len(got) != 0 {
		t.Fatalf("target after undo %v", got)
	}
	sameFile(t, 2, a, b)
}

// TestKeepHardLinksMove: a move to another volume keeps the hard links too,
// also of the last name, whose file has no other name left by then. With one
// slot the source of a name is gone before the job looks at the next.
func TestKeepHardLinksMove(t *testing.T) {
	for _, n := range []int{2, 3} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			root := t.TempDir()
			dst := filepath.Join(root, "b")
			var srcs, dsts []string
			for i := range n {
				name := fmt.Sprintf("n%d.txt", i)
				srcs = append(srcs, filepath.Join(root, "a", name))
				dsts = append(dsts, filepath.Join(dst, name))
			}
			linked(t, srcs[0], "a", srcs[1:]...)
			os.Mkdir(dst, 0o755)
			q := newQueue(t, Config{Volume: byTop(root), Slots: oneSlot})
			noErrors(t, run(t, q, Spec{Kind: Move, Sources: srcs, Dest: dst, KeepHardLinks: true}))
			sameFile(t, uint32(n), dsts...)
			if got := tree(t, filepath.Join(root, "a")); len(got) != 0 {
				t.Fatalf("sources left: %v", got)
			}
		})
	}
}

// editFS changes the file next once the source first was removed, or, with
// linked, once next was linked in the target.
type editFS struct {
	local.FS
	t           *testing.T
	first, next string
	linked      bool
}

func (f editFS) edit() {
	if err := os.WriteFile(f.next, []byte("edited"), 0o644); err != nil {
		f.t.Error(err)
	}
}

func (f editFS) Remove(path string) error {
	err := f.FS.Remove(path)
	if err == nil && path == f.first && !f.linked {
		f.edit()
	}
	return err
}

func (f editFS) HardLink(src, dst string) error {
	err := f.FS.HardLink(src, dst)
	if err == nil && f.linked {
		f.edit()
	}
	return err
}

// TestKeepHardLinksMoveEdited: a file changed after its first name was moved
// is not lost with a further name: that is copied anew or, changed only
// after it was linked, its source stays.
func TestKeepHardLinksMoveEdited(t *testing.T) {
	for _, after := range []bool{false, true} {
		t.Run(fmt.Sprintf("linked %v", after), func(t *testing.T) {
			root := t.TempDir()
			a, b, dst := filepath.Join(root, "a", "a.txt"), filepath.Join(root, "a", "b.txt"), filepath.Join(root, "b")
			linked(t, a, "a", b)
			os.Mkdir(dst, 0o755)
			q := newQueue(t, Config{FS: editFS{t: t, first: a, next: b, linked: after}, Volume: byTop(root), Slots: oneSlot})
			i := run(t, q, Spec{Kind: Move, Sources: []string{a, b}, Dest: dst, KeepHardLinks: true})
			if !after {
				noErrors(t, i)
				if got := tree(t, dst); !slices.Equal(got, []string{"a.txt=a", "b.txt=edited"}) {
					t.Fatalf("target %v", got)
				}
				return
			}
			if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, errSourceChanged) {
				t.Fatalf("errors %v", i.Errors)
			}
			if data, _ := os.ReadFile(b); string(data) != "edited" {
				t.Fatalf("source %q", data)
			}
		})
	}
}

// TestKeepHardLinksReusedID: a file with one name that has the number of a
// file whose names were all seen is another one.
func TestKeepHardLinksReusedID(t *testing.T) {
	root := t.TempDir()
	a, b, c, dst := filepath.Join(root, "a", "a.txt"), filepath.Join(root, "a", "b.txt"), filepath.Join(root, "a", "c.txt"), filepath.Join(root, "b")
	linked(t, a, "a", b)
	write(t, c, "c")
	os.Mkdir(dst, 0o755)
	id := func(p string) (platform.FileIdentity, uint32, error) {
		if p == c {
			id, _, err := platform.FileID(a)
			return id, 1, err
		}
		return platform.FileID(p)
	}
	q := newQueue(t, Config{FileID: id, Slots: oneSlot})
	noErrors(t, run(t, q, Spec{Kind: Copy, Sources: []string{a, b, c}, Dest: dst, KeepHardLinks: true}))
	if got := tree(t, dst); !slices.Equal(got, []string{"a.txt=a", "b.txt=a", "c.txt=c"}) {
		t.Fatalf("target %v", got)
	}
}
