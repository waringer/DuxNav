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
	"github.com/waringer/DuxNav/internal/platform/winpath"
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
	// Place is what the list shows at its top, as the UI drew it last; a
	// refresh keeps it.
	Place      Place
	Filter     string
	ShowHidden bool // entries with the hidden attribute
	ShowSystem bool // entries with the system attribute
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
	// Missing: Path was not found, not reachable or denied when the tab was
	// opened, navigated, shown again or refreshed. There are no entries and
	// no watcher, Message stays empty; the UI offers Retry (Refresh), Go up
	// (Up) and closing the tab.
	Missing bool
	// Unreachable: with Missing, Path failed with a network error (drive or
	// server not reachable), not as not found; the reason. Up then opens
	// ThisPC at once: no parent on the network is reachable either.
	Unreachable string
	// BrokenLink: with Missing, Path is a link whose target does not exist;
	// the target.
	BrokenLink string
	// Denied: with Missing, Path exists but may not be listed (no rights).
	Denied bool
	// DeniedLink: with Denied, the link that was opened and led to Path, ""
	// if Path was opened itself.
	DeniedLink string
	// deniedName: with Denied, the entry that gets the cursor once Path can be
	// listed (the file whose path was opened), "" if none.
	deniedName string
	// DeniedAdmin: with Denied, administrator rights (RetryAsAdmin) were not
	// enough either.
	DeniedAdmin bool
	// AdminError: with Denied, why RetryAsAdmin got no administrator rights,
	// "" if it was not tried or the user declined.
	AdminError string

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

	// JobsBusy is JobBusy for many names at once, 0 ≤ i < n (nil: none is
	// busy); JobSeq changes whenever their answers may have changed. Both
	// are optional: without them JobBusy is asked for each name.
	JobsBusy func(n int, name func(i int) string) []bool
	JobSeq   func() uint64

	// OpenAdmin returns a file system that may list the folder dir and those
	// below with administrator rights, until release is called; nil: not
	// supported. It asks the user and blocks meanwhile; it runs in the
	// background and only for RetryAsAdmin. Its errors are ErrAdminDeclined,
	// ErrAdminEnded and ErrAdminOutside besides others.
	OpenAdmin func(ctx context.Context, dir string) (p vfs.Provider, release func(), err error)
	grant     *adminGrant // from OpenAdmin, for Path; nil: none

	// OpenAdminFile opens a file of a folder shown as admin, which programs
	// of the user may be unable to read, instead of Activate; nil: Activate
	// opens it as any other.
	OpenAdminFile func(f AdminFile)

	fs         vfs.Provider
	drivesFor  func() []platform.Drive
	diskFree   func(string) (uint64, uint64, error)
	driveType  func(string) platform.DriveType
	realCase   func(string) string // the path in the case of the system (platform.RealCase)
	invalidate func()
	hist       History
	hasPath    bool
	drives     map[string]platform.Drive
	driveAsks  map[string]driveAsk // rereads of the free space of drives, by root

	st    store
	order []int32
	// rows are the entries the filter lets through; view, the rows shown,
	// leaves out those of collapsed groups (fold). Mostly both are the same
	// slice: only rows is changed, then fold sets view.
	rows []int32
	view []int32
	foldState
	// by is the sort order and view are in now: another than orderSpec
	// while a sort in the background runs. unsorted: they are in no order
	// yet (a large listing that still loads).
	by       SortSpec
	unsorted bool
	groups   groupCache // Groups
	dates    *dateSteps // of the day the listing was last grouped by date, else nil (orderSpec)
	cursorID int32      // entry under the cursor, -1 while the user did not move it
	anchorID int32      // start of range selections, -1 if none
	band     *bandState
	selSeq   uint64     // counts the changes of the selection (setSelected)
	free     freeAnswer // of HasTarget
	filter   viewFilter
	byName   map[string]int32 // built on demand for watcher updates
	// Placeholders by name (SetPlaceholders), true while being resolved;
	// ghostKey is the key of the last SetPlaceholders.
	ghosts    map[string]bool
	ghostKey  uint64
	ghostSync ghostSync

	gen         uint64
	viewGen     uint64
	sortDue     bool       // order still waits for a sort in the background
	linkCounts  linkCounts // hard links of the entries (LinkCount)
	cancel      context.CancelFunc
	loadCtx     context.Context
	watchCancel context.CancelFunc
	suspended   bool   // not visible: no watcher
	deferred    bool   // Path set by Defer, not loaded yet
	deferSelect string // the entry Resume puts the cursor on (Reveal)
	deferFile   bool   // Resume: Path may be a file (loadTarget.fileToFolder)

	// resumeFallback: Resume loads the deferred Path with fallback (Removed
	// while suspended), not as Missing.
	resumeFallback bool

	target      loadTarget
	switched    bool
	wantSelect  string
	wantRow     int    // row for the cursor if wantSelect is gone (refresh), -1 if none
	wantAnchor  anchor // ScrollAnchor once wantSelect is found
	wantPlace   Place  // where the list goes once loaded (refresh)
	keepSel     bool
	await       []string // names to select once they appear (SelectWhenAppears)
	awaitUntil  time.Time
	awaitSeen   uint64         // of expose
	renamed     []renamedEntry // ShowRenamed, waiting for the watcher
	renamedSeen uint64

	// RefreshFree: a reread of the free space is wanted (freeDue), when the
	// last one began, and until when a timer is set to wake the list.
	freeDue    bool
	freeAt     time.Time
	freeWakeAt time.Time
	freeEvery  time.Duration // 0: freeInterval
	freeLoaded time.Time     // when a load last brought the free space
	network    bool          // Path lies on a network drive

	mu      sync.Mutex
	inbox   inbox
	ghostIn *ghostList            // for SyncPlaceholders
	freeIn  map[string]freeResult // rereads of the space by pathKey, for Update
	// freeBusy are the folders and drives (pathKey) whose free space is being reread;
	// true: another reread is wanted, the end of this one wakes the list.
	freeBusy map[string]bool
	calls    []*openCall // not answered by the system, oldest first (BeginOpen)
}

// freeResult is the free space RefreshFree read for path, the folder or a
// drive of load gen.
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
		drivesFor:  newDrives,
		diskFree:   newDiskFree,
		driveType:  newDriveType,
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
func (l *Lister) FilteredOut() int { return l.Dirs + l.Files + len(l.ghosts) - len(l.rows) }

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

// Provider is the file system the lister reads the location shown with.
func (l *Lister) Provider() vfs.Provider { return fsFor(l.fs, l.grant, l.Path) }

// Drive returns drive details for an entry while showing ThisPC.
func (l *Lister) Drive(name string) (platform.Drive, bool) {
	d, ok := l.drives[name]
	return d, ok
}

// Navigate opens path and records the current location in the history. A
// path not found, not reachable or denied is shown as Missing, also in the
// history.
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
// session). If it no longer exists, the lister shows it as Missing; it
// does not look for a file there.
func (l *Lister) Restore(path string) { l.restore(path, false) }

// restore is Restore; with file, a path that is a file opens its folder
// with the cursor on it (a new tab).
func (l *Lister) restore(path string, file bool) {
	path = normalize(path)
	if !l.hasPath {
		l.Path = path // label of a new tab while it loads
	}
	l.load(loadTarget{path: path, missing: true, fileToFolder: file})
}

// Defer remembers path without loading it: the lister loads on Resume. It
// starts suspended, for inactive tabs of a restored session.
func (l *Lister) Defer(path string) {
	l.Path, l.deferSelect, l.deferFile = normalize(path), "", false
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
	if h, ok := l.hist.PeekBackEntry(); ok && h.HasTop && samePath(h.Path, parent) && samePath(h.Name, name) {
		// We came down from parent through this folder: the list as it
		// was there.
		t.anchor = anchor{h.Top, true}
	}
	l.load(t)
}

// Refresh reloads the current location, keeping cursor, selection and
// filter; a location that is gone or denied becomes Missing (also Retry).
func (l *Lister) Refresh() {
	t := loadTarget{path: l.Path, keepSel: true, reselect: l.selectedSet(), refresh: true, missing: true}
	if e, ok := l.CursorEntry(); ok && l.cursorID >= 0 {
		t.selectName = e.Name
	} else if l.deniedName != "" {
		t.selectName, t.keepSel = l.deniedName, false
	}
	l.load(t)
}

// follow goes along with folders moved or renamed: showing one or a folder
// below, the lister reloads at the new place, keeping cursor, selection and
// filter (no history entry: it is the same folder). History and lock path
// are rewritten too. moved tells where a path is now (pathIndex.inOrder or
// atOnce).
func (l *Lister) follow(moved func(string) (string, bool)) {
	l.hist.follow(moved)
	if l.LockPath != "" {
		if np, ok := moved(l.LockPath); ok {
			l.LockPath = np
		}
	}
	np, ok := moved(l.Path)
	if !ok || !l.hasPath && !l.deferred {
		return
	}
	l.Path = np
	if !l.suspended {
		l.Refresh()
	}
	// A suspended or deferred lister loads l.Path on Resume.
}

// removed handles the deletion of the paths in gone by a job: showing one or
// a folder below, the lister loads again with fallback, ending in the
// nearest folder that still exists (the same one if the deletion failed); no
// history entry. A lock on one or below moves to its parent.
func (l *Lister) removed(gone *pathIndex) {
	for next := 0; l.LockPath != ""; {
		_, i, ok := gone.from(l.LockPath, next)
		if !ok {
			break
		}
		// The parent of the deleted path as the lock path spells it.
		base := l.LockPath
		if rest, ok := winpath.CutPrefix(base, strings.TrimRight(gone.moves[i].From, `\/`)); ok {
			base = base[:len(base)-len(rest)]
		}
		l.LockPath, next = Parent(base), i+1
	}
	if !gone.has(l.Path) || !l.hasPath && !l.deferred {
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

// SetSortSpec sorts by s; the grouping stays (SetGroup).
func (l *Lister) SetSortSpec(s SortSpec) { l.setSortSpec(s.keepGroup(l.Sort)) }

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
// So does a request while the folder is still being read: a drive that does
// not answer gets no second read. Cursor and selection stay. In ThisPC it
// rereads all drives that are ready.
func (l *Lister) RefreshFree() {
	l.freeDue = true
	l.tickFree()
}

// RefreshFreeOf is RefreshFree for what is shown of network or of local
// drives only: the folder or, in ThisPC, the drives of that kind.
func (l *Lister) RefreshFreeOf(network bool) {
	switch {
	case !l.HasFreeSpace(network):
	case l.Path == ThisPC:
		l.wantDrives(func(d platform.Drive) bool { return onNetwork(d) == network })
		l.tickFree()
	default:
		l.RefreshFree()
	}
}

// tickFree starts the reread RefreshFree wants if the interval has passed,
// else sets a timer that wakes the list (Update calls tickFree again).
func (l *Lister) tickFree() {
	if l.hasPath && l.Path == ThisPC {
		l.tickDrives()
		return
	}
	if !l.freeDue || !l.HasFreeSpace(l.network) {
		return
	}
	now := time.Now()
	if !l.freeWait(now, l.freeAt) && l.readFree(l.Path, l.Free, l.Total) {
		l.freeDue = false
		l.freeAt = now
	}
}

// freeWait reports whether a reread has to wait because the last one began
// at at; a timer then wakes the list.
func (l *Lister) freeWait(now, at time.Time) bool {
	every := l.freeEvery
	if every == 0 {
		every = freeInterval
	}
	wait := every - now.Sub(at)
	if wait <= 0 {
		return false
	}
	if l.freeWakeAt.Before(now) { // no timer pending
		l.freeWakeAt = now.Add(wait)
		time.AfterFunc(wait, l.invalidate)
	}
	return true
}

// readFree reads the space of path, shown as shownFree and shownTotal, in
// the background for Update. While path is still being read it only notes
// the request and returns false.
func (l *Lister) readFree(path string, shownFree, shownTotal uint64) bool {
	gen, diskFree := l.gen, l.diskFree
	busy := pathKey(path)
	l.mu.Lock()
	if _, ok := l.freeBusy[busy]; ok {
		l.freeBusy[busy] = true
		l.mu.Unlock()
		return false
	}
	if l.freeBusy == nil {
		l.freeBusy = map[string]bool{}
	}
	l.freeBusy[busy] = false
	l.mu.Unlock()
	go func() {
		free, total, err := diskFree(path)
		l.mu.Lock()
		wake := l.freeBusy[busy]
		delete(l.freeBusy, busy)
		// An unchanged value redraws nothing, unless it replaces a result
		// Update has not taken yet.
		_, waiting := l.freeIn[busy]
		if err == nil && gen == l.inbox.gen && (free != shownFree || total != shownTotal || waiting) {
			if l.freeIn == nil {
				l.freeIn = map[string]freeResult{}
			}
			l.freeIn[busy] = freeResult{gen: gen, path: path, free: free, total: total}
			wake = true
		}
		l.mu.Unlock()
		if wake {
			l.invalidate()
		}
	}()
	return true
}

// HasFreeSpace reports whether free space of a network (else local) drive
// is shown that can be reread: of the folder, or in ThisPC of a drive that
// is ready. Not while loading, for a Missing folder or a virtual location.
func (l *Lister) HasFreeSpace(network bool) bool {
	switch {
	case !l.hasPath || l.Loading || l.Missing || IsVirtual(l.Path):
		return false
	case l.Path == ThisPC:
		for _, d := range l.drives {
			if d.Ready && onNetwork(d) == network {
				return true
			}
		}
		return false
	}
	return l.network == network
}

// FreeReadAt is when the free space HasFreeSpace(network) means was last
// read, by a load or by RefreshFree (then the start of the read; in ThisPC
// the latest of these drives).
func (l *Lister) FreeReadAt(network bool) time.Time {
	at := l.freeLoaded
	if l.Path != ThisPC {
		if l.freeAt.After(at) {
			at = l.freeAt
		}
		return at
	}
	for root, a := range l.driveAsks {
		if onNetwork(l.drives[root]) == network && a.at.After(at) {
			at = a.at
		}
	}
	return at
}

// newDiskFree and newDriveType are how new listers read the free space and
// the type of a drive (variables for tests).
var (
	newDiskFree  = platform.DiskFree
	newDriveType = platform.DriveTypeOf
)

// SetDiskSpace replaces how new listers read the free space and the type of
// a drive (tests); nil is the system.
func SetDiskSpace(free func(path string) (free, total uint64, err error), typ func(path string) platform.DriveType) {
	newDiskFree, newDriveType = platform.DiskFree, platform.DriveTypeOf
	if free != nil {
		newDiskFree = free
	}
	if typ != nil {
		newDriveType = typ
	}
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
	l.awaitUntil, l.awaitSeen = time.Now().Add(awaitTimeout), 0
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
	l.renamedSeen = 0
	if !l.Loading && !l.Sorting {
		l.showRenamed()
	}
}

func (l *Lister) showRenamed() {
	names := make([]string, len(l.renamed))
	for i, r := range l.renamed {
		names[i] = r.name
	}
	l.expose(names, &l.renamedSeen)
	now := time.Now()
	l.renamed = slices.DeleteFunc(l.renamed, func(r renamedEntry) bool {
		pos := l.findName(r.name)
		if pos < 0 {
			return now.After(r.until)
		}
		if r.selected {
			l.selectNames(map[string]bool{r.name: true}, l.setAll)
		}
		if r.cursor {
			l.setCursorPos(pos)
		}
		l.noteShown(r.name)
		return true
	})
}

// Awaiting reports whether SelectWhenAppears or ShowRenamed still wait.
func (l *Lister) Awaiting() bool { return len(l.await) > 0 || len(l.renamed) > 0 }

func (l *Lister) selectAwaited() {
	l.expose(l.await, &l.awaitSeen)
	first, found := -1, 0
	var shown []string
	for i, pos := range l.IndexesOf(l.await) {
		if pos >= 0 {
			found++
			shown = append(shown, l.await[i])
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
	l.noteShown(shown...)
	l.ClearSelection()
	l.selectNames(names, l.setAll) // the job's results, maybe still busy
	l.setCursorPos(first)
	l.anchorID = l.cursorID
}

// IndexOf returns the view position of the entry name (exact match first,
// else on Windows ignoring case), or -1.
func (l *Lister) IndexOf(name string) int { return l.findName(name) }

// IndexesOf returns IndexOf for each of names, going through the view once
// or twice, not for each name.
func (l *Lister) IndexesOf(names []string) []int {
	exact := make(map[string]int, len(names))
	for _, n := range names {
		exact[n] = -1
	}
	missing := len(exact)
	for pos, id := range l.view {
		if missing == 0 {
			break
		}
		if p, ok := exact[l.st.entries[id].Name]; ok && p < 0 {
			exact[l.st.entries[id].Name] = pos
			missing--
		}
	}
	var folded map[string]int
	if missing > 0 {
		folded = make(map[string]int, missing)
		var buf []byte
		for n, p := range exact {
			if p < 0 {
				buf = appendPathFold(buf[:0], n)
				folded[string(buf)] = -1
			}
		}
		for pos, id := range l.view {
			buf = appendPathFold(buf[:0], l.st.entries[id].Name)
			if p, ok := folded[string(buf)]; ok && p < 0 {
				folded[string(buf)] = pos
			}
		}
	}
	out := make([]int, len(names))
	for i, n := range names {
		if out[i] = exact[n]; out[i] < 0 {
			out[i] = folded[samePathKey(n)]
		}
	}
	return out
}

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
