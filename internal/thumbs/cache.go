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
// also of several processes, can share a folder.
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
		c.err = fmt.Errorf("thumbnail cache %s: %w", dir, err)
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
	f, err := os.CreateTemp(dir, "*.tmp")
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

// Close waits for counting and pruning, also for a pruning that counting
// starts; afterwards none start any more.
func (c *Cache) Close() {
	c.wg.Wait()
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	c.wg.Wait() // one started between the two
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

// Clear removes all cache files. Thumbnails being made meanwhile are not
// stored; counting and pruning end early. Another program that has the
// folder or a file open (another DuxNav, a virus scanner) makes RemoveAll
// fail, mostly for a moment only; it is tried again a few times. It can
// wait: never call it on the UI goroutine.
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
		err := os.RemoveAll(c.dir)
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
	f, err := os.CreateTemp(dir, "*.tmp")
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

// walk lists the cache files; temporary files left over are removed.
// After a Clear (c.gen is not gen any more) it ends early, as its result
// is dropped. fsMu is held for reading.
func (c *Cache) walk(gen int) []cacheFile {
	if duringWalk != nil {
		duringWalk()
	}
	var files []cacheFile
	filepath.WalkDir(c.dir, func(p string, d fs.DirEntry, err error) error {
		c.mu.Lock()
		cleared := gen != c.gen
		c.mu.Unlock()
		if cleared {
			return filepath.SkipAll
		}
		if err != nil || d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if strings.HasSuffix(p, ".tmp") {
			if time.Since(info.ModTime()) > staleTemp {
				os.Remove(p)
			}
			return nil
		}
		files = append(files, cacheFile{p, info.Size(), info.ModTime()})
		return nil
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
	if gen != c.gen {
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
		if total <= keep {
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
	if gen != c.gen {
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
