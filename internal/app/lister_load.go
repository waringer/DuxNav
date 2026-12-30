package app

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
)

type loadTarget struct {
	path       string
	selectName string
	keepSel    bool            // move the cursor only, keep the selection
	reselect   map[string]bool // names to select again (refresh)
	onSwitch   func()
	fallback   bool // on "not found" try the parent folders
	missing    bool // on "not found" or a network error show path as Missing, not as an error
	orThisPC   bool // on "not found" after the fallback, ThisPC (Up from Missing)
	refresh    bool // the same location again: keep the scroll position and cursor row
	admin      bool // get administrator rights for path first (RetryAsAdmin)
	// fileToFolder: if path is a file, show its folder with the cursor on
	// it (a file path typed in the path bar, Go PATH=file).
	anchor       anchor // for the entry of selectName
	fileToFolder bool
	start        time.Time
}

// anchor is where the line of the cursor goes, px below the top of the
// list (Back, Forward, Up: as it was).
type anchor struct {
	top int
	on  bool
}

// Place is a scroll position: the line of row Row is Top px below the top
// of the list (mostly 0 or less). Not OK: unknown.
type Place struct {
	Row, Top int
	OK       bool
}

// inbox is written by background goroutines and drained by Update.
type inbox struct {
	gen         uint64
	pending     []vfs.Entry
	pendingKeys []NameKey // sort keys of pending
	done        bool
	err         error
	report      error       // err as the user reads it (describeError), made by the loader
	unreachable error       // err is a network error: its reason (netReason)
	brokenLink  string      // err is not found for a link: its target
	denied      bool        // err is missing rights for a folder
	deniedLink  string      // denied: the link followed to the folder, "" if none
	deniedAdmin bool        // denied: also with administrator rights
	adminErr    error       // denied: why there are no administrator rights
	adminEnded  bool        // the grant used works no longer
	grant       *adminGrant // administrator rights for the location, new
	loadTime    time.Duration
	free, total uint64
	network     bool // the folder listed lies on a network drive
	drives      map[string]platform.Drive
	retarget    bool // fallback, a followed link or a file: the loader switched to path
	path        string
	selectName  string // retarget to the folder of a file: its name
	realPath    string // the folder listed in the case of the system, if that differs
	view        *viewResult
	message     error  // for Lister.Message
	follow      string // a shortcut to a folder: navigate there
	watch       []watchUpdate
	watchErr    error
	gone        bool // the watcher ended because the folder is gone
	stopped     bool // StopLoading ended the listing: what came so far stays
	closed      bool // the loader of gen may deliver nothing more (StopLoading)
}

func (l *Lister) load(t loadTarget) {
	if l.cancel != nil {
		l.cancel()
	}
	l.stopWatch()
	l.deferred, l.deferSelect = false, ""
	l.gen++
	gen := l.gen
	ctx, cancel := context.WithCancel(context.Background())
	l.search = nil
	if IsSearch(t.path) {
		l.search = &SearchReport{}
		ctx = WithSearchReport(ctx, l.search)
	}
	l.cancel = cancel
	l.loadCtx = ctx
	t.start = time.Now()
	l.target = t
	l.switched = false
	l.Loading = true
	l.Stopped = false
	l.Message = ""

	l.mu.Lock()
	l.takeGrant().end()
	l.inbox = inbox{gen: gen}
	l.mu.Unlock()

	p, drivesFor, diskFree, driveType, realCase := l.fs, l.drivesFor, l.diskFree, l.driveType, l.realCase
	grant, oldLink := l.grant, l.DeniedLink
	go func() {
		kc := newNameCollator() // this goroutine computes the sort keys
		var (
			err         error
			report      error
			unreachable error
			brokenLink  string
			denied      bool
			deniedLink  string
			deniedAdmin bool
			adminErr    error
			adminEnded  bool
			drives      map[string]platform.Drive
			free, total uint64
			network     bool
			realPath    string
		)
		var aerr error
		if t.admin {
			var g *adminGrant
			if g, aerr = l.openAdmin(ctx, gen, t.path); g != nil {
				grant = g
			}
			if ctx.Err() != nil {
				return
			}
		}
		if aerr != nil { // still denied, as before
			err, denied, deniedLink = &fs.PathError{Op: "open", Path: t.path, Err: fs.ErrPermission}, true, oldLink
			if !errors.Is(aerr, ErrAdminDeclined) {
				adminErr = aerr
			}
		} else if t.path == ThisPC {
			ds := drivesFor()
			drives = make(map[string]platform.Drive, len(ds))
			es := make([]vfs.Entry, 0, len(ds))
			for _, d := range ds {
				drives[d.Root] = d
				es = append(es, driveEntry(d))
			}
			l.push(gen, es, kc)
		} else {
			path := t.path
			linkFrom, follows := "", 0 // the first link followed, and how many
			for {
				err = fsFor(p, grant, path).List(ctx, path, func(b []vfs.Entry) { l.push(gen, b, kc) })
				if err == nil || ctx.Err() != nil {
					break
				}
				// A file: its folder, with the cursor on it.
				if t.fileToFolder && path == t.path && !platform.IsNetworkError(err) && !IsVirtual(path) {
					if dir, name := parentOf(path); dir != ThisPC && name != "" {
						if e, serr := fsFor(p, grant, path).Stat(dir, name); serr == nil && !e.IsDir() {
							path = dir
							l.retargetSelect(gen, path, name)
							if !t.admin {
								continue
							}
							// Only the helper could tell that it is a file: the
							// rights are for its folder then.
							var g *adminGrant
							if g, aerr = l.openAdmin(ctx, gen, path); g != nil {
								grant = g
								continue
							}
							if ctx.Err() != nil {
								return
							}
							err = &fs.PathError{Op: "open", Path: path, Err: fs.ErrPermission}
							if !errors.Is(aerr, ErrAdminDeclined) {
								adminErr = aerr
							}
							break
						}
					}
				}
				// A link that may not be listed (the compatibility junctions
				// of the profile deny it) is shown as its target.
				if errors.Is(err, fs.ErrPermission) && follows < maxLinkFollows {
					if target := linkTarget(path); target != "" {
						if linkFrom == "" {
							linkFrom = path
						}
						follows++
						path = target
						l.retarget(gen, path)
						continue
					}
				}
				// A network error is no missing folder: the parents are not
				// reachable either (and each try may take seconds).
				// A search whose folder is gone shows that, it does not
				// fall back to the folder's parents.
				if !t.fallback || !errors.Is(err, fs.ErrNotExist) || platform.IsNetworkError(err) || IsVirtual(path) {
					break
				}
				parent, _ := parentOf(path)
				if parent == ThisPC || parent == path {
					break // finishLoad falls back to ThisPC
				}
				path = parent
				l.retarget(gen, path)
			}
			switch {
			case err == nil && IsVirtual(path):
			case err == nil:
				free, total, _ = diskFree(path)
				network = driveType(path) == platform.DriveNetwork
				// After the listing, so the entries do not wait for it.
				if r := realCase(path); r != path && samePath(r, path) {
					realPath = r
				}
			case IsSearch(path):
				report = searchError(path, err)
			case IsVirtual(path):
				report = i18n.Errorf("Cannot read the Recycle Bin: %v", err)
			case platform.IsNetworkError(err):
				unreachable = netReason(err)
				report = UnreachableError(path, err)
			default:
				// Reads the disk: here, not in finishLoad. A followed link is
				// named with its target.
				from := path
				if linkFrom != "" {
					from = linkFrom
				}
				target, lerr := readLink(from)
				if lerr != nil {
					target = ""
				}
				report = describeLinkError(from, target, err)
				switch {
				case errors.Is(err, fs.ErrPermission):
					denied = true
					adminEnded = errors.Is(err, ErrAdminEnded)
					deniedAdmin = grant.covers(path) && !adminEnded && !errors.Is(err, ErrAdminOutside)
					if linkFrom != path { // not a link to itself
						deniedLink = linkFrom
					}
				case errors.Is(err, fs.ErrNotExist):
					brokenLink = target
				}
			}
		}
		if ctx.Err() != nil {
			return
		}
		l.mu.Lock()
		if l.inbox.gen == gen && !l.inbox.closed {
			l.inbox.done = true
			l.inbox.err, l.inbox.report, l.inbox.unreachable, l.inbox.brokenLink = err, report, unreachable, brokenLink
			l.inbox.denied, l.inbox.deniedLink = denied, deniedLink
			l.inbox.deniedAdmin, l.inbox.adminErr, l.inbox.adminEnded = deniedAdmin, adminErr, adminEnded
			l.inbox.loadTime = time.Since(t.start)
			l.inbox.free, l.inbox.total = free, total
			l.inbox.network = network
			l.inbox.drives = drives
			l.inbox.realPath = realPath
		}
		l.mu.Unlock()
		l.invalidate()
	}()
}

// retarget tells the UI goroutine that the loader of gen switched to path.
func (l *Lister) retarget(gen uint64, path string) { l.retargetSelect(gen, path, "") }

// retargetSelect is retarget with the cursor on name in path ("" none).
func (l *Lister) retargetSelect(gen uint64, path, name string) {
	l.mu.Lock()
	if l.inbox.gen == gen && !l.inbox.closed {
		l.inbox.retarget, l.inbox.path, l.inbox.selectName = true, path, name
	}
	l.mu.Unlock()
}

// maxLinkFollows limits how many links a load follows (a link may lead to
// itself).
const maxLinkFollows = 8

// linkTarget returns the folder the symbolic link or junction path leads
// to, or "" if path is no link or its target cannot be told (see
// winpath.Resolve). It reads the disk: not on the UI goroutine.
func linkTarget(path string) string {
	t, err := readLink(path)
	if err != nil || t == "" {
		return ""
	}
	full, ok := winpath.Resolve(filepath.Dir(path), t) // relative symlink
	if !ok {
		return ""
	}
	return normalize(full)
}

// push hands a batch to the UI goroutine with the sort keys of its names,
// computed here in the loading goroutine.
func (l *Lister) push(gen uint64, b []vfs.Entry, kc *nameCollator) {
	ks := kc.keys(b)
	l.mu.Lock()
	if l.inbox.gen == gen && !l.inbox.closed {
		l.inbox.pending = append(l.inbox.pending, b...)
		l.inbox.pendingKeys = append(l.inbox.pendingKeys, ks...)
	}
	l.mu.Unlock()
	l.invalidate()
}

// Update applies background results. Call once per frame before layout.
func (l *Lister) Update() {
	if l.shared != nil && l.Sort != *l.shared { // another tab there sorted anew
		l.setSortSpec(*l.shared)
	}
	l.updateDates()
	l.applySizes()
	l.mu.Lock()
	in := l.inbox
	var free map[string]freeResult
	if l.Path != ThisPC || !l.Banding() { // new free space may move the rows the band spans
		free, l.freeIn = l.freeIn, nil
	}
	l.inbox.pending, l.inbox.pendingKeys = nil, nil
	l.inbox.done = false
	l.inbox.view = nil
	l.inbox.message = nil
	l.inbox.follow = ""
	l.inbox.watch = nil
	l.inbox.watchErr = nil
	l.inbox.gone = false
	l.takeGrant()
	l.mu.Unlock()

	if in.grant != nil {
		l.setGrant(in.grant)
	}

	if len(free) > 0 && !l.Loading {
		if l.Path == ThisPC {
			l.applyDrives(free)
		} else if r, ok := free[pathKey(l.Path)]; ok && r.gen == l.gen && r.path == l.Path && !IsVirtual(l.Path) {
			l.Free, l.Total = r.free, r.total
		}
	}
	l.tickFree()
	if in.message != nil {
		l.Message = i18n.ErrText(in.message)
	}
	if in.follow != "" && in.gen == l.gen {
		l.Navigate(in.follow) // the rest of in belongs to the old folder
		return
	}
	if in.gen != l.gen {
		return
	}
	if in.retarget && !l.switched {
		l.target.path = in.path
		// Names of the folder that was not found (or the link) mean nothing
		// here; for a file, its name is the cursor.
		l.target.selectName, l.target.reselect, l.target.keepSel = in.selectName, nil, false
	}
	if len(in.pending) > 0 {
		l.switchToTarget()
		l.appendEntries(in.pending, in.pendingKeys)
		if len(l.order) <= syncSortLimit {
			l.recompute(true)
		} else {
			l.fixCursor()
		}
	}
	if in.done {
		l.finishLoad(in)
	}
	if in.view != nil {
		l.applyView(in.view)
	}
	if in.watchErr != nil {
		l.WatchFailed = true
	}
	if in.gone {
		l.Refresh() // not found: Missing
		return
	}
	changes, overflow := joinChanges(in.watch)
	for _, items := range changes {
		l.applyChanges(items)
	}
	if overflow {
		l.Refresh()
		return
	}
	if (l.wantSelect != "" || l.wantRow >= 0) && !l.Loading && !l.Sorting {
		pos := -1
		if l.wantSelect != "" {
			if l.wantRow < 0 { // not the cursor after a refresh
				l.expose([]string{l.wantSelect}, new(uint64))
			}
			pos = l.findName(l.wantSelect)
		}
		named := pos >= 0
		if pos < 0 && l.wantRow >= 0 && len(l.view) > 0 {
			pos = min(l.wantRow, len(l.view)-1)
		}
		if pos >= 0 {
			if l.keepSel {
				l.setCursorPos(pos)
			} else {
				l.Click(pos, false, false)
			}
			if l.wantAnchor.on && named {
				l.ScrollTo, l.ScrollAnchor, l.Anchored = pos, l.wantAnchor.top, true
			}
		}
		if l.wantPlace.OK && len(l.view) > 0 {
			// By row, not by entry: at the top, new entries show at once.
			l.ScrollTo, l.ScrollAnchor, l.Anchored = min(l.wantPlace.Row, len(l.view)-1), l.wantPlace.Top, true
		}
		l.wantSelect, l.wantRow, l.wantAnchor, l.wantPlace = "", -1, anchor{}, Place{}
	}
	if len(l.renamed) > 0 && !l.Loading && !l.Sorting {
		l.showRenamed()
	}
	if len(l.await) > 0 && !l.Loading && !l.Sorting {
		l.selectAwaited()
	}
}

func (l *Lister) finishLoad(in inbox) {
	l.Loading = false
	l.Stopped = in.stopped
	if in.adminEnded {
		if l.grant != nil {
			l.grant.cancel(ErrAdminEnded) // the first cause counts
		}
		l.setGrant(nil)
	}
	if in.err != nil && !errors.Is(in.err, context.Canceled) {
		notFound := errors.Is(in.err, fs.ErrNotExist) && in.unreachable == nil
		switch {
		case IsSearch(l.target.path):
			// The search is shown, empty, with the reason: F5 tries again.
			l.Message = i18n.ErrText(in.report)
			l.switchToTarget()
			l.LoadTime = in.loadTime
			l.Free, l.Total = 0, 0
			l.recompute(true)
			return
		case (notFound || in.unreachable != nil) && l.target.missing:
			l.showMissing(in)
			return
		case in.denied && !l.switched:
			// However it was loaded: the folder is there. A listing denied
			// after its first entries keeps them, with a message.
			l.showMissing(in)
			return
		case (notFound || in.unreachable != nil) && l.target.orThisPC && !l.switched:
			l.load(loadTarget{path: ThisPC}) // not even the drive is there
			return
		}
		msg := i18n.ErrText(in.report)
		if !l.switched {
			if !l.hasPath && l.target.path != ThisPC {
				// Nothing shown yet (failed start path): fall back to ThisPC.
				l.load(loadTarget{path: ThisPC})
			}
			l.Message = msg // keep showing the previous location
			if l.hasPath {
				l.startWatch() // load stopped its watch
			}
			return
		}
		l.Message = msg
	}
	l.switchToTarget() // also for empty folders
	if in.realPath != "" && samePath(in.realPath, l.Path) {
		l.Path = in.realPath // as typed until now; cursor and selection stay
	}
	l.LoadTime = in.loadTime
	l.Free, l.Total = in.free, in.total
	l.freeLoaded, l.network = time.Now(), in.network
	l.drives, l.driveAsks = in.drives, nil
	if IsPseudo(l.Path) {
		l.Free, l.Total = 0, 0
	}
	l.recompute(true)
	l.startWatch()
}

// showMissing shows the target as Missing for the reason in in, with no
// entries and no watcher: the UI asks.
func (l *Lister) showMissing(in inbox) {
	l.switchToTarget()
	l.Missing, l.Unreachable, l.BrokenLink = true, in.unreachable, in.brokenLink
	l.Denied, l.DeniedLink = in.denied, in.deniedLink
	l.DeniedAdmin, l.AdminError = in.deniedAdmin, in.adminErr
	if in.denied {
		l.deniedName = l.target.selectName
	}
	l.LoadTime = in.loadTime
	l.Free, l.Total = 0, 0
	l.recompute(true)
}

func (l *Lister) switchToTarget() {
	if l.switched {
		return
	}
	l.switched = true
	t := &l.target
	if t.onSwitch != nil {
		t.onSwitch()
	}
	if t.path != l.Path || !l.hasPath {
		l.Filter = "" // the quick filter goes, the advanced one stays
		l.filter.m = matcher{}
		l.unfold()
	}
	l.filter.now = filterNow()
	l.Path = t.path
	l.hasPath = true
	// showMissing sets them again for a location that cannot be shown.
	l.Missing, l.Unreachable, l.BrokenLink = false, nil, ""
	l.Denied, l.DeniedLink, l.deniedName = false, "", ""
	l.DeniedAdmin, l.AdminError = false, nil
	if l.grant != nil && !l.grant.covers(l.Path) {
		l.setGrant(nil) // the tab left the folder opened as admin
	}
	l.switchSort()
	// A refresh leaves the list where it is now: the user may have scrolled
	// while it was read. Not if it is about to scroll anyway or showed
	// nothing (Retry): then it goes to the cursor. A place still wanted is
	// that of a refresh this one interrupted: the list may be short now.
	switch {
	case !t.refresh:
		l.wantPlace = Place{}
	case !l.wantPlace.OK && len(l.view) > 0 && l.ScrollTo < 0:
		l.wantPlace = l.Place
	}
	l.st = store{}
	l.order, l.rows, l.view = nil, nil, nil
	l.last = lastFold{} // its ids are gone
	l.by, l.unsorted = l.orderSpec(), false
	l.Content++
	l.byName = nil
	l.ghosts, l.ghostKey = nil, 0
	l.Dirs, l.Files, l.Bytes = 0, 0, 0
	l.SelDirs, l.SelFiles, l.SelBytes, l.selDirsSized = 0, 0, 0, 0
	l.autoAll, l.autoOff = false, false
	// After a refresh the cursor goes back to its entry; if that is gone,
	// it stays on its row (like a removal the watcher reports).
	l.wantRow = -1
	if t.refresh {
		l.wantRow = l.Cursor
	}
	l.Cursor, l.ScrollTo, l.Anchored = 0, 0, false
	if l.wantPlace.OK {
		l.ScrollTo = -1
	}
	l.cursorID, l.anchorID = -1, -1
	l.drives, l.driveAsks = nil, nil
	l.Sorting, l.sortDue = false, false
	l.WatchFailed = false
	l.viewGen++ // drop view results of the previous location
	l.wantSelect = t.selectName
	l.wantAnchor = t.anchor
	l.keepSel = t.keepSel
}

func (l *Lister) appendEntries(b []vfs.Entry, keys []NameKey) {
	reselect := l.target.reselect
	l.unsorted = l.unsorted || len(b) > 0
	for i := range b {
		e := &b[i]
		var sized bool
		*e, sized = l.dirSized(*e)
		id := l.st.add(*e, keys[i])
		if sized {
			l.st.flags[id] |= FlagSized
		}
		l.count(e, 1)
		if reselect[e.Name] {
			l.setSelected(id, true)
		}
		if l.byName != nil {
			l.byName[e.Name] = id
		}
		l.order = append(l.order, id)
		if l.filter.keep(e) {
			l.rows = append(l.rows, id)
			l.Content++
		}
	}
	l.fold()
}

func (l *Lister) count(e *vfs.Entry, sign int) {
	switch {
	case !e.IsDir():
		l.Files += sign
	case l.Path == ThisPC:
		l.Dirs += sign
		return // drives: Size is the capacity
	default:
		l.Dirs += sign // Size: computed folder size or 0
	}
	l.Bytes += int64(sign) * e.Size
}

// driveEntry is the entry of drive d in ThisPC: Name is the root, Size the
// capacity, Ext what the columns of drives show and sort by.
func driveEntry(d platform.Drive) vfs.Entry {
	e := vfs.Entry{Name: d.Root, Attr: vfs.AttrDir, Ext: &vfs.EntryExt{Kind: d.TypeName()}}
	if d.Ready && d.Total > 0 {
		e.Size, e.Ext.Free, e.Ext.FS = int64(d.Total), int64(d.Free), d.FS
	}
	return e
}

// readLink is winpath.Readlink; a variable for tests.
var readLink = winpath.Readlink

// describeError is the message for a folder that cannot be listed. It may
// read the disk (a broken link): not on the UI goroutine.
func describeError(path string, err error) error {
	target, lerr := readLink(path)
	if lerr != nil {
		target = ""
	}
	return describeLinkError(path, target, err)
}

// describeLinkError is describeError for path, a link to target ("": no
// link); it reads nothing.
func describeLinkError(path, target string, err error) error {
	switch {
	case errors.Is(err, fs.ErrPermission):
		if target != "" {
			return i18n.Errorf("Access denied: %s (link to %s)", path, target)
		}
		return i18n.Errorf("Access denied: %s", path)
	case errors.Is(err, fs.ErrNotExist):
		if target != "" {
			return i18n.Errorf("Not found: %s (the link target %s does not exist)", path, target)
		}
		return i18n.Errorf("Not found: %s", path)
	}
	return i18n.Errorf("Cannot open %s: %v", path, err)
}

// UnreachableTitle names what is not reachable for path, which failed with
// a network error: a server for UNC paths, else the drive.
func UnreachableTitle(path string) string {
	if onServer(path) {
		return i18n.T("Server not reachable")
	}
	return i18n.T("Drive not connected")
}

// onServer reports whether path is a UNC path.
func onServer(path string) bool {
	_, _, ok := vfs.SplitUNC(path)
	return ok
}

// UnreachableError is the message for path, which failed with the network
// error err: what is not reachable, the path and the reason.
func UnreachableError(path string, err error) error {
	if onServer(path) {
		return i18n.Errorf("Server not reachable: %s (%v)", path, netReason(err))
	}
	return i18n.Errorf("Drive not connected: %s (%v)", path, netReason(err))
}

// netReason is the reason of a network error: the OS error without the
// operation and path, or the whole error of a failed reconnect (it names the
// drive and a missing sign-in).
func netReason(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

// StopLoading ends the listing under way, keeping what it delivered so far
// (unlike leaving the location, which drops it): Loading ends with the
// next Update and Stopped is set. It is meant for searches, which may run
// long.
func (l *Lister) StopLoading() {
	if !l.Loading || l.cancel == nil {
		return
	}
	l.cancel()
	l.mu.Lock()
	if !l.inbox.closed {
		l.inbox.closed = true
		l.inbox.done, l.inbox.stopped = true, true
		l.inbox.err, l.inbox.report, l.inbox.unreachable, l.inbox.brokenLink = nil, nil, nil, ""
		l.inbox.denied, l.inbox.deniedLink = false, ""
		l.inbox.loadTime = time.Since(l.target.start)
	}
	l.mu.Unlock()
	l.invalidate()
}

// SearchSkipped returns how many folders and files the search shown could
// not read and the first of them with the reason (see SearchReport).
func (l *Lister) SearchSkipped() (int, []error) {
	if !IsSearch(l.Path) {
		return 0, nil
	}
	return l.search.Skipped()
}

// SearchSkippedFiles returns how many of SearchSkipped are files.
func (l *Lister) SearchSkippedFiles() int {
	if !IsSearch(l.Path) {
		return 0
	}
	return l.search.SkippedFiles()
}

// LoadingPath is the location being loaded, "" if none is.
func (l *Lister) LoadingPath() string {
	if !l.Loading {
		return ""
	}
	return l.target.path
}
