package ui

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// The pages of the panel "Settings", their names and their arguments of
// Settings PAGE.
// Keyboard and Mouse are the pages of the key panel (keyPanel); Toolbars,
// Context menu and Favorites the menu pages (toolPanel, menuPanelOf).
const (
	setPageLister = iota
	setPageTabs
	setPageTree
	setPageJobs
	setPageAppearance
	setPageDiagnostics
	setPageUpdates
	setPageSystem
	setPageBackup
	setPageKeyboard
	setPageMouse
	setPageToolbars
	setPageContextMenu
	setPageFavorites
)

var (
	setPageNames = [...]i18n.Msg{"Lister", "Tabs", "Tree", "Jobs", "Appearance", "Diagnostics", "Updates", "System", "Backup", "Keyboard", "Mouse", "Toolbars", "Context menu", "Favorites"}
	setPageArgs  = [...]string{"lister", "tabs", "tree", "jobs", "appearance", "diagnostics", "updates", "system", "backup", "keyboard", "mouse", "toolbars", "contextmenu", "favorites"}
)

// setPageLabels are the names of the pages as the window shows them.
func setPageLabels() []string {
	out := make([]string, len(setPageNames))
	for i, m := range setPageNames {
		out[i] = i18n.T(m)
	}
	return out
}

// isKeySetPage reports whether page of the panel "Settings" is a page of
// the key panel.
func isKeySetPage(page int) bool { return page == setPageKeyboard || page == setPageMouse }

// menuPanelOf returns the panel of menu page page of the panel "Settings",
// nil if page is none.
func (u *Window) menuPanelOf(page int) *toolPanel {
	switch page {
	case setPageToolbars:
		return &u.toolPanel
	case setPageContextMenu:
		return &u.ctxPanel
	case setPageFavorites:
		return &u.favPanel
	}
	return nil
}

// menuPanels returns the panels of all menu pages.
func (u *Window) menuPanels() []*toolPanel {
	return []*toolPanel{&u.toolPanel, &u.ctxPanel, &u.favPanel}
}

// setPanel is the panel "Settings", shown in place of the panes: a list
// of pages and the form of the chosen page.
type setPanel struct {
	show   bool
	split  dwidget.Splitter     // between the pages and the form
	pages  dwidget.PageList     // Value is the page shown
	groups []dwidget.RadioGroup // by index in settingDefs: the choices
	checks []dwidget.Checkbox   // and the switches
	lists  []setList            // and the long choices (settingDef.list)
	fields []setField           // and the text fields (settingDef.field)
	// The form scrolls; stopY are the top and bottom of each stop's
	// setting in it (label to control), for scrolling one into view when
	// it takes the focus.
	form      widget.List
	stopY     map[event.Tag][2]int
	lastFocus int  // focusedStop in the last frame
	toFocus   bool // scroll the focused stop into view
	formPage  int  // the page the form was scrolled on
	// The groups of the tree on page Tree, in the order of the settings,
	// and the buttons that move the current one.
	treeGroups dwidget.CheckList
	groupUp    dwidget.Button
	groupDown  dwidget.Button
	// The user folders of the tree, below the groups, the same way.
	userFolders dwidget.CheckList
	folderUp    dwidget.Button
	folderDown  dwidget.Button
	closeBtn    dwidget.Button
	aboutBtn    dwidget.Button // left of ×: the About dialog
	aboutTip    dwidget.Tooltip
	// The search above the pages (setsearch.go): query is its text as
	// matched, "" without a search; hits are the settings that match it.
	// While it runs, pages.Value is the page shown before.
	search dwidget.FilterField
	query  string
	hits   setSearchHits
	// searchFocused: the field had the focus in the last frame.
	searchFocused bool
	// The links of the search to Keyboard … Favorites, and which
	// had the focus in this frame.
	links       [linkPages]dwidget.Button
	linkFocused [linkPages]bool
	// The buttons of setActions, and which had the focus in this frame.
	actions       [setActionCount]dwidget.Button
	actionFocused [setActionCount]bool
	actionOff     [setActionCount]bool   // grey: nothing to do
	actionX       [setActionCount]int    // left edge of the button in the form, as drawn
	actionNote    [setActionCount]string // the note drawn above the row (tests)
	// The backups on page Backup (backuplist.go).
	backups backupList
	// The folders that complete a field for a folder (settingDef.dir):
	// dirField is the field the list is for.
	dirComp  dwidget.Completer
	dirSug   pathSuggest
	dirQuery cmdQuery
	dirField int
	focusReq bool // the page list takes the focus once drawn
	drawn    bool // the panel was laid out in the last frame
	origin   image.Point
}

// Width of the list of pages of the panel "Settings" (default and minimum)
// and the minimum width of the form beside it, in dp.
const (
	setSideDefaultWidth = 160
	setSideMinWidth     = 100
	setFormMinWidth     = 240
)

// newSetSplit returns the splitter between the pages and the form.
func newSetSplit() dwidget.Splitter {
	return dwidget.Splitter{Bar: 4, MinSize: setSideMinWidth, MinSecond: setFormMinWidth, Size: setSideDefaultWidth}
}

// openSettingsPanel shows the panel "Settings" in place of the panes, with
// the focus on the list of pages; if it is open already, it only gets the
// focus.
func (u *Window) openSettingsPanel() {
	p := &u.setPanel
	if !p.show {
		p.form.Position = layout.Position{} // the form starts at the top
	}
	if len(p.groups) != len(settingDefs) {
		p.groups = make([]dwidget.RadioGroup, len(settingDefs))
		p.checks = make([]dwidget.Checkbox, len(settingDefs))
		p.lists = make([]setList, len(settingDefs))
		p.fields = make([]setField, len(settingDefs))
		p.form.Axis = layout.Vertical
	}
	if !p.search.Open() {
		p.search.Framed = true
		p.search.Set("") // open: it is a stop of Tab
	}
	if !p.show && isKeySetPage(p.pages.Value) {
		// The key page shown last: fresh. Nothing is edited yet, so
		// showKeyPage needs no context.
		u.showKeyPage(layout.Context{}, p.pages.Value-setPageKeyboard)
	}
	if mp := u.menuPanelOf(p.pages.Value); !p.show && mp != nil {
		u.showMenuPage(mp) // fresh, as the key pages
	}
	p.show = true
	p.focusReq = true
	u.invalidate()
}

// closeSettingsPanel hides the panel; the active lister gets the focus. A
// row, field or draft being edited is applied first, as for a change of
// page; if it stays open (an error or a question at the input), so does
// the panel and closeSettingsPanel reports false. A key or click being
// recorded is dropped.
func (u *Window) closeSettingsPanel(gtx layout.Context) bool {
	if !u.leaveSettingsEdits(gtx) {
		return false
	}
	u.hideSettingsPanel()
	u.focusList = true
	return true
}

// leaveSettingsEdits applies a row, field or draft being edited on the key
// or menu page shown, as leaveKeyPage and leaveMenuPage do; it reports
// false if it stays open. A recording does not hold it up.
func (u *Window) leaveSettingsEdits(gtx layout.Context) bool {
	if !u.leaveSetFields(gtx) {
		return false
	}
	if p := &u.keyPanel; p.show && p.mode == keyView && !u.leaveRowEdit(gtx) {
		return false
	}
	if mp := u.menuPage; mp != nil && mp.show && mp.edit.on && !u.leaveToolEdit(mp) {
		return false
	}
	return true
}

// takeSettingsEdits hides the panel for something that cannot wait (the
// rename panel, the end of the program): what is being edited is applied
// if it is good and dropped if not; a question at the input counts as no.
func (u *Window) takeSettingsEdits() {
	u.leaveSettingsEdits(layout.Context{}) // no router: nothing to focus
	u.hideSettingsPanel()
}

// hideSettingsPanel hides the panel with its key and toolbar pages; a key
// being recorded, a row or field being edited and a draft are dropped
// (closeSettingsPanel and takeSettingsEdits apply them first).
func (u *Window) hideSettingsPanel() {
	if u.keyPanel.show {
		u.hideKeyPage()
	}
	// fresh when the panel opens again
	u.keyPanel.parked = false
	for _, mp := range u.menuPanels() {
		if mp.show {
			u.hideMenuPage(mp)
		}
		mp.parked = false
	}
	u.setPanel.clearSettingsSearch()
	u.resetSetFields() // what was typed and not applied
	u.setPanel.show = false
	u.invalidate()
}

// stepSettingsPage shows the next page for Ctrl+Tab, the one before for
// Ctrl+Shift+Tab.
func (u *Window) stepSettingsPage(gtx layout.Context, e key.Event) {
	step := 1
	if e.Modifiers&key.ModShift != 0 {
		step = -1
	}
	n := len(setPageNames)
	u.setSettingsPage(gtx, (u.setPanel.pages.Value+step+n)%n)
}

// setSettingsPage shows page and puts the focus on the list of pages; a
// search ends. The key and menu pages come and go as showKeyPage,
// leaveKeyPage, showMenuPage and leaveMenuPage say: if a row or field
// being edited stays open, or a key is recorded, the page stays and
// setSettingsPage reports false.
func (u *Window) setSettingsPage(gtx layout.Context, page int) bool {
	p := &u.setPanel
	page = max(min(page, len(setPageNames)-1), 0)
	if page != p.pages.Value && !u.leaveSetFields(gtx) {
		return false
	}
	if p.searching() {
		// The key and toolbar pages were left for the search.
		p.clearSettingsSearch()
		p.formPage = -1 // the page starts at the top
	}
	if u.keyPanel.show && !isKeySetPage(page) && !u.leaveKeyPage(gtx) {
		return false
	}
	mp := u.menuPanelOf(page)
	if old := u.menuPage; old != nil && old != mp && !u.leaveMenuPage(old) {
		return false
	}
	switch {
	case isKeySetPage(page):
		if !u.showKeyPage(gtx, page-setPageKeyboard) {
			return false
		}
		u.keyPanel.focusReq = false // the list of pages has the focus
	case mp != nil:
		u.showMenuPage(mp)
		mp.focusReq = false
	}
	p.pages.Value = page
	p.focusReq = true
	if page == setPageSystem {
		u.readExplorer()  // Windows may have changed it
		u.readAutostart() // or the Task Manager
	}
	u.invalidate()
	return true
}

// setSetting gives setting d the value v, at once, and saves settings.json
// in the background; nothing happens if the file could not be read. The
// options report only a change of value: the file is not written for a
// click on the chosen one.
func (u *Window) setSetting(d settingDef, v any) {
	if d.external() {
		if on, ok := v.(bool); ok {
			d.extSet(u, on)
		}
		return
	}
	if u.settingsDoc == nil {
		return
	}
	saved := v
	switch v := v.(type) {
	case string:
		d.set(&u.settings, v)
		if d.jsonValue != nil {
			saved = d.jsonValue(v)
		}
	case bool:
		d.switchTo(&u.settings, v)
	}
	u.saveSetting(d.path, saved)
	if d.apply != nil {
		d.apply(u)
	}
	u.invalidate()
}

// saveSetting writes v at path of settings.json in the background, unless
// the file could not be read; u.settings is the caller's.
func (u *Window) saveSetting(path string, v any) {
	if u.settingsDoc == nil {
		return
	}
	app.SetDocValue(u.settingsDoc, path, v)
	app.SetSchemaRef(u.settingsDoc)
	doc := app.CloneDoc(u.settingsDoc)
	u.noteOwnSettings(doc)
	u.settingsSaver.save(doc)
}

// settingsPageArg returns the page that a value of Settings PAGE names.
func settingsPageArg(v string) (int, bool) {
	for i, name := range setPageArgs {
		if strings.EqualFold(v, name) {
			return i, true
		}
	}
	return 0, false
}

// registerSettingsCommand registers Settings: without a setting path it
// opens (PAGE, SEARCH) or closes the panel "Settings"; with paths it
// changes those settings (runSetting).
func registerSettingsCommand(r *command.Registry[*cmdCtx]) {
	r.Register(command.Spec[*cmdCtx]{
		Name: settingCmd,
		Args: append(append(flags("CLOSE"),
			command.ArgSpec{Name: "PAGE", Kind: command.Enum, Values: setPageArgs[:]},
			command.ArgSpec{Name: "SEARCH", Kind: command.String}),
			settingPathArgs()...),
		CheckArgs: func(a command.Args) error {
			if len(settingArgs(a)) > 0 {
				if a.Has("CLOSE") || a.Has("PAGE") || a.Has("SEARCH") {
					return fmt.Errorf("%s: a setting path cannot go with PAGE, SEARCH or CLOSE", settingCmd)
				}
				return nil
			}
			if a.Len() > 1 {
				_, err := one("Settings", a, "CLOSE", "PAGE", "SEARCH")
				return err
			}
			return nil
		},
		Run: func(c *cmdCtx, a command.Args) error {
			if len(settingArgs(a)) > 0 {
				return runSetting(c, a)
			}
			u := c.u
			if a.Has("CLOSE") {
				if u.setPanel.show {
					u.closeSettingsPanel(c.gtx)
				}
				return nil
			}
			u.openSettingsPanel()
			if a.Has("PAGE") {
				page, _ := settingsPageArg(a.String("PAGE"))
				u.setSettingsPage(c.gtx, page)
			}
			if a.Has("SEARCH") {
				// The form follows in the next frame (syncSettingsSearch).
				u.setPanel.search.Show(a.String("SEARCH"))
				u.setPanel.focusReq = false // the field, not the pages
			}
			return nil
		},
		Enabled: func(c *cmdCtx, a command.Args) error {
			if len(settingArgs(a)) == 0 {
				return nil
			}
			return settingEnabled(c, a)
		},
		Checked: settingChecked,
	})
}
