package job

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestRetryOf: a retry names the first job of its chain, and RetryAll tells
// whether nothing else is left of the jobs before it.
func TestRetryOf(t *testing.T) {
	setup := func(t *testing.T) (*Queue, *brokenFS, Spec) {
		root := t.TempDir()
		a, b, dst := filepath.Join(root, "a.txt"), filepath.Join(root, "b.txt"), filepath.Join(root, "dst")
		write(t, a, "a")
		write(t, b, "b")
		os.Mkdir(dst, 0o755)
		fs := &brokenFS{bad: "a.txt", ops: "copy"}
		return newQueue(t, Config{FS: fs}), fs, Spec{Kind: Copy, Sources: []string{a, b}, Dest: dst}
	}
	check := func(t *testing.T, i Info, of int, all bool) {
		t.Helper()
		if i.RetryOf != of || i.RetryAll != all {
			t.Fatalf("retry of %d, all %v; want %d, %v", i.RetryOf, i.RetryAll, of, all)
		}
	}
	t.Run("twice", func(t *testing.T) {
		q, fs, s := setup(t)
		i := run(t, q, s)
		check(t, i, 0, false)
		id, _ := q.RetryFailed(i.ID) // fails again
		r := wait(t, q, id)
		if len(r.Errors) != 1 {
			t.Fatalf("errors %v", r.Errors)
		}
		check(t, r, i.ID, true)
		check(t, retried(t, q, fs, r), i.ID, true)
	})
	t.Run("not repeatable", func(t *testing.T) {
		q, fs, s := setup(t)
		s.Sources = append(s.Sources, s.Dest) // into itself
		i := run(t, q, s)
		if len(i.Errors) != 2 {
			t.Fatalf("errors %v", i.Errors)
		}
		id, _ := q.RetryFailed(i.ID)
		r := wait(t, q, id)
		check(t, r, i.ID, false)
		check(t, retried(t, q, fs, r), i.ID, false) // the chain remembers it
	})
	t.Run("cancelled", func(t *testing.T) {
		q, fs, s := setup(t)
		s.Sources = []string{s.Sources[0], filepath.Join(filepath.Dir(s.Dest), "d")}
		write(t, filepath.Join(s.Sources[1], "a.txt"), "a") // the second one to fail
		s.AskErrors = true
		id := q.Add(s)
		pending := func(n int) {
			t.Helper()
			for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
				for _, i := range q.Snapshot() {
					if i.ID == id && i.Failure != nil && len(i.Errors) == n {
						return
					}
				}
			}
			t.Fatalf("no question after %d errors", n)
		}
		pending(0)
		q.Answer(id, SkipError)
		pending(1)
		q.Cancel(id)
		i := wait(t, q, id)
		if i.State != Cancelled || len(i.Errors) == 0 {
			t.Fatalf("%v, errors %v", i.State, i.Errors)
		}
		check(t, retried(t, q, fs, i), i.ID, false)
	})
}
