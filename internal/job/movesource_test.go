package job

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// heldFS denies removing files, like those another program holds, until
// fixed is set, and counts how often it did.
type heldFS struct {
	local.FS
	fixed  atomic.Bool
	denied atomic.Int32
}

func (f *heldFS) Remove(path string) error {
	if !f.fixed.Load() && strings.HasSuffix(path, ".txt") {
		f.denied.Add(1)
		return os.ErrPermission
	}
	return f.FS.Remove(path)
}

// waitDenied waits until f denied n removals in all and the steps had the
// time to queue up for their question.
func (f *heldFS) waitDenied(t *testing.T, n int32) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); f.denied.Load() < n; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d removals denied, want %d", f.denied.Load(), n)
		}
	}
	time.Sleep(100 * time.Millisecond)
}

// TestMoveRetryKeepsChangedSource: a source of a move between volumes that
// could not be removed goes with Retry, whether asked about or waiting for
// its question, only while it is what was copied.
func TestMoveRetryKeepsChangedSource(t *testing.T) {
	for _, names := range [][]string{{"1.txt"}, {"1.txt", "2.txt"}} {
		for _, change := range []bool{false, true} {
			name := names[len(names)-1]
			if change {
				name += " changed"
			}
			t.Run(name, func(t *testing.T) {
				root := t.TempDir()
				dest := filepath.Join(root, "b")
				os.MkdirAll(dest, 0o755)
				s := Spec{Kind: Move, Dest: dest, AskErrors: true}
				for _, n := range names {
					src := filepath.Join(root, "a", n)
					write(t, src, "data")
					s.Sources = append(s.Sources, src)
				}
				f := &heldFS{}
				q := newQueue(t, Config{FS: f, Volume: byTop(root),
					Slots: func(platform.VolumeKind) int { return len(names) }})
				id := q.Add(s)
				f.waitDenied(t, int32(len(names)))
				failure(t, q, id)
				if change {
					for _, src := range s.Sources {
						write(t, src, "edited")
					}
				}
				f.fixed.Store(true)
				q.Answer(id, Retry)
				time.Sleep(50 * time.Millisecond) // the question answered goes
				if !change {
					noErrors(t, wait(t, q, id))
				} else {
					for range names { // told once each, with nothing to retry
						if e := failure(t, q, id); !errors.Is(e.Err, errSourceChanged) || e.CanRetry {
							t.Fatalf("asked about %+v", e)
						}
						q.Answer(id, SkipError)
						time.Sleep(50 * time.Millisecond)
					}
					if i := wait(t, q, id); len(i.Errors) != len(names) {
						t.Fatalf("errors %v", i.Errors)
					}
				}
				for k, src := range s.Sources {
					b, err := os.ReadFile(src)
					if change && string(b) != "edited" || !change && !errors.Is(err, os.ErrNotExist) {
						t.Errorf("source %s: %q, %v", src, b, err)
					}
					if b, _ := os.ReadFile(filepath.Join(dest, names[k])); string(b) != "data" {
						t.Errorf("copy of %s: %q", src, b)
					}
				}
			})
		}
	}
}

// TestRetryFailedKeepsChangedSource: "Retry failed" of a move that could
// only not remove a source removes it only while it is what was copied, also
// the second time and for a further name of a file. Changed, the whole move
// can be repeated.
func TestRetryFailedKeepsChangedSource(t *testing.T) {
	for _, c := range []struct {
		name          string
		change, twice bool
		links         bool
	}{
		{name: "unchanged"},
		{name: "changed", change: true},
		{name: "changed after the second", change: true, twice: true},
		{name: "hard links", links: true},
		{name: "hard links changed", links: true, change: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			a, dest := filepath.Join(root, "a"), filepath.Join(root, "b")
			srcs := []string{filepath.Join(a, "x.txt")}
			if c.links {
				srcs = append(srcs, filepath.Join(a, "y.txt"))
				linked(t, srcs[0], "data", srcs[1])
			} else {
				write(t, srcs[0], "data")
			}
			os.MkdirAll(dest, 0o755)
			f := &heldFS{}
			q := newQueue(t, Config{FS: f, Volume: byTop(root)})
			i := run(t, q, Spec{Kind: Move, Sources: srcs, Dest: dest, KeepHardLinks: c.links})
			again := func() {
				t.Helper()
				id, ok := q.RetryFailed(i.ID)
				if !ok {
					t.Fatal("nothing to retry")
				}
				i = wait(t, q, id)
			}
			if c.twice {
				again()
			}
			if len(i.Errors) != len(srcs) {
				t.Fatalf("errors %v", i.Errors)
			}
			if c.change {
				for _, src := range srcs {
					write(t, src, "edited")
				}
			}
			f.fixed.Store(true)
			again()
			if !c.change {
				noErrors(t, i)
				for _, src := range srcs {
					if _, err := os.Stat(src); !errors.Is(err, os.ErrNotExist) {
						t.Errorf("%s is left: %v", src, err)
					}
				}
				return
			}
			if len(i.Errors) != len(srcs) {
				t.Fatalf("errors %v", i.Errors)
			}
			for _, e := range i.Errors { // in any order
				want := Item{e.Path, filepath.Join(dest, filepath.Base(e.Path))}
				if !errors.Is(e.Err, errSourceChanged) || e.Redo == nil || *e.Redo != want {
					t.Errorf("error %v, redo %v, want %v", e, e.Redo, want)
				}
				if b, _ := os.ReadFile(e.Path); string(b) != "edited" {
					t.Errorf("source %s: %q", e.Path, b)
				}
			}
		})
	}
}
