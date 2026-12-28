package job

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/stage"
)

// TestStagedMoveKeepsFolderAttributes: a hidden, read-only folder dropped from
// the temp folder arrives as such, and its original goes.
func TestStagedMoveKeepsFolderAttributes(t *testing.T) {
	const attrs = windows.FILE_ATTRIBUTE_READONLY | windows.FILE_ATTRIBUTE_HIDDEN
	for _, cross := range []bool{false, true} {
		root := t.TempDir()
		orig, dest := filepath.Join(root, "orig", "dir"), filepath.Join(root, "dest")
		write(t, filepath.Join(orig, "a.txt"), "a")
		os.Mkdir(dest, 0o755)
		p, _ := windows.UTF16PtrFromString(orig)
		if err := windows.SetFileAttributes(p, attrs); err != nil {
			t.Fatal(err)
		}
		staged, marks, dir, err := stage.Stage([]string{orig})
		if err != nil {
			t.Fatal(err)
		}
		cfg := Config{}
		if cross {
			cfg.Volume = func(p string) (platform.Volume, error) {
				id := "temp"
				if within(p, dest) {
					id = "dest"
				}
				return platform.Volume{ID: id, Kind: platform.VolumeSSD}, nil
			}
		}
		noErrors(t, run(t, newQueue(t, cfg), Spec{Kind: Move, Sources: staged, Dest: dest, Staged: dir, Origins: []string{orig}, OriginMarks: marks}))
		p, _ = windows.UTF16PtrFromString(filepath.Join(dest, "dir"))
		if a, err := windows.GetFileAttributes(p); err != nil || a&attrs != attrs {
			t.Errorf("cross %v: attributes %#x, %v; want %#x", cross, a, err, attrs)
		}
		windows.SetFileAttributes(p, windows.FILE_ATTRIBUTE_NORMAL) // for the removal of root
		if exists(orig) {
			t.Errorf("cross %v: original stays", cross)
		}
		if err := stage.Remove(dir); err != nil || exists(dir) {
			t.Errorf("cross %v: staging folder stays: %v", cross, err)
		}
	}
}
