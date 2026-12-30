package ui

import (
	"encoding/json"
	"fmt"
	"image"
	"slices"
	"strings"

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

// toolKind is what a row of the panel "Toolbars" shows.
type toolKind uint8

const (
	toolKindToolbar toolKind = iota
	toolKindButton
	toolKindMenuButton
	toolKindSplit
	toolKindItem
	toolKindSubmenu
	toolKindSeparator
	toolKindError
)

var toolKindNames = [...]i18n.Msg{"Toolbar", "Button", "Menu button", "Split button", "Item", "Submenu", "Separator", "Error"}

// The columns of the table; a document picks those it shows
// (menuDoc.columns).
const (
	toolColName = iota
	toolColKind
	toolColCommand
	toolColIcon
	toolColFor  // the entries a context menu entry is for
	toolColPath // the folder of a favorite
)

// toolColumns are the widths of the columns by toolCol*, toolColTitles
// their titles.
var toolColumns = [...]dwidget.Column{
	toolColName:    {Width: 260, MinWidth: 80},
	toolColKind:    {Width: 110, MinWidth: 50},
	toolColCommand: {Width: 320, MinWidth: 80},
	toolColIcon:    {Width: 200, MinWidth: 50},
	toolColFor:     {Width: 200, MinWidth: 50},
	toolColPath:    {Width: 420, MinWidth: 80},
}

var toolColTitles = [...]i18n.Msg{
	toolColName:    "Name",
	toolColKind:    "Kind",
	toolColCommand: "Command",
	toolColIcon:    "Icon",
	toolColFor:     "For",
	toolColPath:    "Path",
}

// toolRow is a row of the panel "Toolbars": a toolbar, a button, a menu
// item or an entry of toolbars.json that is left out.
type toolRow struct {
	depth  int
	parent int // index of the parent row, -1 for none
	kind   toolKind
	name   string          // of a toolbar
	key    string          // name in English if it is made up ("Toolbar 2"), else ""
	def    toolButton      // of a button or item
	raw    json.RawMessage // of an entry left out, as written
	err    error           // why the entry is left out, or the error of its button about this item
	icon   dwidget.ToolIcon
	draft  bool // the entry being added, or in it (toolnew.go)
	hidden bool // a toolbar kept out of the window (toolbarDef.Hidden)
	bottom bool // a toolbar at the bottom of the window (toolbarDef.Position)
	// sameRow: a toolbar in the row before it (toolbarDef.Row); noRow: it
	// is set but changes nothing (toolbarsState.canJoinRow); right: at the
	// right of its row (toolbarDef.Align).
	sameRow, noRow, right bool
	// placed: a toolbar has an offset, in dp (toolbarDef.Offset).
	placed bool
	offset int
	// follows is the default toolbar a toolbar gets its buttons from
	// (followedName); "" if it has others.
	follows string
	// forText is what a context menu entry is for (ctxForText); "" for the
	// rows of other documents and the items in its menus.
	forText string
	// path is the folder of a favorite (favdoc.go); "" for the rows of
	// other documents. pathEN is its English name if it is a place that
	// has one in every language (englishPlace).
	path, pathEN string

	// Where the row is in toolbarsState: bar -1 for a problem outside
	// the toolbars, button -1 for a toolbar, item the menu path within
	// the button (nil for the button itself).
	bar, button int
	item        []int
}

// samePlace reports whether r and o are the same entry of toolbarsState.
func (r toolRow) samePlace(o toolRow) bool {
	return r.bar == o.bar && r.button == o.button && slices.Equal(r.item, o.item)
}

// label is the text of the name column.
func (r toolRow) label() string { return r.labelIn(i18n.T) }

// englishLabel is label with what is made up in English.
func (r toolRow) englishLabel() string {
	if r.key != "" {
		r.name = r.key
	}
	return r.labelIn(english)
}

// labelIn is label with text for what stands for a missing name.
func (r toolRow) labelIn(text func(i18n.Msg) string) string {
	if r.draft && r.kind != toolKindSeparator {
		// What it has so far, without the fallbacks of label.
		for _, l := range []string{r.name, r.def.Text, r.def.Tip, r.def.Command.first()} {
			if l != "" {
				return l
			}
		}
		return text("(new)")
	}
	switch r.kind {
	case toolKindToolbar:
		return r.name
	case toolKindSeparator:
		return ""
	case toolKindError:
		if r.name != "" {
			return r.name
		}
	}
	return r.def.labelIn(text)
}

// cell returns the text of column j.
func (r toolRow) cell(j int) string {
	switch j {
	case toolColName:
		return r.label()
	case toolColKind:
		var marks []string
		if r.hidden {
			marks = append(marks, i18n.C("toolbar", "hidden"))
		}
		if r.bottom {
			marks = append(marks, i18n.C("toolbar", "bottom"))
		}
		if r.sameRow && !r.noRow {
			marks = append(marks, i18n.C("toolbar", "same row"))
		}
		if r.right {
			marks = append(marks, i18n.C("toolbar", "right"))
		}
		if len(marks) > 0 {
			return i18n.T(toolKindNames[r.kind]) + " (" + strings.Join(marks, ", ") + ")"
		}
		return i18n.T(toolKindNames[r.kind])
	case toolColCommand:
		c := r.def.Command.first()
		if n := len(r.def.Command); n > 1 {
			c += fmt.Sprintf(" (+%d)", n-1)
		}
		return c
	case toolColIcon:
		return r.def.Icon
	case toolColFor:
		return r.forText
	case toolColPath:
		return r.path
	}
	return ""
}

// buttonKind returns the kind of toolbar button b.
func buttonKind(b toolButton) toolKind {
	switch {
	case b.Separator:
		return toolKindSeparator
	case b.split():
		return toolKindSplit
	case b.Menu != nil:
		return toolKindMenuButton
	}
	return toolKindButton
}

// itemKind returns the kind of menu item b.
func itemKind(b toolButton) toolKind {
	switch {
	case b.Separator:
		return toolKindSeparator
	case b.Menu != nil:
		return toolKindSubmenu
	}
	return toolKindItem
}

// toolRows returns the rows of the panel: the toolbars of st, with those
// left out, or defs if no file was read (none, or it cannot be read).
func toolRows(st *toolbarsState, defs []toolbarDef) []toolRow {
	var rows []toolRow
	add := func(r toolRow) int {
		rows = append(rows, r)
		return len(rows) - 1
	}
	items := func(menu []toolButton, depth, parent int, at toolRow, mark []int, err error) {
		rows = menuItemRows(rows, menu, depth, parent, at, mark, err)
	}
	button := func(b toolButton, parent, bar, k int) {
		r := toolRow{depth: 1, parent: parent, kind: buttonKind(b), def: b, bar: bar, button: k}
		i := add(r)
		items(b.Menu, 2, i, r, nil, nil)
	}
	if st.readErr != nil && !st.kept || st.bars == nil && !st.exists {
		for n, tb := range defs {
			t := add(toolRow{parent: -1, kind: toolKindToolbar, name: tb.Name,
				follows: followedName(barsOf([]toolbarDef{tb})[0].buttons), bar: n, button: -1})
			for k, b := range tb.Buttons {
				button(b, t, n, k)
			}
		}
		return rows
	}
	for _, p := range st.other {
		add(toolRow{parent: -1, kind: toolKindError, name: i18n.ErrText(p), err: p, bar: -1, button: -1,
			key: p.Error()}) //i18n:skip the key is English in every language
	}
	for n, tb := range st.bars {
		name, key := st.toolbarName(n), ""
		if tb.name == "" {
			key = fmt.Sprintf(english(toolbarNumber), n+1)
		}
		if tb.err != nil {
			add(toolRow{parent: -1, kind: toolKindError, name: name, key: key, raw: tb.raw, err: tb.err, bar: n, button: -1})
			continue
		}
		t := add(toolRow{parent: -1, kind: toolKindToolbar, name: name, key: key, hidden: tb.hidden, bottom: tb.bottom,
			sameRow: tb.sameRow, noRow: tb.sameRow && !st.canJoinRow(n), right: tb.right,
			placed: tb.placed, offset: tb.offset, follows: followedName(tb.buttons), bar: n, button: -1})
		for k, b := range tb.buttons {
			if b.err == nil {
				button(b.def, t, n, k)
				continue
			}
			r := toolRow{depth: 1, parent: t, kind: toolKindError, def: b.def, err: b.err, bar: n, button: k}
			if !b.decoded {
				r.raw = b.raw
				add(r)
				continue
			}
			i := add(r)
			items(b.def.Menu, 2, i, r, st.shiftByDraft(n, k, errPath(b.err)), b.err)
		}
	}
	if d := st.draft; d != nil {
		for i := range rows {
			r := &rows[i]
			if r.bar == d.bar && r.button == d.button && len(r.item) >= len(d.item) && slices.Equal(r.item[:len(d.item)], d.item) {
				r.draft = true
				if r.kind == toolKindToolbar {
					r.name, r.key = st.bars[r.bar].name, "" // "(new)" while it has none
				}
			}
		}
	}
	return rows
}

// menuItemRows appends to rows the items of menu below row parent, whose
// place is at; mark is the item path err is about (errPath), nil if it is
// about none of them.
func menuItemRows(rows []toolRow, menu []toolButton, depth, parent int, at toolRow, mark []int, err error) []toolRow {
	for j, it := range menu {
		r := toolRow{depth: depth, parent: parent, kind: itemKind(it), def: it,
			bar: at.bar, button: at.button, item: append(slices.Clip(at.item), j)}
		var sub []int
		if len(mark) > 0 && mark[0] == j {
			if len(mark) == 1 {
				r.err = err
			}
			sub = mark[1:]
		}
		rows = append(rows, r)
		rows = menuItemRows(rows, it.Menu, depth+1, len(rows)-1, r, sub, err)
	}
	return rows
}

// shiftByDraft returns item path p of button k of toolbar n as it is with
// the draft in it: the err of a button is about it without the draft.
func (s *toolbarsState) shiftByDraft(n, k int, p []int) []int {
	d := s.draft
	if d == nil || d.bar != n || d.button != k || len(d.item) == 0 || len(p) < len(d.item) {
		return p
	}
	m := len(d.item) - 1
	if slices.Equal(p[:m], d.item[:m]) && p[m] >= d.item[m] {
		p = slices.Clone(p)
		p[m]++
	}
	return p
}

// toolPanel is the panel "Toolbars": the toolbars as read, in place of
// the panes (toolbar.go reads them).
type toolPanel struct {
	doc         menuDoc // what the page edits (menudoc.go)
	cols        []int   // the columns of the table (doc.columns)
	show        bool    // the panel "Settings" shows the page
	list        *dwidget.ColumnList
	filter      dwidget.FilterField
	rows        []toolRow
	shown       []int // the rows that pass the filter
	cursor      int   // index into shown
	focused     bool  // the table has the focus
	filterOn    bool  // the filter had the focus in the last frame
	drawn       bool  // the table was laid out in the last frame
	focusReq    bool
	origin      image.Point // of the panel in the window
	tableY      int         // top of the table in the panel, px
	tableSize   image.Point // of the table with its header, px
	tableX      int         // left of the table in the panel, px
	tableHeader int         // height of its header, px
	details     int         // lines kept for the details, the most of any row
	edit        toolEdit    // the fields of the cursor row being edited (tooledit.go)
	note        error       // why the cursor row cannot be edited, in the status row; nil none
	// collapsed: the rows hiding their children, by foldKey (toolfold.go).
	collapsed map[string]bool
	drag      toolDrag // a row being dragged (tooldrag.go)

	// The cursor row before a draft was added, for when it is dropped
	// (toolnew.go).
	newFrom   toolRow
	newFromOK bool

	// parked: another page of the open panel "Settings" is shown; the page
	// keeps its state (parkedFilter is the text of the filter).
	parked       bool
	parkedFilter string

	// The completions of field Command (tooledit.go): for the line of its
	// caret, paths listed in the background.
	cmdComp  dwidget.Completer
	cmdSug   pathSuggest
	cmdQuery cmdQuery // whole text, caret and completion shifted into it
}

// init makes the panel of doc.
func (p *toolPanel) init(doc menuDoc) {
	p.doc = doc
	p.cols = doc.columns()
	var cs []dwidget.Column
	for _, c := range p.cols {
		cs = append(cs, toolColumns[c])
	}
	p.list = dwidget.NewColumnList(cs)
	p.setTitles()
	p.list.FixedCols = len(cs) // the cells go by position
	p.list.DragRows = true
}

func (p *toolPanel) cursorRow() (toolRow, bool) {
	if p.cursor < 0 || p.cursor >= len(p.shown) {
		return toolRow{}, false
	}
	return p.rows[p.shown[p.cursor]], true
}

// refilter shows the rows whose name or command lines contain the filter
// text, ignoring case, with their parents; the cursor goes to the top.
func (p *toolPanel) refilter() {
	q := strings.ToLower(strings.TrimSpace(p.filter.Text()))
	keep := make([]bool, len(p.rows))
	for i, r := range p.rows {
		hit := q == "" && !p.foldedAway(i) || r.draft || q != "" && toolRowMatches(r, q)
		for k := i; hit && k >= 0 && !keep[k]; k = p.rows[k].parent {
			keep[k] = true
		}
	}
	p.shown = p.shown[:0]
	for i := range p.rows {
		if keep[i] {
			p.shown = append(p.shown, i)
		}
	}
	p.setCursor(0)
}

// toolRowMatches reports whether the name, a command line or the path of
// r contains q (lower case); a name and a place also in English, one of the
// default toolbars also as the window shows it.
func toolRowMatches(r toolRow, q string) bool {
	if matchesQuery(q, r.label(), r.englishLabel(), r.path, r.pathEN) || matchesQuery(q, r.def.Command...) {
		return true
	}
	named := r.def.Text != "" || r.def.Tip != ""
	return named && matchesQuery(q, shownLabel(r.def))
}

func (p *toolPanel) setCursor(i int) {
	p.cursor = max(min(i, len(p.shown)-1), 0)
	p.note = nil
	p.list.EnsureVisible(p.cursor)
}

// setRows shows rows, filtered as before; the cursor stays on the entry
// it was on, else at its position.
func (p *toolPanel) setRows(rows []toolRow) {
	old, ok := p.cursorRow()
	cur := p.cursor
	p.rows = rows
	p.refilter()
	p.setCursor(cur)
	if !ok {
		return
	}
	for i, k := range p.shown {
		if p.rows[k].samePlace(old) {
			p.setCursor(i)
			return
		}
	}
}

// toolPanelRows returns the rows of the toolbars as they are now
// (loadRows).
func (u *Window) toolPanelRows() []toolRow { return u.toolPanel.loadRows() }

// loadRows returns the rows of the document as they are now, with their
// icons; details becomes the most detail lines of any row.
func (p *toolPanel) loadRows() []toolRow {
	rows := p.doc.rows()
	p.details = 0
	for _, r := range rows {
		p.details = max(p.details, len(toolDetails(r)))
	}
	return rows
}

// moveKey moves the cursor for a cursor key.
func (p *toolPanel) moveKey(e key.Event) {
	page := p.list.PageRows()
	switch e.Name {
	case key.NameUpArrow:
		p.setCursor(p.cursor - 1)
	case key.NameDownArrow:
		p.setCursor(p.cursor + 1)
	case key.NamePageUp:
		p.setCursor(p.cursor - page)
	case key.NamePageDown:
		p.setCursor(p.cursor + page)
	case key.NameHome:
		p.setCursor(0)
	case key.NameEnd:
		p.setCursor(len(p.shown) - 1)
	}
}

// openToolPage shows the page Toolbars of the panel "Settings" with the
// focus in the table (in the field being edited); false if the page shown
// cannot be left (setSettingsPage).
func (u *Window) openToolPage(gtx layout.Context) bool {
	u.openSettingsPanel()
	if !u.setSettingsPage(gtx, setPageToolbars) {
		return false
	}
	u.setPanel.focusReq = false
	u.toolPanel.focusReq = true
	return true
}

// showMenuPage shows the page of panel p: as it was if it was left while
// the panel "Settings" stayed open (parked), else fresh.
func (u *Window) showMenuPage(p *toolPanel) {
	if p.show {
		return
	}
	p.show = true
	u.menuPage = p
	if s, ok := p.doc.(interface{ shown() }); ok {
		s.shown()
	}
	if p.parked {
		p.parked = false
		p.filter.Set(p.parkedFilter) // open: it is a stop of Tab
		p.setRows(p.loadRows())      // the entries may have changed meanwhile
	} else {
		p.rows = p.loadRows()
		p.filter.Set("")
		p.collapseTop()
		p.refilter()
	}
	p.drawn = false
	u.invalidate()
}

// leaveMenuPage hides the page of panel p for another page of the panel
// "Settings": a field or draft being edited is applied first; if it stays
// open, the page stays and leaveMenuPage reports false. The page keeps its
// filter and cursor (parked) until the panel closes.
func (u *Window) leaveMenuPage(p *toolPanel) bool {
	if p.edit.on && !u.leaveToolEdit(p) {
		return false
	}
	u.cancelToolDrag(p)
	u.cancelCmdDrag()
	text := p.filter.Text()
	u.hideMenuPage(p)
	p.parked, p.parkedFilter = true, text
	return true
}

// hideMenuPage hides the page of panel p. A field being edited and a draft
// are dropped (the panel "Settings" closes); the command list and an icon
// panel for an entry close.
func (u *Window) hideMenuPage(p *toolPanel) {
	u.cancelDraftOf(p)
	p.show = false
	p.edit = toolEdit{}
	p.drag = toolDrag{}
	p.cmdComp.Close()
	p.filter.Close()
	u.hideToolCmds() // it goes with the page
	if ip := &u.iconPanel; ip.show && ip.kind == iconForToolbar {
		ip.show, ip.toolOK = false, false // it goes with the page
		ip.browse.open = false
	}
	if u.menuPage == p {
		u.menuPage = nil
	}
	u.invalidate()
}

// escapeToolPanel clears the filter of panel p, or closes the panel
// "Settings" if it is empty.
func (u *Window) escapeToolPanel(gtx layout.Context, p *toolPanel) {
	if p.filter.Text() == "" {
		u.closeSettingsPanel(gtx)
		return
	}
	p.filter.Set("")
	p.refilter()
	gtx.Execute(key.FocusCmd{Tag: p.list.Tag()})
}

// toolPanelKeys are the keys of the lists that work in the panel: those
// running Keymap or Toolbars. The others would act on the hidden lister.
func (u *Window) toolPanelKeys() []binding {
	var bs []binding
	for _, b := range u.keys.list {
		if call, err := command.Parse(b.line); err == nil && panelCommand(call.Name) {
			bs = append(bs, b)
		}
	}
	return bs
}

// toolPanelEvents handles the input of panel p; called every frame.
func (u *Window) toolPanelEvents(gtx layout.Context, p *toolPanel) {
	if !p.show {
		p.drawn = false
		return
	}
	keys := u.keys.menus
	// Del edits the filter; moving and the menu work from there too.
	p.filter.Pass = append(menusPassKeys(keys), ctrlTabFilter(nil), ctrlFFilter(nil))
	p.filterOn = p.filter.Focused(gtx)
	for _, e := range p.filter.Update(gtx) {
		switch e.Kind {
		case dwidget.FilterChanged:
			p.refilter()
		case dwidget.FilterKey:
			p.moveKey(e.Key)
		case dwidget.FilterPass:
			u.runMenusKey(gtx, p, e.Key)
		case dwidget.FilterEscape:
			u.escapeToolPanel(gtx, p)
		case dwidget.FilterLeave:
			gtx.Execute(key.FocusCmd{Tag: p.list.Tag()})
		}
	}
	if !p.show {
		return
	}
	u.toolEditEvents(gtx, p) // before the editors take the keys
	if u.menu.IsOpen() || u.dlg.IsOpen() {
		p.list.Yield()
	}
	for _, ev := range p.list.Update(gtx, len(p.shown)) {
		in := ev.Index >= 0 && ev.Index < len(p.shown)
		switch ev.Kind {
		case dwidget.RowClicked:
			// A press while editing only takes the field, it drags nothing.
			p.drag.armed = !ev.Secondary && !p.edit.on
			if p.edit.on && !u.leaveToolEdit(p) {
				continue // the field stays with its reason
			}
			gtx.Execute(key.FocusCmd{Tag: p.list.Tag()})
			switch {
			case in:
				p.setCursor(ev.Index)
				if ev.Secondary {
					u.toolContextMenu(p, u.pointer)
				}
			case ev.Secondary: // the free area: New at the end
				u.toolFreeMenu(p, u.pointer)
			}
		case dwidget.RowActivated:
			if in && !p.edit.on {
				p.setCursor(ev.Index)
				u.startToolEdit(gtx, p)
			}
		case dwidget.RowDragged, dwidget.RowDragMoved, dwidget.RowDragEnded:
			u.toolDragEvent(p, ev)
		case dwidget.RowToggled:
			if !in || p.edit.on && !u.leaveToolEdit(p) {
				continue
			}
			gtx.Execute(key.FocusCmd{Tag: p.list.Tag()})
			k := p.shown[ev.Index]
			p.setFold(k, !p.isCollapsed(k))
		}
	}
	tag := p.list.Tag()
	k := func(name key.Name) event.Filter { return key.Filter{Focus: tag, Name: name} }
	filters := append([]event.Filter{key.FocusFilter{Target: tag},
		k(key.NameUpArrow), k(key.NameDownArrow), k(key.NameHome), k(key.NameEnd),
		k(key.NamePageUp), k(key.NamePageDown), k(key.NameEscape),
		k(key.NameLeftArrow), k(key.NameRightArrow),
		ctrlTabFilter(tag), ctrlFFilter(tag),
	}, bindingFilters(tag, keys)...)
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			p.focused = e.Focus
			if e.Focus && p.edit.on && p.edit.active && !u.leaveToolEdit(p) {
				p.focused = false // the field takes it back
			}
		case key.EditEvent:
			// Typing goes on in the filter, as in the lists.
			if t := printable(e.Text); t != "" {
				p.filter.Show(p.filter.Text() + t)
				p.refilter()
			}
		case key.Event:
			if e.State != key.Press {
				continue
			}
			switch {
			case e.Name == key.NameEscape && e.Modifiers == 0 && (u.cancelToolDrag(p) || u.cancelBarDrag()):
			case e.Name == key.NameEscape && e.Modifiers == 0:
				u.escapeToolPanel(gtx, p)
			case e.Modifiers == 0 && panelFixedKeys[e.Name]:
				p.moveKey(e)
			case e.Modifiers == 0 && foldKeys[e.Name]:
				p.foldKeyPress(e.Name == key.NameRightArrow)
			default:
				u.runMenusKey(gtx, p, e)
			}
		}
		if !p.show {
			return
		}
	}
	if p.show && p.focusReq {
		u.focusList = false
		if p.edit.on { // the field being edited
			p.focusReq = false
			p.edit.focusReq = true
			gtx.Execute(op.InvalidateCmd{})
			return
		}
		// The router drops the focus of a tag that was not in the last frame.
		if p.drawn {
			p.focusReq = false
			gtx.Execute(key.FocusCmd{Tag: tag})
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

// toolDetail is a line of the details below the table.
type toolDetail struct {
	label, value string
	icon         dwidget.ToolIcon
	err          bool
}

// toolDetails returns the details of row r: its fields, all command lines
// and why it is left out.
func toolDetails(r toolRow) []toolDetail {
	var ds []toolDetail
	field := func(label i18n.Msg, value string) {
		if value != "" {
			ds = append(ds, toolDetail{label: i18n.T(label), value: value})
		}
	}
	switch {
	case r.kind == toolKindToolbar:
		field("Name", r.name)
		if r.hidden {
			field("Hidden", i18n.T("yes: not shown in the window"))
		}
		if r.bottom {
			field("Position", i18n.T("bottom of the window"))
		}
		if r.sameRow {
			v := i18n.T("same as the toolbar before")
			if r.noRow {
				v = i18n.T("same as the toolbar before: none before it at the same position, so a row of its own")
			}
			field("Row", v)
		}
		if r.right {
			field("Align", i18n.T("right of its row"))
		}
		if r.placed {
			v := i18n.Tf("%d dp from the left edge", r.offset)
			if r.right {
				v = i18n.Tf("%d dp from the right edge", r.offset)
			}
			field("Offset", v)
		}
		if r.follows != "" {
			field("Buttons", i18n.Tf("default (%s), follows updates of DuxNav", r.follows))
		} else if _, ok := defaultToolbarNamed(r.name); ok {
			field("Buttons", i18n.T("changed; Reset to default brings back the default buttons"))
		}
	case r.raw != nil:
		field("As written", string(r.raw))
	case r.path != "": // a favorite
		field("Name", r.def.Text)
		field("Path", r.path)
		if r.def.Icon != "" {
			ds = append(ds, toolDetail{label: i18n.T("Icon"), value: r.def.Icon, icon: r.icon})
		}
	default:
		field("Text", r.def.Text)
		if r.def.Icon != "" {
			ds = append(ds, toolDetail{label: i18n.T("Icon"), value: r.def.Icon, icon: r.icon})
		}
		field("Tip", r.def.Tip)
		field("For", r.forText)
		for i, l := range r.def.Command {
			label := ""
			if i == 0 {
				label = i18n.T("Command")
			}
			ds = append(ds, toolDetail{label: label, value: l})
		}
	}
	if r.err != nil {
		for i, l := range strings.Split(i18n.ErrText(r.err), "\n") {
			label := ""
			if i == 0 {
				label = i18n.T("Error")
			}
			ds = append(ds, toolDetail{label: label, value: l, err: true})
		}
	}
	return ds
}

// toolPanelHint returns the line above the table: what is wrong with
// toolbars.json, "" if nothing.
func (u *Window) toolPanelHint() string {
	st := &u.toolbarsState
	if st.readErr != nil && st.kept {
		return i18n.Tf("%s cannot be read: %v. The toolbars stay as they were; editing is off until the file can be read again.", toolbarsFile, st.readErr)
	}
	if st.readErr != nil {
		return i18n.Tf("%s cannot be read: %v. The default toolbars are shown; editing is off.", toolbarsFile, st.readErr)
	}
	return leftOutHint(st.errCount())
}

// leftOutHint is the line above the table for n entries left out, "" for
// none.
func leftOutHint(n int) string {
	if n == 0 {
		return ""
	}
	return i18n.N(n, "%d entry is left out because of an error (Kind %s).", "%d entries are left out because of errors (Kind %s).",
		n, i18n.T(toolKindNames[toolKindError]))
}

// commentsNote says that a change loses the comments in file.
func commentsNote(file string) string {
	return i18n.Tf("%s has comments or trailing commas; they are lost when something is changed here.", file)
}

// toolPanelNote returns the line that says that comments in toolbars.json
// are lost by a change, "" if there are none.
func (u *Window) toolPanelNote() string {
	if st := &u.toolbarsState; st.exists && !st.plain && st.readErr == nil {
		return commentsNote(toolbarsFile)
	}
	return ""
}

// toolPanelPath returns the path shown in the title row.
func (u *Window) toolPanelPath() string {
	st := &u.toolbarsState
	if !st.exists {
		return i18n.Tf("Default toolbars (no %s)", toolbarsFile)
	}
	return st.path
}

// cellOf returns cell j of shown row i.
func (p *toolPanel) cellOf(th *theme.Theme, i, j int) dwidget.Cell {
	r := p.rows[p.shown[i]]
	col := p.cols[j]
	c := th.Fg
	switch {
	case r.err != nil:
		c = th.Error
	case col == toolColKind || r.hidden:
		c = th.FgDim
	}
	return dwidget.Cell{Text: r.cell(col), Color: c}
}

// tableRows returns the rows of the table as the list draws them.
func (p *toolPanel) tableRows(th *theme.Theme) dwidget.Rows {
	return dwidget.Rows{
		N:        len(p.shown),
		Cursor:   p.cursor,
		Focused:  p.focused,
		Selected: func(int) bool { return false },
		Cell:     func(i, j int) dwidget.Cell { return p.cellOf(th, i, j) },
		Icon: func(i, px int) dwidget.Icon {
			if ic := p.rows[p.shown[i]].icon; ic != nil {
				return ic(px, false)
			}
			return dwidget.Icon{}
		},
		Indent:   func(i int) int { return p.rows[p.shown[i]].depth },
		Expander: p.expanderOf,
		// Toolbars have no icon: their names stand left of their buttons'
		// icons, so the buttons read as in them. Neither have the problems
		// outside the entries.
		NoIcon: func(i int) bool { return p.rows[p.shown[i]].button < 0 },
	}
}

// layoutMenuPage draws the page of panel p in the panel "Settings": hint,
// note, filter, table, status and the details of the cursor row (or the
// fields being edited).
func (u *Window) layoutMenuPage(gtx layout.Context, p *toolPanel) layout.Dimensions {
	th := u.th
	size := gtx.Constraints.Max
	p.drawn = true
	p.origin = image.Point{} // the panel "Settings" adds where the page is
	rowH := gtx.Dp(th.BarHeight)
	inner := gtx
	inner.Constraints = layout.Exact(size)
	row := func(w func(gtx layout.Context)) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, rowH))
			w(gtx)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
	}
	gap := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(0, gtx.Dp(unit.Dp(6)))}
	})
	var children []layout.FlexChild
	above := 1 // the filter
	if h := p.doc.hint(); h != "" {
		above++
		children = append(children, row(func(gtx layout.Context) {
			th.Text(gtx, h, text.Start, th.Error)
		}), gap)
	}
	if n := p.doc.note(); n != "" {
		above++
		children = append(children, row(func(gtx layout.Context) {
			th.Text(gtx, n, text.Start, th.FgDim)
		}), gap)
	}
	// each row above the table followed by a gap
	p.tableY = above * (rowH + gtx.Dp(unit.Dp(6)))
	p.tableX = 0
	p.tableHeader = gtx.Dp(th.RowHeight) + gtx.Dp(4) // as ColumnList.RowTop
	children = append(children,
		row(func(gtx layout.Context) { p.filter.Layout(gtx, th, "") }),
		gap,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			p.list.Layout(gtx, th, p.tableRows(th))
			u.layoutToolDrag(gtx, p)
			theme.Frame(gtx, th.Border, gtx.Constraints.Max, gtx.Dp(1))
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}),
		gap,
		row(func(gtx layout.Context) {
			s, c := i18n.Tf("%d of %d entries", len(p.shown), len(p.rows)), th.FgDim
			switch {
			case p.edit.on:
				s = p.toolEditStatus()
			case u.fileDrop.on && u.fileDrop.panel && u.fileDrop.err != nil:
				s, c = i18n.ErrText(u.fileDrop.err), th.Fg
			case p.note != nil:
				s, c = i18n.ErrText(p.note), th.Fg
			}
			th.Text(gtx, s, text.Start, c)
		}),
	)
	labelW := p.labelWidth(gtx, th)
	if p.edit.on {
		children = append(children, u.toolFieldChildren(p, rowH, labelW)...)
		layout.Flex{Axis: layout.Vertical}.Layout(inner, children...)
		return layout.Dimensions{Size: size}
	}
	var ds []toolDetail
	if r, ok := p.cursorRow(); ok {
		ds = toolDetails(r)
	}
	for i := range p.details {
		children = append(children, row(func(gtx layout.Context) {
			if i >= len(ds) {
				return
			}
			d := ds[i]
			c := th.Fg
			if d.err {
				c = th.Error
			}
			lg := gtx
			lg.Constraints = layout.Exact(image.Pt(min(labelW, gtx.Constraints.Max.X), rowH))
			th.Text(lg, d.label, text.Start, th.FgDim)
			st := op.Offset(image.Pt(labelW, 0)).Push(gtx.Ops)
			defer st.Pop()
			vg := gtx
			vg.Constraints = layout.Exact(image.Pt(max(gtx.Constraints.Max.X-labelW, 0), rowH))
			if d.icon != nil {
				ic := d.icon
				x := dwidget.LayoutIcon(vg, th, func(px int) dwidget.Icon { return ic(px, false) })
				defer op.Offset(image.Pt(x, 0)).Push(gtx.Ops).Pop()
				vg.Constraints = layout.Exact(image.Pt(max(vg.Constraints.Max.X-x, 0), rowH))
			}
			th.Text(vg, d.value, text.Start, c)
		}))
	}
	layout.Flex{Axis: layout.Vertical}.Layout(inner, children...)
	return layout.Dimensions{Size: size}
}
