package ui

import (
	"image"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

var (
	errToolEditing    = toolNote{msg: "Not while an entry is edited or added."}
	errToolUnreadable = readOnly(toolbarsFile)
	errToolSeqRuns    = toolNote{msg: "Not while a command sequence runs."}
	errCmdHeading     = toolNote{msg: "This command needs an argument; take one of the lines below it."}
)

// cmdEntry is a row of the command list of the panel "Toolbars": a
// command or one of its variants.
type cmdEntry struct {
	name    string // the command
	line    string // the command line of the button
	variant bool   // a variant, indented below its command
	ok      bool   // line makes a good button: it can be added
}

// cmdButton returns the button the command list adds for line.
func cmdButton(line string) toolButton { return toolButton{Text: line, Command: cmdLines{line}} }

// commandCatalog returns the commands with their variants: one per flag
// and per value of an enum argument. Arguments with a free value are left
// to the syntax line. Only good buttons are listed; a command that is no
// good button alone is a heading.
func commandCatalog() []cmdEntry {
	good := func(line string) bool { return checkToolButton(cmdButton(line)) == nil }
	var out []cmdEntry
	for _, name := range commands.Names() {
		s, _ := commands.Lookup(name)
		var vs []cmdEntry
		for _, a := range s.Args {
			var lines []string
			switch a.Kind {
			case command.Flag:
				lines = append(lines, name+" "+a.Name)
			case command.Enum:
				for _, v := range a.Values {
					if strings.ContainsAny(v, " \"{=") {
						v = command.Quote(v)
					}
					lines = append(lines, name+" "+a.Name+"="+v)
				}
			}
			for _, l := range lines {
				if good(l) {
					vs = append(vs, cmdEntry{name: name, line: l, variant: true, ok: true})
				}
			}
		}
		head := cmdEntry{name: name, line: name, ok: good(name)}
		if !head.ok && len(vs) == 0 {
			continue
		}
		out = append(out, head)
		out = append(out, vs...)
	}
	return out
}

// toolAddBlocked says why nothing can be added to the toolbars or the menu
// page now: while a menu page edits or adds an entry or while a sequence
// runs (they are keyed by the place of their entry). A file that cannot
// be read is for the documents (addAt) and barDragAllowed.
func (u *Window) toolAddBlocked() error {
	st, mp := &u.toolbarsState, u.menuPage
	switch {
	case u.toolPanel.edit.on || st.draft != nil,
		mp != nil && (mp.edit.on || mp.doc.draft() != nil):
		return errToolEditing
	case len(u.seqs) > 0:
		return errToolSeqRuns
	}
	return nil
}

// toolCmds is the command list at the right of the panel "Toolbars": its
// lines are dragged into the table or onto a toolbar, or added below the
// cursor row with Enter. It takes the place of the icon panel there.
type toolCmds struct {
	show     bool
	split    dwidget.Splitter // its Size is the width of the icon panel (session)
	list     *dwidget.ColumnList
	filter   dwidget.FilterField
	closeBtn dwidget.Button
	all      []cmdEntry // built when first shown
	shown    []int      // the entries that pass the filter
	cursor   int        // index into shown
	focused  bool
	filterOn bool // the filter had the focus in the last frame
	focusReq bool
	note     error // why the line was not added; nil none
	drag     cmdDrag
	origin   image.Point // of the list's panel in the window
	rowsAt   image.Point // top left of the rows in the list's panel
}

// cmdDrag is a line of the command list being dragged.
type cmdDrag struct {
	armed bool // the press may start a drag (the left button)
	on    bool
	line  string
	pt    image.Point // the pointer in the window
}

func (c *toolCmds) init() {
	c.split = dwidget.Splitter{Bar: 4, MinSize: iconPanelMinWidth, Size: iconPanelDefaultWidth, SizeSecond: true}
	c.list = dwidget.NewColumnList([]dwidget.Column{{Title: i18n.T("Command"), Width: 300, MinWidth: 80}})
	c.list.FixedCols = 1
	c.list.DragRows = true
	c.list.DragOut = true
}

func (c *toolCmds) cursorEntry() (cmdEntry, bool) {
	if c.cursor < 0 || c.cursor >= len(c.shown) {
		return cmdEntry{}, false
	}
	return c.all[c.shown[c.cursor]], true
}

func (c *toolCmds) setCursor(i int) {
	c.cursor = max(min(i, len(c.shown)-1), 0)
	c.list.EnsureVisible(c.cursor)
}

// refilter shows the lines that contain the filter text, ignoring case,
// with their command; the cursor goes to the top.
func (c *toolCmds) refilter() {
	q := strings.ToLower(strings.TrimSpace(c.filter.Text()))
	c.shown = c.shown[:0]
	head := -1 // the heading of the entries, until shown
	for i, e := range c.all {
		if !e.variant {
			head = i
		}
		if q != "" && !strings.Contains(strings.ToLower(e.line), q) {
			continue
		}
		if e.variant && head >= 0 {
			c.shown = append(c.shown, head)
		}
		head = -1
		c.shown = append(c.shown, i)
	}
	c.setCursor(0)
	c.note = nil
}

func (c *toolCmds) moveKey(e key.Event) {
	page := c.list.PageRows()
	switch e.Name {
	case key.NameUpArrow:
		c.setCursor(c.cursor - 1)
	case key.NameDownArrow:
		c.setCursor(c.cursor + 1)
	case key.NamePageUp:
		c.setCursor(c.cursor - page)
	case key.NamePageDown:
		c.setCursor(c.cursor + page)
	case key.NameHome:
		c.setCursor(0)
	case key.NameEnd:
		c.setCursor(len(c.shown) - 1)
	}
	c.note = nil
}

// toggleToolCmds shows or hides the command list (Ctrl+L, Toolbars
// COMMANDS).
func (u *Window) toggleToolCmds() {
	if u.toolCmds.show {
		u.closeToolCmds()
		return
	}
	u.openToolCmds()
}

// openToolCmds shows the command list with the focus; an icon panel at the
// right of the panel "Toolbars" closes.
func (u *Window) openToolCmds() {
	c := &u.toolCmds
	if ip := &u.iconPanel; ip.show && ip.kind == iconForToolbar {
		ip.show, ip.toolOK = false, false
		ip.browse.open = false
	}
	if c.all == nil {
		c.all = commandCatalog()
	}
	if !c.show {
		c.show = true
		c.filter.Set("")
		c.refilter()
	}
	c.focusReq = true
	u.invalidate()
}

// closeToolCmds hides the command list; the table gets the focus.
func (u *Window) closeToolCmds() {
	u.hideToolCmds()
	if mp := u.menuPage; mp != nil {
		mp.focusReq = true
	}
	u.invalidate()
}

// hideToolCmds hides the command list, keeping the focus where it is.
func (u *Window) hideToolCmds() {
	c := &u.toolCmds
	c.show, c.note = false, nil
	c.drag = cmdDrag{}
	c.filter.Close()
	u.stopMenuDragScroll()
}

// stopMenuDragScroll stops the scrolling of the table of the menu page
// shown by a drag from the command list.
func (u *Window) stopMenuDragScroll() {
	if mp := u.menuPage; mp != nil {
		mp.list.StopDragScroll()
	}
}

// cancelCmdDrag ends a drag from the command list without adding
// anything (Esc); false if there is none.
func (u *Window) cancelCmdDrag() bool {
	c := &u.toolCmds
	if !c.drag.on {
		return false
	}
	c.drag = cmdDrag{}
	u.stopMenuDragScroll()
	return true
}

// cmdDragDrop returns where the line dragged from the command list goes:
// into the table of the panel, or onto a toolbar (no Alt needed: the drag
// starts in the list, it is meant).
func (u *Window) cmdDragDrop() fileDrop {
	d := u.toolCmds.drag
	if !d.on {
		return fileDrop{}
	}
	return u.buttonDropAt(d.pt, cmdButton(d.line), true)
}

// windowPt returns pos, relative to the rows of the list, in the window.
func (c *toolCmds) windowPt(pos f32.Point) image.Point {
	return c.origin.Add(c.rowsAt).Add(image.Pt(int(pos.X), int(pos.Y)))
}

// addToolCmd adds the line of the cursor below the cursor row of the
// table, where New puts an entry: after the item of the cursor row in its
// menu, else after its button.
func (u *Window) addToolCmd() {
	c := &u.toolCmds
	c.note = nil
	e, ok := c.cursorEntry()
	switch {
	case !ok:
		return
	case !e.ok:
		c.note = errCmdHeading
		return
	}
	if err := u.toolAddBlocked(); err != nil {
		c.note = err
		return
	}
	mp := u.menuPage
	if mp == nil {
		return
	}
	cur, cok := mp.cursorRow()
	kind := toolNewButton
	if cok && len(cur.item) > 0 {
		kind = toolNewItem
	}
	at, err := mp.doc.newPlace(cur, cok, kind)
	if err == nil {
		err = u.addToolButtonAt(cmdButton(e.line), at, true)
	}
	if err != nil {
		c.note = err
	}
}

// toolCmdsEvents handles the input of the command list; called every
// frame after the panel's.
func (u *Window) toolCmdsEvents(gtx layout.Context) {
	c := &u.toolCmds
	if !c.show {
		return
	}
	if u.menuPage == nil {
		u.hideToolCmds()
		return
	}
	if c.split.Update(gtx) {
		u.iconPanel.split.Size = c.split.Size // one width, saved in the session
		gtx.Execute(op.InvalidateCmd{})
	}
	ctrlL := key.Filter{Name: "L", Required: key.ModShortcut}
	c.filter.Pass = []key.Filter{ctrlL, ctrlTabFilter(nil), ctrlFFilter(nil)}
	c.filterOn = c.filter.Focused(gtx)
	for _, e := range c.filter.Update(gtx) {
		switch e.Kind {
		case dwidget.FilterChanged:
			c.refilter()
		case dwidget.FilterKey:
			if e.Key.Name == key.NameReturn || e.Key.Name == key.NameEnter {
				u.addToolCmd()
			} else {
				c.moveKey(e.Key)
			}
		case dwidget.FilterPass:
			if e.Key.Name == key.NameTab {
				u.stepSettingsPage(gtx, e.Key) // closes the list with the page
				return
			}
			if isCtrlF(e.Key) {
				u.focusSettingsSearch()
				continue
			}
			u.closeToolCmds()
			return
		case dwidget.FilterEscape:
			if c.filter.Text() == "" {
				u.closeToolCmds()
				return
			}
			c.filter.Set("")
			c.refilter()
			gtx.Execute(key.FocusCmd{Tag: c.list.Tag()})
		case dwidget.FilterLeave:
			gtx.Execute(key.FocusCmd{Tag: c.list.Tag()})
		}
	}
	if u.menu.IsOpen() || u.dlg.IsOpen() {
		c.list.Yield()
	}
	for _, ev := range c.list.Update(gtx, len(c.shown)) {
		in := ev.Index >= 0 && ev.Index < len(c.shown)
		switch ev.Kind {
		case dwidget.RowClicked:
			c.drag.armed = !ev.Secondary
			gtx.Execute(key.FocusCmd{Tag: c.list.Tag()})
			if in {
				c.setCursor(ev.Index)
				c.note = nil
			}
		case dwidget.RowActivated:
			if in {
				c.setCursor(ev.Index)
				u.addToolCmd()
			}
		case dwidget.RowDragged:
			if !c.drag.armed || !in || ev.Secondary {
				continue
			}
			c.drag.armed = false
			e := c.all[c.shown[ev.Index]]
			if !e.ok {
				c.note = errCmdHeading
				continue
			}
			err := u.toolAddBlocked()
			if mp := u.menuPage; err == nil && mp != nil {
				err = mp.doc.locked()
			}
			if err != nil {
				c.note = err
				continue
			}
			c.drag = cmdDrag{on: true, line: e.line, pt: c.windowPt(ev.Pos)}
		case dwidget.RowDragMoved:
			if c.drag.on {
				c.drag.pt = c.windowPt(ev.Pos)
			}
		case dwidget.RowDragEnded:
			if !c.drag.on {
				continue
			}
			c.drag.pt = c.windowPt(ev.Pos)
			fd, line := u.cmdDragDrop(), c.drag.line
			u.cancelCmdDrag()
			if ev.Cancel || !fd.on || fd.err != nil {
				continue
			}
			if err := u.addToolButtonAt(cmdButton(line), fd.to, fd.panel); err != nil {
				c.note = err
			}
		}
	}
	tag := c.list.Tag()
	k := func(name key.Name) event.Filter { return key.Filter{Focus: tag, Name: name} }
	filters := []event.Filter{key.FocusFilter{Target: tag},
		k(key.NameUpArrow), k(key.NameDownArrow), k(key.NameHome), k(key.NameEnd),
		k(key.NamePageUp), k(key.NamePageDown), k(key.NameEscape),
		k(key.NameReturn), k(key.NameEnter),
		key.Filter{Focus: tag, Name: "L", Required: key.ModShortcut},
		ctrlTabFilter(tag), ctrlFFilter(tag),
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			c.focused = e.Focus
		case key.EditEvent:
			// Typing goes on in the filter, as in the table.
			if t := printable(e.Text); t != "" {
				c.filter.Show(c.filter.Text() + t)
				c.refilter()
			}
		case key.Event:
			if e.State != key.Press {
				continue
			}
			switch {
			case e.Name == key.NameEscape && e.Modifiers == 0 && u.cancelCmdDrag():
			case e.Name == key.NameEscape && e.Modifiers == 0:
				u.closeToolCmds()
				return
			case e.Name == key.NameTab:
				u.stepSettingsPage(gtx, e) // closes the list with the page
				return
			case isCtrlF(e):
				u.focusSettingsSearch()
			case e.Modifiers == key.ModShortcut && e.Name == "L":
				u.closeToolCmds()
				return
			case e.Modifiers == 0 && (e.Name == key.NameReturn || e.Name == key.NameEnter):
				u.addToolCmd()
			case e.Modifiers == 0:
				c.moveKey(e)
			}
		}
	}
	if c.closeBtn.Clicked(gtx) {
		u.closeToolCmds()
		return
	}
	u.cmdDragScroll(gtx)
	if c.focusReq {
		c.focusReq = false
		u.focusList = false
		gtx.Execute(key.FocusCmd{Tag: tag})
		gtx.Execute(op.InvalidateCmd{})
	}
}

// cmdDragScroll scrolls the table of the menu page shown while a line of
// the command list is dragged near its top or bottom edge.
func (u *Window) cmdDragScroll(gtx layout.Context) {
	p := u.menuPage
	d := u.toolCmds.drag
	r, ok := u.toolRowsRect()
	if !d.on || !ok {
		u.stopMenuDragScroll()
		return
	}
	table := image.Rectangle{Min: image.Pt(r.Min.X, r.Min.Y-p.tableHeader), Max: r.Max}
	if !d.pt.In(table) {
		p.list.StopDragScroll()
		return
	}
	at := d.pt.Sub(table.Min)
	if p.list.DragScroll(gtx.Now, f32.Pt(float32(at.X), float32(at.Y))) {
		u.wakeAfter(16 * time.Millisecond)
	}
}

// layoutMenuPageWithCmds lays out menu page mp with the command list at
// its right; the list's origin moves by the page.
func (u *Window) layoutMenuPageWithCmds(gtx layout.Context, mp *toolPanel) layout.Dimensions {
	c := &u.toolCmds
	c.split.Size = u.iconPanel.split.Size
	page := func(gtx layout.Context) layout.Dimensions { return u.layoutMenuPage(gtx, mp) }
	dims := c.split.Layout(gtx, u.th, page, u.layoutToolCmds)
	c.origin = image.Pt(c.split.BarPos()+gtx.Dp(c.split.Bar), 0)
	return dims
}

// layoutToolCmds draws the command list: title, filter, list, the syntax
// of the cursor's command and the status.
func (u *Window) layoutToolCmds(gtx layout.Context) layout.Dimensions {
	c := &u.toolCmds
	th := u.th
	size := gtx.Constraints.Max
	theme.Fill(gtx, th.Bar, size)
	pad := gtx.Dp(th.Pad)
	rowH := gtx.Dp(th.BarHeight)
	gapH := gtx.Dp(unit.Dp(6))
	c.rowsAt = image.Pt(pad, pad+2*(rowH+gapH)+gtx.Dp(th.RowHeight)+gtx.Dp(4)) // as ColumnList.RowTop
	inner := gtx
	inner.Constraints = layout.Exact(image.Pt(max(size.X-2*pad, 0), max(size.Y-2*pad, 0)))
	defer op.Offset(image.Pt(pad, pad)).Push(gtx.Ops).Pop()
	row := func(w func(gtx layout.Context)) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, rowH))
			w(gtx)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
	}
	gap := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(0, gapH)}
	})
	e, ok := c.cursorEntry()
	layout.Flex{Axis: layout.Vertical}.Layout(inner,
		row(func(gtx layout.Context) {
			w := gtx.Constraints.Max.X
			tg := gtx
			tg.Constraints = layout.Exact(image.Pt(max(w-rowH, 0), rowH))
			th.TextWeight(tg, i18n.T("Commands"), text.Start, th.Fg, font.Bold)
			st := op.Offset(image.Pt(w-rowH, 0)).Push(gtx.Ops)
			bg := gtx
			bg.Constraints = layout.Exact(image.Pt(rowH, rowH))
			closeButton(bg, th, &c.closeBtn, false)
			st.Pop()
		}),
		gap,
		row(func(gtx layout.Context) { c.filter.Layout(gtx, th, "") }),
		gap,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			c.list.Layout(gtx, th, dwidget.Rows{
				N:        len(c.shown),
				Cursor:   c.cursor,
				Focused:  c.focused,
				Selected: func(int) bool { return false },
				Cell: func(i, _ int) dwidget.Cell {
					e := c.all[c.shown[i]]
					col := th.Fg
					if !e.ok {
						col = th.FgDim
					}
					return dwidget.Cell{Text: e.line, Color: col}
				},
				Indent: func(i int) int {
					if c.all[c.shown[i]].variant {
						return 1
					}
					return 0
				},
			})
			theme.Frame(gtx, th.Border, gtx.Constraints.Max, gtx.Dp(1))
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}),
		gap,
		row(func(gtx layout.Context) {
			if ok {
				th.Text(gtx, commands.Syntax(e.name), text.Start, th.FgDim)
			}
		}),
		gap,
		row(func(gtx layout.Context) {
			s, col := i18n.Tf("%d of %d lines", len(c.shown), len(c.all)), th.FgDim
			if c.note != nil {
				s, col = i18n.ErrText(c.note), th.Fg
			}
			th.Text(gtx, s, text.Start, col)
		}),
	)
	return layout.Dimensions{Size: size}
}
