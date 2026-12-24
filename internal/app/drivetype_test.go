package app

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// The type of a drive is asked for in the background: a drive that does
// not answer holds up neither the UI goroutine nor the other drives.

// proberFS notes the folders probed; all have subfolders.
type proberFS struct {
	local.FS
	mu     sync.Mutex
	probed []string
}

func (f *proberFS) HasSubdirs(_ context.Context, dir string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.probed = append(f.probed, dir)
	return true, nil
}

func (f *proberFS) sorted() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Sorted(slices.Values(f.probed))
}

// gated returns a function to wait at and one that lets it go on, also
// called at the end of the test.
func gated(t *testing.T) (wait, release func()) {
	ch := make(chan struct{})
	var once sync.Once
	release = func() { once.Do(func() { close(ch) }) }
	t.Cleanup(release)
	return func() { <-ch }, release
}

func TestTreeProbeAsksDriveInBackground(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("volumes")
	}
	tr, wait := newTestTree(t, nil, nil)
	fs := &proberFS{}
	tr.fs = fs
	hang, release := gated(t)
	var asked sync.Map // volume -> *atomic.Int32
	old := isNetworkPath
	isNetworkPath = func(p string) bool {
		vol := p[:1]
		n, _ := asked.LoadOrStore(vol, new(atomic.Int32))
		n.(*atomic.Int32).Add(1)
		if vol == "Q" {
			hang()
		}
		return vol == "N"
	}
	t.Cleanup(func() { isNetworkPath = old })

	nodes := func(vol string, n int) (ns []*Node) {
		for i := range n {
			ns = append(ns, &Node{Path: vol + `:\` + strconv.Itoa(i), Kind: NodeDir})
		}
		return ns
	}
	known := func(ns []*Node) bool {
		return !slices.ContainsFunc(ns, func(n *Node) bool { return n.Sub == SubUnknown })
	}
	slow, fast, net := nodes("Q", 3*probeWorkers), nodes("R", 3), nodes("N", 3)
	returnsWhile(t, "Tree.probe", release, func() {
		tr.probe(slices.Concat(slow, net, fast))
		tr.Update()
	})
	wait("the other drive", func() bool { return known(fast) })
	if slices.ContainsFunc(slow, func(n *Node) bool { return n.Sub != SubUnknown }) {
		t.Fatal("probed before the drive answered")
	}
	release()
	wait("the slow drive", func() bool { return known(slow) })
	for _, p := range fs.sorted() {
		if strings.HasPrefix(p, "N") {
			t.Errorf("probed %s over the network", p)
		}
	}
	if len(fs.sorted()) != len(slow)+len(fast) {
		t.Errorf("probed %v", fs.sorted())
	}
	for _, vol := range []string{"Q", "R", "N"} {
		if n, ok := asked.Load(vol); !ok || n.(*atomic.Int32).Load() != 1 {
			t.Errorf("drive %s not asked exactly once", vol)
		}
	}
}

// Automatic folder sizes wait for the type of the drive without holding up
// the UI and start by themselves.
func TestAutoSizesAskDriveInBackground(t *testing.T) {
	for _, typ := range []platform.DriveType{platform.DriveFixed, platform.DriveNetwork} {
		root := t.TempDir()
		for i := range 3 {
			if err := os.Mkdir(filepath.Join(root, strconv.Itoa(i)), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		h := newHarness(t)
		l := h.l
		s := idleSizes(typ)
		hang, release := gated(t)
		var calls atomic.Int32
		s.DriveType = func(string) platform.DriveType {
			calls.Add(1)
			hang()
			return typ
		}
		l.Sizes = s
		l.Navigate(root)
		h.settle(t)
		l.SetFolderSizes(true)
		frame := func() {
			s.Update()
			l.Update()
			l.AutoSizes(0, 3)
		}
		returnsWhile(t, "AutoSizes", release, func() {
			for range 5 {
				frame()
			}
		})
		if s.AutoAllowed(root) || s.AutoRefused(root) {
			t.Fatal("decided before the drive answered")
		}
		if got := queued(s); got != nil {
			t.Fatalf("computing %v on an unknown drive", got)
		}
		release()
		for end := time.Now().Add(10 * time.Second); !s.AutoAllowed(root) && !s.AutoRefused(root); frame() {
			if time.Now().After(end) {
				t.Fatal("no answer")
			}
			time.Sleep(time.Millisecond)
		}
		frame()
		local := typ == platform.DriveFixed
		if got := queued(s); s.AutoAllowed(root) != local || (len(got) == 3) != local || !local && got != nil {
			t.Errorf("type %v: allowed %v, queued %v", typ, s.AutoAllowed(root), got)
		}
		if n := calls.Load(); n != 1 {
			t.Errorf("asked %d times", n)
		}
	}
}
