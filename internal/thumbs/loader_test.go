package thumbs

import (
	"fmt"
	"image"
	"image/png"
	"io"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The request asked in the newest frame goes first, the first one of that
// frame; beyond maxWaiting the one asked least recently is dropped.
func TestLoaderOrder(t *testing.T) {
	l := &Loader{pending: map[Req]*lreq{}}
	req := func(n int) Req { return Req{Path: fmt.Sprint(n), Px: 1} }
	l.pending[req(1)] = &lreq{frame: 1, seq: 1}
	l.pending[req(2)] = &lreq{frame: 2, seq: 3}
	l.pending[req(3)] = &lreq{frame: 2, seq: 2}
	l.pending[req(4)] = &lreq{frame: 0, seq: 9}
	var got []string
	for {
		r, q := l.next("")
		if q == nil {
			break
		}
		got = append(got, r.Path)
	}
	if fmt.Sprint(got) != "[3 2 1 4]" {
		t.Fatalf("order %v", got)
	}

	// A size goes before any thumbnail, even one asked later.
	l = &Loader{pending: map[Req]*lreq{}}
	l.pending[req(1)] = &lreq{frame: 5, seq: 1}
	l.pending[Req{Path: "s"}] = &lreq{frame: 1, seq: 9}
	if r, _ := l.next(""); r.Path != "s" {
		t.Fatalf("first %q, want the size", r.Path)
	}

	l = &Loader{pending: map[Req]*lreq{}}
	l.pending[req(1)] = &lreq{frame: 1, seq: 1}
	l.pending[req(2)] = &lreq{frame: 1, seq: 2}
	l.pending[req(3)] = &lreq{frame: 2, seq: 3}
	l.dropOldest()
	if _, ok := l.pending[req(2)]; ok || len(l.pending) != 2 {
		t.Fatalf("dropped the wrong one: %v", l.pending)
	}
}

// take waits for n results.
func take(t *testing.T, l *Loader, n int) []Result {
	t.Helper()
	var res []Result
	for deadline := time.Now().Add(10 * time.Second); len(res) < n; {
		if time.Now().After(deadline) {
			t.Fatalf("%d of %d results", len(res), n)
		}
		res = append(res, l.Take()...)
		time.Sleep(5 * time.Millisecond)
	}
	return res
}

// Pictures on a drive that does not answer hold up only those on it; the
// workers end when nothing waits for them.
func TestLoaderHangingDrive(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("volumes")
	}
	hang := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(hang) }) }
	defer release()
	var slow atomic.Int32
	l := NewLoader(4, nil)
	l.load = func(_ *Cache, r Req) Result {
		if r.Path[0] == 'N' {
			slow.Add(1)
			<-hang
		}
		return Result{Req: r}
	}
	want := func(vol string, n int) {
		for i := range n {
			l.Want(Req{Path: vol + strconv.Itoa(i), Px: 1})
		}
	}
	want(`N:\`, 20)
	for end := time.Now().Add(10 * time.Second); int(slow.Load()) < l.workers; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%d workers", slow.Load())
		}
	}
	want(`C:\`, 10)
	for _, r := range take(t, l, 10) {
		if r.Path[0] != 'C' {
			t.Fatalf("%s is done", r.Path)
		}
	}
	if n := int(slow.Load()); n != l.workers {
		t.Fatalf("%d pictures hang, want %d", n, l.workers)
	}
	live := func(want int) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
			l.mu.Lock()
			n := len(l.live)
			l.mu.Unlock()
			if n == want {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("workers on %d volumes, want %d", n, want)
			}
		}
	}
	live(1)
	l.Close()
	release()
	live(0)
	if n := int(slow.Load()); n != l.workers {
		t.Fatalf("%d pictures read after Close", n-l.workers)
	}
}

// TestSquareSmall: a picture smaller than the square is not scaled up; it
// stands at the bottom, in the middle across.
func TestSquareSmall(t *testing.T) {
	img, in := square(quad(64, 32), 100) // at x 18…81, y 68…99
	if in != image.Pt(64, 32) {
		t.Fatalf("size in the square %v, want 64×32", in)
	}
	if img.RGBAAt(17, 80).A != 0 || img.RGBAAt(82, 80).A != 0 || img.RGBAAt(50, 67).A != 0 ||
		!near(img.At(18, 68), red) || !near(img.At(81, 99), white) {
		t.Fatalf("not at the bottom in the middle: %v %v %v %v %v",
			img.RGBAAt(17, 80), img.RGBAAt(82, 80), img.RGBAAt(50, 67), img.At(18, 68), img.At(81, 99))
	}
}

// The results are px×px squares with the thumbnail at the bottom; a
// damaged file gives an error; SetCache takes effect for what follows.
func TestLoaderResults(t *testing.T) {
	src := t.TempDir()
	p := write(t, src, "a.png", encoded(t, func(w io.Writer) error { return png.Encode(w, quad(400, 200)) }))
	bad := write(t, src, "bad.png", []byte("x"))
	l := NewLoader(2, nil)
	defer l.Close()
	l.Want(Req{Path: p, Size: 1, Mod: 1, Px: 100})
	l.Want(Req{Path: bad, Size: 1, Mod: 1, Px: 100})
	l.WantSize(Req{Path: p, Size: 1, Mod: 1, Px: 100})
	for _, r := range take(t, l, 3) {
		switch {
		case r.Path == p && r.Px == 0:
			if r.Err != nil || r.Img != nil || r.W != 400 || r.H != 200 {
				t.Fatalf("size: %dx%d %v", r.W, r.H, r.Err)
			}
		case r.Path == p:
			if r.W != 100 || r.H != 50 {
				t.Fatalf("picture in the square %dx%d, want 100x50", r.W, r.H)
			}
			if r.Err != nil || r.Img.Bounds().Dx() != 100 || r.Img.Bounds().Dy() != 100 {
				t.Fatalf("%v %v", r.Err, r.Img.Bounds())
			}
			// 100×50 at the bottom: transparent above it, down to the
			// bottom row.
			if r.Img.RGBAAt(50, 10).A != 0 || r.Img.RGBAAt(50, 45).A != 0 || r.Img.RGBAAt(50, 99).A == 0 ||
				!near(r.Img.At(5, 55), red) || !near(r.Img.At(95, 95), white) {
				t.Fatalf("not at the bottom: %v %v %v %v", r.Img.RGBAAt(50, 45), r.Img.RGBAAt(50, 99), r.Img.At(5, 55), r.Img.At(95, 95))
			}
		case r.Path == bad:
			if r.Err == nil {
				t.Fatal("damaged: no error")
			}
		}
	}
	if !l.Idle() {
		t.Fatal("not idle")
	}

	c := Open(t.TempDir(), 1<<30)
	l.SetCache(c)
	l.Want(Req{Path: p, Size: 2, Mod: 1, Px: 300})
	take(t, l, 1)
	finish(c)
	if _, made := c.Stats(); made != 1 || c.Usage() == 0 {
		t.Fatalf("cache not used: made %d, usage %d", made, c.Usage())
	}
	k := key(p, 2, time.Unix(1, 0), MaxPx)
	if _, ok := cacheFiles(t, c)[k+".jpg"]; !ok {
		t.Fatalf("no file of step %d: %v", MaxPx, cacheFiles(t, c))
	}
}
