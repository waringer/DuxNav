package app

import "slices"

// Pane is one side of the window: a row of tabs, each a Lister.
type Pane struct {
	Tabs    []*Lister
	Current int
}

// Lister returns the lister of the current tab.
func (p *Pane) Lister() *Lister { return p.Tabs[p.Current] }

// Index returns the position of l in the pane, or -1.
func (p *Pane) Index(l *Lister) int {
	for i, t := range p.Tabs {
		if t == l {
			return i
		}
	}
	return -1
}

// Workspace holds both panes and the layout. Like Lister it belongs to the
// UI goroutine.
//
// Only the current tab of each visible pane is live; all other listers are
// suspended (no watcher) and refresh when they become visible again.
type Workspace struct {
	Panes  [2]*Pane
	Active int  // pane with the keyboard focus (source)
	Dual   bool // both panes visible; otherwise only Active
	// Solo shows only Active even with Dual: the viewer takes the half of
	// the other pane (Window, viewer.position "other"). Dual stays as it is
	// and counts again when Solo ends.
	Solo       bool
	Horizontal bool    // panes above each other instead of side by side
	Split      float32 // share of the first pane, 0..1

	newLister func() *Lister
}

// NewWorkspace creates a dual workspace with empty panes. newLister creates
// the listers for new tabs; call AddTab to fill the panes.
func NewWorkspace(newLister func() *Lister) *Workspace {
	return &Workspace{
		Panes:     [2]*Pane{{}, {}},
		Dual:      true,
		Split:     0.5,
		newLister: newLister,
	}
}

// Lister returns the active lister (source).
func (w *Workspace) Lister() *Lister { return w.Panes[w.Active].Lister() }

// Other returns the lister of the other pane (destination), or nil if only
// one pane is shown.
func (w *Workspace) Other() *Lister {
	if !w.Both() {
		return nil
	}
	return w.Panes[1-w.Active].Lister()
}

// Visible reports whether pane is shown.
func (w *Workspace) Visible(pane int) bool { return w.Both() || pane == w.Active }

// Both reports whether both panes are shown: Dual and not Solo.
func (w *Workspace) Both() bool { return w.Dual && !w.Solo }

// SetSolo sets Solo and resumes or suspends the listers of the other pane.
func (w *Workspace) SetSolo(on bool) {
	w.Solo = on
	w.sync()
}

// AddTab opens path in a new tab of pane after position after (-1: at the
// end) and returns it. If activate is set it becomes the current tab.
// Non-current tabs are created deferred and load when first shown. If path
// is a file, the tab shows its folder with the cursor on it.
func (w *Workspace) AddTab(pane int, path string, after int, activate bool) *Lister {
	p := w.Panes[pane]
	l := w.newLister()
	l.OnLocked = func(target string) { w.openFromLocked(l, target) }
	if activate {
		p.leave(l)
	}
	at := len(p.Tabs)
	if after >= 0 && after < len(p.Tabs) {
		at = after + 1
	}
	p.Tabs = append(p.Tabs[:at], append([]*Lister{l}, p.Tabs[at:]...)...)
	if at <= p.Current && len(p.Tabs) > 1 {
		p.Current++ // keep the current tab
	}
	if activate || len(p.Tabs) == 1 {
		p.Current = at
	}
	if p.Current == at && w.Visible(pane) {
		l.restore(path, true)
	} else {
		l.Defer(path)
		l.deferFile = true
	}
	w.sync()
	return l
}

// TabSpec describes a tab to restore.
type TabSpec struct {
	Path        string
	Lock        LockMode
	LockPath    string // with Lock set; ThisPC is ""
	Sort        SortSpec
	ShowHidden  bool
	ShowSystem  bool
	FolderSizes bool
	View        ViewMode
	Filter      AdvFilter
}

// SetTabs replaces the tabs of pane (restored session). All tabs start
// deferred; only the current tab of a visible pane loads. Set Dual and
// Active before, so that the visibility is right. It returns the listers in
// the order of specs.
func (w *Workspace) SetTabs(pane int, specs []TabSpec, current int) []*Lister {
	p := w.Panes[pane]
	for _, l := range p.Tabs {
		l.Close()
	}
	p.Tabs = p.Tabs[:0]
	for _, s := range specs {
		l := w.newLister()
		l.OnLocked = func(target string) { w.openFromLocked(l, target) }
		l.Lock, l.LockPath = s.Lock, normalize(s.LockPath)
		l.Sort = s.Sort
		l.ShowHidden, l.ShowSystem = s.ShowHidden, s.ShowSystem
		l.filter.vis, l.filter.adv = l.Visibility(), s.Filter
		l.FolderSizes, l.View = s.FolderSizes, s.View
		l.Defer(s.Path)
		p.Tabs = append(p.Tabs, l)
	}
	if len(p.Tabs) == 0 {
		l := w.newLister()
		l.OnLocked = func(target string) { w.openFromLocked(l, target) }
		l.Defer(ThisPC)
		p.Tabs = append(p.Tabs, l)
	}
	p.Current = min(max(current, 0), len(p.Tabs)-1)
	w.sync()
	return slices.Clone(p.Tabs)
}

// openFromLocked opens a navigation of the locked lister l in a new tab
// next to it.
func (w *Workspace) openFromLocked(l *Lister, target string) {
	for pi, p := range w.Panes {
		if i := p.Index(l); i >= 0 {
			nl := w.AddTab(pi, target, i, true)
			nl.inherit(l)
			return
		}
	}
}

// DuplicateTab opens the folder of tab i of pane in a new tab next to it,
// with the same view settings.
func (w *Workspace) DuplicateTab(pane, i int) *Lister {
	return w.DuplicateTabAfter(pane, i, i)
}

// DuplicateTabAfter is DuplicateTab with the new tab behind tab after
// (-1: behind the last tab).
func (w *Workspace) DuplicateTabAfter(pane, i, after int) *Lister {
	src := w.Panes[pane].Tabs[i]
	l := w.AddTab(pane, src.Path, after, true)
	l.inherit(src)
	return l
}

// inherit takes the view settings of src (sorting, hidden files, folder
// sizes, view, advanced filter) for a tab opened from it.
func (l *Lister) inherit(src *Lister) {
	l.Sort, l.ShowHidden, l.ShowSystem = src.TabSort(), src.ShowHidden, src.ShowSystem
	l.filter.vis, l.filter.adv = l.Visibility(), src.filter.adv
	l.FolderSizes, l.View = src.FolderSizes, src.View
}

// SelectTab makes tab i the current tab of pane. A soft locked tab that is
// left returns to its folder.
func (w *Workspace) SelectTab(pane, i int) {
	p := w.Panes[pane]
	if i < 0 || i >= len(p.Tabs) {
		return
	}
	p.leave(p.Tabs[i])
	p.Current = i
	w.sync()
}

// leave is called before next becomes the current tab: a soft locked
// current tab that is left returns to its folder.
func (p *Pane) leave(next *Lister) {
	if p.Current < 0 || p.Current >= len(p.Tabs) {
		return
	}
	if cur := p.Tabs[p.Current]; cur != next {
		cur.ReturnToLock()
	}
}

// CycleTab moves to the next (delta 1) or previous (-1) tab of pane.
func (w *Workspace) CycleTab(pane, delta int) {
	p := w.Panes[pane]
	n := len(p.Tabs)
	w.SelectTab(pane, ((p.Current+delta)%n+n)%n)
}

// CloseTab closes tab i of pane. The last tab of a pane stays open.
func (w *Workspace) CloseTab(pane, i int) bool {
	p := w.Panes[pane]
	if len(p.Tabs) <= 1 || i < 0 || i >= len(p.Tabs) {
		return false
	}
	p.Tabs[i].Close()
	p.Tabs = append(p.Tabs[:i], p.Tabs[i+1:]...)
	if p.Current > i || p.Current == len(p.Tabs) {
		p.Current--
	}
	w.sync()
	return true
}

// CloseOthers closes all tabs of pane except tab i and locked tabs.
func (w *Workspace) CloseOthers(pane, i int) {
	p := w.Panes[pane]
	keep := p.Tabs[i]
	p.leave(keep)
	tabs := p.Tabs[:0:0]
	for _, l := range p.Tabs {
		if l == keep || l.Locked() {
			tabs = append(tabs, l)
		} else {
			l.Close()
		}
	}
	p.Tabs = tabs
	p.Current = p.Index(keep)
	w.sync()
}

// MoveTab moves tab from to position to within pane.
func (w *Workspace) MoveTab(pane, from, to int) {
	p := w.Panes[pane]
	if from == to || from < 0 || to < 0 || from >= len(p.Tabs) || to >= len(p.Tabs) {
		return
	}
	cur := p.Lister()
	l := p.Tabs[from]
	p.Tabs = append(p.Tabs[:from], p.Tabs[from+1:]...)
	p.Tabs = append(p.Tabs[:to], append([]*Lister{l}, p.Tabs[to:]...)...)
	p.Current = p.Index(cur)
}

// MoveTabToPane moves tab i of pane from into pane to at position at (0 to
// the number of its tabs) and makes it the current tab of the now active
// pane to. The lister keeps its state (history, view, lock). The last tab
// of a pane cannot be moved; it reports false then.
func (w *Workspace) MoveTabToPane(from, i, to, at int) bool {
	src, dst := w.Panes[from], w.Panes[to]
	if from == to || len(src.Tabs) <= 1 || i < 0 || i >= len(src.Tabs) {
		return false
	}
	l := src.Tabs[i]
	src.Tabs = append(src.Tabs[:i], src.Tabs[i+1:]...)
	if src.Current > i || src.Current == len(src.Tabs) {
		src.Current--
	}
	dst.leave(l)
	at = min(max(at, 0), len(dst.Tabs))
	dst.Tabs = append(dst.Tabs[:at], append([]*Lister{l}, dst.Tabs[at:]...)...)
	dst.Current = at
	if w.Both() {
		w.Active = to
	}
	w.sync()
	return true
}

// SetActive makes pane the active pane. With a single pane shown, the
// other pane cannot become active.
func (w *Workspace) SetActive(pane int) {
	if pane == w.Active || !w.Both() {
		return
	}
	w.Active = pane
}

// ToggleDual switches between one and two panes; single mode shows the
// active pane.
func (w *Workspace) ToggleDual() {
	w.Dual = !w.Dual
	w.sync()
}

// sync resumes the listers that are visible and suspends all others.
func (w *Workspace) sync() {
	for pi, p := range w.Panes {
		for i, l := range p.Tabs {
			if i == p.Current && w.Visible(pi) {
				l.Resume()
			} else {
				l.Suspend()
			}
		}
	}
}

// Close stops all background work of all listers.
func (w *Workspace) Close() {
	for _, p := range w.Panes {
		for _, l := range p.Tabs {
			l.Close()
		}
	}
}

// MovedInOrder lets every tab follow the entries a job moved one after the
// other: tabs showing a moved folder or one below go to the new place;
// history entries and lock paths there are rewritten.
func (w *Workspace) MovedInOrder(moves []Move) { w.follow(newPathIndex(moves).inOrder) }

// MovedAll is MovedInOrder for entries moved at once, by a bulk rename
// (pathIndex.atOnce).
func (w *Workspace) MovedAll(moves []Move) { w.follow(newPathIndex(moves).atOnce) }

func (w *Workspace) follow(moved func(string) (string, bool)) {
	for _, p := range w.Panes {
		for _, l := range p.Tabs {
			l.follow(moved)
		}
	}
}

// RemovedAll lets every tab showing one of paths or a folder below, which a
// job deleted, go to the nearest folder that still exists (see
// Lister.removed).
func (w *Workspace) RemovedAll(paths []string) {
	gone := newGoneIndex(paths)
	for _, pn := range w.Panes {
		for _, l := range pn.Tabs {
			l.removed(gone)
		}
	}
}

// Touched tells the listers that a file operation changed the folders dirs.
// Listers whose watcher works see the changes themselves; the others (no
// change notification, e.g. some network shares) are refreshed. Hidden tabs
// refresh anyway when they are shown again.
func (w *Workspace) Touched(dirs []string) {
	for _, p := range w.Panes {
		for _, l := range p.Tabs {
			// A virtual location has no watcher (yet): it reads anew too.
			if !l.WatchFailed && !IsVirtual(l.Path) || l.suspended || l.deferred {
				continue
			}
			for _, d := range dirs {
				if samePath(l.Path, d) {
					l.Refresh()
					break
				}
			}
		}
	}
}

// RightsChanged lists every tab showing dir or a folder below it again,
// after the access rights of dir changed.
func (w *Workspace) RightsChanged(dir string) {
	for _, p := range w.Panes {
		for _, l := range p.Tabs {
			l.rightsChanged(dir)
		}
	}
}
