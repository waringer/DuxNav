package ui

import (
	"image"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// The pages of the key panel (setPageKeyboard and setPageMouse of the
// panel "Settings") and the sections each shows.
const (
	pageKeys = iota
	pageMouse
)

var (
	pageArgs     = [...]string{"keyboard", "mouse"}
	pageSections = [...][]string{{"list", "tree", "keys", "menus"}, {"mouse"}}
)

// keyPanel is the state of the pages Keyboard and Mouse of the panel
// "Settings" (Keymap): the keys of the lists and the tree, and the clicks.
type keyPanel struct {
	show     bool // the panel "Settings" shows one of the pages
	list     *dwidget.ColumnList
	filter   dwidget.FilterField
	filterOn bool     // the filter field had the focus in the last frame
	rows     []keyRow // all rows, sorted
	shown    []int    // the rows that pass the filter
	cursor   int      // index into shown
	sortCol  int
	sortDesc bool
	focused  bool // the table has the focus
	drawn    bool // the table was laid out in the last frame
	focusReq bool

	// parked: another page of the open panel "Settings" is shown; the key
	// pages keep their state (parkedFilter is the text of the filter).
	parked       bool
	parkedFilter string

	btns     [len(keyPanelButtons)]dwidget.Button
	mode     keyMode
	target   keyRow   // the row whose key is recorded; when adding only area and sec
	adding   bool     // the recorded key is added, its command line follows
	cand     keyCombo // keyConflict: the recorded key
	candLine string   // keyConflict: what it runs now
	capErr   string   // why the last recorded key cannot be bound
	edit     rowEdit
	cmdSug   pathSuggest // path suggestions of the command cell
	cmdQuery cmdQuery    // what the command cell asked last
	origin   image.Point // of the panel in the window
	tableY   int         // top of the table in the panel, px

	// The pages: the fields above are those of the page shown; other
	// holds the other one's.
	page  int
	other pageState

	// Recording a click (page Mouse): the field to click into; a primary
	// click waits for a second one until clickDue.
	clickTag   int
	clickWait  bool
	clickDue   time.Time
	clickAt    time.Duration // time of the first click
	clickMods  key.Modifiers
	clickWoken bool
	clickRect  image.Rectangle // the field in the capture view, for tests
}

// pageState is what a page of the key panel keeps while the other one is
// shown.
type pageState struct {
	list     *dwidget.ColumnList
	filter   string
	rows     []keyRow
	shown    []int
	cursor   int
	sortCol  int
	sortDesc bool
}

// lists returns the tables of both pages.
func (p *keyPanel) lists() [2]*dwidget.ColumnList {
	return [2]*dwidget.ColumnList{p.list, p.other.list}
}

// keyMode is what the key panel does with the next key.
type keyMode uint8

const (
	keyView     keyMode = iota
	keyCapture          // records the next key
	keyConflict         // the recorded key is bound: Enter replaces, Esc cancels
)

// The buttons of the key panel, in the order of keyPanelAction, and the
// arguments of Keymap that run them (keys of section "keys").
var (
	keyPanelButtons   = [...]i18n.Msg{"Change key", "Edit", "Add", "Remove", "Reset"}
	mousePanelButtons = [...]i18n.Msg{"Change click", "Edit", "Add", "Remove", "Reset"}
	keyPanelArgs      = [...]string{"CHANGE", "EDIT", "ADD", "REMOVE", "RESET"}
)

// defaultKeysBindings are the default keys of the key panel (section
// "keys"); the cursor keys, Esc and typing stay fixed (panelFixedKeys).
var defaultKeysBindings = []binding{
	{key.NameReturn, 0, 0, "Keymap CHANGE"},
	{key.NameEnter, 0, 0, "Keymap CHANGE"},
	{key.NameF2, 0, 0, "Keymap EDIT"},
	{key.NameInsert, 0, 0, "Keymap ADD"},
	{key.NameDeleteForward, 0, 0, "Keymap REMOVE"},
	{"R", key.ModShortcut, 0, "Keymap RESET"},
	{key.NameF10, key.ModShift, 0, "Keymap MENU"},
	{"B", key.ModShortcut | key.ModShift, 0, "Toolbars"},
	{",", key.ModShortcut, 0, "Settings"},
}

const (
	keyActChange = iota
	keyActEdit
	keyActAdd
	keyActRemove
	keyActReset
)

// The columns of the table; the cells of a row being edited.
const (
	keyColArea = iota
	keyColKey
	keyColCommand
)

func (p *keyPanel) init() {
	table := func(areaW unit.Dp) *dwidget.ColumnList {
		l := dwidget.NewColumnList([]dwidget.Column{
			{Width: areaW, MinWidth: 40},
			{Width: 150, MinWidth: 60},
			{Width: 360, MinWidth: 80},
			{Width: 260, MinWidth: 60},
		})
		l.FixedCols = 4 // the cells go by position
		l.CellNav = true
		l.EditCol = keyColCommand
		l.CompleteCol = keyColCommand
		return l
	}
	p.list, p.other.list = table(70), table(120)
	p.setTitles()
}

// setTitles names the columns of both tables in the language of the
// interface.
func (p *keyPanel) setTitles() {
	for i, l := range p.lists() {
		title := i18n.T("Key")
		if (i == 0) == (p.page == pageMouse) {
			title = i18n.T("Click")
		}
		for j, s := range []string{i18n.T("Area"), title, i18n.T("Command"), i18n.T("Source")} {
			l.Columns[j].Title = s
		}
	}
}

// keyPageLanguage gives the key pages their texts anew; the cursor stays on
// its key, and a row being edited stays open with what was typed.
func (u *Window) keyPageLanguage() {
	p := &u.keyPanel
	p.setTitles()
	p.capErr = "" // in the language before
	if t := &p.target; p.mode != keyView && t.sec != "" {
		if t.sec == "mouse" {
			t.area = targetLabel(t.target, i18n.T)
		} else {
			t.area = areaOf(t.sec)
		}
		if t.key != "" && t.source != keySrcError {
			t.area, t.key = rowLabels(t.sec, t.combo)
		}
	}
	if p.edit.on && p.list.Renaming() { // no event may have stored it yet
		text, _ := p.list.RenameText()
		u.storeCell(text)
	}
	cur, ok := p.cursorRow()
	for i := range p.rows {
		r := &p.rows[i]
		if was := r.key; r.source != keySrcError {
			r.area, r.key = rowLabels(r.sec, r.combo)
			if p.edit.on && p.edit.row.source == r.source && p.edit.row.sameKey(*r) && p.edit.key == was {
				p.edit.key = r.key
				if p.edit.cell == keyColKey && p.list.Renaming() {
					p.list.StartRename(p.edit.idx, r.key, utf8.RuneCountInString(r.key))
				}
			}
		} else if r.sec == "mouse" {
			r.area = targetLabel(r.target, i18n.T)
		} else {
			r.area = areaOf(r.sec)
		}
	}
	if p.edit.on { // the rows keep their order: the editor stands at its row
		return
	}
	p.sortRows()
	p.refilter()
	if ok {
		p.cursorToRow(cur)
	}
}

// cursorToRow puts the cursor on the row that was r before the rows were
// built or sorted anew.
func (p *keyPanel) cursorToRow(r keyRow) {
	for i, k := range p.shown {
		if o := p.rows[k]; o.sameKey(r) && o.source == r.source && o.line == r.line {
			p.setCursor(i)
			return
		}
	}
}

// initKeyCompletion lets the command cell of the key panel show the
// completions of its last query, paths included.
func (u *Window) initKeyCompletion() {
	p := &u.keyPanel
	p.cmdSug.show = func(paths []dwidget.Suggestion) {
		from, to, items := cmdCompletions(p.cmdQuery.c, paths)
		if line := p.cmdQuery.line; len(items) == 1 && to <= len(line) &&
			strings.EqualFold(strings.TrimSpace(items[0].Text), strings.TrimSpace(line[from:to])) {
			items = nil // only what is typed already: ↓ ↑ Tab keep moving
		}
		p.list.SetRenameCompletions(from, to, items)
	}
	p.cmdSug.active = func() bool {
		line, caret := p.list.RenameLine()
		return p.show && p.edit.on && p.edit.cell == keyColCommand && p.list.Renaming() &&
			p.list.RenameSeq() == p.cmdQuery.seq && line == p.cmdQuery.line && caret == p.cmdQuery.caret
	}
}

// keyPanelStatus is the text left of the buttons: the syntax of the
// command typed in the command cell being edited, else how many of the
// rows are shown.
func (u *Window) keyPanelStatus() string {
	p := &u.keyPanel
	if p.edit.on && p.edit.cell == keyColCommand && p.list.Renaming() {
		line, _ := p.list.RenameLine()
		if s := commandSyntax(line); s != "" {
			return s
		}
	}
	if p.page == pageMouse {
		return i18n.Tf("%d of %d clicks", len(p.shown), len(p.rows))
	}
	return i18n.Tf("%d of %d keys", len(p.shown), len(p.rows))
}

// completeKeyCell answers a query of the command cell: names, arguments
// and, listed in the background, paths relative to the active lister. In
// the areas "Keys" and "Menus" only the commands of the panels are allowed,
// so only they are offered as the name.
func (u *Window) completeKeyCell(gtx layout.Context) {
	p := &u.keyPanel
	line, caret, ok := p.list.RenameQuery()
	if !ok {
		return
	}
	c := u.completeCmd(line, caret)
	if panelSection(p.edit.sec) && !strings.ContainsAny(strings.TrimLeft(line[:caret], " \t"), " \t") {
		c.Items = slices.DeleteFunc(c.Items, func(it command.Candidate) bool {
			return !panelCommand(strings.TrimSpace(it.Text))
		})
	}
	p.cmdQuery = cmdQuery{line: line, caret: caret, seq: p.list.RenameSeq(), c: c}
	ap := u.pane(u.ws.Active)
	u.suggestCmdPaths(&p.cmdSug, c, ap.l.Path, u.otherFolder(ap.idx), ap.l.Visibility())
	gtx.Execute(op.InvalidateCmd{})
}

// setPage shows page (pageKeys, pageMouse) with its filter, cursor and
// sort as left; not while a key is recorded or a row edited. It reports
// whether the page is shown.
func (u *Window) setPage(page int) bool {
	p := &u.keyPanel
	if page == p.page {
		return true
	}
	if p.mode != keyView || p.edit.on {
		return false
	}
	cur := pageState{p.list, p.filter.Text(), p.rows, p.shown, p.cursor, p.sortCol, p.sortDesc}
	o := p.other
	p.list, p.rows, p.shown, p.cursor, p.sortCol, p.sortDesc = o.list, o.rows, o.shown, o.cursor, o.sortCol, o.sortDesc
	p.other, p.page = cur, page
	p.filter.Set(o.filter) // open: it is a stop of Tab
	p.list.StopRename()
	u.refreshKeyRows("", "") // the keys may have changed meanwhile
	p.focusReq = true
	p.drawn = false // the focus waits for the other table to be drawn
	u.invalidate()
	return true
}

// switchPage shows page as the list of pages of the panel "Settings" and
// Keymap PAGE do: a row being edited is applied first, as by a click
// elsewhere; if it has an error or asks, it stays open and the page stays.
// Not while a key or click is recorded.
func (u *Window) switchPage(gtx layout.Context, page int) bool {
	p := &u.keyPanel
	if page == p.page {
		return true
	}
	if p.mode != keyView {
		return false
	}
	if !u.leaveRowEdit(gtx) {
		return false
	}
	return u.setPage(page)
}

// cursorRow returns the row at the cursor.
func (p *keyPanel) cursorRow() (keyRow, bool) {
	if p.cursor < 0 || p.cursor >= len(p.shown) {
		return keyRow{}, false
	}
	return p.rows[p.shown[p.cursor]], true
}

func (p *keyPanel) setCursor(i int) {
	p.cursor = max(min(i, len(p.shown)-1), 0)
	p.list.EnsureVisible(p.cursor)
}

// moveKey moves the cursor for a cursor key.
func (p *keyPanel) moveKey(e key.Event) {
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

// openKeyPanel opens the panel "Settings" on the key page shown last,
// with the focus on its table (Keymap, Ctrl+K).
func (u *Window) openKeyPanel(gtx layout.Context) {
	u.openKeyPageAt(gtx, u.keyPanel.page)
}

// openKeyPageAt opens the panel "Settings" on key page page with the focus
// on its table; as switchPage, a row being edited is applied first.
func (u *Window) openKeyPageAt(gtx layout.Context, page int) {
	u.openSettingsPanel()
	if u.setSettingsPage(gtx, setPageKeyboard+page) {
		u.setPanel.focusReq = false
		u.keyPanel.focusReq = true
	}
}

// showKeyPage shows key page page in the panel "Settings": with all keys,
// filter and cursor fresh if no key page was shown, else as switchPage.
// It reports whether the page is shown.
func (u *Window) showKeyPage(gtx layout.Context, page int) bool {
	p := &u.keyPanel
	if p.show {
		return u.switchPage(gtx, page)
	}
	if p.parked { // back from another page of the panel: as it was
		p.parked, p.show = false, true
		p.filter.Set(p.parkedFilter)
		if page != p.page {
			u.setPage(page)
		} else {
			u.refreshKeyRows("", "") // the keys may have changed meanwhile
		}
		p.drawn = false
		u.invalidate()
		return true
	}
	if page != p.page { // the tables go with the pages
		p.list, p.other.list = p.other.list, p.list
		p.page = page
	}
	p.show = true
	p.mode, p.edit = keyView, rowEdit{}
	p.list.StopRename()
	p.other = pageState{list: p.other.list} // fresh on its next switch
	p.rows = keymapRows(u.keys, &u.keymapState, p.page)
	p.sortCol, p.sortDesc = 0, false
	p.sortRows()
	p.filter.Set("") // open: it is a stop of Tab
	p.refilter()
	p.drawn = false
	u.invalidate()
	return true
}

// leaveKeyPage hides the key pages for another page of the panel
// "Settings": a row being edited is applied first; if it stays open, or a
// key is recorded, the page stays and leaveKeyPage reports false. The key
// pages keep their state (parked) until the panel closes.
func (u *Window) leaveKeyPage(gtx layout.Context) bool {
	p := &u.keyPanel
	if p.mode != keyView {
		return false
	}
	if !u.leaveRowEdit(gtx) {
		return false
	}
	text := p.filter.Text()
	u.hideKeyPage()
	p.parked, p.parkedFilter = true, text
	return true
}

// hideKeyPage hides the key pages; a recording or a row being edited is
// dropped (the panel "Settings" closes).
func (u *Window) hideKeyPage() {
	p := &u.keyPanel
	p.show = false
	p.mode, p.edit = keyView, rowEdit{}
	p.list.StopRename()
	p.filter.Close()
	u.invalidate()
}

// escapeKeyPanel clears the filter, or closes the panel "Settings" if it
// is empty.
func (u *Window) escapeKeyPanel(gtx layout.Context) {
	p := &u.keyPanel
	if p.filter.Text() == "" {
		u.closeSettingsPanel(gtx)
		return
	}
	p.filter.Set("")
	p.refilter()
	gtx.Execute(key.FocusCmd{Tag: p.list.Tag()})
}

// registerKeymapCommand registers Keymap: open or close the key panel, or
// run one of its actions on the cursor row (the keys of section "keys").
func registerKeymapCommand(r *command.Registry[*cmdCtx]) {
	r.Register(command.Spec[*cmdCtx]{
		Name: "Keymap",
		Args: append(flags(append([]string{"CLOSE", "MENU"}, keyPanelArgs[:]...)...),
			command.ArgSpec{Name: "PAGE", Kind: command.Enum, Values: []string{pageArgs[pageKeys], pageArgs[pageMouse], "toggle"}}),
		CheckArgs: func(a command.Args) error {
			// None opens the panel; Run does only one of them.
			if a.Len() > 1 {
				_, err := one("Keymap", a, append([]string{"CLOSE", "MENU", "PAGE"}, keyPanelArgs[:]...)...)
				return err
			}
			return nil
		},
		Run: func(c *cmdCtx, a command.Args) error {
			u := c.u
			if a.Has("CLOSE") {
				if u.keyPanel.show {
					u.closeSettingsPanel(c.gtx)
				}
				return nil
			}
			if a.Has("PAGE") {
				page := 1 - u.keyPanel.page // toggle
				for i, name := range pageArgs {
					if strings.EqualFold(a.String("PAGE"), name) {
						page = i
					}
				}
				u.openKeyPageAt(c.gtx, page)
				return nil
			}
			what, act := keymapAction(a)
			switch {
			case what == "":
				u.openKeyPanel(c.gtx)
			case what == "MENU":
				p := &u.keyPanel
				u.keyContextMenu(p.cellPoint(c.gtx, u.th, p.cursor, keyColKey))
			default:
				u.keyPanelAction(c.gtx, act)
			}
			return nil
		},
		Enabled: func(c *cmdCtx, a command.Args) error {
			what, act := keymapAction(a)
			p := &c.u.keyPanel
			if a.Has("PAGE") && p.show && p.mode != keyView {
				return notHere("Keymap PAGE") // not while recording
			}
			if what == "" || a.Has("CLOSE") {
				return nil
			}
			if !c.u.keyPanel.show || what != "MENU" && !c.u.keyActionEnabled(act) {
				return notHere("Keymap " + what)
			}
			return nil
		},
	})
}

// keymapAction returns the panel action that a names (keyAct…): its
// argument, "MENU" for the context menu, or "" for none.
func keymapAction(a command.Args) (string, int) {
	if a.Has("MENU") {
		return "MENU", -1
	}
	for act, arg := range keyPanelArgs {
		if a.Has(arg) {
			return arg, act
		}
	}
	return "", -1
}
