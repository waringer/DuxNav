package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// SettingsFile is the name of the user settings in the configuration
// directory.
const SettingsFile = "settings.json"

// settingsMigrations upgrade older settings files (see config.Load).
var settingsMigrations = []config.Migration{
	func(map[string]any) error { return nil },
}

// Tree group ids, also used in settings.json.
const (
	GroupFavorites = "favorites"
	GroupKnown     = "known"
	GroupThisPC    = "thispc"
	GroupNetwork   = "network"
)

var groupIDs = []string{GroupFavorites, GroupKnown, GroupThisPC, GroupNetwork}

// GroupIDs returns the ids of the tree groups, in their default order.
func GroupIDs() []string { return append([]string(nil), groupIDs...) }

// User folder ids (platform.KnownFolder.ID), also used in settings.json.
const (
	UserDesktop   = "desktop"
	UserDocuments = "documents"
	UserDownloads = "downloads"
	UserPictures  = "pictures"
	UserMusic     = "music"
	UserVideos    = "videos"
	UserHome      = "home"
)

var userFolderIDs = []string{UserDesktop, UserDocuments, UserDownloads, UserPictures, UserMusic, UserVideos, UserHome}

// UserFolderIDs returns the ids of the user folders, in their default
// order; a platform may have only some of them.
func UserFolderIDs() []string { return slices.Clone(userFolderIDs) }

// userFolderLabels are the names of the user folders by id, as
// platform.KnownFolders has them.
var userFolderLabels = map[string]i18n.Msg{
	UserDesktop: "Desktop", UserDocuments: "Documents", UserDownloads: "Downloads", UserPictures: "Pictures",
	UserMusic: "Music", UserVideos: "Videos", UserHome: "place\x04Home",
}

// UserFolderName is the name of the user folder with id, to be translated.
func UserFolderName(id string) i18n.Msg { return userFolderLabels[id] }

// UserFolderLabel is the name of the user folder with id.
func UserFolderLabel(id string) string { return i18n.T(UserFolderName(id)) }

// SetSchemaRef sets "$schema" of doc, a document of settings.json about
// to be written, to the schema DuxNav writes (config.SchemaRef).
func SetSchemaRef(doc map[string]any) { doc["$schema"] = config.SchemaRef(SettingsFile) }

// Settings are the user settings (settings.json). Layout state such as the
// tree width lives in the session instead.
type Settings struct {
	Version int            `json:"version"`
	Tree    TreeSettings   `json:"tree"`
	Lister  ListerSettings `json:"lister"`
	Tabs    TabsSettings   `json:"tabs"`

	Appearance AppearanceSettings `json:"appearance"`

	Jobs JobsSettings `json:"jobs"`

	Diagnostics DiagnosticsSettings `json:"diagnostics"`

	Update UpdateSettings `json:"update"`

	Thumbnails ThumbnailsSettings `json:"thumbnails"`

	Viewer ViewerSettings `json:"viewer"`

	System SystemSettings `json:"system"`

	Backup BackupSettings `json:"backup"`
}

// BackupSettings configure the backups of the configuration.
type BackupSettings struct {
	// Dir is the folder backups go to: empty is the folder "backups" in the
	// configuration folder, where a relative path starts too.
	Dir string `json:"dir,omitempty"`
}

// ThumbnailsSettings configure the thumbnails of the tile views and their
// cache on disk.
type ThumbnailsSettings struct {
	// Show shows thumbnails of pictures in the tile views; missing (also
	// null) is true (see ShowOf).
	Show *bool `json:"show,omitempty"`
	// CacheDir is the folder of the cache: empty is the folder "thumbs" in
	// the cache folder of DuxNav (config.CacheDir), a relative path is
	// relative to the configuration folder (portable installations).
	CacheDir string `json:"cacheDir,omitempty"`
	// CacheSize is the largest size of the cache in MB. Missing (also
	// null) or not positive is DefaultThumbCacheSize, more than
	// MaxThumbCacheSize is MaxThumbCacheSize (see CacheSizeOf).
	CacheSize *int `json:"cacheSize,omitempty"`
}

// DefaultThumbCacheSize and MaxThumbCacheSize are sizes of the thumbnail
// cache in MB.
const (
	DefaultThumbCacheSize = 512
	MaxThumbCacheSize     = 65536
)

// ShowOf reports whether the tile views show thumbnails (see Show).
func (s ThumbnailsSettings) ShowOf() bool { return s.Show == nil || *s.Show }

// CacheSizeOf is CacheSize in MB, DefaultThumbCacheSize if unset or not
// positive, at most MaxThumbCacheSize.
func (s ThumbnailsSettings) CacheSizeOf() int {
	if s.CacheSize == nil || *s.CacheSize <= 0 {
		return DefaultThumbCacheSize
	}
	return min(*s.CacheSize, MaxThumbCacheSize)
}

// ViewerSettings configure the viewer panel.
type ViewerSettings struct {
	// Position is where the viewer is shown, one of the Viewer…
	// constants; missing or unknown is ViewerBottom (see PositionOf).
	Position string `json:"position,omitempty"`
	// Wrap breaks long lines of text; missing (also null) is on (see
	// WrapOf).
	Wrap *bool `json:"wrap,omitempty"`
	// TextLimit is how much of a text file the viewer reads, in KB.
	// Missing (also null) or not positive is DefaultViewerTextLimit, more
	// than MaxViewerTextLimit is MaxViewerTextLimit (see TextLimitOf).
	TextLimit *int `json:"textLimit,omitempty"`
}

// Values of ViewerSettings.Position.
const (
	ViewerBottom  = "bottom"  // below the panes
	ViewerBetween = "between" // between the panes; with one pane below it
	ViewerRight   = "right"   // right of the panes
	ViewerLeft    = "left"    // left of the panes, right of the tree
	ViewerOther   = "other"   // instead of the inactive pane
)

// DefaultViewerTextLimit and MaxViewerTextLimit are amounts of text the
// viewer reads, in KB.
const (
	DefaultViewerTextLimit = 1024
	MaxViewerTextLimit     = 65536
)

// WrapOf reports whether the viewer wraps long lines (see Wrap).
func (s ViewerSettings) WrapOf() bool { return s.Wrap == nil || *s.Wrap }

// TextLimitOf is TextLimit in KB, DefaultViewerTextLimit if unset or not
// positive, at most MaxViewerTextLimit.
func (s ViewerSettings) TextLimitOf() int {
	if s.TextLimit == nil || *s.TextLimit <= 0 {
		return DefaultViewerTextLimit
	}
	return min(*s.TextLimit, MaxViewerTextLimit)
}

// PositionOf is Position; ViewerBottom if unset or unknown.
func (s ViewerSettings) PositionOf() string {
	switch s.Position {
	case ViewerBetween, ViewerRight, ViewerLeft, ViewerOther:
		return s.Position
	}
	return ViewerBottom
}

// SystemSettings are about DuxNav in Windows (page System). Whether it
// replaces the Explorer or starts with Windows is kept by Windows, not
// here.
type SystemSettings struct {
	// StartMinimized opens the window minimized when Windows starts DuxNav
	// at sign-in (the switch --autostart); a start by hand is not affected.
	StartMinimized bool `json:"startMinimized,omitempty"`
}

// UpdateSettings configure the check for new versions on GitHub.
type UpdateSettings struct {
	// Check turns the check on or off; missing (also null) is not asked
	// yet: a release build asks at the start.
	Check *bool `json:"check,omitempty"`
	// Dismissed is the release whose line was closed with ×: it does not
	// show again, a newer release does.
	Dismissed string `json:"dismissed,omitempty"`
	// Install is what happens with a newer release found: InstallAsk
	// (also when empty or unknown) waits for the button Update,
	// InstallAtStart downloads it at once and installs it at the next
	// start.
	Install string `json:"install,omitempty"`
	// Channel is which releases count: ChannelPreRelease also the
	// pre-releases, ChannelRelease only releases. Empty or unknown follows
	// the running build (ChannelFor).
	Channel string `json:"channel,omitempty"`
}

// Values of UpdateSettings.Channel.
const (
	ChannelPreRelease = "prerelease"
	ChannelRelease    = "release"
)

// ChannelFor is Channel; if unset or unknown, ChannelPreRelease for a
// pre-release build (preBuild) and ChannelRelease otherwise.
func (s UpdateSettings) ChannelFor(preBuild bool) string {
	switch {
	case s.Channel == ChannelPreRelease || s.Channel == ChannelRelease:
		return s.Channel
	case preBuild:
		return ChannelPreRelease
	}
	return ChannelRelease
}

// Values of UpdateSettings.Install.
const (
	InstallAsk     = "ask"
	InstallAtStart = "start"
)

// CheckOn reports whether the check is on; not while it is not asked yet.
func (s UpdateSettings) CheckOn() bool { return s.Check != nil && *s.Check }

// InstallMode is Install, InstallAsk if unset or unknown.
func (s UpdateSettings) InstallMode() string {
	if s.Install == InstallAtStart {
		return InstallAtStart
	}
	return InstallAsk
}

// JobsSettings configure the jobs (copy, move, delete …).
type JobsSettings struct {
	// KeepHardLinks: further names of a file that one copy or move copies
	// become hard links to its first copy (sources on local drives only).
	KeepHardLinks bool `json:"keepHardLinks,omitempty"`
	// AutoOpen is how long a copy, move, delete or rename runs before its
	// window opens by itself: one of the AutoOpen values; "" and unknown
	// values mean AutoOpen1s.
	AutoOpen string `json:"autoOpen,omitempty"`
	// ElevatedIdle is how long the elevated helper lives after the last job
	// that used it: one of the ElevatedIdle values; "" and unknown values
	// mean ElevatedIdle30s.
	ElevatedIdle string `json:"elevatedIdle,omitempty"`
}

// Values of JobsSettings.AutoOpen, in the order of the panel.
const (
	AutoOpenNever = "never"
	AutoOpenNow   = "now"
	AutoOpen1s    = "1s"
	AutoOpen3s    = "3s"
	AutoOpen10s   = "10s"
)

// Values of JobsSettings.ElevatedIdle, in the order of the panel.
const (
	ElevatedIdle0s  = "0s"
	ElevatedIdle30s = "30s"
	ElevatedIdle2m  = "2m"
	ElevatedIdle10m = "10m"
)

// ElevatedIdleValues are the values of JobsSettings.ElevatedIdle.
var ElevatedIdleValues = []string{ElevatedIdle0s, ElevatedIdle30s, ElevatedIdle2m, ElevatedIdle10m}

// ElevatedIdleMode is ElevatedIdle, ElevatedIdle30s if unset or unknown.
func (s JobsSettings) ElevatedIdleMode() string {
	if slices.Contains(ElevatedIdleValues, s.ElevatedIdle) {
		return s.ElevatedIdle
	}
	return ElevatedIdle30s
}

// ElevatedIdleOf is ElevatedIdleMode as a duration.
func (s JobsSettings) ElevatedIdleOf() time.Duration {
	d, _ := time.ParseDuration(s.ElevatedIdleMode())
	return d
}

// AutoOpenValues are the values of JobsSettings.AutoOpen.
var AutoOpenValues = []string{AutoOpenNever, AutoOpenNow, AutoOpen1s, AutoOpen3s, AutoOpen10s}

// AutoOpenMode is AutoOpen, AutoOpen1s if unset or unknown.
func (s JobsSettings) AutoOpenMode() string {
	for _, v := range AutoOpenValues {
		if s.AutoOpen == v {
			return v
		}
	}
	return AutoOpen1s
}

// AutoOpenAfter is how long a job runs before its window opens by itself;
// false: never.
func (s JobsSettings) AutoOpenAfter() (time.Duration, bool) {
	switch s.AutoOpenMode() {
	case AutoOpenNever:
		return 0, false
	case AutoOpenNow:
		return 0, true
	case AutoOpen3s:
		return 3 * time.Second, true
	case AutoOpen10s:
		return 10 * time.Second, true
	}
	return time.Second, true
}

// DiagnosticsSettings configure the help for finding faults.
type DiagnosticsSettings struct {
	// Pprof runs the profiling server (pprof) on 127.0.0.1 at PprofPort,
	// unless DUXNAV_PPROF names an address.
	Pprof bool `json:"pprof,omitempty"`
	// PprofPort is the port of the profiling server. Missing (also null)
	// or outside MinPprofPort..MaxPprofPort is DefaultPprofPort (see
	// PprofPortOf).
	PprofPort *int `json:"pprofPort,omitempty"`
	// LogLevel is what duxnav.log gets: LogErrors, LogNormal or LogDebug;
	// missing or unknown is LogNormal (see LogLevelOf).
	LogLevel string `json:"logLevel,omitempty"`
}

// Values of DiagnosticsSettings.LogLevel.
const (
	LogErrors = "errors"
	LogNormal = "normal"
	LogDebug  = "debug"
)

// LogLevelOf returns the log level, LogNormal if none or an unknown one
// is set.
func (s DiagnosticsSettings) LogLevelOf() string {
	switch l := strings.ToLower(s.LogLevel); l {
	case LogErrors, LogDebug:
		return l
	}
	return LogNormal
}

// Limits and default of DiagnosticsSettings.PprofPort.
const (
	DefaultPprofPort = 6060
	MinPprofPort     = 1024
	MaxPprofPort     = 65535
)

// PprofPortOf returns the port of the profiling server; ok is false if
// the file has a port outside MinPprofPort..MaxPprofPort, which gives
// DefaultPprofPort.
func (s DiagnosticsSettings) PprofPortOf() (port int, ok bool) {
	switch {
	case s.PprofPort == nil:
		return DefaultPprofPort, true
	case *s.PprofPort < MinPprofPort || *s.PprofPort > MaxPprofPort:
		return DefaultPprofPort, false
	}
	return *s.PprofPort, true
}

// AppearanceSettings configure the look of the windows.
type AppearanceSettings struct {
	// Language is the language of the interface, a BCP 47 tag such as "de";
	// empty (null) is that of the system. One without translations is English.
	Language string `json:"language,omitempty"`
	// Theme is the name of the color theme: ThemeSystem (also when empty or
	// unknown) follows the light or dark choice of the system, ThemeDark and
	// ThemeLight are fixed.
	Theme string `json:"theme,omitempty"`
	// FontSize is the text size in points; row and bar heights grow with
	// it. Missing (also null) or outside MinFontSize..MaxFontSize is
	// DefaultFontSize (see FontSizeOf).
	FontSize *int `json:"fontSize,omitempty"`
	// Font is the font family of the windows; empty (also missing or null)
	// is the font of the system. A font that is not installed is the
	// font of the system as well.
	Font string `json:"font,omitempty"`
	// ToolbarIcons is the size of the icons in the toolbars of the main
	// window: ToolbarIconsSmall (also when empty or unknown) or
	// ToolbarIconsLarge; the toolbar rows grow with them.
	ToolbarIcons string `json:"toolbarIcons,omitempty"`
}

// Limits and default of AppearanceSettings.FontSize.
const (
	DefaultFontSize = 13
	MinFontSize     = 8
	MaxFontSize     = 32
)

// FontSizeOf returns the text size to use; ok is false if the file has a
// size outside MinFontSize..MaxFontSize, which gives DefaultFontSize.
func (s AppearanceSettings) FontSizeOf() (size int, ok bool) {
	switch {
	case s.FontSize == nil:
		return DefaultFontSize, true
	case *s.FontSize < MinFontSize || *s.FontSize > MaxFontSize:
		return DefaultFontSize, false
	}
	return *s.FontSize, true
}

// Values of AppearanceSettings.Theme.
//
//i18n:skip values, not shown
const (
	ThemeDark   = "dark"
	ThemeLight  = "light"
	ThemeSystem = "system"
)

// TabsSettings configure the tab bars.
type TabsSettings struct {
	// WheelDown is where the wheel turned down over an overflowing tab bar
	// scrolls: WheelDownLeft (also when empty) shows the tabs further
	// left, WheelDownRight those further right.
	WheelDown string `json:"wheelDown,omitempty"`
	// ShowDrive puts the drive (or the share) before the folder name in
	// the tabs, as in "F: DuxNav"; false shows the folder name alone.
	// Missing (also null): true.
	ShowDrive *bool `json:"showDrive,omitempty"`
	// SearchResults is where the command Search shows its results:
	// SearchNewTab (also when empty or unknown) in a new tab beside the
	// current one, SearchCurrent in the current tab.
	SearchResults string `json:"searchResults,omitempty"`
	// SearchMaxFileSize is the largest file in MB whose content Search
	// CONTAINS reads; missing (also null) or <= 0:
	// DefaultSearchMaxFileSize.
	SearchMaxFileSize *int `json:"searchMaxFileSize,omitempty"`
	// FilterBanner shows the banner "Filter active" in search results with
	// an advanced filter. Missing (also null): true.
	FilterBanner *bool `json:"filterBanner,omitempty"`
	// CloseButton is when a tab shows its ×: CloseButtonHover (also when
	// empty or unknown) only under the pointer, over the end of the name;
	// CloseButtonAlways with room of its own; CloseButtonNever not at all.
	CloseButton string `json:"closeButton,omitempty"`
	// ConfirmCloseLocked makes Tab CLOSE ask before it closes a locked tab
	// (hard or soft).
	ConfirmCloseLocked bool `json:"confirmCloseLocked,omitempty"`
}

// Values of TabsSettings.CloseButton.
const (
	CloseButtonHover  = "hover"
	CloseButtonAlways = "always"
	CloseButtonNever  = "never"
)

// CloseButtonOf is CloseButton, CloseButtonHover if unset or unknown.
func (s TabsSettings) CloseButtonOf() string {
	switch s.CloseButton {
	case CloseButtonAlways, CloseButtonNever:
		return s.CloseButton
	}
	return CloseButtonHover
}

// Values of TabsSettings.SearchResults.
const (
	SearchNewTab  = "newTab"
	SearchCurrent = "current"
)

// SearchPlace is SearchResults, SearchNewTab if unset or unknown.
func (s TabsSettings) SearchPlace() string {
	if s.SearchResults == SearchCurrent {
		return SearchCurrent
	}
	return SearchNewTab
}

// SearchMaxFileMB is SearchMaxFileSize, DefaultSearchMaxFileSize if unset
// or not positive.
func (s TabsSettings) SearchMaxFileMB() int {
	if s.SearchMaxFileSize == nil || *s.SearchMaxFileSize <= 0 {
		return DefaultSearchMaxFileSize
	}
	return *s.SearchMaxFileSize
}

// Values of TabsSettings.WheelDown.
const (
	WheelDownLeft  = "left"
	WheelDownRight = "right"
)

// DriveInLabel reports whether tabs show the drive before the folder name
// (see ShowDrive).
func (s TabsSettings) DriveInLabel() bool { return s.ShowDrive == nil || *s.ShowDrive }

// ShowFilterBanner reports whether search results with an advanced filter
// show the banner (see FilterBanner).
func (s TabsSettings) ShowFilterBanner() bool { return s.FilterBanner == nil || *s.FilterBanner }

// Values of AppearanceSettings.ToolbarIcons.
const (
	ToolbarIconsSmall = "small"
	ToolbarIconsLarge = "large"
)

// LargeToolbarIcons reports whether the toolbars show large icons (see
// ToolbarIcons).
func (s AppearanceSettings) LargeToolbarIcons() bool { return s.ToolbarIcons == ToolbarIconsLarge }

// ListerSettings configure the file lists.
type ListerSettings struct {
	// TypeAhead is what typing in a list does: TypeAheadFilter (also when
	// empty) or TypeAheadJump.
	TypeAhead string `json:"typeAhead,omitempty"`
	// RowRightClick is what a right click in Details view outside the name
	// column does: RightClickRow (also when empty) opens the menu of that
	// row, RightClickName the menu of the folder, as in free space.
	RowRightClick string `json:"rowRightClick,omitempty"`
	// SlowClick is within how many milliseconds after the previous click
	// on a selected entry a click on its name starts renaming: nil (also
	// null) is no limit, 0 is off.
	SlowClick *int `json:"slowClick,omitempty"`
	// SortLanguage is the language names are sorted by, a BCP 47 tag such
	// as "sv" or "de-u-co-phonebk" ("und": Unicode order); empty (also
	// null) is the language of the system (see SetSortLanguage).
	SortLanguage string `json:"sortLanguage,omitempty"`
	// FullRowSelect makes the whole row of an entry in Details view its
	// target (selection, clicks, rubber band); false: only its icon and
	// name, the rest of the row is free space. Missing (also null): true.
	FullRowSelect *bool `json:"fullRowSelect,omitempty"`
	// RunEachAsk is from how many items on Run EACH asks before it starts
	// the program once per item: 0 never asks, missing (also null) is
	// DefaultRunEachAsk.
	RunEachAsk *int `json:"runEachAsk,omitempty"`
	// InexactNames is how files and programs are opened whose path the
	// shell of Windows takes for another entry (a name ends with a dot or
	// a space), InexactRefuse or InexactDirect; missing or unknown is
	// InexactRefuse (see StartsDirect).
	InexactNames string `json:"inexactNames,omitempty"`
	// ConfirmRecycle makes Delete ask before it moves files and folders to
	// the recycle bin. Missing (also false): no question.
	ConfirmRecycle bool `json:"confirmRecycle,omitempty"`
	// ConfirmNoBin makes Delete and Undo ask before they delete for good
	// what cannot go to the recycle bin; Shift+Delete asks either way.
	// Missing (also null): true.
	ConfirmNoBin *bool `json:"confirmNoBin,omitempty"`
	// RelativeDates makes the date columns show "Today", "Yesterday" and
	// "2 days ago" with the time instead of the date of the last three
	// days. Missing (also false): always the date.
	RelativeDates bool `json:"relativeDates,omitempty"`
	// MarkBlanks marks blanks at the start and the end of names in the
	// lists, the folder tree, the preview of the rename panel and the text
	// fields for names. Missing (also null): true.
	MarkBlanks *bool `json:"markBlanks,omitempty"`
	// MarkExtBlanks marks blanks right before the extension of the names of
	// files in the lists, their rename editor and the preview of the
	// rename panel. Missing (also null): true.
	MarkExtBlanks *bool `json:"markExtBlanks,omitempty"`
	// FreeSpaceLocal and FreeSpaceNetwork are how often the free space in
	// the status bar and in ThisPC is read again for local and for network
	// drives: one of the FreeSpace values; "" and unknown values mean
	// FreeSpace10s and FreeSpace30s.
	FreeSpaceLocal   string `json:"freeSpaceLocal,omitempty"`
	FreeSpaceNetwork string `json:"freeSpaceNetwork,omitempty"`
	// AdminCopies offers to open files of folders opened as admin as a copy
	// in the temp folder, which all programs of the user can read. Missing
	// (also false): no copies.
	AdminCopies bool `json:"adminCopies,omitempty"`
}

// Values of ListerSettings.FreeSpaceLocal and FreeSpaceNetwork.
const (
	FreeSpaceNever = "never"
	FreeSpace5s    = "5s"
	FreeSpace10s   = "10s"
	FreeSpace30s   = "30s"
	FreeSpace1m    = "1m"
	FreeSpace5m    = "5m"
)

// FreeSpaceValues are the FreeSpace values in the order of the panel.
var FreeSpaceValues = []string{FreeSpaceNever, FreeSpace5s, FreeSpace10s, FreeSpace30s, FreeSpace1m, FreeSpace5m}

// FreeSpaceMode is FreeSpaceNetwork (network) or FreeSpaceLocal, the
// default if unset or unknown.
func (s ListerSettings) FreeSpaceMode(network bool) string {
	v, def := s.FreeSpaceLocal, FreeSpace10s
	if network {
		v, def = s.FreeSpaceNetwork, FreeSpace30s
	}
	if slices.Contains(FreeSpaceValues, v) {
		return v
	}
	return def
}

// FreeSpaceEvery is FreeSpaceMode as a duration, 0 for never.
func (s ListerSettings) FreeSpaceEvery(network bool) time.Duration {
	d, _ := time.ParseDuration(s.FreeSpaceMode(network)) // never: 0
	return d
}

// DefaultRunEachAsk is RunEachAsk when the file has none.
const DefaultRunEachAsk = 10

// RunEachAskFrom returns from how many items Run EACH asks first; 0 is
// never (see RunEachAsk).
func (s ListerSettings) RunEachAskFrom() int {
	switch {
	case s.RunEachAsk == nil:
		return DefaultRunEachAsk
	case *s.RunEachAsk < 0:
		return 0
	}
	return *s.RunEachAsk
}

// FullRow reports whether the whole row is the target in Details view
// (see FullRowSelect).
func (s ListerSettings) FullRow() bool { return s.FullRowSelect == nil || *s.FullRowSelect }

// Values of ListerSettings.InexactNames.
const (
	InexactRefuse = "refuse" // not opened, the dialog says why
	InexactDirect = "direct" // the program is started without the shell
)

// StartsDirect reports whether paths the shell cannot address are opened
// without it (see InexactNames).
func (s ListerSettings) StartsDirect() bool { return s.InexactNames == InexactDirect }

// AskNoBin reports whether to ask before deleting for good what cannot go
// to the recycle bin (see ConfirmNoBin).
func (s ListerSettings) AskNoBin() bool { return s.ConfirmNoBin == nil || *s.ConfirmNoBin }

// MarksBlanks reports whether blanks at the edges of names are marked (see
// MarkBlanks).
func (s ListerSettings) MarksBlanks() bool { return s.MarkBlanks == nil || *s.MarkBlanks }

// MarksExtBlanks reports whether blanks before the extension are marked
// (see MarkExtBlanks).
func (s ListerSettings) MarksExtBlanks() bool { return s.MarkExtBlanks == nil || *s.MarkExtBlanks }

// SlowClickWindow is SlowClick as a time: 0 for no limit, a negative
// value if slow clicks are off (as widget.ColumnList.SlowWindow).
func (s ListerSettings) SlowClickWindow() time.Duration {
	switch {
	case s.SlowClick == nil:
		return 0
	case *s.SlowClick <= 0:
		return -1
	}
	return time.Duration(*s.SlowClick) * time.Millisecond
}

// Values of ListerSettings.TypeAhead.
const (
	TypeAheadFilter = "filter" // typing filters the list (quick filter)
	TypeAheadJump   = "jump"   // typing moves to the next name with the prefix
)

// Values of ListerSettings.RowRightClick.
const (
	RightClickRow  = "row"  // a right click anywhere in a row is on the entry
	RightClickName = "name" // only a right click on the name is on the entry
)

// TreeSettings configure the folder tree.
type TreeSettings struct {
	Follow     bool `json:"follow"`     // reveal the folder of the active lister
	ShowHidden bool `json:"showHidden"` // list folders with the hidden attribute
	// ShowSystem lists folders with the system attribute; missing: as
	// ShowHidden (before the two were separate, showHidden meant both).
	ShowSystem *bool          `json:"showSystem,omitempty"`
	Groups     []GroupSetting `json:"groups"` // order and visibility of the groups
	// UserFolders are the order and visibility of the user folders in the
	// group GroupKnown, by their ids (UserFolderIDs).
	UserFolders []GroupSetting `json:"userFolders"`
	// RecycleBin is where the tree shows the recycle bin: BinUserFolders
	// (also when empty or unknown), BinThisPC or BinNone.
	RecycleBin string `json:"recycleBin,omitempty"`
}

// Values of TreeSettings.RecycleBin.
const (
	BinUserFolders = "userFolders" // last in the group GroupKnown
	BinThisPC      = "thisPC"      // after the drives in the group GroupThisPC
	BinNone        = "none"        // not in the tree
)

// BinPlace returns where the tree shows the recycle bin: BinUserFolders,
// BinThisPC or BinNone (see RecycleBin).
func (s TreeSettings) BinPlace() string {
	switch s.RecycleBin {
	case BinThisPC, BinNone:
		return s.RecycleBin
	}
	return BinUserFolders
}

// SystemShown reports whether the tree lists system folders.
func (s TreeSettings) SystemShown() bool {
	if s.ShowSystem != nil {
		return *s.ShowSystem
	}
	return s.ShowHidden
}

// GroupSetting is one group of the tree.
type GroupSetting struct {
	ID   string `json:"id"`
	Show bool   `json:"show"`
}

// DefaultSettings returns the settings used without a settings file.
func DefaultSettings() Settings {
	s := Settings{Version: len(settingsMigrations), Tree: TreeSettings{Follow: true}, Lister: ListerSettings{TypeAhead: TypeAheadFilter, RowRightClick: RightClickRow}, Tabs: TabsSettings{WheelDown: WheelDownLeft}, Appearance: AppearanceSettings{Theme: ThemeSystem, ToolbarIcons: ToolbarIconsSmall}}
	for _, id := range groupIDs {
		s.Tree.Groups = append(s.Tree.Groups, GroupSetting{ID: id, Show: true})
	}
	s.Tree.UserFolders = normalizeUserFolders(nil)
	return s
}

// LoadSettings reads settings.json. A missing file is created with the
// defaults; on other errors the defaults are returned with the error.
func LoadSettings() (Settings, error) {
	s, _, err := LoadSettingsDoc()
	return s, err
}

// LoadSettingsDoc is LoadSettings and also returns the file as read (after
// migration), for saving changes without losing fields this version does
// not know; it is nil if the file cannot be read. A file that is created
// is the document of the defaults.
func LoadSettingsDoc() (Settings, map[string]any, error) {
	s, doc, err := ReadSettingsDoc()
	if errors.Is(err, fs.ErrNotExist) {
		s := DefaultSettings()
		doc, derr := SettingsDocOf(s)
		if derr != nil {
			return s, nil, derr
		}
		SetSchemaRef(doc)
		return s, doc, config.Save(SettingsFile, doc)
	}
	return s, doc, err
}

// ReadSettingsDoc is LoadSettingsDoc without creating a missing file: it
// returns an error matching fs.ErrNotExist then (for reloading the file
// while running).
func ReadSettingsDoc() (Settings, map[string]any, error) {
	var doc map[string]any
	err := config.Load(SettingsFile, &doc, settingsMigrations)
	if errors.Is(err, fs.ErrNotExist) {
		return DefaultSettings(), nil, err
	}
	if err == nil && doc == nil {
		err = errors.New("not a JSON object")
	}
	s := DefaultSettings()
	s.Tree.Groups = nil
	if err == nil {
		var data []byte
		if data, err = json.Marshal(doc); err == nil {
			err = json.Unmarshal(data, &s)
		}
	}
	if err != nil {
		return DefaultSettings(), nil, err
	}
	s.Tree.Groups = normalizeGroups(s.Tree.Groups)
	s.Tree.UserFolders = normalizeUserFolders(s.Tree.UserFolders)
	return s, doc, nil
}

// DecodeSettings reads data, a settings.json from elsewhere (a backup); an
// error says that this version cannot read it. data stays as it is.
func DecodeSettings(data []byte) (Settings, error) {
	s := DefaultSettings()
	return s, config.Decode(bytes.Clone(data), &s, settingsMigrations)
}

// DocKey returns doc as canonical JSON (keys sorted, numbers alike
// whatever their Go type), to tell whether two documents are the same.
func DocKey(doc map[string]any) string {
	data, err := json.Marshal(doc)
	if err != nil {
		return ""
	}
	return string(data)
}

// SettingsDocOf returns s as a document of settings.json.
func SettingsDocOf(s Settings) (map[string]any, error) {
	data, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	return doc, json.Unmarshal(data, &doc)
}

// SetDocValue sets the value at path (keys separated by dots, such as
// "lister.typeAhead") in doc, creating the objects on the way; one that is
// not an object is replaced.
func SetDocValue(doc map[string]any, path string, v any) {
	keys := strings.Split(path, ".")
	for _, k := range keys[:len(keys)-1] {
		next, ok := doc[k].(map[string]any)
		if !ok {
			next = map[string]any{}
			doc[k] = next
		}
		doc = next
	}
	doc[keys[len(keys)-1]] = v
}

// CloneDoc returns a deep copy of doc (objects and arrays), for saving it
// on another goroutine while doc changes.
func CloneDoc(doc map[string]any) map[string]any {
	c, _ := cloneValue(doc).(map[string]any)
	return c
}

func cloneValue(v any) any {
	switch v := v.(type) {
	case map[string]any:
		c := make(map[string]any, len(v))
		for k, e := range v {
			c[k] = cloneValue(e)
		}
		return c
	case []any:
		c := make([]any, len(v))
		for i, e := range v {
			c[i] = cloneValue(e)
		}
		return c
	}
	return v
}

// normalizeGroups drops unknown and duplicate ids and appends missing groups
// (shown), so that a new group appears in old settings files.
func normalizeGroups(gs []GroupSetting) []GroupSetting { return normalizeIDs(gs, groupIDs) }

// normalizeUserFolders is normalizeGroups for TreeSettings.UserFolders.
func normalizeUserFolders(gs []GroupSetting) []GroupSetting {
	return normalizeIDs(gs, userFolderIDs)
}

// normalizeIDs keeps the entries of gs with an id of ids, each once, and
// appends the missing ids of ids, shown.
func normalizeIDs(gs []GroupSetting, ids []string) []GroupSetting {
	var out []GroupSetting
	seen := map[string]bool{}
	for _, g := range gs {
		if slices.Contains(ids, g.ID) && !seen[g.ID] {
			seen[g.ID] = true
			out = append(out, g)
		}
	}
	for _, id := range ids {
		if !seen[id] {
			out = append(out, GroupSetting{ID: id, Show: true})
		}
	}
	return out
}

// samePath compares two locations like the file system does: Windows paths
// are case-insensitive.
func samePath(a, b string) bool { return winpath.Same(a, b) }

// samePathKey is a map key under which paths that samePath calls equal
// meet.
func samePathKey(p string) string { return winpath.Key(p) }

// SamePath is samePath for the UI.
func SamePath(a, b string) bool { return samePath(a, b) }
