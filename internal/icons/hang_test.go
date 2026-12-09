package icons

import (
	"fmt"
	"image"
	"sync"
	"testing"
	"time"
)

// hangLoader is a loader whose Index and Overlay calls of chosen items hang
// until let go. Item icons have the IDs from 100 on, their overlays 1000
// more, types and stock icons the IDs below.
type hangLoader struct {
	mu       sync.Mutex
	index    map[string]chan struct{} // by path
	overlay  map[string]chan struct{}
	over     map[string]uint32 // overlay result by path
	ids      map[Key]uint32
	calls    map[req]int // Index and Overlay calls
	running  int         // Overlay calls running
	holdDraw chan struct{}
	held     uint32 // images of this ID wait for holdDraw
}

func newHangLoader() *hangLoader {
	return &hangLoader{
		index: map[string]chan struct{}{}, overlay: map[string]chan struct{}{},
		over: map[string]uint32{}, ids: map[Key]uint32{}, calls: map[req]int{},
	}
}

func (f *hangLoader) Thread() (func(), error) { return func() {}, nil }

func (f *hangLoader) Index(k Key) (uint32, error) {
	f.mu.Lock()
	f.calls[req{key: k}]++
	ch := f.index[k.Path]
	f.mu.Unlock()
	if ch != nil {
		<-ch
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	id := f.ids[k]
	if id == 0 {
		id = uint32(len(f.ids) + 1)
		if k.isItem() {
			id += 100
		}
		f.ids[k] = id
	}
	return id, nil
}

func (f *hangLoader) Overlay(k Key) (uint32, error) {
	f.mu.Lock()
	f.calls[req{kind: reqOverlay, key: k}]++
	f.running++
	ch := f.overlay[k.Path]
	f.mu.Unlock()
	if ch != nil {
		<-ch
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running--
	return f.over[k.Path], nil
}

func (f *hangLoader) Image(id uint32, px int) (image.Image, error) {
	f.mu.Lock()
	var ch chan struct{}
	if id == f.held {
		ch = f.holdDraw
	}
	f.mu.Unlock()
	if ch != nil {
		<-ch
	}
	return image.NewNRGBA(image.Rect(0, 0, px, px)), nil
}

func (f *hangLoader) count(r req) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[r]
}

func (f *hangLoader) overlaysRunning() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.running
}

// hangCache returns a cache with short limits, and lets every call go at
// the end.
func hangCache(t *testing.T, f *hangLoader) *Cache {
	t.Helper()
	c := New(f, nil)
	c.typeAfter, c.hungAfter = time.Hour, time.Hour
	t.Cleanup(func() {
		c.Close()
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, m := range []map[string]chan struct{}{f.index, f.overlay} {
			for _, ch := range m {
				letGo(ch)
			}
		}
		letGo(f.holdDraw)
	})
	return c
}

func letGo(ch chan struct{}) {
	if ch == nil {
		return
	}
	select {
	case <-ch:
	default:
		close(ch)
	}
}

// shown returns the ID of the icon Icon returns for k in a new frame, 0 for
// none.
func shown(t *testing.T, c *Cache, k Key) uint32 {
	t.Helper()
	c.Update()
	op, ok := c.Icon(k, 16)
	if !ok {
		return 0
	}
	for ik, el := range c.images.m {
		if el.Value.(*lruItem[imgKey, imgEntry]).v.op == op {
			return ik.id
		}
	}
	t.Fatalf("%+v: unknown image", k)
	return 0
}

// until waits for cond, running frames for the keys.
func until(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timeout: %s", what)
}

func item(i int) Key { return ItemKey(fmt.Sprintf(`C:\d\i%d`, i), true) }

// Hanging overlays and item icons keep neither type icons and images nor
// each other waiting.
func TestHangKeepsOthersLoading(t *testing.T) {
	f := newHangLoader()
	c := hangCache(t, f)
	for i := range groupWorkers[groupOverlay] {
		f.overlay[item(i).Path] = make(chan struct{})
	}
	for i := range groupWorkers[groupOverlay] {
		until(t, "base icon", func() bool { return shown(t, c, item(i)) != 0 })
	}
	until(t, "overlays hanging", func() bool { return f.overlaysRunning() == groupWorkers[groupOverlay] })
	until(t, "item beside overlays", func() bool { return shown(t, c, item(50)) != 0 })

	for i := 10; i < 10+groupWorkers[groupItem]; i++ {
		f.mu.Lock()
		f.index[item(i).Path] = make(chan struct{})
		f.mu.Unlock()
		c.Icon(item(i), 16)
	}
	until(t, "items hanging", func() bool {
		n := 0
		for i := 10; i < 10+groupWorkers[groupItem]; i++ {
			n += f.count(req{key: item(i)})
		}
		return n == groupWorkers[groupItem]
	})
	until(t, "type icon", func() bool { return shown(t, c, Key{Ext: ".txt"}) != 0 })
	until(t, "image of a known item", func() bool {
		c.Update()
		_, ok := c.Icon(item(50), 32)
		return ok
	})
}

// An overlay replaces its icon without a gap, once its image is drawn; an
// item without one keeps its icon.
func TestOverlayReplaces(t *testing.T) {
	f := newHangLoader()
	c := hangCache(t, f)
	k, plain := item(1), item(2)
	gate := make(chan struct{})
	f.overlay[k.Path] = gate
	f.over[k.Path] = 1234
	f.held, f.holdDraw = 1234, make(chan struct{})
	until(t, "base icon", func() bool { return shown(t, c, k) != 0 })
	base := shown(t, c, k)
	until(t, "plain icon", func() bool { return shown(t, c, plain) != 0 })
	close(gate)
	until(t, "overlay known", func() bool {
		if got := shown(t, c, k); got != base {
			t.Fatalf("icon %d while the overlay loads; want %d", got, base)
		}
		e, _ := c.ids.get(k)
		return e.asked
	})
	for range 20 { // its image is not drawn yet
		if got := shown(t, c, k); got != base {
			t.Fatalf("icon %d before the overlay is drawn; want %d", got, base)
		}
		time.Sleep(time.Millisecond)
	}
	close(f.holdDraw)
	until(t, "overlay", func() bool {
		got := shown(t, c, k)
		if got != base && got != 1234 {
			t.Fatalf("icon %d", got)
		}
		return got == 1234
	})
	waitIdle(t, c)
	if got := shown(t, c, plain); got == 0 || got >= 1000 {
		t.Errorf("plain icon %d", got)
	}
	if n := f.count(req{kind: reqOverlay, key: plain}); n != 1 {
		t.Errorf("%d overlay calls", n)
	}
	if n := f.count(req{kind: reqOverlay, key: Key{Ext: ".txt"}}); n != 0 {
		t.Errorf("overlay asked for a type icon")
	}
}

// Hanging requests get replaced workers, up to a limit; one that returns
// ends the surplus worker. No request runs twice.
func TestHungWorkersReplaced(t *testing.T) {
	f := newHangLoader()
	c := hangCache(t, f)
	c.hungAfter = 20 * time.Millisecond
	most := groupWorkers[groupOverlay] + groupExtra[groupOverlay]
	for i := range most + 4 {
		f.overlay[item(i).Path] = make(chan struct{})
	}
	frame := func() {
		c.Update()
		for i := range most + 4 {
			c.Icon(item(i), 16)
		}
	}
	until(t, "all workers hang", func() bool { frame(); return f.overlaysRunning() == most })
	until(t, "idle", func() bool { frame(); return c.Idle() })
	time.Sleep(5 * c.hungAfter)
	frame()
	if n := f.overlaysRunning(); n != most {
		t.Fatalf("%d overlay calls running; want at most %d", n, most)
	}

	// All but one return: the waiting ones run, then the surplus ends.
	f.mu.Lock()
	for i := 1; i < most+4; i++ {
		letGo(f.overlay[item(i).Path])
	}
	f.mu.Unlock()
	live := func() int {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.groups[groupOverlay].live
	}
	until(t, "surplus workers end", func() bool {
		frame()
		return c.Idle() && live() == groupWorkers[groupOverlay]+1 && f.overlaysRunning() == 1
	})
	for i := range most + 4 {
		if n := f.count(req{kind: reqOverlay, key: item(i)}); n != 1 {
			t.Errorf("item %d: %d overlay calls", i, n)
		}
	}
	// The last one returns as well: no extra worker is left.
	f.mu.Lock()
	letGo(f.overlay[item(0).Path])
	f.mu.Unlock()
	until(t, "back to the usual workers", func() bool { frame(); return live() == groupWorkers[groupOverlay] })
}

// When all workers of a group hang, one that returns takes the requests
// still waiting.
func TestHungWorkerGoesOn(t *testing.T) {
	f := newHangLoader()
	c := hangCache(t, f)
	c.hungAfter = 10 * time.Millisecond
	most := groupWorkers[groupItem] + groupExtra[groupItem]
	for i := range most + 2 {
		f.index[item(i).Path] = make(chan struct{})
	}
	for i := range most + 2 {
		c.Icon(item(i), 16)
	}
	started := func() (n int) {
		for i := range most + 2 {
			n += f.count(req{key: item(i)})
		}
		return n
	}
	until(t, "all workers hang", func() bool { return c.Idle() && started() == most })
	f.mu.Lock()
	for i := range most + 2 {
		if f.calls[req{key: item(i)}] > 0 {
			letGo(f.index[item(i).Path])
			break
		}
	}
	f.mu.Unlock()
	until(t, "next request", func() bool { return started() == most+1 })
}

// An item icon that takes long shows the icon of its type; the late one
// replaces it without a gap.
func TestTypeIconAfterDelay(t *testing.T) {
	frames := make(chan struct{}, 100)
	f := newHangLoader()
	c := hangCache(t, f)
	c.invalidate = func() {
		select {
		case frames <- struct{}{}:
		default:
		}
	}
	c.typeAfter = 100 * time.Millisecond
	k := Key{Ext: ".exe", Path: `C:\d\a.exe`}
	gate := make(chan struct{})
	f.index[k.Path] = gate
	start := time.Now()
	if got := shown(t, c, k); got != 0 {
		t.Fatalf("icon %d at once", got)
	}
	// Nothing else asks for a frame: the delay does.
	select {
	case <-frames:
	case <-time.After(5 * time.Second):
		t.Fatal("no frame asked after the delay")
	}
	if d := time.Since(start); d < c.typeAfter {
		t.Fatalf("frame after %v", d)
	}
	until(t, "type icon", func() bool { return shown(t, c, k) != 0 })
	typ := shown(t, c, k)
	f.mu.Lock()
	if want := f.ids[Key{Ext: ".exe"}]; typ != want {
		t.Errorf("icon %d; want that of the type, %d", typ, want)
	}
	f.ids[k], f.held, f.holdDraw = 150, 150, make(chan struct{})
	f.mu.Unlock()
	close(gate)
	until(t, "icon known", func() bool {
		if got := shown(t, c, k); got != typ {
			t.Fatalf("icon %d; want %d until the late one is drawn", got, typ)
		}
		_, ok := c.ids.get(k)
		return ok
	})
	if got := shown(t, c, k); got != typ {
		t.Fatalf("icon %d; want %d until the late one is drawn", got, typ)
	}
	close(f.holdDraw)
	until(t, "late icon", func() bool { return shown(t, c, k) == 150 })
	if n := f.count(req{key: k}); n != 1 {
		t.Errorf("asked %d times", n)
	}
}

// What Forget drops while its request runs is the old state: the result is
// not taken over, and the item asked again.
func TestForgetDropsLateResults(t *testing.T) {
	f := newHangLoader()
	c := hangCache(t, f)
	k := item(1)
	match := func(x Key) bool { return x == k }

	// The overlay of the old state.
	gate := make(chan struct{})
	f.overlay[k.Path] = gate
	f.over[k.Path] = 1111
	until(t, "base icon", func() bool { return shown(t, c, k) != 0 })
	until(t, "overlay running", func() bool { return f.overlaysRunning() == 1 })
	c.Forget(match)
	until(t, "base icon again", func() bool { return shown(t, c, k) != 0 })
	if n := f.count(req{key: k}); n != 2 {
		t.Fatalf("index asked %d times", n)
	}
	if n := f.count(req{kind: reqOverlay, key: k}); n != 1 {
		t.Fatalf("overlay asked %d times at once", n)
	}
	gate2 := make(chan struct{})
	f.mu.Lock()
	f.overlay[k.Path] = gate2
	f.mu.Unlock()
	close(gate)
	until(t, "overlay asked again", func() bool {
		if got := shown(t, c, k); got == 1111 {
			t.Fatal("overlay of the old state")
		}
		return f.count(req{kind: reqOverlay, key: k}) == 2
	})
	f.mu.Lock()
	f.over[k.Path] = 2222
	f.mu.Unlock()
	close(gate2)
	until(t, "new overlay", func() bool { return shown(t, c, k) == 2222 })

	// The index of the old state; its stand-in stays.
	c.typeAfter = 10 * time.Millisecond
	gate, gate2 = make(chan struct{}), make(chan struct{})
	f.mu.Lock()
	f.index[k.Path] = gate
	f.over[k.Path] = 0
	f.ids[k] = 160
	f.mu.Unlock()
	c.Forget(match)
	until(t, "stand-in", func() bool { return shown(t, c, k) != 0 })
	typ := shown(t, c, k)
	calls := f.count(req{key: k})
	c.Forget(match)
	f.mu.Lock()
	f.index[k.Path] = gate2
	f.mu.Unlock()
	close(gate)
	until(t, "asked again", func() bool {
		if got := shown(t, c, k); got != typ {
			t.Fatalf("icon %d; want the stand-in %d", got, typ)
		}
		return f.count(req{key: k}) == calls+1
	})
	for range 10 {
		if got := shown(t, c, k); got != typ {
			t.Fatalf("icon %d; want the stand-in %d", got, typ)
		}
	}
	f.mu.Lock()
	f.ids[k] = 170
	f.mu.Unlock()
	close(gate2)
	until(t, "new icon", func() bool { return shown(t, c, k) == 170 })
}

// The stand-in needs no access to the item; shell objects have none.
func TestStand(t *testing.T) {
	for k, want := range map[Key]Key{
		ItemKey(`R:\`, true):                    {Stock: 9},
		ItemKey(`\\ha`, true):                   {Stock: 16},
		ItemKey(`\\ha\config`, true):            {Dir: true},
		ItemKey(`C:\d`, true):                   {Dir: true},
		ItemKey(`C:\d\A.EXE`, false):            {Ext: ".exe"},
		{Ext: ".lnk", Path: `C:\x.lnk`, Mod: 1}: {Ext: ".lnk"},
		ThisPC:                                  {},
		DisconnectedDrive:                       {},
		{Ext: ".txt"}:                           {},
		FileIconKey(`C:\x.dll`, 3):              {},
	} {
		if got, ok := k.stand(); got != want || ok != (want != Key{}) {
			t.Errorf("%+v: %+v %v, want %+v", k, got, ok, want)
		}
	}
}
