package ui

import (
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// stopTags returns the focus tags of setting i: its options, its checkbox,
// or the field and the list of a setList.
func (p *setPanel) stopTags(i int) []event.Tag {
	switch {
	case settingDefs[i].isSwitch():
		return []event.Tag{p.checks[i].Tag()}
	case settingDefs[i].list:
		p.lists[i].init(settingDefs[i].column)
		return p.lists[i].tags()
	case settingDefs[i].field:
		return p.fields[i].tags()
	}
	return []event.Tag{p.groups[i].Tag()}
}

// stopFocused returns which of the stopTags of setting i has the focus, -1
// if none.
func (p *setPanel) stopFocused(i int) int {
	switch {
	case settingDefs[i].isSwitch():
		if p.checks[i].Focused() {
			return 0
		}
	case settingDefs[i].field:
		if p.fields[i].focused {
			return 0
		}
	case settingDefs[i].list:
		switch l := &p.lists[i]; {
		case l.filterFocused:
			return 0
		case l.focused:
			return 1
		}
	case p.groups[i].Focused():
		return 0
	}
	return -1
}

// actionEnabled reports whether button k of setActions has something to
// do: its enabled, else whether its command line is not disabled.
func (u *Window) actionEnabled(k int) bool {
	switch a := setActions[k]; {
	case a.enabled != nil:
		return a.enabled(u)
	case a.line != "":
		return !u.commandDisabled(u.toolbarTarget(), a.line)
	}
	return true
}

// clearListFilter empties the filter of the focused setList and reports
// whether it had text (Esc: first the filter, then the panel).
func (p *setPanel) clearListFilter() bool {
	for i := range p.lists {
		if settingDefs[i].list && p.lists[i].Focused() {
			return p.lists[i].clearFilter()
		}
	}
	return false
}

// focusStops returns the tags the panel's Tab goes through: the list of
// pages, then the settings of the form (formItems), then the search field.
func (p *setPanel) focusStops() []event.Tag {
	stops := []event.Tag{p.pages.Tag()}
	for _, item := range p.formItems() {
		stops = append(stops, p.itemTags(item)...)
	}
	return append(stops, p.search.Tag())
}

// focusedStop returns the index in focusStops of the stop with the focus,
// -1 if none has it.
func (p *setPanel) focusedStop() int {
	if p.pages.Focused() {
		return 0
	}
	k := 1
	for _, item := range p.formItems() {
		if f := p.itemFocused(item); f >= 0 {
			return k + f
		}
		k += len(p.itemTags(item))
	}
	if p.searchFocused {
		return k
	}
	return -1
}

// settingsFocusStops are the focusStops, on a key page the list of pages,
// the filter, the table and the search field. While a row is edited or a
// key recorded, Tab belongs to the table: it is no stop then. A menu page
// (Toolbars, Context menu, Favorites) has the list of pages, the filter, the table
// unless fields are open, the filter and list of commands while that is
// open, and the search field.
func (u *Window) settingsFocusStops() []event.Tag {
	p, kp, tp := &u.setPanel, &u.keyPanel, u.menuPage
	if tp != nil {
		stops := []event.Tag{p.pages.Tag(), tp.filter.Tag()}
		if !tp.edit.on {
			stops = append(stops, tp.list.Tag())
		}
		if c := &u.toolCmds; c.show {
			stops = append(stops, c.filter.Tag(), c.list.Tag())
		}
		return append(stops, p.search.Tag())
	}
	if !isKeySetPage(p.pages.Value) || !kp.show {
		return p.focusStops()
	}
	stops := []event.Tag{p.pages.Tag(), kp.filter.Tag()}
	if kp.mode == keyView && !kp.edit.on {
		stops = append(stops, kp.list.Tag())
	}
	return append(stops, p.search.Tag())
}

// settingsFocusedStop is focusedStop, on a key page the index in
// settingsFocusStops.
func (u *Window) settingsFocusedStop() int {
	p, kp, tp := &u.setPanel, &u.keyPanel, u.menuPage
	if tp != nil {
		c := &u.toolCmds
		k := 2
		if !tp.edit.on {
			k = 3
		}
		switch {
		case p.pages.Focused():
			return 0
		case tp.filterOn:
			return 1
		case tp.focused && !tp.edit.on:
			return 2
		case c.show && c.filterOn:
			return k
		case c.show && c.focused:
			return k + 1
		case p.searchFocused && c.show:
			return k + 2
		case p.searchFocused:
			return k
		}
		return -1
	}
	if !isKeySetPage(p.pages.Value) || !kp.show {
		return p.focusedStop()
	}
	n := 2 // the stops before the search field
	if kp.mode == keyView && !kp.edit.on {
		n = 3
	}
	switch {
	case p.pages.Focused():
		return 0
	case kp.filterOn:
		return 1
	case kp.focused:
		return 2
	case p.searchFocused:
		return n
	}
	return -1
}

// setPanelEvents handles the input of the panel; called every frame.
func (u *Window) setPanelEvents(gtx layout.Context) {
	p := &u.setPanel
	if !p.show {
		p.drawn = false
		u.showBackups(false)
		return
	}
	off := u.settingsLocked != nil
	// While a key is recorded, only × leaves the key page.
	p.pages.Off = u.keyPanel.show && u.keyPanel.mode != keyView
	p.search.Off = p.pages.Off
	if old := p.pages.Value; p.pages.Update(gtx, len(setPageNames)) {
		page := p.pages.Value
		p.pages.Value = old
		u.setSettingsPage(gtx, page)
		if !p.show {
			return
		}
	}
	if t := printable(p.pages.Typed()); t != "" {
		// Typing goes on in the search, as in the lists.
		p.search.Show(p.search.Text() + t)
	}
	keys := u.toolPanelKeys()
	if !u.settingsSearchEvents(gtx, keys) {
		return
	}
	u.syncSettingsSearch(gtx)
	for k := range p.links {
		p.linkFocused[k] = gtx.Focused(&p.links[k].Clickable)
	}
	for k := range p.actions {
		p.actionFocused[k] = gtx.Focused(&p.actions[k].Clickable)
		p.actionOff[k] = !u.actionEnabled(k)
	}
	items := p.formItems()
	u.showBackups(slices.Contains(items, backupListItem))
	for _, i := range items {
		if i == backupListItem {
			u.backupListEvents(gtx)
			continue
		}
		if isActionItem(i) {
			k := actionOf(i)
			if a := setActions[k]; p.actions[k].Clicked(gtx) && !p.actionOff[k] {
				if a.run != nil {
					a.run(gtx, u)
				} else {
					u.runButton(gtx, a.line)
				}
				if !p.show {
					return // it shows a folder
				}
			}
			continue
		}
		if isLinkItem(i) {
			if page := linkItemPage(i); p.links[page-setPageKeyboard].Clicked(gtx) {
				u.openSearchLink(gtx, page)
				break // the form shows the page now
			}
			continue
		}
		if isTreeListItem(i) {
			continue
		}
		d := settingDefs[i]
		if d.isSwitch() {
			c := &p.checks[i]
			c.Checked = d.on(u) // as it is now
			if c.Update(gtx, d.greyIn(u, off)) {
				u.setSetting(d, c.Checked)
			}
			continue
		}
		if d.field {
			u.setFieldEvents(gtx, i)
			if !p.show {
				return
			}
			continue
		}
		if d.list {
			u.setListEvents(gtx, i)
			if !p.show {
				return
			}
			continue
		}
		g := &p.groups[i]
		g.Horizontal = d.across
		g.Value = d.valueIndex(&u.settings) // as it is now
		values, _ := d.choices(&u.settings)
		if g.Update(gtx, len(values), d.isOff(&u.settings, off)) {
			u.setSetting(d, values[g.Value])
		}
	}
	for k := range treeListCount {
		if !slices.Contains(p.formItems(), treeListItem(k)) {
			continue
		}
		list, up, down := p.treeList(k)
		n := len(*u.treeListSettings(k))
		for _, c := range list.Update(gtx, n, off) {
			u.setTreeList(k, c)
		}
		for step, b := range map[int]*dwidget.Button{-1: up, 1: down} {
			if b.Clicked(gtx) && !off {
				if c, ok := list.Move(n, step); ok {
					u.setTreeList(k, c)
				}
				gtx.Execute(key.FocusCmd{Tag: list.Tag()})
			}
		}
	}
	// Tab goes through the stops; the panel's keys work on all of them.
	stops := u.settingsFocusStops()
	pageOwn := isKeySetPage(p.pages.Value) && u.keyPanel.show || u.menuPage != nil
	for k, tag := range stops {
		fs := []event.Filter{key.Filter{Focus: tag, Name: key.NameTab, Optional: key.ModShift}}
		if k == 0 || !pageOwn && tag != p.search.Tag() {
			// On a key page the filter and the table handle Esc and the
			// keys of the panel themselves, Ctrl+Tab and Ctrl+F too
			// (runSettingsKey); so do the page Toolbars and its list of
			// commands, and the search field.
			fs = append(fs, ctrlTabFilter(tag), ctrlFFilter(tag))
			fs = append(fs, key.Filter{Focus: tag, Name: key.NameEscape})
			fs = append(fs, bindingFilters(tag, keys)...)
		}
		for {
			ev, ok := gtx.Event(fs...)
			if !ok {
				break
			}
			e, ok := ev.(key.Event)
			if !ok || e.State != key.Press {
				continue
			}
			switch {
			case e.Name == key.NameTab && e.Modifiers&key.ModShortcut != 0:
				u.stepSettingsPage(gtx, e)
				if !p.show {
					return
				}
			case e.Name == key.NameTab:
				step := 1
				if e.Modifiers&key.ModShift != 0 {
					step = -1
				}
				next := stops[(k+step+len(stops))%len(stops)]
				gtx.Execute(key.FocusCmd{Tag: next})
			case e.Name == key.NameEscape && e.Modifiers == 0 && u.cancelBarDrag():
			case e.Name == key.NameEscape && e.Modifiers == 0 && p.clearListFilter():
			case e.Name == key.NameEscape && e.Modifiers == 0 && p.searching():
				u.escapeSettingsSearch()
			case e.Name == key.NameEscape && e.Modifiers == 0:
				u.closeSettingsPanel(gtx)
			default:
				u.runSettingsKey(gtx, keys, e)
			}
			if !p.show {
				return
			}
		}
	}
	if s := p.focusedStop(); s != p.lastFocus {
		p.lastFocus, p.toFocus = s, true
	}
	if p.closeBtn.Clicked(gtx) {
		u.closeSettingsPanel(gtx) // an input that stays open keeps the panel
	}
	if p.aboutBtn.Clicked(gtx) {
		u.runButton(gtx, "About")
	}
	if p.show && p.focusReq && !(u.keyPanel.show && u.keyPanel.focusReq) {
		u.focusList = false
		// The router drops the focus of a tag that was not in the last frame.
		if p.drawn {
			p.focusReq = false
			tag := event.Tag(p.pages.Tag())
			if b := &p.backups; b.back && len(b.items) > 0 {
				tag = b.list.Tag()
			}
			p.backups.back = false
			gtx.Execute(key.FocusCmd{Tag: tag})
		}
		u.invalidate()
	}
}
