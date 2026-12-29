package job

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// symlink creates link to target, which may be relative.
func symlink(t *testing.T, target, link string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(link), 0o755)
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symbolic links not supported here: %v", err)
	}
}

var errNoID = errors.New("no file IDs here")

func noStamp(string) (platform.FileStamp, error) { return platform.FileStamp{}, errNoID }

// overwriteKinds are the ways of a job to replace a target.
var overwriteKinds = []struct {
	name  string
	kind  Kind
	cross bool
}{
	{"copy", Copy, false},
	{"move", Move, false},
	{"move between volumes", Move, true},
}

// refused runs each way of replacing dst with src and wants errSameFile
// and nothing changed.
func refused(t *testing.T, root, src, dst string, cfg Config) {
	t.Helper()
	check := func(what string) {
		if b, err := os.ReadFile(dst); err != nil || string(b) != "data" {
			t.Errorf("%s: target reads %q, %v", what, b, err)
		}
		if _, err := os.Readlink(src); err != nil {
			t.Errorf("%s: source: %v", what, err)
		}
	}
	for _, c := range overwriteKinds {
		cfg := cfg
		if c.cross {
			cfg.Volume = byTop(root)
		}
		i := run(t, newQueue(t, cfg), Spec{Kind: c.kind, Sources: []string{src}, Dest: filepath.Dir(dst), Policy: Overwrite})
		if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, errSameFile) {
			t.Errorf("%s: errors %v", c.name, i.Errors)
		}
		check(c.name)
		if l := leftovers(t, filepath.Dir(dst)); len(l) > 0 {
			t.Errorf("%s: left %v", c.name, l)
		}
	}
}

// TestOverwriteLinkTarget: a link never replaces the file it leads to,
// which would leave a link to itself instead of the file: directly, by a
// relative target, through further links, and where only the paths can be
// compared.
func TestOverwriteLinkTarget(t *testing.T) {
	setup := func(t *testing.T) (root, src, dst string) {
		root = t.TempDir()
		src, dst = filepath.Join(root, "a", "x.txt"), filepath.Join(root, "b", "x.txt")
		write(t, dst, "data")
		return root, src, dst
	}
	t.Run("absolute", func(t *testing.T) {
		root, src, dst := setup(t)
		symlink(t, dst, src)
		refused(t, root, src, dst, Config{})
	})
	t.Run("relative", func(t *testing.T) {
		root, src, dst := setup(t)
		symlink(t, filepath.Join("..", "b", "x.txt"), src)
		refused(t, root, src, dst, Config{})
	})
	t.Run("chain", func(t *testing.T) {
		root, src, dst := setup(t)
		mid := filepath.Join(root, "c", "mid")
		symlink(t, dst, mid)
		symlink(t, mid, src)
		refused(t, root, src, dst, Config{})
	})
	t.Run("link on the way", func(t *testing.T) { // dst is a link itself, src leads to it
		root, src, dst := setup(t)
		file := filepath.Join(root, "c", "file")
		write(t, file, "data")
		testtemp.Remove(dst)
		symlink(t, file, dst)
		symlink(t, filepath.Join("..", "b", "x.txt"), src)
		refused(t, root, src, dst, Config{})
	})
	t.Run("no file IDs", func(t *testing.T) {
		root, src, dst := setup(t)
		symlink(t, dst, src)
		for _, id := range []func(string) (platform.FileIdentity, uint32, error){
			func(string) (platform.FileIdentity, uint32, error) { return platform.FileIdentity{}, 0, errNoID },
			func(string) (platform.FileIdentity, uint32, error) { return platform.FileIdentity{Dev: 1}, 1, nil },
		} {
			refused(t, root, src, dst, Config{FileID: id})
		}
	})
}

// TestOverwriteLinkByLink: of two links to one file the one may replace
// the other, also where only the paths can be compared; a link may be kept
// next to its target.
func TestOverwriteLinkByLink(t *testing.T) {
	for _, ids := range []bool{true, false} {
		for _, c := range overwriteKinds {
			root := t.TempDir()
			file := filepath.Join(root, "c", "file")
			write(t, file, "data")
			src, dst := filepath.Join(root, "a", "l"), filepath.Join(root, "b", "l")
			symlink(t, file, src)
			symlink(t, filepath.Join("..", "c", "file"), dst)
			cfg := Config{}
			if c.cross {
				cfg.Volume = byTop(root)
			}
			if !ids {
				cfg.FileID = func(string) (platform.FileIdentity, uint32, error) { return platform.FileIdentity{}, 0, errNoID }
			}
			noErrors(t, run(t, newQueue(t, cfg), Spec{Kind: c.kind, Sources: []string{src}, Dest: filepath.Dir(dst), Policy: Overwrite}))
			if got, err := os.Readlink(dst); err != nil || !samePath(got, file) {
				t.Errorf("%s: link to %q, %v, want %q", c.name, got, err, file)
			}
		}
	}
	root := t.TempDir()
	src, dst := filepath.Join(root, "a", "x.txt"), filepath.Join(root, "b", "x.txt")
	write(t, dst, "data")
	symlink(t, dst, src)
	noErrors(t, run(t, newQueue(t, Config{}), Spec{Kind: Copy, Sources: []string{src}, Dest: filepath.Dir(dst), Policy: KeepBoth}))
	if b, _ := os.ReadFile(filepath.Join(root, "b", "x (2).txt")); string(b) != "data" {
		t.Errorf("kept both: %q", b)
	}
}

// TestOverwriteSamePathNoID: without file IDs the resolved paths tell that
// source and target are one file.
func TestOverwriteSamePathNoID(t *testing.T) {
	root := t.TempDir()
	a, l := filepath.Join(root, "a"), filepath.Join(root, "l")
	write(t, filepath.Join(a, "x.txt"), "data")
	write(t, filepath.Join(l, "x.txt"), "data") // l stands for a junction to a
	q := newQueue(t, Config{
		FinalPath: fakeFinal(l, a, "", nil),
		FileID:    func(string) (platform.FileIdentity, uint32, error) { return platform.FileIdentity{}, 0, errNoID },
	})
	i := run(t, q, Spec{Kind: Copy, Sources: []string{filepath.Join(a, "x.txt")}, Dest: l, Policy: Overwrite})
	if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, errSameFile) {
		t.Fatalf("errors %v", i.Errors)
	}
}

// noStatFS cannot read the entry name once it is copied.
type noStatFS struct {
	local.FS
	copied *bool
}

func (f noStatFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	err := f.FS.CopyFile(ctx, src, dst, ow, pr)
	*f.copied = true
	return err
}

func (f noStatFS) Stat(dir, name string) (vfs.Entry, error) {
	if *f.copied {
		return vfs.Entry{}, fs.ErrPermission
	}
	return f.FS.Stat(dir, name)
}

// TestMoveWithoutStamp: where no stamp of the source can be read, a move
// between volumes compares its size and time; if these cannot be read
// either or differ, the source stays, with the move to repeat.
func TestMoveWithoutStamp(t *testing.T) {
	appendTo := func(t *testing.T, src string) {
		if err := os.WriteFile(src, []byte("data+more"), 0o644); err != nil {
			t.Error(err)
		}
	}
	var copied bool
	for _, c := range []struct {
		name string
		fs   FS
		err  error
		want string // the source afterwards
	}{
		{"unchanged", local.FS{}, nil, ""},
		{"changed", changeFS{change: appendTo, t: t}, errSourceChanged, "a/x.txt=data+more"},
		{"unreadable", noStatFS{copied: &copied}, errSourceUnchecked, "a/x.txt=data"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			src, dest := filepath.Join(root, "a", "x.txt"), filepath.Join(root, "b")
			write(t, src, "data")
			os.MkdirAll(dest, 0o755)
			i := run(t, newQueue(t, Config{FS: c.fs, Volume: byTop(root), Stamp: noStamp}), Spec{Kind: Move, Sources: []string{src}, Dest: dest})
			if c.err == nil {
				noErrors(t, i)
				wantTree(t, root, "a/", "b/", "b/x.txt=data")
				return
			}
			if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, c.err) || i.Errors[0].Redo == nil {
				t.Fatalf("errors %v", i.Errors)
			}
			wantTree(t, root, "a/", c.want, "b/", "b/x.txt=data")
		})
	}
}

// TestMoveElevatedWithoutStamp: the stamp is read by the process that is
// not elevated; a move in the helper checks the source through the helper.
func TestMoveElevatedWithoutStamp(t *testing.T) {
	root := t.TempDir()
	src, dest := filepath.Join(root, "a", "x.txt"), filepath.Join(root, "b")
	write(t, src, "data")
	os.MkdirAll(dest, 0o755)
	q := newQueue(t, Config{FS: writeDenyFS{}, Elevate: pipeElevate(t), Volume: byTop(root), Stamp: noStamp})
	id := q.Add(Spec{Kind: Move, AskErrors: true, Sources: []string{src}, Dest: dest})
	if f := failure(t, q, id); !f.CanElevate {
		t.Fatalf("failure %+v: want CanElevate", f)
	}
	q.Answer(id, RetryElevated)
	noErrors(t, wait(t, q, id))
	wantTree(t, root, "a/", "b/", "b/x.txt=data")
}

// TestMoveHardLinksWithoutStamp: the further names of a file are checked
// with the first one, not on their own.
func TestMoveHardLinksWithoutStamp(t *testing.T) {
	root := t.TempDir()
	a, dest := filepath.Join(root, "a"), filepath.Join(root, "b")
	linked(t, filepath.Join(a, "d", "x.txt"), "data", filepath.Join(a, "d", "y.txt"))
	os.MkdirAll(dest, 0o755)
	q := newQueue(t, Config{Volume: byTop(root), Stamp: noStamp})
	noErrors(t, run(t, q, Spec{Kind: Move, Sources: []string{filepath.Join(a, "d")}, Dest: dest, KeepHardLinks: true}))
	if got := strings.Join(tree(t, root), " "); got != "a/ b/ b/d/ b/d/x.txt=data b/d/y.txt=data" {
		t.Fatal(got)
	}
}
