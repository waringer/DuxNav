package ui

import (
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
)

// Positions of the default columns (see columnDefs); only Name is fixed.
const (
	colName = iota
	colSize
	colType
	colModified
	colAttr
)

// tabView is the UI state of one tab (one lister).
type tabView struct {
	list          *widget.ColumnList
	groups        shownGroups // of list (syncGroups)
	crumb         widget.Breadcrumb
	pattern       widget.InputBar
	filter        widget.FilterField // quick filter (Rj)
	patternSelect bool               // pattern bar selects (true) or deselects
	cmdBar        widget.InputBar    // command bar (Ctrl+Shift+P)
	cmdLine       string             // submitted in the command bar
	cmdPending    bool               // cmdLine runs at the next frame
	cmdRun        *cmdRun            // line of the open command bar that ran last, nil: none
	cmdSug        pathSuggest        // path suggestions of the command bar
	cmdQuery      cmdQuery           // what the command bar asked last
	promptBar     widget.InputBar    // asks for a {prompt:…} (u.prompt)
	promptText    string             // submitted in the prompt bar
	promptPending bool               // promptText is used at the next frame
	sug           pathSuggest        // path editor suggestions
	listFocused   bool
	renaming      string // entry in the rename editor
	// Type-ahead "jump": the typed prefix and when it was last typed; it
	// is gone after typeAheadTimeout (jumpPrefix).
	jump   string
	jumpAt time.Time
	// In a virtual location list shows the columns shared there
	// (sharedView); the tab's own wait in ownCols.
	shared    *sharedView
	ownCols   []widget.Column
	sharedGen int           // generation of the shared columns list shows
	adv       advPanel      // the panel "Filter" (Filter PANEL)
	search    searchPanel   // the panel "Search" (Search PANEL); at most one of both is open
	missing   missingNotice // shown instead of the list (Lister.Missing)
	banner    filterBanner  // "Filter active" above the list of search results
	loading   loadingState  // the indicator while the lister loads (F1g)
	ask       tabQuestion   // a question over this tab only (U3b)
	waiting   []*waitingCmd // commands of the tab checking in the background, oldest first
}

// typeAheadTimeout is how long a typed jump prefix lasts, as in Explorer.
const typeAheadTimeout = time.Second

// jumpPrefix returns the typed jump prefix, empty once it timed out.
func (tv *tabView) jumpPrefix(now time.Time) string {
	if tv.jump == "" || now.Sub(tv.jumpAt) >= typeAheadTimeout {
		return ""
	}
	return tv.jump
}

func newTabView() *tabView {
	tv := &tabView{list: widget.NewColumnList(defaultColumns())}
	tv.list.Band = true
	tv.list.TextTips = true
	tv.list.FixedCols = 1 // Name stays first
	tv.sug.show = tv.crumb.Field().SetSuggestions
	tv.sug.active = func() bool { return tv.crumb.Editing }
	tv.cmdSug.show = tv.showCmdPaths
	tv.cmdSug.active = func() bool {
		line, caret := tv.cmdBar.Line()
		return tv.cmdBar.Open && tv.cmdBar.Seq() == tv.cmdQuery.seq && line == tv.cmdQuery.line && caret == tv.cmdQuery.caret
	}
	return tv
}

// paneView is the UI state of one side of the window.
type paneView struct {
	nav  widget.NavBar
	tabs widget.TabBar
	tag  int                 // pass-through pointer area over the whole pane
	jobs widget.StatusButton // jobs text in the status bar
	// filterBtn is the advanced filter in the status bar, a button with
	// its menu (filterMenu), at filterRect in the pane (empty without
	// filter).
	filterBtn  widget.StatusButton
	filterRect image.Rectangle
	filterOpen bool // the button was clicked: open the menu (filterMenus)
	// skippedBtn is "N folders skipped" of a search in the status bar; a
	// click lists them.
	skippedBtn widget.StatusButton
	advTop     int              // top of the panel "Filter" or "Search" in the pane (tests)
	drop       *widget.Dropdown // breadcrumb separator clicked in the last frame
	// dropOpen is the separator whose menu is menu dropGen, filterGen that
	// of the filter menu (menuOpenFrom; 0: none): drawn pressed while open.
	dropOpen  widget.Dropdown
	dropGen   int
	filterGen int
	// extra is a press of mouse button 4 or 5 on the pane that no target
	// has taken yet; at the end of the layout it goes to the lister.
	extra *extraPress

	// Geometry of the last layout, relative to the pane (drop targets).
	listRect, tabsRect, crumbRect, navRect image.Rectangle
	size                                   image.Point
}

// paneParts bundles what the per-pane functions work on.
type paneParts struct {
	idx int
	l   *app.Lister
	tv  *tabView
	pv  *paneView
}

func (u *Window) pane(i int) paneParts {
	l := u.ws.Panes[i].Lister()
	return paneParts{idx: i, l: l, tv: u.view(l), pv: &u.panes[i]}
}

// view returns the UI state of lister l, creating it on first use.
func (u *Window) view(l *app.Lister) *tabView {
	tv, ok := u.views[l]
	if !ok {
		tv = newTabView()
		// A timer, not InvalidateCmd{At}: that one replays input events.
		tv.list.Wake = func(d time.Duration) { time.AfterFunc(d, u.invalidate) }
		u.views[l] = tv
	}
	return tv
}

// extraPress is a press of the mouse button 4 or 5.
type extraPress struct {
	click string // Button4, Button5
	mods  key.Modifiers
}

// extraClick names the mouse button 4 or 5 in b as a click.
func extraClick(b pointer.Buttons) string {
	if b.Contain(pointer.ButtonQuaternary) {
		return "Button4"
	}
	return "Button5"
}

// extraOn runs the mouse button 4 or 5 on a target in pane p: if it is
// bound there, the lister does not get it.
func (u *Window) extraOn(gtx layout.Context, p paneParts, x cmdTarget, target string, b pointer.Buttons, mods key.Modifiers) {
	if u.mouseRun(gtx, x, target, extraClick(b), mods) {
		p.pv.extra = nil
	}
}

// flushExtra gives a press of the mouse button 4 or 5 that no target in
// pane p has taken to the lister (by default Go BACK, Go FORWARD).
func (u *Window) flushExtra(gtx layout.Context, p paneParts) {
	if e := p.pv.extra; e != nil {
		p.pv.extra = nil
		u.mouseRun(gtx, cmdTarget{p: p}, "Lister", e.click, e.mods)
	}
}

// panePointer activates a pane when it is clicked and notes the mouse
// buttons 4/5 for it: the target under the pointer may take them in the
// layout, else they go to the lister (flushExtra).
func (u *Window) panePointer(gtx layout.Context, p paneParts) {
	u.flushExtra(gtx, p) // one the last layout did not see
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &p.pv.tag, Kinds: pointer.Press})
		if !ok {
			return
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		u.activateByClick(gtx, p)
		if b := pe.Buttons & (pointer.ButtonQuaternary | pointer.ButtonQuinary); b != 0 {
			p.pv.extra = &extraPress{extraClick(b), pe.Modifiers}
		}
	}
}

// activate makes pane i the active pane and gives its list the focus.
func (u *Window) activate(i int) {
	if u.ws.Active == i || !u.ws.Visible(i) {
		return
	}
	u.ws.SetActive(i)
	u.focusList = true
}

// activateByClick is activate for a press in pane p: the list gets the
// focus at once, in this frame, so that a field of the pane that takes it
// with the same press (panels "Search" and "Filter", the filter field)
// keeps it; a request for the next frame (focusList) would take it back.
// The list's key filters are polled in every frame (handleListKeys), so
// the router knows its tag. A menu, a dialog or the question of the tab
// keep the focus as with activate.
func (u *Window) activateByClick(gtx layout.Context, p paneParts) {
	if u.ws.Active == p.idx || !u.ws.Visible(p.idx) {
		return
	}
	if u.menu.IsOpen() || u.dlg.IsOpen() || p.tv.ask.dlg.IsOpen() || u.panelShown() {
		u.activate(p.idx)
		return
	}
	u.ws.SetActive(p.idx)
	gtx.Execute(key.FocusCmd{Tag: p.tv.list.Tag()})
	u.invalidate() // the FocusEvent
}

// listEvents processes clicks on the rows and headers of a pane's list.
func (u *Window) listEvents(gtx layout.Context, p paneParts) {
	l := p.l
	p.tv.list.NameOnly = !u.settings.Lister.FullRow()
	p.tv.list.SecondaryNameOnly = u.settings.Lister.RowRightClick == app.RightClickName
	p.tv.list.ModActivate = true  // Ctrl+DoubleClick etc. may be bound
	p.tv.list.ExtraButtons = true // and the mouse buttons 4/5
	p.tv.list.FreeActivate = true // and a double click on the free area
	for _, ev := range p.tv.list.Update(gtx, l.Len()) {
		ctrl, shift := ev.Mods.Contain(key.ModShortcut), ev.Mods.Contain(key.ModShift)
		switch ev.Kind {
		case widget.RowClicked:
			switch {
			case ev.Extra != 0 && ev.Index < 0:
				u.extraOn(gtx, p, cmdTarget{p: p, free: true}, "ListBackground", ev.Extra, ev.Mods)
			case ev.Extra != 0:
				u.extraOn(gtx, p, entryTarget(p, ev.Index), "ListEntry", ev.Extra, ev.Mods)
			case ev.Middle && ev.Index < 0:
				u.mouseRun(gtx, cmdTarget{p: p, free: true}, "ListBackground", "MiddleClick", ev.Mods)
			case ev.Middle:
				u.mouseRun(gtx, entryTarget(p, ev.Index), "ListEntry", "MiddleClick", ev.Mods)
			case ev.Index < 0:
				if !ctrl && !shift {
					l.ClearSelection()
				}
				if ev.Secondary { // by default the folder's menu
					u.mouseRun(gtx, cmdTarget{p: p, free: true}, "ListBackground", "RightClick", ev.Mods)
				}
			case ev.Secondary:
				l.RightClick(ev.Index) // the selection first, as for a click
				u.mouseRun(gtx, entryTarget(p, ev.Index), "ListEntry", "RightClick", ev.Mods)
			default:
				l.Click(ev.Index, ctrl, shift)
			}
		case widget.GroupClicked:
			u.groupClicked(p, ev.Text, ev.Secondary)
		case widget.RowDragged:
			u.dragRow(l, ev.Index, ev.Secondary)
		case widget.BandChanged:
			if !l.Banding() {
				l.BeginBand(ctrl, shift)
			}
			setBand(l, ev)
		case widget.BandEnded:
			if !l.Banding() {
				l.BeginBand(ctrl, shift)
			}
			setBand(l, ev)
			l.EndBand(ev.Index, ev.To)
		case widget.ZoomWheel:
			arg := viewSmaller
			if ev.To > 0 {
				arg = viewLarger
			}
			u.runReported(gtx, cmdTarget{p: p, via: viaMouse}, "Set VIEW="+arg)
		case widget.RowActivated:
			if ev.Index < 0 { // the free area (FreeActivate)
				u.mouseRun(gtx, cmdTarget{p: p, free: true}, "ListBackground", "DoubleClick", ev.Mods)
			} else if ev.Index < l.Len() {
				u.mouseRun(gtx, entryTarget(p, ev.Index), "ListEntry", "DoubleClick", ev.Mods)
			}
		case widget.SortClicked:
			if ev.Index >= 0 && ev.Index < len(p.tv.list.Columns) {
				if d, ok := colDefOf(p.tv.list.Columns[ev.Index].ID); ok && !d.NoSort {
					if ev.Mods.Contain(key.ModShift) {
						u.runReported(gtx, cmdTarget{p: p, via: viaMouse}, "Set THEN="+sortNames[d.Sort])
					} else {
						l.SetSort(d.Sort)
					}
				}
			}
		case widget.HeaderMenu:
			u.columnMenu(p, ev.Index)
		case widget.RowRenamed:
			u.finishRename(p, ev.Text, ev.Move)
		case widget.RowSlowClick:
			u.slowClickRename(p, ev.Index)
		}
	}
}

// entryTarget is the context of a command on row i of the list of p: that
// entry, even if the cursor is elsewhere. A busy entry (app.Lister.Busy)
// gives no items: the commands on files have nothing to work on.
func entryTarget(p paneParts, i int) cmdTarget {
	e := p.l.Entry(i)
	items := []string{}
	if !p.l.Busy(i) {
		items = append(items, p.l.Join(e.Name))
	}
	return cmdTarget{p: p, items: items, entry: e.Name}
}

// slowClickRename starts renaming after a slow double click on the name of
// row i, if it is still the only selected entry under the cursor and nothing
// else (menu, dialog, another editor) has the user's attention.
func (u *Window) slowClickRename(p paneParts, i int) {
	l := p.l
	if i < 0 || i >= l.Len() || l.Busy(i) || u.ws.Active != p.idx || p.tv.list.Renaming() || p.tv.list.Banding() || u.menu.IsOpen() || u.dlg.IsOpen() || p.tv.ask.dlg.IsOpen() {
		return
	}
	if cur, ok := l.CursorEntry(); !ok || cur.Name != l.Entry(i).Name || !l.IsSelected(i) || l.SelectedUpTo(2) != 1 {
		return
	}
	u.startRename(p, i)
}

// layoutPane draws one pane: marker, navigation, list, bars and status.
func (u *Window) layoutPane(gtx layout.Context, i int) layout.Dimensions {
	p := u.pane(i)
	l, tv, th := p.l, p.tv, u.th
	active := i == u.ws.Active
	tv.list.Mode = listMode(l.View)
	tv.syncGroups(l)
	tv.list.SlowWindow = u.slowWindow()
	// Where the line of the cursor was drawn last: the history keeps it.
	l.CursorTop, l.HasCursorTop = tv.list.ItemTop(l.Cursor)
	u.syncBinColumns(l, tv)
	u.listEvents(gtx, p)
	u.filterEvents(gtx, p)
	u.filterBannerEvents(gtx, p)
	u.followRename(p)
	tv.syncGroups(l) // the events may have changed them
	editing, patternOpen, cmdOpen, promptOpen, advOpen := tv.crumb.Editing, tv.pattern.Open, tv.cmdBar.Open, tv.promptBar.Open, tv.adv.open || tv.search.open
	if l.ScrollTo >= 0 {
		if l.Anchored {
			tv.list.AnchorItem(l.ScrollTo, l.ScrollAnchor) // Back: as it was
		} else {
			tv.list.EnsureVisible(l.ScrollTo)
		}
		l.ScrollTo, l.Anchored = -1, false
	}
	tv.list.Sorts = sortMarks(tv.list.Columns, l.Sort, tv.list.Sorts[:0])

	theme.Fill(gtx, th.Bg, gtx.Constraints.Max)
	line := func(c color.NRGBA, h int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(gtx.Constraints.Max.X, h)
			theme.Fill(gtx, c, size)
			return layout.Dimensions{Size: size}
		}
	}
	marker := th.Bar
	if active && u.ws.Both() {
		marker = th.Accent
	}
	// Heights of the parts, for the drop targets.
	var topH, bannerH, listH, advH, patH, cmdH, promptH, filtH, tabsH int
	measure := func(h *int, w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			d := w(gtx)
			*h = d.Size.Y
			return d
		}
	}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(line(marker, gtx.Dp(markerHeight))),
		layout.Rigid(measure(&topH, func(gtx layout.Context) layout.Dimensions { return u.layoutTopBar(gtx, p) })),
		layout.Rigid(line(th.Border, 1)),
		layout.Rigid(measure(&bannerH, func(gtx layout.Context) layout.Dimensions { return u.layoutFilterBanner(gtx, p) })),
		layout.Flexed(1, measure(&listH, func(gtx layout.Context) layout.Dimensions {
			cursor := l.Cursor
			if l.Len() == 0 {
				cursor = -1
			}
			// Again: Ctrl+wheel (listEvents above) may have switched the
			// view in this frame; else it showed only with the next event.
			tv.list.Mode = listMode(l.View)
			tv.syncGroups(l)
			defer u.layoutLoading(gtx, p) // over the list and the notice
			defer u.layoutMissing(gtx, p) // over the list
			dims := tv.list.Layout(gtx, th, widget.Rows{
				N:             l.Len(),
				Cursor:        cursor,
				Focused:       tv.listFocused,
				Inactive:      !active,
				NoTips:        u.tipsBlocked(p),
				Selected:      l.IsSelected,
				Content:       l.Content,
				MarkBlanks:    u.settings.Lister.MarksBlanks(),
				MarkExt:       u.settings.Lister.MarksExtBlanks(),
				Cell:          func(i, j int) widget.Cell { return u.cell(l, tv.list.Columns, i, j) },
				Icon:          func(i, px int) widget.Icon { return u.rowIcon(l, i, px) },
				IconSize:      rowIconSize(l.View),
				IconHeight:    func(i, px int) int { return u.rowIconHeight(l, i, px) },
				IconHeightVer: u.thumbHeightVer(),
			})
			l.Place.Row, _ = tv.list.VisibleRows()
			l.Place.Top, l.Place.OK = tv.list.ItemTop(l.Place.Row)
			return dims
		})),
		layout.Rigid(measure(&advH, func(gtx layout.Context) layout.Dimensions {
			if tv.search.open {
				return u.layoutSearchPanel(gtx, p)
			}
			return u.layoutAdvPanel(gtx, p)
		})),
		layout.Rigid(measure(&patH, func(gtx layout.Context) layout.Dimensions { return u.layoutPatternBar(gtx, p) })),
		layout.Rigid(measure(&cmdH, func(gtx layout.Context) layout.Dimensions { return u.layoutCommandBar(gtx, p) })),
		layout.Rigid(measure(&promptH, func(gtx layout.Context) layout.Dimensions { return u.layoutPromptBar(gtx, p) })),
		layout.Rigid(measure(&filtH, func(gtx layout.Context) layout.Dimensions { return u.layoutFilterBar(gtx, l, tv) })),
		layout.Rigid(measure(&tabsH, func(gtx layout.Context) layout.Dimensions { return u.layoutTabBar(gtx, p, active) })),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if widget.StatusClicked(gtx, &p.pv.jobs) {
				u.runReported(gtx, cmdTarget{p: p, via: viaMouse}, "Jobs")
			}
			if widget.StatusClicked(gtx, &p.pv.filterBtn) {
				p.pv.filterOpen = true // opened next frame, when the pane origins are known
				gtx.Execute(op.InvalidateCmd{})
			}
			if widget.StatusClicked(gtx, &p.pv.skippedBtn) {
				u.showSkipped(l)
			}
			s := u.status(l)
			s.Jobs, s.JobsTag = u.jobs.summary, &p.pv.jobs
			if n, _ := l.SearchSkipped(); n > 0 {
				s.Items = append(s.Items, widget.StatusItem{Text: skippedText(n, l.SearchSkippedFiles()), Color: th.Accent, Tag: &p.pv.skippedBtn})
			}
			p.pv.filterRect = image.Rectangle{}
			if f := l.AdvFilter(); !f.Empty() {
				s.Items = append([]widget.StatusItem{{
					Text:  u.filterStatus(f),
					Short: i18n.T("Filter ▾"), // a narrow window
					Color: th.Accent,
					Tag:   &p.pv.filterBtn,
					Open:  u.menuOpenFrom(p.pv.filterGen),
				}}, s.Items...)
				p.pv.filterRect = widget.StatusItemRects(gtx, th, s)[0]
			}
			return widget.LayoutStatus(gtx, th, s)
		}),
	)
	l.AutoSizes(tv.list.VisibleRows())
	crumbX := p.pv.nav.Width(gtx, th)
	p.pv.crumbRect = image.Rect(crumbX, gtx.Dp(markerHeight), dims.Size.X, gtx.Dp(markerHeight)+topH)
	p.pv.navRect = image.Rect(0, gtx.Dp(markerHeight), crumbX, gtx.Dp(markerHeight)+topH)
	listTop := gtx.Dp(markerHeight) + topH + 1 + bannerH
	p.pv.listRect = image.Rect(0, listTop, dims.Size.X, listTop+listH)
	p.pv.advTop = listTop + listH
	tabsTop := listTop + listH + advH + patH + cmdH + promptH + filtH
	p.pv.tabsRect = image.Rect(0, tabsTop, dims.Size.X, tabsTop+tabsH)
	if !p.pv.filterRect.Empty() {
		p.pv.filterRect = p.pv.filterRect.Add(image.Pt(0, tabsTop+tabsH)) // the status bar follows the tabs
	}
	p.pv.size = dims.Size
	// A question of the tab covers it from the path bar to the tab bar.
	u.layoutTabQuestion(gtx, p, image.Rect(0, gtx.Dp(markerHeight), dims.Size.X, tabsTop))
	// Editors close during layout (Enter, Esc, focus loss): give the focus
	// back to the list in the next frame.
	if active && ((editing && !tv.crumb.Editing) || (patternOpen && !tv.pattern.Open) || (cmdOpen && !tv.cmdBar.Open) || (promptOpen && !tv.promptBar.Open) || (advOpen && !tv.adv.open && !tv.search.open)) {
		u.focusList = true
		gtx.Execute(op.InvalidateCmd{})
	}

	// Pass-through area: activates the pane on any click without taking
	// the events from the widgets inside.
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &p.pv.tag)
	pass.Pop()
	area.Pop()
	u.flushExtra(gtx, p)
	return dims
}

// markerHeight is the line above each pane that marks the active one.
const markerHeight = 2

func (u *Window) layoutTopBar(gtx layout.Context, p paneParts) layout.Dimensions {
	l := p.l
	h := gtx.Dp(u.th.BarHeight)
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			x := cmdTarget{p: p}
			for _, c := range p.pv.nav.OtherClicks(gtx) {
				switch {
				case c.Button == pointer.ButtonSecondary:
					u.mouseRun(gtx, x, navTargets[c.Action], "RightClick", c.Mods)
				case c.Button == pointer.ButtonQuaternary || c.Button == pointer.ButtonQuinary:
					u.extraOn(gtx, p, x, navTargets[c.Action], c.Button, c.Mods)
				default:
					u.mouseRun(gtx, x, navTargets[c.Action], "MiddleClick", c.Mods)
				}
			}
			p.pv.nav.Favorite = u.favorites.Index(l.Path) >= 0
			p.pv.nav.FavoriteToggle = gestureOf(u.keys.mouse, "Favorites", "Favorite TOGGLE")
			p.pv.nav.BackMenu = gestureOf(u.keys.mouse, "Back", "Go BACK MENU")
			p.pv.nav.ForwardMenu = gestureOf(u.keys.mouse, "Forward", "Go FORWARD MENU")
			p.pv.nav.Wake = u.wakeAfter
			c, ok := p.pv.nav.Layout(gtx, u.th, func(a widget.NavAction) bool {
				// Greyed when the plain click has nothing to do.
				line := mouseLine(u.keys.mouse, navTargets[a], "Click", 0)
				return line != "" && !u.commandDisabled(x, line)
			})
			if ok {
				u.mouseRun(gtx, x, navTargets[c.Action], "Click", c.Mods)
			}
			return layout.Dimensions{Size: image.Pt(p.pv.nav.Width(gtx, u.th), h)}
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			p.tv.crumb.NoSubdirs = !l.Loading && l.Dirs == 0 && l.Path != app.ThisPC || app.IsVirtual(l.Path)
			p.tv.crumb.Icon = u.locationIcon(l.Path)
			p.tv.crumb.Virtual = app.VirtualName
			p.tv.crumb.EditPath = searchEditPath
			p.tv.crumb.Open = nil
			if u.menuOpenFrom(p.pv.dropGen) {
				p.tv.crumb.Open = &p.pv.dropOpen
			}
			x := cmdTarget{p: p, via: viaMouse}
			typed := p.tv.crumb.Editing
			if typed {
				x.via = viaKey // Enter
			}
			if target, ok := p.tv.crumb.Layout(gtx, u.th, l.Path); ok {
				if !typed { // a click means the folder of the segment itself
					u.runReported(gtx, x, goLine(target))
				} else if path, err := goPath(l.Path, target); err != nil {
					// Checked here first: what was typed is no command line
					// that failed.
					u.tabError(l, i18n.T("Cannot open"), i18n.ErrText(err))
				} else {
					u.runReported(gtx, x, goLine(path))
				}
			}
			if q, ok := p.tv.crumb.Query(); ok {
				p.tv.sug.base = folderOf(l.Path)
				u.suggest(&p.tv.sug, q, l.Visibility())
			} else if !p.tv.crumb.Editing && p.tv.sug.cache.dir != "" {
				p.tv.sug.reset() // list again in the next edit
			}
			if d, ok := p.tv.crumb.Dragged(); ok {
				u.dragPath(d.Path, d.Right)
			}
			if path, ok := p.tv.crumb.Menu(); ok {
				u.crumbContextMenu(p, path, u.pointer)
			}
			if d, ok := p.tv.crumb.Dropdown(); ok {
				p.pv.drop = &d // opened next frame, when the pane origins are known
				gtx.Execute(op.InvalidateCmd{})
			}
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
		}),
	)
}

// patternLabel is the label of the bar for a pattern, which selects or
// deselects.
func (tv *tabView) patternLabel() string {
	if tv.patternSelect {
		return i18n.T("Select:")
	}
	return i18n.T("Deselect:")
}

// layoutPatternBar draws the bar "Select:" of pane p and runs what is
// submitted; a pattern that is not valid shows why, and the bar stays.
func (u *Window) layoutPatternBar(gtx layout.Context, p paneParts) layout.Dimensions {
	tv := p.tv
	if !tv.pattern.Open {
		return layout.Dimensions{}
	}
	tv.pattern.MarkBlanks = u.settings.Lister.MarksBlanks()
	if s, ok := tv.pattern.Layout(gtx, u.th, tv.patternLabel()); ok {
		if _, err := app.ParsePattern(s); err != nil {
			tv.pattern.Hint = i18n.ErrText(err)
			gtx.Execute(op.InvalidateCmd{})
		} else {
			line := "Select PATTERN=" + command.Quote(s)
			if !tv.patternSelect {
				line += " DESELECT"
			}
			u.runReported(gtx, cmdTarget{p: p, via: viaKey}, line)
			p.l.Message = ""
			tv.pattern.Close()
		}
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, tv.pattern.Height(gtx, u.th))}
}

func (u *Window) layoutFilterBar(gtx layout.Context, l *app.Lister, tv *tabView) layout.Dimensions {
	jump, count := filterBarTexts(l, tv, gtx.Now)
	if jump != "" {
		return widget.LayoutStatus(gtx, u.th, widget.Status{Left: jump, LeftColor: u.th.Accent})
	}
	tv.filter.Clear = true // × clears by mouse
	tv.filter.MarkBlanks = u.settings.Lister.MarksBlanks()
	return tv.filter.Layout(gtx, u.th, count)
}

// filterBarTexts returns the text shown while typing jumps in the list ("":
// not now), and how many entries the filter leaves.
func filterBarTexts(l *app.Lister, tv *tabView, now time.Time) (jump, count string) {
	if j := tv.jumpPrefix(now); j != "" {
		jump = i18n.Tf("Jump: %s", j)
	}
	return jump, i18n.Tf("%d of %d", l.Matching(), l.Dirs+l.Files)
}

// filterEvents keeps the filter field of pane p in step with its filter
// and handles its input: edits filter, the list keys go to the list, Esc
// clears and closes, Tab gives the focus back to the list. The field
// stays open without the focus while there is a filter.
func (u *Window) filterEvents(gtx layout.Context, p paneParts) {
	l, f := p.l, &p.tv.filter
	// The list registered its key filters this frame (handleListKeys), so
	// it takes the focus at once: keys typed right after go there.
	toList := func() { gtx.Execute(key.FocusCmd{Tag: p.tv.list.Tag()}) }
	switch {
	case f.Open() && l.Filter == "" && f.Text() != "":
		// Cleared from outside (navigated away, Esc in the list).
		if f.Focused(gtx) {
			toList()
		}
		f.Close()
	case l.Filter != f.Text() || l.Filter != "" && !f.Open():
		f.Set(l.Filter)
	}
	for _, e := range f.Update(gtx) {
		switch e.Kind {
		case widget.FilterChanged:
			l.SetFilter(e.Text)
		case widget.FilterKey:
			u.listKey(gtx, p, e.Key)
		case widget.FilterEscape:
			l.SetFilter("")
			f.Close()
			toList()
		case widget.FilterLeave:
			toList()
		}
	}
	if f.Open() && l.Filter == "" && !f.Focused(gtx) {
		f.Close() // emptied and left
	}
}

// navTargets are the click targets (section "mouse") of the navigation
// buttons.
var navTargets = map[widget.NavAction]string{
	widget.NavBack:     "Back",
	widget.NavForward:  "Forward",
	widget.NavUp:       "Up",
	widget.NavRefresh:  "Refresh",
	widget.NavFavorite: "Favorites",
}

// handleListKeys processes keys and typed text while the list of pane p
// has the focus.
func (u *Window) handleListKeys(gtx layout.Context, p paneParts) {
	tag := p.tv.list.Tag()
	// The keys run commands (u.keys.list); Esc and Backspace in a filter
	// stay here.
	filters := []event.Filter{
		key.FocusFilter{Target: tag},
		key.Filter{Focus: tag, Name: key.NameDeleteBackward},
		key.Filter{Focus: tag, Name: key.NameEscape},
	}
	filters = append(filters, bindingFilters(tag, u.keys.list)...)
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			// Only if the list still has it: the window's FocusEvent is
			// bound to the list focused when it was queued; a click into
			// the other pane earlier in this frame may have moved the
			// focus since (back from another window).
			focused := e.Focus && gtx.Focused(tag)
			p.tv.listFocused = focused
			if focused {
				u.activate(p.idx) // focus moved here (click, Tab)
			}
		case key.EditEvent:
			switch t := printable(e.Text); {
			case t == "":
			case u.settings.Lister.TypeAhead == app.TypeAheadJump:
				u.typeJump(gtx, p, t)
			default:
				// The filter field takes over: further typing edits there.
				p.l.SetFilter(p.l.Filter + t)
				p.tv.filter.Show(p.l.Filter)
			}
		case key.Event:
			if e.State == key.Press {
				u.listKey(gtx, p, e)
			}
		}
	}
}

// typeJump adds typed text t to the jump prefix of pane p and moves the
// cursor: to the next name starting with the prefix; a letter typed again
// and again goes on to the next name starting with it.
func (u *Window) typeJump(gtx layout.Context, p paneParts, t string) {
	tv := p.tv
	prefix := tv.jumpPrefix(gtx.Now) + t
	tv.jump, tv.jumpAt = prefix, gtx.Now
	time.AfterFunc(typeAheadTimeout, u.invalidate) // the bar hides
	if r := sameRune(prefix); r != "" {
		p.l.Jump(r, true)
	} else {
		p.l.Jump(prefix, false)
	}
}

// sameRune returns the rune s consists of (once or repeated), or "".
func sameRune(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 || strings.Trim(s, string(r)) != "" {
		return ""
	}
	return string(r)
}

// hScrollStep is how far ← → scroll columns that do not fit.
const hScrollStep unit.Dp = 40

func (u *Window) listKey(gtx layout.Context, p paneParts, e key.Event) {
	l, tv := p.l, p.tv
	if e.Name == key.NameEscape && (u.cancelTabDrag() || u.cancelBarDrag()) {
		return
	}
	// Backspace edits a jump prefix or the filter before it goes up.
	editing := e.Name == key.NameDeleteBackward && (tv.jumpPrefix(gtx.Now) != "" || l.Filter != "")
	if line, ok := lookupBinding(u.keys.list, e); ok && !editing {
		u.runBinding(gtx, p, line)
		return
	}
	switch e.Name {
	case key.NameDeleteBackward:
		if j := tv.jumpPrefix(gtx.Now); j != "" {
			_, n := utf8.DecodeLastRuneInString(j)
			tv.jump, tv.jumpAt = j[:len(j)-n], gtx.Now
		} else if f := l.Filter; f != "" {
			_, n := utf8.DecodeLastRuneInString(f)
			l.SetFilter(f[:len(f)-n])
		}
	case key.NameEscape:
		switch {
		case tv.jumpPrefix(gtx.Now) != "":
			tv.jump = ""
		case app.IsSearch(l.LoadingPath()):
			l.StopLoading() // Search STOP
		case l.Filter != "":
			l.SetFilter("")
		case l.CancelSizes():
		case p.tv.search.open:
			u.closeSearchPanel(p)
		case p.tv.adv.open:
			u.closeAdvPanel(p)
		default:
			l.ClearSelection()
		}
	}
}

// printable drops control characters from typed text.
func printable(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if unicode.IsPrint(r) {
			out = append(out, r)
		}
	}
	return string(out)
}

// tabCloseMode is the × of the tabs after tabs.closeButton.
func tabCloseMode(s app.TabsSettings) widget.TabCloseMode {
	switch s.CloseButtonOf() {
	case app.CloseButtonAlways:
		return widget.TabCloseAlways
	case app.CloseButtonNever:
		return widget.TabCloseNever
	}
	return widget.TabCloseHover
}

// layoutTabBar handles the tab bar input and draws it.
func (u *Window) layoutTabBar(gtx layout.Context, p paneParts, active bool) layout.Dimensions {
	pane := u.ws.Panes[p.idx]
	p.pv.tabs.WheelDownRight = u.settings.Tabs.WheelDown == app.WheelDownRight
	p.pv.tabs.Close = tabCloseMode(u.settings.Tabs)
	p.pv.tabs.Wake = u.wakeAfter
	p.pv.tabs.NoTips = u.navTipsBlocked()
	// tabX is the context of a command on tab t (the clicked one).
	tabX := func(t int) (cmdTarget, bool) {
		if t < 0 || t >= len(pane.Tabs) {
			return cmdTarget{}, false
		}
		return cmdTarget{p: u.tabParts(p.idx, pane.Tabs[t])}, true
	}
	for _, ev := range p.pv.tabs.Update(gtx) {
		switch ev.Kind {
		case widget.TabSelected:
			if x, ok := tabX(ev.Index); ok {
				u.runReported(gtx, x, "Tab SELECT")
			}
		case widget.TabClosed:
			if x, ok := tabX(ev.Index); ok {
				u.runReported(gtx, x, "Tab CLOSE")
			}
		case widget.TabNew:
			u.runReported(gtx, cmdTarget{p: p}, "Tab NEW")
		case widget.TabMiddle, widget.TabDouble:
			click := "MiddleClick"
			if ev.Kind == widget.TabDouble {
				click = "DoubleClick"
			}
			if x, ok := tabX(ev.Index); ok {
				u.mouseRun(gtx, x, "Tab", click, ev.Mods)
			} else if ev.Index < 0 {
				u.mouseRun(gtx, cmdTarget{p: p}, "TabBar", click, ev.Mods)
			}
		case widget.TabExtra:
			if x, ok := tabX(ev.Index); ok {
				u.extraOn(gtx, p, x, "Tab", ev.Button, ev.Mods)
			} else {
				u.extraOn(gtx, p, cmdTarget{p: p}, "TabBar", ev.Button, ev.Mods)
			}
		case widget.TabMenu: // by default the menu of the tab or the bar
			if x, ok := tabX(ev.Index); ok {
				u.mouseRun(gtx, x, "Tab", "RightClick", ev.Mods)
			} else {
				u.mouseRun(gtx, cmdTarget{p: p, tabBar: true}, "TabBar", "RightClick", ev.Mods)
			}
		case widget.TabMoved:
			u.ws.MoveTab(p.idx, ev.Index, ev.To)
		case widget.TabDragging:
			u.tabDragMove(p, ev)
		case widget.TabDragEnded:
			u.tabDragEnd(p, ev)
		}
	}
	p.pv.tabs.ShowInsert(u.tabDragInsert(p.idx))
	items := make([]widget.TabItem, len(pane.Tabs))
	busy := false
	for i, l := range pane.Tabs {
		items[i] = u.tabItem(gtx, l)
		busy = busy || items[i].Busy
	}
	if busy {
		u.wakeAfter(loadFrame) // the arc turns
	}
	return p.pv.tabs.Layout(gtx, u.th, items, pane.Current, active && u.ws.Both())
}

// selectTab moves to the next or previous tab of pane i.
func (u *Window) selectTab(i, delta int) {
	u.ws.CycleTab(i, delta)
	u.focusList = true
}

// closeOtherTabs closes all tabs of pane i but t and drops their UI state.
func (u *Window) closeOtherTabs(i, t int) {
	pane := u.ws.Panes[i]
	before := slices.Clone(pane.Tabs)
	u.ws.CloseOthers(i, t)
	for _, c := range before {
		if pane.Index(c) < 0 {
			u.dropView(c)
		}
	}
}

// closeTab closes tab t of pane i and drops its UI state. A locked tab
// asks first if tabs.confirmCloseLocked is on: it becomes the current tab
// and closes on Close, if it is still open and locked.
func (u *Window) closeTab(i, t int) {
	pane := u.ws.Panes[i]
	l := pane.Tabs[t]
	if !u.settings.Tabs.ConfirmCloseLocked || !l.Locked() || len(pane.Tabs) <= 1 {
		u.closeTabNow(i, t)
		return
	}
	u.ws.SelectTab(i, t)
	u.focusList = true
	where := l.LockPath
	if where == app.ThisPC {
		where = i18n.T(widget.RootLabel)
	}
	u.askTab(l, widget.Dialog{
		Title:   i18n.T("Close locked tab"),
		Text:    i18n.Tf("The tab is locked to %s.\nClose it anyway?", where),
		Buttons: []string{i18n.T("Close"), i18n.T("Cancel")},
		Cancel:  1,
	}, 0, func(r widget.DialogResult) {
		if r.Button != 0 || !l.Locked() {
			return
		}
		for k, p := range u.ws.Panes {
			if n := p.Index(l); n >= 0 {
				u.closeTabNow(k, n)
				return
			}
		}
	})
}

// closeTabNow closes tab t of pane i without asking and drops its UI state.
func (u *Window) closeTabNow(i, t int) {
	l := u.ws.Panes[i].Tabs[t]
	if u.ws.CloseTab(i, t) {
		u.dropView(l)
		u.focusList = true
	}
}

// tabLabel is the short name of a location for its tab: the folder name
// with the drive letter in front (`F: DuxNav`) if drive is set, else alone
// (`DuxNav`); a drive root is `F:` either way.
func tabLabel(path string, drive bool) string {
	if path == app.ThisPC {
		return i18n.T(widget.RootLabel)
	}
	if app.IsVirtual(path) {
		return tabLabelFull(path)
	}
	if server, share, ok := vfs.SplitUNC(path); ok {
		base := filepath.Base(path)
		switch {
		case share == "":
			return `\\` + server
		case strings.EqualFold(base, share) || base == `\`:
			return share
		}
		if !drive {
			return base
		}
		return share + ": " + base
	}
	vol := filepath.VolumeName(path)
	base := filepath.Base(path)
	if base == `\` || base == "/" || base == "." || base == vol {
		if vol == "" {
			return "/"
		}
		return vol
	}
	if vol == "" || !drive {
		return base
	}
	return vol + " " + base
}

// setBand lets the rubber band of l span the rows of ev (BandChanged,
// BandEnded), only those it hits if the list says so (NameOnly, tiles in
// groups).
func setBand(l *app.Lister, ev widget.ListEvent) {
	if ev.Hit != nil {
		l.SetBandHit(ev.Span[0], ev.Span[1], ev.Hit)
		return
	}
	l.SetBandGrid(ev.Index, ev.To, ev.PerLine)
}
