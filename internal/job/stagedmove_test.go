package job

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/stage"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// vanishFS removes the folder dir before the first rename or copy, as a
// temp cleaner that deletes the staging folder while the job runs.
type vanishFS struct {
	local.FS
	dir  string
	once sync.Once
}

func (f *vanishFS) vanish() { f.once.Do(func() { testtemp.RemoveAll(f.dir) }) }

func (f *vanishFS) Rename(src, dst string) error {
	f.vanish()
	return f.FS.Rename(src, dst)
}

func (f *vanishFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	f.vanish()
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

// A staged move whose staged sources disappear without being moved keeps
// the originals (ChatGPT review 2026-12-17): a missing source is no proof
// of a move.
func TestMoveKeepsOriginsWhenStagingGone(t *testing.T) {
	for _, c := range []struct {
		name   string
		cross  bool // the move copies (another volume)
		folder bool // the source is a folder
		before bool // the staging folder is gone before the job starts
	}{
		{"gone before", false, false, true},
		{"gone while renaming", false, false, false},
		{"gone while copying", true, false, false},
		{"folder gone while renaming", false, true, false},
		{"folder gone while copying", true, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			staging := filepath.Join(root, "staged")
			orig := filepath.Join(root, "orig", "a")
			src := filepath.Join(staging, "0", "a")
			for _, p := range []string{orig, src} {
				if c.folder {
					write(t, filepath.Join(p, "f.txt"), "x")
				} else {
					write(t, p, "x")
				}
			}
			dest := filepath.Join(root, "dest")
			if err := os.MkdirAll(dest, 0o755); err != nil {
				t.Fatal(err)
			}
			marks := originMarks(t, orig)
			if c.before {
				testtemp.RemoveAll(staging)
			}
			cfg := Config{FS: &vanishFS{dir: staging}}
			if c.cross {
				cfg.Volume = byTop(root)
			}
			q := newQueue(t, cfg)
			i := run(t, q, Spec{Kind: Move, Sources: []string{src}, Dest: dest, Staged: staging, Origins: []string{orig}, OriginMarks: marks})
			if len(i.Errors) == 0 {
				t.Error("no error although the source is gone")
			}
			if !exists(orig) {
				t.Fatal("original removed although nothing was moved")
			}
		})
	}
}

// A staged folder moved completely, by rename and by copy, removes its
// original.
func TestMoveRemovesFolderOrigins(t *testing.T) {
	for _, cross := range []bool{false, true} {
		root := t.TempDir()
		staging := filepath.Join(root, "staged")
		orig := filepath.Join(root, "orig", "a")
		src := filepath.Join(staging, "0", "a")
		write(t, filepath.Join(orig, "f.txt"), "o")
		write(t, filepath.Join(src, "f.txt"), "s")
		dest := filepath.Join(root, "dest")
		os.MkdirAll(dest, 0o755)
		cfg := Config{}
		if cross {
			cfg.Volume = byTop(root)
		}
		q := newQueue(t, cfg)
		noErrors(t, run(t, q, Spec{Kind: Move, Sources: []string{src}, Dest: dest, Staged: staging, Origins: []string{orig}, OriginMarks: originMarks(t, orig)}))
		if exists(orig) {
			t.Errorf("cross %v: original of the moved folder stays", cross)
		}
		if b, _ := os.ReadFile(filepath.Join(dest, "a", "f.txt")); string(b) != "s" {
			t.Errorf("cross %v: moved %q", cross, b)
		}
	}
}

// replaceFile puts a new file with data at p, as programs do that save to a
// temporary file first.
func replaceFile(t *testing.T, p, data string) {
	t.Helper()
	write(t, p+".new", data)
	if err := testtemp.Rename(p+".new", p); err != nil {
		t.Fatal(err)
	}
}

// afterMoveFS calls do once the first staged entry was moved away: by then
// its content is at the target.
type afterMoveFS struct {
	local.FS
	do   func()
	once sync.Once
}

func (f *afterMoveFS) Rename(src, dst string) error {
	err := f.FS.Rename(src, dst)
	if err == nil {
		f.once.Do(f.do)
	}
	return err
}

func (f *afterMoveFS) Remove(p string) error {
	err := f.FS.Remove(p)
	if err == nil {
		f.once.Do(f.do)
	}
	return err
}

// Of the originals of a staged move only what is still as it was staged goes
// (ChatGPT review 2026-12-26): what was replaced, written to or added
// meanwhile exists nowhere else.
func TestMoveKeepsChangedOrigins(t *testing.T) {
	for _, c := range []struct {
		name   string
		source string // below orig
		change func(t *testing.T, orig string)
		path   string // of the error, below orig; "" for none
		err    error
		left   []string
	}{
		{"unchanged file", "f.txt", nil, "", nil, []string{"dir/", "dir/a.txt=a", "dir/ro.txt=r", "dir/sub/", "dir/sub/b.txt=b"}},
		{"unchanged folder", "dir", nil, "", nil, []string{"f.txt=f"}},
		{"file replaced", "f.txt", func(t *testing.T, o string) { replaceFile(t, filepath.Join(o, "f.txt"), "F") },
			"f.txt", errOriginChanged, []string{"dir/", "dir/a.txt=a", "dir/ro.txt=r", "dir/sub/", "dir/sub/b.txt=b", "f.txt=F"}},
		{"file gone", "f.txt", func(t *testing.T, o string) { testtemp.Remove(filepath.Join(o, "f.txt")) },
			"", nil, []string{"dir/", "dir/a.txt=a", "dir/ro.txt=r", "dir/sub/", "dir/sub/b.txt=b"}},
		{"file in folder replaced", "dir", func(t *testing.T, o string) { replaceFile(t, filepath.Join(o, "dir", "sub", "b.txt"), "B") },
			"dir/sub/b.txt", errOriginChanged, []string{"dir/", "dir/sub/", "dir/sub/b.txt=B", "f.txt=f"}},
		{"file added", "dir", func(t *testing.T, o string) { write(t, filepath.Join(o, "dir", "sub", "new.txt"), "n") },
			"dir/sub/new.txt", errOriginAdded, []string{"dir/", "dir/sub/", "dir/sub/new.txt=n", "f.txt=f"}},
		{"folder replaced", "dir", func(t *testing.T, o string) {
			if err := testtemp.Rename(filepath.Join(o, "dir"), o+"-old"); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(o, "dir", "a.txt"), "other")
		}, "dir", errOriginChanged, []string{"dir/", "dir/a.txt=other", "f.txt=f"}},
	} {
		for _, cross := range []bool{false, true} {
			for _, after := range []bool{false, true} { // changed before or after the move
				name := c.name + map[bool]string{false: ", rename", true: ", copy"}[cross] + map[bool]string{false: ", before", true: ", after"}[after]
				t.Run(name, func(t *testing.T) {
					root := t.TempDir()
					orig, dest := filepath.Join(root, "orig"), filepath.Join(root, "dest")
					write(t, filepath.Join(orig, "f.txt"), "f")
					write(t, filepath.Join(orig, "dir", "a.txt"), "a")
					write(t, filepath.Join(orig, "dir", "ro.txt"), "r")
					write(t, filepath.Join(orig, "dir", "sub", "b.txt"), "b")
					os.Chmod(filepath.Join(orig, "dir", "ro.txt"), 0o444)
					t.Cleanup(func() { // for the removal of root
						os.Chmod(filepath.Join(orig, "dir", "ro.txt"), 0o644)
						os.Chmod(filepath.Join(dest, "dir", "ro.txt"), 0o644)
					})
					os.Mkdir(dest, 0o755)
					origins := []string{filepath.Join(orig, c.source)}
					staged, marks, dir, err := stage.Stage(origins)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { stage.Remove(dir) })

					change := func() {
						if c.change != nil {
							c.change(t, orig)
						}
					}
					cfg := Config{}
					if after {
						cfg.FS = &afterMoveFS{do: change}
					} else {
						change()
					}
					if cross {
						cfg.Volume = func(p string) (platform.Volume, error) {
							id := "temp"
							if within(p, dest) {
								id = "dest"
							}
							return platform.Volume{ID: id, Kind: platform.VolumeSSD}, nil
						}
					}
					q := newQueue(t, cfg)
					i := run(t, q, Spec{Kind: Move, Sources: staged, Dest: dest, Staged: dir, Origins: origins, OriginMarks: marks})
					if c.err == nil {
						noErrors(t, i)
					} else if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, c.err) || i.Errors[0].Path != filepath.Join(orig, filepath.FromSlash(c.path)) {
						t.Errorf("errors %v, want %v for %s", i.Errors, c.err, c.path)
					}
					if got := tree(t, orig); !slices.Equal(got, c.left) {
						t.Errorf("originals %v, want %v", got, c.left)
					}
					want := []string{"f.txt=f"}
					if c.source == "dir" {
						want = []string{"dir/", "dir/a.txt=a", "dir/ro.txt=r", "dir/sub/", "dir/sub/b.txt=b"}
					}
					if got := tree(t, dest); !slices.Equal(got, want) {
						t.Errorf("moved %v, want %v", got, want)
					}
				})
			}
		}
	}
}

// An original written to in place after it was copied to another volume
// stays: the target does not have the change.
func TestMoveKeepsOriginWrittenAfterCopy(t *testing.T) {
	root := t.TempDir()
	orig, dest := filepath.Join(root, "orig", "f.txt"), filepath.Join(root, "dest")
	write(t, orig, "old")
	os.Mkdir(dest, 0o755)
	staged, marks, dir, err := stage.Stage([]string{orig})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stage.Remove(dir) })
	q := newQueue(t, Config{
		FS: &afterMoveFS{do: func() {
			write(t, orig, "new")
			now := time.Now().Add(time.Minute) // whatever the clock's resolution
			os.Chtimes(orig, now, now)
		}},
		Volume: func(p string) (platform.Volume, error) {
			return platform.Volume{ID: map[bool]string{true: "dest", false: "temp"}[within(p, dest)], Kind: platform.VolumeSSD}, nil
		},
	})
	i := run(t, q, Spec{Kind: Move, Sources: staged, Dest: dest, Staged: dir, Origins: []string{orig}, OriginMarks: marks})
	if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, errOriginChanged) {
		t.Errorf("errors %v, want %v", i.Errors, errOriginChanged)
	}
	if b, _ := os.ReadFile(orig); string(b) != "new" {
		t.Errorf("original %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "f.txt")); string(b) != "old" {
		t.Errorf("moved %q", b)
	}
}

// An original that cannot be compared stays, and the job does not ask, though
// the reason may be a missing right.
func TestMoveKeepsUncheckedOrigins(t *testing.T) {
	for _, c := range []string{"no marks", "no stamp when staged", "no stamp now"} {
		t.Run(c, func(t *testing.T) {
			root := t.TempDir()
			staging, orig := filepath.Join(root, "staged"), filepath.Join(root, "orig", "f.txt")
			src, dest := filepath.Join(staging, "f.txt"), filepath.Join(root, "dest")
			write(t, orig, "x")
			write(t, src, "x")
			os.Mkdir(dest, 0o755)
			s := Spec{Kind: Move, AskErrors: true, Sources: []string{src}, Dest: dest, Staged: staging, Origins: []string{orig}}
			cfg := Config{Elevate: pipeElevate(t)}
			switch c {
			case "no stamp when staged":
				s.OriginMarks = []stage.Marks{{"": {}}}
			case "no stamp now":
				s.OriginMarks = originMarks(t, orig)
				cfg.Stamp = func(string) (platform.FileStamp, error) { return platform.FileStamp{}, fs.ErrPermission }
			}
			q := newQueue(t, cfg)
			i := run(t, q, s) // a question would never end
			if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, errOriginUnchecked) || errors.Is(i.Errors[0].Err, fs.ErrPermission) {
				t.Errorf("errors %v, want %v", i.Errors, errOriginUnchecked)
			}
			if !exists(orig) || !exists(filepath.Join(dest, "f.txt")) {
				t.Error("the original is gone or the file was not moved")
			}
		})
	}
}
