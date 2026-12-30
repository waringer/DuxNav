package ui

import (
	"container/list"
	"image"
	"path/filepath"

	"gioui.org/op/paint"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/thumbs"
	"github.com/waringer/DuxNav/internal/vfs"
)

// Limits of the thumbnails in memory.
const (
	thumbMemPixels = 24 << 20 // about 96 MB of RGBA
	thumbMaxFailed = 10000    // remembered failures before they are forgotten
	thumbMaxSizes  = 100000   // remembered sizes of pictures before they are forgotten
	thumbWorkers   = 4
)

// thumbView holds the thumbnails of the tile views and Power: the loader
// that makes them (with the disk cache, once it is open), those drawn
// lately in memory and the files that have none. All of it belongs to the
// UI goroutine.
type thumbView struct {
	loader *thumbs.Loader
	mem    *thumbLRU
	failed map[thumbs.Req]bool // Px 0: for all sizes
	// sizes are those of the pictures (Px 0), zero if unknown; ver changes
	// whenever a height of a tile's picture may change.
	sizes map[thumbs.Req]image.Point
	ver   uint64

	cache    *thumbs.Cache // nil until opened
	setting  string        // thumbnails.cacheDir the cache was opened for
	seq      int           // of the latest open; older ones are dropped
	opening  bool
	err      error // why the cache has no disk
	clearing bool
}

func newThumbView(invalidate func()) thumbView {
	return thumbView{
		loader: thumbs.NewLoader(thumbWorkers, invalidate),
		mem:    newThumbLRU(thumbMemPixels),
		failed: map[thumbs.Req]bool{},
		sizes:  map[thumbs.Req]image.Point{},
	}
}

// close stops the loader and the cache (at exit). It does not wait for
// them: a large cache or a slow drive would keep the process alive.
func (t *thumbView) close() {
	t.loader.Close()
	if t.cache != nil {
		t.cache.Stop()
	}
}

// update takes the thumbnails made since the last frame; once per frame.
func (t *thumbView) update() {
	for _, r := range t.loader.Take() {
		if r.Px == 0 {
			if len(t.sizes) >= thumbMaxSizes {
				clear(t.sizes)
			}
			t.sizes[r.Req] = image.Pt(r.W, r.H) // zero with Err
			t.ver++
			continue
		}
		if r.Err != nil {
			t.ver++ // drawn as a file icon now
			if len(t.failed) >= thumbMaxFailed {
				clear(t.failed)
			}
			k := r.Req
			k.Px = 0
			t.failed[k] = true
			continue
		}
		t.mem.put(r.Req, paint.NewImageOp(r.Img))
	}
}

// icon returns the thumbnail of the file full (entry e) as px×px, or asks
// for it and reports false.
func (t *thumbView) icon(full string, e *vfs.Entry, px int) (paint.ImageOp, bool) {
	r := thumbs.Req{Path: full, Size: e.Size, Mod: e.ModTime}
	if t.failed[r] {
		return paint.ImageOp{}, false
	}
	if _, ok := t.sizes[r]; !ok {
		t.loader.WantSize(r) // the height of its row, before the thumbnail
	}
	r.Px = px
	if op, ok := t.mem.get(r); ok {
		return op, true
	}
	t.loader.Want(r)
	return paint.ImageOp{}, false
}

// height returns the height of the thumbnail of the file full (entry e)
// in a px×px square, px while its size is not known or it has none; it
// asks for nothing.
func (t *thumbView) height(full string, e *vfs.Entry, px int) int {
	r := thumbs.Req{Path: full, Size: e.Size, Mod: e.ModTime}
	if t.failed[r] {
		return px
	}
	return fitHeight(t.sizes[r], px)
}

// fitHeight is the height of a picture of size s in a px×px square, scaled
// down to fit as thumbs does (never up); px if s is unknown.
func fitHeight(s image.Point, px int) int {
	switch {
	case s.X <= 0 || s.Y <= 0 || s.Y >= s.X && s.Y > px:
		return px
	case s.X <= px && s.Y <= px:
		return s.Y
	}
	return max(1, (s.Y*px+s.X/2)/s.X)
}

// thumbHeightVer changes whenever thumbView.height may give another value
// (thumbnails switched on or off included).
func (u *Window) thumbHeightVer() uint64 {
	v := u.thumbView.ver << 1
	if u.settings.Thumbnails.ShowOf() {
		v |= 1
	}
	return v
}

// rowIconHeight is the height of the picture of row i of l in a px×px
// icon (Rows.IconHeight).
func (u *Window) rowIconHeight(l *app.Lister, i, px int) int {
	if i >= l.Len() {
		return px // asked between frames: the listing got shorter since the last one
	}
	e := l.Entry(i)
	if l.Path == app.ThisPC || !u.thumbable(l, i, e) {
		return px
	}
	return u.thumbView.height(l.Join(e.Name), e, px)
}

// idle reports whether no thumbnail is waiting or being made (tests).
func (t *thumbView) idle() bool { return t.loader.Idle() }

// thumbable reports whether row i of l shows a thumbnail: a picture file
// of a folder or of search results in a tile view or Power, with thumbnails
// on. Not files only online (reading would download them), not placeholders.
func (u *Window) thumbable(l *app.Lister, i int, e *vfs.Entry) bool {
	if !u.settings.Thumbnails.ShowOf() || l.View != app.ViewPower && !listMode(l.View).Tiles() {
		return false
	}
	if l.Path == app.ThisPC || app.VirtualKind(l.Path) != app.KindNone && !app.IsSearch(l.Path) {
		return false
	}
	return !e.IsDir() && e.Attr&vfs.AttrOffline == 0 && !l.IsPlaceholder(i) && thumbs.Supported(e.Name)
}

// applyThumbCache opens the cache of the settings on its own goroutine,
// or sets the size of the open one. A folder that cannot be used shows a
// dialog; the thumbnails are then only made, not kept.
func applyThumbCache(u *Window) {
	t := &u.thumbView
	s := u.settings.Thumbnails
	limit := int64(s.CacheSizeOf()) << 20
	if (t.cache != nil || t.opening) && s.CacheDir == t.setting {
		if !t.opening {
			t.cache.SetLimit(limit) // prunes in the background
		}
		return // else the limit is set when it is open
	}
	t.seq++
	seq := t.seq
	t.setting, t.opening = s.CacheDir, true
	go func() {
		dir, err := thumbCacheDir(s.CacheDir)
		var c *thumbs.Cache
		if err != nil {
			c = thumbs.Open("", limit)
		} else {
			c = thumbs.Open(dir, limit)
			err = c.Err()
		}
		u.post(func() {
			if seq != t.seq {
				go c.Close() // a later change is on its way
				return
			}
			if l := int64(u.settings.Thumbnails.CacheSizeOf()) << 20; l != limit {
				c.SetLimit(l) // changed while it was opened
			}
			old := t.cache
			t.cache, t.err, t.opening = c, err, false
			t.loader.SetCache(c)
			if old != nil {
				go old.Close()
			}
			if err != nil {
				u.showError(i18n.T("Thumbnail cache"), i18n.Tf("The thumbnails cannot be kept on disk:\n%v\n\nThey are made each time until another folder is chosen on the page %s of the settings.", err, i18n.T(setPageNames[setPageLister])))
			}
			u.invalidate()
		})
	}()
}

// thumbCacheDir is the folder of the cache for thumbnails.cacheDir
// setting; it reads the disk (a portable installation).
func thumbCacheDir(setting string) (string, error) {
	cfg, err := config.Dir()
	if err != nil {
		return "", err
	}
	cache, err := config.CacheDir()
	if err != nil && setting == "" {
		return "", err
	}
	return thumbs.DirOf(setting, cfg, cache), nil
}

// thumbDirNote says which folder the cache uses, or why none.
func thumbDirNote(u *Window) (string, bool) {
	t := &u.thumbView
	switch {
	case t.opening:
		return i18n.T("Opening the cache…"), false
	case t.err != nil:
		return i18n.Tf("Not kept on disk: %v", t.err), true
	case t.cache != nil && t.cache.Dir() != "":
		return i18n.Tf("In use: %s", filepath.Dir(t.cache.Dir())), false
	}
	return "", false
}

// thumbUsageNote says how full the cache is.
func thumbUsageNote(u *Window) (string, bool) {
	t := &u.thumbView
	switch {
	case t.clearing:
		return i18n.T("Clearing…"), false
	case t.cache == nil || t.cache.Dir() == "":
		return i18n.T("No cache on disk."), false
	}
	return i18n.Tf("%s of %s used.", app.FormatSize(t.cache.Usage()), app.FormatSize(int64(u.settings.Thumbnails.CacheSizeOf())<<20)), false
}

// clearThumbs removes the thumbnails from memory and, in the background,
// from the disk; those on screen are made again.
func (u *Window) clearThumbs() {
	t := &u.thumbView
	t.mem.reset()
	clear(t.failed)
	t.ver++
	c := t.cache
	if c == nil || t.clearing {
		u.invalidate()
		return
	}
	t.clearing = true
	go func() {
		err := c.Clear()
		u.post(func() {
			t.clearing = false
			if err != nil {
				u.thumbsNotCleared(err)
			}
			u.invalidate()
		})
	}()
	u.invalidate()
}

// thumbsNotCleared shows the dialog about a cache that clearThumbs could
// not empty.
func (u *Window) thumbsNotCleared(err error) {
	u.showError(i18n.T("Thumbnail cache"), i18n.Tf("The cache could not be cleared:\n%v", err))
}

// thumbLRU keeps the thumbnails drawn most recently, up to a number of
// pixels.
type thumbLRU struct {
	max, used int
	m         map[thumbs.Req]*list.Element
	l         list.List
}

type thumbItem struct {
	k  thumbs.Req
	op paint.ImageOp
}

func newThumbLRU(maxPixels int) *thumbLRU {
	return &thumbLRU{max: maxPixels, m: map[thumbs.Req]*list.Element{}}
}

func (c *thumbLRU) get(k thumbs.Req) (paint.ImageOp, bool) {
	el, ok := c.m[k]
	if !ok {
		return paint.ImageOp{}, false
	}
	c.l.MoveToFront(el)
	return el.Value.(*thumbItem).op, true
}

func (c *thumbLRU) put(k thumbs.Req, op paint.ImageOp) {
	if el, ok := c.m[k]; ok {
		el.Value.(*thumbItem).op = op
		c.l.MoveToFront(el)
		return
	}
	c.m[k] = c.l.PushFront(&thumbItem{k, op})
	c.used += k.Px * k.Px
	for c.l.Len() > 1 && c.used > c.max {
		el := c.l.Back()
		c.l.Remove(el)
		k := el.Value.(*thumbItem).k
		delete(c.m, k)
		c.used -= k.Px * k.Px
	}
}

func (c *thumbLRU) reset() {
	clear(c.m)
	c.l.Init()
	c.used = 0
}

func (c *thumbLRU) len() int { return c.l.Len() }
