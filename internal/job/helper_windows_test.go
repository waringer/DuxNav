package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// driveFS shows the folder root as the drive `?:\` (drive), so that a job
// can work right below the root of a drive.
type driveFS struct {
	local.FS
	drive, root string
	deny        bool // refuse to write, like writeDenyFS
}

func (f driveFS) to(p string) string {
	if rest, ok := strings.CutPrefix(p, f.drive); ok {
		return filepath.Join(f.root, rest)
	}
	return p
}

func (f driveFS) denied() error {
	if f.deny {
		return os.ErrPermission
	}
	return nil
}

func (f driveFS) Stat(dir, name string) (vfs.Entry, error) { return f.FS.Stat(f.to(dir), name) }
func (f driveFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	return f.FS.List(ctx, f.to(dir), out)
}
func (f driveFS) ListChecked(ctx context.Context, dir string, check func(string) error, out func([]vfs.Entry)) error {
	if err := check(dir); err != nil {
		return err
	}
	return f.List(ctx, dir, out)
}
func (f driveFS) Remove(p string) error {
	if err := f.denied(); err != nil {
		return err
	}
	return f.FS.Remove(f.to(p))
}
func (f driveFS) RemoveExact(p string) error { return f.Remove(p) }
func (f driveFS) Mkdir(p string) error {
	if err := f.denied(); err != nil {
		return err
	}
	return f.FS.Mkdir(f.to(p))
}
func (f driveFS) CopyMeta(src, dst string) error { return f.FS.CopyMeta(f.to(src), f.to(dst)) }
func (f driveFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	if err := f.denied(); err != nil {
		return err
	}
	return f.FS.CopyFile(ctx, f.to(src), f.to(dst), ow, pr)
}

func freeDrive(t *testing.T) string {
	for c := 'Z'; c >= 'D'; c-- {
		if _, err := os.Stat(string(c) + `:\`); errors.Is(err, os.ErrNotExist) {
			return string(c) + `:\`
		}
	}
	t.Skip("no free drive letter")
	return ""
}

// TestElevatedBelowDriveRoot: a folder right below the root of a drive can
// be copied, moved to another drive and deleted elevated. The move asks the
// helper for the source (no stamp can be read: the drive is not real).
func TestElevatedBelowDriveRoot(t *testing.T) {
	for _, kind := range []Kind{Copy, Move, Delete} {
		root, dst := t.TempDir(), t.TempDir()
		sample(t, filepath.Join(root, "a"))
		write(t, filepath.Join(root, "f.txt"), "f")
		d := driveFS{drive: freeDrive(t), root: root}
		user := d
		user.deny = true
		q := newQueue(t, Config{FS: user, Elevate: pipeElevateFS(t, d),
			Stamp:     noStamp,
			Volume:    func(p string) (platform.Volume, error) { return platform.Volume{ID: filepath.VolumeName(p)}, nil },
			FinalPath: func(p string) (string, error) { return p, nil }})
		s := Spec{Kind: kind, AskErrors: true, Sources: []string{d.drive + "a", d.drive + "f.txt"}}
		if kind != Delete {
			s.Dest = dst
		}
		id := q.Add(s)
		failure(t, q, id)
		q.Answer(id, RetryElevated)
		noErrors(t, wait(t, q, id))
		if kind != Copy {
			wantTree(t, root)
		}
		if kind != Delete && len(tree(t, filepath.Join(dst, "a"))) != len(sampleTree) {
			t.Errorf("copied %v", tree(t, dst))
		}
		if b, _ := os.ReadFile(filepath.Join(dst, "f.txt")); kind != Delete && string(b) != "f" {
			t.Errorf("%v: f.txt holds %q", kind, b)
		}
	}
}

// TestElevatedRestoreMissingParents: a restore creates all the missing
// folders above its target elevated.
func TestElevatedRestoreMissingParents(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin", "$RABCDEF.txt")
	write(t, bin, "data")
	write(t, filepath.Join(root, "bin", "$IABCDEF.txt"), "info")
	os.Mkdir(filepath.Join(root, "prog"), 0o755)
	q := newQueue(t, Config{FS: writeDenyFS{}, Elevate: pipeElevate(t)})
	s := RestoreSpec([]Item{{Src: bin, Dst: filepath.Join(root, "prog", "x", "y", "z", "f.txt")}})
	s.AskErrors = true
	id := q.Add(s)
	failure(t, q, id)
	q.Answer(id, RetryElevated)
	noErrors(t, wait(t, q, id))
	wantTree(t, root, "bin/", "prog/", "prog/x/", "prog/x/y/", "prog/x/y/z/", "prog/x/y/z/f.txt=data")
}

// TestElevatedThroughJunctions: a job whose source and target lie behind
// junctions runs elevated as before, and a junction among the sources is
// moved or deleted itself, not what it leads to.
func TestElevatedThroughJunctions(t *testing.T) {
	for _, kind := range []Kind{Copy, Move, Delete} {
		root := t.TempDir()
		write(t, filepath.Join(root, "real", "src", "d", "f.txt"), "data")
		write(t, filepath.Join(root, "out", "o.txt"), "keep")
		os.MkdirAll(filepath.Join(root, "target"), 0o755)
		junction(t, filepath.Join(root, "js"), filepath.Join(root, "real", "src"))
		junction(t, filepath.Join(root, "jt"), filepath.Join(root, "target"))
		junction(t, filepath.Join(root, "real", "src", "l"), filepath.Join(root, "out"))
		q := newQueue(t, Config{FS: writeDenyFS{}, Elevate: pipeElevate(t)})
		s := Spec{Kind: kind, AskErrors: true, Sources: []string{filepath.Join(root, "js", "d"), filepath.Join(root, "js", "l")}}
		if kind != Delete {
			s.Dest = filepath.Join(root, "jt")
		}
		id := q.Add(s)
		failure(t, q, id)
		q.Answer(id, RetryElevated)
		noErrors(t, wait(t, q, id))
		if b, err := os.ReadFile(filepath.Join(root, "out", "o.txt")); err != nil || string(b) != "keep" {
			t.Errorf("%v: behind the junction: %q, %v", kind, b, err)
		}
		if kind != Delete {
			if b, err := os.ReadFile(filepath.Join(root, "target", "d", "f.txt")); err != nil || string(b) != "data" {
				t.Errorf("%v: %q, %v", kind, b, err)
			}
			if _, err := os.Readlink(filepath.Join(root, "target", "l")); err != nil {
				t.Errorf("%v: the junction: %v", kind, err)
			}
		}
		if _, err := os.Lstat(filepath.Join(root, "real", "src", "l")); (err == nil) != (kind == Copy) {
			t.Errorf("%v: source junction: %v", kind, err)
		}
	}
}

var _ elevate.FS = driveFS{}

// TestElevatedStaysInJob: an elevated job does not write through a junction
// in its target folder: a copied folder meeting one is a clash of types
// (as without rights), and the helper refuses a new folder behind it.
func TestElevatedStaysInJob(t *testing.T) {
	for _, kind := range []Kind{Copy, Move, Mkdir} {
		root := t.TempDir()
		write(t, filepath.Join(root, "src", "a", "j", "f.txt"), "data")
		write(t, filepath.Join(root, "out", "o.txt"), "keep")
		os.MkdirAll(filepath.Join(root, "dst", "a"), 0o755)
		junction(t, filepath.Join(root, "dst", "a", "j"), filepath.Join(root, "out"))
		q := newQueue(t, Config{FS: writeDenyFS{}, Elevate: pipeElevate(t)})
		s := Spec{Kind: kind, AskErrors: true, Sources: []string{filepath.Join(root, "src", "a")}, Dest: filepath.Join(root, "dst")}
		want := errTypeClash.Error()
		if kind == Mkdir {
			s.Sources, s.Dest = nil, filepath.Join(root, "dst", "a")
			s.Names = []string{`j\new`}
			want = elevate.ErrOutsideJob.Error()
		}
		id := q.Add(s)
		got := failure(t, q, id).Err.Error()
		if got != want {
			q.Answer(id, RetryElevated)
			// The question answered may still be shown for a moment.
			for end := time.Now().Add(5 * time.Second); !strings.Contains(got, want) && time.Now().Before(end); {
				time.Sleep(5 * time.Millisecond)
				got = failure(t, q, id).Err.Error()
			}
		}
		if !strings.Contains(got, want) {
			t.Errorf("%v: %q, want %q", kind, got, want)
		}
		q.Cancel(id)
		wait(t, q, id)
		wantTree(t, filepath.Join(root, "out"), "o.txt=keep")
	}
}
