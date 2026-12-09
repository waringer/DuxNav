package ui

import (
	"image"
	"slices"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/waringer/DuxNav/internal/ui/theme"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

const (
	errToolIntoItself toolNote = "An entry cannot go into itself."
	errToolLastMove   toolNote = "The last item of a menu cannot be moved out of it."
	errToolBarsOnly   toolNote = "Toolbars go between toolbars."
)

// toolDrag is a row of the panel "Toolbars" being dragged to another
// place.
type toolDrag struct {
	armed bool // the press may start a drag: nothing was being edited
	on    bool
	from  toolRow
	slot  toolSlot
	err   error // why the entry cannot go to the place below the pointer
}

// toolSlot is where a dragged entry goes and how the panel marks it.
type toolSlot struct {
	to    toolRow // where it is inserted, as before the move (moveTo)
	ok    bool    // there is a place to mark
	frame bool    // into row: as its last child
	row   int     // the shown row framed, or the one the line is above (len(shown): below all)
	depth int     // of the line
}

// moveTo moves the entry at from to place to, given as where it is
// inserted before the move; with apply false it only reports whether it
// can. A button becomes a menu item in a menu and an item a button between
// buttons. The rules are those of removeAt and editing: a good button
// stays good, at both ends. It returns the new place.
func (s *toolbarsState) moveTo(from, to toolRow, apply bool) (toolRow, error) {
	if from.bar < 0 || from.bar >= len(s.bars) || to.bar < 0 {
		return from, errToolOutside
	}
	to.item = slices.Clone(to.item)
	if from.button < 0 {
		switch {
		case to.button >= 0:
			return from, errToolBarsOnly
		case to.bar > len(s.bars):
			return from, errToolOutside
		case to.bar > from.bar:
			to.bar--
		}
		if apply {
			tb := s.bars[from.bar]
			s.bars = slices.Delete(s.bars, from.bar, from.bar+1)
			s.bars = slices.Insert(s.bars, to.bar, tb)
		}
		return to, nil
	}
	switch {
	case from.button >= len(s.bars[from.bar].buttons) ||
		len(from.item) > 0 && !validInsert(s.bars[from.bar].buttons[from.button].def, from.item, false):
		return from, errToolOutside
	case to.button < 0:
		return from, errToolNeedBar
	case to.bar >= len(s.bars) || s.bars[to.bar].err != nil:
		return from, errToolOutside
	case to.bar == from.bar && to.button == from.button && len(to.item) > len(from.item) &&
		slices.Equal(to.item[:len(from.item)], from.item):
		return from, errToolIntoItself
	}
	bars := slices.Clone(s.bars)
	for i := range bars {
		bars[i].buttons = slices.Clone(bars[i].buttons)
	}
	// Take the entry out.
	var moved buttonState
	var srcErr error // of the button the item comes from, before
	if len(from.item) == 0 {
		moved = bars[from.bar].buttons[from.button]
		tb := &bars[from.bar]
		tb.buttons = slices.Delete(tb.buttons, from.button, from.button+1)
		if to.bar == from.bar && to.button > from.button {
			to.button--
		}
	} else {
		src := &bars[from.bar].buttons[from.button]
		srcErr = src.err
		nb := cloneButton(src.def)
		it := cloneButton(*itemAt(&nb, from.item))
		moved = buttonState{def: it, decoded: true, err: checkToolButton(it)}
		if err := removeItem(&nb, from.item, srcErr != nil); err != nil {
			if err == errToolLastItem {
				err = errToolLastMove
			}
			return from, err
		}
		err := checkToolButton(nb)
		if srcErr == nil && err != nil {
			return from, err
		}
		src.def, src.err = nb, err
		m := len(from.item) - 1
		if to.bar == from.bar && to.button == from.button && len(to.item) > m &&
			slices.Equal(to.item[:m], from.item[:m]) && to.item[m] > from.item[m] {
			to.item[m]--
		}
	}
	// Put it in.
	tb := &bars[to.bar]
	if len(to.item) == 0 {
		if to.button > len(tb.buttons) {
			return from, errToolOutside
		}
		if len(from.item) > 0 && srcErr == nil && moved.err != nil {
			return from, moved.err
		}
		tb.buttons = slices.Insert(tb.buttons, to.button, moved)
	} else {
		if to.button >= len(tb.buttons) {
			return from, errToolOutside
		}
		dst := &tb.buttons[to.button]
		if !moved.decoded || !dst.decoded || !validInsert(dst.def, to.item, true) {
			return from, errToolOutside
		}
		before := dst.err
		if len(from.item) > 0 && to.bar == from.bar && to.button == from.button {
			before = srcErr
		}
		nb := cloneButton(dst.def)
		n := len(to.item) - 1
		parent := itemAt(&nb, to.item[:n])
		if parent.Separator {
			return from, errToolNeedButton
		}
		parent.Menu = slices.Insert(parent.Menu, to.item[n], cloneButton(moved.def))
		err := checkToolButton(nb)
		if before == nil && err != nil {
			return from, err
		}
		dst.def, dst.err = nb, err
	}
	if apply {
		s.bars = bars
	}
	return to, nil
}

// validInsert reports whether b has an item at path or, with end, whether
// one can be inserted there: the menus on the way exist, the last index
// may then be just past the end.
func validInsert(b toolButton, path []int, end bool) bool {
	menu := b.Menu
	for k, i := range path {
		if k == len(path)-1 {
			return i >= 0 && (i < len(menu) || end && i == len(menu))
		}
		if i < 0 || i >= len(menu) {
			return false
		}
		menu = menu[i].Menu
	}
	return false
}

// takesItems reports whether row r can take a dragged entry as its child:
// a toolbar takes buttons, a button or submenu items. A button without a
// menu gets one.
func takesItems(r toolRow) bool {
	switch r.kind {
	case toolKindToolbar, toolKindButton, toolKindMenuButton, toolKindSplit, toolKindSubmenu:
		return true
	case toolKindError: // a bad button that can be read
		return r.button >= 0 && len(r.item) == 0 && r.raw == nil && !r.def.Separator
	}
	return false
}

// childPlace returns the place of child j of the entry at r.
func childPlace(r toolRow, j int) toolRow {
	if r.button < 0 {
		return toolRow{bar: r.bar, button: j}
	}
	return toolRow{bar: r.bar, button: r.button, item: append(slices.Clone(r.item), j)}
}

// toolDragSlot returns where the entry at from goes for the pointer at pos
// (relative to the rows) and why it cannot, if so. On a row that can take
// it the upper third is before the row, the middle into it as the last
// child and the lower third after it, or into it as the first child if its
// children are shown; on others the halves count. Toolbars go before or
// after toolbars. Below the rows is the end.
func (u *Window) toolDragSlot(p *toolPanel, from toolRow, pos f32.Point) (toolSlot, error) {
	return u.toolSlotAt(p, from.button < 0, pos, func(to toolRow) error {
		_, err := p.doc.moveTo(from, to, false)
		return err
	})
}

// toolSlotAt returns the place in panel p for the pointer at pos as
// toolDragSlot does, for a toolbar (bar) or another entry; check says why
// the entry cannot go to a place.
func (u *Window) toolSlotAt(p *toolPanel, bar bool, pos f32.Point, check func(toolRow) error) (toolSlot, error) {
	doc := p.doc
	n := len(p.shown)
	i, frac := p.list.RowAt(pos.Y)
	if i < 0 {
		i, frac = 0, 0
	}
	var sl toolSlot
	if bar {
		bar := doc.tops()
		if i < n {
			r := p.rows[p.shown[i]]
			switch {
			case r.bar < 0:
				bar = 0
			case r.button < 0 && frac < 0.5:
				bar = r.bar
			default:
				bar = r.bar + 1
			}
		}
		sl = toolSlot{to: toolRow{bar: bar, button: -1}, ok: true, row: n}
		for k, j := range p.shown {
			if r := p.rows[j]; r.bar >= bar {
				sl.row = k
				break
			}
		}
		return sl, check(sl.to)
	}
	if i >= n { // the end of the last toolbar that can be read
		for b := doc.tops() - 1; b >= 0; b-- {
			if doc.topOK(b) {
				end := doc.children(toolRow{bar: b, button: -1})
				sl = toolSlot{to: toolRow{bar: b, button: end}, ok: true, row: n, depth: 1}
				return sl, check(sl.to)
			}
		}
		return sl, errToolNeedBar
	}
	r := p.rows[p.shown[i]]
	switch {
	case r.bar < 0 || r.bar >= doc.tops():
		return sl, errDocOutside(doc)
	case r.button < 0 && !doc.topOK(r.bar):
		return sl, errDocOutside(doc)
	}
	kids := i+1 < n && p.rows[p.shown[i+1]].parent == p.shown[i]
	into := takesItems(r)
	bottom := frac >= 0.5
	if into {
		bottom = frac >= 2.0/3
	}
	switch {
	case into && !bottom && frac >= 1.0/3:
		sl = toolSlot{to: childPlace(r, doc.children(r)), ok: true, frame: true, row: i}
	case bottom && (kids || r.button < 0):
		sl = toolSlot{to: childPlace(r, 0), ok: true, row: i + 1, depth: r.depth + 1}
	case r.button < 0:
		return sl, errToolNeedBar // above a toolbar
	case !bottom:
		sl = toolSlot{to: r, ok: true, row: i, depth: r.depth}
	default:
		sl = toolSlot{to: r, ok: true, row: i + 1, depth: r.depth}
		sl.to.item = slices.Clone(r.item)
		if len(r.item) == 0 {
			sl.to.button++
		} else {
			sl.to.item[len(r.item)-1]++
		}
	}
	sl.to = toolRow{bar: sl.to.bar, button: sl.to.button, item: slices.Clone(sl.to.item)}
	return sl, check(sl.to)
}

// toolDragEvent handles the row drag events of the table of panel p.
func (u *Window) toolDragEvent(p *toolPanel, ev dwidget.ListEvent) {
	d := &p.drag
	switch ev.Kind {
	case dwidget.RowDragged:
		in := ev.Index >= 0 && ev.Index < len(p.shown)
		if !d.armed || !in || ev.Secondary || p.edit.on {
			return
		}
		if err := p.doc.locked(); err != nil {
			p.note = err.Error()
			return
		}
		*d = toolDrag{on: true, from: p.rows[p.shown[ev.Index]]}
		if d.from.bar < 0 {
			*d = toolDrag{}
			p.note = string(errDocOutside(p.doc))
		}
	case dwidget.RowDragMoved:
		if !d.on {
			return
		}
		d.slot, d.err = u.toolDragSlot(p, d.from, ev.Pos)
		p.note = ""
		if d.err != nil {
			p.note = d.err.Error()
		}
	case dwidget.RowDragEnded:
		if !d.on {
			return
		}
		from := d.from
		*d = toolDrag{}
		p.note = ""
		if ev.Cancel {
			return
		}
		sl, err := u.toolDragSlot(p, from, ev.Pos)
		var to toolRow
		if err == nil {
			to, err = p.doc.moveTo(from, sl.to, true)
		}
		if err != nil {
			p.note = err.Error()
			return
		}
		u.menuChanged(p)
		p.cursorTo(to)
		p.note = p.doc.takeNotice()
	}
}

// cancelToolDrag ends a drag in panel p without moving anything (Esc);
// false if there is none.
func (u *Window) cancelToolDrag(p *toolPanel) bool {
	if !p.drag.on {
		return false
	}
	p.drag = toolDrag{}
	p.note = ""
	return true
}

// layoutToolDrag marks where the dragged entry goes, over the table (gtx:
// the table with its header): a line between rows indented to the depth
// of the place, or a frame around the row it goes into.
func (u *Window) layoutToolDrag(gtx layout.Context, p *toolPanel) {
	p.tableSize = gtx.Constraints.Max
	d := &p.drag
	switch fd := u.fileDrop; {
	case d.on && d.err == nil && d.slot.ok:
		u.layoutToolSlot(gtx, p, d.slot)
	case fd.on && fd.panel && fd.err == nil && p == u.menuPage: // a file drops on the page
		u.layoutToolSlot(gtx, p, fd.slot)
	}
}

// layoutToolSlot marks slot sl over the table of panel p (see
// layoutToolDrag).
func (u *Window) layoutToolSlot(gtx layout.Context, p *toolPanel, sl toolSlot) {
	if !sl.ok {
		return
	}
	th := u.th
	rowH := gtx.Dp(th.RowHeight)
	header := rowH + gtx.Dp(4)
	size := gtx.Constraints.Max
	if sl.frame {
		top, ok := p.list.RowTop(sl.row, th, gtx)
		if !ok {
			return
		}
		defer op.Offset(image.Pt(0, top)).Push(gtx.Ops).Pop()
		theme.Frame(gtx, th.Accent, image.Pt(size.X, rowH), max(gtx.Dp(2), 1))
		return
	}
	y, ok := 0, false
	if sl.row < len(p.shown) {
		y, ok = p.list.RowTop(sl.row, th, gtx)
	}
	if !ok && sl.row > 0 {
		y, ok = p.list.RowTop(sl.row-1, th, gtx)
		y += rowH
	}
	if !ok || y < header || y > size.Y {
		return
	}
	x := gtx.Dp(th.Pad) + sl.depth*(gtx.Dp(th.Pad)+gtx.Dp(th.IconSize)) - p.list.ScrollX()
	x = max(x, 0)
	h := max(gtx.Dp(2), 1)
	defer op.Offset(image.Pt(x, y-h/2)).Push(gtx.Ops).Pop()
	theme.Fill(gtx, th.Accent, image.Pt(max(size.X-x, 0), h))
}
