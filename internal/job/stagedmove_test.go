package job

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs/local"
)

// vanishFS removes the folder dir before the first rename or copy, as a
// temp cleaner that deletes the staging folder while the job runs.
type vanishFS struct {
	local.FS
	dir  string
	once sync.Once
}

func (f *vanishFS) vanish() { f.once.Do(func() { os.RemoveAll(f.dir) }) }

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
			if c.before {
				os.RemoveAll(staging)
			}
			cfg := Config{FS: &vanishFS{dir: staging}}
			if c.cross {
				cfg.Volume = byTop(root)
			}
			q := newQueue(t, cfg)
			i := run(t, q, Spec{Kind: Move, Sources: []string{src}, Dest: dest, Staged: staging, Origins: []string{orig}})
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
		noErrors(t, run(t, q, Spec{Kind: Move, Sources: []string{src}, Dest: dest, Staged: staging, Origins: []string{orig}}))
		if exists(orig) {
			t.Errorf("cross %v: original of the moved folder stays", cross)
		}
		if b, _ := os.ReadFile(filepath.Join(dest, "a", "f.txt")); string(b) != "s" {
			t.Errorf("cross %v: moved %q", cross, b)
		}
	}
}
