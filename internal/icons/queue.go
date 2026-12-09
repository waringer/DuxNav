package icons

import (
	"image"
	"image/draw"
	"sync"
	"time"

	xdraw "golang.org/x/image/draw"
)

const (
	maxQueue = 512 // pending requests per group; the least recent are dropped

	typeIconAfter = 500 * time.Millisecond // then the stand-in of an item icon shows
	hungAfter     = 5 * time.Second        // then another worker takes over
)

// Groups of requests with their own workers, so that none waits for another
// kind that hangs.
const (
	groupType    = iota // type and stock icons, images: never hang
	groupItem           // icons asked from an item or file
	groupOverlay        // overlays of items
	groupCount
)

var (
	groupWorkers = [groupCount]int{groupType: 2, groupItem: 3, groupOverlay: 3}
	groupExtra   = [groupCount]int{groupItem: 8, groupOverlay: 8}
)

type reqKind uint8

const (
	reqIndex   reqKind = iota // resolve key
	reqImage                  // draw id at px
	reqOverlay                // ask the overlay of key
)

// req is one step of loading an icon.
type req struct {
	kind reqKind
	key  Key
	id   uint32
	px   int
}

func (r req) group() int {
	switch {
	case r.kind == reqOverlay:
		return groupOverlay
	case r.kind == reqIndex && r.key.Path != "" && r.key.Stock == 0:
		return groupItem
	}
	return groupType
}

// job is the state of a pending request; mu guards it, except for created
// (fixed) and typed (UI goroutine).
type job struct {
	frame   uint64 // last frame that asked
	seq     uint64 // order within a frame
	created time.Time
	typed   bool // the stand-in was shown
	typeDue bool // a frame was asked for the stand-in
	running bool
	done    bool // the result waits for Update
	hung    bool // running for longer than hungAfter
	stale   bool // forgotten while running
}

type result struct {
	req
	job *job
	got uint32      // index and overlay requests: the icon ID
	img *image.RGBA // image requests; nil on failure
	err bool
}

// group is a queue of requests with its workers.
type group struct {
	workers int // workers for requests that do not hang
	extra   int // further ones while requests hang; 0: no request hangs
	live    int // running workers
	hung    int // requests that hang
	pending map[req]*job
	cond    *sync.Cond
}

// want returns how many workers g should have. Called with mu held.
func (g *group) want() int { return g.workers + min(g.hung, g.extra) }

// grow starts the missing workers of g. Called with mu held.
func (c *Cache) grow(g *group) {
	for g.live < g.want() {
		g.live++
		go c.work(g)
	}
}

// request asks for r, unless it is pending, and returns its state; nil when
// the cache is closed.
func (c *Cache) request(r req) *job {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	g := &c.groups[r.group()]
	if j := g.pending[r]; j != nil {
		j.frame = c.frame
		return j
	}
	c.grow(g)
	c.seq++
	j := &job{frame: c.frame, seq: c.seq, created: time.Now()}
	g.pending[r] = j
	if len(g.pending) > maxQueue {
		g.dropOldest()
	}
	if r.kind == reqIndex && r.key.isItem() && !c.typeDue {
		c.typeDue = true
		time.AfterFunc(c.typeAfter, c.checkTyped)
	}
	g.cond.Signal()
	return j
}

// checkTyped asks for a frame when item icons became due for their
// stand-in. It runs again as long as others may become due.
func (c *Cache) checkTyped() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	due, next := false, time.Duration(0)
	for r, j := range c.groups[groupItem].pending {
		if j.done || j.typeDue || !r.key.isItem() {
			continue
		}
		if left := c.typeAfter - time.Since(j.created); left <= 0 {
			j.typeDue, due = true, true
		} else if next == 0 || left < next {
			next = left
		}
	}
	c.typeDue = next > 0
	if c.typeDue {
		time.AfterFunc(next, c.checkTyped)
	}
	c.mu.Unlock()
	if due && c.invalidate != nil {
		c.invalidate()
	}
}

// dropOldest removes the waiting request asked least recently; it is asked
// again if it comes into view.
func (g *group) dropOldest() {
	var worst req
	var wj *job
	for r, j := range g.pending {
		if !j.running && (wj == nil || j.frame < wj.frame || j.frame == wj.frame && j.seq > wj.seq) {
			worst, wj = r, j
		}
	}
	if wj != nil {
		delete(g.pending, worst)
	}
}

// next returns the waiting request asked most recently, earlier in that
// frame first (rows top down). Called with mu held.
func (g *group) next() (req, *job) {
	var best req
	var bj *job
	for r, j := range g.pending {
		if !j.running && (bj == nil || j.frame > bj.frame || j.frame == bj.frame && j.seq < bj.seq) {
			best, bj = r, j
		}
	}
	if bj != nil {
		bj.running = true
	}
	return best, bj
}

// work runs the requests of g until the cache is closed or, after a request
// that hung, there are workers enough without it.
func (c *Cache) work(g *group) {
	done, terr := c.loader.Thread()
	if done != nil {
		defer done()
	}
	for {
		c.mu.Lock()
		r, j := g.next()
		for j == nil && !c.closed {
			g.cond.Wait()
			r, j = g.next()
		}
		if c.closed {
			c.mu.Unlock()
			return
		}
		c.mu.Unlock()

		var watch *time.Timer
		if g.extra > 0 {
			watch = time.AfterFunc(c.hungAfter, func() { c.hang(g, j) })
		}
		res := result{req: r, job: j, err: terr != nil}
		if terr == nil {
			c.load(&res)
		}
		if watch != nil {
			watch.Stop()
		}

		c.mu.Lock()
		j.done = true
		surplus := false
		if j.hung {
			j.hung = false
			g.hung--
			if surplus = g.live > g.want(); surplus {
				g.live--
			}
		}
		c.results = append(c.results, res) // Update removes it from pending
		wake := len(c.results) == 1
		c.mu.Unlock()
		if wake && c.invalidate != nil {
			c.invalidate()
		}
		if surplus {
			return
		}
	}
}

// hang takes the running j for hung and has another worker replace its own.
func (c *Cache) hang(g *group, j *job) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if j.done || j.hung || c.closed {
		return
	}
	j.hung = true
	g.hung++
	c.grow(g)
}

// load runs the request of res.
func (c *Cache) load(res *result) {
	var err error
	switch res.kind {
	case reqIndex:
		res.got, err = c.loader.Index(res.key)
	case reqOverlay:
		res.got, err = c.loader.Overlay(res.key)
	case reqImage:
		res.img = c.draw(res.id, res.px)
	}
	res.err = err != nil
}

// draw loads icon id and scales it to px×px if needed.
func (c *Cache) draw(id uint32, px int) *image.RGBA {
	src, err := c.loader.Image(id, px)
	if err != nil || src == nil || src.Bounds().Empty() {
		return nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, px, px))
	if src.Bounds().Size() == dst.Bounds().Size() {
		draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Src)
	} else {
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	}
	return dst
}
