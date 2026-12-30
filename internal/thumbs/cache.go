package thumbs

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
)

// version is the folder below the cache folder; a new layout gets a new
// one.
const version = "v1"

// touchAfter: a hit sets the time of its cache file again at most this
// often; the time is the age for pruning.
const touchAfter = 24 * time.Hour

// staleTemp: a temporary file older than this is left over from a process
// that ended while writing; pruning removes it.
const staleTemp = time.Hour

// tempPattern names the temporary files (os.CreateTemp); isTemp recognizes
// them.
const tempPattern = "duxnav-*.tmp"

// jpegQuality is the quality of the thumbnails without transparency.
const jpegQuality = 85

// DirOf returns the folder of the cache: setting (thumbnails.cacheDir) if
// it is an absolute path, relative to configDir if it is a relative one,
// and the folder "thumbs" in cacheDir (config.CacheDir) if it is empty.
// Environment variables are not replaced.
func DirOf(setting, configDir, cacheDir string) string {
	switch {
	case setting == "":
		return filepath.Join(cacheDir, "thumbs")
	case filepath.IsAbs(setting):
		return filepath.Clean(setting)
	default:
		return filepath.Join(configDir, setting)
	}
}

// Cache keeps thumbnails in a folder on disk, below the folder "v1". A
// thumbnail without transparency is a JPEG file, with it a PNG file; a
// file that cannot be decoded is remembered as an empty ".err" file. The
// total size is held below a limit by removing the oldest files (by their
// modification time, which a hit renews) in the background. Several caches,
// also of several processes, can share a folder. The folder can be one the
// user chose and hold files of others: only what ownDir, isCacheFile and
// isTemp recognize is counted and removed.
type Cache struct {
	dir string // the folder "v1"; "" without disk
	err error  // why there is no disk although a folder was given

	mu      sync.Mutex
	limit   int64
	usage   int64
	counted bool // usage is known (the folder was counted)
	pruning bool
	gen     int // counts Clear; results of older walks and Gets are dropped
	closed  bool
	hits    int
	made    int

	// fsMu keeps Clear apart from everything that has the folder or a file
	// in it open, as Windows does not remove those: load, store, count and
	// prune hold it for reading, Clear for writing while it empties the
	// folder. It is locked before mu.
	fsMu sync.RWMutex

	wg sync.WaitGroup
}

// Open returns the cache in dir with at most limit bytes; dir is made if
// it is missing. If it cannot be made or written, the cache works without
// disk (only making the thumbnails) and Err says why; dir "" is a cache
// without disk on purpose. The size of the files already there is counted
// in the background.
func Open(dir string, limit int64) *Cache {
	c := &Cache{limit: limit}
	if dir == "" {
		return c
	}
	v := filepath.Join(dir, version)
	if err := usable(v); err != nil {
		c.err = i18n.Errorf("thumbnail cache %s: %w", dir, err)
		return c
	}
	c.dir = v
	c.wg.Add(1)
	go c.count(c.gen)
	return c
}

// usable makes dir and writes a file into it.
func usable(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, tempPattern)
	if err != nil {
		return err
	}
	f.Close()
	return os.Remove(f.Name())
}

// Err returns why the cache works without disk, nil if it uses its folder
// or was opened without one.
func (c *Cache) Err() error { return c.err }

// Dir returns the folder of the cache files ("…/v1"), "" without disk.
func (c *Cache) Dir() string { return c.dir }

// Stop makes counting and pruning end after the file they are at and does
// not wait for them; none start any more. It never waits for the disk. The
// process may end at any time then: counting only reads, pruning removes
// whole files, and the next Open counts anew.
func (c *Cache) Stop() {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
}

// Close is Stop and waits until counting and pruning have ended, so that
// nothing of the folder is open any more.
func (c *Cache) Close() {
	c.Stop()
	c.wg.Wait()
}

// ended reports whether a walk started at gen is to end: the cache was
// cleared since or stopped.
func (c *Cache) ended(gen int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return gen != c.gen || c.closed
}

// Stats returns how many Get calls came from the disk (hits, also
// remembered failures) and how many made a thumbnail.
func (c *Cache) Stats() (hits, made int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hits, c.made
}

// Usage returns the size of the cache files in bytes; while they are being
// counted after Open, what was written since.
func (c *Cache) Usage() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.usage
}

// SetLimit sets the largest size in bytes; a smaller one prunes at once
// in the background.
func (c *Cache) SetLimit(limit int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.limit = limit
	c.maybePrune()
}

// clearTries is how often Clear tries to empty the folder, with pauses of
// clearPause, then twice that and so on (0.6 s in all). Variables for the
// tests.
var (
	clearTries = 6
	clearPause = 20 * time.Millisecond
)

// Clear removes all cache files and the folders that are empty then; what is
// not of the cache stays. Thumbnails being made meanwhile are not stored;
// counting and pruning end early. Another program that has a folder or a
// file open (another DuxNav, a virus scanner) makes removing fail, mostly
// for a moment only; it is tried again a few times. It can wait: never call
// it on the UI goroutine.
func (c *Cache) Clear() error {
	if c.dir == "" {
		return nil
	}
	c.mu.Lock()
	c.gen++ // ends a walk that holds fsMu
	c.mu.Unlock()
	c.fsMu.Lock()
	defer c.fsMu.Unlock()
	c.mu.Lock()
	c.gen++ // drops what started since
	c.usage = 0
	c.counted = true
	c.mu.Unlock()
	pause := clearPause
	for try := 1; ; try++ {
		err := c.removeOwn()
		if err == nil {
			break
		}
		if try >= clearTries {
			return err
		}
		time.Sleep(pause)
		pause *= 2
	}
	return os.MkdirAll(c.dir, 0o755)
}

// removeOwn removes the files of the cache, then its folders that are empty.
// It goes on after an error and returns the first one; what is already gone
// is none. fsMu is held for writing.
func (c *Cache) removeOwn() error {
	var first error
	note := func(err error) {
		if first == nil && err != nil && !errors.Is(err, fs.ErrNotExist) {
			first = err
		}
	}
	dirs, err := c.eachOwn(func(p string, _ fs.DirEntry, _ bool) bool {
		note(os.Remove(p))
		return true
	})
	note(err)
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		note(err)
		if err == nil && len(entries) == 0 {
			note(os.Remove(dir))
		}
	}
	return first
}

// Get returns the thumbnail of the file path with the given size and
// modification time, with the longer edge px: from the disk if it is there,
// else made by Make and stored. A failure that comes from the file itself
// (ErrUnsupported) is stored too and returned again without decoding;
// ErrTooLarge and errors reading the file are not.
func (c *Cache) Get(path string, size int64, mod time.Time, px int) (image.Image, error) {
	if px < 1 || px > MaxPx {
		return nil, fmt.Errorf("thumbnail size %d outside 1..%d", px, MaxPx)
	}
	c.mu.Lock()
	gen := c.gen
	c.mu.Unlock()
	var base string
	if c.dir != "" {
		k := key(path, size, mod, px)
		base = filepath.Join(c.dir, k[:2], k)
		if img, err, ok := c.load(base); ok {
			c.count1(&c.hits)
			return img, err
		}
	}
	img, err := Make(path, px)
	c.count1(&c.made)
	switch {
	case err == nil && base == "":
		return img, nil
	case err == nil:
		var buf bytes.Buffer
		ext := ".png"
		if img.Opaque() {
			ext = ".jpg"
			err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality})
		} else {
			err = png.Encode(&buf, img)
		}
		if err == nil {
			c.store(base+ext, buf.Bytes(), gen)
		}
		return img, nil
	case base != "" && errors.Is(err, ErrUnsupported):
		c.store(base+".err", nil, gen)
	}
	return nil, err
}

func (c *Cache) count1(n *int) {
	c.mu.Lock()
	*n++
	c.mu.Unlock()
}

// key is the name of the cache files of a thumbnail.
func key(path string, size int64, mod time.Time, px int) string {
	p := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	h := sha256.New()
	h.Write([]byte(p))
	var b [24]byte
	binary.LittleEndian.PutUint64(b[0:], uint64(size))
	binary.LittleEndian.PutUint64(b[8:], uint64(mod.UnixNano()))
	binary.LittleEndian.PutUint64(b[16:], uint64(px))
	h.Write(b[:])
	switch strings.ToLower(filepath.Ext(p)) {
	case ".bmp", ".dib":
		// Since F26a more of these can be decoded: failures remembered before
		// must not count. Raise it when that happens again.
		h.Write([]byte{1})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// load reads the cache file of base, if there is one (ok); a damaged one
// is removed and counts as none.
func (c *Cache) load(base string) (img image.Image, err error, ok bool) {
	c.fsMu.RLock()
	defer c.fsMu.RUnlock()
	for _, ext := range []string{".jpg", ".png", ".err"} {
		name := base + ext
		data, rerr := os.ReadFile(name)
		if rerr != nil {
			continue
		}
		if ext == ".err" {
			img, err = nil, ErrUnsupported
		} else if img, err = decodeCached(name, data); err != nil {
			os.Remove(name)
			continue
		}
		if st, serr := os.Stat(name); serr == nil && time.Since(st.ModTime()) > touchAfter {
			now := time.Now()
			os.Chtimes(name, now, now)
		}
		return img, err, true
	}
	return nil, nil, false
}

// decodeCached decodes the data of the cache file name.
func decodeCached(name string, data []byte) (img image.Image, err error) {
	defer guard(name, &err)
	img, _, err = image.Decode(bytes.NewReader(data))
	return img, err
}

// beforeStore is called by tests when store starts.
var beforeStore func()

// store writes data to name through a temporary file, so that no other
// cache reads half a file. Errors are dropped: the thumbnail is made again
// next time. gen is that of the Get; after a Clear since, nothing is
// written.
func (c *Cache) store(name string, data []byte, gen int) {
	if beforeStore != nil {
		beforeStore()
	}
	c.fsMu.RLock()
	defer c.fsMu.RUnlock()
	c.mu.Lock()
	cleared := gen != c.gen
	c.mu.Unlock()
	if cleared {
		return
	}
	dir := filepath.Dir(name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	f, err := os.CreateTemp(dir, tempPattern)
	if err != nil {
		return
	}
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil || cerr != nil || os.Rename(f.Name(), name) != nil {
		os.Remove(f.Name())
		return
	}
	c.mu.Lock()
	c.usage += int64(len(data))
	c.maybePrune()
	c.mu.Unlock()
}

// maybePrune starts pruning if the size is known and above the limit;
// c.mu is held.
func (c *Cache) maybePrune() {
	if c.dir == "" || !c.counted || c.pruning || c.closed || c.usage <= c.limit {
		return
	}
	c.pruning = true
	c.wg.Add(1)
	go c.prune(c.gen, c.usage, c.limit)
}

// afterWalk is called by tests after counting (false) or pruning (true)
// has listed the files.
var afterWalk func(pruning bool)

// cacheFile is a file found in the cache folder.
type cacheFile struct {
	path string
	size int64
	mod  time.Time
}

// duringWalk is called by tests when a walk starts.
var duringWalk func()

// isHex reports whether s consists of n lower case hex digits.
func isHex(s string, n int) bool {
	return len(s) == n && strings.Trim(s, "0123456789abcdef") == ""
}

// ownDir reports whether d, an entry of the folder "v1", is a folder of the
// cache. Links and junctions are none (IsDir is false for them). The case
// does not count: where a folder "AB" is there already, Windows puts the
// files of "ab" into it.
func ownDir(d fs.DirEntry) bool {
	return d.IsDir() && isHex(strings.ToLower(d.Name()), 2)
}

// isCacheFile reports whether name in the folder dir is that of a cache
// file: a key with one of the extensions, in the folder of its first digits.
func isCacheFile(dir, name string) bool {
	k, ext, _ := strings.Cut(name, ".")
	return isHex(k, 2*sha256.Size) && k[:2] == strings.ToLower(dir) &&
		(ext == "jpg" || ext == "png" || ext == "err")
}

// isTemp reports whether name is that of a temporary file (tempPattern).
// old accepts those from before the prefix too, which are only a number.
func isTemp(name string, old bool) bool {
	n, ok := strings.CutSuffix(name, ".tmp")
	if !ok {
		return false
	}
	n, prefixed := strings.CutPrefix(n, "duxnav-")
	return (prefixed || old) && n != "" && strings.Trim(n, "0123456789") == ""
}

// eachOwn calls f for the files of the cache, the temporary ones (temp)
// included, until it returns false. Nothing else is touched, and no other
// folder is read. It returns the folders of the cache read and the first
// error of reading one, but goes on after it.
func (c *Cache) eachOwn(f func(p string, d fs.DirEntry, temp bool) bool) (dirs []string, first error) {
	top, first := os.ReadDir(c.dir)
	for _, e := range top {
		p := filepath.Join(c.dir, e.Name())
		if !ownDir(e) {
			// Here only usable writes. Its files from before the prefix are left:
			// a number alone does not say enough outside the folders of the cache.
			if !isLinkOrDir(e) && isTemp(e.Name(), false) && !f(p, e, true) {
				return dirs, first
			}
			continue
		}
		dirs = append(dirs, p)
		entries, err := os.ReadDir(p)
		if first == nil {
			first = err
		}
		for _, d := range entries {
			temp := isTemp(d.Name(), true)
			if isLinkOrDir(d) || !temp && !isCacheFile(e.Name(), d.Name()) {
				continue
			}
			if !f(filepath.Join(p, d.Name()), d, temp) {
				return dirs, first
			}
		}
	}
	return dirs, first
}

// isLinkOrDir reports whether d is a folder or a symbolic link, never a file
// of the cache. Other irregular files count as files: those in a cloud
// folder can be such.
func isLinkOrDir(d fs.DirEntry) bool {
	return d.Type()&(fs.ModeDir|fs.ModeSymlink) != 0
}

// walk lists the cache files; temporary files left over are removed.
// After a Clear or Stop (ended) it ends early, as its result is dropped.
// fsMu is held for reading.
func (c *Cache) walk(gen int) []cacheFile {
	if duringWalk != nil {
		duringWalk()
	}
	var files []cacheFile
	// What cannot be read is left out.
	c.eachOwn(func(p string, d fs.DirEntry, temp bool) bool {
		if c.ended(gen) {
			return false
		}
		info, err := d.Info()
		switch {
		case err != nil:
		case !temp:
			files = append(files, cacheFile{p, info.Size(), info.ModTime()})
		case time.Since(info.ModTime()) > staleTemp:
			os.Remove(p)
		}
		return true
	})
	return files
}

// count sums the sizes of the files in the folder after Open. Files written
// meanwhile into a part already counted are missing until the next
// pruning counts again.
func (c *Cache) count(gen int) {
	defer c.wg.Done()
	var total int64
	c.fsMu.RLock()
	files := c.walk(gen)
	c.fsMu.RUnlock()
	for _, f := range files {
		total += f.size
	}
	if afterWalk != nil {
		afterWalk(false)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if gen != c.gen || c.closed {
		return
	}
	// What was written meanwhile may be counted twice; too much only starts
	// a pruning, which counts again exactly.
	c.usage += total
	c.counted = true
	c.maybePrune()
}

// prune removes the oldest files until 90 % of limit are left. usage is
// the size when it started: what is written meanwhile is added to what is
// left.
func (c *Cache) prune(gen int, usage, limit int64) {
	defer c.wg.Done()
	c.fsMu.RLock()
	files := c.walk(gen)
	if afterWalk != nil {
		afterWalk(true)
	}
	slices.SortFunc(files, func(a, b cacheFile) int { return a.mod.Compare(b.mod) })
	var total int64
	for _, f := range files {
		total += f.size
	}
	keep := limit / 10 * 9
	for _, f := range files {
		if total <= keep || c.ended(gen) {
			break
		}
		if err := os.Remove(f.path); err == nil || errors.Is(err, fs.ErrNotExist) {
			total -= f.size
		}
	}
	c.fsMu.RUnlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pruning = false
	if gen != c.gen || c.closed {
		return
	}
	written := max(0, c.usage-usage)
	c.usage = total + written
	// Again if the limit became smaller or files were written meanwhile;
	// not if only files that cannot be removed are left.
	if c.usage > c.limit && (c.limit < limit || written > 0) {
		c.maybePrune()
	}
}
