package job

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/vfs/local"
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

// TestCloseWaitsForNewJob: Close waits for a job that Add has listed but
// not started yet (Copilot review 2026-12-19). At level Debug Add writes
// the start to the log in between; the very long Dest makes that take long
// enough for Close to come first.
func TestCloseWaitsForNewJob(t *testing.T) {
	dlog.Flush(time.Second)
	out, level := log.Writer(), dlog.LevelOf()
	log.SetOutput(io.Discard)
	dlog.SetLevel(dlog.Debug)
	t.Cleanup(func() {
		dlog.Flush(5 * time.Second)
		log.SetOutput(out)
		dlog.SetLevel(level)
	})
	dest := strings.Repeat("x", 16<<20)
	for n := range 5 {
		q := New(Config{FS: local.FS{}, Volume: sameVolume})
		added := make(chan int)
		go func() { added <- q.Add(Spec{Kind: Copy, Dest: dest}) }()
		for q.LastID() == 0 {
			runtime.Gosched()
		}
		q.Close(time.Minute) // with -race the job takes seconds for that path; without the wait Close returns at once
		jobs := q.Snapshot()
		<-added
		if len(jobs) != 1 || !jobs[0].State.Finished() {
			q.Wait(5 * time.Second)
			t.Fatalf("round %d: Close returned before the job ended", n)
		}
	}
}
