package app

import (
	"context"
	"iter"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
)

// DirSize is the computed size of a folder tree.
type DirSize struct {
	Bytes int64
	Files int64
	Dirs  int64 // subfolders
	Done  bool  // finished; otherwise the numbers so far
	// Incomplete: parts of the tree could not be read; the numbers are a
	// lower bound.
	Incomplete bool
}

// sizeWorkers is how many folder trees are walked at once on each volume: a
// network drive that does not answer holds up only its own.
const sizeWorkers = 2

// sizeProgressEvery is how often a running walk reports its numbers.
var sizeProgressEvery = 100 * time.Millisecond

// DirSizes computes folder sizes in the background and caches them for
// the session; all listers share one. Its methods belong to the UI
// goroutine; workers hand results over through an inbox that Update
// drains.
type DirSizes struct {
	fs         vfs.Provider
	invalidate func()

	m       map[string]*sizeEntry // by pathKey
	changed []string              // paths changed by the last Update

	// Automatic computations (RequestAuto): the folders they were asked
	// for (owner) must be kept (Keep) or they are dropped after
	// autoKeepFor.
	frame    int64
	autoJobs int
	kept     map[string]keptAt // by owner key
	// DriveType classifies the drive of a path (platform.DriveTypeOf;
	// tests replace it). It is called in the background: it can wait for a
	// drive.
	DriveType func(path string) platform.DriveType
	drives    map[string]*sizeDrive // by volume (winpath.VolumeKey)
	dropped   bool                  // jobs were cancelled since the last Update

	mu       sync.Mutex
	queue    []*sizeJob
	running  map[string]int // workers by volume, none with 0
	inbox    []sizeResult
	newTypes map[string]platform.DriveType // answers for drives
}

// sizeDrive is what is known of the type of a drive.
type sizeDrive struct {
	typ    platform.DriveType
	known  bool // typ was answered
	asking bool // a question runs; there is at most one
	// stale: ask again (ForgetDrives). typ holds until the answer; that of a
	// question running since before is out of date.
	stale bool
	at    time.Time // of the last answer
}

// driveAskAgain is how long after Windows did not know the type of a drive
// it is asked again.
var driveAskAgain = 5 * time.Second

type sizeEntry struct {
	path string
	size DirSize
	job  *sizeJob // running or queued, nil when done
}

type sizeJob struct {
	path   string
	vol    string // winpath.VolumeKey of path
	ctx    context.Context
	cancel context.CancelFunc
	// auto: asked for by RequestAuto, droppable; prio orders those (higher
	// first, guarded by mu); owner is the key of the folder showing it.
	auto  bool
	prio  int64
	owner string
}

// autoKeepFor is how long automatic computations of a folder go on after
// the last Keep for it.
var autoKeepFor = 2 * time.Second

// AutoQueueMax caps the folders a lister queues for automatic computation
// beyond the visible ones.
const AutoQueueMax = 2000

// keptAt is when an owner was last kept.
type keptAt struct {
	t     time.Time
	frame int64
}

type sizeResult struct {
	job  *sizeJob
	size DirSize
}

// NewDirSizes creates an empty cache walking folders through p;
// invalidate asks for a frame when results arrive.
func NewDirSizes(p vfs.Provider, invalidate func()) *DirSizes {
	return &DirSizes{fs: p, invalidate: invalidate, m: map[string]*sizeEntry{},
		kept: map[string]keptAt{}, DriveType: platform.DriveTypeOf,
		drives: map[string]*sizeDrive{}, running: map[string]int{}}
}

// AskDrive asks for the type of the drive of dir in the background; Update
// takes the answer. It is asked once per volume, again after ForgetDrives
// and, driveAskAgain later, if Windows did not know it. Call it each frame.
func (s *DirSizes) AskDrive(dir string) {
	if s == nil || dir == "" || IsPseudo(dir) {
		return
	}
	vol := winpath.VolumeKey(dir)
	d := s.drives[vol]
	if d == nil {
		d = &sizeDrive{}
		s.drives[vol] = d
	}
	again := d.stale || d.typ == platform.DriveUnknown && time.Since(d.at) >= driveAskAgain
	if d.asking || d.known && !again {
		return
	}
	d.asking, d.stale = true, false
	typeOf := s.DriveType
	go func() { // a drive that does not answer can hang here
		t := typeOf(dir)
		s.mu.Lock()
		if s.newTypes == nil {
			s.newTypes = map[string]platform.DriveType{}
		}
		s.newTypes[vol] = t
		s.mu.Unlock()
		s.invalidate()
	}()
}

// ForgetDrives has the types of all drives asked for again: a drive was
// added, removed, connected or disconnected, so a letter may mean another
// one. The types known hold until the answers.
func (s *DirSizes) ForgetDrives() {
	for _, d := range s.drives {
		d.stale = true
	}
}

// takeTypes takes over the answers for the types of drives. Sizes on a drive
// whose type changed are those of another drive and dropped.
func (s *DirSizes) takeTypes(types map[string]platform.DriveType) {
	for vol, t := range types {
		d := s.drives[vol]
		d.asking = false
		if d.stale {
			continue // AskDrive asks again
		}
		changed := d.known && d.typ != t
		d.typ, d.known, d.at = t, true, time.Now()
		if changed {
			s.Invalidate(vol + string(filepath.Separator))
		}
		if t == platform.DriveUnknown {
			time.AfterFunc(driveAskAgain, s.invalidate) // a frame to ask in
		}
	}
}

// autoDrive reports whether the drive of dir is a local fixed drive or a
// RAM disk, and whether that is known yet; it asks if needed.
func (s *DirSizes) autoDrive(dir string) (ok, known bool) {
	s.AskDrive(dir)
	d := s.drives[winpath.VolumeKey(dir)]
	if d == nil {
		return false, false
	}
	return d.typ == platform.DriveFixed || d.typ == platform.DriveRAM, d.known
}

// AutoAllowed reports whether folder sizes in dir may be computed
// automatically: only on local fixed drives and RAM disks, and not before
// the type of the drive is known.
func (s *DirSizes) AutoAllowed(dir string) bool {
	if s == nil || IsPseudo(dir) {
		return false
	}
	ok, known := s.autoDrive(dir)
	return known && ok
}

// AutoRefused reports whether folder sizes in dir are never computed
// automatically. While the type of the drive is not known, neither this
// nor AutoAllowed is true: they can be switched on, but nothing runs yet.
func (s *DirSizes) AutoRefused(dir string) bool {
	if s == nil || IsPseudo(dir) {
		return true
	}
	ok, known := s.autoDrive(dir)
	return known && !ok
}

// Keep tells that the automatic computations for the folders in dir are
// still wanted.
func (s *DirSizes) Keep(dir string) { s.kept[pathKey(dir)] = keptAt{time.Now(), s.frame} }

// Frame is a number growing with each Update, for RequestAuto priorities.
func (s *DirSizes) Frame() int64 { return s.frame }

// RequestAuto computes the size of the folder path, shown in the folder
// owner, unless it is known or being computed; prio orders automatic
// computations (higher first) and is raised for a waiting one. They come
// after those asked for by Request and are dropped when owner is not kept.
func (s *DirSizes) RequestAuto(path, owner string, prio int64) {
	k := pathKey(path)
	if e, ok := s.m[k]; ok {
		if j := e.job; j != nil && j.auto {
			s.mu.Lock()
			j.prio = max(j.prio, prio)
			s.mu.Unlock()
		}
		return
	}
	ok := pathKey(owner)
	if _, kept := s.kept[ok]; !kept {
		s.Keep(owner)
	}
	s.start(path, &sizeJob{auto: true, prio: prio, owner: ok})
}

// stale reports whether the owner k was not kept in the last frame and
// for longer than autoKeepFor. Without frames (nothing to show) nothing
// goes stale.
func (s *DirSizes) stale(k string, now time.Time) bool {
	at := s.kept[k]
	return at.frame < s.frame-1 && now.Sub(at.t) >= autoKeepFor
}

// dropStale drops the automatic computations whose folder is no longer
// kept.
func (s *DirSizes) dropStale() {
	now := time.Now()
	if s.autoJobs > 0 {
		for k, e := range s.m {
			if j := e.job; j != nil && j.auto && s.stale(j.owner, now) {
				s.drop(k, e)
			}
		}
	}
	for o := range s.kept {
		if s.stale(o, now) {
			delete(s.kept, o)
		}
	}
}

// DropAuto drops the automatic computations asked for by owner.
func (s *DirSizes) DropAuto(owner string) {
	if s == nil || s.autoJobs == 0 {
		return
	}
	ok := pathKey(owner)
	for k, e := range s.m {
		if j := e.job; j != nil && j.auto && j.owner == ok {
			s.drop(k, e)
		}
	}
}

// pathKey normalizes path for the cache (case-insensitive on Windows).
func pathKey(path string) string { return winpath.Key(filepath.Clean(path)) }

// within reports whether key lies in or below the folder dir (both keys).
func within(key, dir string) bool {
	if key == dir {
		return true
	}
	if !strings.HasPrefix(key, dir) {
		return false
	}
	return strings.HasSuffix(dir, string(filepath.Separator)) || key[len(dir)] == filepath.Separator
}

// Get returns the size of the folder path, computed or being computed.
func (s *DirSizes) Get(path string) (DirSize, bool) {
	if s == nil {
		return DirSize{}, false
	}
	e, ok := s.m[pathKey(path)]
	if !ok {
		return DirSize{}, false
	}
	return e.size, true
}

// Running reports whether the size of path is being computed.
func (s *DirSizes) Running(path string) bool {
	e, ok := s.m[pathKey(path)]
	return ok && e.job != nil
}

// Request computes the size of the folder path, again if it is known
// already; a running computation goes on.
func (s *DirSizes) Request(path string) {
	k := pathKey(path)
	if e, ok := s.m[k]; ok && e.job != nil {
		if e.job.auto { // asked for now: not droppable, first in line
			s.autoJobs--
			s.mu.Lock()
			e.job.auto = false
			if i := slices.Index(s.queue, e.job); i > 0 {
				s.queue = slices.Insert(slices.Delete(s.queue, i, i+1), 0, e.job)
			}
			s.mu.Unlock()
		}
		return
	}
	s.start(path, &sizeJob{})
}

// start queues the computation j for path.
func (s *DirSizes) start(path string, j *sizeJob) {
	j.path, j.vol = path, winpath.VolumeKey(path)
	j.ctx, j.cancel = context.WithCancel(context.Background())
	s.m[pathKey(path)] = &sizeEntry{path: path, job: j}
	s.changed = append(s.changed, path)
	if j.auto {
		s.autoJobs++
	}
	s.mu.Lock()
	if j.auto {
		s.queue = append(s.queue, j)
	} else {
		// before the automatic ones, after earlier requests
		i := slices.IndexFunc(s.queue, func(q *sizeJob) bool { return q.auto })
		if i < 0 {
			i = len(s.queue)
		}
		s.queue = slices.Insert(s.queue, i, j)
	}
	if s.running[j.vol] < sizeWorkers {
		s.running[j.vol]++
		go s.work(j.vol)
	}
	s.mu.Unlock()
}

// Cancel stops the computations of the given folders; what they found so
// far is dropped.
func (s *DirSizes) Cancel(paths []string) {
	for _, p := range paths {
		k := pathKey(p)
		if e, ok := s.m[k]; ok && e.job != nil {
			s.drop(k, e)
		}
	}
}

// Invalidate drops the sizes of path, of the folders below it and of the
// folders above it (their sizes contain it); running computations of
// those stop.
func (s *DirSizes) Invalidate(path string) {
	if s == nil || len(s.m) == 0 {
		return
	}
	pk := pathKey(path)
	for k, e := range s.m {
		if within(k, pk) || within(pk, k) {
			s.drop(k, e)
		}
	}
}

// InvalidateAll is Invalidate for each of paths, going through the sizes
// once.
func (s *DirSizes) InvalidateAll(paths []string) {
	if s == nil || len(s.m) == 0 || len(paths) == 0 {
		return
	}
	at := make(map[string]bool, len(paths)) // the paths
	above := map[string]bool{}              // and all folders above them
	for _, p := range paths {
		k := pathKey(p)
		if at[k] {
			continue
		}
		at[k] = true
		for d := range foldersAbove(k) {
			if above[d] {
				break // so are those above d
			}
			above[d] = true
		}
	}
	for k, e := range s.m {
		if at[k] || above[k] {
			s.drop(k, e)
			continue
		}
		for d := range foldersAbove(k) {
			if at[d] {
				s.drop(k, e)
				break
			}
		}
	}
}

// foldersAbove yields the keys within calls folders above key, from the
// deepest up. Of a volume it yields the root and the bare name.
func foldersAbove(key string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for i := len(key) - 1; i >= 0; i-- {
			if key[i] != filepath.Separator {
				continue
			}
			if i+1 < len(key) && !yield(key[:i+1]) {
				return
			}
			if i > 0 && !yield(key[:i]) {
				return
			}
		}
	}
}

// InvalidateUp drops the sizes of path and of the folders above it, not
// those below: something changed directly in path.
func (s *DirSizes) InvalidateUp(path string) {
	if s == nil || len(s.m) == 0 {
		return
	}
	pk := pathKey(path)
	for k, e := range s.m {
		if within(pk, k) {
			s.drop(k, e)
		}
	}
}

func (s *DirSizes) drop(k string, e *sizeEntry) {
	if e.job != nil {
		e.job.cancel()
		s.dropped = true
		if e.job.auto {
			s.autoJobs--
		}
	}
	delete(s.m, k)
	s.changed = append(s.changed, e.path)
}

// Update takes over the results of the workers. Call once per frame
// before the listers update.
func (s *DirSizes) Update() {
	if s == nil {
		return
	}
	s.changed = s.changed[:0]
	s.frame++
	s.dropStale()
	s.mu.Lock()
	in, types := s.inbox, s.newTypes
	s.inbox, s.newTypes = nil, nil
	if s.dropped {
		// Behind walks that hang they would pile up.
		s.dropped = false
		s.queue = slices.DeleteFunc(s.queue, func(j *sizeJob) bool { return j.ctx.Err() != nil })
	}
	s.mu.Unlock()
	s.takeTypes(types)
	for _, r := range in {
		e, ok := s.m[pathKey(r.job.path)]
		if !ok || e.job != r.job {
			continue // dropped or requested again meanwhile
		}
		e.size = r.size
		if r.size.Done {
			if e.job.auto {
				s.autoJobs--
			}
			e.job = nil
		}
		s.changed = append(s.changed, e.path)
	}
}

// Changed returns the folders whose size changed, appeared or was dropped
// in the last Update (or since, by Request, Cancel and Invalidate).
func (s *DirSizes) Changed() []string {
	if s == nil {
		return nil
	}
	return s.changed
}

// Idle reports whether nothing is computed (tests).
func (s *DirSizes) Idle() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.running) == 0 && len(s.inbox) == 0
}

func (s *DirSizes) post(r sizeResult) {
	s.mu.Lock()
	s.inbox = append(s.inbox, r)
	s.mu.Unlock()
	s.invalidate()
}

// next takes the next computation on the volume vol from the queue (mu
// held), nil if there is none: the earliest asked for by Request, else the
// automatic one with the highest priority. Cancelled ones go first, they end
// at once.
func (s *DirSizes) next(vol string) *sizeJob {
	best := -1
	for i, j := range s.queue {
		if j.vol != vol {
			continue
		}
		if !j.auto || j.ctx.Err() != nil {
			best = i
			break
		}
		if best < 0 || j.prio > s.queue[best].prio {
			best = i
		}
	}
	if best < 0 {
		return nil
	}
	j := s.queue[best]
	s.queue = slices.Delete(s.queue, best, best+1)
	return j
}

// work walks the folders waiting on the volume vol.
func (s *DirSizes) work(vol string) {
	for {
		s.mu.Lock()
		j := s.next(vol)
		if j == nil {
			if s.running[vol]--; s.running[vol] == 0 {
				delete(s.running, vol)
			}
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
		if j.ctx.Err() == nil {
			s.walk(j)
		}
	}
}

// walk adds up the tree of j.path, depth first; links are not followed.
// It reports the numbers so far every sizeProgressEvery and the result at
// the end, unless cancelled.
func (s *DirSizes) walk(j *sizeJob) {
	var size DirSize
	last := time.Now()
	var visit func(dir string)
	visit = func(dir string) {
		var sub []string
		err := s.fs.List(j.ctx, dir, func(b []vfs.Entry) {
			for i := range b {
				e := &b[i]
				switch {
				case e.Attr&vfs.AttrLink != 0:
				case e.IsDir():
					size.Dirs++
					sub = append(sub, filepath.Join(dir, e.Name))
				default:
					size.Files++
					size.Bytes += e.Size
				}
			}
		})
		if err != nil && j.ctx.Err() == nil {
			size.Incomplete = true
		}
		if now := time.Now(); now.Sub(last) >= sizeProgressEvery && j.ctx.Err() == nil {
			last = now
			s.post(sizeResult{job: j, size: size})
		}
		for _, d := range sub {
			if j.ctx.Err() != nil {
				return
			}
			visit(d)
		}
	}
	visit(j.path)
	if j.ctx.Err() != nil {
		return
	}
	size.Done = true
	s.post(sizeResult{job: j, size: size})
}
