// Package app holds the application state. Its types are owned by the UI
// goroutine: methods must only be called from there. Background work
// (listing, sorting, filtering, watching) hands results over through a
// mutex-protected inbox that Update drains once per frame.
package app

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// Above these sizes sorting and filtering run in the background
// (1M entries: sort ~0.5 s).
const (
	syncSortLimit   = 5000
	syncFilterLimit = 50000
)

// Lister is one file list: location, entries, view, selection and history.
//
// Entries live in an append-only store and are addressed by stable ids.
// order holds all live ids sorted; view is order after filtering and is
// what the UI shows. Cursor is a position in view.
type Lister struct {
	Path string
	// Sort is the sort in effect: in a virtual location the one shared by
	// all tabs there (VirtualSort), else the tab's own (TabSort).
	Sort SortSpec
	// VirtualSort holds the sorts of the kinds of virtual locations and of
	// ThisPC (LocationKind), each shared by the tabs; while one shows such a
	// location, its own sort waits in ownSort.
	VirtualSort map[int]*SortSpec
	ownSort     SortSpec
	shared      *SortSpec // the VirtualSort in effect, nil if the tab's own
	Cursor      int
	ScrollTo    int // row to bring into view, -1 if none; consumed by the UI
	// With Anchored, ScrollTo goes ScrollAnchor px below the top of the list
	// (may be negative: Back puts the list as it was); consumed by the UI.
	ScrollAnchor int
	Anchored     bool
	// CursorTop is how far the line of the cursor is below the top of the
	// list, px, as the UI drew it last (HasCursorTop); the history keeps it.
	CursorTop    int
	HasCursorTop bool
	Filter       string
	ShowHidden   bool // entries with the hidden attribute
	ShowSystem   bool // entries with the system attribute
	// FolderSizes computes the sizes of the folders shown automatically
	// (AutoSizes), on local drives.
	FolderSizes bool
	// View is how the UI shows the entries.
	View ViewMode
	// Content changes whenever the entries in the view change (for caches
	// of the UI).
	Content uint64

	Loading bool
	// Stopped: StopLoading ended the last listing early (a search); the
	// entries are those found until then.
	Stopped bool
	search  *SearchReport // of the search being listed or shown, nil if none
	Sorting bool          // view is being rebuilt in the background
	Message string
	// Missing: Path was not found or not reachable when the tab was opened,
	// navigated, shown again or refreshed. There are no entries and no watcher, Message stays empty;
	// the UI offers Retry (Refresh), Go up (Up) and closing the tab.
	Missing bool
	// Unreachable: with Missing, Path failed with a network error (drive or
	// server not reachable), not as not found; the reason. Up then opens
	// ThisPC at once: no parent on the network is reachable either.
	Unreachable string
	// BrokenLink: with Missing, Path is a link whose target does not exist;
	// the target.
	BrokenLink string

	// Totals over all live entries and over the selection.
	Dirs, Files       int
	Bytes             int64
	SelDirs, SelFiles int
	SelBytes          int64
	selDirsSized      int // selected folders with a computed size

	// Automatic folder sizes: all folders queued (autoAll) in the frame
	// autoFrame; autoOff: stopped with Esc until the next load.
	autoAll, autoOff bool
	autoFrame        int64

	Free, Total uint64
	LoadTime    time.Duration

	// WatchFailed is set when the current folder cannot be watched for changes.
	WatchFailed bool

	// Lock keeps the tab at LockPath (see LockMode). With LockHard
	// navigating elsewhere calls OnLocked with the target instead (the
	// workspace opens a new tab).
	Lock     LockMode
	LockPath string
	OnLocked func(path string)

	// Sizes computes and caches folder sizes (shared by all listers; nil:
	// none).
	Sizes *DirSizes

	// OnDirsChanged is called when the watcher saw folders appear, vanish or
	// change in the current location (the folder tree reloads it).
	OnDirsChanged func(path string)

	// JobBusy reports whether the entry name is in use by a job right now
	// (a target or the source of a move); such entries and placeholders are
	// busy (Busy). It reads memory only; nil: none.
	JobBusy func(name string) bool

	fs         vfs.Provider
	drivesFor  func() []platform.Drive
	diskFree   func(string) (uint64, uint64, error)
	realCase   func(string) string // the path in the case of the system (platform.RealCase)
	invalidate func()
	hist       History
	hasPath    bool
	drives     map[string]platform.Drive

	st       store
	order    []int32
	view     []int32
	cursorID int32 // entry under the cursor, -1 while the user did not move it
	anchorID int32 // start of range selections, -1 if none
	band     *bandState
	filter   viewFilter
	byName   map[string]int32 // built on demand for watcher updates
	// Placeholders by name (SetPlaceholders), true while being resolved;
	// ghostKey is the key of the last SetPlaceholders.
	ghosts   map[string]bool
	ghostKey uint64

	gen         uint64
	viewGen     uint64
	linkCounts  linkCounts // hard links of the entries (LinkCount)
	cancel      context.CancelFunc
	loadCtx     context.Context
	watchCancel context.CancelFunc
	suspended   bool   // not visible: no watcher
	deferred    bool   // Path set by Defer, not loaded yet
	deferSelect string // the entry Resume puts the cursor on (Reveal)

	// resumeFallback: Resume loads the deferred Path with fallback (Removed
	// while suspended), not as Missing.
	resumeFallback bool

	target     loadTarget
	switched   bool
	wantSelect string
	wantRow    int    // row for the cursor if wantSelect is gone (refresh), -1 if none
	wantAnchor anchor // ScrollAnchor once wantSelect is found
	keepSel    bool
	await      []string // names to select once they appear (SelectWhenAppears)
	awaitUntil time.Time
	renamed    []renamedEntry // ShowRenamed, waiting for the watcher

	// RefreshFree: a reread of the free space is wanted (freeDue), when the
	// last one began, and until when a timer is set to wake the list.
	freeDue    bool
	freeAt     time.Time
	freeWakeAt time.Time
	freeEvery  time.Duration // 0: freeInterval

	mu     sync.Mutex
	inbox  inbox
	freeIn *freeResult // the reread of the space, for Update
	calls  []*openCall // not answered by the system, oldest first (BeginOpen)
}

// freeResult is the free space RefreshFree read for folder path of load gen.
type freeResult struct {
	gen         uint64
	path        string
	free, total uint64
}

// freeInterval is how often RefreshFree reads the free space at most.
const freeInterval = time.Second

// NewLister creates a lister. invalidate is called from any goroutine
// whenever new data is available and must trigger a redraw.
func NewLister(p vfs.Provider, invalidate func()) *Lister {
	return &Lister{
		fs:         p,
		drivesFor:  platform.Drives,
		diskFree:   platform.DiskFree,
		realCase:   newRealCase,
		invalidate: invalidate,
		ScrollTo:   -1,
		ShowHidden: true,
		ShowSystem: false, // system files only on request
		cursorID:   -1,
		anchorID:   -1,
		wantRow:    -1,
		filter:     viewFilter{vis: Visibility{Hidden: true}},
	}
}

// Len is the number of visible rows.
func (l *Lister) Len() int { return len(l.view) }

// Entry returns the entry shown in row pos.
func (l *Lister) Entry(pos int) *vfs.Entry { return &l.st.entries[l.view[pos]] }

// AllNames returns the names of all live entries, also those hidden by the
// filter or the hidden-files setting.
func (l *Lister) AllNames() []string {
	out := make([]string, 0, len(l.st.entries))
	for id := range l.st.entries {
		if l.st.live(int32(id)) {
			out = append(out, l.st.entries[id].Name)
		}
	}
	return out
}

// IsSelected reports whether row pos is selected.
func (l *Lister) IsSelected(pos int) bool { return l.st.selected(l.view[pos]) }

// FilteredOut is the number of live entries hidden by the filter or the
// hidden-files setting.
func (l *Lister) FilteredOut() int { return l.Dirs + l.Files + len(l.ghosts) - len(l.view) }

// LoadStart is when the current load began; it means something only while
// Loading.
func (l *Lister) LoadStart() time.Time { return l.target.start }

// Opening is the location being loaded while the lister still shows
// another one (no entry of it has come yet: switchToTarget sets Path);
// false otherwise, also while the shown location reloads.
func (l *Lister) Opening() (string, bool) {
	if !l.Loading || l.target.path == l.Path {
		return "", false
	}
	return l.target.path, true
}

// CursorEntry returns the entry under the cursor.
func (l *Lister) CursorEntry() (*vfs.Entry, bool) {
	if l.Cursor < 0 || l.Cursor >= len(l.view) {
		return nil, false
	}
	return l.Entry(l.Cursor), true
}

// Provider is the file system the lister reads.
func (l *Lister) Provider() vfs.Provider { return l.fs }

// Drive returns drive details for an entry while showing ThisPC.
func (l *Lister) Drive(name string) (platform.Drive, bool) {
	d, ok := l.drives[name]
	return d, ok
}

// Navigate opens path and records the current location in the history. A
// path not found or not reachable is shown as Missing, also in the history.
// A file opens its folder with the cursor on it.
func (l *Lister) Navigate(path string) {
	path = normalize(path)
	if l.redirect(path) {
		return
	}
	l.load(loadTarget{path: path, onSwitch: l.pushHistory, missing: true, fileToFolder: true})
}

// Reveal shows the folder of path with the cursor on it, as Up does (a
// search hit in its folder). A deferred lister shows it when it loads.
func (l *Lister) Reveal(path string) {
	dir, name := normalize(filepath.Dir(path)), filepath.Base(path)
	if l.deferred {
		l.Path, l.deferSelect = dir, name
		return
	}
	if l.redirect(dir) {
		return
	}
	l.load(loadTarget{path: dir, selectName: name, onSwitch: l.pushHistory, missing: true})
}

// Restore opens path as the first location of a lister (start path, saved
// session). If it no longer exists, the lister shows it as Missing.
func (l *Lister) Restore(path string) {
	path = normalize(path)
	if !l.hasPath {
		l.Path = path // label of a new tab while it loads
	}
	l.load(loadTarget{path: path, missing: true})
}

// Defer remembers path without loading it: the lister loads on Resume. It
// starts suspended, for inactive tabs of a restored session.
func (l *Lister) Defer(path string) {
	l.Path, l.deferSelect = normalize(path), ""
	l.deferred = true
	l.suspended = true
}

// Deferred reports whether the lister was never loaded (see Defer).
func (l *Lister) Deferred() bool { return l.deferred }

// redirect hands a navigation of a hard locked lister to OnLocked.
func (l *Lister) redirect(path string) bool {
	if l.Lock != LockHard || !l.hasPath || path == l.Path || l.OnLocked == nil {
		return false
	}
	l.OnLocked(path)
	return true
}

func (l *Lister) pushHistory() {
	if l.hasPath {
		l.hist.Push(l.here())
	}
}

// here is the current location for the history: path, the entry under the
// cursor and where its line is in the list.
func (l *Lister) here() HistEntry {
	h := HistEntry{Path: l.Path, Top: l.CursorTop, HasTop: l.HasCursorTop}
	if e, ok := l.CursorEntry(); ok {
		h.Name = e.Name
	}
	return h
}

// returnTo is the target to go back or forward to h, coming from from: the
// cursor on the entry it had, at the same place in the list; with no entry
// on the folder we came from.
func returnTo(h HistEntry, from string) loadTarget {
	t := loadTarget{path: h.Path, selectName: h.Name, missing: true}
	if t.selectName == "" {
		t.selectName = childOf(h.Path, from)
	} else if h.HasTop {
		t.anchor = anchor{h.Top, true}
	}
	return t
}

func (l *Lister) CanBack() bool    { _, ok := l.hist.PeekBack(); return ok }
func (l *Lister) CanForward() bool { _, ok := l.hist.PeekForward(); return ok }
func (l *Lister) CanUp() bool      { return !IsPseudo(l.Path) || IsSearch(l.Path) }

// Back returns to the previous location.
func (l *Lister) Back() { l.BackTo(0) }

// Forward undoes Back.
func (l *Lister) Forward() { l.ForwardTo(0) }

// History lists the back (most recent first) and forward locations.
func (l *Lister) History() (back, forward []string) {
	return l.hist.BackList(), l.hist.ForwardList()
}

// BackTo goes back i+1 steps (index i of the back list from History).
func (l *Lister) BackTo(i int) {
	back := l.hist.BackList()
	if i < 0 || i >= len(back) {
		return
	}
	if l.redirect(back[i]) {
		return
	}
	t := returnTo(l.hist.BackEntry(i), l.Path)
	t.onSwitch = func() { l.hist.GoBackN(l.here(), i+1) }
	l.load(t)
}

// ForwardTo goes forward i+1 steps (index i of the forward list).
func (l *Lister) ForwardTo(i int) {
	fwd := l.hist.ForwardList()
	if i < 0 || i >= len(fwd) {
		return
	}
	if l.redirect(fwd[i]) {
		return
	}
	t := returnTo(l.hist.ForwardEntry(i), l.Path)
	t.onSwitch = func() { l.hist.GoForwardN(l.here(), i+1) }
	l.load(t)
}

// Up opens the parent folder and selects the folder we came from. The
// parent of a drive root is ThisPC. From a Missing location it opens the
// nearest parent that exists, ThisPC if none does, with no history entry.
func (l *Lister) Up() {
	if !l.CanUp() {
		return
	}
	parent, name := parentOf(l.Path)
	if l.redirect(parent) {
		return
	}
	if l.Unreachable != "" {
		l.load(loadTarget{path: ThisPC})
		return
	}
	if l.Missing {
		l.load(loadTarget{path: parent, selectName: name, fallback: true, orThisPC: true})
		return
	}
	t := loadTarget{path: parent, selectName: name, onSwitch: l.pushHistory, missing: true}
	if h, ok := l.hist.PeekBackEntry(); ok && h.HasTop && samePath(h.Path, parent) && strings.EqualFold(h.Name, name) {
		// We came down from parent through this folder: the list as it
		// was there.
		t.anchor = anchor{h.Top, true}
	}
	l.load(t)
}

// Refresh reloads the current location, keeping cursor, selection and
// filter; a location that is gone becomes Missing (also Retry).
func (l *Lister) Refresh() {
	t := loadTarget{path: l.Path, keepSel: true, reselect: l.selectedSet(), refresh: true, missing: true}
	if e, ok := l.CursorEntry(); ok && l.cursorID >= 0 {
		t.selectName = e.Name
	}
	l.load(t)
}

// Moved follows the folder from, moved or renamed to to: showing it or a
// folder below, the lister reloads at the new place, keeping cursor,
// selection and filter (no history entry: it is the same folder). History
// and lock path are rewritten too.
func (l *Lister) Moved(from, to string) { l.MovedAll([]Move{{from, to}}) }

// MovedAll is Moved for folders moved at once (History.MovedAll).
func (l *Lister) MovedAll(moves []Move) {
	l.hist.MovedAll(moves)
	if np, ok := movedAny(l.LockPath, moves); ok && l.LockPath != "" {
		l.LockPath = np
	}
	np, ok := movedAny(l.Path, moves)
	if !ok || !l.hasPath && !l.deferred {
		return
	}
	l.Path = np
	if !l.suspended {
		l.Refresh()
	}
	// A suspended or deferred lister loads l.Path on Resume.
}

// Removed handles the deletion of p by a job: showing p or a folder below,
// the lister loads again with fallback, ending in the nearest folder that
// still exists (the same one if the deletion failed); no history entry. A
// lock on p or below moves to the parent of p.
func (l *Lister) Removed(p string) {
	if _, ok := movedPath(l.LockPath, p, p); ok && l.LockPath != "" {
		// The parent of p as the lock path spells it.
		base := l.LockPath
		if f := strings.TrimRight(p, `\/`); len(base) > len(f) {
			base = base[:len(f)]
		}
		l.LockPath = Parent(base)
	}
	if _, ok := movedPath(l.Path, p, p); !ok || !l.hasPath && !l.deferred {
		return
	}
	if l.suspended {
		l.deferred, l.resumeFallback = true, true // Resume loads with fallback
		return
	}
	t := loadTarget{path: l.Path, keepSel: true, reselect: l.selectedSet(), fallback: true}
	if e, ok := l.CursorEntry(); ok && l.cursorID >= 0 {
		t.selectName = e.Name
	}
	l.load(t)
}

// SetSort sorts by key only; selecting the current first key again flips
// the direction (see SortSpec.Clicked).
func (l *Lister) SetSort(key SortKey) { l.setSortSpec(l.Sort.Clicked(key)) }

// AddSort adds key as a further sort level or flips it (see
// SortSpec.Added).
func (l *Lister) AddSort(key SortKey) { l.setSortSpec(l.Sort.Added(key)) }

// SetSortSpec sorts by s (the "Sort by" menu).
func (l *Lister) SetSortSpec(s SortSpec) { l.setSortSpec(s) }

func (l *Lister) setSortSpec(s SortSpec) {
	l.Sort = s
	if l.shared != nil {
		*l.shared = s
	}
	if l.Loading && len(l.order) > syncSortLimit {
		return // sorted once loading is done
	}
	l.recompute(true)
}

// SetFilter changes the quick filter text.
func (l *Lister) SetFilter(s string) {
	if s == l.Filter {
		return
	}
	l.Filter = s
	l.filter.m = newMatcher(s, false)
	l.recompute(false)
}

// AdvFilter returns the advanced filter of the tab.
func (l *Lister) AdvFilter() AdvFilter { return l.filter.adv }

// SetAdvFilter changes the advanced filter of the tab; unlike the quick
// filter it stays when the tab goes to another folder.
func (l *Lister) SetAdvFilter(f AdvFilter) {
	if f.Equal(l.filter.adv) {
		return
	}
	l.filter.adv = f
	l.recompute(false)
}

// Visibility returns which hidden and system entries the lister shows.
func (l *Lister) Visibility() Visibility {
	return Visibility{Hidden: l.ShowHidden, System: l.ShowSystem}
}

// SetShowHidden shows or hides entries with the hidden attribute.
func (l *Lister) SetShowHidden(on bool) {
	if on == l.ShowHidden {
		return
	}
	l.ShowHidden = on
	l.filter.vis = l.Visibility()
	l.recompute(false)
}

// SetShowSystem shows or hides entries with the system attribute.
func (l *Lister) SetShowSystem(on bool) {
	if on == l.ShowSystem {
		return
	}
	l.ShowSystem = on
	l.filter.vis = l.Visibility()
	l.recompute(false)
}

// RefreshFree asks for a reread of the free and total space of the volume
// of the folder shown (after a file of a job was written or removed). The
// disk is read in the background, at most once per freeInterval; a request
// within the interval waits for its end, so the last state is read too.
// Cursor and selection stay.
func (l *Lister) RefreshFree() {
	l.freeDue = true
	l.tickFree()
}

// tickFree starts the reread RefreshFree wants if the interval has passed,
// else sets a timer that wakes the list (Update calls tickFree again).
func (l *Lister) tickFree() {
	if !l.freeDue || l.Loading || !l.hasPath || IsPseudo(l.Path) {
		return
	}
	every := l.freeEvery
	if every == 0 {
		every = freeInterval
	}
	now := time.Now()
	if wait := every - now.Sub(l.freeAt); wait > 0 {
		if l.freeWakeAt.Before(now) { // no timer pending
			l.freeWakeAt = now.Add(wait)
			time.AfterFunc(wait, l.invalidate)
		}
		return
	}
	l.freeDue = false
	l.freeAt = now
	path, gen, diskFree := l.Path, l.gen, l.diskFree
	go func() {
		free, total, err := diskFree(path)
		if err != nil {
			return
		}
		l.mu.Lock()
		l.freeIn = &freeResult{gen: gen, path: path, free: free, total: total}
		l.mu.Unlock()
		l.invalidate()
	}()
}

// newRealCase is how new listers find the case of the system for a path
// (a variable for tests).
var newRealCase = platform.RealCase

// SetRealCase replaces how new listers find the case of the system for a
// path: tests compare with the paths they built, whatever case the disk
// stores (the temp folder may be stored in another case than TEMP names).
func SetRealCase(f func(path string) string) { newRealCase = f }

// awaitTimeout limits how long SelectWhenAppears waits for the watcher.
const awaitTimeout = 3 * time.Second

// SelectWhenAppears selects names (and puts the cursor on the first) as
// soon as all of them are in the view, e.g. the results of a file operation
// that the watcher reports a moment later. After a timeout it selects
// those that are there. An entry hidden by the filter is not waited for.
func (l *Lister) SelectWhenAppears(names []string) {
	l.await = slices.Clone(names)
	l.awaitUntil = time.Now().Add(awaitTimeout)
	if !l.Loading && !l.Sorting {
		l.selectAwaited()
	}
}

// renamedEntry is the new name of an entry renamed by us, waiting to
// appear in the view.
type renamedEntry struct {
	name             string
	selected, cursor bool
	until            time.Time
}

// ShowRenamed waits for name, the new name of a renamed entry, but unlike
// SelectWhenAppears keeps the selection: the entry is added to it if
// selected is set, and gets the cursor if cursor is set. Several renames
// may wait at the same time (renaming one entry after the other).
func (l *Lister) ShowRenamed(name string, selected, cursor bool) {
	l.renamed = append(l.renamed, renamedEntry{name, selected, cursor, time.Now().Add(awaitTimeout)})
	if !l.Loading && !l.Sorting {
		l.showRenamed()
	}
}

func (l *Lister) showRenamed() {
	now := time.Now()
	l.renamed = slices.DeleteFunc(l.renamed, func(r renamedEntry) bool {
		pos := l.findName(r.name)
		if pos < 0 {
			return now.After(r.until)
		}
		if r.selected {
			l.selectNames(map[string]bool{r.name: true}, l.setSelected)
		}
		if r.cursor {
			l.setCursorPos(pos)
		}
		return true
	})
}

// Awaiting reports whether SelectWhenAppears or ShowRenamed still wait.
func (l *Lister) Awaiting() bool { return len(l.await) > 0 || len(l.renamed) > 0 }

func (l *Lister) selectAwaited() {
	first, found := -1, 0
	for _, n := range l.await {
		if pos := l.findName(n); pos >= 0 {
			found++
			if first < 0 {
				first = pos
			}
		}
	}
	if found < len(l.await) && time.Now().Before(l.awaitUntil) {
		return
	}
	names := make(map[string]bool, len(l.await))
	for _, n := range l.await {
		names[n] = true
	}
	l.await = nil
	if found == 0 {
		return
	}
	l.ClearSelection()
	l.selectNames(names, l.setSelected) // the job's results, maybe still busy
	l.setCursorPos(first)
	l.anchorID = l.cursorID
}

// IndexOf returns the view position of the entry name (exact match first,
// else ignoring case), or -1.
func (l *Lister) IndexOf(name string) int { return l.findName(name) }

// switchSort takes the shared sort of a kind of virtual locations when the
// lister enters one (or one of another kind) and gives the tab its own sort
// back when it leaves.
func (l *Lister) switchSort() {
	want := l.VirtualSort[LocationKind(l.Path)]
	switch {
	case want == l.shared:
	case want == nil:
		l.Sort, l.shared = l.ownSort, nil
	case l.shared == nil:
		l.ownSort, l.Sort, l.shared = l.Sort, *want, want
	default:
		l.Sort, l.shared = *want, want
	}
}

// TabSort is the tab's own sort, also while it shows a virtual location
// (saved with the session, taken by tabs opened from it).
func (l *Lister) TabSort() SortSpec {
	if l.shared != nil {
		return l.ownSort
	}
	return l.Sort
}
