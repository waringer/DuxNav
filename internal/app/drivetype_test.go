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

// driveSizes is a DirSizes whose drives have the type in typ; hang, if set,
// is called before each answer. calls counts the questions, frames the calls
// of invalidate.
type driveSizes struct {
	*DirSizes
	typ           atomic.Uint32
	hang          atomic.Pointer[func()]
	calls, frames atomic.Int32
}

func newDriveSizes(typ platform.DriveType) *driveSizes {
	d := &driveSizes{}
	d.typ.Store(uint32(typ))
	d.DirSizes = NewDirSizes(&sizeFS{}, func() { d.frames.Add(1) })
	d.DriveType = func(string) platform.DriveType {
		d.calls.Add(1)
		t := platform.DriveType(d.typ.Load())
		if h := d.hang.Load(); h != nil {
			(*h)()
		}
		return t
	}
	return d
}

// until draws frames until ok.
func (d *driveSizes) until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("no %s", what)
		}
		d.Update()
	}
}

func setDriveAskAgain(t *testing.T, after time.Duration) {
	old := driveAskAgain
	driveAskAgain = after
	t.Cleanup(func() { driveAskAgain = old })
}

// A drive whose type Windows does not know is asked again, but not at once.
func TestDriveTypeUnknownAskedAgain(t *testing.T) {
	setDriveAskAgain(t, time.Hour)
	dir := t.TempDir()
	d := newDriveSizes(platform.DriveUnknown)
	d.until(t, "answer", func() bool { return d.AutoRefused(dir) })
	d.typ.Store(uint32(platform.DriveFixed))
	for range 20 {
		d.Update()
		d.AskDrive(dir)
		time.Sleep(time.Millisecond)
	}
	if n := d.calls.Load(); n != 1 || d.AutoAllowed(dir) {
		t.Fatalf("asked %d times before the time", n)
	}
	driveAskAgain = 0
	d.until(t, "local drive", func() bool { return d.AutoAllowed(dir) })
	driveAskAgain = 0
	for range 5 {
		d.Update()
		d.AskDrive(dir)
	}
	if n := d.calls.Load(); n != 2 {
		t.Errorf("asked %d times, a known type again", n)
	}

	// A frame to ask in comes by itself.
	driveAskAgain = 20 * time.Millisecond
	d = newDriveSizes(platform.DriveUnknown)
	d.until(t, "answer", func() bool { return d.AutoRefused(dir) })
	for end := time.Now().Add(10 * time.Second); d.frames.Load() < 2; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no frame to ask again")
		}
	}
}

// ForgetDrives asks again: the type known holds until the answer, one asked
// for before is out of date, and a drive that hangs is asked only once at a
// time. Sizes go with the type of their drive.
func TestForgetDrives(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("volumes")
	}
	const dir, other = `Q:\a`, `R:\a`
	d := newDriveSizes(platform.DriveFixed)
	d.until(t, "local drives", func() bool { return d.AutoAllowed(dir) && d.AutoAllowed(other) })
	fill := func() {
		for _, p := range []string{`Q:\`, dir, other} {
			d.m[pathKey(p)] = &sizeEntry{path: p, size: DirSize{Done: true}}
		}
	}
	has := func(p string) bool { _, ok := d.Get(p); return ok }
	fill()
	delete(d.drives, "R:") // only Q: below

	hang, release := gated(t)
	d.hang.Store(&hang)
	d.typ.Store(uint32(platform.DriveNetwork)) // the answer out of date
	d.ForgetDrives()
	before := d.calls.Load()
	d.AskDrive(dir)
	for end := time.Now().Add(10 * time.Second); d.calls.Load() == before; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("not asked again")
		}
	}
	d.typ.Store(uint32(platform.DriveFixed))
	for range 5 {
		d.ForgetDrives()
		d.Update()
		if !d.AutoAllowed(dir) {
			t.Fatal("type lost before the answer")
		}
	}
	time.Sleep(20 * time.Millisecond)
	if n := d.calls.Load() - before; n != 1 {
		t.Fatalf("%d questions at a drive that hangs", n)
	}
	release()
	d.until(t, "second answer", func() bool {
		if !d.AutoAllowed(dir) {
			t.Fatal("took the answer out of date")
		}
		return d.calls.Load() == before+2 && !d.drives["Q:"].asking
	})
	if !has(`Q:\`) || !has(dir) {
		t.Error("sizes dropped although the type is the same")
	}

	d.typ.Store(uint32(platform.DriveNetwork))
	d.ForgetDrives()
	d.until(t, "network drive", func() bool { return d.AutoRefused(dir) })
	if has(`Q:\`) || has(dir) || !has(other) {
		t.Errorf("sizes after the change: root %v, folder %v, other drive %v", has(`Q:\`), has(dir), has(other))
	}
	d.typ.Store(uint32(platform.DriveFixed))
	d.ForgetDrives()
	d.until(t, "local drive again", func() bool { return d.AutoAllowed(dir) })
}
