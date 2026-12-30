package ui

import (
	"image"
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// keyPanelEvents handles the input of the panel; called every frame.
func (u *Window) keyPanelEvents(gtx layout.Context) {
	p := &u.keyPanel
	if !p.show {
		p.drawn = false
		return
	}
	p.filter.Pass = append(filterPassKeys(u.keys.keys), ctrlTabFilter(nil), ctrlFFilter(nil))
	p.filterOn = p.filter.Focused(gtx)
	p.list.EditPass = p.filter.Pass // the same keys work in the cell editor
	for _, e := range p.filter.Update(gtx) {
		switch e.Kind {
		case dwidget.FilterChanged:
			p.refilter()
		case dwidget.FilterKey:
			p.moveKey(e.Key)
		case dwidget.FilterPass:
			u.runKeyPanelKey(gtx, e.Key)
		case dwidget.FilterEscape:
			u.escapeKeyPanel(gtx)
		case dwidget.FilterLeave:
			gtx.Execute(key.FocusCmd{Tag: p.list.Tag()})
		}
	}
	if !p.show {
		return
	}
	if u.menu.IsOpen() || u.dlg.IsOpen() {
		p.list.Yield()
	}
	var clicked *keyRow // a row clicked while a row is edited: the cursor goes there after it
	p.list.SlowWindow = u.slowWindow()
	for _, ev := range p.list.Update(gtx, len(p.shown)) {
		switch ev.Kind {
		case dwidget.RowClicked:
			gtx.Execute(key.FocusCmd{Tag: p.list.Tag()})
			if ev.Index < 0 || ev.Index >= len(p.shown) {
				if ev.Secondary { // the free area: a menu to add the first or next entry
					if p.edit.on {
						u.commitRow(gtx, 0)
					}
					if !p.edit.on { // else the field stays with its reason
						u.keyFreeMenu(u.pointer)
					}
				}
				continue
			}
			if p.edit.on {
				if ev.Index == p.edit.idx && p.edit.cell == keyColArea {
					// The editor is closed: the list does not end the edit itself.
					switch col := p.columnAt(gtx, ev.Pos.X); {
					case col == keyColArea:
						u.areaMenu(gtx, u.pointer)
					case col >= keyColArea && col <= keyColCommand:
						u.openCell(gtx, col, caretAll)
					default:
						u.commitRow(gtx, 0)
					}
					continue
				}
				r := p.rows[p.shown[ev.Index]]
				clicked = &r
				if p.edit.cell == keyColArea {
					u.commitRow(gtx, 0)
				}
				continue
			}
			p.cursor = ev.Index
			if ev.Secondary {
				u.keyContextMenu(u.pointer)
			}
		case dwidget.RowActivated, dwidget.RowSlowClick:
			// A double or a slow click edits the clicked cell.
			if ev.Index >= 0 && ev.Index < len(p.shown) && !p.edit.on && (ev.Kind == dwidget.RowActivated || ev.Index == p.cursor) {
				p.cursor = ev.Index
				if u.keyActionEnabled(keyActEdit) {
					r, _ := p.cursorRow()
					u.startRowEdit(gtx, r, min(max(p.columnAt(gtx, ev.Pos.X), keyColArea), keyColCommand))
				}
			}
		case dwidget.EditCell:
			u.storeCell(ev.Text)
			switch {
			case ev.To != 0: // ← → at the edge of the text
				if ev.Col > keyColCommand {
					u.openCell(gtx, keyColCommand, caretEnd)
				} else if ev.To < 0 {
					u.openCell(gtx, ev.Col, caretEnd)
				} else {
					u.openCell(gtx, ev.Col, caretStart)
				}
			case ev.Move != 0: // Tab, Shift+Tab: round the cells of the row
				u.openCell(gtx, (ev.Col+keyColCommand+1)%(keyColCommand+1), caretAll)
			case ev.Col >= keyColArea && ev.Col <= keyColCommand: // a click on another cell
				u.openCell(gtx, ev.Col, caretAll)
				if ev.Col == keyColArea {
					u.areaMenu(gtx, u.pointer) // as a click on the active area cell
				}
			default: // a click on Source: like a click elsewhere
				u.commitRow(gtx, 0)
			}
		case dwidget.RowRenamed:
			u.storeCell(ev.Text)
			u.commitRow(gtx, ev.Move)
		case dwidget.EditKey: // a key of the panel (EditPass) in the cell editor
			u.storeCell(ev.Text)
			u.runKeyPanelKey(gtx, ev.Key)
		case dwidget.SortClicked:
			if ev.Index == p.sortCol {
				p.sortDesc = !p.sortDesc
			} else {
				p.sortCol, p.sortDesc = ev.Index, false
			}
			p.sortRows()
			p.refilter()
		}
	}
	if p.edit.on && p.edit.cell != keyColArea && !p.list.Renaming() {
		u.cancelRowEdit() // Esc in the editor
	}
	u.completeKeyCell(gtx)
	if clicked != nil && !p.edit.on {
		for i, k := range p.shown {
			if r := p.rows[k]; r.sameKey(*clicked) && r.source == clicked.source {
				p.setCursor(i)
				break
			}
		}
	}
	tag := p.list.Tag()
	for {
		ev, ok := gtx.Event(p.keyFilters(tag, u.keys.keys)...)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			p.focused = e.Focus
			if !e.Focus && p.edit.on && p.edit.cell == keyColArea && !u.menu.IsOpen() {
				u.commitRow(gtx, 0) // the focus went elsewhere, like a click outside an editor
			}
			// focusList: a menu closed this frame and gives the focus back.
			// The menu takes the focus a frame after it opens, so the list
			// may hear of losing it only now (Add from a menu opened while
			// the filter had the focus).
			if !e.Focus && p.mode != keyView && !u.menu.IsOpen() && !u.focusList {
				p.mode = keyView // a click outside the panel: like Esc
			}
		case key.EditEvent:
			// Typing goes on in the filter, as in the lists; not while a key
			// is recorded or a row edited.
			if t := printable(e.Text); t != "" && p.mode == keyView && !p.edit.on {
				p.filter.Show(p.filter.Text() + t)
				p.refilter()
			}
		case key.Event:
			if e.State != key.Press {
				continue
			}
			if p.mode != keyView {
				u.keyRecorded(gtx, e)
				continue
			}
			if p.edit.on {
				u.areaCellKey(gtx, e)
				continue
			}
			// The cursor keys and Esc are fixed (panelFixedKeys); the
			// others run the Keymap commands of section "keys".
			switch {
			case e.Name == key.NameEscape && e.Modifiers == 0 && u.cancelBarDrag():
			case e.Name == key.NameEscape && e.Modifiers == 0:
				u.escapeKeyPanel(gtx)
			case e.Modifiers == 0 && panelFixedKeys[e.Name]:
				p.moveKey(e)
			default:
				u.runKeyPanelKey(gtx, e)
			}
		}
	}
	u.clickEvents(gtx)
	for i := range p.btns {
		if p.btns[i].Clicked(gtx) && u.keyActionEnabled(i) {
			gtx.Execute(key.FocusCmd{Tag: tag})
			u.runButton(gtx, "Keymap "+keyPanelArgs[i])
		}
	}
	if p.show && p.focusReq {
		u.focusList = false
		// The router drops the focus of a tag that was not in the last frame.
		if p.drawn {
			p.focusReq = false
			gtx.Execute(key.FocusCmd{Tag: tag})
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

// ctrlTabFilter is Ctrl+Tab and Ctrl+Shift+Tab, which step through the pages
// of the panel "Settings" (runKeyPanelKey).
func ctrlTabFilter(tag event.Tag) key.Filter {
	return key.Filter{Focus: tag, Name: key.NameTab, Required: key.ModShortcut, Optional: key.ModShift}
}

// runKeyPanelKey runs the binding of e in section "keys" (runSettingsKey).
func (u *Window) runKeyPanelKey(gtx layout.Context, e key.Event) bool {
	return u.runSettingsKey(gtx, u.keys.keys, e)
}

// runSettingsKey runs the binding of e in bs. Without one, Ctrl+Tab and
// Ctrl+Shift+Tab step through the pages of the panel "Settings" and Ctrl+F
// goes to its search; a binding of its own in keymap.json wins. It reports
// whether e did something.
func (u *Window) runSettingsKey(gtx layout.Context, bs []binding, e key.Event) bool {
	if line, ok := lookupBinding(bs, e); ok {
		u.runReported(gtx, cmdTarget{p: u.pane(u.ws.Active)}, line)
		return true
	}
	if e.Name == key.NameTab && e.Modifiers&^key.ModShift == key.ModShortcut {
		u.stepSettingsPage(gtx, e)
		return true
	}
	if isCtrlF(e) {
		u.focusSettingsSearch()
		return true
	}
	return false
}

// filterPassKeys are the keys of the panel (section "keys") that work in
// its filter too: those with Ctrl or Alt, but not the editing keys of the
// field.
func filterPassKeys(bs []binding) []key.Filter {
	var out []key.Filter
	for _, b := range bs {
		if b.mods&(key.ModCtrl|key.ModAlt) == 0 || filterEditKeys[b.name] {
			continue
		}
		out = append(out, key.Filter{Name: b.name, Required: b.mods, Optional: b.optional})
	}
	return out
}

// filterEditKeys are the keys the filter field edits with, also with Ctrl.
var filterEditKeys = map[key.Name]bool{
	"A": true, "C": true, "V": true, "X": true, "Z": true, "Y": true,
	key.NameLeftArrow: true, key.NameRightArrow: true, key.NameDeleteBackward: true, key.NameDeleteForward: true,
	key.NameHome: true, key.NameEnd: true,
}

// keyFilters are the keys the table handles: in keyView the cursor keys,
// Esc and the keys of the panel (keys, section "keys"), while a row is
// edited also the keys of the area cell, while a key is recorded every key.
func (p *keyPanel) keyFilters(tag event.Tag, keys []binding) []event.Filter {
	k := func(name key.Name) event.Filter { return key.Filter{Focus: tag, Name: name} }
	fs := []event.Filter{key.FocusFilter{Target: tag},
		k(key.NameUpArrow), k(key.NameDownArrow), k(key.NameHome), k(key.NameEnd),
		k(key.NamePageUp), k(key.NamePageDown), k(key.NameEscape),
	}
	fs = append(fs, bindingFilters(tag, keys)...)
	if p.mode == keyView {
		fs = append(fs, ctrlTabFilter(tag), ctrlFFilter(tag))
	}
	if p.edit.on {
		// The area cell: choose with the menu or a letter, move with the arrows.
		fs = append(fs, k(key.NameLeftArrow), k(key.NameRightArrow), k(key.NameSpace),
			key.Filter{Focus: tag, Name: key.NameDownArrow, Required: key.ModAlt},
			key.Filter{Focus: tag, Name: key.NameTab, Optional: key.ModShift})
		for _, sec := range pageSections[pageKeys] {
			fs = append(fs, k(areaLetter(sec)))
		}
	}
	if p.mode != keyView {
		const all = key.ModCtrl | key.ModAlt | key.ModShift | key.ModCommand | key.ModSuper
		// Tab moves the focus unless a filter names it.
		fs = append(fs, key.Filter{Focus: tag, Name: "", Optional: all}, key.Filter{Focus: tag, Name: key.NameTab, Optional: all})
	}
	return fs
}

// keyEditable reports whether the keys can be changed now.
func (u *Window) keyEditable() bool {
	p := &u.keyPanel
	return u.keymapState.locked == nil && p.mode == keyView && !p.edit.on
}

// hasDefault reports whether a default key of the section is on c.
func hasDefault(sec string, c keyCombo) bool {
	return slices.ContainsFunc(sectionDefaults(sec), func(b binding) bool { return b.name == c.name && b.mods == c.mods })
}

// keyActionEnabled reports whether action act (keyAct…) can run on the
// row at the cursor: Remove not on a removed key; Reset only where a
// default key would come back.
func (u *Window) keyActionEnabled(act int) bool {
	if !u.keyEditable() {
		return false
	}
	r, ok := u.keyPanel.cursorRow()
	switch act {
	case keyActAdd:
		return true
	case keyActRemove:
		return ok && r.source != keySrcRemoved
	case keyActReset:
		return ok && (r.source == keySrcFile || r.source == keySrcRemoved) && hasDefault(r.sec, r.combo)
	}
	return ok
}

// keyContextMenu opens the menu of the row at the cursor at pos.
func (u *Window) keyContextMenu(pos image.Point) {
	var b menuBuilder
	labels := keyPanelButtons
	if u.keyPanel.page == pageMouse {
		labels = mousePanelButtons
	}
	for act, label := range labels {
		u.pageItem(&b, dwidget.MenuItem{Label: i18n.T(label)}, u.keys.keys, "Keymap "+keyPanelArgs[act])
	}
	u.openMenu(&b, pos)
}

// keyFreeMenu opens the menu of the free area of the list at pos: only Add,
// for no row in particular (keyAddFree).
func (u *Window) keyFreeMenu(pos image.Point) {
	var b menuBuilder
	b.add(dwidget.MenuItem{Label: i18n.T(keyPanelButtons[keyActAdd]), Shortcut: shortcutIn(u.keys.keys, "Keymap "+keyPanelArgs[keyActAdd]),
		Disabled: !u.keyActionEnabled(keyActAdd)}, func(layout.Context) { u.keyAddFree(pos) })
	u.openMenu(&b, pos)
}

// keyAddFree adds a key or click as Add does, but not for the area of the
// cursor row: keys for the list; for clicks the targets open at pos with
// none chosen. The new row then stands where it sorts.
func (u *Window) keyAddFree(pos image.Point) {
	p := &u.keyPanel
	if !u.keyActionEnabled(keyActAdd) {
		return
	}
	if p.page == pageMouse {
		u.targetMenu(pos, "", false, func(t mouseTarget) {
			p.target = keyRow{area: i18n.T(t.label), sec: "mouse", target: t.name}
			u.startCapture(true)
		})
		return
	}
	p.target = keyRow{area: areaOf("list"), sec: "list"}
	u.startCapture(true)
	u.invalidate()
}

// cellPoint returns the window position below cell j of row i.
func (p *keyPanel) cellPoint(gtx layout.Context, th *theme.Theme, i, j int) image.Point {
	top, _ := p.list.RowTop(i, th, gtx)
	x := gtx.Dp(th.Pad) - p.list.ScrollX()
	for _, c := range p.list.Columns[:j] {
		x += gtx.Dp(c.Width)
	}
	return p.origin.Add(image.Pt(x, p.tableY+top+gtx.Dp(th.RowHeight)))
}

// columnAt returns the column at x of the rows (-1 if none).
func (p *keyPanel) columnAt(gtx layout.Context, x float32) int {
	left := -p.list.ScrollX()
	for j, c := range p.list.Columns {
		left += gtx.Dp(c.Width)
		if int(x) < left {
			return j
		}
	}
	return -1
}

// keyPanelAction runs a button (keyAct…) on the row at the cursor.
func (u *Window) keyPanelAction(gtx layout.Context, act int) {
	p := &u.keyPanel
	if !u.keyActionEnabled(act) {
		return
	}
	r, ok := p.cursorRow()
	switch act {
	case keyActAdd:
		if p.page == pageMouse { // the target first, then the click
			u.targetMenu(p.cellPoint(gtx, u.th, p.cursor, keyColArea), r.target, false, func(t mouseTarget) {
				p.target = keyRow{area: i18n.T(t.label), sec: "mouse", target: t.name}
				u.startCapture(true)
			})
			break
		}
		p.target = keyRow{area: areaOf("list"), sec: "list"}
		if ok {
			p.target = keyRow{area: r.area, sec: r.sec}
		}
		u.startCapture(true)
	case keyActChange:
		if ok {
			p.target = r
			u.startCapture(false)
		}
	case keyActEdit:
		u.startRowEdit(gtx, r, keyColCommand)
	case keyActRemove:
		u.editKeys(r.sec, r.name(), func() {
			e := u.entriesOf(r.sec)
			if r.source == keySrcError {
				delete(e, r.entry)
				return
			}
			freeKey(e, sectionDefaults(r.sec), r.combo)
		})
	case keyActReset:
		u.editKeys(r.sec, r.name(), func() { resetKey(u.entriesOf(r.sec), r.combo) })
	}
	u.invalidate()
}
