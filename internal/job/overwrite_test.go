package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// lossyFS copies like CopyFileEx does when the copy fails: the target is
// written in part, then removed, so that nothing partial remains (the
// vfs.Writer contract). With block the copy waits for cancellation.
type lossyFS struct {
	local.FS
	block   bool
	started chan struct{}
	only    string // fail only sources of this name; "" all
	noLink  bool   // HardLink fails
}

func (f *lossyFS) CopyFile(ctx context.Context, src, dst string, overwrite bool, progress func(done, total int64)) error {
	if f.only != "" && filepath.Base(src) != f.only {
		return f.FS.CopyFile(ctx, src, dst, overwrite, progress)
	}
	if _, err := os.Stat(dst); err == nil && !overwrite {
		return os.ErrExist
	}
	os.WriteFile(dst, []byte("part"), 0o644)
	err := errors.New("disk on fire")
	if f.block {
		close(f.started)
		<-ctx.Done()
		err = ctx.Err()
	}
	testtemp.Remove(dst)
	return err
}

func (f *lossyFS) HardLink(src, dst string) error {
	if f.noLink {
		return errors.New("no links here")
	}
	return f.FS.HardLink(src, dst)
}

// noReplaceFS cannot replace files.
type noReplaceFS struct{ local.FS }

func (noReplaceFS) RenameReplace(string, string) error { return errors.New("replace failed") }

// leftovers lists the temp files of replacing in dir.
func leftovers(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	for _, p := range tree(t, dir) {
		if strings.Contains(p, ".~duxnav") {
			out = append(out, p)
		}
	}
	return out
}

func wantTree(t *testing.T, dir string, want ...string) {
	t.Helper()
	if got := tree(t, dir); !slices.Equal(got, want) {
		t.Fatalf("%s: %v, want %v", dir, got, want)
	}
}

// TestOverwriteKeepsTarget: replacing a file goes through a temp file, so
// that a copy that fails or is cancelled leaves the old target as it was
// and no temp file behind.
func TestOverwriteKeepsTarget(t *testing.T) {
	setup := func(t *testing.T) (src, dest string) {
		root := t.TempDir()
		src, dest = filepath.Join(root, "a", "x.txt"), filepath.Join(root, "b")
		write(t, src, "new")
		write(t, filepath.Join(dest, "x.txt"), "old")
		return src, dest
	}
	t.Run("error", func(t *testing.T) {
		src, dest := setup(t)
		q := newQueue(t, Config{FS: &lossyFS{}})
		i := run(t, q, Spec{Kind: Copy, Sources: []string{src}, Dest: dest, Policy: Overwrite})
		if len(i.Errors) != 1 {
			t.Fatalf("errors %v", i.Errors)
		}
		wantTree(t, dest, "x.txt=old")
	})
	t.Run("cancel", func(t *testing.T) {
		src, dest := setup(t)
		fsys := &lossyFS{block: true, started: make(chan struct{})}
		q := newQueue(t, Config{FS: fsys})
		id := q.Add(Spec{Kind: Copy, Sources: []string{src}, Dest: dest, Policy: Overwrite})
		select {
		case <-fsys.started:
		case <-time.After(5 * time.Second):
			t.Fatal("copy did not start")
		}
		q.Cancel(id)
		wait(t, q, id)
		wantTree(t, dest, "x.txt=old")
	})
	t.Run("replace fails", func(t *testing.T) {
		src, dest := setup(t)
		q := newQueue(t, Config{FS: noReplaceFS{}})
		i := run(t, q, Spec{Kind: Copy, Sources: []string{src}, Dest: dest, Policy: Overwrite})
		if len(i.Errors) != 1 || !strings.Contains(i.Errors[0].Err.Error(), "replace failed") {
			t.Fatalf("errors %v", i.Errors)
		}
		wantTree(t, dest, "x.txt=old")
	})
	t.Run("done", func(t *testing.T) {
		src, dest := setup(t)
		q := newQueue(t, Config{})
		i := run(t, q, Spec{Kind: Copy, Sources: []string{src}, Dest: dest, Policy: Overwrite})
		noErrors(t, i)
		wantTree(t, dest, "x.txt=new")
		if len(i.Undo) != 0 { // a replaced file cannot be undone
			t.Fatalf("undo %+v", i.Undo)
		}
	})
}

// TestOverwriteSameFile: a target that is another name of the source (a
// hard link here; a junction, subst drive or share alike) is not replaced
// by a copy: the job reports it and both names stay. A move between
// volumes copies, so it is refused alike; on one volume Windows renames
// the name onto the other (no copy, nothing lost).
func TestOverwriteSameFile(t *testing.T) {
	for _, c := range []struct {
		name   string
		kind   Kind
		cross  bool
		errors int
		want   []string
	}{
		{"copy", Copy, false, 1, []string{"a/", "a/x.txt=data", "b/", "b/x.txt=data"}},
		{"move between volumes", Move, true, 1, []string{"a/", "a/x.txt=data", "b/", "b/x.txt=data"}},
		{"move on one volume", Move, false, 0, []string{"a/", "b/", "b/x.txt=data"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.kind == Move && !c.cross && runtime.GOOS != "windows" {
				t.Skip("open for Linux: rename(2) does nothing for two names of one file, the source stays")
			}
			root := t.TempDir()
			src, dest := filepath.Join(root, "a", "x.txt"), filepath.Join(root, "b")
			linked(t, src, "data", filepath.Join(dest, "x.txt"))
			cfg := Config{}
			if c.cross {
				cfg.Volume = byTop(root)
			}
			q := newQueue(t, cfg)
			i := run(t, q, Spec{Kind: c.kind, Sources: []string{src}, Dest: dest, Policy: Overwrite})
			if len(i.Errors) != c.errors || c.errors > 0 && !errors.Is(i.Errors[0].Err, errSameFile) {
				t.Fatalf("errors %v", i.Errors)
			}
			wantTree(t, root, c.want...)
		})
	}
}

// TestOverwriteHardLinks: with KeepHardLinks, replaced names become links
// to the copy without temp files; if linking and copying a name fail, its
// old target stays (no removal before linking).
func TestOverwriteHardLinks(t *testing.T) {
	setup := func(t *testing.T) (src, dest string) {
		root := t.TempDir()
		src, dest = filepath.Join(root, "a"), filepath.Join(root, "b")
		linked(t, filepath.Join(src, "x.txt"), "new", filepath.Join(src, "y.txt"))
		write(t, filepath.Join(dest, "a", "x.txt"), "old")
		write(t, filepath.Join(dest, "a", "y.txt"), "old")
		return src, dest
	}
	t.Run("linked", func(t *testing.T) {
		src, dest := setup(t)
		q := newQueue(t, Config{})
		noErrors(t, run(t, q, Spec{Kind: Copy, Sources: []string{src}, Dest: dest, Policy: Overwrite, KeepHardLinks: true}))
		wantTree(t, dest, "a/", "a/x.txt=new", "a/y.txt=new")
		sameFile(t, 2, filepath.Join(dest, "a", "x.txt"), filepath.Join(dest, "a", "y.txt"))
	})
	t.Run("link and copy fail", func(t *testing.T) {
		src, dest := setup(t)
		// One worker: x.txt is copied first, y.txt then takes the way of a link.
		q := newQueue(t, Config{FS: &lossyFS{only: "y.txt", noLink: true}, Slots: func(platform.VolumeKind) int { return 1 }})
		i := run(t, q, Spec{Kind: Copy, Sources: []string{src}, Dest: dest, Policy: Overwrite, KeepHardLinks: true})
		if len(i.Errors) != 1 {
			t.Fatalf("errors %v", i.Errors)
		}
		wantTree(t, dest, "a/", "a/x.txt=new", "a/y.txt=old")
		if l := leftovers(t, dest); len(l) > 0 {
			t.Fatalf("left %v", l)
		}
	})
}
