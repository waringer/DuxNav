package app

import (
	"context"
	"io/fs"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// hangFS lists and probes folders; the calls for places starting with one of
// hang wait until let go, whatever their context says, as Windows does for a
// drive that does not answer. Each folder has the subfolder "sub".
type hangFS struct {
	sizeFS
	mu      sync.Mutex
	hang    map[string]chan struct{} // by the start of the path
	calls   map[string]int           // by path
	running map[string]int
	most    int // calls for one path at once
}

func newHangFS(t *testing.T, places ...string) *hangFS {
	f := &hangFS{hang: map[string]chan struct{}{}, calls: map[string]int{}, running: map[string]int{}}
	for _, p := range places {
		f.hang[p] = make(chan struct{})
	}
	t.Cleanup(f.releaseAll)
	return f
}

func (f *hangFS) releaseAll() {
	f.mu.Lock()
	places := slices.Collect(maps.Keys(f.hang))
	f.mu.Unlock()
	for _, p := range places {
		f.release(p)
	}
}

func (f *hangFS) release(place string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ch := f.hang[place]; ch != nil {
		close(ch)
		delete(f.hang, place)
	}
}

func (f *hangFS) call(path string) {
	f.mu.Lock()
	f.calls[path]++
	f.running[path]++
	f.most = max(f.most, f.running[path])
	var ch chan struct{}
	for p, c := range f.hang {
		if strings.HasPrefix(path, p) {
			ch = c
		}
	}
	f.mu.Unlock()
	if ch != nil {
		<-ch
	}
	f.mu.Lock()
	f.running[path]--
	f.mu.Unlock()
}

// count is the number of calls so far for places starting with place.
func (f *hangFS) count(place string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for p, c := range f.calls {
		if strings.HasPrefix(p, place) {
			n += c
		}
	}
	return n
}

func (f *hangFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	f.call(dir)
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.HasSuffix(dir, "gone") {
		return fs.ErrNotExist
	}
	if !strings.HasSuffix(dir, "sub") {
		out([]vfs.Entry{dirE("sub"), fileE("f", 3)})
	}
	return nil
}

func (f *hangFS) HasSubdirs(_ context.Context, dir string) (bool, error) {
	f.call(dir)
	return true, nil
}

func needVolumes(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("volumes")
	}
}

// Folder sizes on a drive that does not answer hold up only those on it,
// two at a time; cancelled ones do not pile up behind them.
func TestDirSizesHangingDrive(t *testing.T) {
	needVolumes(t)
	f := newHangFS(t, `N:\`)
	h := newSizeHarness(f)
	var slow []string
	for i := range 5 {
		slow = append(slow, `N:\`+strconv.Itoa(i))
		h.s.Request(slow[i])
	}
	h.wait(t, "the slow drive to hang", func() bool { return f.count(`N:\`) == sizeWorkers })
	for i := range 3 {
		h.s.Request(`C:\` + strconv.Itoa(i))
	}
	for i := range 3 {
		h.wait(t, "the local drive", h.done(`C:\`+strconv.Itoa(i)))
	}
	if n := f.count(`N:\`); n != sizeWorkers {
		t.Fatalf("%d walks on the slow drive, want %d", n, sizeWorkers)
	}
	for range 20 {
		h.s.Cancel(slow)
		h.s.Request(slow[4])
		h.s.Update()
	}
	h.s.mu.Lock()
	waiting := len(h.s.queue)
	h.s.mu.Unlock()
	if waiting != 1 {
		t.Fatalf("%d wait on the slow drive, want 1", waiting)
	}
	f.release(`N:\`)
	h.wait(t, "the slow drive", h.done(slow[4]))
	h.wait(t, "the end", h.s.Idle)
	if _, ok := h.s.Get(slow[0]); ok {
		t.Fatal("a cancelled one was computed")
	}
}

// hangTree is a tree with the favorite path on f.
func hangTree(t *testing.T, f *hangFS, path string) (*Tree, *Node, func(string, func() bool)) {
	t.Helper()
	tr, wait := newTestTree(t, []string{GroupFavorites}, nil)
	tr.fs = f
	old := isNetworkPath
	isNetworkPath = func(string) bool { return false }
	t.Cleanup(func() { // once nothing runs that asks it
		f.releaseAll()
		var busy func(ns []*Node) bool
		busy = func(ns []*Node) bool {
			return slices.ContainsFunc(ns, func(n *Node) bool {
				return n.listing != nil || n.probing != nil || busy(n.Children)
			})
		}
		wait("the end", func() bool { return !busy(tr.Groups) })
		isNetworkPath = old
	})
	tr.SetFavorites([]Favorite{{Name: "a", Path: path}})
	return tr, tr.Group(GroupFavorites).Children[0], wait
}

// Reloading a node whose listing hangs starts no further one; once it ends
// the node is listed once more.
func TestTreeReloadHanging(t *testing.T) {
	a := filepath.Join(string(filepath.Separator), "a")
	f := newHangFS(t)
	tr, n, wait := hangTree(t, f, a)
	wait("probe", func() bool { return n.Sub == SubYes })
	f.mu.Lock()
	f.hang[a] = make(chan struct{})
	f.mu.Unlock()
	before := f.count(a)
	tr.Expand(n)
	wait("the listing", func() bool { return f.count(a) == before+1 })
	for range 10 {
		tr.Reload(n)
		tr.Update()
	}
	time.Sleep(50 * time.Millisecond)
	tr.Update()
	if got := f.count(a) - before; got != 1 || !n.Loading {
		t.Fatalf("%d listings hang, loading %v", got, n.Loading)
	}
	f.release(a)
	wait("listed", func() bool { return n.Loaded && !n.Loading })
	f.mu.Lock()
	calls, most := f.calls[a]-before, f.most
	f.mu.Unlock()
	if calls != 2 || most != 1 || !slices.Equal(labels(n.Children), []string{"sub"}) || n.Err != "" {
		t.Fatalf("%d listings, %d at once, children %v, %q", calls, most, labels(n.Children), n.Err)
	}
	if n.listing != nil {
		t.Fatal("still listing")
	}
}

// Probing nodes again whose probe hangs starts no further one: neither
// reloading their group nor the changes of jobs. One more follows if
// something changed.
func TestTreeProbeHanging(t *testing.T) {
	a := filepath.Join(string(filepath.Separator), "a")
	f := newHangFS(t, a)
	tr, n, wait := hangTree(t, f, a)
	wait("the probe", func() bool { return f.count(a) == 1 })
	goroutines := runtime.NumGoroutine()
	for range 10 {
		tr.Reload(tr.Group(GroupFavorites))
		tr.Update()
	}
	time.Sleep(50 * time.Millisecond)
	if got := f.count(a); got != 1 || runtime.NumGoroutine() > goroutines+3 {
		t.Fatalf("%d probes, %d goroutines more", got, runtime.NumGoroutine()-goroutines)
	}
	for range 10 {
		tr.Touched([]string{a})
		tr.Update()
	}
	f.release(a)
	wait("probed again", func() bool { return n.Sub == SubYes && n.probing == nil })
	if got := f.count(a); got != 2 {
		t.Fatalf("%d probes, want 2", got)
	}
}

// A favorite moved away from a place that hangs is listed and probed at its
// new place at once; what the old place says then does not matter.
func TestTreeMoveFromHanging(t *testing.T) {
	root := string(filepath.Separator)
	a, b := filepath.Join(root, "a", "gone"), filepath.Join(root, "b")
	f := newHangFS(t, filepath.Join(root, "a"))
	tr, n, wait := hangTree(t, f, a)
	wait("the probe", func() bool { return f.count(a) == 1 })
	tr.MoveFavorite(0, b)
	wait("probed", func() bool { return n.Sub == SubYes })

	tr.MoveFavorite(0, a)
	tr.Expand(n)
	wait("the listing", func() bool { return f.count(a) >= 2 })
	tr.MoveFavorite(0, b)
	wait("listed", func() bool { return n.Loaded && !n.Loading })
	f.release(filepath.Join(root, "a"))
	time.Sleep(50 * time.Millisecond)
	tr.Update()
	if n.Err != "" || len(n.Children) != 1 || n.Children[0].Path != filepath.Join(b, "sub") {
		t.Fatalf("err %q, children %v", n.Err, labels(n.Children))
	}
}

// Probes that hang hold up only those on their drive.
func TestTreeProbeHangingDrive(t *testing.T) {
	needVolumes(t)
	f := newHangFS(t, `Q:\`)
	tr, _, wait := hangTree(t, f, `R:\fav`)
	nodes := func(vol string, n int) (ns []*Node) {
		for i := range n {
			ns = append(ns, &Node{Path: vol + strconv.Itoa(i), Kind: NodeDir})
		}
		return ns
	}
	known := func(ns []*Node) func() bool {
		return func() bool { return !slices.ContainsFunc(ns, func(n *Node) bool { return n.Sub == SubUnknown }) }
	}
	slow, fast := nodes(`Q:\`, 3*probeWorkers), nodes(`R:\`, 3)
	tr.probe(slow)
	wait("the slow drive to hang", func() bool { return f.count(`Q:\`) == probeWorkers })
	tr.probe(fast)
	wait("the other drive", known(fast))
	if n := f.count(`Q:\`); n != probeWorkers {
		t.Fatalf("%d probes on the slow drive, want %d", n, probeWorkers)
	}
	f.release(`Q:\`)
	wait("the slow drive", known(slow))
}

// A node on a network drive is not probed; asked again it is free for the
// next question about its drive.
func TestTreeProbeNetworkEnds(t *testing.T) {
	a := filepath.Join(string(filepath.Separator), "a")
	f := newHangFS(t)
	tr, n, wait := hangTree(t, f, a)
	wait("the first probe", func() bool { return n.probing == nil && n.Sub == SubYes })
	isNetworkPath = func(string) bool { return true }
	n.Sub = SubUnknown
	tr.probe([]*Node{n})
	if n.probing == nil {
		t.Fatal("not asked")
	}
	wait("the answer", func() bool { return n.probing == nil })
	if n.Sub != SubUnknown || f.count(a) != 1 {
		t.Fatalf("sub %v after %d probes", n.Sub, f.count(a))
	}
	n.Sub = SubYes
	tr.reprobe([]*Node{n})
	wait("the second answer", func() bool { return n.probing == nil })
	if n.Sub != SubYes || f.count(a) != 1 {
		t.Fatalf("what was known is lost: sub %v after %d probes", n.Sub, f.count(a))
	}
}

// Reloading a node ends a listing that can be interrupted at once.
func TestTreeReloadInterrupts(t *testing.T) {
	a := filepath.Join(string(filepath.Separator), "a")
	f := &sizeFS{dirs: map[string][]vfs.Entry{a: {dirE("sub")}}, block: map[string]bool{a: true}, gate: make(chan struct{})}
	defer close(f.gate)
	tr, wait := newTestTree(t, []string{GroupFavorites}, nil)
	tr.fs = f
	tr.SetFavorites([]Favorite{{Name: "a", Path: a}})
	n := tr.Group(GroupFavorites).Children[0]
	listed := func(want int) func() bool {
		return func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.listed) == want }
	}
	tr.Expand(n)
	wait("the listing", listed(1))
	tr.Reload(n)
	wait("the next listing", listed(2)) // though the gate is still closed
}
