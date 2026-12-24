package job

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// swapped makes dir a junction to out until the func returned is called.
func swapped(t *testing.T, dir, out string) (back func()) {
	t.Helper()
	if err := renameSoon(dir, dir+"-old"); err != nil {
		t.Fatal(err)
	}
	if err := (local.FS{}).Junction(out, dir); err != nil {
		t.Fatal(err)
	}
	return func() {
		os.Remove(dir)
		if err := renameSoon(dir+"-old", dir); err != nil {
			t.Error(err)
		}
	}
}

// renameSoon renames a folder, for a while also if that is denied: a virus
// scanner may have a new file in it open.
func renameSoon(from, to string) error {
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		err := os.Rename(from, to)
		if !errors.Is(err, fs.ErrPermission) || time.Now().After(end) {
			return err
		}
	}
}

// TestRemoveAtPlace: a source or an original that is a junction while the
// helper is asked for, and a folder again afterwards, does not lead a removal
// to the target of the junction.
func TestRemoveAtPlace(t *testing.T) {
	for _, c := range []string{"delete", "delete inside", "move", "origin"} {
		t.Run(c, func(t *testing.T) {
			f, secret, dst := lockedDir(t)
			out := filepath.Join(filepath.Dir(secret), "out")
			sample(t, out)
			cfg := f.config(t)
			helper := cfg.Elevate
			dir, to := filepath.Join(secret, "dir"), filepath.Join(out, "dir")
			if c == "delete inside" {
				dir, to = secret, out // the folder above the source
			}
			var leased elevate.Roots
			cfg.Elevate = func(ctx context.Context, roots elevate.Roots) (FS, func(), error) {
				leased = roots
				defer swapped(t, dir, to)()
				return helper(ctx, roots)
			}
			s := Spec{Kind: Delete, Sources: []string{filepath.Join(secret, "dir")}}
			switch c {
			case "move":
				cfg.Volume = byTop(filepath.Dir(secret))
				s.Kind, s.Dest = Move, dst
			case "origin":
				s = stagedMove(t, secret, dst)
				s.Sources, s.Origins = s.Sources[:1], s.Origins[:1]
			}
			s.AskErrors = true
			q := newQueue(t, cfg)
			id := q.Add(s)
			failure(t, q, id)
			q.Answer(id, RetryElevated)
			i := skipRest(t, q, id)
			if got := tree(t, out); !slices.Equal(got, sampleTree) {
				t.Errorf("target of the junction: %v, errors %v", got, i.Errors)
			}
			if len(leased.Names()) == 0 {
				t.Error("not elevated")
			}
		})
	}
}

// swapListFS makes the folder dir a junction to out once it was listed.
type swapListFS struct {
	local.FS
	dir string
	do  func()
}

func (f *swapListFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	err := f.FS.List(ctx, dir, out)
	if samePath(dir, f.dir) && f.do != nil {
		f.do()
		f.do = nil
	}
	return err
}

// TestOriginSwapped: also without the helper an original is not removed behind
// a junction that takes its place.
func TestOriginSwapped(t *testing.T) {
	root := t.TempDir()
	if r, err := platform.FinalPath(root); err == nil {
		root = r
	}
	secret, dst, out := filepath.Join(root, "secret"), filepath.Join(root, "dst"), filepath.Join(root, "out")
	sample(t, secret)
	sample(t, out)
	os.Mkdir(dst, 0o755)
	s := stagedMove(t, secret, dst)
	s.Sources, s.Origins = s.Sources[:1], s.Origins[:1]
	f := &swapListFS{dir: s.Origins[0]}
	f.do = func() { swapped(t, s.Origins[0], filepath.Join(out, "dir")) }
	q := newQueue(t, Config{FS: f})
	i := wait(t, q, q.Add(s))
	if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, platform.ErrNotThere) {
		t.Errorf("errors %v, want ErrNotThere", i.Errors)
	}
	if got := tree(t, out); !slices.Equal(got, sampleTree) {
		t.Errorf("target of the junction: %v", got)
	}
}

// noPlaceFS cannot tell where an entry lies.
type noPlaceFS struct{ local.FS }

func (noPlaceFS) RemoveExact(p string) error {
	return &fs.PathError{Op: "remove", Path: p, Err: platform.ErrNoPlace}
}

// TestOriginNoPlace: an original the helper refuses because its place is not
// known stays, and the job says so.
func TestOriginNoPlace(t *testing.T) {
	f, secret, dst := lockedDir(t)
	cfg := f.config(t)
	cfg.Elevate = pipeElevateFS(t, noPlaceFS{})
	q := newQueue(t, cfg)
	s := stagedMove(t, secret, dst)
	s.Sources, s.Origins = s.Sources[1:], s.Origins[1:] // f.txt
	id := q.Add(s)
	failure(t, q, id)
	q.Answer(id, RetryElevated)
	i := wait(t, q, id)
	if len(i.Errors) != 1 || i.Errors[0].Path != s.Origins[0] || i.Errors[0].Message() != platform.ErrNoPlace.Error() {
		t.Errorf("errors %v, want ErrNoPlace for %s", i.Errors, s.Origins[0])
	}
	if !exists(s.Origins[0]) || !exists(filepath.Join(dst, "f.txt")) {
		t.Error("the original is gone or the file was not moved")
	}
}

// exactDenyFS removes nothing at a place.
type exactDenyFS struct{ local.FS }

func (exactDenyFS) RemoveExact(p string) error {
	return &fs.PathError{Op: "remove", Path: p, Err: fs.ErrPermission}
}

// TestPlaceBehindOwnJunction: a source behind a junction of the user is removed
// elevated where it lies; errors name it as the user does.
func TestPlaceBehindOwnJunction(t *testing.T) {
	for _, denied := range []bool{false, true} {
		root := t.TempDir()
		if r, err := platform.FinalPath(root); err == nil {
			root = r
		}
		real, j := filepath.Join(root, "real"), filepath.Join(root, "j")
		sample(t, real)
		if err := (local.FS{}).Junction(real, j); err != nil {
			t.Fatal(err)
		}
		helper := pipeElevate(t)
		if denied {
			helper = pipeElevateFS(t, exactDenyFS{})
		}
		var leased elevate.Roots
		q := newQueue(t, Config{FS: denyFS{}, Elevate: func(ctx context.Context, roots elevate.Roots) (FS, func(), error) {
			leased = roots
			return helper(ctx, roots)
		}})
		src := filepath.Join(j, "f.txt")
		id := q.Add(Spec{Kind: Delete, Sources: []string{src}, AskErrors: true})
		failure(t, q, id)
		q.Answer(id, RetryElevated)
		if denied {
			i := skipRest(t, q, id)
			if len(i.Errors) != 1 || !strings.Contains(i.Errors[0].Err.Error(), src) {
				t.Errorf("errors %v, want one naming %s", i.Errors, src)
			}
			continue
		}
		noErrors(t, wait(t, q, id))
		if exists(filepath.Join(real, "f.txt")) || !exists(filepath.Join(real, "dir")) {
			t.Errorf("left %v", tree(t, real))
		}
		if got, want := leased.At(src), filepath.Join(real, "f.txt"); got != want {
			t.Errorf("place %s, want %s", got, want)
		}
	}
}

// skipRest skips every further error of the job.
func skipRest(t *testing.T, q *Queue, id int) Info {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		for _, i := range q.Snapshot() {
			switch {
			case i.ID != id:
			case i.State.Finished():
				return i
			case i.Failure != nil:
				q.Answer(id, SkipError)
			}
		}
	}
	t.Fatal("the job does not end")
	return Info{}
}

// roFS denies this process every change.
type roFS struct{ writeDenyFS }

func (roFS) RenameReplace(string, string) error         { return fs.ErrPermission }
func (roFS) HardLink(string, string) error              { return fs.ErrPermission }
func (roFS) Symlink(string, string, bool) error         { return fs.ErrPermission }
func (roFS) Junction(string, string) error              { return fs.ErrPermission }
func (roFS) CopyDirLink(string, string) error           { return fs.ErrPermission }
func (roFS) CreateWithACL(string, string) (bool, error) { return false, fs.ErrPermission }

// restFS fails to copy big.txt after it created the copy, and leaves that.
type restFS struct{ local.Exact }

func (f restFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	err := f.Exact.CopyFile(ctx, src, dst, ow, pr)
	if err == nil && filepath.Base(src) == "big.txt" {
		pr(1, 1)
		return &os.LinkError{Op: "copy", Old: src, New: dst, Err: errors.New("disk on fire")}
	}
	return err
}

// TestWorksAtPlace: the folder of the sources, the target folder or the one
// above both is a junction from the question on, only while the helper is asked
// for or for good. Nothing happens at the target of the junction: the job works
// where its folders lay when it started, or the helper refuses. Without a
// junction ("none") all of it works.
func TestWorksAtPlace(t *testing.T) {
	for _, c := range []struct {
		name  string
		spec  func(in, to string) Spec
		cross bool
		want  string // what the job folder has afterwards
	}{
		{"copy", func(in, to string) Spec {
			return Spec{Kind: Copy, Sources: []string{filepath.Join(in, "dir"), filepath.Join(in, "f.txt")}, Dest: to, Policy: KeepBoth}
		}, true, "in/ in/big.txt=b in/dir/ in/dir/a.txt=a in/f.txt=f to/ to/dir/ to/dir/a.txt=a to/empty/ to/f (2).txt=f to/f.txt=old to/moved.txt=m"},
		{"replace", func(in, to string) Spec {
			return Spec{Kind: Copy, Sources: []string{filepath.Join(in, "f.txt")}, Dest: to, Policy: Overwrite}
		}, true, "in/ in/big.txt=b in/dir/ in/dir/a.txt=a in/f.txt=f to/ to/empty/ to/f.txt=f to/moved.txt=m"},
		{"rest of a copy", func(in, to string) Spec {
			return Spec{Kind: Copy, Sources: []string{filepath.Join(in, "big.txt")}, Dest: to}
		}, true, "in/ in/big.txt=b in/dir/ in/dir/a.txt=a in/f.txt=f to/ to/empty/ to/f.txt=old to/moved.txt=m"},
		{"move", func(in, to string) Spec {
			return Spec{Kind: Move, Sources: []string{filepath.Join(in, "dir"), filepath.Join(in, "f.txt")}, Dest: to, Policy: Overwrite}
		}, false, "in/ in/big.txt=b to/ to/dir/ to/dir/a.txt=a to/empty/ to/f.txt=f to/moved.txt=m"},
		{"move between volumes", func(in, to string) Spec {
			return Spec{Kind: Move, Sources: []string{filepath.Join(in, "dir"), filepath.Join(in, "f.txt")}, Dest: to, Policy: Overwrite}
		}, true, "in/ in/big.txt=b to/ to/dir/ to/dir/a.txt=a to/empty/ to/f.txt=f to/moved.txt=m"},
		{"rename", func(in, to string) Spec {
			return Spec{Kind: Rename, Sources: []string{filepath.Join(to, "f.txt")}, Names: []string{"g.txt"}}
		}, false, "in/ in/big.txt=b in/dir/ in/dir/a.txt=a in/f.txt=f to/ to/empty/ to/g.txt=old to/moved.txt=m"},
		{"bulk rename", func(in, to string) Spec {
			return Spec{Kind: BulkRename, Dest: to, Sources: []string{filepath.Join(to, "f.txt"), filepath.Join(to, "moved.txt")}, Names: []string{"moved.txt", "f.txt"}}
		}, false, "in/ in/big.txt=b in/dir/ in/dir/a.txt=a in/f.txt=f to/ to/empty/ to/f.txt=m to/moved.txt=old"},
		{"new folder", func(in, to string) Spec {
			return Spec{Kind: Mkdir, Dest: to, Names: []string{`x\y`}}
		}, false, "in/ in/big.txt=b in/dir/ in/dir/a.txt=a in/f.txt=f to/ to/empty/ to/f.txt=old to/moved.txt=m to/x/ to/x/y/"},
		{"new file", func(in, to string) Spec {
			return Spec{Kind: Create, Dest: to, Names: []string{"n.txt"}, Data: []byte("n")}
		}, false, "in/ in/big.txt=b in/dir/ in/dir/a.txt=a in/f.txt=f to/ to/empty/ to/f.txt=old to/moved.txt=m to/n.txt=n"},
		{"hard link", func(in, to string) Spec {
			return Spec{Kind: Link, LinkType: LinkHard, Sources: []string{filepath.Join(in, "f.txt")}, Dest: to}
		}, false, "in/ in/big.txt=b in/dir/ in/dir/a.txt=a in/f.txt=f to/ to/empty/ to/f (2).txt=f to/f.txt=old to/moved.txt=m"},
		{"undo", func(in, to string) Spec {
			s, _ := UndoSpec([]UndoStep{
				{Op: UndoMove, From: filepath.Join(in, "gone", "deep", "m.txt"), To: filepath.Join(to, "moved.txt")},
				{Op: UndoRmdir, To: filepath.Join(to, "empty")},
			})
			return s
		}, false, "in/ in/big.txt=b in/dir/ in/dir/a.txt=a in/f.txt=f in/gone/ in/gone/deep/ in/gone/deep/m.txt=m to/ to/f.txt=old"},
	} {
		for _, swap := range []string{"none", "in", "to", "."} {
			for _, stays := range []bool{false, true} {
				if swap == "none" && stays {
					continue
				}
				t.Run(strings.ReplaceAll(c.name, " ", "-")+"/"+swap+"/"+strconv.FormatBool(stays), func(t *testing.T) {
					root := t.TempDir()
					if r, err := platform.FinalPath(root); err == nil {
						root = r
					}
					jobDir, out := filepath.Join(root, "job"), filepath.Join(root, "out")
					for _, d := range []string{jobDir, out} {
						write(t, filepath.Join(d, "in", "dir", "a.txt"), "a")
						write(t, filepath.Join(d, "in", "f.txt"), "f")
						write(t, filepath.Join(d, "in", "big.txt"), "b")
						write(t, filepath.Join(d, "to", "f.txt"), "old")
						write(t, filepath.Join(d, "to", "moved.txt"), "m")
						os.Mkdir(filepath.Join(d, "to", "empty"), 0o755)
					}
					before := tree(t, out)
					helper := pipeElevateFS(t, restFS{})
					cfg := Config{FS: roFS{}, Elevate: func(ctx context.Context, roots elevate.Roots) (FS, func(), error) {
						if swap == "none" {
							return helper(ctx, roots)
						}
						back := swapped(t, filepath.Join(jobDir, swap), filepath.Join(out, swap))
						if !stays {
							defer back()
						}
						return helper(ctx, roots)
					}}
					if c.cross {
						cfg.Volume = byTop(jobDir)
					}
					q := newQueue(t, cfg)
					s := c.spec(filepath.Join(jobDir, "in"), filepath.Join(jobDir, "to"))
					s.AskErrors = true
					id := q.Add(s)
					if !failure(t, q, id).CanElevate {
						t.Fatal("no CanElevate")
					}
					q.Answer(id, RetryElevated)
					i := skipRest(t, q, id)
					if got := tree(t, out); !slices.Equal(got, before) {
						t.Errorf("target of the junction: %v, errors %v", got, i.Errors)
					}
					if swap != "none" && (stays || len(i.Errors) > 0) {
						return
					}
					if c.name != "rest of a copy" {
						noErrors(t, i)
					}
					if got := strings.Join(tree(t, jobDir), " "); got != c.want {
						t.Errorf("the job has\n%s, want\n%s", got, c.want)
					}
				})
			}
		}
	}
}

// TestWorksBehindOwnJunctions: folders of a job behind junctions the user has
// had all along work, and a source is compared where the helper works.
func TestWorksBehindOwnJunctions(t *testing.T) {
	for _, kind := range []Kind{Copy, Move, Rename} {
		root := t.TempDir()
		if r, err := platform.FinalPath(root); err == nil {
			root = r
		}
		real, j := filepath.Join(root, "real"), filepath.Join(root, "j")
		sample(t, filepath.Join(real, "in"))
		os.Mkdir(filepath.Join(real, "to"), 0o755)
		if err := (local.FS{}).Junction(real, j); err != nil {
			t.Fatal(err)
		}
		// The target folder of the copy is a junction itself.
		if err := (local.FS{}).Junction(filepath.Join(real, "to"), j+"2"); err != nil {
			t.Fatal(err)
		}
		var mu sync.Mutex
		elevated, stamped := false, []string{}
		helper := pipeElevateFS(t, local.Exact{})
		q := newQueue(t, Config{FS: roFS{}, Volume: byTop(j),
			Stamp: func(p string) (platform.FileStamp, error) {
				mu.Lock()
				defer mu.Unlock()
				if elevated {
					stamped = append(stamped, p)
				}
				return platform.Stamp(p)
			},
			Elevate: func(ctx context.Context, roots elevate.Roots) (FS, func(), error) {
				mu.Lock()
				defer mu.Unlock()
				elevated = true
				return helper(ctx, roots)
			}})
		s := Spec{Kind: kind, AskErrors: true, Sources: []string{filepath.Join(j, "in", "f.txt")}, Dest: filepath.Join(j, "to")}
		want := filepath.Join(real, "to", "f.txt")
		switch kind {
		case Copy:
			s.Dest = j + "2"
		case Rename:
			s.Dest, s.Names, want = "", []string{"g.txt"}, filepath.Join(real, "in", "g.txt")
		}
		id := q.Add(s)
		failure(t, q, id)
		q.Answer(id, RetryElevated)
		i := wait(t, q, id)
		noErrors(t, i)
		if !exists(want) || exists(filepath.Join(real, "in", "f.txt")) != (kind == Copy) {
			t.Errorf("%v: %v", kind, tree(t, real))
		}
		if len(i.Undo) != 1 || !strings.HasPrefix(i.Undo[0].To, j) {
			t.Errorf("%v: undo %+v", kind, i.Undo)
		}
		mu.Lock()
		if len(stamped) == 0 || slices.ContainsFunc(stamped, func(p string) bool { return !within(p, real) }) {
			t.Errorf("%v: compared %q", kind, stamped)
		}
		mu.Unlock()
	}
}
