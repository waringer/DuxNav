package app

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// fakeVolumes are the drives of a test: C: and D: local, N: a network
// drive, and E:, P: and X: not ready.
type fakeVolumes struct {
	mu    sync.Mutex
	free  map[string]uint64 // by root
	fail  map[string]bool
	hang  map[string]chan struct{} // reads wait until it is closed
	reads map[string]int
	lists int // calls of drives
}

func (f *fakeVolumes) drives() []platform.Drive {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lists++
	return []platform.Drive{
		{Root: `C:\`, Type: platform.DriveFixed, Ready: true, Total: 5000, Free: f.free[`C:\`]},
		{Root: `D:\`, Type: platform.DriveFixed, Ready: true, Total: 5000, Free: f.free[`D:\`]},
		{Root: `E:\`, Type: platform.DriveOptical},
		{Root: `N:\`, Type: platform.DriveNetwork, Ready: true, Total: 5000, Free: f.free[`N:\`]},
		{Root: `P:\`, Type: platform.DriveNetwork, Pending: true},
		{Root: `X:\`, Type: platform.DriveNetwork, Disconnected: true},
	}
}

// read takes the answer together with the count: a value set after count has
// seen the read belongs to the next one.
func (f *fakeVolumes) read(root string) (uint64, uint64, error) {
	f.mu.Lock()
	f.reads[root]++
	free, fail, hang := f.free[root], f.fail[root], f.hang[root]
	f.mu.Unlock()
	if hang != nil {
		<-hang
	}
	if fail {
		return 0, 0, errors.New("no answer")
	}
	return free, 5000, nil
}

func (f *fakeVolumes) set(root string, free uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.free[root] = free
}

func (f *fakeVolumes) count(root string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads[root]
}

// drivesHarness shows ThisPC with C: 1000, D: 2000 and N: 3000 free.
func drivesHarness(t *testing.T) (*harness, *fakeVolumes) {
	t.Helper()
	f := &fakeVolumes{
		free: map[string]uint64{`C:\`: 1000, `D:\`: 2000, `N:\`: 3000},
		fail: map[string]bool{}, hang: map[string]chan struct{}{}, reads: map[string]int{},
	}
	home := `C:\home`
	h := newDenyHarness(t, denyFS{dirs: map[string][]vfs.Entry{home: nil}, deny: map[string]bool{}}, home)
	h.l.drivesFor, h.l.diskFree, h.l.freeEvery = f.drives, f.read, time.Millisecond
	h.l.Navigate(ThisPC)
	h.settle(t)
	return h, f
}

func shownFree(l *Lister, root string) int64 { return DriveFree(l.Entry(l.IndexOf(root))) }

// New free space comes without a reload, into the entry and the drive;
// selection and scroll position stay, and drives not ready are not asked.
func TestDrivesFree(t *testing.T) {
	h, f := drivesHarness(t)
	l := h.l
	l.Click(l.IndexOf(`D:\`), false, false)
	l.ScrollTo = -1
	gen, dirs, content := l.gen, l.Dirs, l.Content
	f.set(`C:\`, 900)
	f.set(`N:\`, 2900)
	l.RefreshFree()
	h.waitFor(t, "the new values", func() bool { return shownFree(l, `C:\`) == 900 && shownFree(l, `N:\`) == 2900 })
	if d, _ := l.Drive(`C:\`); d.Free != 900 || d.Total != 5000 {
		t.Errorf("drive %+v", d)
	}
	if l.gen != gen || f.lists != 1 || l.Dirs != dirs || l.Content == content {
		t.Errorf("reloaded: gen %d (was %d), %d lists, %d drives, content %d (was %d)", l.gen, gen, f.lists, l.Dirs, l.Content, content)
	}
	if !l.IsSelected(l.IndexOf(`D:\`)) || l.SelDirs != 1 || l.ScrollTo != -1 {
		t.Errorf("selected %v, %d; scroll to %d", l.IsSelected(l.IndexOf(`D:\`)), l.SelDirs, l.ScrollTo)
	}
	for _, r := range []string{`E:\`, `P:\`, `X:\`} {
		if f.count(r) != 0 {
			t.Errorf("%s was asked", r)
		}
	}
}

// Sorted by free space the list follows the values. The cursor stays on its
// drive, moved by the user or not, and the list does not scroll.
func TestDrivesFreeSort(t *testing.T) {
	for _, moved := range []bool{false, true} {
		h, f := drivesHarness(t)
		l := h.l
		l.SetSortSpec(SortSpec{Key: ByFree, Desc: true}) // N, D, C, then those not ready
		if got := viewNames(l)[:3]; !slices.Equal(got, []string{`N:\`, `D:\`, `C:\`}) {
			t.Fatalf("order %v", got)
		}
		if moved {
			l.Click(0, false, false)
		}
		l.ScrollTo, l.Anchored = -1, true
		f.set(`N:\`, 10)
		l.RefreshFreeOf(true)
		h.waitFor(t, "N: last", func() bool { return l.IndexOf(`N:\`) == 2 })
		if e, _ := l.CursorEntry(); e.Name != `N:\` || l.ScrollTo != -1 || !l.Anchored {
			t.Errorf("moved %v: cursor on %s, scroll to %d", moved, e.Name, l.ScrollTo)
		}
		if (l.cursorID >= 0) != moved {
			t.Errorf("moved %v: cursor id %d", moved, l.cursorID)
		}
		if f.count(`C:\`) != 0 {
			t.Error("a local drive was asked with the network drives")
		}
	}
}

// A drive that does not answer gets one read at a time and does not hold up
// the others; a request meanwhile is met after its answer.
func TestDrivesFreeHanging(t *testing.T) {
	h, f := drivesHarness(t)
	l := h.l
	hang := make(chan struct{})
	f.hang[`C:\`] = hang
	for i := range 3 {
		want := uint64(1900 - i)
		f.set(`D:\`, want)
		time.Sleep(2 * time.Millisecond) // the interval
		l.RefreshFreeOf(false)
		h.waitFor(t, "D: answers", func() bool { return shownFree(l, `D:\`) == int64(want) })
	}
	if n := f.count(`C:\`); n != 1 {
		t.Fatalf("%d reads of the hanging drive", n)
	}
	f.mu.Lock()
	delete(f.hang, `C:\`)
	f.mu.Unlock()
	time.Sleep(20 * time.Millisecond) // no timer is left
	select {
	case <-h.dirty:
	default:
	}
	close(hang) // the value is the same: only the request wakes the list
	select {
	case <-h.dirty:
	case <-time.After(5 * time.Second):
		t.Fatal("the request meanwhile is lost")
	}
	h.waitFor(t, "the second read", func() bool { return f.count(`C:\`) == 2 })
	time.Sleep(20 * time.Millisecond)
	l.Update()
	if n := f.count(`C:\`); n != 2 {
		t.Errorf("%d reads, want 2", n)
	}
}

// Within the interval a drive is not read again, but once after it.
func TestDrivesFreeInterval(t *testing.T) {
	h, f := drivesHarness(t)
	l := h.l
	l.freeEvery = 300 * time.Millisecond
	l.RefreshFree()
	h.waitFor(t, "the first read", func() bool { return f.count(`C:\`) == 1 })
	f.set(`C:\`, 700)
	l.RefreshFree()
	l.RefreshFree()
	l.Update()
	time.Sleep(20 * time.Millisecond) // a read would have begun
	if n := f.count(`C:\`); n != 1 {
		t.Fatalf("%d reads within the interval", n)
	}
	h.waitFor(t, "free 700", func() bool { return shownFree(l, `C:\`) == 700 })
	if n := f.count(`C:\`); n != 2 {
		t.Errorf("%d reads, want 2", n)
	}
}

// The same values and failed reads redraw nothing and change nothing.
func TestDrivesFreeUnchanged(t *testing.T) {
	h, f := drivesHarness(t)
	l := h.l
	f.fail[`D:\`] = true
	f.set(`D:\`, 1)
	before, content := h.quiet(t), l.Content
	l.RefreshFree()
	for deadline := time.Now().Add(5 * time.Second); f.count(`C:\`)+f.count(`D:\`)+f.count(`N:\`) < 3; {
		if time.Now().After(deadline) {
			t.Fatal("not read")
		}
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	l.Update()
	if n := h.redraws.Load() - before; n != 0 || l.Content != content || shownFree(l, `D:\`) != 2000 {
		t.Errorf("%d redraws, content %d (was %d), D: %d", n, l.Content, content, shownFree(l, `D:\`))
	}
}

// A read begun before a reload is dropped.
func TestDrivesFreeOldLoad(t *testing.T) {
	h, _ := drivesHarness(t)
	l := h.l
	l.freeIn = map[string]freeResult{pathKey(`C:\`): {gen: l.gen - 1, path: `C:\`, free: 1, total: 2}}
	l.Update()
	if got := shownFree(l, `C:\`); got != 1000 {
		t.Errorf("free %d from an old load", got)
	}
}

// While a rubber band is drawn the rows stay where they are; the values
// come when it ends.
func TestDrivesFreeBand(t *testing.T) {
	h, f := drivesHarness(t)
	l := h.l
	l.SetSortSpec(SortSpec{Key: ByFree, Desc: true})
	l.BeginBand(false, false)
	l.SetBand(0, 1)
	before := viewNames(l)
	f.set(`N:\`, 10)
	l.RefreshFree()
	h.waitFor(t, "the read", func() bool {
		l.mu.Lock()
		defer l.mu.Unlock()
		return len(l.freeIn) > 0
	})
	l.Update()
	if got := viewNames(l); !slices.Equal(got, before) {
		t.Errorf("rows %v during the band, were %v", got, before)
	}
	l.EndBand(0, 1)
	l.Update()
	if l.IndexOf(`N:\`) != 2 || !l.IsSelected(2) || l.SelDirs != 2 {
		t.Errorf("after the band: %v, %d selected", viewNames(l), l.SelDirs)
	}
}
