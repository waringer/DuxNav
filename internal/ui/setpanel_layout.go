package ui

import (
	"cmp"
	"image"
	"image/color"
	"slices"
	"strconv"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// The list of the tree groups on page Tree, below the settings of the page.
const (
	treeGroupsPath           = "tree.groups"
	treeGroupsLabel i18n.Msg = "Groups"
	treeGroupsHelp  i18n.Msg = "Order and visibility of the groups in the tree. Alt+↑ ↓ move the current one."
)

// The list of the user folders on page Tree, below the groups.
const (
	userFoldersPath           = "tree.userFolders"
	userFoldersLabel i18n.Msg = "User folders"
	userFoldersHelp  i18n.Msg = "Order and visibility of the user folders. Alt+↑ ↓ move the current one."
)

// The lists of page Tree below its settings, in their order (treeList).
const (
	listGroups = iota
	listUserFolders
	treeListCount
)

// treeListText returns the settings path, the label and the help of list k
// (listGroups, listUserFolders).
func treeListText(k int) (path string, label, help i18n.Msg) {
	if k == listUserFolders {
		return userFoldersPath, userFoldersLabel, userFoldersHelp
	}
	return treeGroupsPath, treeGroupsLabel, treeGroupsHelp
}

// treeListSettings returns the entries of list k in the settings.
func (u *Window) treeListSettings(k int) *[]app.GroupSetting {
	if k == listUserFolders {
		return &u.settings.Tree.UserFolders
	}
	return &u.settings.Tree.Groups
}

// treeList returns the widgets of list k: the list and the buttons that
// move its current row.
func (p *setPanel) treeList(k int) (list *dwidget.CheckList, up, down *dwidget.Button) {
	if k == listUserFolders {
		return &p.userFolders, &p.folderUp, &p.folderDown
	}
	return &p.treeGroups, &p.groupUp, &p.groupDown
}

// treeRowName is the name of the row id of list k, to be translated.
func treeRowName(k int, id string) i18n.Msg {
	if k == listUserFolders {
		return app.UserFolderName(id)
	}
	return app.GroupName(id)
}

// treeListRows returns the names, the icons and the visibility of the
// rows of list k, in their order.
func (u *Window) treeListRows(k int) (labels, icons []string, shown []bool) {
	for _, g := range *u.treeListSettings(k) {
		if k == listUserFolders {
			labels = append(labels, app.UserFolderLabel(g.ID))
			icons = append(icons, "")
		} else {
			labels = append(labels, app.GroupLabel(g.ID))
			icons = append(icons, groupIcons[g.ID])
		}
		shown = append(shown, g.Show)
	}
	return labels, icons, shown
}

// setTreeList changes list k (the tree groups or the user folders) by c,
// at once, and saves it in settings.json in the background; nothing
// happens if the file could not be read.
func (u *Window) setTreeList(k int, c dwidget.CheckListChange) {
	field := u.treeListSettings(k)
	gs := slices.Clone(*field)
	if u.settingsDoc == nil || c.Index < 0 || c.Index >= len(gs) || c.To < 0 || c.To >= len(gs) {
		return
	}
	if c.Move {
		g := gs[c.Index]
		gs = slices.Insert(slices.Delete(gs, c.Index, c.Index+1), c.To, g)
	} else {
		gs[c.Index].Show = !gs[c.Index].Show
	}
	*field = gs
	doc := make([]any, len(gs))
	for i, g := range gs {
		doc[i] = map[string]any{"id": g.ID, "show": g.Show}
	}
	path, _, _ := treeListText(k)
	u.saveSetting(path, doc)
	if k == listUserFolders {
		u.tree.model.SetUserFolders(gs)
	} else {
		u.tree.model.SetGroups(gs)
	}
	u.invalidate()
}

// treeGroupRows returns the names and the visibility of the tree groups,
// in their order.
func (u *Window) treeGroupRows() (labels []string, shown []bool) {
	labels, _, shown = u.treeListRows(listGroups)
	return labels, shown
}

// settingsTitlePath is the file in the title row of the panel: keymap.json
// on a key page, toolbars.json on the page Toolbars, else settings.json.
func (u *Window) settingsTitlePath() string {
	if isKeySetPage(u.setPanel.pages.Value) && u.keyPanel.show {
		path := u.keymapState.path
		if !u.keymapState.exists {
			return i18n.Tf("%s (not created yet)", path)
		}
		return path
	}
	if mp := u.menuPage; mp != nil {
		return mp.doc.path()
	}
	if u.settingsPath == "" {
		return app.SettingsFile
	}
	return u.settingsPath
}

// layoutSettingsPanel draws the panel: the title row, a hint if the file
// cannot be changed, the pages at the left and the form of the page or a
// key page.
func (u *Window) layoutSettingsPanel(gtx layout.Context) layout.Dimensions {
	p := &u.setPanel
	th := u.th
	size := gtx.Constraints.Max
	p.drawn = true
	p.origin = image.Point{} // Layout adds where the panel is
	theme.Fill(gtx, th.Bar, size)
	pad := gtx.Dp(th.Pad)
	rowH := gtx.Dp(th.BarHeight)
	gap := gtx.Dp(unit.Dp(6))
	w := max(size.X-2*pad, 0)
	defer op.Offset(image.Pt(pad, pad)).Push(gtx.Ops).Pop()
	at := func(x, y, w, h int, f func(gtx layout.Context)) {
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(max(w, 0), max(h, 0)))
		f(g)
		st.Pop()
	}
	// Title row: name, file (keymap.json on a key page), About, ×.
	keys := isKeySetPage(p.pages.Value) && u.keyPanel.show
	mp := u.menuPage
	tools := mp != nil
	at(0, 0, w-2*rowH, rowH, func(gtx layout.Context) {
		th.TextWeight(gtx, i18n.T("Settings"), text.Start, th.Fg, font.Bold)
		th.Text(gtx, u.settingsTitlePath(), text.End, th.FgDim)
	})
	at(w-2*rowH, 0, rowH, rowH, func(gtx layout.Context) {
		p.aboutTip.Wake = u.wakeAfter
		aboutButton(gtx, th, &p.aboutBtn, &p.aboutTip, image.Rect(-(w-2*rowH), 0, 2*rowH, 1))
	})
	at(w-rowH, 0, rowH, rowH, func(gtx layout.Context) {
		closeButton(gtx, th, &p.closeBtn, false)
	})
	y := rowH + gap
	off := u.settingsLocked
	if off != nil && !keys && !tools {
		at(0, y, w, rowH, func(gtx layout.Context) { th.Text(gtx, i18n.ErrText(off), text.Start, th.Error) })
		y += rowH + gap
	}
	h := max(size.Y-2*pad-y, 0)
	// The pages at the left, the form of the page shown at the right,
	// scrolled in its frame; the bar between them moves.
	pages := func(gtx layout.Context) layout.Dimensions {
		// The search above the list of pages.
		sz := gtx.Constraints.Max
		at(0, 0, sz.X, rowH, func(gtx layout.Context) {
			info := ""
			if p.searching() {
				info = strconv.Itoa(p.hits.count())
			}
			p.search.Label = i18n.T("Search:") // of the language now
			p.search.Layout(gtx, th, info)
		})
		top := min(rowH+gap, sz.Y)
		st := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
		lg := gtx
		lg.Constraints = layout.Exact(image.Pt(sz.X, sz.Y-top))
		theme.Fill(lg, th.Bg, lg.Constraints.Max)
		p.pages.Notices = p.pages.Notices[:0]
		for k := range setPageNames {
			p.pages.Notices = append(p.pages.Notices, k == setPageUpdates && u.updatePending())
		}
		p.pages.Layout(lg, th, setPageLabels())
		theme.Frame(lg, th.Border, lg.Constraints.Max, gtx.Dp(1))
		st.Pop()
		return layout.Dimensions{Size: sz}
	}
	form := func(gtx layout.Context) layout.Dimensions {
		fsz := gtx.Constraints.Max
		theme.Fill(gtx, th.Bg, fsz)
		b := max(gtx.Dp(1), 1)
		inner := gtx
		inner.Constraints = layout.Exact(image.Pt(max(fsz.X-2*b, 0), max(fsz.Y-2*b, 0)))
		st := op.Offset(image.Pt(b, b)).Push(gtx.Ops)
		if p.formPage != p.pages.Value {
			p.formPage, p.form.Position = p.pages.Value, layout.Position{} // another page starts at the top
		}
		u.scrollFormToFocus(inner.Constraints.Max.Y)
		material.List(th.Theme, &p.form).Layout(inner, 1, func(gtx layout.Context, _ int) layout.Dimensions {
			return u.layoutSettingsForm(gtx, off != nil)
		})
		st.Pop()
		theme.Frame(gtx, th.Border, fsz, b)
		return layout.Dimensions{Size: fsz}
	}
	if keys || tools {
		// A key or toolbar page, a little apart from the bar.
		form = func(gtx layout.Context) layout.Dimensions {
			sz := gtx.Constraints.Max
			kg := gtx
			kg.Constraints = layout.Exact(image.Pt(max(sz.X-gap, 0), sz.Y))
			st := op.Offset(image.Pt(gap, 0)).Push(gtx.Ops)
			if keys {
				u.layoutKeyPage(kg)
			} else {
				u.layoutMenuPageWithIcons(kg, mp)
			}
			st.Pop()
			return layout.Dimensions{Size: sz}
		}
	}
	p.split.Update(gtx)
	at(0, y, w, h, func(gtx layout.Context) { p.split.Layout(gtx, th, pages, form) })
	// Where the key or toolbar page is in the panel; Layout adds where the
	// panel is.
	page := image.Pt(pad+p.split.BarPos()+gtx.Dp(p.split.Bar)+gap, pad+y)
	u.keyPanel.origin = page
	if tools {
		// The page set them relative to itself.
		mp.origin = mp.origin.Add(page)
		u.toolCmds.origin = u.toolCmds.origin.Add(page)
		u.iconPanel.origin = u.iconPanel.origin.Add(page)
	}
	return layout.Dimensions{Size: size}
}

// scrollFormToFocus scrolls the form of the panel so that the setting with
// the focus is in view (its label too), once after the focus moved; viewH
// is the height of the form's view.
func (u *Window) scrollFormToFocus(viewH int) {
	p := &u.setPanel
	if !p.toFocus {
		return
	}
	p.toFocus = false
	stops := p.focusStops()
	k := p.focusedStop()
	if k <= 0 || k >= len(stops) {
		return // the pages, or none
	}
	r, ok := p.stopY[stops[k]]
	if !ok {
		return
	}
	pos := &p.form.Position
	off := pos.Offset
	if r[1] > off+viewH {
		off = r[1] - viewH
	}
	off = min(off, r[0])
	pos.First, pos.Offset = 0, max(off, 0)
}

// wrapText draws s w wide, padded at the sides as th.Text does, on as many
// lines as it needs and returns its height.
func wrapText(gtx layout.Context, th *theme.Theme, w int, s string, c color.NRGBA) int {
	pad := gtx.Dp(th.Pad)
	lbl := material.Label(th.Theme, th.TextSize, s)
	lbl.Color = c
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(w-2*pad, 1), 1<<20)}
	m := op.Record(gtx.Ops)
	h := lbl.Layout(gtx).Size.Y
	m.Stop() // only measured: a label covers the height it might have
	gtx.Constraints.Max.Y = h
	defer op.Offset(image.Pt(pad, 0)).Push(gtx.Ops).Pop()
	lbl.Layout(gtx)
	return h
}

// layoutHelp draws the help s of a setting at x, y in w (wrapRows) and returns
// its height.
func layoutHelp(gtx layout.Context, th *theme.Theme, x, y, w int, s string) int {
	return wrapRows(gtx, th, x, y, w, s, th.FgDim)
}

// wrapRows draws s at x, y in w, on as many lines as it needs, and returns its
// height: a row for one line, as th.Text in a row, and the height of a line for
// each further one.
func wrapRows(gtx layout.Context, th *theme.Theme, x, y, w int, s string, c color.NRGBA) int {
	m := op.Record(gtx.Ops)
	//i18n:skip only measured
	line := wrapText(gtx, th, w, "x", c)
	m.Stop() // only measured
	row := gtx.Dp(th.RowHeight)
	defer op.Offset(image.Pt(x, y+(row-line)/2)).Push(gtx.Ops).Pop()
	return row - line + wrapText(gtx, th, w, s, c)
}

// warningTitle heads the warning of a setting.
const warningTitle i18n.Msg = "Security risk"

// layoutWarning draws the warning s of a setting as wide as gtx allows: in a
// frame in the color of errors, with an icon and a title, s wrapped below. It
// returns the height.
func layoutWarning(gtx layout.Context, th *theme.Theme, s string) int {
	pad, icon, row := gtx.Dp(th.Pad), gtx.Dp(th.UIIcon), gtx.Dp(th.RowHeight)
	w, x := gtx.Constraints.Max.X, 2*pad+icon
	st := op.Offset(image.Pt(x, pad/2+row)).Push(gtx.Ops)
	h := pad/2 + row + wrapText(gtx, th, w-x, s, th.Fg) + pad
	st.Pop()

	g := gtx
	st = op.Offset(image.Pt(pad, pad/2)).Push(gtx.Ops)
	g.Constraints = layout.Exact(image.Pt(icon, row))
	dwidget.UIIcon(g, th, uiicons.SettingsWarning, th.Error, icon)
	st.Pop()
	st = op.Offset(image.Pt(x, pad/2)).Push(gtx.Ops)
	g.Constraints = layout.Exact(image.Pt(max(w-x, 0), row))
	th.TextWeight(g, i18n.T(warningTitle), text.Start, th.Error, font.Bold)
	st.Pop()
	theme.Frame(gtx, th.Error, image.Pt(w, h), max(gtx.Dp(1), 1))
	return h
}

// layoutSettingsForm draws the settings of the page shown, as wide as the
// constraints, and returns their height.
func (u *Window) layoutSettingsForm(gtx layout.Context, off bool) layout.Dimensions {
	p := &u.setPanel
	th := u.th
	pad := gtx.Dp(th.Pad)
	gap := gtx.Dp(unit.Dp(6))
	at := func(x, y, w, h int, f func(gtx layout.Context)) {
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(max(w, 0), max(h, 0)))
		f(g)
		st.Pop()
	}
	if p.stopY == nil {
		p.stopY = map[event.Tag][2]int{}
	}
	clear(p.stopY)
	fsz := image.Pt(gtx.Constraints.Max.X, 0)
	fy := pad
	{
		lineH := gtx.Dp(th.RowHeight)
		fw := fsz.X - 2*pad
		items := p.formItems()
		if p.searching() && len(items) == 0 {
			at(pad, fy, fw, lineH, func(gtx layout.Context) { th.Text(gtx, i18n.T("No settings match."), text.Start, th.FgDim) })
			fy += lineH
		}
		heading := -1           // the page whose heading was drawn last
		section := i18n.Msg("") // the section whose heading was drawn last
		inlined := -1           // a field drawn in the row of its checkbox
		for n := 0; n < len(items); n++ {
			i := items[n]
			if page := itemPage(i); p.searching() && page != heading {
				// The hits of a page under its name, set apart by a line.
				if heading >= 0 {
					fy += gap
				}
				heading = page
				at(pad, fy, fw, gtx.Dp(th.BarHeight), func(gtx layout.Context) {
					th.TextWeight(gtx, i18n.T(setPageNames[page]), text.Start, th.Accent, font.Bold)
				})
				fy += gtx.Dp(th.BarHeight)
				at(pad, fy, fw, max(gtx.Dp(1), 1), func(gtx layout.Context) { theme.Fill(gtx, th.Border, gtx.Constraints.Max) })
				fy += 2 * gap
			}
			// In a section (not in a search) the settings have no name of
			// their own and all is indented below the checkboxes.
			sec := i18n.Msg("")
			if !p.searching() {
				sec = itemSection(i)
			}
			if sec != "" && sec != section {
				if section != "" || n > 0 && itemPage(items[n-1]) == itemPage(i) {
					fy += gap
				}
				section = sec
				at(pad, fy, fw, gtx.Dp(th.BarHeight), func(gtx layout.Context) {
					th.TextWeight(gtx, i18n.T(sec), text.Start, th.Fg, font.Bold)
				})
				fy += gtx.Dp(th.BarHeight)
				at(pad, fy, fw, max(gtx.Dp(1), 1), func(gtx layout.Context) { theme.Fill(gtx, th.Border, gtx.Constraints.Max) })
				fy += 2 * gap
			}
			if isTreeListItem(i) {
				k := treeListOf(i)
				fy = u.layoutTreeList(gtx, k, off, fy, k == listGroups && !p.searching())
				continue
			}
			if i == backupListItem {
				fy = u.layoutBackupList(gtx, fy)
				continue
			}
			if isActionItem(i) {
				// The buttons of a section that follow each other in a row,
				// below the name and help of the first, indented.
				row := []int{actionOf(i)}
				for n+1 < len(items) && isActionItem(items[n+1]) && itemSection(items[n+1]) == setActions[actionOf(i)].section &&
					itemPage(items[n+1]) == itemPage(i) && setActions[actionOf(items[n+1])].label == "" {
					n++
					row = append(row, actionOf(items[n]))
				}
				fy = u.layoutActionRow(gtx, row, sec != "", fy)
				continue
			}
			if isLinkItem(i) {
				// A button that opens the page, filtered by the search.
				k := linkItemPage(i) - setPageKeyboard
				label, btnH := p.hits.linkLabel(k), gtx.Dp(th.BarHeight)
				w := 3*pad + gtx.Dp(th.UIIcon) + th.TextWidth(gtx, label) + pad
				at(pad, fy, min(w, fw), btnH, func(gtx layout.Context) {
					layoutFormButton(gtx, th, &p.links[k], uiicons.MenuOpen, label, true, p.linkFocused[k])
				})
				p.stopY[&p.links[k].Clickable] = [2]int{fy, fy + btnH}
				fy += btnH + 2*gap
				continue
			}
			if i == inlined {
				continue
			}
			d := settingDefs[i]
			if d.isSwitch() {
				// The checkbox with its label (and a field inline at the
				// right of it), the help and the note below.
				top := fy
				rowH := lineH
				field := -1
				if n+1 < len(items) && items[n+1] >= 0 && settingDefs[items[n+1]].inline && !p.searching() {
					field, inlined = items[n+1], items[n+1]
					rowH = max(lineH, gtx.Dp(th.BarHeight))
				}
				st := op.Offset(image.Pt(pad, fy+(rowH-lineH)/2)).Push(gtx.Ops)
				g := gtx
				g.Constraints = layout.Exact(image.Pt(max(fw, 0), lineH))
				dims := p.checks[i].Layout(g, th, i18n.T(d.label), d.greyIn(u, off))
				st.Pop()
				if field >= 0 {
					x := pad + dims.Size.X + 2*pad
					fy = u.layoutSetField(gtx, field, x, fy, max(fw-x+pad, 0), rowH)
					p.stopY[p.fields[field].edit.Tag()] = [2]int{top, fy}
				} else {
					fy += lineH
				}
				fy += layoutHelp(gtx, th, pad+lineH, fy, fw-lineH, i18n.T(d.help))
				if d.warning != "" {
					fy += gap / 2
					at(pad+lineH, fy, fw-lineH, 0, func(gtx layout.Context) { fy += layoutWarning(gtx, th, i18n.T(d.warning)) })
					fy += gap / 2
				}
				if d.note != nil {
					note, bad := d.note(u)
					fg := th.Fg
					if bad {
						fg = th.Error
					}
					at(pad+lineH, fy, fw-lineH, lineH, func(gtx layout.Context) { th.Text(gtx, note, text.Start, fg) })
					fy += lineH
				}
				p.stopY[p.checks[i].Tag()] = [2]int{top, fy}
				if n+1 < len(items) && isActionItem(items[n+1]) && itemSection(items[n+1]) == sec && sec != "" {
					fy += gap // the buttons of the section belong to it
				} else {
					fy += 2 * gap
				}
				continue
			}
			top := fy
			ind := 0
			if sec != "" {
				ind = lineH
			} else {
				at(pad, fy, fw, lineH, func(gtx layout.Context) { th.TextWeight(gtx, i18n.T(d.label), text.Start, th.Fg, font.Bold) })
				fy += lineH
			}
			fy += layoutHelp(gtx, th, pad+ind, fy, fw-ind, i18n.T(d.help))
			if d.field {
				// Indented like the lists; the hint below in red.
				f := &p.fields[i]
				w := gtx.Dp(unit.Dp(180))
				if d.dir {
					w = gtx.Dp(unit.Dp(480))
				}
				fy = u.layoutSetField(gtx, i, pad+lineH, fy, min(w, max(fw-lineH, 0)), gtx.Dp(th.BarHeight))
				if d.note != nil {
					note, bad := d.note(u)
					fg := th.Fg
					if bad {
						fg = th.Error
					}
					at(pad+lineH, fy, fw-lineH, lineH, func(gtx layout.Context) { th.Text(gtx, note, text.Start, fg) })
					fy += lineH
				}
				p.stopY[f.edit.Tag()] = [2]int{top, fy}
				fy += 2 * gap
				continue
			}
			if d.list {
				// Indented like the tree groups.
				l := &p.lists[i]
				l.init(d.column) // the first frame draws before the events
				_, labels := d.choices(&u.settings)
				lh := setListHeight(gtx, th)
				at(pad+lineH, fy, min(gtx.Dp(unit.Dp(480)), max(fw-lineH, 0)), lh, func(gtx layout.Context) {
					l.layout(gtx, th, labels, off)
				})
				fy += lh
				for _, t := range l.tags() {
					p.stopY[t] = [2]int{top, fy}
				}
				fy += 2 * gap
				continue
			}
			x := pad + ind
			if d.across && d.column != "" {
				// The options side by side, behind column.
				column := i18n.T(d.column)
				cw := th.TextWidth(gtx, column) + pad
				at(x, fy, cw, lineH, func(gtx layout.Context) { th.Text(gtx, column, text.Start, th.Fg) })
				x += cw
			}
			st := op.Offset(image.Pt(x, fy)).Push(gtx.Ops)
			g := gtx
			_, labels := d.choices(&u.settings)
			h := len(labels) * lineH
			if d.across {
				h = lineH
			}
			g.Constraints = layout.Exact(image.Pt(max(fw-x+pad, 0), h))
			dims := p.groups[i].Layout(g, th, labels, d.isOff(&u.settings, off))
			st.Pop()
			fy += dims.Size.Y
			p.stopY[p.groups[i].Tag()] = [2]int{top, fy}
			if n+1 < len(items) && isActionItem(items[n+1]) && itemSection(items[n+1]) == sec && sec != "" {
				fy += gap
			} else {
				fy += 2 * gap
			}
		}
	}
	return layout.Dimensions{Size: image.Pt(fsz.X, fy+pad)}
}

// layoutTreeList draws list k of the form (the tree groups or the user
// folders) at y, as wide as the constraints, and returns the y below it;
// line sets it apart from the settings above.
func (u *Window) layoutTreeList(gtx layout.Context, k int, off bool, y int, line bool) int {
	list, up, down := u.setPanel.treeList(k)
	_, label, help := treeListText(k)
	p := &u.setPanel
	th := u.th
	pad := gtx.Dp(th.Pad)
	gap := gtx.Dp(unit.Dp(6))
	lineH := gtx.Dp(th.RowHeight)
	fw := gtx.Constraints.Max.X - 2*pad
	at := func(x, y, w, h int, f func(gtx layout.Context)) {
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(max(w, 0), max(h, 0)))
		f(g)
		st.Pop()
	}
	if line {
		// A line sets the groups apart from the switches above.
		at(pad, y-gap, fw, max(gtx.Dp(1), 1), func(gtx layout.Context) { theme.Fill(gtx, th.Border, gtx.Constraints.Max) })
		y += gap
	}
	top := y
	at(pad, y, fw, lineH, func(gtx layout.Context) { th.TextWeight(gtx, i18n.T(label), text.Start, th.Fg, font.Bold) })
	y += lineH
	y += layoutHelp(gtx, th, pad, y, fw, i18n.T(help)) + gap
	labels, icons, shown := u.treeListRows(k)
	btnW := treeGroupButtonWidth(gtx, th)
	// Indented like the labels of the switches above.
	listX := pad + lineH
	listW := min(gtx.Dp(unit.Dp(260)), max(fw-lineH-btnW-2*gap, 0))
	listH := len(labels)*dwidget.CheckListRowHeight(gtx, th) + 2*max(gtx.Dp(1), 1)
	at(listX, y, listW, listH, func(gtx layout.Context) {
		list.Layout(gtx, th, labels, icons, shown, off)
	})
	cur, n := list.Cursor, len(labels)
	btnH := gtx.Dp(th.BarHeight)
	for k, b := range []struct {
		btn   *dwidget.Button
		icon  string
		label string
		on    bool
	}{
		{up, uiicons.MenuMoveUp, i18n.T("Move up"), cur > 0},
		{down, uiicons.MenuMoveDown, i18n.T("Move down"), cur < n-1},
	} {
		at(listX+listW+2*gap, y+k*(btnH+gap), btnW, btnH, func(gtx layout.Context) {
			layoutFormButton(gtx, th, b.btn, b.icon, b.label, b.on && !off, false)
		})
	}
	y += max(listH, 2*btnH+gap)
	p.stopY[list.Tag()] = [2]int{top, y}
	return y + 2*gap
}

// treeGroupButtonWidth is the width of the buttons that move a tree group:
// icon and the longer label with padding.
func treeGroupButtonWidth(gtx layout.Context, th *theme.Theme) int {
	pad := gtx.Dp(th.Pad)
	return 3*pad + gtx.Dp(th.UIIcon) + max(th.TextWidth(gtx, i18n.T("Move up")), th.TextWidth(gtx, i18n.T("Move down"))) + pad
}

// layoutFormButton draws a framed button of a form with an icon and a
// label in the exact constraints; disabled, it is greyed and shows no
// hover. A button with the focus has the frame of the cursor.
func layoutFormButton(gtx layout.Context, th *theme.Theme, btn *dwidget.Button, icon, label string, on, focused bool) {
	btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		sz := gtx.Constraints.Max
		fg := th.Fg
		if !on {
			fg = th.FgOff
		}
		hot, pressed := btn.Look(on)
		theme.Fill(gtx, theme.ButtonBg(th, th.Bar, hot, pressed), sz)
		frame := th.Border
		if focused {
			frame = th.Cursor
		}
		theme.Frame(gtx, frame, sz, max(gtx.Dp(1), 1))
		pad, px := gtx.Dp(th.Pad), gtx.Dp(th.UIIcon)
		ig := gtx
		ig.Constraints = layout.Exact(image.Pt(px, sz.Y))
		st := op.Offset(image.Pt(pad, 0)).Push(gtx.Ops)
		dwidget.UIIcon(ig, th, icon, fg, px)
		st.Pop()
		lg := gtx
		lg.Constraints = layout.Exact(image.Pt(max(sz.X-2*pad-px-pad, 0), sz.Y))
		st = op.Offset(image.Pt(2*pad+px, 0)).Push(gtx.Ops)
		th.Text(lg, label, text.Start, fg)
		st.Pop()
		if on {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		return layout.Dimensions{Size: sz}
	})
}

// formAt draws f at x, y in a box w by h of the form.
func formAt(gtx layout.Context, x, y, w, h int, f func(gtx layout.Context)) {
	st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(max(w, 0), max(h, 0)))
	f(g)
	st.Pop()
}

// layoutSetField draws the field of setting i at x, y, w wide (at most
// 180 dp) and centred in a row rowH high, the hint in red below the row,
// indented like the help; it returns the y below.
func (u *Window) layoutSetField(gtx layout.Context, i, x, y, w, rowH int) int {
	p, th := &u.setPanel, u.th
	pad, lineH := gtx.Dp(th.Pad), gtx.Dp(th.RowHeight)
	f := &p.fields[i]
	f.init(settingDefs[i], &u.settings) // the first frame draws before the events
	fh := gtx.Dp(th.BarHeight)
	if !settingDefs[i].dir {
		w = min(w, gtx.Dp(unit.Dp(180)))
	}
	formAt(gtx, x, y+(rowH-fh)/2, w, fh, func(gtx layout.Context) {
		f.edit.Layout(gtx, th, "")
	})
	if settingDefs[i].dir {
		u.layoutSetDirs(gtx, i, x, y+(rowH-fh)/2+fh, w) // over what follows
	}
	y += rowH
	if f.hint != nil {
		y += gtx.Dp(unit.Dp(3))
		fw := gtx.Constraints.Max.X - 2*pad
		formAt(gtx, pad+lineH, y, fw-lineH, lineH, func(gtx layout.Context) { th.Text(gtx, i18n.ErrText(f.hint), text.Start, th.Error) })
		y += lineH
	}
	return y
}

// layoutActionRow draws buttons row of setActions side by side at y,
// indented, below the name and help of the first: in a section without the
// name, in a search with the name of the section if the button has none.
// It returns the y below.
func (u *Window) layoutActionRow(gtx layout.Context, row []int, inSection bool, y int) int {
	p, th := &u.setPanel, u.th
	pad, gap := gtx.Dp(th.Pad), gtx.Dp(unit.Dp(6))
	lineH, btnH := gtx.Dp(th.RowHeight), gtx.Dp(th.BarHeight)
	fw := gtx.Constraints.Max.X - 2*pad
	top := y
	a := setActions[row[0]]
	ind := 0
	if inSection {
		ind = lineH
	} else if label := cmp.Or(a.label, a.section); label != "" {
		formAt(gtx, pad, y, fw, lineH, func(gtx layout.Context) { th.TextWeight(gtx, i18n.T(label), text.Start, th.Fg, font.Bold) })
		y += lineH
	}
	if a.help != "" {
		y += layoutHelp(gtx, th, pad+ind, y, fw-ind, i18n.T(a.help))
	}
	p.actionNote[row[0]] = ""
	if a.note != nil {
		s, bad := a.note(u)
		c := th.FgDim
		if bad {
			c = th.Error
		}
		if s != "" {
			formAt(gtx, pad+ind, y, fw-ind, lineH, func(gtx layout.Context) { th.Text(gtx, s, text.Start, c) })
			y += lineH
			p.actionNote[row[0]] = s
		}
	}
	x := pad + lineH
	for _, k := range row {
		b := setActions[k]
		label := i18n.T(b.button)
		if b.buttonFor != nil {
			label = b.buttonFor(u)
		}
		w := min(3*pad+gtx.Dp(th.UIIcon)+th.TextWidth(gtx, label)+pad, max(pad+fw-x, 0))
		formAt(gtx, x, y, w, btnH, func(gtx layout.Context) {
			layoutFormButton(gtx, th, &p.actions[k], b.icon, label, !p.actionOff[k], p.actionFocused[k])
		})
		p.stopY[&p.actions[k].Clickable] = [2]int{top, y + btnH}
		p.actionX[k] = x
		x += w + pad
	}
	return y + btnH + 2*gap
}
