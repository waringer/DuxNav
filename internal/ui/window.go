// Package ui builds the main window from the widgets and routes input to
// the application state.
package ui

import (
	"context"
	"image"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	gioapp "gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/diag/startup"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/icons"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/autostart"
	"github.com/waringer/DuxNav/internal/platform/shellreg"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/update"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
	"github.com/waringer/DuxNav/internal/vfs/recyclebin"
)

// Window is the main window: two panes (listers with tabs) and a splitter.
type Window struct {
	setTitle func(string)
	th       *theme.Theme
	colors   atomic.Pointer[theme.Colors] // of th, for the job windows (applyTheme)
	fontSize atomic.Int32                 // of th in points, for the job windows (applyFontSize)
	fontFace atomic.Pointer[string]       // of th, for the job windows (applyFont)
	// searchMax is tabs.searchMaxFileSize in bytes, for the searches
	// (app.SearchFS.MaxContent), which run on goroutines of their own.
	searchMax atomic.Int64
	// iconOverrides are the UI icons of the own theme in th, for the job
	// windows (applyTheme); nil for the built-in icons.
	iconOverrides atomic.Pointer[uiicons.Overrides]
	ws            *app.Workspace
	panes         [2]paneView
	views         map[*app.Lister]*tabView
	split         widget.Splitter

	menu     widget.MenuHost
	menuActs []func(gtx layout.Context)
	menuGen  int  // counts opened menus; late shell results check it
	menuOpen bool // the menu was open in the last frame
	// menuClosed runs once when the menu closes or is replaced, after the
	// chosen action.
	menuClosed func()
	native     nativeState

	dlg        widget.Dialog // modal dialog over the window
	dlgDone    func(widget.DialogResult)
	clipNext   string         // text the result of a dialog puts on the clipboard
	about      aboutView      // the body of the About dialog (about.go)
	dlgQueue   []queuedDialog // dialogs waiting for the open one
	iconPanel  iconPanel      // icon of a favorite or toolbar entry (favicon.go)
	hover      dragHoverState // a drag of files over the window (draghover.go)
	jobs       jobsState
	copies     adminCopies
	dates      dateClock               // time and midnight redraw of the date columns (datecells.go)
	freePoll   freePoll                // regular reread of the free space (freepoll.go)
	pprof      pprofCtl                // the profiling server of the settings (setpanel_diag.go)
	upd        updateCheck             // the check for new versions (updatecheck.go)
	explorer   explorerState           // the replacement of the Explorer (explorer.go)
	autostart  autostartState          // the start with Windows (autostart.go)
	jw         jobWindows              // open job windows (jobwindow.go)
	jobWindows bool                    // real job windows may open (off in tests)
	onShowJob  func(id int, auto bool) // tests: replaces opening a job window

	tree      treeState
	icons     *icons.Cache  // file icons, loaded in the background
	thumbView thumbView     // thumbnails of the tile views
	viewer    viewerView    // the viewer panel (M10c1)
	sizes     *app.DirSizes // folder sizes, computed in the background
	bin       binView       // columns and sort of the recycle bin, in all tabs
	search    sharedView    // columns and sort of search results, in all tabs
	drives    sharedView    // columns and sort of ThisPC, in all tabs
	settings  app.Settings
	favorites *app.Favorites
	// favoritesPending is favorites.json reloaded while favorites were
	// edited (favoritesBusy).
	favoritesPending *app.FavoritesRead
	// favoritesMoves are the folders moved that the favorites do not follow
	// yet (favoritesFollow), the oldest first.
	favoritesMoves []folderMoves
	// systemDark is the light/dark choice of the system, for the theme
	// "system" (setSystemDark).
	systemDark bool
	// themeIssueFile is the theme file whose dialog is shown (reportTheme).
	themeIssueFile string

	invalidate func()
	// closeWindow closes the window as its × does (running jobs ask
	// first); nil in tests that do not set it.
	closeWindow func()
	// restore is what the restart under way puts in place (backuprestore.go).
	restore *Restore
	postMu  sync.Mutex
	posted  []func() // run on the UI goroutine at the next frame
	// openDone is closed once the last call of openPaths posted its tabs;
	// nil before the first.
	openDone chan struct{}

	pointer    image.Point // last pointer position in window coordinates
	ptrTag     int
	busy       busyCursor // the "working" pointer while the lister loads (busycursor.go)
	paneOrigin [2]image.Point
	drop       dropState  // drag & drop onto the window
	links      linkDirs   // folders of the shortcuts under a drag (linkdirs.go)
	cut        cutSet     // paths cut to the clipboard: faded icons (cut.go)
	clipOwn    clipOwn    // what our own last copy or cut put on the clipboard (cut.go)
	jobMarks   jobMarkSet // sources and targets of running copies and moves (jobmarks.go)
	tabDrag    tabDrag    // a tab dragged to the other lister
	// The last tab group saved or loaded per pane, and of both: the
	// name offered when saving.
	lastGroup     [2]string
	lastGroupBoth string
	// The new folders dialog was last used with several names (session).
	newFoldersMulti bool

	focusList  bool         // request the keyboard focus for the active list
	cmdHistory []string     // lines run in the command bar, the newest last
	prompt     *promptState // command line asking for a {prompt:…}, or nil
	seqs       []*cmdSeq    // command lines of buttons running one after the other
	jobOwner   *cmdSeq      // sequence that owns the jobs added now, nil if none
	title      string

	// Session persistence (session.go); off in tests unless enabled.
	persist       bool
	hook          windowHook  // native window (hook_windows.go); nil in tests
	moved         atomic.Bool // the window placement changed since the last snapshot
	placement     *WindowPlacement
	jobPlacement  *WindowPlacement // of the job window
	saved         Session
	pending       Session
	changedAt     time.Time
	lastSnap      time.Time
	sessionWakeAt time.Time // the timer of sessionWake fires then
	saver         fileSaver[Session]

	// The saved tab groups (tabgroups.go): read at the start and when the
	// file changes (reloadTabGroups), kept here, written in the background
	// (groupsOwn: the documents written). While groupsErr says why
	// the file cannot be read, the groups kept can only be loaded.
	groups      []TabGroup
	groupsErr   error
	groupsSaver fileSaver[tabGroups]
	groupsOwn   app.OwnDocs

	// The view presets (presets.go): read at the start and when the file
	// changes (reloadPresets), kept here, written in the background
	// (presetsOwn: the documents written). While presetsErr says
	// why the file cannot be read, the presets kept can only be applied.
	// lastPreset is the name last saved, offered when saving again.
	presets      []viewPreset
	presetsErr   error
	presetsSaver fileSaver[viewPresets]
	presetsOwn   app.OwnDocs
	lastPreset   string

	// The presets of the rename panel (renamepresets.go): read at the
	// start and when the file changes (reloadRenamePresets), sorted by
	// name, written in the background (renamePresetsOwn: the documents
	// written). While renamePresetsErr says why the file cannot
	// be read, those kept from before still apply but cannot be changed.
	// lastRenamePreset is the name last loaded or saved, offered when
	// saving.
	renamePresetsSaver fileSaver[renamePresetsDoc]
	renamePresetsOwn   app.OwnDocs
	lastRenamePreset   string
	renamePresets      []renamePreset
	renamePresetsErr   error

	// The named filters (filterpresets.go): read at the start and when
	// the file changes (reloadFilterPresets), sorted by name, written in
	// the background (filterPresetsOwn: the documents written).
	// While filterPresetsErr says why the file cannot be read, those kept
	// from before still apply but cannot be changed. lastFilterPreset is
	// the name last applied or saved, offered when saving.
	filterPresets      []filterPreset
	filterPresetsErr   error
	filterPresetsSaver fileSaver[filterPresetsDoc]
	filterPresetsOwn   app.OwnDocs
	lastFilterPreset   string

	// keys are the keys of the lists and the tree: the defaults with
	// keymap.json applied, read at the start (keymap.go); keymapState is
	// what was read, for the key panel (keypanel.go).
	keys        keymap
	keymapState keymapState
	keyPanel    keyPanel
	keymapSaver fileSaver[map[string]any] // keymap.json, changed in the key panel

	// toolbarsState is what was read from toolbars.json at the start, for
	// the panel "Toolbars" (toolpanel.go).
	toolbarsState toolbarsState
	toolPanel     toolPanel
	ctxPanel      toolPanel                 // the page "Context menu" (ctxmenudoc.go)
	favPanel      toolPanel                 // the page "Favorites" (favdoc.go)
	favState      favState                  // what that page knows beyond the favorites
	menuPage      *toolPanel                // the menu page shown in the panel "Settings", nil none (menudoc.go)
	toolCmds      toolCmds                  // the command list at its right (toolcmds.go)
	toolbarsSaver fileSaver[map[string]any] // toolbars.json, changed in the panel

	// ctxMenu are the good entries of contextmenu.json, read at the start
	// (ctxmenu.go); ctxMenuState is what was read, all of it.
	ctxMenu      []ctxMenuEntry
	ctxMenuState ctxMenuState
	ctxMenuSaver fileSaver[map[string]any] // contextmenu.json, changed in the panel

	// settingsDoc is settings.json as read at the start, changed in the
	// panel "Settings" (setpanel.go) and saved from there; nil if the file
	// could not be read, settingsLocked says so then. settingsPath is the
	// file, "" if the directory is unknown.
	settingsDoc    map[string]any
	settingsLocked error
	settingsPath   string
	setPanel       setPanel
	renamePanel    renamePanel
	settingsSaver  fileSaver[map[string]any]
	// settingsOwn are the last documents given to settingsSaver (DocKey),
	// so that reading them back is no change from outside
	// (configwatch.go).
	settingsOwn app.OwnDocs
	// keymapOwn are the last documents given to keymapSaver (canonKey);
	// keymapPending is keymap.json reloaded while the key panel records or
	// edits, applied when it ends (configwatch.go).
	keymapOwn     app.OwnDocs
	keymapPending *keymapRead
	// toolbarsOwn are the last documents given to toolbarsSaver
	// (canonKey); toolbarsPending is toolbars.json reloaded while the
	// toolbars are edited, dragged or run a sequence (configwatch.go).
	toolbarsOwn     app.OwnDocs
	toolbarsPending *toolbarsRead
	// ctxMenuOwn are the last documents given to ctxMenuSaver (canonKey).
	ctxMenuOwn app.OwnDocs
	// ctxMenuPending is contextmenu.json reloaded while an entry was
	// edited (ctxMenuBusy).
	ctxMenuPending *ctxMenuRead
	// configErr are the errors of configuration files reported since they
	// were last without errors, by file (showConfigError).
	configErr map[string]configErrState

	// toolbars are the toolbars above the tree and the panes, read from
	// toolbars.json at the start (toolbar.go); toolbarOff hides them (Set
	// TOOLBAR, session). barTop and barBottom are the heights of those at
	// the top and at the bottom in the last frame: the tree and the panes
	// lie between them.
	toolbars   []toolbarView
	toolbarOff bool
	barTop     int
	barBottom  int
	barDrag    barDrag           // a button dragged with Alt (toolbardrag.go)
	barMove    barMove           // a toolbar dragged by its grip (toolbarmove.go)
	barGrip    bool              // Alt is held over a toolbar: the grips show
	barRects   []image.Rectangle // of the toolbars in the window, last frame
	fileDrop   fileDrop          // a file dragged over the toolbars or the panel (toolbardrop.go)
}

// binSource lists the items of the recycle bin for the lister; a variable
// for tests, which must not read the real recycle bin.
var binSource = func(u *Window) func(context.Context) ([]string, error) { return u.binItems }

// localFS is the file system of the listers for folders; a variable for
// tests that hold a listing back.
var localFS = func() vfs.Provider { return local.FS{} }

// provider is the file system of a lister: local folders, search results
// and the recycle bin where the platform has one.
func (u *Window) provider() vfs.Provider {
	base := localFS()
	routes := map[string]vfs.Provider{app.SearchRoot: app.SearchFS{Base: base, MaxContent: u.searchMax.Load}}
	if hasRecycleBin {
		routes[app.RecycleBin] = recyclebin.FS{Items: binSource(u)}
	}
	return vfs.Mux{Default: base, Routes: routes}
}

// New creates the window state. invalidate requests a redraw from any
// goroutine; setTitle changes the window title. Call Open before the first
// frame.
func New(invalidate func(), setTitle func(string)) *Window {
	th := theme.New(platform.UIFont())
	startup.Mark("theme") // the shaper and its fonts
	u := &Window{
		invalidate: invalidate,
		setTitle:   setTitle,
		th:         th,
		views:      map[*app.Lister]*tabView{},
		split:      widget.Splitter{Bar: 4, MinSize: 160},
		focusList:  true,
		settings:   app.DefaultSettings(),
		favorites:  &app.Favorites{},
		icons:      icons.New(icons.OS(), invalidate),
		thumbView:  newThumbView(invalidate),
		viewer:     newViewerView(),
		keys:       defaultKeymap(),
	}
	u.setPanel.split = newSetSplit()
	u.sizes = app.NewDirSizes(local.FS{}, invalidate)
	u.bin, u.search, u.drives = newBinView(), newSearchView(), newDrivesView()
	u.ws = app.NewWorkspace(func() *app.Lister {
		l := app.NewLister(u.provider(), invalidate)
		l.Sizes = u.sizes
		l.OpenAdmin = openAdmin(u)
		l.OpenAdminFile = func(f app.AdminFile) { u.openAdminFile(l, f) }
		l.VirtualSort = map[int]*app.SortSpec{app.KindBin: &u.bin.sort, app.KindSearch: &u.search.sort, app.KindDrives: &u.drives.sort}
		l.OnDirsChanged = func(path string) { u.tree.model.ReloadPath(path) }
		return l
	})
	u.menu.Wake = u.wakeAfter
	u.saver.file = sessionFile
	u.groupsSaver.file = tabGroupsFile
	u.groupsSaver.failed = func(err error) {
		u.post(func() { u.showError(i18n.T("Tab groups"), i18n.Tf("The tab groups could not be saved:\n%v", err)) })
	}
	u.presetsSaver.file = presetsFile
	u.presetsSaver.failed = func(err error) {
		u.post(func() { u.showError(i18n.T("Presets"), notSaved(presetsFile, err)) })
	}
	u.renamePresetsSaver.file = renamePresetsFile
	u.renamePresetsSaver.failed = func(err error) {
		u.post(func() { u.showError(i18n.T("Rename presets"), notSaved(renamePresetsFile, err)) })
	}
	u.filterPresetsSaver.file = filterPresetsFile
	u.filterPresetsSaver.failed = func(err error) {
		u.post(func() { u.showError(i18n.T("Filters"), notSaved(filterPresetsFile, err)) })
	}
	u.keymapSaver.file = keymapFile
	u.keymapSaver.failed = func(err error) {
		u.post(func() { u.showError(i18n.T("Keys"), notSaved(keymapFile, err)) })
	}
	u.toolbarsSaver.file = toolbarsFile
	u.toolbarsSaver.failed = func(err error) {
		u.post(func() { u.showError(i18n.T("Toolbars"), notSaved(toolbarsFile, err)) })
	}
	u.ctxMenuSaver.file = contextMenuFile
	u.ctxMenuSaver.failed = func(err error) {
		u.post(func() { u.showError(i18n.T("Context menu"), notSaved(contextMenuFile, err)) })
	}
	u.settingsSaver.file = app.SettingsFile
	u.settingsSaver.failed = func(err error) {
		u.post(func() { u.showError(i18n.T("Settings"), notSaved(app.SettingsFile, err)) })
	}
	u.initTree()
	u.iconPanel.init()
	u.keyPanel.init()
	u.toolPanel.init(toolbarsDoc{u})
	u.ctxPanel.init(ctxMenuDoc{u})
	u.favPanel.init(favDoc{u})
	for _, p := range u.menuPanels() {
		p.list.Wake = u.wakeAfter
		u.initToolCompletion(p)
	}
	u.toolCmds.init()
	u.toolCmds.list.Wake = u.wakeAfter
	u.initKeyCompletion()
	u.initSetDirCompletion()
	for _, l := range u.keyPanel.lists() {
		l.Wake = u.wakeAfter
		// A slow click on the cursor row edits it.
		l.SlowClick = func(i int) bool { return i == u.keyPanel.cursor && u.keyActionEnabled(keyActEdit) }
	}
	startup.Mark("ui.New")
	return u
}

// wakeAfter asks for a frame after d, from any goroutine: a timer, not
// InvalidateCmd{At}, which replays input events (lost clicks).
func (u *Window) wakeAfter(d time.Duration) { time.AfterFunc(d, u.invalidate) }

// Open shows start in both panes.
func (u *Window) Open(start string) {
	u.ws.AddTab(0, start, -1, true)
	u.ws.AddTab(1, start, -1, true)
}

// Since is what happened before this start of DuxNav.
type Since struct {
	UpdatedFrom string // the version an update just replaced, "" if none: a line says so once
	Restored    string // Restore.Apply of the process before, "" if none: a dialog says so
}

// Exit is what is to be done after the window closed.
type Exit struct {
	Restart bool     // install an update that waits, then start anew
	Restore *Restore // before that; nil for none
}

// dropRestart takes back that DuxNav starts anew once the window closes.
func (u *Window) dropRestart() { u.upd.inst.restart, u.restore = false, nil }

// Run restores the session, opens paths (may be none) in tabs and
// processes window events until the window is closed. home is shown without
// a session.
// Paths received on remote (later starts of DuxNav; may be nil) open in
// tabs too, and the window comes to the front. since is what happened before
// this start. The Exit says whether the window closed to start anew.
// atSignIn: Windows started DuxNav at sign-in (--autostart); with the
// setting Start minimized the window opens minimized.
func Run(w *gioapp.Window, paths []string, home string, since Since, remote <-chan []string, atSignIn bool) (Exit, error) {
	u := New(w.Invalidate, func(t string) { w.Option(gioapp.Title(t)) })
	u.persist = true
	u.jobWindows = true
	// Not synchronous from the UI goroutine: the window pumps no
	// messages during a frame.
	u.closeWindow = func() { go w.Perform(system.ActionClose) }
	if update.IsRelease(since.UpdatedFrom) {
		u.upd.inst.updatedFrom = since.UpdatedFrom
	}
	u.queue()
	widget.DoubleClickTime = platform.DoubleClickTime()
	if runtime.GOOS == "windows" {
		u.explorer.reg = shellreg.User
		u.explorer.check = true // after the session: it holds explorerKeep
		u.autostart.reg = autostart.User
		u.autostart.check = true // one question for both (checkStartExe)
		u.readExplorer()
		u.readAutostart()
	}
	u.Start(paths, home)
	u.reportRestored(since.Restored)
	go writeSchemas() // for editors of the configuration (schema.go)
	go writeLangTemplate()
	if remote != nil {
		go func() {
			for paths := range remote {
				u.post(func() { u.openRemote(paths) })
			}
		}()
	}
	// Set before the native window exists, so it opens that way.
	switch startMode(atSignIn, u.settings.System.StartMinimized, u.placement) {
	case gioapp.Minimized:
		w.Option(gioapp.Minimized.Option())
		if u.placement != nil {
			u.placement.Minimized = true // the hook keeps it minimized
		}
	case gioapp.Maximized:
		w.Option(gioapp.Maximized.Option())
	}
	defer u.closeWork() // registered first, so it runs last
	defer u.icons.Close()
	defer u.thumbView.close()
	defer u.jw.closeAll() // before the queue stops
	defer u.ws.Close()
	defer u.favorites.Wait()
	defer u.groupsSaver.wait()
	defer u.presetsSaver.wait()
	defer u.renamePresetsSaver.wait()
	defer u.filterPresetsSaver.wait()
	defer u.keymapSaver.wait()
	defer u.toolbarsSaver.wait()
	defer u.ctxMenuSaver.wait()
	defer u.settingsSaver.wait()
	defer u.watchConfig()() // stops before the savers are waited for
	defer u.watchSystemTheme()()
	defer u.watchBin()()
	defer u.watchThemes()()
	defer u.watchLang()()
	defer func() { u.tree.model.Close() }()
	defer u.saveSession()
	defer u.upd.close()
	var ops op.Ops
	shown, drawn := false, false
	for {
		e := w.Event()
		if !shown {
			shown = true
			startup.Mark("window") // the first event: the native window exists
		}
		switch e := e.(type) {
		case gioapp.DestroyEvent:
			if u.setPanel.show {
				u.takeSettingsEdits() // saved before the savers are waited for
			}
			if e.Err != nil || !u.upd.inst.restart {
				return Exit{}, e.Err
			}
			return Exit{Restart: true, Restore: u.restore}, nil
		case *gioapp.ClosingEvent:
			if !u.jobs.quitOK && u.queue().Active() > 0 {
				e.Abort()
				u.dropRestart() // a job started meanwhile: no update unasked
				u.post(func() { u.confirmQuit(func() { w.Perform(system.ActionClose) }) })
			}
		case gioapp.FrameEvent:
			gtx := gioapp.NewContext(&ops, e)
			u.Layout(gtx)
			e.Frame(gtx.Ops)
			if !drawn {
				drawn = true
				startup.Mark("first frame")
				dlog.Printf("%s", startup.Report())
			}
		default:
			u.viewEvent(e, w.Invalidate)
		}
	}
}

// lister returns the active lister.
func (u *Window) lister() *app.Lister { return u.ws.Lister() }

// Layout handles input and draws one frame.
func (u *Window) Layout(gtx layout.Context) layout.Dimensions {
	u.runPosted()
	u.applyPendingKeymap(false)
	u.applyPendingToolbars()
	u.applyPendingCtxMenu()
	u.applyPendingFavorites()
	u.icons.Update()
	u.thumbView.update()
	u.sizes.Update()
	u.dialogUpdate(gtx)
	u.tabDialogsUpdate(gtx)
	ws := u.ws
	for _, p := range ws.Panes {
		for _, l := range p.Tabs {
			l.Update()
			u.sizes.AskDrive(l.Path) // known when a menu opens
			u.syncPlaceholders(l)
		}
	}
	u.autoShowJobs(gtx)
	u.tickDates(gtx)
	u.tickFreeSpace()
	u.takeMessages() // errors of the listers as dialogs, not in the status bar
	u.updateTree()
	u.followTreeRename(gtx)
	u.trackPointer(gtx)
	u.menuUpdate(gtx)
	u.stepSequences(gtx)
	u.treeFocus(gtx)
	u.crumbDropdowns(gtx)
	u.filterMenus()
	u.treeEvents(gtx)
	u.tree.split.Update(gtx)
	u.viewer.side.Update(gtx)
	u.viewer.below.Update(gtx)
	u.updateViewerMid(gtx)
	u.updateIconPanel()
	u.iconPanelEvents(gtx)
	u.keyPanelEvents(gtx)
	for _, p := range u.menuPanels() {
		u.toolPanelEvents(gtx, p)
	}
	u.setPanelEvents(gtx)
	u.renamePanelEvents(gtx)
	u.updateBarEvents(gtx)
	u.toolCmdsEvents(gtx)
	// A focus request raised while handling input (new tab, other pane) is
	// executed in the next frame: the router drops the focus of a tag whose
	// key filters were not registered in the frame of the FocusCmd.
	focus := u.focusList
	u.focusList = false
	if u.panelShown() && focus {
		// The panes are hidden: the panel takes the focus meant for them. An
		// open menu or dialog (a question from a menu) keeps it and asks for
		// it again when it closes (menuUpdate, dialogUpdate).
		switch {
		case u.menu.IsOpen() || u.dlg.IsOpen():
		case u.keyPanel.show:
			u.keyPanel.focusReq = true
		case u.menuPage != nil:
			u.menuPage.focusReq = true
		case u.renamePanel.show:
			u.renamePanel.focusReq = true
		default:
			u.setPanel.focusReq = true
		}
		focus = false
		gtx.Execute(op.InvalidateCmd{})
	}
	for i := range ws.Panes {
		if ws.Visible(i) {
			p := u.pane(i)
			if u.menu.IsOpen() || u.dlg.IsOpen() || p.tv.ask.dlg.IsOpen() {
				// Renaming that ended just before or went on to the next entry
				// (a failing rename asks at once, also in the tab, U3d) must not
				// take the focus from the dialog.
				p.tv.list.Yield()
			}
			u.panePointer(gtx, p)
			u.runCommandBar(gtx, p)
			u.runPromptBar(gtx, p)
			u.handleListKeys(gtx, p)
		}
	}
	u.split.Ratio = ws.Split
	if u.split.Update(gtx) {
		ws.Split = u.paneSplit(u.split.Ratio)
	}
	if focus && (u.menu.IsOpen() || u.dlg.IsOpen()) {
		u.focusList, focus = true, false // the menu or dialog keeps the focus
	}
	if tv := u.view(u.lister()); focus && (tv.adv.wantFocus > 0 || tv.search.wantFocus > 0) {
		focus = false // the panel "Filter" or "Search" just opened keeps it
	}
	if focus {
		if tv := u.view(u.lister()); tv.ask.dlg.IsOpen() {
			tv.ask.dlg.Focus() // the question of the tab (U3b), in its next Update
		} else {
			gtx.Execute(key.FocusCmd{Tag: tv.list.Tag()})
		}
	}
	if focus || u.focusList { // deliver the FocusEvent / execute the request
		gtx.Execute(op.InvalidateCmd{})
	}
	u.updateTitle()

	// The toolbars at the top; the tree and the panes (or the key panel)
	// below them.
	u.fileDrop = u.fileDropAt(u.hover.at, u.hover.active, u.hover.alt)
	if u.toolCmds.drag.on {
		u.fileDrop = u.cmdDragDrop() // a line of the command list
	}
	busy := u.pushBusyCursor(gtx) // around all but menus, dialogs and ptrTag
	u.barTop, u.barBottom = u.layoutToolbars(gtx)
	u.barTop += u.layoutUpdateBar(gtx, u.barTop) // the tree and the panes go below it
	below := op.Offset(image.Pt(0, u.barTop)).Push(gtx.Ops)
	bgtx := gtx
	bgtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-u.barTop-u.barBottom, 0)
	bgtx.Constraints.Min.Y = min(bgtx.Constraints.Min.Y, bgtx.Constraints.Max.Y)
	main := u.layoutPanesWithViewer
	if u.renamePanel.show {
		main = u.layoutRenamePanel
	}
	if u.setPanel.show { // with the key and toolbar pages
		main = u.layoutSettingsPanel
	}
	var dims layout.Dimensions
	off := image.Pt(0, u.barTop)
	if u.treeVisible() {
		dims = u.tree.split.Layout(bgtx, u.th, u.layoutTree, main)
		off.X = u.tree.split.BarPos() + gtx.Dp(u.tree.split.Bar)
	} else {
		dims = main(bgtx)
	}
	below.Pop()
	dims.Size.Y += u.barTop + u.barBottom
	u.paneOrigin[0] = u.paneOrigin[0].Add(off)
	u.paneOrigin[1] = u.paneOrigin[1].Add(off)
	u.viewer.origin = u.viewer.origin.Add(off)
	u.iconPanel.origin = u.iconPanel.origin.Add(off)
	u.keyPanel.origin = u.keyPanel.origin.Add(off)
	for _, p := range u.menuPanels() {
		p.origin = p.origin.Add(off)
	}
	u.setPanel.origin = u.setPanel.origin.Add(off)
	u.renamePanel.origin = u.renamePanel.origin.Add(off)
	u.toolCmds.origin = u.toolCmds.origin.Add(off)

	u.setTipRooms(gtx)
	u.buildDropMap(gtx)
	u.dragHover(gtx)
	u.layoutDropHover(gtx)
	u.finishTabDrag()
	u.layoutTabGhost(gtx)
	busy.Pop()

	// Pointer position in window coordinates (menus open there).
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &u.ptrTag)
	pass.Pop()
	area.Pop()

	u.menu.Layout(gtx, u.th)
	u.dlg.Layout(gtx, u.th)
	if (u.favoritesPending != nil || len(u.favoritesMoves) > 0 && u.favorites.Err == nil) && !u.favoritesBusy() {
		u.invalidate() // the editing ended in this frame: applied in the next
	}
	u.sessionTick(gtx)
	return dims
}

func (u *Window) trackPointer(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &u.ptrTag, Kinds: pointer.Press | pointer.Move | pointer.Drag})
		if !ok {
			return
		}
		if pe, ok := ev.(pointer.Event); ok {
			u.pointer = image.Pt(int(pe.Position.X), int(pe.Position.Y))
			if pe.Kind == pointer.Press {
				u.notePress()
			}
		}
	}
}

func (u *Window) updateTitle() {
	//i18n:skip the name of the program
	const name = "DuxNav – "
	t := name + i18n.T(widget.RootLabel)
	switch p := u.lister().Path; {
	case app.IsSearch(p):
		t = name + app.SearchTitle(p)
	case p != app.ThisPC:
		t = name + tabLabelFull(p)
	}
	if t != u.title {
		u.title = t
		u.setTitle(t)
	}
}

// post runs f on the UI goroutine before the next frame. It may be called
// from any goroutine.
func (u *Window) post(f func()) {
	u.postMu.Lock()
	u.posted = append(u.posted, f)
	u.postMu.Unlock()
	u.invalidate()
}

func (u *Window) runPosted() {
	u.postMu.Lock()
	fs := u.posted
	u.posted = nil
	u.postMu.Unlock()
	for _, f := range fs {
		f()
	}
}

// layoutPanes draws the visible panes and records their origins relative
// to gtx.
func (u *Window) layoutPanes(gtx layout.Context) layout.Dimensions {
	ws := u.ws
	u.paneOrigin = [2]image.Point{}
	// The viewer instead of the other pane: in its half (ws.Solo).
	other := ws.Solo && u.viewer.show
	if !ws.Both() && !other {
		return u.layoutPane(gtx, ws.Active)
	}
	u.split.Axis = layout.Horizontal
	if ws.Horizontal {
		u.split.Axis = layout.Vertical
	}
	if u.viewerBetween() {
		return u.layoutPanesBetween(gtx)
	}
	half := func(i int) layout.Widget {
		if other && i != ws.Active {
			return u.layoutViewer
		}
		return func(gtx layout.Context) layout.Dimensions { return u.layoutPane(gtx, i) }
	}
	dims := u.split.Layout(gtx, u.th, half(0), half(1))
	off := image.Pt(u.split.BarPos()+gtx.Dp(u.split.Bar), 0)
	if ws.Horizontal {
		off = image.Pt(0, off.X)
	}
	u.paneOrigin[1] = off
	if other {
		u.viewer.origin = u.paneOrigin[1-ws.Active]
	}
	return dims
}

// notePress tells the visible lists about a press anywhere in the window:
// it ends an open rename unless it hits the editor.
func (u *Window) notePress() {
	for i := range u.ws.Panes {
		if u.ws.Visible(i) {
			u.pane(i).tv.list.NotePress()
		}
	}
	if u.keyPanel.show {
		u.keyPanel.list.NotePress()
	}
	if u.menuPage != nil {
		u.menuPage.list.NotePress()
	}
}

// panelShown reports whether a panel ("Keys", "Toolbars", "Settings",
// "Rename") is shown in place of the panes.
func (u *Window) panelShown() bool {
	return u.keyPanel.show || u.menuPage != nil || u.setPanel.show || u.renamePanel.show
}

// Minimum size of the main window in dp: two lists with toolbar, path bar
// and the folder tree stay usable.
const (
	MinWindowWidth  = 900
	MinWindowHeight = 520
)

// startMode is how the window opens: minimized when Windows started DuxNav
// (autostart) and the setting Start minimized is on, else maximized if it
// was so at the end of the last session (p), else windowed.
func startMode(autostart, minimized bool, p *WindowPlacement) gioapp.WindowMode {
	switch {
	case autostart && minimized:
		return gioapp.Minimized
	case p != nil && p.Maximized:
		return gioapp.Maximized
	}
	return gioapp.Windowed
}
