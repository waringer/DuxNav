package ui

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// The changes of the structure in the panel "Toolbars" (Toolbars REMOVE,
// UP, DOWN, DUPLICATE).
const (
	toolActRemove = iota
	toolActUp
	toolActDown
	toolActDuplicate
)

var toolStructArgs = [...]string{"REMOVE", "UP", "DOWN", "DUPLICATE"}

// toolNote is why the structure cannot change, as said in the status row.
// Notes can be compared.
type toolNote struct {
	msg  i18n.Msg
	file string // the file msg has a placeholder for; "" if it has none
}

func (n toolNote) in(text func(i18n.Msg) string) string {
	if n.file == "" {
		return text(n.msg)
	}
	return fmt.Sprintf(text(n.msg), n.file)
}

func (n toolNote) Error() string { return n.in(english) }

// ErrText is the note in the language of the interface (i18n.ErrText).
func (n toolNote) ErrText() string { return n.in(i18n.T) }

var (
	errToolTop      = toolNote{msg: "Already at the top."}
	errToolBottom   = toolNote{msg: "Already at the bottom."}
	errToolLastItem = toolNote{msg: "The last item of a menu cannot be removed; remove the menu."}
	errToolDupBar   = toolNote{msg: "Duplicate a button or a menu item, not a toolbar."}
	errToolOutside  = fixIn(toolbarsFile)
	errToolReadOnly = readOnly(toolbarsFile)
)

// fixIn is the note for an entry outside what the page of file edits.
func fixIn(file string) toolNote { return toolNote{"Fix it in %s.", file} }

// readOnly is the note while file cannot be read.
func readOnly(file string) toolNote { return toolNote{"%s cannot be read; editing is off.", file} }

// removeAt removes the entry at r with all below it; with apply false it
// only reports whether it can. The last item of a split button's menu
// takes the menu with it; that of another menu cannot go, nor can a good
// button become bad.
func (s *toolbarsState) removeAt(r toolRow, apply bool) error {
	switch {
	case r.bar < 0 || r.bar >= len(s.bars):
		return errToolOutside
	case r.button < 0:
		if apply {
			s.bars = slices.Delete(s.bars, r.bar, r.bar+1)
		}
		return nil
	case len(r.item) == 0:
		if apply {
			tb := &s.bars[r.bar]
			tb.buttons = slices.Delete(tb.buttons, r.button, r.button+1)
		}
		return nil
	}
	bs := &s.bars[r.bar].buttons[r.button]
	nb := cloneButton(bs.def)
	if err := removeItem(&nb, r.item, bs.err != nil); err != nil {
		return err
	}
	// A good button stays good; a bad one may stay bad while it is fixed.
	if err := checkToolButton(nb); bs.err == nil && err != nil {
		return err
	}
	if apply {
		bs.def, bs.err = nb, checkToolButton(nb)
	}
	return nil
}

// removeItem removes the item at path from button b, a copy; bad tells
// whether the button is bad already. The last item of a split button's
// menu takes the menu with it; that of another menu cannot go unless the
// button is bad, which keeps an empty menu to be fixed.
func removeItem(b *toolButton, path []int, bad bool) error {
	n := len(path) - 1
	parent, j := itemAt(b, path[:n]), path[n]
	switch {
	case len(parent.Menu) > 1:
		parent.Menu = slices.Delete(parent.Menu, j, j+1)
	case n == 0 && parent.Command != nil: // a split button becomes a button
		parent.Menu = nil
	case bad:
		parent.Menu = parent.Menu[:0]
	default:
		return errToolLastItem
	}
	return nil
}

// move moves the entry at r before its previous sibling (after its next
// one if down); with apply false it only reports whether it can. A button
// at the edge of its toolbar goes to the end (start) of the previous
// (next) toolbar that can be read; a menu item stays in its menu. It
// returns the new place.
func (s *toolbarsState) move(r toolRow, down, apply bool) (toolRow, error) {
	edge := errToolTop
	d := -1
	if down {
		edge, d = errToolBottom, 1
	}
	to := r
	to.item = slices.Clone(r.item)
	switch {
	case r.bar < 0 || r.bar >= len(s.bars):
		return r, errToolOutside
	case r.button < 0:
		to.bar = r.bar + d
		if to.bar < 0 || to.bar >= len(s.bars) {
			return r, edge
		}
		if apply {
			s.bars[r.bar], s.bars[to.bar] = s.bars[to.bar], s.bars[r.bar]
		}
		return to, nil
	case len(r.item) == 0:
		bs := s.bars[r.bar].buttons
		if k := r.button + d; k >= 0 && k < len(bs) {
			to.button = k
			if apply {
				bs[r.button], bs[k] = bs[k], bs[r.button]
			}
			return to, nil
		}
		n := r.bar + d
		for n >= 0 && n < len(s.bars) && s.bars[n].err != nil {
			n += d // a toolbar that cannot be read takes no buttons
		}
		if n < 0 || n >= len(s.bars) {
			return r, edge
		}
		to.bar, to.button = n, 0
		if !down {
			to.button = len(s.bars[n].buttons)
		}
		if apply {
			b := s.bars[r.bar].buttons[r.button]
			from := &s.bars[r.bar]
			from.buttons = slices.Delete(from.buttons, r.button, r.button+1)
			dst := &s.bars[n]
			dst.buttons = slices.Insert(dst.buttons, to.button, b)
		}
		return to, nil
	}
	bs := &s.bars[r.bar].buttons[r.button]
	nb := cloneButton(bs.def)
	item, err := moveItem(&nb, r.item, down)
	if err != nil {
		return r, err
	}
	to.item = item
	if apply {
		bs.def, bs.err = nb, checkToolButton(nb)
	}
	return to, nil
}

// moveItem moves the item at path of b, a copy, before its previous
// sibling (after its next one if down), in its menu; it returns its new
// path, or why it cannot (at the edge).
func moveItem(b *toolButton, path []int, down bool) ([]int, error) {
	edge, d := errToolTop, -1
	if down {
		edge, d = errToolBottom, 1
	}
	m := len(path) - 1
	menu := itemAt(b, path[:m]).Menu
	j := path[m]
	k := j + d
	if k < 0 || k >= len(menu) {
		return path, edge
	}
	menu[j], menu[k] = menu[k], menu[j]
	to := slices.Clone(path)
	to[m] = k
	return to, nil
}

// duplicateOf returns a copy of the button or menu item at r and the place
// right behind it, where addAt puts the copy; a toolbar has none.
func duplicateOf(r toolRow) (toolButton, toolRow, error) {
	if r.button < 0 {
		return toolButton{}, r, errToolDupBar
	}
	to := r
	to.item = slices.Clone(r.item)
	if n := len(to.item); n > 0 {
		to.item[n-1]++
	} else {
		to.button++
	}
	return cloneButton(r.def), to, nil
}

// toolChildren returns the entries that go with the entry at r: the
// buttons of a toolbar, the items of a menu.
func (s *toolbarsState) toolChildren(r toolRow) int {
	switch {
	case r.bar < 0 || r.bar >= len(s.bars):
		return 0
	case r.button < 0:
		return len(s.bars[r.bar].buttons)
	}
	return len(r.def.Menu)
}

// toolStructEnabled reports why act cannot be done on the cursor row of
// panel p; nil if it can.
func (u *Window) toolStructEnabled(p *toolPanel, act int) error {
	doc := p.doc
	r, ok := p.cursorRow()
	if !p.show || p.edit.on || !ok {
		return notHere(english(doc.title()) + " " + toolStructArgs[act])
	}
	if err := doc.locked(); err != nil {
		return err
	}
	switch act {
	case toolActRemove:
		return doc.removeAt(r, false)
	case toolActDuplicate:
		b, to, err := duplicateOf(r)
		if err != nil {
			return err
		}
		_, err = doc.addAt(b, to, false)
		return err
	}
	_, err := doc.move(r, act == toolActDown, false)
	return err
}

// toolStructAction does act on the cursor row of panel p; why it cannot
// is said in the status row. Removing a toolbar or menu with entries asks
// first.
func (u *Window) toolStructAction(gtx layout.Context, p *toolPanel, act int) {
	if err := u.toolStructEnabled(p, act); err != nil {
		p.note = err
		return
	}
	r, _ := p.cursorRow()
	doc := p.doc
	if act == toolActDuplicate {
		b, to, _ := duplicateOf(r)
		at, _ := doc.addAt(b, to, true)
		u.menuChanged(p)
		p.cursorTo(at)
		return
	}
	if act != toolActRemove {
		to, _ := doc.move(r, act == toolActDown, true)
		u.menuChanged(p)
		p.cursorTo(to)
		return
	}
	n := doc.children(r)
	if n == 0 {
		doc.removeAt(r, true)
		u.menuChanged(p)
		return
	}
	text := i18n.N(n, `Remove menu "%s" and its %d item?`, `Remove menu "%s" and its %d items?`, r.label(), n)
	if r.button < 0 {
		text = i18n.N(n, `Remove toolbar "%s" and its %d button?`, `Remove toolbar "%s" and its %d buttons?`, r.label(), n)
	}
	u.ask(dwidget.Dialog{
		Title:   i18n.T(doc.title()),
		Text:    text,
		Buttons: []string{i18n.T("Remove"), i18n.T("Cancel")},
		Cancel:  1,
	}, 1, func(res dwidget.DialogResult) {
		cur, ok := p.cursorRow()
		if res.Button != 0 || !ok || !cur.samePlace(r) || u.toolStructEnabled(p, act) != nil {
			return
		}
		doc.removeAt(r, true)
		u.menuChanged(p)
	})
}

// toolStructChanged shows and saves the changed toolbars (menuChanged).
func (u *Window) toolStructChanged() { u.menuChanged(&u.toolPanel) }

// menuChanged shows and saves the changed structure of the document of
// panel p; an icon panel for an entry loses its target, whose place may
// have moved.
func (u *Window) menuChanged(p *toolPanel) {
	p.doc.changed()
	u.iconPanel.toolOK = false
}

// runMenusKey runs key e of the section "menus" on page p (the table or its
// filter), Ctrl+Tab and Ctrl+F too; false if e is none of them. A Toolbars
// line with nothing to do says why in the status row (noteToolLine), as the
// fixed keys did; the command alone would stay silent.
func (u *Window) runMenusKey(gtx layout.Context, p *toolPanel, e key.Event) bool {
	if line, ok := lookupBinding(u.keys.menus, e); ok && u.commandDisabled(cmdTarget{p: u.pane(u.ws.Active)}, line) {
		u.noteToolLine(p, line)
		return true
	}
	return u.runSettingsKey(gtx, u.keys.menus, e)
}

// noteToolLine puts into the status row of page p why the Toolbars line,
// which has nothing to do there, cannot change, edit or add at the cursor
// row; other lines leave it as it is.
func (u *Window) noteToolLine(p *toolPanel, line string) {
	call, err := command.Parse(line)
	if err != nil || !strings.EqualFold(call.Name, "Toolbars") || len(call.Args) != 1 {
		return
	}
	a := call.Args[0]
	switch flag := strings.ToUpper(a.Value); {
	case a.Key == "NEW":
		if kind := slices.IndexFunc(toolNewArgs[:], func(s string) bool { return strings.EqualFold(s, a.Value) }); kind >= 0 {
			err = u.toolNewEnabled(p, kind)
		}
	case a.Key != "":
	case flag == "EDIT":
		if _, ok := p.cursorRow(); ok && !p.edit.on {
			err = p.doc.locked()
		}
	case flag == "ADD":
		err = u.toolNewEnabled(p, p.doc.newKinds()[0])
	default:
		if act := slices.Index(toolStructArgs[:], flag); act >= 0 {
			err = u.toolStructEnabled(p, act)
		}
	}
	if err != nil {
		p.note = err
	}
}

// menusPassKeys are the keys of the section "menus" (bs) that work in the
// filter of the pages too: those of filterPassKeys and the F keys with a
// modifier (Shift+F10, the row menu).
func menusPassKeys(bs []binding) []key.Filter {
	out := filterPassKeys(bs)
	for _, b := range bs {
		if b.mods != 0 && b.mods&(key.ModCtrl|key.ModAlt) == 0 && isFKey(b.name) {
			out = append(out, key.Filter{Name: b.name, Required: b.mods, Optional: b.optional})
		}
	}
	return out
}

// isFKey reports whether n is one of the keys F1 to F24.
func isFKey(n key.Name) bool {
	s := string(n)
	if len(s) < 2 || len(s) > 3 || s[0] != 'F' {
		return false
	}
	num, err := strconv.Atoi(s[1:])
	return err == nil && num >= 1 && num <= 24
}

// toolContextMenu opens the menu of the cursor row of panel p at pos.
func (u *Window) toolContextMenu(p *toolPanel, pos image.Point) {
	var b menuBuilder
	// A toolbar can be added wherever anything can.
	b.subItem(dwidget.MenuItem{Label: i18n.T("New"), Shortcut: shortcutIn(u.keys.menus, "Toolbars ADD"), Disabled: u.toolNewEnabled(p, p.doc.newKinds()[0]) != nil},
		func(b *menuBuilder) { u.toolNewMenu(p, b) })
	b.sep()
	u.pageItem(&b, dwidget.MenuItem{Label: i18n.T("Edit")}, u.keys.menus, "Toolbars EDIT")
	for _, item := range []struct {
		act   int
		label i18n.Msg
	}{
		{toolActUp, "Move up"},
		{toolActDown, "Move down"},
		{toolActDuplicate, "Duplicate"},
		{toolActRemove, "Remove"},
	} {
		u.pageItem(&b, dwidget.MenuItem{Label: i18n.T(item.label)}, u.keys.menus, "Toolbars "+toolStructArgs[item.act])
	}
	p.doc.rowMenu(&b)
	u.foldMenu(p, &b, true)
	if !noCommands(p.doc) {
		b.sep()
		u.pageItem(&b, dwidget.MenuItem{Label: i18n.T("Commands"), Checked: u.toolCmds.show}, u.keys.menus, "Toolbars COMMANDS")
	}
	u.openMenu(&b, pos)
}

// cursorPoint returns the window position below the name of the cursor
// row.
func (p *toolPanel) cursorPoint(gtx layout.Context, u *Window) image.Point {
	top, _ := p.list.RowTop(p.cursor, u.th, gtx)
	x := gtx.Dp(u.th.Pad) - p.list.ScrollX()
	return p.origin.Add(image.Pt(x+gtx.Dp(u.th.Pad), p.tableY+top+gtx.Dp(u.th.RowHeight)))
}
