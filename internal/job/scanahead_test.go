package job

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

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

// TestScanItems: the items taken from the queue have the full paths, the
// source and the volume they belong to, in scan order.
func TestScanItems(t *testing.T) {
	root := t.TempDir()
	a, b, c := filepath.Join(root, "a"), filepath.Join(root, "b"), filepath.Join(root, "c.txt")
	write(t, filepath.Join(a, "1.txt"), "x")
	write(t, filepath.Join(a, "2", "deep", "x.txt"), "xx")
	write(t, filepath.Join(a, "2", "y.txt"), "xxx")
	write(t, filepath.Join(a, "3.txt"), "x")
	write(t, filepath.Join(b, "1.txt"), "x")
	write(t, c, "x")
	want := []string{ // relative to the source
		"a", "a/1.txt", "a/2", "a/2/deep", "a/2/deep/x.txt", "a/2/y.txt", "a/3.txt",
		"b", "b/1.txt", "c.txt",
	}
	// The targets of the sources have other names than the sources.
	dsts := map[string]string{a: filepath.Join(root, "to", "a - Copy"), b: filepath.Join(root, "to", "B2"), c: filepath.Join(root, "to", "d.txt")}

	for _, del := range []bool{false, true} {
		t.Run(fmt.Sprintf("delete=%v", del), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			j := &job{q: &Queue{cfg: Config{FS: local.FS{}}, dirty: make(chan struct{}, 1)}, ctx: ctx}
			var tops []item
			for _, src := range []string{a, b, c} {
				e, err := j.stat(src)
				if err != nil {
					t.Fatal(err)
				}
				top := item{src: src, root: src, e: e, top: true, sv: platform.Volume{ID: "vol " + filepath.Base(src), Kind: platform.VolumeSSD}}
				if !del {
					top.dst = dsts[src]
				}
				tops = append(tops, top)
			}
			q := newItemQueue()
			var kept keeper
			j.scan(tops, q, true, &kept)
			for _, rel := range want {
				it, ok := q.pop(ctx)
				if !ok {
					t.Fatalf("no item for %s", rel)
				}
				src := filepath.Join(root, filepath.FromSlash(rel))
				first, below, _ := strings.Cut(rel, "/")
				top := filepath.Join(root, first)
				dst := ""
				if !del {
					dst = filepath.Join(dsts[top], filepath.FromSlash(below))
				}
				if it.src != src || it.dst != dst || it.root != top || it.top != (below == "") ||
					it.sv.ID != "vol "+first || it.sv.Kind != platform.VolumeSSD || it.e.Name != filepath.Base(src) {
					t.Errorf("%s: %+v", rel, it)
				}
			}
			if it, ok := q.pop(ctx); ok {
				t.Errorf("one more: %+v", it)
			}
			if n, size := j.files.Load(), j.bytes.Load(); n != 6 || size != 9 {
				t.Errorf("counted %d files, %d bytes", n, size)
			}
		})
	}
}

// TestQueuedSize: a queue may hold millions of entries, so what each one
// takes must not grow unnoticed (BenchmarkScanMemory measures the rest).
func TestQueuedSize(t *testing.T) {
	if n := unsafe.Sizeof(queued{}); n > 64 {
		t.Errorf("queued has %d bytes", n)
	}
	if n := unsafe.Sizeof(queueBlock{}); n > 32<<10 {
		t.Errorf("a block has %d bytes", n)
	}
}

func TestItemQueue(t *testing.T) {
	named := func(s string) queued { return queuedTop(item{src: s}) }
	q := newItemQueue()
	pushed, popped := 0, 0
	push := func(n int) {
		for range n {
			q.push(named(fmt.Sprint(pushed)))
			pushed++
		}
	}
	pop := func(n int) {
		t.Helper()
		for range n {
			if it, ok := q.pop(context.Background()); !ok || it.src != fmt.Sprint(popped) {
				t.Fatalf("pop %d: %q %v", popped, it.src, ok)
			}
			popped++
		}
		if q.n != pushed-popped {
			t.Fatalf("%d waiting after %d of %d", q.n, popped, pushed)
		}
	}
	const block = queueBlockLen
	push(3) // drained within a block, then filled past its end
	pop(3)
	push(block + 1)
	pop(block + 1)
	push(block - 1) // drained exactly at the end of a block
	pop(block - 1)
	push(block)
	pop(block)
	if q.first != nil || q.last != nil {
		t.Fatal("a block that was used up is kept")
	}
	push(5*block + 7) // many blocks, more pushed on the way
	pop(3*block + 1)
	blocks := 0
	for b := q.first; b != nil; b = b.next {
		blocks++
	}
	if blocks != 3 {
		t.Fatalf("%d blocks for the %d items left", blocks, q.n)
	}
	if q.first.items[0].in != nil {
		t.Fatal("a taken item is kept")
	}
	push(block)
	q.close()
	pop(pushed - popped) // the rest after close
	if _, ok := q.pop(context.Background()); ok {
		t.Fatal("pop past the end")
	}

	// A waiting pop wakes on push and ends with its context.
	q = newItemQueue()
	got := make(chan string)
	go func() { it, _ := q.pop(context.Background()); got <- it.src }()
	time.Sleep(10 * time.Millisecond)
	q.push(named("late"))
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
