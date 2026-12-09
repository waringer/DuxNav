package job

import (
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs/local"
)

// keepFS fails removing b.txt while hold is set.
type keepFS struct {
	local.FS
	hold *atomic.Bool
}

func (f keepFS) Remove(p string) error {
	if f.hold.Load() && filepath.Base(p) == "b.txt" {
		return os.ErrPermission
	}
	return f.FS.Remove(p)
}

// A Delete of recycle bin items removes their records too; an item that
// stays (in part) keeps its record, and a retry still removes it.
func TestDeleteBin(t *testing.T) {
	t.Run("records go", func(t *testing.T) {
		_, bin, items := binSetup(t, "dir", "f.txt")
		i := run(t, newQueue(t, Config{}), Spec{Kind: Delete, Sources: []string{items[0].Src, items[1].Src}, Bin: true})
		noErrors(t, i)
		if got := tree(t, bin); len(got) != 0 {
			t.Fatalf("bin %v", got)
		}
	})
	t.Run("without Bin", func(t *testing.T) {
		_, bin, items := binSetup(t, "f.txt")
		noErrors(t, run(t, newQueue(t, Config{}), Spec{Kind: Delete, Sources: []string{items[0].Src}}))
		if got := tree(t, bin); len(got) != 1 || !slices.Contains(got, "$I000001.txt="+items[0].Dst) {
			t.Fatalf("bin %v", got)
		}
	})
	t.Run("kept and retried", func(t *testing.T) {
		_, bin, items := binSetup(t, "dir", "f.txt")
		hold := new(atomic.Bool)
		hold.Store(true)
		q := newQueue(t, Config{FS: keepFS{hold: hold}})
		i := run(t, q, Spec{Kind: Delete, Sources: []string{items[0].Src, items[1].Src}, Bin: true})
		if len(i.Errors) != 1 {
			t.Fatalf("errors %+v", i.Errors)
		}
		// dir (with sub/b.txt) stays with its record; f.txt is gone with its.
		if got := tree(t, bin); !slices.Contains(got, "$I000001="+items[0].Dst) || slices.ContainsFunc(got, func(s string) bool { return filepath.Ext(s) == ".txt" && s[:2] == "$I" }) {
			t.Fatalf("bin %v", got)
		}
		hold.Store(false)
		id, ok := q.RetryFailed(i.ID)
		if !ok {
			t.Fatal("not repeated")
		}
		r := wait(t, q, id)
		noErrors(t, r)
		if !r.Spec.Bin {
			t.Error("retry without Bin")
		}
		if got := tree(t, bin); len(got) != 0 {
			t.Fatalf("bin after retry %v", got)
		}
	})
}
