package ui

import (
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/i18n"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// The search of the panel "Settings": a field above the list of pages.
// While it has text, the form shows the settings that match it, grouped
// under the names of their pages, in place of the page.

// setSearchHits are the settings that match the search.
type setSearchHits struct {
	defs  []bool              // by index in settingDefs
	lists [treeListCount]bool // the tree groups and the user folders
	// The pages Keyboard, Mouse, Toolbars and Context menu, by
	// page-setPageKeyboard: the entries their filter would show for the
	// search, and whether their name matches.
	links    [linkPages]int
	linkPage [linkPages]bool
	// The buttons of setActions that match.
	actions [setActionCount]bool
	backups bool // the list of backups
}

// linkPages is the number of pages that the search links to: Keyboard,
// Mouse, Toolbars, Context menu and Favorites.
const linkPages = setPageFavorites - setPageKeyboard + 1

// count is the number of settings and entries that match; a page that
// matches only by its name counts as one.
func (h setSearchHits) count() int {
	n := 0
	for _, ok := range h.defs {
		if ok {
			n++
		}
	}
	for _, ok := range h.lists {
		if ok {
			n++
		}
	}
	for _, ok := range h.actions {
		if ok {
			n++
		}
	}
	if h.backups {
		n++
	}
	for k, c := range h.links {
		if c == 0 && h.linkPage[k] {
			c = 1
		}
		n += c
	}
	return n
}

// linked reports whether the search links to page k (page-setPageKeyboard).
func (h setSearchHits) linked(k int) bool { return h.links[k] > 0 || h.linkPage[k] }

// searchQuery is the text of a search as it is matched: trimmed and in
// lower case.
func searchQuery(text string) string { return strings.ToLower(strings.TrimSpace(text)) }

// matchesQuery reports whether one of texts contains q (searchQuery).
func matchesQuery(q string, texts ...string) bool {
	for _, t := range texts {
		if strings.Contains(strings.ToLower(t), q) {
			return true
		}
	}
	return false
}

// matchesMsg reports whether one of ms contains q, in the language of the
// interface or in English: a search from the documentation or by the names
// of settings.json goes in every language.
func matchesMsg(q string, ms ...i18n.Msg) bool {
	for _, m := range ms {
		if m != "" && matchesQuery(q, i18n.T(m), english(m)) {
			return true
		}
	}
	return false
}

// settingMatches reports whether setting i matches q: the name of its page,
// its label, its help or one of its options contains q. Options made up from
// numbers match only as they are shown.
func (u *Window) settingMatches(i int, q string) bool {
	d := settingDefs[i]
	if matchesMsg(q, setPageNames[d.page], d.section, d.label, d.help, d.warning) || matchesMsg(q, d.labels...) {
		return true
	}
	values, labels := d.choices(&u.settings)
	return matchesQuery(q, labels...) || matchesQuery(q, d.aliasesOf(values)...)
}

// treeListMatch reports whether list k of page Tree matches q: the name of
// the page, its label, its help or the name of a row contains q.
func (u *Window) treeListMatch(k int, q string) bool {
	_, label, help := treeListText(k)
	if matchesMsg(q, setPageNames[setPageTree], label, help) {
		return true
	}
	for _, g := range *u.treeListSettings(k) {
		if matchesMsg(q, treeRowName(k, g.ID)) {
			return true
		}
	}
	return false
}

// searchHits returns the settings that match q.
func (u *Window) searchHits(q string) setSearchHits {
	h := setSearchHits{defs: make([]bool, len(settingDefs))}
	for i := range settingDefs {
		h.defs[i] = u.settingMatches(i, q)
	}
	for k := range h.lists {
		h.lists[k] = u.treeListMatch(k, q)
	}
	for _, page := range []int{pageKeys, pageMouse} {
		for _, r := range keymapRows(u.keys, &u.keymapState, page) {
			if keyRowMatches(r, q) {
				h.links[page]++
			}
		}
	}
	for _, r := range toolRows(&u.toolbarsState, defaultToolbars()) {
		if toolRowMatches(r, q) {
			h.links[setPageToolbars-setPageKeyboard]++
		}
	}
	for _, r := range ctxRows(&u.ctxMenuState) {
		if toolRowMatches(r, q) {
			h.links[setPageContextMenu-setPageKeyboard]++
		}
	}
	for _, r := range favRows(u.favorites.Items, nil) {
		if toolRowMatches(r, q) {
			h.links[setPageFavorites-setPageKeyboard]++
		}
	}
	for k := range h.linkPage {
		h.linkPage[k] = matchesMsg(q, setPageNames[setPageKeyboard+k])
	}
	for k, a := range setActions {
		h.actions[k] = matchesMsg(q, setPageNames[a.page], a.section, a.label, a.help, a.button)
	}
	h.backups = matchesMsg(q, setPageNames[setPageBackup]) || matchesMsg(q, backupListLabel, backupListHelp, backupListButton)
	return h
}

// linkItem stands for the link to page (Keyboard … Favorites) among
// the formItems.
func linkItem(page int) int { return -1 - treeListCount - (page - setPageKeyboard) }

// isLinkItem reports whether item of formItems is a link; its page is
// linkItemPage.
func isLinkItem(item int) bool { return item <= linkItem(setPageKeyboard) && item > actionItem(0) }

func linkItemPage(item int) int { return setPageKeyboard - 1 - treeListCount - item }

// actionItem stands for button k of setActions among the formItems, below
// the links.
func actionItem(k int) int { return -1 - treeListCount - linkPages - k }

// isActionItem reports whether item of formItems is a button of
// setActions; actionOf is its index.
func isActionItem(item int) bool { return item <= actionItem(0) && item > backupListItem }

func actionOf(item int) int { return actionItem(0) - item }

// searching reports whether the form shows the hits of a search.
func (p *setPanel) searching() bool { return p.query != "" }

// treeListItem stands for list k of page Tree (listGroups, listUserFolders)
// among the formItems; treeListOf is its list.
func treeListItem(k int) int { return -1 - k }

func treeListOf(item int) int { return -1 - item }

// isTreeListItem reports whether item of formItems is a list of page Tree.
func isTreeListItem(item int) bool { return item < 0 && item >= treeListItem(treeListCount-1) }

// The lists of page Tree among the formItems.
const (
	treeGroupsItem  = -1 - listGroups
	userFoldersItem = -1 - listUserFolders
)

// formItems returns the settings the form shows, in their order: indices
// into settingDefs, treeListItem, actionItem, backupListItem and linkItem. Without a
// search they are those of the page shown; with one, the hits, page by
// page.
func (p *setPanel) formItems() []int {
	pages := []int{p.pages.Value}
	if p.searching() {
		pages = []int{setPageLister, setPageTabs, setPageTree, setPageJobs, setPageAppearance, setPageDiagnostics, setPageUpdates, setPageSystem, setPageBackup}
	}
	var items []int
	for _, page := range pages {
		// What is in no section (the settings, the lists of page Tree, the
		// buttons), then section by section in the order of setSections.
		add := func(section i18n.Msg) {
			for i, d := range settingDefs {
				if d.page == page && d.section == section && i < len(p.groups) && (!p.searching() || p.hits.defs[i]) {
					items = append(items, i)
				}
			}
			if page == setPageTree && section == "" {
				for k := range treeListCount {
					if !p.searching() || p.hits.lists[k] {
						items = append(items, treeListItem(k))
					}
				}
			}
			for k, a := range setActions {
				if a.page == page && a.section == section && (!p.searching() || p.hits.actions[k]) {
					items = append(items, actionItem(k))
				}
			}
		}
		add("")
		if page == setPageBackup && (!p.searching() || p.hits.backups) {
			items = append(items, backupListItem)
		}
		for _, s := range setSections {
			if s.page == page {
				add(s.name)
			}
		}
	}
	if p.searching() {
		for k := range linkPages {
			if p.hits.linked(k) {
				items = append(items, linkItem(setPageKeyboard+k))
			}
		}
	}
	return items
}

// itemPage returns the page of an item of formItems.
func itemPage(item int) int {
	switch {
	case isActionItem(item):
		return setActions[actionOf(item)].page
	case isTreeListItem(item):
		return setPageTree
	case isLinkItem(item):
		return linkItemPage(item)
	case item == backupListItem:
		return setPageBackup
	}
	return settingDefs[item].page
}

// itemSection returns the section of an item of formItems, "" if none.
func itemSection(item int) i18n.Msg {
	switch {
	case isActionItem(item):
		return setActions[actionOf(item)].section
	case item >= 0:
		return settingDefs[item].section
	}
	return ""
}

// itemTags returns the focus tags of an item of formItems.
func (p *setPanel) itemTags(item int) []event.Tag {
	switch {
	case isTreeListItem(item):
		list, _, _ := p.treeList(treeListOf(item))
		return []event.Tag{list.Tag()}
	case isLinkItem(item):
		return []event.Tag{&p.links[linkItemPage(item)-setPageKeyboard].Clickable}
	case isActionItem(item):
		if p.actionOff[actionOf(item)] {
			return nil // grey
		}
		return []event.Tag{&p.actions[actionOf(item)].Clickable}
	case item == backupListItem:
		return p.backups.tags()
	}
	return p.stopTags(item)
}

// itemFocused returns which of the itemTags of item has the focus, -1 if
// none.
func (p *setPanel) itemFocused(item int) int {
	switch {
	case isTreeListItem(item):
		if list, _, _ := p.treeList(treeListOf(item)); list.Focused() {
			return 0
		}
		return -1
	case isLinkItem(item):
		if p.linkFocused[linkItemPage(item)-setPageKeyboard] {
			return 0
		}
		return -1
	case isActionItem(item):
		if p.actionFocused[actionOf(item)] {
			return 0
		}
		return -1
	case item == backupListItem:
		return p.backups.focusedTag()
	}
	return p.stopFocused(item)
}

// linkLabel is the text of the link to page k (page-setPageKeyboard).
func (h setSearchHits) linkLabel(k int) string {
	n := h.links[k]
	if n == 0 {
		return i18n.T("Open page")
	}
	switch k + setPageKeyboard {
	case setPageKeyboard:
		return i18n.N(n, "Show %d key", "Show %d keys", n)
	case setPageMouse:
		return i18n.N(n, "Show %d mouse action", "Show %d mouse actions", n)
	case setPageToolbars:
		return i18n.N(n, "Show %d toolbar entry", "Show %d toolbar entries", n)
	case setPageContextMenu:
		return i18n.N(n, "Show %d context menu entry", "Show %d context menu entries", n)
	}
	return i18n.N(n, "Show %d favorite", "Show %d favorites", n)
}

// openSearchLink ends the search and opens page (Keyboard … Favorites)
// with the focus in its table: filtered by the search if entries of it
// match, else as it was left.
func (u *Window) openSearchLink(gtx layout.Context, page int) {
	p := &u.setPanel
	text := strings.TrimSpace(p.search.Text())
	filter := p.hits.links[page-setPageKeyboard] > 0
	if !u.setSettingsPage(gtx, page) {
		return
	}
	p.focusReq = false
	if tp := u.menuPanelOf(page); tp != nil {
		if filter {
			tp.filter.Set(text)
			tp.refilter()
		}
		tp.focusReq = true
	} else {
		kp := &u.keyPanel
		if filter {
			kp.filter.Set(text)
			kp.refilter()
		}
		kp.focusReq = true
	}
	u.invalidate()
}

// ctrlFFilter is Ctrl+F, which puts the focus in the search of the panel
// "Settings" (runSettingsKey).
func ctrlFFilter(tag event.Tag) key.Filter {
	return key.Filter{Focus: tag, Name: "F", Required: key.ModShortcut}
}

// isCtrlF reports whether e is Ctrl+F.
func isCtrlF(e key.Event) bool { return e.Name == "F" && e.Modifiers == key.ModShortcut }

// focusSettingsSearch puts the focus in the search field, its text
// selected.
func (u *Window) focusSettingsSearch() {
	p := &u.setPanel
	p.search.Show(p.search.Text())
	p.search.SelectAll()
	u.invalidate()
}

// setSearchText gives the search field text; the form follows in
// syncSettingsSearch.
func (u *Window) setSearchText(text string) {
	u.setPanel.search.Set(text)
	u.invalidate()
}

// escapeSettingsSearch ends a search for Esc: the page comes back, the
// focus goes to the search field.
func (u *Window) escapeSettingsSearch() {
	u.setPanel.search.Show("")
	u.invalidate()
}

// settingsSearchEvents handles the input of the search field: Tab goes on
// to the list of pages (the field is the last stop), ↓ and Enter to the
// first setting of the form, Esc ends the search or closes the panel, the
// keys of the panel work. It reports false if the panel closed.
func (u *Window) settingsSearchEvents(gtx layout.Context, keys []binding) bool {
	p := &u.setPanel
	p.search.Pass = append(filterPassKeys(keys), ctrlTabFilter(nil), ctrlFFilter(nil))
	p.searchFocused = p.search.Focused(gtx)
	for _, e := range p.search.Update(gtx) {
		switch e.Kind {
		case dwidget.FilterKey:
			switch e.Key.Name {
			case key.NameDownArrow, key.NameReturn, key.NameEnter:
				if stops := u.settingsFocusStops(); e.Key.Modifiers == 0 && len(stops) > 2 {
					gtx.Execute(key.FocusCmd{Tag: stops[1]})
				}
			}
		case dwidget.FilterPass:
			u.runSettingsKey(gtx, keys, e.Key)
		case dwidget.FilterEscape:
			switch {
			case u.cancelBarDrag():
			case p.searching():
				u.setSearchText("") // the page comes back, the focus stays
			default:
				u.closeSettingsPanel(gtx)
			}
		case dwidget.FilterLeave:
			gtx.Execute(key.FocusCmd{Tag: p.pages.Tag()})
		}
		if !p.show {
			return false
		}
	}
	return true
}

// clearSettingsSearch ends a search without showing the page again: the
// caller shows a page.
func (p *setPanel) clearSettingsSearch() {
	p.search.Set("")
	p.query, p.hits = "", setSearchHits{}
	p.pages.None = false
}

// syncSettingsSearch makes the form follow the text of the search field.
// The first text leaves a key page or the page Toolbars as a change of
// page does; if it stays (a row or field that cannot be taken, a key being
// recorded), the text is dropped. Without text, the page comes back.
func (u *Window) syncSettingsSearch(gtx layout.Context) {
	p := &u.setPanel
	q := searchQuery(p.search.Text())
	if q == p.query {
		return
	}
	if p.query == "" {
		if u.keyPanel.show && !u.leaveKeyPage(gtx) || u.menuPage != nil && !u.leaveMenuPage(u.menuPage) {
			p.search.Set("")
			return
		}
	}
	p.query = q
	p.form.Position = layout.Position{} // the hits start at the top
	p.pages.None = q != ""
	if q == "" {
		p.hits = setSearchHits{}
		switch page := p.pages.Value; {
		case isKeySetPage(page):
			u.showKeyPage(gtx, page-setPageKeyboard)
			u.keyPanel.focusReq = false // the focus stays in the field
		case u.menuPanelOf(page) != nil:
			mp := u.menuPanelOf(page)
			u.showMenuPage(mp)
			mp.focusReq = false
		}
	} else {
		p.hits = u.searchHits(q)
	}
	u.invalidate()
}
