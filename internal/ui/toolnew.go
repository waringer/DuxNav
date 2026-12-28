package ui

import (
	"errors"
	"image"
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// The kinds of entries the panel "Toolbars" adds (Toolbars NEW=...).
const (
	toolNewToolbar = iota
	toolNewButton
	toolNewMenu
	toolNewSeparator
	toolNewItem
	toolNewSubmenu
)

var toolNewArgs = [...]string{"toolbar", "button", "menu", "separator", "item", "submenu"}

var toolNewLabels = [...]string{"Toolbar", "Button", "Menu button", "Separator", "Item", "Submenu"}

// newLabeler is a menuDoc that names its kinds in the menu "New" itself.
type newLabeler interface{ newLabel(kind int) string }

// toolNewLabel returns the label of kind in the menu "New" of doc.
func toolNewLabel(doc menuDoc, kind int) string {
	if l, ok := doc.(newLabeler); ok {
		return l.newLabel(kind)
	}
	return toolNewLabels[kind]
}

const (
	errToolNeedBar    toolNote = "Buttons go into a toolbar."
	errToolNeedButton toolNote = "Items go into the menu of a button."
)

// The fields of the first item of a new menu.
const (
	toolFieldItemText    = "Item text"
	toolFieldItemCommand = "Item command"
)

// toolFieldPath returns the field of an entry that field name edits and
// the path of the item it is in, relative to the row: the fields of the
// first item of a new menu are those of item 0.
func toolFieldPath(name string) (string, []int) {
	switch name {
	case toolFieldItemText:
		return toolFieldText, []int{0}
	case toolFieldItemCommand:
		return toolFieldCommand, []int{0}
	}
	return name, nil
}

// inMenu reports whether an entry of kind goes into a menu at cur; a
// separator does on a row of a menu.
func inMenu(cur toolRow, ok bool, kind int) bool {
	switch kind {
	case toolNewItem, toolNewSubmenu:
		return true
	case toolNewSeparator:
		return ok && len(cur.item) > 0
	}
	return false
}

// newPlace returns where an entry of kind goes for the cursor row cur (ok
// false for none): into a row that can take it as its first child, else
// after it. It says why if it cannot go there.
func (s *toolbarsState) newPlace(cur toolRow, ok bool, kind int) (toolRow, error) {
	at := toolRow{bar: cur.bar, button: -1}
	switch {
	case kind == toolNewToolbar:
		at.bar = 0
		if ok && cur.bar >= 0 {
			at.bar = cur.bar + 1
		}
		return at, nil
	case !ok || cur.bar < 0 || cur.bar >= len(s.bars):
		if inMenu(cur, ok, kind) {
			return at, errToolNeedButton
		}
		return at, errToolNeedBar
	case s.bars[cur.bar].err != nil:
		return at, errToolOutside
	case !inMenu(cur, ok, kind):
		at.button = 0
		if cur.button >= 0 {
			at.button = cur.button + 1
		}
		return at, nil
	case cur.button < 0:
		return at, errToolNeedButton
	}
	at.button = cur.button
	bs := s.bars[cur.bar].buttons[cur.button]
	switch {
	case !bs.decoded:
		return at, errToolOutside
	case len(cur.item) == 0 && bs.def.Separator:
		return at, errToolNeedButton
	case len(cur.item) == 0: // the first item of its menu, a new one if none
		at.item = []int{0}
		return at, nil
	}
	b := bs.def
	if itemAt(&b, cur.item).Menu != nil { // a submenu: its first item
		at.item = append(slices.Clone(cur.item), 0)
		return at, nil
	}
	at.item = slices.Clone(cur.item)
	at.item[len(at.item)-1]++
	return at, nil
}

// endPlace returns where an entry of kind goes at the end: a toolbar after
// the last, a button or separator at the end of the last toolbar; items
// need the menu of a button.
func (s *toolbarsState) endPlace(kind int) (toolRow, error) {
	n := len(s.bars)
	switch {
	case kind == toolNewToolbar:
		return toolRow{bar: n, button: -1}, nil
	case inMenu(toolRow{}, false, kind):
		return toolRow{button: -1}, errToolNeedButton
	case n == 0:
		return toolRow{button: -1}, errToolNeedBar
	case s.bars[n-1].err != nil:
		return toolRow{bar: n - 1, button: -1}, errToolOutside
	}
	return toolRow{bar: n - 1, button: len(s.bars[n-1].buttons)}, nil
}

// newEntry returns a new entry of kind, empty but for what makes its kind.
func newEntry(kind int) toolButton {
	switch kind {
	case toolNewMenu, toolNewSubmenu:
		return toolButton{Menu: []toolButton{{}}}
	case toolNewSeparator:
		return toolButton{Separator: true}
	}
	return toolButton{}
}

// insertAt adds a new entry of kind at at (newPlace). A button stays as
// good or bad as it was: the entry is a draft, or a separator.
func (s *toolbarsState) insertAt(at toolRow, kind int) {
	switch {
	case at.button < 0:
		s.bars = slices.Insert(s.bars, at.bar, toolbarState{})
	case len(at.item) == 0:
		tb := &s.bars[at.bar]
		tb.buttons = slices.Insert(tb.buttons, at.button, buttonState{def: newEntry(kind), decoded: true})
	default:
		bs := &s.bars[at.bar].buttons[at.button]
		nb := cloneButton(bs.def)
		n := len(at.item) - 1
		parent := itemAt(&nb, at.item[:n])
		parent.Menu = slices.Insert(parent.Menu, at.item[n], newEntry(kind))
		bs.def = nb
	}
}

// dropDraft removes the draft; the toolbars are as before it was added.
func (s *toolbarsState) dropDraft() {
	d := s.draft
	if d == nil {
		return
	}
	s.draft = nil
	switch {
	case d.button < 0:
		s.bars = slices.Delete(s.bars, d.bar, d.bar+1)
	case len(d.item) == 0:
		tb := &s.bars[d.bar]
		tb.buttons = slices.Delete(tb.buttons, d.button, d.button+1)
	default:
		bs := &s.bars[d.bar].buttons[d.button]
		nb := cloneButton(bs.def)
		n := len(d.item) - 1
		parent := itemAt(&nb, d.item[:n])
		parent.Menu = slices.Delete(parent.Menu, d.item[n], d.item[n]+1)
		if len(parent.Menu) == 0 {
			parent.Menu = nil // a button that had no menu before
		}
		bs.def = nb
	}
}

// draftErr returns why the draft cannot be used yet, nil if it can, and
// the path of the item it is about relative to the draft (nil: the draft
// itself). A new item of a bad button only needs to be good itself.
func (s *toolbarsState) draftErr() ([]int, error) {
	d := s.draft
	if d == nil || d.button < 0 {
		return nil, nil
	}
	bs := s.bars[d.bar].buttons[d.button]
	if len(d.item) == 0 || bs.err == nil {
		err := checkToolButton(bs.def)
		p := errPath(err)
		if len(p) < len(d.item) || !slices.Equal(p[:len(d.item)], d.item) {
			return nil, err // about another item: cannot be, but say it
		}
		return p[len(d.item):], err
	}
	b := bs.def
	err := checkMenu([]toolButton{*itemAt(&b, d.item)})
	var rel []int
	if p := errPath(err); len(p) > 0 {
		rel = p[1:]
	}
	return rel, err
}

// innerErr returns the reason inside the item errors around err.
func innerErr(err error) error {
	for {
		var ie *itemError
		if !errors.As(err, &ie) {
			return err
		}
		err = ie.err
	}
}

// draftField returns the field that err of the draft (about item rel) is
// about, by its text; -1 for none.
func draftField(fields []*toolField, err error, rel []int) int {
	msg := innerErr(err).Error()
	want := ""
	var fe app.FavoriteError
	switch {
	case errors.As(err, &fe): // all about the folder
		want = toolFieldDir
	case strings.Contains(msg, "text"):
		want = toolFieldText
	case strings.Contains(msg, "icon"):
		want = toolFieldIcon
	case strings.Contains(msg, "command"), strings.Contains(msg, "menu"):
		want = toolFieldCommand
	}
	for k, f := range fields {
		if name, item := toolFieldPath(f.name); name == want && slices.Equal(item, rel) {
			return k
		}
	}
	return -1
}

// toolNewEnabled reports why an entry of kind cannot be added at the
// cursor row of panel p; nil if it can.
func (u *Window) toolNewEnabled(p *toolPanel, kind int) error {
	_, err := u.toolNewPlace(p, kind, false)
	return err
}

// toolNewPlace returns where an entry of kind goes in panel p: at the
// cursor row, or with end at the end (from the free area of the list);
// why it cannot if so.
func (u *Window) toolNewPlace(p *toolPanel, kind int, end bool) (toolRow, error) {
	if !p.show || p.edit.on {
		return toolRow{}, notHere(p.doc.title() + " NEW")
	}
	if err := p.doc.locked(); err != nil {
		return toolRow{}, err
	}
	if end {
		return p.doc.endPlace(kind)
	}
	r, ok := p.cursorRow()
	return p.doc.newPlace(r, ok, kind)
}

// toolNewAction adds an entry of kind at the cursor row of panel p and
// edits it as a draft; a separator has no fields and is added at once.
// Why it cannot is said in the status row.
func (u *Window) toolNewAction(gtx layout.Context, p *toolPanel, kind int) {
	u.toolNewActionAt(gtx, p, kind, false)
}

// toolNewActionAt is toolNewAction, with end at the end of the entries.
func (u *Window) toolNewActionAt(gtx layout.Context, p *toolPanel, kind int, end bool) {
	at, err := u.toolNewPlace(p, kind, end)
	if err != nil {
		p.note = err.Error()
		return
	}
	doc := p.doc
	r, ok := p.cursorRow() // the cursor comes back there if the draft is dropped
	doc.insertAt(at, kind)
	if kind != toolNewSeparator {
		doc.setDraft(&at)
		p.newFrom, p.newFromOK = r, ok
	}
	u.menuChanged(p) // with a draft only the rows
	p.cursorTo(at)
	if doc.draft() != nil {
		u.startToolEdit(gtx, p)
	}
}

// cancelDraftOf drops the draft of the document of panel p, if any, and
// puts the cursor back on the row it was on.
func (u *Window) cancelDraftOf(p *toolPanel) {
	if p.doc.draft() == nil {
		return
	}
	p.doc.dropDraft()
	p.setRows(p.loadRows())
	if p.newFromOK {
		p.cursorTo(p.newFrom)
	}
}

// cursorTo puts the cursor on the row of the entry at place, if shown;
// false if it is not. A row in a collapsed branch is revealed (F9g).
func (p *toolPanel) cursorTo(place toolRow) bool {
	for k := range p.rows {
		if p.rows[k].samePlace(place) && p.reveal(k) {
			p.refilter()
			break
		}
	}
	for i, k := range p.shown {
		if p.rows[k].samePlace(place) {
			p.setCursor(i)
			return true
		}
	}
	return false
}

// toolNewMenu fills the menu "New" of the cursor row of panel p.
func (u *Window) toolNewMenu(p *toolPanel, b *menuBuilder) { u.toolNewMenuEnd(p, b, false) }

// toolNewMenuEnd is toolNewMenu, with end for entries at the end: not as
// commands, which add at the cursor.
func (u *Window) toolNewMenuEnd(p *toolPanel, b *menuBuilder, end bool) {
	for _, kind := range p.doc.newKinds() {
		if !end {
			u.pageItem(b, dwidget.MenuItem{Label: toolNewLabel(p.doc, kind)}, u.keys.menus, "Toolbars NEW="+toolNewArgs[kind])
			continue
		}
		_, err := u.toolNewPlace(p, kind, true)
		b.add(dwidget.MenuItem{Label: toolNewLabel(p.doc, kind), Disabled: err != nil},
			func(gtx layout.Context) { u.toolNewActionAt(gtx, p, kind, true) })
	}
	b.sep()
	p.doc.newMenu(b, end)
	b.trimSep()
}

// toolFreeMenu opens the menu of the free area of the list of panel p at
// pos: New at the end, and the command list.
func (u *Window) toolFreeMenu(p *toolPanel, pos image.Point) {
	var b menuBuilder
	first := p.doc.newKinds()[0] // goes wherever any can
	_, err := u.toolNewPlace(p, first, true)
	b.subItem(dwidget.MenuItem{Label: "New", Disabled: err != nil},
		func(b *menuBuilder) { u.toolNewMenuEnd(p, b, true) })
	p.doc.freeMenu(&b)
	u.foldMenu(p, &b, false)
	if !noCommands(p.doc) {
		b.sep()
		u.pageItem(&b, dwidget.MenuItem{Label: "Commands", Checked: u.toolCmds.show}, u.keys.menus, "Toolbars COMMANDS")
	}
	u.openMenu(&b, pos)
}

// toolNewMenuAt opens the menu "New" alone at the cursor row of panel p
// (Ins); its first kind goes wherever any can. A page with one kind adds
// it at once.
func (u *Window) toolNewMenuAt(gtx layout.Context, p *toolPanel) {
	kinds := p.doc.newKinds()
	if err := u.toolNewEnabled(p, kinds[0]); err != nil {
		p.note = err.Error()
		return
	}
	if len(kinds) == 1 {
		u.toolNewAction(gtx, p, kinds[0])
		return
	}
	var b menuBuilder
	u.toolNewMenu(p, &b)
	u.openMenu(&b, p.cursorPoint(gtx, u))
}
