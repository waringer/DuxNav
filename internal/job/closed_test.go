package job

import (
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

// After Close no job starts: Add returns 0 and RetryFailed false (Copilot
// review 2026-12-17).
func TestAddAfterClose(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src", "a.txt")
	dst := filepath.Join(dir, "dst")
	write(t, src, "a")
	os.MkdirAll(dst, 0o755)
	keep := filepath.Join(dir, "keep", "b.txt")
	write(t, keep, "b")

	hold := new(atomic.Bool)
	hold.Store(true)
	q := newQueue(t, Config{FS: keepFS{hold: hold}})
	failed := run(t, q, Spec{Kind: Delete, Sources: []string{keep}})
	if len(failed.Errors) != 1 {
		t.Fatalf("errors %+v", failed.Errors)
	}
	hold.Store(false)

	q.Close(5 * time.Second)
	if id := q.Add(Spec{Kind: Copy, Sources: []string{src}, Dest: dst}); id != 0 {
		t.Errorf("Add after Close: id %d", id)
	}
	if id, ok := q.RetryFailed(failed.ID); ok || id != 0 {
		t.Errorf("RetryFailed after Close: %d %v", id, ok)
	}
	if !q.Wait(time.Second) {
		t.Error("a job runs after Close")
	}
	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(dst, "a.txt")); err == nil {
		t.Error("copied after Close")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("retried after Close: %v", err)
	}
	ids := []int{}
	for _, i := range q.Snapshot() {
		ids = append(ids, i.ID)
	}
	if !slices.Equal(ids, []int{failed.ID}) {
		t.Errorf("jobs %v, want only %d", ids, failed.ID)
	}
}
