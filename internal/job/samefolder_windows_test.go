package job

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
)

// TestFolderOntoItself: a folder copied or moved to where it is already, by
// another path (a junction here, a share or subst drive elsewhere), stays as
// it is, with its empty folders, also where both paths seem to lie on
// different volumes.
func TestFolderOntoItself(t *testing.T) {
	for _, kind := range []Kind{Copy, Move} {
		for _, volumes := range []bool{false, true} {
			for _, items := range []bool{false, true} {
				t.Run(fmt.Sprintf("%v volumes %v items %v", kind, volumes, items), func(t *testing.T) {
					root := t.TempDir()
					a, l := filepath.Join(root, "a"), filepath.Join(root, "l")
					src := filepath.Join(a, "d")
					write(t, filepath.Join(src, "x.txt"), "data")
					os.MkdirAll(filepath.Join(src, "empty", "sub"), 0o755)
					os.MkdirAll(filepath.Join(a, "bare"), 0o755)
					junction(t, l, a)
					cfg := Config{}
					if volumes {
						cfg.Volume = byTop(root)
					}
					s := Spec{Kind: kind, Sources: []string{src, filepath.Join(a, "bare")}, Dest: l, Policy: Overwrite}
					if items {
						s.Items = []Item{{src, filepath.Join(l, "d")}, {filepath.Join(a, "bare"), filepath.Join(l, "bare")}}
					}
					i := run(t, newQueue(t, cfg), s)
					wantTree(t, a, "bare/", "d/", "d/empty/", "d/empty/sub/", "d/x.txt=data")
					if len(i.Errors) != 2 {
						t.Fatalf("errors %v", i.Errors)
					}
					for _, e := range i.Errors {
						if !errors.Is(e.Err, errSameFolder) {
							t.Errorf("error %v", e)
						}
					}
				})
			}
		}
	}
}

// TestFolderLinkOverFile: a folder link does not replace a file, on one
// volume as between two.
func TestFolderLinkOverFile(t *testing.T) {
	for _, volumes := range []bool{false, true} {
		t.Run(fmt.Sprintf("volumes %v", volumes), func(t *testing.T) {
			root := t.TempDir()
			src, dst := filepath.Join(root, "a", "x"), filepath.Join(root, "b", "x")
			to := filepath.Join(root, "to")
			os.MkdirAll(filepath.Dir(src), 0o755)
			os.MkdirAll(to, 0o755)
			junction(t, src, to)
			write(t, dst, "data")
			vol := sameVolume
			if volumes {
				vol = byTop(root)
			}
			i := run(t, newQueue(t, Config{Volume: vol}), Spec{Kind: Move, Sources: []string{src}, Dest: filepath.Dir(dst), Policy: Overwrite})
			if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, errTypeClash) {
				t.Errorf("errors %v", i.Errors)
			}
			if b, err := os.ReadFile(dst); string(b) != "data" {
				t.Errorf("target %q, %v", b, err)
			}
			if id, _, err := platform.FileID(src); err != nil {
				t.Errorf("source %v: %v", id, err)
			}
		})
	}
}
