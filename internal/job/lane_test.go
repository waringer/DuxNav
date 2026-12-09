package job

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// orderFS holds every copy until open is closed and records the names of
// the copied files in the order the copies begin.
type orderFS struct {
	gateFS
	mu    sync.Mutex
	order []string
}

func (f *orderFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	f.mu.Lock()
	f.order = append(f.order, filepath.Base(src))
	f.mu.Unlock()
	return f.gateFS.CopyFile(ctx, src, dst, ow, pr)
}

// queuedLane starts job "0" (running, held) and jobs "1".."n" waiting
// behind it on one lane; it returns the queue, the IDs and the gate.
func queuedLane(t *testing.T, n int) (*Queue, []int, *orderFS, string) {
	t.Helper()
	root := t.TempDir()
	dst := filepath.Join(root, "b")
	os.Mkdir(dst, 0o755)
	fsys := &orderFS{gateFS: gateFS{open: make(chan struct{})}}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root)})
	t.Cleanup(func() {
		select {
		case <-fsys.open:
		default:
			close(fsys.open)
		}
	})
	var ids []int
	for k := range n + 1 {
		name := string(rune('0' + k))
		write(t, filepath.Join(root, "a", name), "x")
		ids = append(ids, q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", name)}, Dest: dst}))
		// One after another, so the waiting list is in the order of the IDs.
		deadline := time.Now().Add(5 * time.Second)
		for i := snapshot(q, ids[k]); !(k == 0 && i.State == Running) && !(k > 0 && i.Queued == k); i = snapshot(q, ids[k]) {
			if time.Now().After(deadline) {
				t.Fatalf("job %d: %+v", k, i)
			}
			time.Sleep(2 * time.Millisecond)
		}
	}
	return q, ids, fsys, dst
}

// places returns Info.Queued of ids.
func places(q *Queue, ids []int) []int {
	var p []int
	for _, id := range ids {
		p = append(p, snapshot(q, id).Queued)
	}
	return p
}

func TestMoveQueued(t *testing.T) {
	q, ids, fsys, _ := queuedLane(t, 3)
	if got := places(q, ids); !slices.Equal(got, []int{0, 1, 2, 3}) {
		t.Fatalf("places %v", got)
	}
	// The last one before the first: 3, 1, 2.
	if !q.MoveQueued(ids[3], ids[1]) {
		t.Fatal("not moved")
	}
	if got := places(q, ids); !slices.Equal(got, []int{0, 2, 3, 1}) {
		t.Fatalf("places %v", got)
	}
	// 1 behind its successor 2: 3, 2, 1.
	if !q.MoveQueued(ids[1], ids[2]) {
		t.Fatal("not moved")
	}
	if got := places(q, ids); !slices.Equal(got, []int{0, 3, 2, 1}) {
		t.Fatalf("places %v", got)
	}
	for _, c := range [][2]int{{ids[0], ids[1]}, {ids[1], ids[0]}, {ids[1], 999}, {999, ids[1]}} {
		if q.MoveQueued(c[0], c[1]) {
			t.Fatalf("moved %v", c)
		}
	}
	close(fsys.open)
	for _, id := range ids {
		noErrors(t, wait(t, q, id))
	}
	fsys.mu.Lock()
	defer fsys.mu.Unlock()
	if want := []string{"0", "3", "2", "1"}; !slices.Equal(fsys.order, want) {
		t.Fatalf("ran %v, want %v", fsys.order, want)
	}
}

func TestQueuedCancelled(t *testing.T) {
	q, ids, fsys, _ := queuedLane(t, 3)
	q.Cancel(ids[2])
	if i := wait(t, q, ids[2]); i.State != Cancelled || i.Queued != 0 {
		t.Fatalf("cancelled job %+v", i)
	}
	if got := places(q, []int{ids[1], ids[3]}); !slices.Equal(got, []int{1, 2}) {
		t.Fatalf("places %v", got)
	}
	close(fsys.open)
	noErrors(t, wait(t, q, ids[3]))
	fsys.mu.Lock()
	defer fsys.mu.Unlock()
	if got := strings.Join(fsys.order, ""); got != "013" {
		t.Fatalf("ran %q", got)
	}
}

func TestMoveQueuedOtherLane(t *testing.T) {
	root := t.TempDir()
	fsys := &orderFS{gateFS: gateFS{open: make(chan struct{})}}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root)})
	defer close(fsys.open)
	var ids []int
	// Two lanes (b, c), each with one running and one waiting job. A job
	// enters its lane after its scan, so a later job may overtake an earlier
	// one: add them one after another, as queuedLane does.
	for k, d := range []string{"b", "b", "c", "c"} {
		name := string(rune('0' + k))
		write(t, filepath.Join(root, "a", name), "x")
		os.MkdirAll(filepath.Join(root, d), 0o755)
		ids = append(ids, q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", name)}, Dest: filepath.Join(root, d)}))
		deadline := time.Now().Add(5 * time.Second)
		for i := snapshot(q, ids[k]); !(k%2 == 0 && i.State == Running) && !(k%2 == 1 && i.Queued == 1); i = snapshot(q, ids[k]) {
			if time.Now().After(deadline) {
				t.Fatalf("job %d: %+v, places %v", k, i, places(q, ids))
			}
			time.Sleep(2 * time.Millisecond)
		}
	}
	if q.MoveQueued(ids[1], ids[3]) {
		t.Fatal("moved across lanes")
	}
}

func TestStartNow(t *testing.T) {
	q, ids, fsys, _ := queuedLane(t, 3)
	if !q.StartNow(ids[2]) {
		t.Fatal("not started")
	}
	// It copies while job 0 still holds the lane.
	deadline := time.Now().Add(5 * time.Second)
	for {
		fsys.mu.Lock()
		got := strings.Join(fsys.order, "")
		fsys.mu.Unlock()
		if got == "02" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("copies begun %q, want 02", got)
		}
		time.Sleep(2 * time.Millisecond)
	}
	if i := snapshot(q, ids[2]); i.Lane != "" || i.Queued != 0 || i.State != Running {
		t.Fatalf("started job %+v", i)
	}
	if got := places(q, []int{ids[1], ids[3]}); !slices.Equal(got, []int{1, 2}) {
		t.Fatalf("places %v", got)
	}
	for _, id := range []int{ids[0], ids[2], 999} {
		if q.StartNow(id) {
			t.Fatalf("started %d", id)
		}
	}
	close(fsys.open)
	for _, id := range ids {
		noErrors(t, wait(t, q, id))
	}
	fsys.mu.Lock()
	defer fsys.mu.Unlock()
	if got := strings.Join(fsys.order, ""); got != "0213" {
		t.Fatalf("ran %q", got)
	}
}
