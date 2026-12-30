package ui

import (
	"errors"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/diag/startup"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/version"
)

// sessionFile is the name of the session in the configuration directory.
const sessionFile = "session.json"

// sessionMigrations upgrade older session files; the current version is
// len(sessionMigrations). Version 0 never existed, so the first step only
// sets the version.
var sessionMigrations = []config.Migration{
	func(map[string]any) error { return nil },
	// 1 → 2: the folder tree; older sessions show it at the default width.
	func(m map[string]any) error {
		if _, ok := m["tree"]; !ok {
			m["tree"] = map[string]any{"show": true, "width": treeDefaultWidth}
		}
		return nil
	},
}

// saveDelay is how long the session must be unchanged before it is saved.
const saveDelay = 2 * time.Second

// Session is the saved window state (session.json).
type Session struct {
	Version    int              `json:"version"`
	Window     *WindowPlacement `json:"window,omitempty"`
	JobWindow  *WindowPlacement `json:"jobWindow,omitempty"`
	Dual       bool             `json:"dual"`
	Horizontal bool             `json:"horizontal"`
	Split      float32          `json:"split"`
	Active     int              `json:"active"`
	Panes      [2]PaneState     `json:"panes"`
	Tree       *TreeState       `json:"tree,omitempty"`
	// Viewer is the viewer panel (M10c1); missing: closed, default sizes.
	Viewer    *ViewerState    `json:"viewer,omitempty"`
	IconPanel *IconPanelState `json:"iconPanel,omitempty"`
	// SettingsPanel is the panel "Settings" (M7d4a); missing: the default.
	SettingsPanel *SettingsPanelState `json:"settingsPanel,omitempty"`
	// The new folders dialog takes several names, one per line.
	NewFoldersMulti bool `json:"newFoldersMulti,omitempty"`
	// The toolbars are hidden (Set TOOLBAR=off).
	ToolbarHidden bool `json:"toolbarHidden,omitempty"`
	// RecycleBin is the view of the recycle bin, the same in all tabs
	// (M9a2); missing: its default columns and sort.
	RecycleBin *BinState `json:"recycleBin,omitempty"`
	// Search is the view of search results, the same in all tabs (M9c1);
	// missing: its default columns and sort.
	Search *BinState `json:"search,omitempty"`
	// ThisPC is the view of the drives, the same in all tabs (L1a);
	// missing: its default columns and sort.
	ThisPC *BinState `json:"thisPC,omitempty"`
	// ExplorerKeep is the program that the Explorer replacement runs and
	// that the start check was told to keep (W1b).
	ExplorerKeep string `json:"explorerKeep,omitempty"`
	// AutostartKeep is the same for the program Windows starts at sign-in
	// (W1c).
	AutostartKeep string `json:"autostartKeep,omitempty"`
}

// IconPanelState is the icon panel of a Session: its width and the icon
// files used recently (newest first). Whether it is open is not kept.
type IconPanelState struct {
	Width float32  `json:"width"` // dp
	Files []string `json:"files,omitempty"`
}

// SettingsPanelState is the panel "Settings" of a Session: the width of its
// list of pages. Whether it is open is not kept.
type SettingsPanelState struct {
	Width float32 `json:"width"` // dp
}

// WindowPlacement is the restored position and size of the main window in
// physical pixels (workspace coordinates on Windows) and whether it is
// maximized.
type WindowPlacement struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximized bool `json:"maximized,omitempty"`
	// Minimized: open minimized (start with Windows, W1c); not saved.
	Minimized bool `json:"-"`
}

// windowHook connects to the native window (hook_windows.go).
type windowHook interface {
	placement() *WindowPlacement
	setPlacement(WindowPlacement)
	activate() // restore if minimized and bring to the front
}

// TreeState is the folder tree of a Session.
type TreeState struct {
	Show          bool     `json:"show"`
	Width         float32  `json:"width"` // dp
	RecentServers []string `json:"recentServers,omitempty"`
	Collapsed     []string `json:"collapsed,omitempty"` // ids of collapsed groups
	// Follow is only read: before M7d1b the switch in the tree header (Rk)
	// was kept here. A value is taken over into settings.json tree.follow
	// once; snapshots leave it out.
	Follow *bool `json:"follow,omitempty"`
}

// ViewerState is the viewer panel of a Session.
type ViewerState struct {
	Show   bool    `json:"show"`
	Width  float32 `json:"width"`  // dp, at the left or right
	Height float32 `json:"height"` // dp, below the panes
	// Mode is the mode of the viewer (M10c3): auto, text or hex; missing
	// is auto.
	Mode string `json:"mode,omitempty"`
}

// PaneState is one pane of a Session.
type PaneState struct {
	Current int `json:"current"`
	// First is the first visible tab of an overflowing tab bar (Rh);
	// missing (older sessions and tab groups): the current tab is shown.
	First *int       `json:"first,omitempty"`
	Tabs  []TabState `json:"tabs"`
}

// TabState is one tab of a Session.
type TabState struct {
	Path string `json:"path"` // "" is This PC
	// Lock: "hard" or "soft" (M5f1), LockPath the folder it keeps (a
	// pointer: "" is This PC; missing means Path); Locked (true: hard) is
	// read from older sessions only.
	Lock       string      `json:"lock,omitempty"`
	LockPath   *string     `json:"lockPath,omitempty"`
	Locked     bool        `json:"locked,omitempty"`
	Sort       string      `json:"sort"`
	Desc       bool        `json:"desc,omitempty"`
	Then       []SortState `json:"then,omitempty"`  // further sort levels
	Group      string      `json:"group,omitempty"` // grouped by this column (Set GROUP); missing: not grouped
	ShowHidden bool        `json:"showHidden"`
	// ShowSystem: system files shown; missing (older sessions): as ShowHidden.
	ShowSystem *bool `json:"showSystem,omitempty"`
	// FolderSizes: folder sizes computed automatically (M5d2).
	FolderSizes bool `json:"folderSizes,omitempty"`
	// View: "list", "icons", "largeIcons"; empty is Details (M5e).
	View string     `json:"view,omitempty"`
	Cols []ColState `json:"cols,omitempty"`
	// NoFill: no column fills the list width (L1d); without it and without
	// a column marked Fill, Name fills.
	NoFill bool `json:"noFill,omitempty"`
	// Filter is the advanced filter (M9b1): criteria by the argument names
	// of Filter, e.g. {"SIZE": "1MB.."}.
	Filter map[string]string `json:"filter,omitempty"`
	// Columns are the widths of the five fixed columns of sessions before
	// M5b1 (name, size, type, modified, attr); read only.
	Columns []float32 `json:"columns,omitempty"`
}

// BinState is the view of the recycle bin or of search results in a
// Session: sort and columns as in a tab.
type BinState struct {
	Sort   string      `json:"sort"`
	Desc   bool        `json:"desc,omitempty"`
	Then   []SortState `json:"then,omitempty"`
	Group  string      `json:"group,omitempty"`
	Cols   []ColState  `json:"cols,omitempty"`
	NoFill bool        `json:"noFill,omitempty"`
}

// SortState is a further sort level of a tab.
type SortState struct {
	Sort string `json:"sort"`
	Desc bool   `json:"desc,omitempty"`
}

// ColState is a shown column of a tab and its width in dp; Fill: it fills
// the list width (L1d).
type ColState struct {
	ID    string  `json:"id"`
	Width float32 `json:"width"`
	Fill  bool    `json:"fill,omitempty"`
}

var sortNames = [...]string{app.ByName: "name", app.BySize: "size", app.ByType: "type", app.ByModified: "modified", app.ByAttr: "attr", app.ByCreated: "created", app.ByExt: "ext", app.ByOrigin: "origin", app.ByDeleted: "deleted", app.ByFolder: "folder", app.ByFree: "free", app.ByUsed: "used", app.ByFS: "fs"}

// tabLockPath returns the folder a locked tab keeps: the saved one, else
// its path (sessions before M5f1).
func tabLockPath(ts TabState) string {
	if ts.LockPath != nil {
		return *ts.LockPath
	}
	return ts.Path
}

// tabLock returns the lock mode of ts; sessions before M5f1 only had
// "locked" (hard).
func tabLock(ts TabState) app.LockMode {
	if ts.Lock == "" && ts.Locked {
		return app.LockHard
	}
	return app.LockOf(ts.Lock)
}

func sortKey(s string) app.SortKey {
	for k, n := range sortNames {
		if n == s {
			return app.SortKey(k)
		}
	}
	return app.ByName
}

// Snapshot returns the current session, for saving it: a window moved
// before no longer counts as moved.
func (u *Window) Snapshot() Session {
	u.moved.Store(false)
	return u.session()
}

// session returns the current session.
func (u *Window) session() Session {
	ws := u.ws
	if u.hook != nil {
		if p := u.hook.placement(); p != nil {
			u.placement = p
		}
	}
	if p := u.jw.placement(); p != nil {
		u.jobPlacement = p
	}
	s := Session{
		Version:    len(sessionMigrations),
		Window:     u.placement,
		JobWindow:  u.jobPlacement,
		Dual:       ws.Dual,
		Horizontal: ws.Horizontal,
		Split:      ws.Split,
		Active:     ws.Active,

		NewFoldersMulti: u.newFoldersMulti,
		ToolbarHidden:   u.toolbarOff,
		ExplorerKeep:    u.explorer.keep,
		AutostartKeep:   u.autostart.keep,
	}
	s.Tree = &TreeState{
		Show:          u.tree.show,
		Width:         float32(u.tree.split.Size),
		RecentServers: slices.Clone(u.tree.model.RecentServers),
		Collapsed:     u.tree.model.CollapsedGroups(),
	}
	s.Viewer = &ViewerState{
		Show:   u.viewer.show,
		Width:  float32(u.viewer.side.Size),
		Height: float32(u.viewer.below.Size),
		Mode:   u.viewer.mode,
	}
	s.IconPanel = &IconPanelState{
		Width: float32(u.iconPanel.split.Size),
		Files: slices.Clone(u.iconPanel.files),
	}
	s.SettingsPanel = &SettingsPanelState{Width: float32(u.setPanel.split.Size)}
	for i := range ws.Panes {
		s.Panes[i] = u.paneState(i)
	}
	s.RecycleBin = sharedState(u.bin.sharedView)
	s.Search = sharedState(u.search)
	s.ThisPC = sharedState(u.drives)
	return s
}

// sharedState is the shared view v as saved in a session.
func sharedState(v sharedView) *BinState {
	ts := sortState(v.sort, v.cols)
	return &BinState{Sort: ts.Sort, Desc: ts.Desc, Then: ts.Then, Group: ts.Group, Cols: ts.Cols, NoFill: ts.NoFill}
}

// restoreShared sets the shared view v of kind from b, if saved.
func restoreShared(v *sharedView, kind int, b *BinState) {
	if b == nil {
		return
	}
	ts := TabState{Sort: b.Sort, Desc: b.Desc, Then: b.Then, Group: b.Group, Cols: b.Cols, NoFill: b.NoFill}
	v.sort = tabSort(ts)
	v.cols = binColumnsOf(kind, ts)
	v.gen++
}

// sortState is a TabState with only the sort s and the columns cs.
func sortState(s app.SortSpec, cs []widget.Column) TabState {
	ts := TabState{Sort: sortNames[s.Key], Desc: s.Desc}
	if s.Group != app.GroupNone {
		ts.Group = groupName(s.Group)
	}
	for _, lv := range s.Levels()[1:] {
		ts.Then = append(ts.Then, SortState{Sort: sortNames[lv.Key], Desc: lv.Desc})
	}
	for _, c := range cs {
		ts.Cols = append(ts.Cols, ColState{ID: c.ID, Width: float32(c.Width), Fill: c.Fill})
	}
	ts.NoFill = len(cs) > 0 && fillOf(cs) == ""
	return ts
}

// Restore rebuilds the workspace from s. Only the current tabs of the
// visible panes load; the others load when shown.
func (u *Window) Restore(s Session) {
	ws := u.ws
	ws.Dual, ws.Horizontal = s.Dual, s.Horizontal
	ws.Split = s.Split
	ws.Active = min(max(s.Active, 0), 1)
	u.placement = s.Window
	u.jobPlacement = s.JobWindow
	u.newFoldersMulti = s.NewFoldersMulti
	u.toolbarOff = s.ToolbarHidden
	u.explorer.keep = s.ExplorerKeep
	u.autostart.keep = s.AutostartKeep
	if t := s.Tree; t != nil {
		u.setTreeShown(t.Show)
		if t.Width > 0 {
			u.tree.split.Size = max(unit.Dp(t.Width), treeMinWidth)
		}
		u.tree.model.SetRecentServers(t.RecentServers)
		u.tree.model.SetCollapsedGroups(t.Collapsed)
		if t.Follow != nil { // from before M7d1b: into settings.json
			u.setTreeFollow(*t.Follow)
		}
	}
	if vs := s.Viewer; vs != nil {
		if vs.Width > 0 {
			u.viewer.side.Size = max(unit.Dp(vs.Width), viewerMinSize)
		}
		if vs.Height > 0 {
			u.viewer.below.Size = max(unit.Dp(vs.Height), viewerMinSize)
		}
		if slices.Contains(viewerModes, vs.Mode) {
			u.viewer.mode = vs.Mode
		}
		u.setViewerShown(vs.Show)
	}
	if ip := s.IconPanel; ip != nil {
		if ip.Width > 0 {
			u.iconPanel.split.Size = max(unit.Dp(ip.Width), iconPanelMinWidth)
		}
		u.iconPanel.files = slices.Clone(ip.Files)
	}
	if sp := s.SettingsPanel; sp != nil && sp.Width > 0 {
		u.setPanel.split.Size = max(unit.Dp(sp.Width), setSideMinWidth)
	}
	restoreShared(&u.bin.sharedView, app.KindBin, s.RecycleBin)
	restoreShared(&u.search, app.KindSearch, s.Search)
	restoreShared(&u.drives, app.KindDrives, s.ThisPC)
	for i, ps := range s.Panes {
		u.restorePane(i, ps)
	}
	u.saved = u.Snapshot()
	u.pending = u.saved
}

// paneState returns the tabs of pane i as saved in a session or a tab
// group.
func (u *Window) paneState(i int) PaneState {
	p := u.ws.Panes[i]
	first := u.panes[i].tabs.First()
	ps := PaneState{Current: p.Current, First: &first}
	for _, l := range p.Tabs {
		showSystem := l.ShowSystem
		ts := sortState(l.TabSort(), u.tabColumnsOf(l))
		ts.Path, ts.Lock = l.Path, l.Lock.String()
		ts.ShowHidden, ts.ShowSystem, ts.FolderSizes = l.ShowHidden, &showSystem, l.FolderSizes
		if l.View != app.ViewDetails {
			ts.View = l.View.String()
		}
		for _, t := range l.AdvFilter().Terms() {
			if ts.Filter == nil {
				ts.Filter = map[string]string{}
			}
			ts.Filter[t[0]] = t[1]
		}
		if l.Lock != app.LockOff {
			lp := l.LockPath
			ts.LockPath = &lp
		}
		ps.Tabs = append(ps.Tabs, ts)
	}
	return ps
}

// restorePane replaces the tabs of pane i by those of ps (session or tab
// group); the views of the closed tabs go. Set Dual and Active before.
func (u *Window) restorePane(i int, ps PaneState) {
	old := u.ws.Panes[i].Tabs
	specs := make([]app.TabSpec, len(ps.Tabs))
	for j, ts := range ps.Tabs {
		specs[j] = app.TabSpec{
			Path:        ts.Path,
			Lock:        tabLock(ts),
			LockPath:    tabLockPath(ts),
			Sort:        tabSort(ts),
			ShowHidden:  ts.ShowHidden,
			ShowSystem:  tabShowSystem(ts),
			FolderSizes: ts.FolderSizes,
			View:        app.ViewOf(ts.View),
			Filter:      tabFilter(ts),
		}
	}
	for _, l := range old {
		u.dropView(l)
	}
	tabs := u.ws.SetTabs(i, specs, ps.Current)
	for j, l := range tabs {
		if j < len(ps.Tabs) {
			u.view(l).list.Columns = tabColumns(ps.Tabs[j])
		}
	}
	first := -1
	if ps.First != nil {
		first = *ps.First
	}
	u.panes[i].tabs.Restore(first, u.ws.Panes[i].Current, len(tabs))
}

// Start sets up the window from the saved session: paths open in tabs
// of the active pane (openPaths). Without a session both panes show the first
// of paths, or home if there is none.
//
// Configuration files that cannot be read are reported in one dialog. A
// session that cannot be read is kept as session.json.bad before a new
// one is saved; if that fails, the session is not saved at all.
func (u *Window) Start(paths []string, home string) {
	problems := u.loadSettings()
	defer startup.Mark("session") // the session and the first listers
	defer func() {
		if len(problems) > 0 {
			u.showError(i18n.T("Configuration"), problemsText(problems))
		}
	}()
	var s Session
	err := config.Load(sessionFile, &s, sessionMigrations)
	switch {
	case err == nil:
		u.Restore(s)
		u.openPaths(paths, nil)
		return
	case !errors.Is(err, fs.ErrNotExist):
		dlog.Errorf("session: %v", err)
		if bad, qerr := config.Quarantine(sessionFile); qerr == nil {
			err = i18n.Errorf("%s cannot be read:\n%v\nIt was kept as %s. DuxNav starts with a new session.", sessionFile, err, filepath.Base(bad))
		} else {
			u.persist = false
			err = i18n.Errorf("%s cannot be read:\n%v\nIt could not be set aside (%v), so this session is not saved.", sessionFile, err, qerr)
		}
		problems = append(problems, err)
	}
	if len(paths) == 0 {
		u.Open(home)
		return
	}
	u.Open(paths[0])
	if len(paths) > 1 {
		u.openPaths(paths, u.lister())
	}
}

// sessionTick saves the session once it has not changed for saveDelay.
// Snapshots are taken at most once per second.
func (u *Window) sessionTick(gtx layout.Context) {
	if !u.persist {
		return
	}
	if next := u.lastSnap.Add(time.Second); gtx.Now.Before(next) {
		if u.moved.Load() {
			// Moving the window may not cause further frames.
			u.sessionWake(gtx.Now, next)
		}
		return
	}
	u.lastSnap = gtx.Now
	s := u.Snapshot()
	if !reflect.DeepEqual(s, u.pending) {
		u.pending, u.changedAt = s, gtx.Now
	}
	if reflect.DeepEqual(u.pending, u.saved) {
		return
	}
	if wait := saveDelay - gtx.Now.Sub(u.changedAt); wait > 0 {
		u.sessionWake(gtx.Now, gtx.Now.Add(wait))
		return
	}
	u.saved = u.pending
	u.saver.save(u.saved)
}

// sessionWake asks for a frame at the time at, for sessionTick: a timer,
// not InvalidateCmd{At}, which replays input events. A timer that fires
// earlier and is still to come is enough; sessionTick asks again then.
func (u *Window) sessionWake(now, at time.Time) {
	if w := u.sessionWakeAt; w.After(now) && !w.After(at) {
		return
	}
	u.sessionWakeAt = at
	u.wakeAfter(at.Sub(now))
}

// saveSession writes the session synchronously (on exit).
func (u *Window) saveSession() {
	if !u.persist {
		return
	}
	u.saver.wait()
	if err := config.Save(sessionFile, u.Snapshot()); err != nil {
		dlog.Errorf("session: %v", err)
	}
}

// configSave writes a configuration file; a variable for tests.
var configSave = config.Save

// fileSaver writes a configuration file in the background, one write at a
// time, always the latest state: the UI goroutine never waits for the
// disk. failed (may be nil) is called on the writing goroutine.
type fileSaver[T any] struct {
	file   string
	failed func(error)
	mu     sync.Mutex
	next   *T
	busy   bool
	done   sync.WaitGroup
}

func (s *fileSaver[T]) save(v T) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next = &v
	if s.busy {
		return
	}
	s.busy = true
	s.done.Add(1)
	go func() {
		defer s.done.Done()
		for {
			s.mu.Lock()
			n := s.next
			s.next = nil
			if n == nil {
				s.busy = false
				s.mu.Unlock()
				return
			}
			s.mu.Unlock()
			if err := configSave(s.file, n); err != nil {
				dlog.Errorf("%s: %v", s.file, err)
				if s.failed != nil {
					s.failed(err)
				}
			}
		}
	}()
}

// idle reports whether no write is running or waiting.
func (s *fileSaver[T]) idle() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.busy
}

// wait blocks until the latest state is written.
func (s *fileSaver[T]) wait() { s.done.Wait() }

// loadSettings reads settings.json and favorites.json, rebuilds the tree
// from them and reads tabgroups.json, keymap.json and toolbars.json. It
// returns the messages of files that cannot be read (or entries of
// keymap.json and toolbars.json); the
// defaults stay, and the files are left as they are.
func (u *Window) loadSettings() []error {
	var problems []error
	s, doc, err := app.LoadSettingsDoc()
	u.settingsDoc, u.settingsLocked, u.settingsPath = doc, nil, ""
	if dir, derr := config.Dir(); derr == nil {
		u.settingsPath = filepath.Join(dir, app.SettingsFile)
	}
	if err != nil {
		dlog.Errorf("settings: %v", err)
		problems = append(problems, i18n.Errorf("%s: %v\nThe default settings are used; the file is left as it is.", app.SettingsFile, err))
		if doc == nil {
			u.settingsLocked = i18n.Errorf("%s cannot be read: %v. The default settings are used; editing is off.", app.SettingsFile, err)
			u.noteConfigError(app.SettingsFile, configErrRead) // reported once, here
		}
	}
	u.settings = s
	ownLanguages, langReport = readLangFiles("")
	if p := u.setLanguage(); p.err != nil { // before anything shows a text
		problems = append(problems, p.err)
		u.noteConfigError(languageIssue, p.kind) // reported once, here
	}
	applySearchMax(u)
	applyElevatedIdle(u)
	applyAdminCopies(u)
	u.systemDark = readSystemDark() // at start: may read the registry
	customThemes = readThemeList().themes
	if issue := u.setTheme(); issue.err != nil {
		problems = append(problems, issue.err)
		u.noteConfigError(issue.file, issue.kind) // reported once, here
		u.themeIssueFile = issue.file
	}
	u.setFontSize()
	if p := fontSizeProblem(&s); p != nil {
		dlog.Printf("settings: %s", p)
		problems = append(problems, p) // reloading reports it only if it changes
	}
	if s.Diagnostics.Pprof {
		applyPprof(u) // on its own goroutine
	}
	applyThumbCache(u) // on its own goroutine
	applyLogLevel(u)
	applyInexactNames(u)
	dlog.Printf("DuxNav %s started (%s)", version.Version(), version.Platform())
	applyUpdateCheck(u) // on a timer; the check on its own goroutine
	u.loadUpdateStage() // on its own goroutine
	startup.Mark("settings")
	u.readFonts() // at start: may read the disk
	startup.Mark("font index")
	u.setFont()
	startup.Mark("font")
	if p := fontProblem(&s); p != nil {
		dlog.Printf("settings: %s", p)
		problems = append(problems, p) // as the font size
	}
	// Before the first lister loads: the keys are computed while loading.
	if err := app.SetSortLanguage(s.Lister.SortLanguage); err != nil {
		dlog.Errorf("settings: %v", err)
		problems = append(problems, i18n.Errorf("%s: lister.sortLanguage: %v\nNames are sorted by the language of the system.", app.SettingsFile, err))
		app.SetSortLanguage("")
	}
	f, err := app.LoadFavorites()
	if err != nil {
		dlog.Errorf("favorites: %v", err)
		problems = append(problems, i18n.Errorf("%s cannot be read:\n%v\nNo favorites are shown, and none can be added until it can be read again; the file is left as it is.", app.FavoritesFile, err))
		u.noteConfigError(app.FavoritesFile, configErrRead) // reported once, here
	}
	u.favorites = f
	u.initTree()
	u.groups, u.groupsErr = loadTabGroups()
	if err := u.groupsErr; err != nil {
		dlog.Errorf("tab groups: %v", err)
		problems = append(problems, i18n.Errorf("%s cannot be read:\n%v\nSaved tab groups cannot be used until it can be read again; the file is left as it is.", tabGroupsFile, err))
		u.noteConfigError(tabGroupsFile, configErrRead) // reported once, here
	}
	u.presets, u.presetsErr = loadPresets()
	if err := u.presetsErr; err != nil {
		dlog.Errorf("presets: %v", err)
		problems = append(problems, i18n.Errorf("%s cannot be read:\n%v\nView presets cannot be used until it can be read again; the file is left as it is.", presetsFile, err))
		u.noteConfigError(presetsFile, configErrRead) // reported once, here
	}
	if rp := readRenamePresetsFile(); rp.err != nil {
		u.renamePresetsErr = rp.err
		dlog.Errorf("rename presets: %v", rp.err)
		problems = append(problems, i18n.Errorf("%s cannot be read:\n%v\nRename presets cannot be used until it can be read again; the file is left as it is.", renamePresetsFile, rp.err))
		u.noteConfigError(renamePresetsFile, configErrRead) // reported once, here
	} else {
		u.renamePresets = rp.ps
	}
	if fp := readFilterPresetsFile(); fp.err != nil {
		u.filterPresetsErr = fp.err
		dlog.Errorf("filters: %v", fp.err)
		problems = append(problems, i18n.Errorf("%s cannot be read:\n%v\nNamed filters cannot be used until it can be read again.", filterPresetsFile, fp.err))
		u.noteConfigError(filterPresetsFile, configErrRead) // reported once, here
	} else {
		u.filterPresets = fp.ps
	}
	km, ks, kp := loadKeymap()
	for _, p := range kp {
		dlog.Printf("keymap: %s", p)
	}
	u.keys, u.keymapState = km, ks
	switch { // reported once, here (configwatch.go)
	case ks.readErr != nil:
		u.noteConfigError(keymapFile, configErrRead)
	case len(kp) > 0:
		u.noteConfigError(keymapFile, configErrEntries)
	}
	problems = append(problems, kp...)
	tbs, ts, tp := loadToolbars()
	for _, p := range tp {
		dlog.Printf("toolbars: %s", p)
	}
	u.toolbarsState = ts
	u.setToolbars(tbs)
	switch { // reported once, here (configwatch.go)
	case ts.readErr != nil:
		u.noteConfigError(toolbarsFile, configErrRead)
	case len(tp) > 0:
		u.noteConfigError(toolbarsFile, configErrEntries)
	}
	problems = append(problems, tp...)
	cm, cs, cp := loadContextMenu()
	for _, p := range cp {
		dlog.Printf("context menu: %s", p)
	}
	u.ctxMenu, u.ctxMenuState = cm, cs
	switch { // reported once, here (configwatch.go)
	case cs.readErr != nil:
		u.noteConfigError(contextMenuFile, configErrRead)
	case len(cp) > 0:
		u.noteConfigError(contextMenuFile, configErrEntries)
	}
	return append(problems, cp...)
}

// tabSort returns the sort and the grouping of a saved tab; unknown further
// levels are dropped.
func tabSort(ts TabState) app.SortSpec {
	ls := []app.SortLevel{{Key: sortKey(ts.Sort), Desc: ts.Desc}}
	for _, t := range ts.Then {
		if slices.Contains(sortNames[:], t.Sort) {
			ls = append(ls, app.SortLevel{Key: sortKey(t.Sort), Desc: t.Desc})
		}
	}
	s := app.SortOf(ls)
	s.Group = groupOf(ts.Group)
	return s
}

// tabColumns returns the columns of a saved tab: by ID, or from the
// widths of an older session.
func tabColumns(ts TabState) []widget.Column {
	if len(ts.Cols) > 0 {
		ids := make([]string, len(ts.Cols))
		widths := make([]float32, len(ts.Cols))
		for i, c := range ts.Cols {
			ids[i], widths[i] = c.ID, c.Width
		}
		return savedFill(columnsOf(ids, widths), ts)
	}
	if len(ts.Columns) > 0 {
		return columnsOf(legacyColumns, ts.Columns)
	}
	return defaultColumns()
}

// binColumnsOf returns the columns of a kind of virtual location (colKind)
// saved in ts; none gives its default columns.
func binColumnsOf(kind int, ts TabState) []widget.Column {
	ids := make([]string, len(ts.Cols))
	widths := make([]float32, len(ts.Cols))
	for i, c := range ts.Cols {
		ids[i], widths[i] = c.ID, c.Width
	}
	return savedFill(columnsIn(kind, ids, widths), ts)
}

// savedFill sets the fill column of cs as saved in ts: the column marked
// Fill, none with NoFill, else (older sessions) Name as columnsIn left it.
func savedFill(cs []widget.Column, ts TabState) []widget.Column {
	for _, c := range ts.Cols {
		if c.Fill && columnIndex(cs, c.ID) >= 0 {
			return fillColumn(cs, c.ID)
		}
	}
	if ts.NoFill {
		return fillColumn(cs, "")
	}
	return cs
}

// tabFilter is the advanced filter of a saved tab; one that is not valid
// (an older or edited session) is logged and dropped, without a dialog.
func tabFilter(ts TabState) app.AdvFilter {
	var f app.AdvFilter
	for k, v := range ts.Filter {
		if err := f.Set(k, v); err != nil {
			dlog.Printf("session: filter of tab %q dropped: %v", ts.Path, err)
			return app.AdvFilter{}
		}
	}
	return f
}

// tabShowSystem is the system files switch of a saved tab; sessions from
// before the switch was separate used showHidden for both.
func tabShowSystem(ts TabState) bool {
	if ts.ShowSystem != nil {
		return *ts.ShowSystem
	}
	return ts.ShowHidden
}
