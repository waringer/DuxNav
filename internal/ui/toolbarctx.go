package ui

import (
	"errors"
	"image"
	"reflect"
	"strings"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// toolbarNumber names a toolbar without a name.
const toolbarNumber i18n.Msg = "Toolbar %d"

// toolbarName returns the name of toolbar i of toolbars.json as menus show
// it: its name, else "Toolbar n" (its number in the file).
func (s *toolbarsState) toolbarName(i int) string {
	if n := s.bars[i].name; n != "" {
		return n
	}
	return i18n.Tf(toolbarNumber, i+1)
}

// toolbarsNamed returns the toolbars of toolbars.json that can be read and
// have the name, in any case.
func (s *toolbarsState) toolbarsNamed(name string) []int {
	var out []int
	for i, tb := range s.bars {
		if tb.err == nil && tb.name != "" && strings.EqualFold(tb.name, name) {
			out = append(out, i)
		}
	}
	return out
}

// toolbarShowBlocked reports why toolbars cannot be shown or hidden now:
// as for adding buttons (a running sequence holds its button by its place
// in the window), and without a readable file.
func (u *Window) toolbarShowBlocked() error {
	if u.toolbarsState.readErr != nil {
		return errToolUnreadable
	}
	return u.toolAddBlocked()
}

// changeToolbars changes the toolbars bars of toolbars.json with change;
// the toolbars and the file follow.
func (u *Window) changeToolbars(bars []int, change func(tb *toolbarState)) error {
	if err := u.toolbarShowBlocked(); err != nil {
		return err
	}
	st := &u.toolbarsState
	for _, i := range bars {
		if i < 0 || i >= len(st.bars) || st.bars[i].err != nil {
			return errToolOutside
		}
	}
	for _, i := range bars {
		change(&st.bars[i])
	}
	u.toolStructChanged()
	return nil
}

// setToolbarsHidden shows or hides the toolbars bars of toolbars.json.
func (u *Window) setToolbarsHidden(bars []int, hidden bool) error {
	return u.changeToolbars(bars, func(tb *toolbarState) { tb.hidden = hidden })
}

// The values of POSITION, ROW and ALIGN of Toolbar and Toolbars.
var (
	positionArgs = []string{posTop, posBottom}
	rowArgs      = []string{rowSame, rowNew}
	alignArgs    = []string{alignLeft, alignRight}
)

// canJoinRow reports whether "row": "same" would put toolbar bar of
// toolbars.json into another row: the readable toolbar before it in the
// file stands at the same position (as toolbarRows counts).
func (s *toolbarsState) canJoinRow(bar int) bool {
	if bar < 0 || bar >= len(s.bars) {
		return false
	}
	for i := bar - 1; i >= 0; i-- {
		if s.bars[i].err == nil {
			return s.bars[i].bottom == s.bars[bar].bottom
		}
	}
	return false
}

// setAlign puts tb at the right or the left of its row; a change of side
// drops its offset, so it follows its neighbours there.
func (tb *toolbarState) setAlign(right bool) {
	if tb.right != right {
		tb.right, tb.placed, tb.offset = right, false, 0
	}
}

// toolbarLayoutMenu adds the place of toolbar bar of toolbars.json to b:
// the submenus "Position" (Top, Bottom) and "Align" (Left, Right) with a
// check at its place and "Same row" with a check if it joins the row
// before it. add adds an item that does change, which arg says as argument
// of Toolbar and Toolbars; off greys all. "Same row" is grey too if it
// would change nothing, unless it is set.
func (u *Window) toolbarLayoutMenu(b *menuBuilder, bar int, off bool,
	add func(b *menuBuilder, it dwidget.MenuItem, arg string, change func(tb *toolbarState))) {
	st := &u.toolbarsState
	var tb toolbarState
	if !off {
		tb = st.bars[bar]
	}
	b.subItem(dwidget.MenuItem{Label: i18n.T("Position"), Disabled: off}, func(sb *menuBuilder) {
		add(sb, dwidget.MenuItem{Label: i18n.C("position", "Top"), Checked: !tb.bottom}, "POSITION="+posTop,
			func(tb *toolbarState) { tb.bottom = false })
		add(sb, dwidget.MenuItem{Label: i18n.C("position", "Bottom"), Checked: tb.bottom}, "POSITION="+posBottom,
			func(tb *toolbarState) { tb.bottom = true })
	})
	row := rowSame
	if tb.sameRow {
		row = rowNew
	}
	add(b, dwidget.MenuItem{Label: i18n.T("Same row"), Checked: tb.sameRow,
		Disabled: off || !tb.sameRow && !st.canJoinRow(bar)}, "ROW="+row,
		func(tb *toolbarState) { tb.sameRow = !tb.sameRow })
	b.subItem(dwidget.MenuItem{Label: i18n.T("Align"), Disabled: off}, func(sb *menuBuilder) {
		add(sb, dwidget.MenuItem{Label: i18n.C("align", "Left"), Checked: !tb.right}, "ALIGN="+alignLeft,
			func(tb *toolbarState) { tb.setAlign(false) })
		add(sb, dwidget.MenuItem{Label: i18n.C("align", "Right"), Checked: tb.right}, "ALIGN="+alignRight,
			func(tb *toolbarState) { tb.setAlign(true) })
	})
}

// setToolLayout changes the place of the toolbar of the cursor row of the
// panel (Toolbars what: POSITION, ROW or ALIGN) with change; why it cannot
// is said in the status row.
func (u *Window) setToolLayout(what string, change func(tb *toolbarState)) {
	bar, err := u.toolCursorBar(what)
	if err == nil {
		err = u.changeToolbars([]int{bar}, change)
	}
	if err != nil {
		u.toolPanel.note = err
	}
}

// toolCursorBar returns the toolbar of the cursor row of the panel
// "Toolbars", which Toolbars SHOW and POSITION (what) change, or why there
// is none.
func (u *Window) toolCursorBar(what string) (int, error) {
	p := &u.toolPanel
	st := &u.toolbarsState
	r, ok := p.cursorRow()
	switch {
	case !p.show || p.edit.on || !ok:
		return -1, notHere("Toolbars " + what)
	case st.readErr != nil:
		return -1, errToolReadOnly
	case r.bar < 0 || r.bar >= len(st.bars) || st.bars[r.bar].err != nil:
		return -1, errToolOutside
	}
	if err := u.toolbarShowBlocked(); err != nil {
		return -1, err
	}
	return r.bar, nil
}

// toggleToolShown shows or hides the toolbar of the cursor row of the
// panel; why it cannot is said in the status row.
func (u *Window) toggleToolShown() {
	bar, err := u.toolCursorBar("SHOW")
	if err == nil {
		err = u.setToolbarsHidden([]int{bar}, !u.toolbarsState.bars[bar].hidden)
	}
	if err != nil {
		u.toolPanel.note = err
	}
}

// toolbarContextMenu opens the menu of a right click on shown toolbar bar
// at pos (window coordinates). On shown button button (-1 for none) it
// starts with editing and removing it; then come each toolbar that can be
// read with a check to show or hide it, the place of toolbar bar
// (position, row, alignment) and the panel "Toolbars".
func (u *Window) toolbarContextMenu(pos image.Point, bar, button int) {
	var b menuBuilder
	st := &u.toolbarsState
	blocked := u.toolbarShowBlocked() != nil
	if button >= 0 {
		// No place: the default toolbar of a file that cannot be read.
		place, ok := st.viewPlace(bar, button)
		b.add(dwidget.MenuItem{Label: i18n.T("Edit..."), Disabled: !ok || u.toolButtonEditBlocked() != nil},
			func(gtx layout.Context) { u.editToolButton(gtx, place) })
		b.add(dwidget.MenuItem{Label: i18n.T("Duplicate"), Disabled: !ok || blocked},
			func(layout.Context) { u.duplicateToolButton(place) })
		b.add(dwidget.MenuItem{Label: i18n.T("Remove"), Disabled: !ok || blocked},
			func(layout.Context) { u.removeToolButton(place) })
		b.sep()
	}
	if st.readErr != nil && !st.kept { // the default toolbar: shown, not to be changed
		for i, tv := range u.toolbars {
			name := tv.def.Name
			if name == "" {
				name = i18n.Tf(toolbarNumber, i+1)
			}
			b.add(dwidget.MenuItem{Label: name, Checked: true, Disabled: true}, nil)
		}
	}
	for i, tb := range st.bars {
		if tb.err != nil {
			continue
		}
		empty := !slicesContainsGood(tb.buttons)
		b.add(dwidget.MenuItem{
			Label:    st.toolbarName(i),
			Checked:  !tb.hidden,
			Disabled: blocked || empty,
		}, func(layout.Context) {
			if err := u.setToolbarsHidden([]int{i}, !st.bars[i].hidden); err != nil {
				u.showError(i18n.T("Toolbars"), i18n.ErrText(err))
			}
		})
	}
	b.sep()
	// The place of the toolbar clicked on; none for the default toolbar.
	fileBar, ok := -1, false
	if sbs := st.shownBars(); bar >= 0 && bar < len(sbs) {
		fileBar, ok = sbs[bar].bar, true
	}
	// Not as commands: Toolbar takes a name, which this one may lack or share.
	u.toolbarLayoutMenu(&b, fileBar, !ok || blocked, func(b *menuBuilder, it dwidget.MenuItem, _ string, change func(tb *toolbarState)) {
		b.add(it, func(layout.Context) {
			if err := u.changeToolbars([]int{fileBar}, change); err != nil {
				u.showError(i18n.T("Toolbars"), i18n.ErrText(err))
			}
		})
	})
	u.cmdItem(&b, dwidget.MenuItem{Label: i18n.T("Toolbars...")}, u.toolbarTarget(), "Toolbars")
	b.trimSep()
	u.openMenu(&b, pos)
}

// toolButtonEditBlocked reports why a button of a toolbar cannot be edited
// from its menu now: the file cannot be read, or the panel edits or adds
// an entry.
func (u *Window) toolButtonEditBlocked() error {
	st := &u.toolbarsState
	switch {
	case st.readErr != nil:
		return errToolUnreadable
	case u.toolPanel.edit.on || st.draft != nil:
		return errToolEditing
	}
	return nil
}

// buttonRow returns the button at place of toolbarsState as a row of the
// panel; false if there is none.
func (s *toolbarsState) buttonRow(place toolRow) (toolRow, bool) {
	if place.bar < 0 || place.bar >= len(s.bars) || place.button < 0 ||
		place.button >= len(s.bars[place.bar].buttons) || len(place.item) > 0 {
		return toolRow{}, false
	}
	def := s.bars[place.bar].buttons[place.button].def
	return toolRow{kind: buttonKind(def), def: def, bar: place.bar, button: place.button}, true
}

// editToolButton opens the panel "Toolbars" with the cursor on the button
// at place and starts editing it; a filter that hides it is cleared.
func (u *Window) editToolButton(gtx layout.Context, place toolRow) {
	if err := u.toolButtonEditBlocked(); err != nil {
		u.showError(i18n.T("Toolbars"), i18n.ErrText(err))
		return
	}
	if !u.openToolPage(gtx) {
		return
	}
	p := &u.toolPanel
	if !p.cursorTo(place) {
		p.filter.Set("")
		p.refilter()
		if !p.cursorTo(place) {
			return
		}
	}
	u.startToolEdit(gtx, p)
}

// duplicateToolButton puts a copy of the button at place (a menu with its
// items) right behind it; why it cannot is shown as an error.
func (u *Window) duplicateToolButton(place toolRow) {
	st := &u.toolbarsState
	r, ok := st.buttonRow(place)
	if !ok {
		return
	}
	if err := u.toolbarShowBlocked(); err != nil {
		u.showError(i18n.T("Toolbars"), i18n.ErrText(err))
		return
	}
	b, to, err := duplicateOf(r)
	if err == nil {
		_, err = st.addAt(b, to, true)
	}
	if err != nil {
		u.showError(i18n.T("Toolbars"), i18n.ErrText(err))
		return
	}
	u.toolStructChanged()
}

// removeToolButton asks whether to remove the button at place (a menu
// with its items) and does; not if the toolbars are blocked by then or the
// button changed meanwhile.
func (u *Window) removeToolButton(place toolRow) {
	st := &u.toolbarsState
	r, ok := st.buttonRow(place)
	if !ok {
		return
	}
	if err := u.toolbarShowBlocked(); err != nil {
		u.showError(i18n.T("Toolbars"), i18n.ErrText(err))
		return
	}
	text := i18n.Tf(`Remove button "%s"?`, shownLabel(r.def))
	if n := st.toolChildren(r); n > 0 {
		text = i18n.N(n, `Remove menu "%s" and its %d item?`, `Remove menu "%s" and its %d items?`, shownLabel(r.def), n)
	}
	u.ask(dwidget.Dialog{
		Title:   i18n.T("Toolbars"),
		Text:    text,
		Buttons: []string{i18n.T("Remove"), i18n.T("Cancel")},
		Cancel:  1,
	}, 1, func(res dwidget.DialogResult) {
		if res.Button != 0 || u.toolbarShowBlocked() != nil {
			return
		}
		cur, ok := st.buttonRow(place)
		if !ok || !reflect.DeepEqual(cur.def, r.def) || st.removeAt(place, false) != nil {
			return
		}
		st.removeAt(place, true)
		u.toolStructChanged()
	})
}

// slicesContainsGood reports whether a toolbar has a good button, one the
// window shows.
func slicesContainsGood(bs []buttonState) bool {
	for _, b := range bs {
		if b.err == nil {
			return true
		}
	}
	return false
}

const toolbarCmd = "Toolbar"

// registerToolbarCommand registers Toolbar NAME=<name> [SHOW=on|off|toggle]
// [POSITION=top|bottom] [ROW=same|new] [ALIGN=left|right]: shows or hides
// the toolbars of that name, puts them at the top or bottom, into the row
// before them or a row of their own and at the left or right; without
// SHOW, POSITION, ROW and ALIGN it toggles them. ROW=same is set even
// where it changes nothing yet.
func registerToolbarCommand(r *command.Registry[*cmdCtx]) {
	r.Register(command.Spec[*cmdCtx]{
		Name: toolbarCmd,
		Args: []command.ArgSpec{
			{Name: "NAME", Kind: command.String, Suggest: suggestToolbar},
			{Name: "SHOW", Kind: command.Enum, Values: switchArg},
			{Name: "POSITION", Kind: command.Enum, Values: positionArgs},
			{Name: "ROW", Kind: command.Enum, Values: rowArgs},
			{Name: "ALIGN", Kind: command.Enum, Values: alignArgs},
		},
		CheckArgs: func(a command.Args) error {
			if a.String("NAME") == "" {
				return errors.New("NAME=<name> is required")
			}
			return nil
		},
		Run: func(c *cmdCtx, a command.Args) error {
			u := c.u
			st := &u.toolbarsState
			name := a.String("NAME")
			bars := st.toolbarsNamed(name)
			if len(bars) == 0 {
				return i18n.Errorf(`no toolbar "%s" in %s`, name, toolbarsFile)
			}
			// A toggle follows the first of them: all end up alike.
			pos, row, align := a.String("POSITION"), a.String("ROW"), a.String("ALIGN")
			setShow := a.Has("SHOW") || pos == "" && row == "" && align == ""
			show := switched(!st.bars[bars[0]].hidden, a.String("SHOW"))
			return u.changeToolbars(bars, func(tb *toolbarState) {
				if setShow {
					tb.hidden = !show
				}
				if pos != "" {
					tb.bottom = pos == posBottom
				}
				if row != "" {
					tb.sameRow = row == rowSame
				}
				if align != "" {
					tb.setAlign(align == alignRight)
				}
			})
		},
		Enabled: func(c *cmdCtx, a command.Args) error {
			if len(c.u.toolbarsState.toolbarsNamed(a.String("NAME"))) == 0 || c.u.toolbarShowBlocked() != nil {
				return notHere(toolbarCmd)
			}
			return nil
		},
	})
}
