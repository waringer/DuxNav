package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// sizeFS is a fake tree: folders by path, a gate that blocks listing the
// folders named in block until it is closed, and folders that fail.
type sizeFS struct {
	dirs  map[string][]vfs.Entry
	fail  map[string]bool
	block map[string]bool
	gate  chan struct{}

	mu     sync.Mutex
	listed []string
}

func (f *sizeFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	f.mu.Lock()
	f.listed = append(f.listed, dir)
	f.mu.Unlock()
	if f.block[dir] {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if f.fail[dir] {
		return errors.New("access denied")
	}
	out(f.dirs[dir])
	return nil
}

func (f *sizeFS) Stat(dir, name string) (vfs.Entry, error) {
	for _, e := range f.dirs[dir] {
		if e.Name == name {
			return e, nil
		}
	}
	return vfs.Entry{}, os.ErrNotExist
}

func dirE(name string) vfs.Entry              { return vfs.Entry{Name: name, Attr: vfs.AttrDir} }
func fileE(name string, size int64) vfs.Entry { return vfs.Entry{Name: name, Size: size} }

// sizeHarness drives a DirSizes like the UI: Update after each wake-up.
type sizeHarness struct {
	s     *DirSizes
	dirty chan struct{}
}

func newSizeHarness(p vfs.Provider) *sizeHarness {
	h := &sizeHarness{dirty: make(chan struct{}, 1)}
	h.s = NewDirSizes(p, func() {
		select {
		case h.dirty <- struct{}{}:
		default:
		}
	})
	return h
}

// wait updates until cond holds.
func (h *sizeHarness) wait(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		h.s.Update()
		if cond() {
			return
		}
		select {
		case <-h.dirty:
		case <-time.After(20 * time.Millisecond):
		case <-deadline:
			t.Fatalf("timeout waiting for %s", what)
		}
	}
}

func (h *sizeHarness) done(path string) func() bool {
	return func() bool { ds, ok := h.s.Get(path); return ok && ds.Done }
}

func TestDirSizes(t *testing.T) {
	r := filepath.Join(string(filepath.Separator), "r")
	j := func(p ...string) string { return filepath.Join(append([]string{r}, p...)...) }
	f := &sizeFS{
		dirs: map[string][]vfs.Entry{
			r:              {dirE("a"), dirE("b"), fileE("x", 1)},
			j("a"):         {fileE("f1", 10), fileE("f2", 20), dirE("deep"), {Name: "link", Attr: vfs.AttrDir | vfs.AttrLink}},
			j("a", "deep"): {fileE("f3", 30)},
			j("a", "link"): {fileE("never", 1000)},
			j("b"):         {dirE("locked"), fileE("f4", 4)},
		},
		fail:  map[string]bool{j("b", "locked"): true},
		block: map[string]bool{},
		gate:  make(chan struct{}),
	}
	h := newSizeHarness(f)
	s := h.s

	// A tree: files below, the link is not followed.
	s.Request(j("a"))
	if ds, ok := s.Get(j("a")); !ok || ds.Done || !slices.Contains(s.Changed(), j("a")) {
		t.Fatalf("running: %+v %v", ds, ok)
	}
	h.wait(t, "a", h.done(j("a")))
	if ds, _ := s.Get(j(spelled("a", "A"))); ds != (DirSize{Bytes: 60, Files: 3, Dirs: 1, Done: true}) {
		t.Fatalf("a: %+v", ds)
	}
	if slices.Contains(f.listed, j("a", "link")) {
		t.Fatal("followed the link")
	}

	// An unreadable subfolder: a lower bound.
	s.Request(j("b"))
	h.wait(t, "b", h.done(j("b")))
	if ds, _ := s.Get(j("b")); ds.Bytes != 4 || !ds.Incomplete {
		t.Fatalf("b: %+v", ds)
	}

	// Invalidate drops the folder, those above and below, not siblings.
	s.Request(r)
	h.wait(t, "r", h.done(r))
	s.Invalidate(j("a", "deep"))
	if _, ok := s.Get(r); ok {
		t.Fatal("parent kept")
	}
	if _, ok := s.Get(j("a")); ok {
		t.Fatal("a kept")
	}
	if _, ok := s.Get(j("b")); !ok {
		t.Fatal("sibling dropped")
	}
	s.InvalidateUp(r)
	if _, ok := s.Get(j("b")); !ok {
		t.Fatal("InvalidateUp dropped a child")
	}

	// Progress while running, then cancel: nothing stays, late results
	// are dropped.
	defer func(d time.Duration) { sizeProgressEvery = d }(sizeProgressEvery)
	sizeProgressEvery = 0
	f.block[j("a", "deep")] = true
	s.Request(j("a"))
	h.wait(t, "progress", func() bool { ds, ok := s.Get(j("a")); return ok && ds.Bytes == 30 && !ds.Done })
	if !s.Running(j("a")) {
		t.Fatal("not running")
	}
	s.Cancel([]string{j("a")})
	if _, ok := s.Get(j("a")); ok || !slices.Contains(s.Changed(), j("a")) {
		t.Fatal("cancelled size kept")
	}
	close(f.gate)
	h.wait(t, "idle", s.Idle)
	if _, ok := s.Get(j("a")); ok {
		t.Fatal("late result taken")
	}

	// Requested again after an invalidation: computed anew.
	s.Request(j("a"))
	h.wait(t, "a again", h.done(j("a")))
}

func TestListerDirSizes(t *testing.T) {
	root := makeTree(t, 2) // alpha, beta/inner, file0.txt, file1.txt (3 bytes each)
	os.WriteFile(filepath.Join(root, "beta", "big"), make([]byte, 1000), 0o644)
	os.WriteFile(filepath.Join(root, "beta", "inner", "x"), make([]byte, 500), 0o644)
	os.WriteFile(filepath.Join(root, "alpha", "y"), make([]byte, 10), 0o644)
	// NTFS passes the new time of a folder that was written to on to its
	// parent's listing only up to some seconds later. Listed before, the
	// watcher would report these writes as a change once the time crosses a
	// second, and rightly drop the size. Setting a time passes it on at once.
	past := time.Now().Add(-time.Minute)
	for _, d := range []string{"alpha", "beta"} {
		if err := os.Chtimes(filepath.Join(root, d), past, past); err != nil {
			t.Fatal(err)
		}
	}

	h := newHarness(t)
	l := h.l
	l.Sizes = NewDirSizes(local.FS{}, func() {
		select {
		case h.dirty <- struct{}{}:
		default:
		}
	})
	l.Navigate(root)
	h.settle(t)
	h.waitWatching(t) // the change in beta below is reported by the watcher
	l.SetSort(BySize) // ascending: folders first, by size
	update := func(what string, cond func() bool) {
		t.Helper()
		deadline := time.After(10 * time.Second)
		for {
			l.Sizes.Update()
			l.Update()
			if cond() {
				return
			}
			select {
			case <-h.dirty:
			case <-time.After(20 * time.Millisecond):
			case <-deadline:
				t.Fatalf("timeout waiting for %s", what)
			}
		}
	}
	sized := func(name string) func() bool {
		return func() bool { ds, ok := l.DirSize(l.IndexOf(name)); return ok && ds.Done }
	}

	// Select beta: its size is unknown, the selection total a lower bound.
	l.Click(l.IndexOf("beta"), false, false)
	if l.SelDirsUnsized() != 1 || l.Bytes != 6 {
		t.Fatalf("unsized %d bytes %d", l.SelDirsUnsized(), l.Bytes)
	}
	l.CalcSizes()
	update("beta", sized("beta"))
	if ds, _ := l.DirSize(l.IndexOf("beta")); ds.Bytes != 1500 {
		t.Fatalf("beta %+v", ds)
	}
	if l.Bytes != 1506 || l.SelBytes != 1500 || l.SelDirsUnsized() != 0 || !l.IsSelected(l.IndexOf("beta")) {
		t.Fatalf("totals %d / %d unsized %d", l.SelBytes, l.Bytes, l.SelDirsUnsized())
	}

	// Alpha too: sorted by size, alpha (10) before beta (1500).
	l.MoveCursor(l.IndexOf("alpha"), false, false)
	l.CalcSizes()
	update("alpha", sized("alpha"))
	if l.IndexOf("alpha") != 0 || l.IndexOf("beta") != 1 {
		t.Fatalf("order alpha %d beta %d", l.IndexOf("alpha"), l.IndexOf("beta"))
	}

	// A change inside beta (watcher): its size goes, alpha's stays.
	os.WriteFile(filepath.Join(root, "beta", "new"), nil, 0o644)
	os.Chtimes(filepath.Join(root, "beta"), time.Now(), time.Now().Add(time.Minute))
	update("beta dropped", func() bool { _, ok := l.DirSize(l.IndexOf("beta")); return !ok })
	if _, ok := l.DirSize(l.IndexOf("alpha")); !ok {
		t.Fatal("alpha dropped by a change in beta")
	}
	if l.Bytes != 16 {
		t.Fatalf("bytes after drop %d", l.Bytes)
	}

	// Reload (F5) drops everything in the folder.
	l.Reload()
	h.settle(t)
	update("alpha dropped", func() bool { _, ok := l.DirSize(l.IndexOf("alpha")); return !ok })
}

// queued takes all waiting computations in the order the workers would,
// without the cancelled ones; all on one volume (no workers run, see
// idleSizes).
func queued(s *DirSizes) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for len(s.queue) > 0 {
		if j := s.next(s.queue[0].vol); j.ctx.Err() == nil {
			out = append(out, filepath.Base(j.path))
		}
	}
	return out
}

// idleSizes is a DirSizes without workers on the volumes of the tests:
// requests only queue.
func idleSizes(t platform.DriveType) *DirSizes {
	s := NewDirSizes(&sizeFS{}, func() {})
	for _, p := range []string{string(filepath.Separator), os.TempDir()} {
		s.running[winpath.VolumeKey(p)] = sizeWorkers
	}
	s.DriveType = func(string) platform.DriveType { return t }
	return s
}

// learnDrive waits for the type of the drive of dir, as Update would take
// it, without a new frame.
func learnDrive(t *testing.T, s *DirSizes, dir string) {
	t.Helper()
	s.AskDrive(dir)
	vol := winpath.VolumeKey(dir)
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		s.mu.Lock()
		typ, ok := s.newTypes[vol]
		delete(s.newTypes, vol)
		s.mu.Unlock()
		if ok {
			s.takeTypes(map[string]platform.DriveType{vol: typ})
		}
		if s.drives[vol].known {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("no drive type for %s", dir)
		}
	}
}

func TestDirSizesAuto(t *testing.T) {
	r := filepath.Join(string(filepath.Separator), "r")
	j := func(n string) string { return filepath.Join(r, n) }
	s := idleSizes(platform.DriveFixed)

	// Requests first in order, then automatic ones by priority; asking
	// again raises it, Request makes one explicit.
	s.Request(j("x"))
	s.RequestAuto(j("a"), r, 1)
	s.RequestAuto(j("b"), r, 5)
	s.RequestAuto(j("c"), r, 3)
	s.RequestAuto(j("d"), r, 0)
	s.Request(j("y"))
	s.RequestAuto(j("a"), r, 10)
	s.Request(j("d"))
	if s.autoJobs != 3 {
		t.Fatalf("auto jobs %d", s.autoJobs)
	}
	if got := queued(s); !slices.Equal(got, []string{"d", "x", "y", "a", "b", "c"}) {
		t.Fatalf("order %v", got)
	}

	// Without Keep the automatic ones go after autoKeepFor, once a frame
	// passed without; requested ones stay.
	defer func(d time.Duration) { autoKeepFor = d }(autoKeepFor)
	autoKeepFor = 0
	s = idleSizes(platform.DriveFixed)
	o := j("other")
	s.RequestAuto(j("a"), r, 1)
	s.RequestAuto(j("b"), o, 1)
	s.Request(j("c"))
	s.Update()
	if _, ok := s.Get(j("a")); !ok {
		t.Fatal("dropped in the frame after the request")
	}
	s.Keep(r)
	s.Update()
	s.Keep(r)
	s.Update()
	if _, ok := s.Get(j("a")); !ok {
		t.Fatal("kept one dropped")
	}
	if _, ok := s.Get(j("b")); ok {
		t.Fatal("unkept one stays")
	}
	s.Update()
	s.Update()
	if _, ok := s.Get(j("a")); ok {
		t.Fatal("no longer kept, still there")
	}
	if _, ok := s.Get(j("c")); !ok || s.autoJobs != 0 {
		t.Fatalf("requested one dropped, auto jobs %d", s.autoJobs)
	}

	// DropAuto drops only the automatic ones of that folder.
	s.RequestAuto(j("a"), r, 1)
	s.RequestAuto(j("b"), o, 1)
	s.DropAuto(r)
	if _, ok := s.Get(j("a")); ok {
		t.Fatal("DropAuto kept a")
	}
	if _, ok := s.Get(j("b")); !ok {
		t.Fatal("DropAuto dropped another folder's")
	}

	// Only local drives, the type is asked once per volume.
	var calls atomic.Int32
	s.DriveType = func(p string) platform.DriveType {
		calls.Add(1)
		if filepath.VolumeName(p) == "N:" {
			return platform.DriveNetwork
		}
		return platform.DriveFixed
	}
	learnDrive(t, s, `C:\a`)
	if !s.AutoAllowed(`C:\a`) || !s.AutoAllowed(`c:\b`) || s.AutoAllowed(ThisPC) {
		t.Fatal("local drive")
	}
	if s.AutoRefused(`C:\a`) || !s.AutoRefused(ThisPC) {
		t.Fatal("local drive refused or This PC not")
	}
	if runtime.GOOS == "windows" {
		learnDrive(t, s, `N:\a`)
		if s.AutoAllowed(`N:\a`) || s.AutoAllowed(`N:\b`) || !s.AutoRefused(`N:\b`) || calls.Load() != 2 {
			t.Fatalf("network drive, %d calls", calls.Load())
		}
	}
}

func TestListerAutoSizes(t *testing.T) {
	root := t.TempDir()
	for i := range 6 {
		os.Mkdir(filepath.Join(root, "d"+strconv.Itoa(i)), 0o755)
	}
	os.WriteFile(filepath.Join(root, "f.txt"), nil, 0o644)
	h := newHarness(t)
	l := h.l
	l.Sizes = idleSizes(platform.DriveFixed)
	learnDrive(t, l.Sizes, root)
	l.Navigate(root)
	h.settle(t)
	frame := func(first, n int) {
		l.Sizes.Update()
		l.Update()
		l.AutoSizes(first, n)
	}

	// Off: nothing.
	frame(0, 7)
	if got := queued(l.Sizes); got != nil {
		t.Fatalf("off: %v", got)
	}

	// On: the visible folders first, then the others; after scrolling the
	// newly visible ones go ahead.
	l.SetFolderSizes(true)
	frame(2, 2)
	frame(4, 3)
	if got := queued(l.Sizes); !slices.Equal(got, []string{"d4", "d5", "d2", "d3", "d0", "d1"}) {
		t.Fatalf("order %v", got)
	}

	// Leaving the folder: its automatic computations go.
	defer func(d time.Duration) { autoKeepFor = d }(autoKeepFor)
	autoKeepFor = 0
	l.Sizes = idleSizes(platform.DriveFixed)
	learnDrive(t, l.Sizes, root)
	frame(0, 7)
	if _, ok := l.Sizes.Get(filepath.Join(root, "d0")); !ok {
		t.Fatal("not requested")
	}
	l.Sizes.Update()
	l.Sizes.Update()
	if _, ok := l.Sizes.Get(filepath.Join(root, "d0")); ok {
		t.Fatal("kept after leaving")
	}

	// Shown again (tab switched back): all are queued anew.
	frame(0, 1)
	if got := queued(l.Sizes); len(got) != 6 {
		t.Fatalf("again %v", got)
	}

	// Esc stops them until the next load.
	l.Sizes = idleSizes(platform.DriveFixed)
	learnDrive(t, l.Sizes, root)
	frame(0, 7)
	l.CancelSizes()
	frame(0, 7)
	if got := queued(l.Sizes); got != nil || l.Sizes.autoJobs != 0 {
		t.Fatalf("after Esc %v, auto jobs %d", got, l.Sizes.autoJobs)
	}
	if _, ok := l.Sizes.Get(filepath.Join(root, "d0")); ok {
		t.Fatal("requested again after Esc")
	}

	// Off again drops what was queued.
	l.Reload()
	h.settle(t)
	frame(0, 7)
	l.SetFolderSizes(false)
	if l.Sizes.autoJobs != 0 {
		t.Fatalf("switched off, auto jobs %d", l.Sizes.autoJobs)
	}

	// Not on a network drive.
	l.SetFolderSizes(true)
	l.Sizes = idleSizes(platform.DriveNetwork)
	frame(0, 7)
	if l.FolderSizesActive() || queued(l.Sizes) != nil {
		t.Fatal("computed on a network drive")
	}
}
