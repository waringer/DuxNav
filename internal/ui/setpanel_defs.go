package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/update"
)

// settingDef is a setting of settings.json shown in the panel "Settings":
// a choice of values (values, labels, get, set) or a switch (isOn,
// switchTo; label is the label of the checkbox).
type settingDef struct {
	page  int
	path  string // in settings.json, keys separated by dots
	label string
	help  string
	// warning, if set, stands out below the help of a checkbox, on as many
	// lines as it needs: what switching it on puts at risk.
	warning string
	values  []string // as saved
	labels  []string // as shown, one per value
	get     func(s *app.Settings) string
	set     func(s *app.Settings, v string)
	// options, if set, gives the values and labels in place of values
	// and labels, for options that depend on the settings (a value of
	// the file that is not one of the options).
	options func(s *app.Settings) (values, labels []string)
	// jsonValue, if set, turns a value into what is saved (a number or
	// null instead of the string).
	jsonValue func(v string) any
	// free, if set, takes a value of the command Settings that is none of
	// the options but one the file allows (a number), in its spelling.
	free func(v string) (string, bool)
	// list shows the choice as a setList (a filter field above a list of
	// many options; Enter or a click chooses) instead of a RadioGroup,
	// with column as the title of its column.
	list   bool
	column string
	// field shows the setting as a text field (setField) with column as
	// its label; free takes what is typed, and fieldHint says below the
	// field what it takes when free does not.
	field     bool
	fieldHint string
	// dir is for a folder: the field has the width of a path and lists
	// the folders that start with the text, as the path bar does.
	dir bool
	// note, if set, is a line below the help that says how things stand,
	// such as where a server runs; bad shows it as an error.
	note func(u *Window) (text string, bad bool)

	// section, if set, is the section of the page the setting is in (one of
	// setSections): the page shows it under the name of the section,
	// indented, without its own label.
	section string
	// inline shows the field of the setting at the right of the checkbox
	// of the setting before it, with no help of its own, while both are
	// shown and the form shows no search.
	inline bool
	// across shows the options side by side, column before them.
	across bool

	isOn     func(s *app.Settings) bool
	switchTo func(s *app.Settings, on bool)

	// extOn, extSet and extReady make a switch that is not in
	// settings.json but kept elsewhere (explorerSetting): extOn tells
	// whether it is on, extSet switches it, and it is grey until extReady.
	extOn    func(u *Window) bool
	extSet   func(u *Window, on bool)
	extReady func(u *Window) bool

	// apply makes a change take effect where u.settings is not read
	// every frame (the tree); nil if nothing is needed.
	apply func(u *Window)
	// enabled, if set, reports whether the setting has an effect with the
	// others; if not, it is grey and cannot be changed.
	enabled func(s *app.Settings) bool
	// greyWhen, if set, makes the setting grey and unchangeable while it
	// has no effect because of something outside settings.json (the start
	// with Windows).
	greyWhen func(u *Window) bool
}

// isOff reports whether d is grey in s: the file is locked or d has no
// effect.
func (d settingDef) isOff(s *app.Settings, locked bool) bool {
	return locked || d.enabled != nil && !d.enabled(s)
}

// isSwitch reports whether d is a checkbox.
func (d settingDef) isSwitch() bool { return d.isOn != nil || d.extOn != nil }

// external reports whether d is not in settings.json (extOn).
func (d settingDef) external() bool { return d.extOn != nil }

// on reports whether switch d is on in u.
func (d settingDef) on(u *Window) bool {
	if d.extOn != nil {
		return d.extOn(u)
	}
	return d.isOn(&u.settings)
}

// greyIn reports whether d is grey in u; locked: settings.json is
// locked, which an external setting does not mind.
func (d settingDef) greyIn(u *Window, locked bool) bool {
	if d.extOn != nil {
		return !d.extReady(u)
	}
	if d.greyWhen != nil && d.greyWhen(u) {
		return true
	}
	return d.isOff(&u.settings, locked)
}

// isBool: a choice of exactly the values true and false (a switch shown as
// two options); Settings takes on, off and toggle for it as well.
func (d settingDef) isBool() bool {
	return d.options == nil && len(d.values) == 2 && slices.Contains(d.values, "true") && slices.Contains(d.values, "false")
}

// applyTreeVisibility lists the tree again with the hidden and system
// folders of the settings.
func applyTreeVisibility(u *Window) {
	u.tree.model.SetVisibility(u.settings.Tree.ShowHidden, u.settings.Tree.SystemShown())
}

// settingDefs are the settings of the panel, in their order on the pages.
var settingDefs = []settingDef{
	{
		page: setPageLister, path: "lister.typeAhead", label: "Typing in a list",
		help:   "What typing letters in a file list does.",
		values: []string{app.TypeAheadFilter, app.TypeAheadJump},
		labels: []string{"Filter the list (quick filter)", "Jump to the next name that starts with the typed text"},
		get:    func(s *app.Settings) string { return s.Lister.TypeAhead },
		set:    func(s *app.Settings, v string) { s.Lister.TypeAhead = v },
	},
	{
		page: setPageLister, path: "lister.fullRowSelect", label: "Selection in Details view",
		help:   "What of a row is the entry. Beside its icon and name, a click clears the selection, a drag draws a rubber band, a right click opens the folder's menu.",
		values: []string{"true", "false"},
		labels: []string{"The whole row", "Only the icon and the name"},
		get:    func(s *app.Settings) string { return strconv.FormatBool(s.Lister.FullRow()) },
		set: func(s *app.Settings, v string) {
			on := v != "false"
			s.Lister.FullRowSelect = &on
		},
		jsonValue: func(v string) any { return v != "false" },
	},
	{
		page: setPageLister, path: "lister.rowRightClick", label: "Right click in Details view",
		help:    "What a right click in a row outside the name column opens. Only with the whole row selected.",
		values:  []string{app.RightClickRow, app.RightClickName},
		labels:  []string{"The menu of the row's entry", "The menu of the folder, as in free space (only the name is the entry)"},
		get:     func(s *app.Settings) string { return s.Lister.RowRightClick },
		set:     func(s *app.Settings, v string) { s.Lister.RowRightClick = v },
		enabled: func(s *app.Settings) bool { return s.Lister.FullRow() },
	},
	{
		page: setPageTabs, path: "tabs.wheelDown", label: "Mouse wheel over the tab bar",
		help:   "Where turning the wheel down scrolls a tab bar with more tabs than fit.",
		values: []string{app.WheelDownLeft, app.WheelDownRight},
		labels: []string{"Show the tabs further left", "Show the tabs further right"},
		get:    func(s *app.Settings) string { return s.Tabs.WheelDown },
		set:    func(s *app.Settings, v string) { s.Tabs.WheelDown = v },
	},
	{
		page: setPageTree, path: "tree.follow", label: "Follow the lister",
		help:     "The tree opens the way to the folder of the active lister and moves its cursor there.",
		isOn:     func(s *app.Settings) bool { return s.Tree.Follow },
		switchTo: func(s *app.Settings, on bool) { s.Tree.Follow = on },
		apply:    func(u *Window) { u.applyTreeFollow() },
	},
	{
		page: setPageTree, path: "tree.showHidden", label: "Show hidden folders",
		help:     "Folders with the hidden attribute. Until switched itself, Show system folders follows this.",
		isOn:     func(s *app.Settings) bool { return s.Tree.ShowHidden },
		switchTo: func(s *app.Settings, on bool) { s.Tree.ShowHidden = on },
		apply:    applyTreeVisibility,
	},
	{
		page: setPageTree, path: "tree.showSystem", label: "Show system folders",
		help:     "Folders with the system attribute.",
		isOn:     func(s *app.Settings) bool { return s.Tree.SystemShown() },
		switchTo: func(s *app.Settings, on bool) { s.Tree.ShowSystem = &on },
		apply:    applyTreeVisibility,
	},
	{
		page: setPageLister, path: "lister.slowClick", label: "Slow double click on a name",
		help:    "Renames the entry when its name is clicked again, more slowly than a double click, within this time after the previous click. Without a time limit one click on a selected name will do.",
		options: slowClickOptions,
		get:     slowClickValue,
		set: func(s *app.Settings, v string) {
			s.Lister.SlowClick = nil
			if n, err := strconv.Atoi(v); err == nil {
				s.Lister.SlowClick = &n
			}
		},
		free: freeInt(0, -1),
		jsonValue: func(v string) any {
			if n, err := strconv.Atoi(v); err == nil {
				return n
			}
			return nil // no limit
		},
	},
	{
		page: setPageLister, path: "lister.runEachAsk", label: "Ask before starting a program for many files",
		help:    "Run EACH starts a program once per selected item. From this many items it asks first.",
		options: runEachAskOptions,
		get:     func(s *app.Settings) string { return strconv.Itoa(s.Lister.RunEachAskFrom()) },
		set: func(s *app.Settings, v string) {
			if n, err := strconv.Atoi(v); err == nil {
				s.Lister.RunEachAsk = &n
			}
		},
		free: freeInt(0, -1),
		jsonValue: func(v string) any {
			n, _ := strconv.Atoi(v)
			return n
		},
	},
	{
		page: setPageLister, path: "lister.inexactNames", label: "Opening names that end with a dot or a space",
		help:   "Windows cannot open files and programs with such names: it takes \"name.\" for \"name\". DuxNav can start the program itself with the exact path, but some programs open the entry without the dot or space even then, without a notice. Names like this are also those of folders on the way to a file.",
		values: []string{app.InexactRefuse, app.InexactDirect},
		labels: []string{"Refuse", "Start directly"},
		get: func(s *app.Settings) string {
			if s.Lister.StartsDirect() {
				return app.InexactDirect
			}
			return app.InexactRefuse
		},
		set:   func(s *app.Settings, v string) { s.Lister.InexactNames = v },
		apply: applyInexactNames,
	},
	{
		page: setPageLister, path: "lister.confirmRecycle", label: "Moving to the recycle bin",
		help:      "Whether Delete asks before it moves files and folders to the recycle bin. Shift+Delete always asks.",
		values:    []string{"false", "true"},
		labels:    []string{"Without asking", "Ask first"},
		get:       func(s *app.Settings) string { return strconv.FormatBool(s.Lister.ConfirmRecycle) },
		set:       func(s *app.Settings, v string) { s.Lister.ConfirmRecycle = v == "true" },
		jsonValue: func(v string) any { return v == "true" },
	},
	{
		page: setPageLister, path: "lister.confirmNoBin", label: "Deleting without a recycle bin",
		help:   "Whether Delete, and Undo of a copy, ask before they permanently delete what cannot go to the recycle bin, for example in WSL. Without asking, it is gone at once and cannot be restored. Shift+Delete always asks.",
		values: []string{"true", "false"},
		labels: []string{"Ask first", "Without asking"},
		get:    func(s *app.Settings) string { return strconv.FormatBool(s.Lister.AskNoBin()) },
		set: func(s *app.Settings, v string) {
			on := v != "false"
			s.Lister.ConfirmNoBin = &on
		},
		jsonValue: func(v string) any { return v != "false" },
	},
	{
		page: setPageLister, path: "lister.relativeDates", label: "Dates in lists",
		help:      "Whether the date columns show Today, Yesterday and 2 days ago with the time instead of the date of the last three days. Sorting goes by the date either way.",
		values:    []string{"false", "true"},
		labels:    []string{"Always the date", "Today, Yesterday, 2 days ago"},
		get:       func(s *app.Settings) string { return strconv.FormatBool(s.Lister.RelativeDates) },
		set:       func(s *app.Settings, v string) { s.Lister.RelativeDates = v == "true" },
		jsonValue: func(v string) any { return v == "true" },
	},
	{
		page: setPageLister, path: "lister.markBlanks", label: "Spaces at the start or end of names",
		help:   "Whether lists, the folder tree, the rename preview and the fields for names mark such spaces, which are not to be seen otherwise. Many programs cannot open names that end with a space.",
		values: []string{"true", "false"},
		labels: []string{"Mark", "Do not mark"},
		get:    func(s *app.Settings) string { return strconv.FormatBool(s.Lister.MarksBlanks()) },
		set: func(s *app.Settings, v string) {
			on := v != "false"
			s.Lister.MarkBlanks = &on
		},
		jsonValue: func(v string) any { return v != "false" },
	},
	{
		page: setPageLister, path: "lister.markExtBlanks", label: "Spaces before the extension",
		help:   "Whether lists, their field for a new name and the rename preview mark spaces between the name of a file and its extension, as in \"name .txt\".",
		values: []string{"true", "false"},
		labels: []string{"Mark", "Do not mark"},
		get:    func(s *app.Settings) string { return strconv.FormatBool(s.Lister.MarksExtBlanks()) },
		set: func(s *app.Settings, v string) {
			on := v != "false"
			s.Lister.MarkExtBlanks = &on
		},
		jsonValue: func(v string) any { return v != "false" },
	},
	{
		page: setPageLister, path: "lister.freeSpaceLocal", label: "Free space on local drives",
		help:   "How often the free space in the status bar and in This PC is read again, to follow what other programs write and delete. Never: only when a folder loads and after jobs.",
		values: app.FreeSpaceValues,
		labels: freeSpaceLabels,
		get:    func(s *app.Settings) string { return s.Lister.FreeSpaceMode(false) },
		set:    func(s *app.Settings, v string) { s.Lister.FreeSpaceLocal = v },
	},
	{
		page: setPageLister, path: "lister.freeSpaceNetwork", label: "Free space on network drives",
		help:   "The same for network drives and folders on them or on shares. Reading it regularly can keep a connection or a server awake.",
		values: app.FreeSpaceValues,
		labels: freeSpaceLabels,
		get:    func(s *app.Settings) string { return s.Lister.FreeSpaceMode(true) },
		set:    func(s *app.Settings, v string) { s.Lister.FreeSpaceNetwork = v },
	},
	{
		page: setPageLister, path: "lister.adminCopies", label: adminCopiesLabel,
		help:     "Opening a file of a folder opened as admin then also offers a read-only copy.",
		warning:  "The copy lies unprotected in the temp folder: until DuxNav exits, every program running under your account can read it, even if only administrators may read the original. Turning this off removes the copies.",
		isOn:     func(s *app.Settings) bool { return s.Lister.AdminCopies },
		switchTo: func(s *app.Settings, on bool) { s.Lister.AdminCopies = on },
		apply:    applyAdminCopies,
	},
	{
		page: setPageAppearance, path: "appearance.theme", label: "Theme",
		help:    "The colors of the main and the job windows. System follows the light or dark mode of the system for apps, also when it changes. Own themes are the folders in themes of the configuration directory, each with a theme.json.",
		options: themeOptions,
		get:     themeName,
		set:     func(s *app.Settings, v string) { s.Appearance.Theme = v },
		apply:   applyTheme,
	},
	{
		page: setPageAppearance, path: "appearance.fontSize", label: "Font size",
		help:    "The size of the text in the main and the job windows; rows and bars grow with it. Icons, gaps and widths stay as they are.",
		options: fontSizeOptions,
		get: func(s *app.Settings) string {
			n, _ := s.Appearance.FontSizeOf()
			return strconv.Itoa(n)
		},
		set: func(s *app.Settings, v string) {
			if n, err := strconv.Atoi(v); err == nil {
				s.Appearance.FontSize = &n
			}
		},
		free: freeInt(app.MinFontSize, app.MaxFontSize),
		jsonValue: func(v string) any {
			n, _ := strconv.Atoi(v)
			return n
		},
		apply: applyFontSize,
	},
	{
		page: setPageAppearance, path: "appearance.font", label: "Font",
		help:    "The font of the text in the main and the job windows. Characters it lacks come from other fonts. Type to filter; Enter or a click chooses.",
		list:    true,
		column:  "Font",
		options: fontOptions,
		get:     fontValue,
		set:     func(s *app.Settings, v string) { s.Appearance.Font = v },
		jsonValue: func(v string) any {
			if v == "" {
				return nil
			}
			return v
		},
		apply: applyFont,
	},
	{
		page: setPageLister, path: "lister.sortLanguage", label: "Sort names by language",
		help:    "The rules of which language order the names, such as where letters with accents go. Type to filter; Enter or a click chooses.",
		list:    true,
		column:  "Language",
		options: sortLanguageOptions,
		get:     func(s *app.Settings) string { return s.Lister.SortLanguage },
		set:     func(s *app.Settings, v string) { s.Lister.SortLanguage = v },
		jsonValue: func(v string) any {
			if v == sortLanguageSystem {
				return nil
			}
			return v
		},
		apply: applySortLanguage,
	},
	// New rows go here at the end: tests address rows by their index.
	{
		page: setPageTabs, path: "tabs.showDrive", label: "Drive in tab name",
		help:   "Whether a tab shows the drive or the share before the folder name, as in \"F: DuxNav\". The root of a drive keeps its name.",
		values: []string{"true", "false"},
		labels: []string{"Show the drive", "Only the folder name"},
		get:    func(s *app.Settings) string { return strconv.FormatBool(s.Tabs.DriveInLabel()) },
		set: func(s *app.Settings, v string) {
			on := v != "false"
			s.Tabs.ShowDrive = &on
		},
		jsonValue: func(v string) any { return v != "false" },
	},
	{
		page: setPageAppearance, path: "appearance.toolbarIcons", label: "Toolbar icon size",
		help:   "The size of the icons in the toolbars of the main window. With large icons the toolbar rows grow.",
		values: []string{app.ToolbarIconsSmall, app.ToolbarIconsLarge},
		labels: []string{"Small", "Large"},
		get: func(s *app.Settings) string {
			if s.Appearance.LargeToolbarIcons() {
				return app.ToolbarIconsLarge
			}
			return app.ToolbarIconsSmall
		},
		set: func(s *app.Settings, v string) { s.Appearance.ToolbarIcons = v },
	},
	{
		page: setPageTree, path: "tree.recycleBin", label: "Recycle Bin",
		help:    "Where the Recycle Bin stands among the folders on the left. Go RECYCLEBIN and the path field open it anyway.",
		values:  []string{app.BinUserFolders, app.BinThisPC, app.BinNone},
		labels:  []string{"Under User Folders", "Under This PC, after the drives", "Not shown"},
		get:     func(s *app.Settings) string { return s.Tree.BinPlace() },
		set:     func(s *app.Settings, v string) { s.Tree.RecycleBin = v },
		enabled: func(*app.Settings) bool { return hasRecycleBin },
		apply:   func(u *Window) { u.tree.model.SetRecycleBin(u.settings.Tree.RecycleBin) },
	},
	{
		page: setPageTabs, path: "tabs.searchResults", label: "Search results",
		help:   "Where the command Search shows what it finds. Search NEWTAB and Search HERE choose for one search.",
		values: []string{app.SearchNewTab, app.SearchCurrent},
		labels: []string{"Open in a new tab", "Replace the current tab"},
		get:    func(s *app.Settings) string { return s.Tabs.SearchPlace() },
		set:    func(s *app.Settings, v string) { s.Tabs.SearchResults = v },
	},
	{
		page: setPageTabs, path: "tabs.searchMaxFileSize", label: "Content search: largest file",
		help:    "Search CONTAINS reads no file larger than this; such files are no hits. A change counts from the next search.",
		options: searchMaxOptions,
		get:     func(s *app.Settings) string { return strconv.Itoa(s.Tabs.SearchMaxFileMB()) },
		set: func(s *app.Settings, v string) {
			if n, err := strconv.Atoi(v); err == nil {
				s.Tabs.SearchMaxFileSize = &n
			}
		},
		free: freeInt(1, -1),
		jsonValue: func(v string) any {
			n, _ := strconv.Atoi(v)
			return n
		},
		apply: applySearchMax,
	},
	{
		page: setPageTabs, path: "tabs.filterBanner", label: "Filter banner in search results",
		help:   "Whether search results say above the list that an advanced filter hides hits, with buttons to clear and edit it.",
		values: []string{"true", "false"},
		labels: []string{"Show", "Do not show"},
		get:    func(s *app.Settings) string { return strconv.FormatBool(s.Tabs.ShowFilterBanner()) },
		set: func(s *app.Settings, v string) {
			on := v != "false"
			s.Tabs.FilterBanner = &on
		},
		jsonValue: func(v string) any { return v != "false" },
	},
	{
		page: setPageDiagnostics, section: sectionPprof, path: "diagnostics.pprof", label: "Run the profiling server (pprof)",
		help:     "Shows where each goroutine stands and more at http://127.0.0.1:PORT/debug/pprof/, also when DuxNav hangs. Only this computer can reach it.",
		isOn:     func(s *app.Settings) bool { return s.Diagnostics.Pprof },
		switchTo: func(s *app.Settings, on bool) { s.Diagnostics.Pprof = on },
		apply:    applyPprof,
		enabled:  pprofEnabled,
		note:     pprofNote,
	},
	{
		page: setPageDiagnostics, section: sectionPprof, path: "diagnostics.pprofPort", label: "Port of the profiling server",
		help:      "The profiling server listens on 127.0.0.1 at this port. Enter, Tab or leaving the field applies it.",
		field:     true,
		inline:    true,
		column:    "Port:",
		fieldHint: fmt.Sprintf("Enter a whole number from %d to %d.", app.MinPprofPort, app.MaxPprofPort),
		options: func(s *app.Settings) (values, labels []string) {
			v := pprofPortValue(s)
			return []string{v}, []string{v}
		},
		get: pprofPortValue,
		set: func(s *app.Settings, v string) {
			if n, err := strconv.Atoi(v); err == nil {
				s.Diagnostics.PprofPort = &n
			}
		},
		free: freeInt(app.MinPprofPort, app.MaxPprofPort),
		jsonValue: func(v string) any {
			n, _ := strconv.Atoi(v)
			return n
		},
		apply:   applyPprof,
		enabled: pprofEnabled,
	},
	{
		page: setPageDiagnostics, section: sectionLog, path: "diagnostics.logLevel", label: "Log level",
		help:   "What DuxNav writes to duxnav.log in the configuration folder: errors only; normally also notes and its start and exit; Debug also traces drag and drop, commands and jobs.",
		values: []string{app.LogErrors, app.LogNormal, app.LogDebug},
		labels: []string{"Errors only", "Normal", "Debug"},
		across: true,
		column: "Level:",
		get:    func(s *app.Settings) string { return s.Diagnostics.LogLevelOf() },
		set:    func(s *app.Settings, v string) { s.Diagnostics.LogLevel = v },
		apply:  applyLogLevel,
	},
	{
		page: setPageTabs, path: "tabs.closeButton", label: "Close button on tabs",
		help:   "When a tab shows its ×. On hover it covers the end of the name and takes no room. Middle click, Ctrl+W and Close in the tab menu close also without it.",
		values: []string{app.CloseButtonHover, app.CloseButtonAlways, app.CloseButtonNever},
		labels: []string{"On hover, over the end of the name", "Always, with room of its own", "Never"},
		get:    func(s *app.Settings) string { return s.Tabs.CloseButtonOf() },
		set:    func(s *app.Settings, v string) { s.Tabs.CloseButton = v },
	},
	{
		page: setPageTabs, path: "tabs.confirmCloseLocked", label: "Closing a locked tab",
		help:      "Whether closing a locked tab (×, middle click, Ctrl+W, Close in the tab menu) asks first. Close others never closes locked tabs.",
		values:    []string{"false", "true"},
		labels:    []string{"Without asking", "Ask first"},
		get:       func(s *app.Settings) string { return strconv.FormatBool(s.Tabs.ConfirmCloseLocked) },
		set:       func(s *app.Settings, v string) { s.Tabs.ConfirmCloseLocked = v == "true" },
		jsonValue: func(v string) any { return v == "true" },
	},
	{
		page: setPageUpdates, path: "update.check", label: "Check for new versions on GitHub",
		help:     "Asks GitHub for the releases of DuxNav 10 seconds after the start and then once a day. GitHub sees the address of this computer and the version of DuxNav, nothing else is sent.",
		isOn:     func(s *app.Settings) bool { return s.Update.CheckOn() },
		switchTo: func(s *app.Settings, on bool) { s.Update.Check = &on },
		apply:    applyUpdateCheck,
		note:     updateCheckNote,
	},
	{
		page: setPageUpdates, path: "update.channel", label: "Versions to look for",
		help:   "Pre-releases (Alpha, Beta) come first and more often; releases only waits for the next release. Not set, a pre-release build looks for pre-releases. An older version than the running one is never offered.",
		values: []string{app.ChannelPreRelease, app.ChannelRelease},
		labels: []string{"Pre-releases and releases", "Releases only"},
		get:    func(s *app.Settings) string { return s.Update.ChannelFor(update.IsPreRelease(appVersion())) },
		set:    func(s *app.Settings, v string) { s.Update.Channel = v },
		apply:  applyUpdateChannel,
	},
	{
		page: setPageUpdates, path: "update.install", label: "When a new version is found",
		help:   "Ask: the button Update downloads it, installs it and restarts DuxNav. Install at the next start: DuxNav downloads it at once and checks it; the next start installs it.",
		values: []string{app.InstallAsk, app.InstallAtStart},
		labels: []string{"Ask before installing", "Install at the next start"},
		get:    func(s *app.Settings) string { return s.Update.InstallMode() },
		set:    func(s *app.Settings, v string) { s.Update.Install = v },
		apply:  applyUpdateInstall,
	},
	explorerSetting,
	autostartSetting,
	startMinimizedSetting,
	backupDirSetting,
	{
		page: setPageJobs, path: "jobs.autoOpen", label: "Open job window",
		help:   "When a copy, move, delete or rename runs this long, its window opens by itself. A job ending with errors always opens its window; the status bar opens it any time.",
		values: app.AutoOpenValues,
		labels: []string{"Never", "At once", "After 1 second", "After 3 seconds", "After 10 seconds"},
		get:    func(s *app.Settings) string { return s.Jobs.AutoOpenMode() },
		set:    func(s *app.Settings, v string) { s.Jobs.AutoOpen = v },
	},
	{
		page: setPageJobs, path: "jobs.elevatedIdle", label: "Keep elevated helper after a job",
		help:   "A job that runs elevated starts a helper with administrator rights (UAC prompt). So does a folder opened as admin, as long as a tab shows it. This long after the last such job or folder it keeps running, and further ones need no prompt; meanwhile a program of your account that takes control of DuxNav could use it too.",
		values: app.ElevatedIdleValues,
		labels: []string{"End at once", "30 seconds", "2 minutes", "10 minutes"},
		get:    func(s *app.Settings) string { return s.Jobs.ElevatedIdleMode() },
		set:    func(s *app.Settings, v string) { s.Jobs.ElevatedIdle = v },
		apply:  applyElevatedIdle,
	},
	{
		page: setPageJobs, path: "jobs.keepHardLinks", label: "Keep hard links when copying",
		help:     "Further names of a file copied in the same job become hard links to its first copy; only from local drives.",
		isOn:     func(s *app.Settings) bool { return s.Jobs.KeepHardLinks },
		switchTo: func(s *app.Settings, on bool) { s.Jobs.KeepHardLinks = on },
	},
	{
		page: setPageLister, section: sectionThumbs, path: "thumbnails.show", label: "Show thumbnails in the icon and Power views",
		help:     "Pictures (JPEG, PNG, GIF, BMP, TIFF, WebP) show their content instead of the icon of their type. Not in Details and List, not in the recycle bin.",
		isOn:     func(s *app.Settings) bool { return s.Thumbnails.ShowOf() },
		switchTo: func(s *app.Settings, on bool) { s.Thumbnails.Show = &on },
	},
	{
		page: setPageLister, section: sectionThumbs, path: "thumbnails.cacheDir", label: "Folder of the thumbnail cache",
		help:      "Where thumbnails are kept. Empty is the default; a relative path starts at the configuration folder.",
		field:     true,
		column:    "Folder:",
		dir:       true,
		fieldHint: "Enter a folder without control characters, or nothing for the default.",
		options: func(s *app.Settings) (values, labels []string) {
			return []string{s.Thumbnails.CacheDir}, []string{s.Thumbnails.CacheDir}
		},
		get:   func(s *app.Settings) string { return s.Thumbnails.CacheDir },
		set:   func(s *app.Settings, v string) { s.Thumbnails.CacheDir = v },
		free:  freeFolder,
		apply: applyThumbCache,
		note:  thumbDirNote,
	},
	{
		page: setPageLister, section: sectionThumbs, path: "thumbnails.cacheSize", label: "Size of the thumbnail cache",
		help:    "The oldest thumbnails are removed when the cache grows larger.",
		options: thumbSizeOptions,
		across:  true,
		column:  "Size:",
		get:     func(s *app.Settings) string { return strconv.Itoa(s.Thumbnails.CacheSizeOf()) },
		set: func(s *app.Settings, v string) {
			if n, err := strconv.Atoi(v); err == nil {
				s.Thumbnails.CacheSize = &n
			}
		},
		free: freeInt(1, app.MaxThumbCacheSize),
		jsonValue: func(v string) any {
			n, _ := strconv.Atoi(v)
			return n
		},
		apply: applyThumbCache,
	},
	{
		page: setPageLister, section: sectionViewer, path: "viewer.position", label: "Place of the viewer",
		help:   "The viewer (F3) shows the file at the cursor of the active list. Between the lists: between the two lists, below them with one list. Instead of the other list: the window is split as with two lists, the viewer takes the half of the other list while it is open.",
		values: viewerPositions,
		labels: viewerPositionLabels,
		get:    func(s *app.Settings) string { return s.Viewer.PositionOf() },
		set:    func(s *app.Settings, v string) { s.Viewer.Position = v },
		apply:  applyViewerPosition,
	},
	{
		page: setPageLister, section: sectionViewer, path: "viewer.wrap", label: "Wrap lines",
		help:     "Long lines of text continue on the next line. Off, they go on to the right and scroll sideways.",
		isOn:     func(s *app.Settings) bool { return s.Viewer.WrapOf() },
		switchTo: func(s *app.Settings, on bool) { s.Viewer.Wrap = &on },
	},
	{
		page: setPageLister, section: sectionViewer, path: "viewer.textLimit", label: "Text read at most",
		help:    "The viewer shows the start of a text file up to this size.",
		options: viewerLimitOptions,
		across:  true,
		column:  "Size:",
		get:     func(s *app.Settings) string { return strconv.Itoa(s.Viewer.TextLimitOf()) },
		set: func(s *app.Settings, v string) {
			if n, err := strconv.Atoi(v); err == nil {
				s.Viewer.TextLimit = &n
			}
		},
		free: freeInt(1, app.MaxViewerTextLimit),
		jsonValue: func(v string) any {
			n, _ := strconv.Atoi(v)
			return n
		},
		apply: applyViewerText,
	},
}

// freeSpaceLabels are the labels of app.FreeSpaceValues.
var freeSpaceLabels = []string{"Never", "Every 5 seconds", "Every 10 seconds", "Every 30 seconds", "Every minute", "Every 5 minutes"}

// thumbSizeSteps are the values of thumbnails.cacheSize in the panel (MB).
var thumbSizeSteps = []int{128, 256, app.DefaultThumbCacheSize, 1024, 4096}

// thumbSizeOptions are the options of thumbnails.cacheSize: the steps and
// a value of the file that is none of these.
func thumbSizeOptions(s *app.Settings) (values, labels []string) {
	for _, n := range thumbSizeSteps {
		values = append(values, strconv.Itoa(n))
		labels = append(labels, fmt.Sprintf("%d MB", n))
	}
	if v := strconv.Itoa(s.Thumbnails.CacheSizeOf()); !slices.Contains(values, v) {
		values = append(values, v)
		labels = append(labels, v+" MB (settings.json)")
	}
	return values, labels
}

// viewerLimitSteps are the values of viewer.textLimit in the panel (KB).
var viewerLimitSteps = []int{256, app.DefaultViewerTextLimit, 4096, 16384}

// viewerLimitOptions are the options of viewer.textLimit: the steps and a
// value of the file that is none of these.
func viewerLimitOptions(s *app.Settings) (values, labels []string) {
	for _, n := range viewerLimitSteps {
		values = append(values, strconv.Itoa(n))
		labels = append(labels, kbLabel(n))
	}
	if n := s.Viewer.TextLimitOf(); !slices.Contains(values, strconv.Itoa(n)) {
		values = append(values, strconv.Itoa(n))
		labels = append(labels, kbLabel(n)+" (settings.json)")
	}
	return values, labels
}

// kbLabel shows n KB as KB or, in whole MB, as MB.
func kbLabel(n int) string {
	if n%1024 == 0 {
		return fmt.Sprintf("%d MB", n/1024)
	}
	return fmt.Sprintf("%d KB", n)
}

// freeFolder takes a folder typed into a field: trimmed, without control
// characters; "" is the default. Whether it can be used shows when it is
// applied (on its own goroutine).
func freeFolder(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if strings.ContainsFunc(v, unicode.IsControl) {
		return "", false
	}
	return v, true
}

// freeInt returns a settingDef.free that takes whole numbers from lo to hi
// (no upper limit if hi < lo).
func freeInt(lo, hi int) func(string) (string, bool) {
	return func(v string) (string, bool) {
		n, err := strconv.Atoi(v)
		if err != nil || n < lo || hi >= lo && n > hi {
			return "", false
		}
		return strconv.Itoa(n), true
	}
}

// fontSizeSteps are the values of appearance.fontSize in the panel.
var fontSizeSteps = []int{10, 11, 12, app.DefaultFontSize, 14, 15, 16, 18, 20, 24}

// fontSizeOptions are the options of appearance.fontSize: the steps and a
// size of the file that is none of these.
func fontSizeOptions(s *app.Settings) (values, labels []string) {
	for _, n := range fontSizeSteps {
		values = append(values, strconv.Itoa(n))
		labels = append(labels, fmt.Sprintf("%d pt", n))
	}
	n, _ := s.Appearance.FontSizeOf()
	if v := strconv.Itoa(n); !slices.Contains(values, v) {
		values = append(values, v)
		labels = append(labels, v+" pt (settings.json)")
	}
	return values, labels
}

// searchMaxSteps are the values of tabs.searchMaxFileSize in the panel, in
// MB.
var searchMaxSteps = []int{1, 16, app.DefaultSearchMaxFileSize, 256, 1024}

// searchMaxOptions are the options of tabs.searchMaxFileSize: the steps
// and a value of the file that is none of these.
func searchMaxOptions(s *app.Settings) (values, labels []string) {
	for _, n := range searchMaxSteps {
		values = append(values, strconv.Itoa(n))
		labels = append(labels, fmt.Sprintf("%d MB", n))
	}
	if v := strconv.Itoa(s.Tabs.SearchMaxFileMB()); !slices.Contains(values, v) {
		values = append(values, v)
		labels = append(labels, v+" MB (settings.json)")
	}
	return values, labels
}

// applyElevatedIdle passes jobs.elevatedIdle to the elevated helper (read
// at the end of each job that used it).
func applyElevatedIdle(u *Window) {
	u.jobs.elevIdle.Store(int64(u.settings.Jobs.ElevatedIdleOf()))
}

// applySearchMax passes tabs.searchMaxFileSize to the searches.
func applySearchMax(u *Window) {
	u.searchMax.Store(int64(u.settings.Tabs.SearchMaxFileMB()) << 20)
}

// runEachAskSteps are the values of lister.runEachAsk in the panel besides
// never (0).
var runEachAskSteps = []int{2, 5, app.DefaultRunEachAsk, 25, 100}

// runEachAskOptions are the options of lister.runEachAsk: never, the
// steps and a value of the file that is none of these.
func runEachAskOptions(s *app.Settings) (values, labels []string) {
	values, labels = []string{"0"}, []string{"Never"}
	for _, n := range runEachAskSteps {
		values = append(values, strconv.Itoa(n))
		labels = append(labels, fmt.Sprintf("From %d files", n))
	}
	if v := strconv.Itoa(s.Lister.RunEachAskFrom()); !slices.Contains(values, v) {
		values = append(values, v)
		labels = append(labels, "From "+v+" files (settings.json)")
	}
	return values, labels
}

// valueIndex returns the index of the current value of d in s; an unknown
// value counts as the first (the default).
func (d settingDef) valueIndex(s *app.Settings) int {
	values, _ := d.choices(s)
	return max(slices.Index(values, d.get(s)), 0)
}

// choices returns the values and labels of the options of d in s.
func (d settingDef) choices(s *app.Settings) (values, labels []string) {
	if d.options != nil {
		return d.options(s)
	}
	return d.values, d.labels
}

// Values of the setting lister.slowClick in the panel: off (0), time
// windows in milliseconds and no limit (null in the file).
const slowClickNoLimit = "nolimit"

var slowClickSteps = []struct {
	ms    int
	label string
}{{1000, "Within 1 second"}, {2500, "Within 2.5 seconds"}, {5000, "Within 5 seconds"}}

// slowClickOptions are the options of lister.slowClick: off, the steps, no
// limit and a value of the file that is none of these.
func slowClickOptions(s *app.Settings) (values, labels []string) {
	values, labels = []string{"0"}, []string{"Off"}
	for _, st := range slowClickSteps {
		values = append(values, strconv.Itoa(st.ms))
		labels = append(labels, st.label)
	}
	values = append(values, slowClickNoLimit)
	labels = append(labels, "No time limit (like Explorer)")
	if v := slowClickValue(s); !slices.Contains(values, v) {
		values = append(values, v)
		labels = append(labels, "Within "+v+" ms (settings.json)")
	}
	return values, labels
}

// slowClickValue is lister.slowClick of s as a value of the panel.
func slowClickValue(s *app.Settings) string {
	switch p := s.Lister.SlowClick; {
	case p == nil:
		return slowClickNoLimit
	case *p <= 0:
		return "0"
	default:
		return strconv.Itoa(*p)
	}
}

// slowWindow is the time window of a slow click in the lists
// (ColumnList.SlowWindow).
func (u *Window) slowWindow() time.Duration {
	return u.settings.Lister.SlowClickWindow()
}

// setAction is a button of the form that runs a command line, with a name
// and a line of help like a setting; it changes no setting, so it is not
// greyed out while settings.json cannot be read.
// Buttons of one section that follow each other stand in one row, below
// the name and help of the first if it has them.
type setAction struct {
	page    int
	section string // as settingDef.section; "" below the settings of the page
	label   string // "" for none
	help    string // "" for none
	button  string // the text of the button
	// buttonFor, if set, is the text of the button as things stand; button
	// is what the search finds.
	buttonFor func(u *Window) string
	icon      string // uiicons name
	line      string // the command line it runs; grey while it has nothing to do
	// run, if set, is what the button does instead of a line. enabled, if
	// set, tells whether the button is not grey, also with a line.
	run     func(gtx layout.Context, u *Window)
	enabled func(u *Window) bool
	// note, if set, is a line below the help that says how things stand
	// (red if bad); "" for none. Only the first button of a row has one.
	note func(u *Window) (s string, bad bool)
}

// setSection is a section of a page: a name with a line below it, over the
// settings and buttons of the section.
type setSection struct {
	page int
	name string
}

// The sections of the page Diagnostics.
const (
	sectionPprof = "Profiling server"
	sectionLog   = "Log"
	sectionDump  = "Goroutine dump"
)

// sectionThumbs is the section of the thumbnails on the page Lister.
const sectionThumbs = "Thumbnails"

// sectionViewer is the section of the viewer on the page Lister.
const sectionViewer = "Viewer"

// setSections are the sections, in their order on the pages.
var setSections = []setSection{
	{setPageDiagnostics, sectionPprof},
	{setPageDiagnostics, sectionLog},
	{setPageDiagnostics, sectionDump},
	{setPageLister, sectionThumbs},
	{setPageLister, sectionViewer},
}

// setActionCount is the number of setActions (arrays of the panel by it
// cannot use len: setAction refers to Window).
const setActionCount = 11

// setActions are the buttons of the form, shown in their section or below
// the settings of their page.
var setActions = [setActionCount]setAction{
	{
		page: setPageDiagnostics, section: sectionPprof,
		button: "Open in browser", icon: uiicons.MenuOpen,
		line: diagnosticsCmd + " PPROF",
	},
	{
		page: setPageDiagnostics, section: sectionPprof,
		button: "Copy link", icon: uiicons.MenuCopyPath,
		run:     func(gtx layout.Context, u *Window) { writeClipboard(gtx, pprofURL(u)) },
		enabled: func(u *Window) bool { return pprofURL(u) != "" },
	},
	{
		page: setPageDiagnostics, section: sectionLog,
		button: "Open log", icon: uiicons.MenuOpen,
		line: diagnosticsCmd + " LOG",
	},
	{
		page: setPageDiagnostics, section: sectionLog,
		button: "Show folder", icon: uiicons.MenuOpenTab,
		line: diagnosticsCmd + " FOLDER",
	},
	{
		page: setPageDiagnostics, section: sectionDump, label: "Goroutine dump",
		help:   "Writes where each goroutine stands to a file in the configuration folder. If DuxNav hangs, only the profiling server helps.",
		button: "Write goroutine dump", icon: uiicons.MenuSave,
		line: diagnosticsCmd + " DUMP",
	},
	{
		page: setPageDiagnostics, section: sectionDump,
		button: "Show folder", icon: uiicons.MenuOpenTab,
		line: diagnosticsCmd + " FOLDER SHOW=" + showDump,
	},
	{
		page: setPageUpdates, label: "Status",
		button: "Check now", icon: uiicons.MenuRefresh,
		// Not Update CHECK: that shows About, the page has the answer.
		run:     func(_ layout.Context, u *Window) { u.startUpdateCheck(true) },
		enabled: func(u *Window) bool { _, _, can, _ := u.updateStatus(); return can },
		note: func(u *Window) (string, bool) {
			s, bad, _, _ := u.updateStatus()
			return s, bad
		},
	},
	{
		page:   setPageUpdates,
		button: "Update", icon: uiicons.MenuDownload,
		buttonFor: func(u *Window) string { s, _ := u.updateAction(); return s },
		line:      "Update INSTALL",
		enabled:   func(u *Window) bool { _, ok := u.updateAction(); return ok },
	},
	{
		page:   setPageUpdates,
		button: "What's new", icon: uiicons.MenuOpen,
		line:    "Update PAGE",
		enabled: func(u *Window) bool { return u.releaseTag() != "" },
	},
	{
		page: setPageLister, section: sectionThumbs,
		label: "Thumbnail cache", help: "Removes the thumbnails kept on disk; those on screen are made again.",
		button: "Clear cache", icon: uiicons.MenuDelete,
		run: func(_ layout.Context, u *Window) { u.clearThumbs() },
		enabled: func(u *Window) bool {
			t := &u.thumbView
			return t.cache != nil && t.cache.Dir() != "" && !t.clearing
		},
		note: thumbUsageNote,
	},
	backupAction,
}
