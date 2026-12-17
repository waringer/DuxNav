package job

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// slowRemoveFS deletes files slowly and says when the first one started.
type slowRemoveFS struct {
	local.FS
	started chan struct{}
	once    sync.Once
}

func (f *slowRemoveFS) Remove(p string) error {
	f.once.Do(func() { close(f.started) })
	time.Sleep(5 * time.Millisecond)
	return f.FS.Remove(p)
}

// waitCounted waits until job id has counted all its items.
func waitCounted(t *testing.T, q *Queue, id int) Info {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		i := snapshot(q, id)
		if !i.Scanning || time.Now().After(deadline) {
			return i
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestScanRunsAhead: the totals of a job are known as soon as the tree is
// listed, not only once the work has caught up with the count.
func TestScanRunsAhead(t *testing.T) {
	const n = 600
	root := t.TempDir()
	src := filepath.Join(root, "a")
	for i := range n {
		write(t, filepath.Join(src, fmt.Sprintf("%03d.txt", i)), "x")
	}
	one := func(platform.VolumeKind) int { return 1 }

	t.Run("copy", func(t *testing.T) {
		dst := filepath.Join(root, "b")
		os.Mkdir(dst, 0o755)
		fsys := &slowFS{started: make(chan struct{})}
		q := newQueue(t, Config{FS: fsys, Volume: byTop(root), Slots: one})
		id := q.Add(Spec{Kind: Copy, Sources: []string{src}, Dest: dst})
		<-fsys.started
		i := waitCounted(t, q, id)
		if i.Scanning || i.Files != n || i.Bytes != n || i.FilesDone >= n/2 {
			t.Errorf("counted: scanning %v, %d files, %d bytes, %d done", i.Scanning, i.Files, i.Bytes, i.FilesDone)
		}
		q.Cancel(id)
		if i := wait(t, q, id); i.State != Cancelled || len(i.Errors) != 0 {
			t.Fatalf("after cancel: %v %v", i.State, i.Errors)
		}
	})

	t.Run("delete", func(t *testing.T) {
		fsys := &slowRemoveFS{started: make(chan struct{})}
		q := newQueue(t, Config{FS: fsys, Volume: byTop(root), Slots: one})
		id := q.Add(Spec{Kind: Delete, Sources: []string{src}})
		<-fsys.started
		i := waitCounted(t, q, id)
		if i.Scanning || i.Files != n || i.FilesDone >= n/2 {
			t.Errorf("counted: scanning %v, %d files, %d done", i.Scanning, i.Files, i.FilesDone)
		}
		q.Cancel(id)
		if i := wait(t, q, id); i.State != Cancelled || len(i.Errors) != 0 {
			t.Fatalf("after cancel: %v %v", i.State, i.Errors)
		}
	})
}

func TestItemQueue(t *testing.T) {
	q := newItemQueue()
	for i := range 3000 {
		q.push(item{src: fmt.Sprint(i)})
	}
	for i := range 2000 { // past the compaction point
		if it, ok := q.pop(context.Background()); !ok || it.src != fmt.Sprint(i) {
			t.Fatalf("pop %d: %q %v", i, it.src, ok)
		}
	}
	q.push(item{src: "3000"})
	q.close()
	for i := 2000; i <= 3000; i++ { // the rest after close
		if it, ok := q.pop(context.Background()); !ok || it.src != fmt.Sprint(i) {
			t.Fatalf("pop %d after close: %q %v", i, it.src, ok)
		}
	}
	if _, ok := q.pop(context.Background()); ok {
		t.Fatal("pop past the end")
	}

	// A waiting pop wakes on push and ends with its context.
	q = newItemQueue()
	got := make(chan string)
	go func() { it, _ := q.pop(context.Background()); got <- it.src }()
	time.Sleep(10 * time.Millisecond)
	q.push(item{src: "late"})
	if s := <-got; s != "late" {
		t.Fatalf("woken pop: %q", s)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan bool)
	go func() { _, ok := q.pop(ctx); done <- ok }()
	time.Sleep(10 * time.Millisecond)
	cancel()
	select {
	case ok := <-done:
		if ok {
			t.Fatal("cancelled pop returned an item")
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled pop hangs")
	}
}
