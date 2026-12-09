package icons

import (
	"errors"
	"image"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// fake resolves keys to IDs by extension and draws IDs as uniform squares
// of size draw (px when 0). Keys with Ext ".bad" fail. With gate set, each
// call waits for a value on it.
type fake struct {
	mu      sync.Mutex
	index   []Key
	images  []imgKey
	gate    chan struct{}
	size    int
	threads int
}

func (f *fake) Thread() (func(), error) {
	f.mu.Lock()
	f.threads++
	f.mu.Unlock()
	return func() {}, nil
}

func (f *fake) wait() {
	if f.gate != nil {
		<-f.gate
	}
}

func (f *fake) Index(k Key) (uint32, error) {
	f.wait()
	f.mu.Lock()
	f.index = append(f.index, k)
	f.mu.Unlock()
	if k.Ext == ".bad" {
		return 0, errors.New("bad")
	}
	if k.Dir {
		return 1, nil
	}
	return uint32(len(k.Ext)) + 10, nil // ".txt" and ".log" share an ID
}

func (f *fake) Overlay(Key) (uint32, error) { return 0, nil }

func (f *fake) Image(id uint32, px int) (image.Image, error) {
	f.wait()
	f.mu.Lock()
	f.images = append(f.images, imgKey{id, px})
	f.mu.Unlock()
	s := px
	if f.size > 0 {
		s = f.size
	}
	return &image.NRGBA{Pix: make([]uint8, s*s*4), Stride: s * 4, Rect: image.Rect(0, 0, s, s)}, nil
}

func (f *fake) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.index), len(f.images)
}

// settle runs frames until the keys have icons (or failed for good).
func settle(t *testing.T, c *Cache, px int, keys ...Key) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		c.Update()
		ready := true
		for _, k := range keys {
			if _, ok := c.Icon(k, px); !ok {
				if e, ok := c.ids.get(k); !ok || !e.err {
					ready = false
				}
			}
		}
		if ready && c.Idle() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("icons did not load")
}

func TestShared(t *testing.T) {
	f := &fake{}
	c := New(f, nil)
	defer c.Close()
	txt, log, dir := Key{Ext: ".txt"}, Key{Ext: ".log"}, Key{Dir: true}
	settle(t, c, 16, txt, log, dir)
	// One index request per key, one image per distinct ID.
	if n, m := f.counts(); n != 3 || m != 2 {
		t.Errorf("index %d, images %d; want 3, 2", n, m)
	}
	op, ok := c.Icon(txt, 16)
	if !ok || op.Size() != image.Pt(16, 16) {
		t.Errorf("icon %v %v", ok, op.Size())
	}
	// Another size: a new image, no new index request.
	settle(t, c, 24, txt)
	if op, _ := c.Icon(txt, 24); op.Size() != image.Pt(24, 24) {
		t.Errorf("size %v", op.Size())
	}
	if n, m := f.counts(); n != 3 || m != 3 {
		t.Errorf("index %d, images %d; want 3, 3", n, m)
	}
	// Lazily started workers: only those of type icons and images.
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.threads > groupWorkers[groupType] {
		t.Errorf("%d threads", f.threads)
	}
}

func TestScale(t *testing.T) {
	f := &fake{size: 32}
	c := New(f, nil)
	defer c.Close()
	k := Key{Ext: ".txt"}
	settle(t, c, 20, k)
	if op, ok := c.Icon(k, 20); !ok || op.Size() != image.Pt(20, 20) {
		t.Errorf("icon %v %v", ok, op.Size())
	}
}

func TestErrorCached(t *testing.T) {
	f := &fake{}
	c := New(f, nil)
	defer c.Close()
	bad := Key{Ext: ".bad"}
	settle(t, c, 16, bad)
	for range 3 {
		c.Update()
		if _, ok := c.Icon(bad, 16); ok {
			t.Fatal("icon for a failed key")
		}
	}
	time.Sleep(10 * time.Millisecond)
	if n, _ := f.counts(); n != 1 {
		t.Errorf("%d index requests; want 1", n)
	}
}

// Requests of the latest frame go first, top down; repeated requests of a
// waiting key are merged and move it up.
func TestPriority(t *testing.T) {
	f := &fake{gate: make(chan struct{})}
	c := New(f, func() {})
	c.groups[groupType].workers = 1
	defer c.Close()
	key := func(s string) Key { return Key{Ext: s} }
	c.Icon(key(".a"), 16) // frame 0: the worker takes it at once and waits
	waitRunning(t, c, 1)
	c.Icon(key(".b"), 16)
	c.Icon(key(".c"), 16)
	c.Update() // frame 1
	c.Icon(key(".d"), 16)
	c.Icon(key(".e"), 16)
	c.Icon(key(".b"), 16) // asked again: now in frame 1, before .d (asked first)
	for range 5 {
		f.gate <- struct{}{}
	}
	waitIdle(t, c)
	var got []string
	for _, k := range f.index {
		got = append(got, k.Ext)
	}
	want := []string{".a", ".b", ".d", ".e", ".c"}
	if len(got) != len(want) {
		t.Fatalf("order %v; want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order %v; want %v", got, want)
		}
	}
}

func TestQueueLimit(t *testing.T) {
	f := &fake{gate: make(chan struct{})}
	c := New(f, func() {})
	g := &c.groups[groupItem]
	g.workers = 1
	defer c.Close()
	c.Icon(Key{Ext: ".first", Path: "first"}, 16)
	waitRunning(t, c, 1)
	for i := range maxQueue + 10 {
		if i == 5 {
			c.Update() // later requests are more recent
		}
		c.Icon(Key{Ext: string(rune('A' + i%26)), Path: string(rune(i))}, 16)
	}
	c.mu.Lock()
	n := len(g.pending)
	_, oldKept := g.pending[req{key: Key{Ext: "A", Path: string(rune(0))}}]
	_, newKept := g.pending[req{key: Key{Ext: "F", Path: string(rune(5))}}]
	c.mu.Unlock()
	if n != maxQueue {
		t.Errorf("%d pending; want %d", n, maxQueue)
	}
	// Dropped first: the older frame.
	if oldKept || !newKept {
		t.Errorf("old frame kept %v, new frame kept %v", oldKept, newKept)
	}
	c.Close()
	close(f.gate)
}

func TestLRU(t *testing.T) {
	l := newLRU[int, int](2)
	l.put(1, 1)
	l.put(2, 2)
	l.get(1)
	l.put(3, 3) // evicts 2
	if _, ok := l.get(2); ok {
		t.Error("2 kept")
	}
	if _, ok := l.get(1); !ok {
		t.Error("1 evicted")
	}
	if l.len() != 2 {
		t.Errorf("len %d", l.len())
	}
}

func TestKeyFor(t *testing.T) {
	const mod = 42
	for _, c := range []struct {
		name string
		attr vfs.Attr
		want Key
	}{
		{"a.TXT", 0, Key{Ext: ".txt"}},
		{"noext", 0, Key{}},
		{"tool.exe", 0, Key{Ext: ".exe", Path: `C:\d\tool.exe`, Mod: mod}},
		{"x.LNK", 0, Key{Ext: ".lnk", Path: `C:\d\x.LNK`, Mod: mod}},
		{"pic.ico", 0, Key{Ext: ".ico", Path: `C:\d\pic.ico`, Mod: mod}},
		{"sym.txt", vfs.AttrLink, Key{Ext: ".txt", Path: `C:\d\sym.txt`, Mod: mod}},
		{"dir", vfs.AttrDir, Key{Dir: true}},
		{"dir.exe", vfs.AttrDir, Key{Dir: true}},
		{"custom", vfs.AttrDir | vfs.AttrReadOnly, Key{Dir: true, Path: `C:\d\custom`, Mod: mod}},
		{"sys", vfs.AttrDir | vfs.AttrSystem, Key{Dir: true, Path: `C:\d\sys`, Mod: mod}},
		{"junction", vfs.AttrDir | vfs.AttrLink, Key{Dir: true, Path: `C:\d\junction`, Mod: mod}},
	} {
		e := vfs.Entry{Name: c.name, Attr: c.attr, ModTime: mod}
		if got := KeyFor(`C:\d\`+c.name, &e); got != c.want {
			t.Errorf("%s: %+v; want %+v", c.name, got, c.want)
		}
	}
	// Shares in a server's listing have the share icon; their folders not.
	for _, c := range []struct {
		path string
		want Key
	}{
		{`\\srv\Public`, ItemKey(`\\srv\Public`, true)},
		{`\\srv\Public\sub`, Key{Dir: true}},
	} {
		e := vfs.Entry{Name: filepath.Base(c.path), Attr: vfs.AttrDir}
		if got := KeyFor(c.path, &e); got != c.want {
			t.Errorf("%s: %+v; want %+v", c.path, got, c.want)
		}
	}
}

// waitRunning waits until n requests are taken by workers.
func waitRunning(t *testing.T, c *Cache, n int) {
	t.Helper()
	for range 5000 {
		c.mu.Lock()
		r := 0
		for i := range c.groups {
			for _, j := range c.groups[i].pending {
				if j.running {
					r++
				}
			}
		}
		c.mu.Unlock()
		if r == n {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("not %d running", n)
}

func waitIdle(t *testing.T, c *Cache) {
	t.Helper()
	for range 5000 {
		c.Update()
		if c.Idle() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("not idle")
}

func TestLocationKey(t *testing.T) {
	if got := LocationKey(""); got != ThisPC {
		t.Errorf("This PC: %+v", got)
	}
	if got, want := LocationKey(`C:\`), (Key{Dir: true, Path: `C:\`}); got != want {
		t.Errorf("drive: %+v", got)
	}
	if got := FolderKey(`C:\d`, 0, 5); got != (Key{Dir: true}) {
		t.Errorf("plain folder: %+v", got)
	}
}

// With a cost the LRU also forgets beyond maxCost, at least one entry kept.
func TestLRUCost(t *testing.T) {
	l := newLRU[int, int](100)
	l.cost = func(k int) int { return k }
	l.maxCost = 10
	l.put(4, 0)
	l.put(5, 0)
	l.put(3, 0) // 12 > 10: evicts 4
	if _, ok := l.get(4); ok || l.len() != 2 || l.used != 8 {
		t.Fatalf("len %d, used %d", l.len(), l.used)
	}
	l.put(20, 0) // alone beyond the cap: kept
	if _, ok := l.get(20); !ok || l.len() != 1 || l.used != 20 {
		t.Fatalf("len %d, used %d", l.len(), l.used)
	}
}

// Forgotten drive icons are asked again (a network drive was connected);
// others stay.
func TestForgetDrives(t *testing.T) {
	f := &fake{}
	c := New(f, nil)
	defer c.Close()
	m, c2, dir, txt := ItemKey(`M:\`, true), ItemKey(`C:`, true), ItemKey(`M:\sub`, true), Key{Ext: ".txt"}
	settle(t, c, 16, m, c2, dir, txt)
	c.Forget(Key.IsDrive)
	settle(t, c, 16, m, c2, dir, txt)
	if n, _ := f.counts(); n != 6 {
		t.Errorf("index requests %d, want 6 (both drives again)", n)
	}
	for k, want := range map[Key]bool{m: true, c2: true, dir: false, txt: false, FileIconKey(`C:\`, 0): false, LocationKey(`Q:\`): true} {
		if k.IsDrive() != want {
			t.Errorf("%+v IsDrive %v, want %v", k, k.IsDrive(), want)
		}
	}
}

// Servers and shares are network roots, folders on them and drives not.
func TestIsNetRoot(t *testing.T) {
	for k, want := range map[Key]bool{
		ItemKey(`\\ha`, true): true, ItemKey(`\\ha\`, true): true,
		ItemKey(`\\ha\config`, true): true, ItemKey(`\\ha\config\`, true): true,
		ItemKey(`\\ha\config\sub`, true): false, ItemKey(`M:\`, true): false,
		ItemKey(`\\?\C:\x`, true): false, ItemKey(`C:\a\b`, true): false,
		{Path: `\\ha\config`, Res: 3}: false,
	} {
		if got := k.IsNetRoot(); got != want {
			t.Errorf("%+v IsNetRoot %v, want %v", k, got, want)
		}
	}
}

// The disconnected drive icon is asked as a stock icon, not as a path.
func TestDisconnectedDriveKey(t *testing.T) {
	f := &fake{}
	c := New(f, nil)
	defer c.Close()
	settle(t, c, 16, DisconnectedDrive)
	if len(f.index) != 1 || f.index[0].Stock != 11 || f.index[0].Path != "" || DisconnectedDrive.IsDrive() {
		t.Errorf("asked %+v", f.index)
	}
}
