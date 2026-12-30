package job

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// sameVolume puts everything on one SSD; byTop puts each top-level temp
// folder ("a", "b") on its own volume, so moves between them copy.
func sameVolume(string) (platform.Volume, error) {
	return platform.Volume{ID: "v", Kind: platform.VolumeSSD}, nil
}

func byTop(root string) func(string) (platform.Volume, error) {
	return func(p string) (platform.Volume, error) {
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return platform.Volume{}, err
		}
		first, _, _ := strings.Cut(rel, string(filepath.Separator))
		return platform.Volume{ID: first, Kind: platform.VolumeSSD}, nil
	}
}

func newQueue(t *testing.T, cfg Config) *Queue {
	t.Helper()
	if cfg.FS == nil {
		cfg.FS = local.FS{}
	}
	if cfg.Volume == nil {
		cfg.Volume = sameVolume
	}
	before := runtime.NumGoroutine()
	q := New(cfg)
	t.Cleanup(func() {
		q.Close(5 * time.Second)
		// No goroutine of the queue or its jobs may survive (§5).
		deadline := time.Now().Add(2 * time.Second)
		for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if n := runtime.NumGoroutine(); n > before {
			t.Errorf("goroutines: %d before, %d after", before, n)
		}
	})
	return q
}

// run adds s and waits for the job to end.
func run(t *testing.T, q *Queue, s Spec) Info {
	t.Helper()
	id := q.Add(s)
	return wait(t, q, id)
}

func wait(t *testing.T, q *Queue, id int) Info {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for _, i := range q.Snapshot() {
			if i.ID == id && i.State.Finished() {
				return i
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("job %d did not finish\n%s", id, testtemp.Goroutines())
	return Info{}
}

// waitFiles waits until n files of job id are done.
func waitFiles(t *testing.T, q *Queue, id int, n int64) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); snapshot(q, id).FilesDone < n; time.Sleep(2 * time.Millisecond) {
		if time.Now().After(end) {
			i := snapshot(q, id)
			t.Fatalf("%d files done, want %d (%v)", i.FilesDone, n, i.State)
		}
	}
}

func write(t *testing.T, path, data string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// tree lists all entries below dir as "rel" or "rel/" for folders, with
// file contents as "rel=data".
func tree(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			out = append(out, rel+"/")
		} else {
			b, _ := os.ReadFile(p)
			out = append(out, rel+"="+string(b))
		}
		return nil
	})
	slices.Sort(out)
	return out
}

func noErrors(t *testing.T, i Info) {
	t.Helper()
	if len(i.Errors) > 0 {
		t.Fatalf("errors: %v", i.Errors)
	}
	if i.State != Done {
		t.Fatalf("state %v", i.State)
	}
}

func sample(t *testing.T, root string) {
	write(t, filepath.Join(root, "dir", "a.txt"), "a")
	write(t, filepath.Join(root, "dir", "sub", "b.txt"), "b")
	os.MkdirAll(filepath.Join(root, "dir", "empty"), 0o755)
	write(t, filepath.Join(root, "f.txt"), "f")
}

var sampleTree = []string{"dir/", "dir/a.txt=a", "dir/empty/", "dir/sub/", "dir/sub/b.txt=b", "f.txt=f"}

func TestCopyTree(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "a"), filepath.Join(root, "b")
	sample(t, src)
	os.Mkdir(dst, 0o755)
	mt := time.Date(2021, 2, 3, 4, 5, 6, 0, time.UTC)
	os.Chtimes(filepath.Join(src, "dir"), mt, mt)

	var done atomic.Int32
	q := newQueue(t, Config{OnDone: func(Info) { done.Add(1) }})
	i := run(t, q, Spec{Kind: Copy, Sources: []string{filepath.Join(src, "dir"), filepath.Join(src, "f.txt")}, Dest: dst})
	noErrors(t, i)
	if got := tree(t, dst); !slices.Equal(got, sampleTree) {
		t.Fatalf("copy: %v", got)
	}
	if !slices.Equal(tree(t, src), sampleTree) {
		t.Fatal("source changed")
	}
	if i.Files != 3 || i.FilesDone != 3 || i.Bytes != 3 || i.BytesDone != 3 || i.Progress() != 1 {
		t.Fatalf("counters %+v", i)
	}
	if !slices.Equal(i.Results, []string{filepath.Join(dst, "dir"), filepath.Join(dst, "f.txt")}) &&
		!slices.Equal(i.Results, []string{filepath.Join(dst, "f.txt"), filepath.Join(dst, "dir")}) {
		t.Fatalf("results %v", i.Results)
	}
	if fi, _ := os.Stat(filepath.Join(dst, "dir")); !fi.ModTime().Equal(mt) {
		t.Fatalf("folder time %v", fi.ModTime())
	}
	if done.Load() != 1 {
		t.Fatalf("OnDone %d", done.Load())
	}
}

func TestCopySameFolder(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a.txt"), "a")
	os.Mkdir(filepath.Join(root, "d"), 0o755)
	q := newQueue(t, Config{})
	for range 2 {
		noErrors(t, run(t, q, Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a.txt"), filepath.Join(root, "d")}, Dest: root}))
	}
	want := []string{"a - Copy (2).txt=a", "a - Copy.txt=a", "a.txt=a", "d - Copy (2)/", "d - Copy/", "d/"}
	if got := tree(t, root); !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
	// Into itself is refused.
	i := run(t, q, Spec{Kind: Copy, Sources: []string{filepath.Join(root, "d")}, Dest: filepath.Join(root, "d")})
	if len(i.Errors) != 1 || !errors.Is(i.Errors[0].Err, errIntoItself) {
		t.Fatalf("into itself: %v", i.Errors)
	}
}

func TestMoveSameVolume(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "a"), filepath.Join(root, "b")
	sample(t, src)
	// An existing folder of the same name is merged.
	write(t, filepath.Join(dst, "dir", "old.txt"), "o")
	q := newQueue(t, Config{})
	i := run(t, q, Spec{Kind: Move, Sources: []string{filepath.Join(src, "dir"), filepath.Join(src, "f.txt")}, Dest: dst})
	noErrors(t, i)
	want := append([]string{"dir/old.txt=o"}, sampleTree...)
	slices.Sort(want)
	if got := tree(t, dst); !slices.Equal(got, want) {
		t.Fatalf("dst %v", got)
	}
	if got := tree(t, src); len(got) != 0 {
		t.Fatalf("src left %v", got)
	}
}

func TestMoveAcrossVolumes(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "a"), filepath.Join(root, "b")
	sample(t, src)
	write(t, filepath.Join(dst, "f.txt"), "old")
	q := newQueue(t, Config{Volume: byTop(root), Slots: func(platform.VolumeKind) int { return 3 }})
	id := q.Add(Spec{Kind: Move, Sources: []string{filepath.Join(src, "dir"), filepath.Join(src, "f.txt")}, Dest: dst})
	// f.txt exists: the job asks and goes on with everything else.
	c := waitConflict(t, q, id)
	if c.Dst != filepath.Join(dst, "f.txt") || c.DstEntry.Size != 3 {
		t.Fatalf("conflict %+v", c)
	}
	q.Resolve(id, Resolution{Policy: Skip})
	i := wait(t, q, id)
	noErrors(t, i)
	want := []string{"dir/", "dir/a.txt=a", "dir/empty/", "dir/sub/", "dir/sub/b.txt=b", "f.txt=old"}
	if got := tree(t, dst); !slices.Equal(got, want) {
		t.Fatalf("dst %v", got)
	}
	// The skipped file stays, everything moved is gone.
	if got := tree(t, src); !slices.Equal(got, []string{"f.txt=f"}) {
		t.Fatalf("src %v", got)
	}
}

func waitConflict(t *testing.T, q *Queue, id int) Conflict {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, i := range q.Snapshot() {
			if i.ID == id && i.Conflict != nil {
				return *i.Conflict
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("no conflict")
	return Conflict{}
}

func TestConflictPolicies(t *testing.T) {
	old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		policy Policy
		want   []string
	}{
		{Overwrite, []string{"x.txt=new", "y.txt=newer"}},
		{Skip, []string{"x.txt=old", "y.txt=o"}},
		{KeepBoth, []string{"x (2).txt=new", "x.txt=old", "y (2).txt=newer", "y.txt=o"}},
		{IfNewer, []string{"x.txt=new", "y.txt=o"}},      // y's target is newer
		{IfLarger, []string{"x.txt=old", "y.txt=newer"}}, // x's target is as large
	}
	for _, c := range cases {
		t.Run(fmt.Sprint(c.policy), func(t *testing.T) {
			root := t.TempDir()
			src, dst := filepath.Join(root, "a"), filepath.Join(root, "b")
			write(t, filepath.Join(src, "x.txt"), "new")
			write(t, filepath.Join(src, "y.txt"), "newer")
			write(t, filepath.Join(dst, "x.txt"), "old")
			write(t, filepath.Join(dst, "y.txt"), "o")
			os.Chtimes(filepath.Join(dst, "x.txt"), old, old)
			os.Chtimes(filepath.Join(src, "y.txt"), old, old)
			q := newQueue(t, Config{})
			noErrors(t, run(t, q, Spec{Kind: Copy, Sources: []string{filepath.Join(src, "x.txt"), filepath.Join(src, "y.txt")}, Dest: dst, Policy: c.policy}))
			if got := tree(t, dst); !slices.Equal(got, c.want) {
				t.Fatalf("%v", got)
			}
		})
	}
}

func TestAskForAll(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "a"), filepath.Join(root, "b")
	var srcs []string
	for i := range 5 {
		n := fmt.Sprintf("%d.txt", i)
		write(t, filepath.Join(src, n), "new")
		write(t, filepath.Join(dst, n), "old")
		srcs = append(srcs, filepath.Join(src, n))
	}
	q := newQueue(t, Config{})
	id := q.Add(Spec{Kind: Copy, Sources: srcs, Dest: dst})
	waitConflict(t, q, id)
	q.Resolve(id, Resolution{Policy: Overwrite, All: true})
	noErrors(t, wait(t, q, id))
	for _, e := range tree(t, dst) {
		if !strings.HasSuffix(e, "=new") {
			t.Fatalf("%v", tree(t, dst))
		}
	}
}

func TestDelete(t *testing.T) {
	root := t.TempDir()
	sample(t, root)
	os.Chmod(filepath.Join(root, "dir", "a.txt"), 0o444)
	q := newQueue(t, Config{})
	i := run(t, q, Spec{Kind: Delete, Sources: []string{filepath.Join(root, "dir"), filepath.Join(root, "f.txt")}})
	noErrors(t, i)
	if got := tree(t, root); len(got) != 0 {
		t.Fatalf("left %v", got)
	}
	if i.Files != 3 || i.FilesDone != 3 || i.Bytes != 0 {
		t.Fatalf("counters %+v", i)
	}
}

// failFS fails removing and copying certain names.
type failFS struct {
	local.FS
	bad string
}

func (f failFS) Remove(p string) error {
	if filepath.Base(p) == f.bad {
		return os.ErrPermission
	}
	return f.FS.Remove(p)
}

func (f failFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	if filepath.Base(src) == f.bad {
		return os.ErrPermission
	}
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

func TestErrorsAreCollected(t *testing.T) {
	root := t.TempDir()
	sample(t, root)
	q := newQueue(t, Config{FS: failFS{bad: "b.txt"}})
	i := run(t, q, Spec{Kind: Delete, Sources: []string{filepath.Join(root, "dir")}})
	if len(i.Errors) != 1 || !strings.Contains(i.Errors[0].Error(), "Access denied") {
		t.Fatalf("errors %v", i.Errors)
	}
	// Only the folders on the way to the failed file remain.
	if got := tree(t, root); !slices.Equal(got, []string{"dir/", "dir/sub/", "dir/sub/b.txt=b", "f.txt=f"}) {
		t.Fatalf("left %v", got)
	}

	// A failed copy in a move keeps that source.
	src, dst := filepath.Join(root, "a"), filepath.Join(root, "b")
	sample(t, src)
	os.Mkdir(dst, 0o755)
	q2 := newQueue(t, Config{FS: failFS{bad: "b.txt"}, Volume: byTop(root)})
	i = run(t, q2, Spec{Kind: Move, Sources: []string{filepath.Join(src, "dir")}, Dest: dst})
	if len(i.Errors) != 1 {
		t.Fatalf("move errors %v", i.Errors)
	}
	if got := tree(t, src); !slices.Equal(got, []string{"dir/", "dir/sub/", "dir/sub/b.txt=b", "f.txt=f"}) {
		t.Fatalf("move src %v", got)
	}
}

// slowFS makes CopyFile slow and observable.
type slowFS struct {
	local.FS
	active, peak atomic.Int32
	started      chan struct{}
	once         sync.Once
}

func (f *slowFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	n := f.active.Add(1)
	defer f.active.Add(-1)
	for {
		p := f.peak.Load()
		if n <= p || f.peak.CompareAndSwap(p, n) {
			break
		}
	}
	if f.started != nil {
		f.once.Do(func() { close(f.started) })
	}
	for range 20 {
		if pr != nil {
			pr(0, 1)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		time.Sleep(2 * time.Millisecond)
	}
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

func TestLimiter(t *testing.T) {
	root := t.TempDir()
	var srcs []string
	for i := range 12 {
		p := filepath.Join(root, "a", fmt.Sprintf("%d.txt", i))
		write(t, p, "x")
		srcs = append(srcs, p)
	}
	os.Mkdir(filepath.Join(root, "b"), 0o755)
	fsys := &slowFS{}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root), Slots: func(platform.VolumeKind) int { return 3 }})
	noErrors(t, run(t, q, Spec{Kind: Copy, Sources: srcs, Dest: filepath.Join(root, "b")}))
	if p := fsys.peak.Load(); p < 2 || p > 3 {
		t.Fatalf("peak parallelism %d, want 2..3", p)
	}
}

func TestLaneSerializesJobs(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "1.txt"), "1")
	write(t, filepath.Join(root, "a", "2.txt"), "2")
	os.Mkdir(filepath.Join(root, "b"), 0o755)
	fsys := &slowFS{}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root)})
	id1 := q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "1.txt")}, Dest: filepath.Join(root, "b")})
	id2 := q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "2.txt")}, Dest: filepath.Join(root, "b")})
	noErrors(t, wait(t, q, id1))
	noErrors(t, wait(t, q, id2))
	if p := fsys.peak.Load(); p != 1 {
		t.Fatalf("jobs on one target volume ran in parallel (%d)", p)
	}
}

func TestPauseAndCancel(t *testing.T) {
	root := t.TempDir()
	var srcs []string
	for i := range 50 {
		p := filepath.Join(root, "a", fmt.Sprintf("%02d.txt", i))
		write(t, p, "x")
		srcs = append(srcs, p)
	}
	dst := filepath.Join(root, "b")
	os.Mkdir(dst, 0o755)
	fsys := &slowFS{started: make(chan struct{})}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root), Slots: func(platform.VolumeKind) int { return 1 }})
	id := q.Add(Spec{Kind: Copy, Sources: srcs, Dest: dst})
	<-fsys.started
	q.Pause(id)
	for end := time.Now().Add(10 * time.Second); snapshot(q, id).State != Paused; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("state %v", snapshot(q, id).State)
		}
	}
	n := len(tree(t, dst))
	time.Sleep(100 * time.Millisecond)
	if m := len(tree(t, dst)); m > n+1 {
		t.Fatalf("copied on while paused: %d → %d", n, m)
	}
	done := snapshot(q, id).FilesDone
	q.Resume(id)
	waitFiles(t, q, id, done+1)
	q.Cancel(id)
	i := wait(t, q, id)
	if i.State != Cancelled || len(i.Errors) != 0 {
		t.Fatalf("after cancel: %v %v", i.State, i.Errors)
	}
	if m := len(tree(t, dst)); m == 0 || m == 50 {
		t.Fatalf("%d files copied, want some", m)
	}
	// A cancelled paused job ends too.
	id = q.Add(Spec{Kind: Copy, Sources: srcs, Dest: filepath.Join(root, "c")})
	q.Pause(id)
	q.Cancel(id)
	if i := wait(t, q, id); i.State != Cancelled {
		t.Fatalf("paused cancel: %v", i.State)
	}
}

func snapshot(q *Queue, id int) Info {
	for _, i := range q.Snapshot() {
		if i.ID == id {
			return i
		}
	}
	return Info{}
}

func TestMkdirRenameCreate(t *testing.T) {
	root := t.TempDir()
	q := newQueue(t, Config{})
	i := run(t, q, Spec{Kind: Mkdir, Dest: root, Names: []string{"one", filepath.Join("two", "three"), "one", "bad\x01"}})
	if len(i.Errors) != 1 { // "one" twice is no error, it is there
		t.Fatalf("errors %v", i.Errors)
	}
	if !slices.Equal(i.Results, []string{filepath.Join(root, "one"), filepath.Join(root, "two")}) {
		t.Fatalf("results %v", i.Results)
	}
	noErrors(t, run(t, q, Spec{Kind: Rename, Sources: []string{filepath.Join(root, "one")}, Names: []string{"ONE"}}))
	for range 2 {
		noErrors(t, run(t, q, Spec{Kind: Create, Dest: root, Names: []string{"Clipboard.txt"}, Data: []byte("hi")}))
	}
	want := []string{"Clipboard (2).txt=hi", "Clipboard.txt=hi", "ONE/", "two/", "two/three/"}
	if got := tree(t, root); !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
	i = run(t, q, Spec{Kind: Rename, Sources: []string{filepath.Join(root, "ONE")}, Names: []string{"two"}})
	if len(i.Errors) != 1 {
		t.Fatalf("rename onto existing: %v", i.Errors)
	}
}

// TestMkdirExisting: a folder that exists already is what was asked for:
// no error, no undo step (Strg+Z must not remove it), a result once. A file
// of the name, at the end or on the way, is an error.
func TestMkdirExisting(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "a", "b"), 0o755)
	write(t, filepath.Join(root, "f"), "")
	q := newQueue(t, Config{})
	i := run(t, q, Spec{Kind: Mkdir, Dest: root, Names: []string{"a", filepath.Join("a", "b"), filepath.Join("a", "c"), "a", "f", filepath.Join("f", "x")}})
	var failed []string
	for _, e := range i.Errors {
		if !errors.Is(e.Err, fs.ErrExist) {
			t.Fatalf("error %v", e)
		}
		failed = append(failed, filepath.Base(e.Path))
	}
	if !slices.Equal(failed, []string{"f", "f"}) {
		t.Fatalf("errors %v, want the file twice", i.Errors)
	}
	if !slices.Equal(i.Results, []string{filepath.Join(root, "a")}) {
		t.Fatalf("results %v", i.Results)
	}
	if len(i.Undo) != 1 || i.Undo[0].Op != UndoRmdir || i.Undo[0].To != filepath.Join(root, "a", "c") {
		t.Fatalf("undo %+v, want only a\\c", i.Undo)
	}
}

func TestRecycleAndLink(t *testing.T) {
	root := t.TempDir()
	var got []string
	var links [][2]string
	q := newQueue(t, Config{
		Recycle: func(_ context.Context, p []string, _ func(string, string)) error { got = p; return nil },
		Link: func(_ context.Context, lnk, target string) error {
			links = append(links, [2]string{lnk, target})
			return os.WriteFile(lnk, nil, 0o644)
		},
	})
	src := filepath.Join(root, "x.txt")
	noErrors(t, run(t, q, Spec{Kind: Recycle, Sources: []string{src}}))
	if !slices.Equal(got, []string{src}) {
		t.Fatalf("recycle %v", got)
	}
	for range 2 {
		noErrors(t, run(t, q, Spec{Kind: Link, Sources: []string{src}, Dest: root}))
	}
	if len(links) != 2 || filepath.Base(links[1][0]) != "x.txt - Shortcut (2).lnk" || links[0][1] != src {
		t.Fatalf("links %v", links)
	}
}

func TestLargeFileProgress(t *testing.T) {
	root := t.TempDir()
	data := bytes.Repeat([]byte("z"), 5<<20)
	os.Mkdir(filepath.Join(root, "a"), 0o755)
	os.WriteFile(filepath.Join(root, "a", "big.bin"), data, 0o644)
	os.Mkdir(filepath.Join(root, "b"), 0o755)
	var calls atomic.Int32
	q := newQueue(t, Config{OnChange: func() { calls.Add(1) }})
	i := run(t, q, Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "big.bin")}, Dest: filepath.Join(root, "b")})
	noErrors(t, i)
	if i.BytesDone != int64(len(data)) || i.Bytes != int64(len(data)) {
		t.Fatalf("bytes %d/%d", i.BytesDone, i.Bytes)
	}
	for end := time.Now().Add(10 * time.Second); calls.Load() == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("OnChange never called")
		}
	}
}

func TestValidName(t *testing.T) {
	for _, ok := range []string{"a", "a b.txt", ".git", "Ü", "CONSOLE", "nul2", "COM0", "LPT10", "xcon", ".nul", "a.", "a ", " a", "...", " .", " ", "a "} {
		if err := ValidName(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	bad := []string{"", ".", "..", "a/b", "a\x01", " ", " \t"}
	if runtime.GOOS == "windows" {
		bad = append(bad, "a?", `a\b`, "a:",
			"CON", "CON.", "nul", "Nul.txt", "aux.tar.gz", "PRN ", "prn .txt", "COM1", "lpt9.log", "COM²", "conin$")
	}
	for _, b := range bad {
		if ValidName(b) == nil {
			t.Errorf("%q accepted", b)
		}
	}
}

// A no-break space (U+00A0) is a name, no blank, also in a Mkdir job.
func TestNoBreakSpaceName(t *testing.T) {
	root := t.TempDir()
	q := newQueue(t, Config{})
	noErrors(t, run(t, q, Spec{Kind: Mkdir, Dest: root, Names: []string{" "}}))
	if fi, err := os.Stat(filepath.Join(root, " ")); err != nil || !fi.IsDir() {
		t.Fatalf("no folder U+00A0: %v", err)
	}
}

var _ vfs.Writer = (*slowFS)(nil)

func TestMkdirNumbered(t *testing.T) {
	root := t.TempDir()
	q := newQueue(t, Config{})
	for range 3 {
		noErrors(t, run(t, q, Spec{Kind: Mkdir, Dest: root, Names: []string{"New folder"}, Policy: KeepBoth}))
	}
	if got := tree(t, root); !slices.Equal(got, []string{"New folder (2)/", "New folder (3)/", "New folder/"}) {
		t.Fatalf("%v", got)
	}
}

// flakyFS fails copying names in bad until fixed is set.
type flakyFS struct {
	local.FS
	bad   map[string]bool
	fixed atomic.Bool
}

func (f *flakyFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	if f.bad[filepath.Base(src)] && !f.fixed.Load() {
		return os.ErrPermission
	}
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

// failure waits until job id asks about an error.
func failure(t *testing.T, q *Queue, id int) *Failure {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for _, i := range q.Snapshot() {
			if i.ID == id && i.Failure != nil {
				return i.Failure
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("no failure question")
	return nil
}

// answer answers the failure question of job id with a and waits until it is
// gone: until then failure returns it again.
func answer(t *testing.T, q *Queue, id int, a ErrorAction) {
	t.Helper()
	f := failure(t, q, id)
	q.Answer(id, a)
	for end := time.Now().Add(10 * time.Second); snapshot(q, id).Failure == f; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the question answered stays")
		}
	}
}

func TestAskErrors(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "a"), filepath.Join(root, "b")
	for _, n := range []string{"1.txt", "2.txt", "3.txt", "4.txt"} {
		write(t, filepath.Join(src, n), n)
	}
	os.Mkdir(dst, 0o755)
	fsys := &flakyFS{bad: map[string]bool{"1.txt": true, "2.txt": true, "3.txt": true, "4.txt": true}}
	q := newQueue(t, Config{FS: fsys, Slots: func(platform.VolumeKind) int { return 1 }})
	sources := func(names ...string) []string {
		var out []string
		for _, n := range names {
			out = append(out, filepath.Join(src, n))
		}
		return out
	}

	// Retry after the cause is gone succeeds and leaves no error.
	id := q.Add(Spec{Kind: Copy, Sources: sources("1.txt"), Dest: dst, AskErrors: true})
	if f := failure(t, q, id); !f.CanRetry || !strings.Contains(f.Error.Error(), "1.txt") {
		t.Fatalf("failure %+v", f)
	}
	fsys.fixed.Store(true)
	q.Answer(id, Retry)
	if i := wait(t, q, id); len(i.Errors) != 0 || !exists(filepath.Join(dst, "1.txt")) {
		t.Fatalf("after retry: %v", i.Errors)
	}
	fsys.fixed.Store(false)

	// Skip records the error as asked; Skip all asks no more.
	id = q.Add(Spec{Kind: Copy, Sources: sources("2.txt", "3.txt", "4.txt"), Dest: dst, AskErrors: true})
	failure(t, q, id)
	q.Answer(id, SkipError)
	time.Sleep(20 * time.Millisecond)
	failure(t, q, id)
	q.Answer(id, SkipAllErrors)
	i := wait(t, q, id)
	if len(i.Errors) != 3 || !i.Errors[0].Asked || !i.Errors[1].Asked || i.Errors[2].Asked {
		t.Fatalf("errors %+v", i.Errors)
	}

	// Cancelling while asked ends the job without another error.
	id = q.Add(Spec{Kind: Copy, Sources: sources("2.txt"), Dest: dst, AskErrors: true})
	failure(t, q, id)
	q.Cancel(id)
	if i := wait(t, q, id); i.State != Cancelled || len(i.Errors) != 0 {
		t.Fatalf("cancel: %v %v", i.State, i.Errors)
	}
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// gateFS reports half of each file copied and then holds until open is
// closed.
type gateFS struct {
	local.FS
	open chan struct{}
}

func (f *gateFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	pr(500, 1000)
	select {
	case <-f.open:
	case <-ctx.Done():
		return ctx.Err()
	}
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

// List lists by name, as NTFS does: other file systems have their own order,
// and the tests count on which file comes next.
func (f *gateFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	var es []vfs.Entry
	if err := f.FS.List(ctx, dir, func(b []vfs.Entry) { es = append(es, b...) }); err != nil {
		return err
	}
	slices.SortFunc(es, func(a, b vfs.Entry) int { return strings.Compare(a.Name, b.Name) })
	out(es)
	return nil
}

func TestLaneRunningAndFileProgress(t *testing.T) {
	root := t.TempDir()
	big := strings.Repeat("x", 1000)
	write(t, filepath.Join(root, "a", "1.txt"), big)
	write(t, filepath.Join(root, "a", "2.txt"), big)
	dst := filepath.Join(root, "b")
	os.Mkdir(dst, 0o755)
	fsys := &gateFS{open: make(chan struct{})}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root)})
	id1 := q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "1.txt")}, Dest: dst})
	deadline := time.Now().Add(5 * time.Second)
	for snapshot(q, id1).CurrentDone != 500 {
		if time.Now().After(deadline) {
			t.Fatalf("no file progress: %+v", snapshot(q, id1))
		}
		time.Sleep(5 * time.Millisecond)
	}
	id2 := q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "2.txt")}, Dest: dst})
	for snapshot(q, id2).Lane == "" {
		if time.Now().After(deadline) {
			t.Fatal("second job has no lane")
		}
		time.Sleep(5 * time.Millisecond)
	}
	i1, i2 := snapshot(q, id1), snapshot(q, id2)
	if i1.State != Running || i1.Running.IsZero() || i1.CurrentSize != 1000 || filepath.Base(i1.Current) != "1.txt" {
		t.Fatalf("first job: %+v", i1)
	}
	if i2.State != Waiting || !i2.Running.IsZero() || i2.Lane != i1.Lane {
		t.Fatalf("second job: state %v running %v lane %q vs %q", i2.State, i2.Running, i2.Lane, i1.Lane)
	}
	close(fsys.open)
	noErrors(t, wait(t, q, id1))
	if i := wait(t, q, id2); i.Running.IsZero() || i.Running.Before(i1.Running) {
		t.Fatalf("second job running at %v", i.Running)
	}
}

// holdFS holds the copy of files named "big*" until it is cancelled.
type holdFS struct{ local.FS }

func (f *holdFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	if strings.HasPrefix(filepath.Base(src), "big") {
		pr(500, 1000)
		os.WriteFile(dst, []byte("partial"), 0o644) // a provider that keeps it
		<-ctx.Done()
		return ctx.Err()
	}
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

func TestSkip(t *testing.T) {
	for _, move := range []bool{false, true} {
		root := t.TempDir()
		write(t, filepath.Join(root, "a", "big.bin"), strings.Repeat("x", 1000))
		write(t, filepath.Join(root, "a", "small.txt"), "s")
		dst := filepath.Join(root, "b")
		os.Mkdir(dst, 0o755)
		kind := Copy
		if move {
			kind = Move
		}
		// Different source and target volumes, so a move copies.
		vol := func(p string) (platform.Volume, error) {
			return platform.Volume{ID: filepath.Base(filepath.Dir(p + `\x`)), Kind: platform.VolumeSSD}, nil
		}
		_ = vol
		q := newQueue(t, Config{FS: &holdFS{}, Volume: byTop(root), Slots: func(platform.VolumeKind) int { return 1 }})
		id := q.Add(Spec{Kind: kind, Sources: []string{filepath.Join(root, "a", "big.bin"), filepath.Join(root, "a", "small.txt")}, Dest: dst})
		deadline := time.Now().Add(5 * time.Second)
		for snapshot(q, id).CurrentDone != 500 {
			if time.Now().After(deadline) {
				t.Fatal("big file not started")
			}
			time.Sleep(5 * time.Millisecond)
		}
		q.Skip(id)
		i := wait(t, q, id)
		noErrors(t, i)
		if i.State != Done || i.FilesDone != 2 {
			t.Fatalf("move %v: state %v, %d files done", move, i.State, i.FilesDone)
		}
		if exists(filepath.Join(dst, "big.bin")) {
			t.Fatalf("move %v: partial target kept", move)
		}
		if !exists(filepath.Join(dst, "small.txt")) {
			t.Fatalf("move %v: rest of the job not done", move)
		}
		if !exists(filepath.Join(root, "a", "big.bin")) {
			t.Fatalf("move %v: skipped source removed", move)
		}
	}
}

func TestHistoryRing(t *testing.T) {
	j := &job{}
	t0 := time.Now()
	const n = HistoryMax + 250
	for s := range n {
		j.rate = float64(s)
		j.sample(t0.Add(time.Duration(s) * HistoryStep))
	}
	h := j.historyCopy()
	if len(h) != HistoryMax {
		t.Fatalf("%d values, want %d", len(h), HistoryMax)
	}
	// The oldest values rotated out; the rest is in order, one per step.
	for k, v := range h {
		if want := float32(n - HistoryMax + k); v != want {
			t.Fatalf("value %d = %v, want %v", k, v, want)
		}
	}
	// Before the next step nothing is added.
	j.sample(j.histAt.Add(-time.Millisecond))
	if got := j.historyCopy(); got[len(got)-1] != float32(n-1) {
		t.Fatal("sampled before the step")
	}
}

func TestForget(t *testing.T) {
	root := t.TempDir()
	q := newQueue(t, Config{})
	done := run(t, q, Spec{Kind: Mkdir, Dest: root, Names: []string{"a"}})
	block := make(chan struct{})
	q2 := newQueue(t, Config{Recycle: func(ctx context.Context, _ []string, _ func(string, string)) error {
		select {
		case <-block:
		case <-ctx.Done():
		}
		return nil
	}})
	write(t, filepath.Join(root, "x.txt"), "x")
	busy := q2.Add(Spec{Kind: Recycle, Sources: []string{filepath.Join(root, "x.txt")}})

	q.Forget(done.ID)
	if n := len(q.Snapshot()); n != 0 {
		t.Fatalf("%d jobs after forgetting the finished one", n)
	}
	q2.Forget(busy) // unfinished: stays
	if n := len(q2.Snapshot()); n != 1 {
		t.Fatalf("%d jobs, the unfinished one was forgotten", n)
	}
	close(block)
	wait(t, q2, busy)
}

func TestErrorMessage(t *testing.T) {
	e := Error{Path: `C:\a\x.txt`, Err: &fs.PathError{Op: "open", Path: `C:\a\x.txt`, Err: errors.New("in use")}}
	if m := e.Reason().Error(); m != "in use" {
		t.Errorf("message %q repeats the path", m)
	}
	if m := (Error{Path: "x", Err: fs.ErrPermission}).Reason().Error(); m != "Access denied" {
		t.Errorf("message %q", m)
	}
}

// pauseFS holds the copy of files named "big*" until go is closed, then
// reports progress (where a paused job waits) and copies.
type pauseFS struct {
	local.FS
	started, proceed chan struct{}
}

func (f *pauseFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	if strings.HasPrefix(filepath.Base(src), "big") {
		close(f.started)
		select {
		case <-f.proceed:
		case <-ctx.Done():
			return ctx.Err()
		}
		pr(500, 1000)
	}
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

// A job paused within a file gives its slots back: another job on the
// same one-slot volume runs meanwhile.
func TestPausedJobFreesSlot(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "big.bin"), strings.Repeat("x", 1000))
	write(t, filepath.Join(root, "a", "other.txt"), "o")
	dst := filepath.Join(root, "b")
	os.Mkdir(dst, 0o755)
	fsys := &pauseFS{started: make(chan struct{}), proceed: make(chan struct{})}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root), Slots: func(platform.VolumeKind) int { return 1 }})
	a := q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "big.bin")}, Dest: dst})
	<-fsys.started
	q.Pause(a)
	close(fsys.proceed)
	b := q.Add(Spec{Kind: Delete, Sources: []string{filepath.Join(root, "a", "other.txt")}})
	deadline := time.Now().Add(3 * time.Second)
	for !snapshot(q, b).State.Finished() {
		if time.Now().After(deadline) {
			q.Cancel(b)
			q.Cancel(a)
			t.Fatal("a paused job blocks the volume")
		}
		time.Sleep(5 * time.Millisecond)
	}
	noErrors(t, snapshot(q, b))
	if exists(filepath.Join(root, "a", "other.txt")) {
		t.Fatal("not deleted")
	}
	if st := snapshot(q, a).State; st != Paused {
		t.Fatalf("first job %v", st)
	}
	q.Resume(a)
	noErrors(t, wait(t, q, a))
	if !exists(filepath.Join(dst, "big.bin")) {
		t.Fatal("not copied after resume")
	}
}

// A job waiting for the slot of a volume reports DriveBusy; a job started
// with StartNow takes no slots and runs past the one holding them.
func TestDriveBusyAndStartNow(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "big.bin"), strings.Repeat("x", 1000))
	write(t, filepath.Join(root, "a", "1.txt"), "1")
	write(t, filepath.Join(root, "a", "2.txt"), "2")
	for _, d := range []string{"b", "c"} {
		os.Mkdir(filepath.Join(root, d), 0o755)
	}
	fsys := &pauseFS{started: make(chan struct{}), proceed: make(chan struct{})}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root), Slots: func(platform.VolumeKind) int { return 1 }})
	a := q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "big.bin")}, Dest: filepath.Join(root, "b")})
	<-fsys.started

	// Another target, the same source volume: it waits for the slot of "a".
	other := q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "1.txt")}, Dest: filepath.Join(root, "c")})
	deadline := time.Now().Add(3 * time.Second)
	for !snapshot(q, other).DriveBusy {
		if time.Now().After(deadline) {
			t.Fatalf("no DriveBusy: %+v", snapshot(q, other))
		}
		time.Sleep(5 * time.Millisecond)
	}
	if snapshot(q, a).DriveBusy {
		t.Fatal("the job holding the slot is not waiting")
	}

	// The same target: queued on the lane, then started at once.
	now := q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "2.txt")}, Dest: filepath.Join(root, "b")})
	for snapshot(q, now).Queued == 0 {
		if time.Now().After(deadline) {
			t.Fatal("not queued on the lane")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !q.StartNow(now) {
		t.Fatal("StartNow")
	}
	for !snapshot(q, now).State.Finished() {
		if time.Now().After(deadline) {
			close(fsys.proceed)
			t.Fatal("a job started now waits for the slot")
		}
		time.Sleep(5 * time.Millisecond)
	}
	noErrors(t, snapshot(q, now))

	close(fsys.proceed)
	noErrors(t, wait(t, q, a))
	i := wait(t, q, other)
	noErrors(t, i)
	if i.DriveBusy {
		t.Fatal("DriveBusy after the end")
	}
}

// slowCancelFS gives up a cancelled copy only once release is closed, like
// a slow drive that still writes out the part copied so far.
type slowCancelFS struct {
	local.FS
	started, release chan struct{}
}

func (f *slowCancelFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	pr(500, 1000)
	close(f.started)
	<-ctx.Done()
	<-f.release
	return ctx.Err()
}

// A cancelled job that has not ended yet reports Cancelling at once.
func TestCancelling(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "big.bin"), strings.Repeat("x", 1000))
	os.Mkdir(filepath.Join(root, "b"), 0o755)
	fsys := &slowCancelFS{started: make(chan struct{}), release: make(chan struct{})}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root)})
	id := q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "big.bin")}, Dest: filepath.Join(root, "b")})
	<-fsys.started
	if snapshot(q, id).Cancelling {
		t.Fatal("cancelling before Cancel")
	}
	q.Cancel(id)
	if i := snapshot(q, id); !i.Cancelling || i.State.Finished() {
		t.Fatalf("after Cancel: cancelling %v, state %v", i.Cancelling, i.State)
	}
	close(fsys.release)
	if i := wait(t, q, id); i.State != Cancelled || i.Cancelling {
		t.Fatalf("ended: %v, cancelling %v", i.State, i.Cancelling)
	}
}

// Declining the system's question (delete permanently?) is no error: the
// paths stay, nothing is asked again one by one.
func TestRecycleDeclined(t *testing.T) {
	root := t.TempDir()
	var calls atomic.Int32
	q := newQueue(t, Config{Recycle: func(_ context.Context, ps []string, done func(string, string)) error {
		calls.Add(1)
		done(ps[0], "") // the first went, the rest was declined
		return ErrDeclined
	}})
	var srcs []string
	for _, n := range []string{"a", "b", "c"} {
		p := filepath.Join(root, n)
		write(t, p, n)
		srcs = append(srcs, p)
	}
	i := run(t, q, Spec{Kind: Recycle, Sources: srcs})
	noErrors(t, i)
	if n := calls.Load(); n != 1 || i.State != Done || i.FilesDone != 3 {
		t.Fatalf("%d calls, state %v, %d of %d done", n, i.State, i.FilesDone, i.Files)
	}
}

// A cancelled recycle job ends as cancelled, without errors.
func TestRecycleCancel(t *testing.T) {
	root := t.TempDir()
	started := make(chan struct{})
	q := newQueue(t, Config{Recycle: func(ctx context.Context, _ []string, _ func(string, string)) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}})
	write(t, filepath.Join(root, "x"), "x")
	id := q.Add(Spec{Kind: Recycle, Sources: []string{filepath.Join(root, "x")}})
	<-started
	q.Cancel(id)
	if i := wait(t, q, id); i.State != Cancelled || len(i.Errors) != 0 {
		t.Fatalf("state %v, errors %v", i.State, i.Errors)
	}
}

// panicFS panics while copying or removing files named "boom*".
type panicFS struct{ local.FS }

func (f panicFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	if strings.HasPrefix(filepath.Base(src), "boom") {
		panic("copy " + src)
	}
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

func (f panicFS) Remove(p string) error {
	if strings.HasPrefix(filepath.Base(p), "boom") {
		panic("remove " + p)
	}
	return f.FS.Remove(p)
}

// A panic ends its job with an error, not the program; the slots it held
// are free again for the next job on the volume.
func TestPanicEndsOnlyItsJob(t *testing.T) {
	root := t.TempDir()
	for _, n := range []string{"boom.txt", "ok1.txt", "ok2.txt"} {
		write(t, filepath.Join(root, "a", n), n)
	}
	os.Mkdir(filepath.Join(root, "b"), 0o755)
	q := newQueue(t, Config{FS: panicFS{}, Volume: byTop(root), Slots: func(platform.VolumeKind) int { return 1 }})
	for _, kind := range []Kind{Copy, Delete} {
		s := Spec{Kind: kind, Sources: []string{filepath.Join(root, "a", "boom.txt")}}
		if kind == Copy {
			s.Dest = filepath.Join(root, "b")
		}
		i := run(t, q, s)
		if i.State != Cancelled || len(i.Errors) != 1 || !strings.Contains(i.Errors[0].Err.Error(), "internal error") {
			t.Fatalf("%v: state %v, errors %v", kind, i.State, i.Errors)
		}
	}
	// The volumes are free: a job on them runs through.
	noErrors(t, run(t, q, Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "ok1.txt")}, Dest: filepath.Join(root, "b")}))
	noErrors(t, run(t, q, Spec{Kind: Delete, Sources: []string{filepath.Join(root, "a", "ok2.txt")}}))
}

// renameFS records removals and makes renames into folders named "far*"
// fail as if the target lay on another volume.
type renameFS struct {
	local.FS
	mu      sync.Mutex
	removed []string
}

type crossErr struct{}

func (crossErr) Error() string        { return "other volume" }
func (crossErr) Is(target error) bool { return target == vfs.ErrCrossVolume }

func far(p string) bool { return strings.HasPrefix(filepath.Base(filepath.Dir(p)), "far") }

func (f *renameFS) Rename(from, to string) error {
	if far(to) {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: crossErr{}}
	}
	return f.FS.Rename(from, to)
}

func (f *renameFS) RenameReplace(from, to string) error {
	if far(to) {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: crossErr{}}
	}
	return f.FS.RenameReplace(from, to)
}

func (f *renameFS) Remove(p string) error {
	f.mu.Lock()
	f.removed = append(f.removed, p)
	f.mu.Unlock()
	return f.FS.Remove(p)
}

// Moving onto a file replaces it in one step, without deleting it first.
func TestMoveReplacesInOneStep(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "x.txt"), "new")
	write(t, filepath.Join(root, "b", "x.txt"), "old")
	os.Chmod(filepath.Join(root, "b", "x.txt"), 0o444) // read-only
	fsys := &renameFS{}
	q := newQueue(t, Config{FS: fsys})
	noErrors(t, run(t, q, Spec{Kind: Move, Sources: []string{filepath.Join(root, "a", "x.txt")}, Dest: filepath.Join(root, "b"), Policy: Overwrite}))
	if got := tree(t, filepath.Join(root, "b")); !slices.Equal(got, []string{"x.txt=new"}) {
		t.Fatalf("b: %v", got)
	}
	if len(fsys.removed) != 0 {
		t.Fatalf("removed %v", fsys.removed)
	}
}

// A move whose target lies on another volume after all (behind a
// junction) copies and removes the source instead of failing; inside a
// merged folder too.
func TestMoveCrossVolumeFallsBackToCopy(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "x.txt"), "x")
	write(t, filepath.Join(root, "a", "dir", "far", "y.txt"), "y")
	os.MkdirAll(filepath.Join(root, "far"), 0o755)
	write(t, filepath.Join(root, "b", "dir", "far", "old.txt"), "o")
	q := newQueue(t, Config{FS: &renameFS{}})

	i := run(t, q, Spec{Kind: Move, Sources: []string{filepath.Join(root, "a", "x.txt")}, Dest: filepath.Join(root, "far")})
	noErrors(t, i)
	if got := tree(t, filepath.Join(root, "far")); !slices.Equal(got, []string{"x.txt=x"}) || exists(filepath.Join(root, "a", "x.txt")) {
		t.Fatalf("far: %v, source left %v", got, exists(filepath.Join(root, "a", "x.txt")))
	}
	if i.FilesDone != i.Files || i.Files != 1 {
		t.Fatalf("%d of %d files", i.FilesDone, i.Files)
	}

	// "dir" merges into b\dir; its child "far\y.txt" crosses.
	noErrors(t, run(t, q, Spec{Kind: Move, Sources: []string{filepath.Join(root, "a", "dir")}, Dest: filepath.Join(root, "b")}))
	if got := tree(t, filepath.Join(root, "b", "dir", "far")); !slices.Equal(got, []string{"old.txt=o", "y.txt=y"}) {
		t.Fatalf("merged: %v", got)
	}
	if exists(filepath.Join(root, "a", "dir", "far", "y.txt")) {
		t.Fatal("source of the crossing entry left")
	}
}

// TestStagedRemovedWithLastJob: a staging folder stays while a job in the
// queue uses it and goes with the last one, or when the queue closes.
func TestStagedRemovedWithLastJob(t *testing.T) {
	root := t.TempDir()
	staged := filepath.Join(root, "staged")
	src := filepath.Join(staged, "0", "a.txt")
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "dest")
	if err := os.Mkdir(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	gone := func() bool {
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(staged); os.IsNotExist(err) {
				return true
			}
			time.Sleep(5 * time.Millisecond)
		}
		return false
	}

	q := newQueue(t, Config{})
	a := run(t, q, Spec{Kind: Copy, Sources: []string{src}, Dest: dest, Staged: staged})
	noErrors(t, a)
	b := run(t, q, Spec{Kind: Copy, Sources: []string{src}, Dest: dest, Policy: Overwrite, Staged: staged})
	noErrors(t, b)
	q.Forget(a.ID)
	if gone() {
		t.Fatal("staging folder removed while a job uses it")
	}
	q.Forget(b.ID)
	if !gone() {
		t.Fatal("staging folder stays after the last job")
	}
	if got, err := os.ReadFile(filepath.Join(dest, "a.txt")); err != nil || string(got) != "a" {
		t.Fatalf("copied %q, %v", got, err)
	}

	// Close removes the folders of the jobs still kept.
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, q, Spec{Kind: Copy, Sources: []string{src}, Dest: dest, Policy: Overwrite, Staged: staged})
	q.Close(5 * time.Second)
	if _, err := os.Stat(staged); !os.IsNotExist(err) {
		t.Fatalf("staging folder stays after Close: %v", err)
	}
}

// stubbornFS reports half of each file copied and then holds until open is
// closed, also after the job was cancelled.
type stubbornFS struct {
	local.FS
	open chan struct{}
}

func (f *stubbornFS) CopyFile(ctx context.Context, src, dst string, ow bool, pr func(int64, int64)) error {
	pr(500, 1000)
	<-f.open
	return f.FS.CopyFile(ctx, src, dst, ow, pr)
}

// TestCloseKeepsStagedWhileRunning: a job still running when Close gives
// up waiting keeps its staging folder; stage.Sweep removes it on the next
// start.
func TestCloseKeepsStagedWhileRunning(t *testing.T) {
	root := t.TempDir()
	staged := filepath.Join(root, "staged")
	src := filepath.Join(staged, "0", "a.txt")
	write(t, src, strings.Repeat("x", 1000))
	dest := filepath.Join(root, "dest")
	if err := os.Mkdir(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	fsys := &stubbornFS{open: make(chan struct{})}
	q := newQueue(t, Config{FS: fsys})
	id := q.Add(Spec{Kind: Copy, Sources: []string{src}, Dest: dest, Staged: staged})
	deadline := time.Now().Add(5 * time.Second)
	for snapshot(q, id).CurrentDone != 500 {
		if time.Now().After(deadline) {
			close(fsys.open)
			t.Fatalf("job not running: %+v", snapshot(q, id))
		}
		time.Sleep(5 * time.Millisecond)
	}
	q.Close(50 * time.Millisecond)
	_, err := os.Stat(src)
	close(fsys.open)
	if !q.Wait(5 * time.Second) {
		t.Fatal("job does not end")
	}
	if err != nil {
		t.Fatalf("staging folder removed while its job runs: %v", err)
	}
}

// TestMoveRemovesOrigins: a staged move removes the original of each
// source it moved completely; a skipped source keeps its original.
func TestMoveRemovesOrigins(t *testing.T) {
	root := t.TempDir()
	mk := func(p, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	orig := []string{filepath.Join(root, "orig", "a.txt"), filepath.Join(root, "orig", "b.txt")}
	staged := []string{filepath.Join(root, "staged", "0", "a.txt"), filepath.Join(root, "staged", "1", "b.txt")}
	for i := range orig {
		mk(orig[i], "o")
		mk(staged[i], "s")
	}
	dest := filepath.Join(root, "dest")
	mk(filepath.Join(dest, "b.txt"), "old") // b is skipped

	q := newQueue(t, Config{})
	noErrors(t, run(t, q, Spec{Kind: Move, Sources: staged, Dest: dest, Policy: Skip,
		Staged: filepath.Join(root, "staged"), Origins: orig, OriginMarks: originMarks(t, orig...)}))
	if exists(orig[0]) {
		t.Error("original of the moved source stays")
	}
	if !exists(orig[1]) {
		t.Error("original of the skipped source removed")
	}
	if got, _ := os.ReadFile(filepath.Join(dest, "a.txt")); string(got) != "s" {
		t.Errorf("moved %q", got)
	}
}

// Sources of several folders with the same name meet in one target (search
// hits): the later ones ask like any existing target, also with the copies
// running in parallel (M9c2e finding).
func TestConflictBetweenSources(t *testing.T) {
	for _, c := range []struct {
		name  string
		kind  Kind
		cross bool // a move across volumes copies
	}{{"copy", Copy, false}, {"move", Move, false}, {"move across", Move, true}} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			dst := filepath.Join(root, "dst")
			os.MkdirAll(dst, 0o755)
			var srcs []string
			for i := range 4 {
				p := filepath.Join(root, fmt.Sprint(i), "x.txt")
				write(t, p, fmt.Sprint(i))
				srcs = append(srcs, p)
			}
			cfg := Config{}
			if c.cross {
				cfg.Volume = byTop(root)
			}
			q := newQueue(t, cfg)
			id := q.Add(Spec{Kind: c.kind, Sources: srcs, Dest: dst})
			waitConflict(t, q, id)
			q.Resolve(id, Resolution{Policy: KeepBoth, All: true})
			noErrors(t, wait(t, q, id))
			got := tree(t, dst)
			if len(got) != 4 {
				t.Fatalf("%v", got)
			}
		})
	}
}

// TestPausedWaiting: a job paused while it waits for its lane says so, holds
// once it is its turn and copies after Resume.
func TestPausedWaiting(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "1.txt"), "x")
	write(t, filepath.Join(root, "a", "2.txt"), "x")
	dst := filepath.Join(root, "b")
	os.Mkdir(dst, 0o755)
	fsys := &gateFS{open: make(chan struct{})}
	q := newQueue(t, Config{FS: fsys, Volume: byTop(root)})
	until := func(what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("no " + what)
			}
		}
	}
	id1 := q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "1.txt")}, Dest: dst})
	until("first copy", func() bool { return snapshot(q, id1).CurrentDone == 500 })
	id2 := q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "2.txt")}, Dest: dst})
	until("second job in the queue", func() bool { return snapshot(q, id2).Queued == 1 })

	q.Pause(id1)
	if i := snapshot(q, id1); !i.Paused || i.State != Paused {
		t.Errorf("running: paused %v, state %v", i.Paused, i.State)
	}
	q.Resume(id1)
	if i := snapshot(q, id1); i.Paused || i.State != Running {
		t.Errorf("resumed: paused %v, state %v", i.Paused, i.State)
	}
	q.Pause(id2)
	if i := snapshot(q, id2); !i.Paused || i.State != Waiting {
		t.Errorf("waiting: paused %v, state %v", i.Paused, i.State)
	}
	close(fsys.open)
	noErrors(t, wait(t, q, id1))
	until("turn of the second job", func() bool { return snapshot(q, id2).State == Paused })
	time.Sleep(50 * time.Millisecond)
	if i := snapshot(q, id2); i.FilesDone != 0 {
		t.Errorf("copied while paused: %+v", i)
	}
	q.Resume(id2)
	if i := wait(t, q, id2); i.Paused || i.FilesDone != 1 {
		t.Errorf("after Resume: paused %v, %d files", i.Paused, i.FilesDone)
	}
	id := q.Add(Spec{Kind: Copy, Sources: []string{filepath.Join(root, "a", "1.txt")}, Dest: filepath.Join(root, "c")})
	q.Pause(id)
	q.Cancel(id)
	if i := wait(t, q, id); i.Paused {
		t.Error("a cancelled job is still paused")
	}
}
