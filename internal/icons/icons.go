// Package icons loads file icons from the operating system in the
// background and caches them for drawing.
//
// The UI asks only for the icons of rows it draws, each frame anew, so the
// latest requests are the visible ones: workers take them first. An icon
// takes two steps, each its own request: the key resolves to an icon ID
// (many extensions or files share one), then the ID is drawn at a pixel
// size once. An item icon has a third: its overlay, which comes later and
// may never come, as the shell asks other programs for it.
package icons

import (
	"container/list"
	"image"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gioui.org/op/paint"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// Key identifies an icon. Type icons (Path empty) depend on the extension or
// the folder flag only; item icons are asked from the item itself.
type Key struct {
	Ext  string // type icon of a file: lower-case extension with dot, "" for none
	Dir  bool
	Path string // item icon, or the file of Res
	Mod  int64  // item icon: modification time, so a changed file reloads
	Res  int    // icon Res-1 inside file Path (see FileIconKey); 0 for none

	Stock int // stock icon Stock-1 of the shell (SIID_…); 0 for none
}

// DisconnectedDrive is the key of the shell's icon of a disconnected
// network drive (the red cross Explorer shows).
var DisconnectedDrive = Key{Stock: platform.SIIDDriveNetDisabled + 1}

// FileIconKey returns the key of icon index (counted from 0) inside file,
// e.g. an .ico, .exe or .dll.
func FileIconKey(file string, index int) Key { return Key{Path: file, Res: index + 1} }

// perItemExt are file types whose icon is in the file itself or differs per
// file, like Explorer's "%1" icon handlers.
var perItemExt = map[string]bool{
	".exe": true, ".lnk": true, ".ico": true, ".url": true, ".cur": true,
	".ani": true, ".scr": true, ".cpl": true, ".msc": true,
}

// KeyFor returns the key of entry e at path.
func KeyFor(path string, e *vfs.Entry) Key {
	if e.IsDir() {
		if isShare(path) {
			return ItemKey(path, true) // the share icon, as in a server's listing
		}
		return FolderKey(path, e.Attr, e.ModTime)
	}
	ext := strings.ToLower(filepath.Ext(e.Name))
	if perItemExt[ext] || e.Has(vfs.AttrLink) {
		return Key{Ext: ext, Path: path, Mod: e.ModTime}
	}
	return Key{Ext: ext}
}

// isShare reports whether path is a network share itself (\\server\share).
func isShare(path string) bool {
	server, share, ok := vfs.SplitUNC(path)
	if !ok || share == "" {
		return false
	}
	return strings.EqualFold(strings.TrimRight(path, `\`), `\\`+server+`\`+share)
}

// FolderKey returns the key of a folder with attributes attr and
// modification time mod. Read-only or system folders may have their own
// icon (desktop.ini); links get an overlay. Others share the folder icon.
func FolderKey(path string, attr vfs.Attr, mod int64) Key {
	if attr&(vfs.AttrReadOnly|vfs.AttrSystem|vfs.AttrLink) != 0 {
		return Key{Dir: true, Path: path, Mod: mod}
	}
	return Key{Dir: true}
}

// ItemKey returns the key of the item icon of path, e.g. a drive.
func ItemKey(path string, dir bool) Key { return Key{Dir: dir, Path: path} }

// IsDrive reports whether k is the item icon of a drive root (`M:\`).
func (k Key) IsDrive() bool {
	p := k.Path
	return k.Res == 0 && (len(p) == 2 || len(p) == 3 && p[2] == '\\') && p[1] == ':'
}

// IsNetRoot reports whether k is the item icon of a server (`\\server`) or
// share (`\\server\share`), not of a folder on it.
func (k Key) IsNetRoot() bool {
	if k.Res != 0 {
		return false
	}
	_, share, ok := vfs.SplitUNC(k.Path)
	if !ok {
		return false
	}
	p := strings.TrimRight(k.Path, `\`)
	return strings.Count(p, `\`) == 2 && share == "" || strings.Count(p, `\`) == 3 && share != ""
}

// isItem reports whether k is the icon of an item, which is asked from the
// item and may have an overlay.
func (k Key) isItem() bool { return k.Path != "" && k.Res == 0 && k.Stock == 0 }

// stand returns the key of the icon that stands in for item icon k while
// that takes long; it needs no access to the item. There is none for shell
// objects.
func (k Key) stand() (Key, bool) {
	switch {
	case !k.isItem() || strings.HasPrefix(k.Path, "::"):
		return Key{}, false
	case k.IsDrive():
		return Key{Stock: platform.SIIDDriveFixed + 1}, true
	case k.Dir && isServer(k.Path):
		return Key{Stock: platform.SIIDServer + 1}, true
	case k.Dir:
		return Key{Dir: true}, true
	case k.Ext == "":
		return Key{Ext: strings.ToLower(filepath.Ext(k.Path))}, true
	}
	return Key{Ext: k.Ext}, true
}

// isServer reports whether path is a server itself (\\server).
func isServer(path string) bool {
	_, share, ok := vfs.SplitUNC(path)
	return ok && share == ""
}

// ThisPC is the key of the This PC icon.
var ThisPC = Key{Dir: true, Path: "::{20D04FE0-3AEA-1069-A2D8-08002B30309D}"}

// LocationKey returns the key for a lister location: This PC for "", else
// the item icon of the folder (drive, share, known folder or own icon).
func LocationKey(path string) Key {
	if path == "" {
		return ThisPC
	}
	return ItemKey(path, true)
}

// Loader loads icons; its methods run on worker goroutines. Each worker
// calls Thread once before any other method.
type Loader interface {
	Thread() (done func(), err error)
	// Index returns the icon of k without its overlay.
	Index(k Key) (uint32, error)
	// Overlay returns the icon of item k with its overlay, 0 for none. It
	// may hang.
	Overlay(k Key) (uint32, error)
	Image(id uint32, px int) (image.Image, error)
}

// OS returns the loader of the operating system's icons.
func OS() Loader { return osLoader{} }

type osLoader struct{}

func (osLoader) Thread() (func(), error) { return platform.IconThread() }

func (osLoader) Index(k Key) (uint32, error) {
	if k.Stock > 0 {
		id, err := platform.StockIconIndex(k.Stock - 1)
		return uint32(id), err
	}
	if k.Res > 0 {
		id, err := platform.FileIconIndex(k.Path, k.Res-1)
		return uint32(id), err
	}
	if k.Path != "" {
		id, err := platform.IconIndex(k.Path, k.Dir, true)
		return uint32(id), err
	}
	id, err := platform.IconIndex("x"+k.Ext, k.Dir, false) //i18n:skip a file name
	return uint32(id), err
}

func (osLoader) Overlay(k Key) (uint32, error) {
	id, err := platform.IconOverlay(k.Path)
	if err != nil || id.Overlay() == 0 {
		return 0, err
	}
	return uint32(id), nil
}

func (osLoader) Image(id uint32, px int) (image.Image, error) {
	return platform.IconImage(platform.IconID(id), px)
}

const (
	maxIDs    = 4000 // resolved keys
	maxImages = 2000 // drawn icons
	// maxImagePixels caps the drawn icons by area as well (32 MB of RGBA):
	// large icons of the icon views are many times the small ones.
	maxImagePixels = 8 << 20
)

type idEntry struct {
	id      uint32
	err     bool
	typed   bool   // the stand-in was shown
	asked   bool   // the overlay is known
	overlay uint32 // the icon with its overlay; 0 for none
}

type imgKey struct {
	id uint32
	px int
}

type imgEntry struct {
	op paint.ImageOp
	ok bool
}

// Cache hands out icons. Icon and Update belong to the UI goroutine.
type Cache struct {
	loader     Loader
	invalidate func()

	ids    *lru[Key, idEntry]
	images *lru[imgKey, imgEntry]
	frame  uint64

	typeAfter time.Duration // typeIconAfter
	hungAfter time.Duration // hungAfter

	mu      sync.Mutex
	groups  [groupCount]group
	seq     uint64
	results []result
	typeDue bool // the timer for stand-ins runs
	closed  bool
}

// New creates a cache that loads with l. invalidate requests a frame (any
// goroutine) when icons arrived. Workers start with the first request.
func New(l Loader, invalidate func()) *Cache {
	c := &Cache{
		loader:     l,
		invalidate: invalidate,
		ids:        newLRU[Key, idEntry](maxIDs),
		images:     newLRU[imgKey, imgEntry](maxImages),
		typeAfter:  typeIconAfter,
		hungAfter:  hungAfter,
	}
	for i := range c.groups {
		g := &c.groups[i]
		g.workers, g.extra = groupWorkers[i], groupExtra[i]
		g.pending = map[req]*job{}
		g.cond = sync.NewCond(&c.mu)
	}
	c.images.cost = func(k imgKey) int { return k.px * k.px }
	c.images.maxCost = maxImagePixels
	return c
}

// Icon returns the icon of k at px pixels, or false while it loads or if it
// failed to load. An item icon that takes long is replaced by the icon of
// its type until it is there; its overlay follows on its own. Call Icon each
// frame for the icons on screen.
func (c *Cache) Icon(k Key, px int) (paint.ImageOp, bool) {
	if px <= 0 {
		return paint.ImageOp{}, false
	}
	e, ok := c.ids.get(k)
	if !ok {
		return c.unresolved(k, px)
	}
	if e.err {
		return paint.ImageOp{}, false
	}
	if k.isItem() && !e.asked {
		c.request(req{kind: reqOverlay, key: k})
	}
	base, drawn := c.images.get(imgKey{e.id, px})
	if e.overlay != 0 && e.overlay != e.id {
		over, ok := c.images.get(imgKey{e.overlay, px})
		if ok && over.ok {
			return over.op, true
		}
		if !ok {
			c.request(req{kind: reqImage, id: e.overlay, px: px})
			if drawn {
				return base.op, base.ok // until the overlay is drawn
			}
			return c.typed(k, e, px)
		}
	}
	if drawn {
		return base.op, base.ok
	}
	c.request(req{kind: reqImage, id: e.id, px: px})
	return c.typed(k, e, px)
}

// unresolved asks for key k and returns its stand-in if it took too long.
func (c *Cache) unresolved(k Key, px int) (paint.ImageOp, bool) {
	j := c.request(req{kind: reqIndex, key: k})
	s, ok := k.stand()
	if j == nil || !ok || time.Since(j.created) < c.typeAfter {
		return paint.ImageOp{}, false
	}
	j.typed = true
	return c.Icon(s, px)
}

// typed keeps the stand-in of k, if it was shown, until k is drawn.
func (c *Cache) typed(k Key, e idEntry, px int) (paint.ImageOp, bool) {
	if s, ok := k.stand(); ok && e.typed {
		return c.Icon(s, px)
	}
	return paint.ImageOp{}, false
}

// Update takes the loaded icons over; call it once per frame before Icon.
func (c *Cache) Update() {
	c.mu.Lock()
	c.frame++
	all := c.results
	c.results = nil
	res := all[:0]
	for _, r := range all {
		// Pending until now, so Icon does not ask again in between.
		g := &c.groups[r.group()]
		if j := r.job; j.stale && r.kind == reqIndex {
			// Again at once, so a stand-in shown keeps showing.
			g.pending[r.req] = &job{frame: j.frame, seq: j.seq, created: j.created, typed: j.typed, typeDue: j.typeDue}
			g.cond.Signal()
			continue
		}
		delete(g.pending, r.req)
		if !r.job.stale {
			res = append(res, r)
		}
	}
	c.mu.Unlock()
	for _, r := range res {
		switch r.kind {
		case reqImage:
			e := imgEntry{ok: r.img != nil}
			if e.ok {
				e.op = paint.NewImageOp(r.img)
			}
			c.images.put(imgKey{r.id, r.px}, e)
		case reqIndex:
			c.ids.put(r.key, idEntry{id: r.got, err: r.err, typed: r.job.typed})
		case reqOverlay:
			if e, ok := c.ids.get(r.key); ok {
				e.asked, e.overlay = true, r.got
				c.ids.put(r.key, e)
			}
		}
	}
}

// Forget drops the icons whose key matches, so they are asked again: their
// state changed (a network drive was connected). What a request running now
// brings is the old state and dropped too. UI goroutine only.
func (c *Cache) Forget(match func(Key) bool) {
	c.ids.removeIf(match)
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.groups {
		for r, j := range c.groups[i].pending {
			if j.running && r.kind != reqImage && match(r.key) {
				j.stale = true
			}
		}
	}
}

// Idle reports whether no request waits or runs and no result is pending
// for Update. Requests that hang do not count, nor those waiting for a
// worker when all of them hang.
func (c *Cache) Idle() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.results) > 0 {
		return false
	}
	for i := range c.groups {
		g := &c.groups[i]
		if n := len(g.pending); n > g.hung && (g.hung == 0 || g.hung < g.live) {
			return false
		}
	}
	return true
}

// Close stops the workers after their current request.
func (c *Cache) Close() {
	c.mu.Lock()
	c.closed = true
	for i := range c.groups {
		c.groups[i].cond.Broadcast()
	}
	c.mu.Unlock()
}

// lru is a map that forgets the least recently used entries beyond cap
// entries or, with cost set, beyond maxCost.
type lru[K comparable, V any] struct {
	cap     int
	cost    func(K) int // optional
	maxCost int
	used    int // total cost
	m       map[K]*list.Element
	l       list.List
}

type lruItem[K comparable, V any] struct {
	k K
	v V
}

func newLRU[K comparable, V any](cap int) *lru[K, V] {
	return &lru[K, V]{cap: cap, m: map[K]*list.Element{}}
}

func (c *lru[K, V]) get(k K) (V, bool) {
	el, ok := c.m[k]
	if !ok {
		var zero V
		return zero, false
	}
	c.l.MoveToFront(el)
	return el.Value.(*lruItem[K, V]).v, true
}

func (c *lru[K, V]) put(k K, v V) {
	if el, ok := c.m[k]; ok {
		el.Value.(*lruItem[K, V]).v = v
		c.l.MoveToFront(el)
		return
	}
	c.m[k] = c.l.PushFront(&lruItem[K, V]{k, v})
	c.used += c.costOf(k)
	for c.l.Len() > 1 && (c.l.Len() > c.cap || c.cost != nil && c.used > c.maxCost) {
		el := c.l.Back()
		c.l.Remove(el)
		k := el.Value.(*lruItem[K, V]).k
		delete(c.m, k)
		c.used -= c.costOf(k)
	}
}

// removeIf drops the entries whose key matches.
func (c *lru[K, V]) removeIf(match func(K) bool) {
	for k, el := range c.m {
		if match(k) {
			c.l.Remove(el)
			delete(c.m, k)
			c.used -= c.costOf(k)
		}
	}
}

func (c *lru[K, V]) costOf(k K) int {
	if c.cost == nil {
		return 0
	}
	return c.cost(k)
}

func (c *lru[K, V]) len() int { return c.l.Len() }
