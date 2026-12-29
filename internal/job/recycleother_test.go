package job

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/testtemp"
)

// TestRecycleOtherEntry: that another entry went to the recycle bin is an
// error of the job, also if nothing is left at the path; the rest goes on, and
// what lies there by now is not recycled as well.
func TestRecycleOtherEntry(t *testing.T) {
	for _, c := range []struct{ back, single bool }{{false, false}, {true, false}, {false, true}, {true, true}} {
		back := c.back
		dir, bin := t.TempDir(), t.TempDir()
		var srcs []string
		for _, n := range []string{"a", "b", "c"} {
			srcs = append(srcs, filepath.Join(dir, n))
			os.WriteFile(srcs[len(srcs)-1], nil, 0o644)
		}
		calls := map[string]int{}
		rec := func(_ context.Context, paths []string, done func(orig, bin string)) error {
			if c.single && len(paths) > 1 {
				return errors.New("the job tries them one by one now")
			}
			for _, p := range paths {
				calls[p]++
				if filepath.Base(p) == "b" {
					if !back {
						testtemp.Remove(p)
					}
					return &fs.PathError{Op: "recycle", Path: p, Err: platform.ErrOtherEntry}
				}
				to := filepath.Join(bin, filepath.Base(p))
				testtemp.Rename(p, to)
				done(p, to)
			}
			return nil
		}
		i := run(t, newQueue(t, Config{Recycle: rec}), Spec{Kind: Recycle, Sources: srcs})
		if len(i.Errors) != 1 || i.Errors[0].Path != srcs[1] || !errors.Is(i.Errors[0].Err, platform.ErrOtherEntry) {
			t.Errorf("%+v: errors %v", c, i.Errors)
		}
		if len(i.Undo) != 2 || calls[srcs[1]] != 1 {
			t.Errorf("%+v: undo %v, calls %v", c, i.Undo, calls)
		}
	}
}
