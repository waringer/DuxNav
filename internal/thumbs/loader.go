package thumbs

import (
	"image"
	"image/draw"
	"runtime"
	"sync"
	"time"

	xdraw "golang.org/x/image/draw"
)

// maxWaiting is how many requests wait at most; the ones asked least
// recently are dropped (scrolled out of view) and asked again when they
// come back.
const maxWaiting = 512

// Req asks for the thumbnail of a file of the given size and modification
// time (Unix seconds) as a Px×Px square; with Px 0 (WantSize) for the size
// of the picture only.
type Req struct {
	Path string
	Size int64
	Mod  int64
	Px   int
}

// Result is the answer to a Req. For a thumbnail Img is Px×Px with the
// picture at the bottom, in the middle across (transparent around it), W×H
// the size of the picture in it. For a size (Px 0) W×H is the size of the
// picture as shown, Img nil. Img is nil with Err.
type Result struct {
	Req
	Img  *image.RGBA
	W, H int
	Err  error
}

// lreq is the state of a waiting or running request.
type lreq struct {
	frame   uint64 // last frame that asked
	seq     uint64 // order of the asks within the frame
	running bool
}

// Loader makes thumbnails with a few workers, the request asked most
// recently first: those on screen, top down. Want and Take belong to one
// goroutine (the UI's), the rest to any.
type Loader struct {
	invalidate func()

	mu      sync.Mutex
	cond    *sync.Cond
	cache   *Cache
	frame   uint64
	seq     uint64
	pending map[Req]*lreq
	results []Result
	workers int
	live    int
	closed  bool
}

// NewLoader returns a loader with at most workers workers (at least one,
// at most the number of CPUs), without a disk cache until SetCache.
// invalidate (any goroutine) asks for a frame when results wait for Take.
func NewLoader(workers int, invalidate func()) *Loader {
	l := &Loader{
		invalidate: invalidate,
		cache:      Open("", 0),
		pending:    map[Req]*lreq{},
		workers:    max(1, min(workers, runtime.NumCPU())),
	}
	l.cond = sync.NewCond(&l.mu)
	return l
}

// SetCache makes the loader use c for the requests that start from now
// on; nil is no disk cache.
func (l *Loader) SetCache(c *Cache) {
	if c == nil {
		c = Open("", 0)
	}
	l.mu.Lock()
	l.cache = c
	l.mu.Unlock()
}

// Want asks for r, or asks again in this frame if it waits already. Call
// it each frame for the thumbnails on screen.
func (l *Loader) Want(r Req) {
	if r.Px < 1 {
		return
	}
	l.want(r)
}

// WantSize asks for the size of the picture of r (its Px is ignored), the
// same way; sizes come before thumbnails, as they take only the header.
func (l *Loader) WantSize(r Req) {
	r.Px = 0
	l.want(r)
}

func (l *Loader) want(r Req) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return
	}
	l.seq++
	if q := l.pending[r]; q != nil {
		if q.frame != l.frame {
			q.frame, q.seq = l.frame, l.seq
		}
		return
	}
	l.pending[r] = &lreq{frame: l.frame, seq: l.seq}
	if len(l.pending) > maxWaiting {
		l.dropOldest()
	}
	if l.live < l.workers {
		l.live++
		go l.work()
	}
	l.cond.Signal()
}

// Take returns the results since the last call and starts a new frame;
// call it once per frame before Want.
func (l *Loader) Take() []Result {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.frame++
	res := l.results
	l.results = nil
	for _, r := range res {
		delete(l.pending, r.Req)
	}
	return res
}

// Idle reports whether no request waits or runs and no result waits for
// Take.
func (l *Loader) Idle() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.pending) == 0 && len(l.results) == 0
}

// Close stops the workers after their current request.
func (l *Loader) Close() {
	l.mu.Lock()
	l.closed = true
	l.cond.Broadcast()
	l.mu.Unlock()
}

// dropOldest removes the waiting request asked least recently, last in its
// frame. mu is held.
func (l *Loader) dropOldest() {
	var worst Req
	var wq *lreq
	for r, q := range l.pending {
		if !q.running && (wq == nil || q.frame < wq.frame || q.frame == wq.frame && q.seq > wq.seq) {
			worst, wq = r, q
		}
	}
	if wq != nil {
		delete(l.pending, worst)
	}
}

// next returns the waiting request asked most recently, the first one of
// its frame, a size before any thumbnail; mu is held.
func (l *Loader) next() (Req, *lreq) {
	var best Req
	var bq *lreq
	for r, q := range l.pending {
		if q.running {
			continue
		}
		size, bsize := r.Px == 0, bq != nil && best.Px == 0
		if bq == nil || size && !bsize || size == bsize && (q.frame > bq.frame || q.frame == bq.frame && q.seq < bq.seq) {
			best, bq = r, q
		}
	}
	if bq != nil {
		bq.running = true
	}
	return best, bq
}

func (l *Loader) work() {
	for {
		l.mu.Lock()
		r, q := l.next()
		for q == nil && !l.closed {
			l.cond.Wait()
			r, q = l.next()
		}
		if l.closed {
			l.live--
			l.mu.Unlock()
			return
		}
		c := l.cache
		l.mu.Unlock()

		res := Result{Req: r}
		if r.Px == 0 {
			res.W, res.H, res.Err = Size(r.Path)
		} else if img, err := c.Get(r.Path, r.Size, time.Unix(r.Mod, 0), stepOf(r.Px)); err != nil {
			res.Err = err
		} else {
			var in image.Point
			res.Img, in = square(img, r.Px)
			res.W, res.H = in.X, in.Y
		}

		l.mu.Lock()
		l.results = append(l.results, res) // Take removes it from pending
		wake := len(l.results) == 1
		l.mu.Unlock()
		if wake && l.invalidate != nil {
			l.invalidate()
		}
	}
}

// stepOf is the size of the cached thumbnail for a square of px: 256 up to
// 256 px, else MaxPx.
func stepOf(px int) int {
	if px <= 256 {
		return 256
	}
	return MaxPx
}

// square puts img into a px×px square, scaled down to fit it with its
// aspect ratio (never up): at the bottom, so that the name of the tile
// follows right below it, and in the middle across, as Explorer does. It
// returns the size of the picture in the square too.
func square(img image.Image, px int) (*image.RGBA, image.Point) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > px || h > px {
		if w >= h {
			w, h = px, max(1, (h*px+w/2)/w)
		} else {
			w, h = max(1, (w*px+h/2)/h), px
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, px, px))
	r := image.Rect((px-w)/2, px-h, (px-w)/2+w, px)
	if w == b.Dx() && h == b.Dy() {
		draw.Draw(dst, r, img, b.Min, draw.Src)
	} else {
		xdraw.CatmullRom.Scale(dst, r, img, b, xdraw.Src, nil)
	}
	return dst, image.Pt(w, h)
}
