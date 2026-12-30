package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// barDrag is a button of a toolbar being dragged with Alt to another
// place on the toolbars (by view index: u.toolbars and their buttons).
type barDrag struct {
	on            bool
	bar, button   int
	ok            bool // there is a place below the pointer
	toBar, toSlot int  // the bar and the gap there (widget.Toolbar.InsertAt)
}

// barDragAllowed reports whether buttons can be dragged on the toolbars:
// not while the panel edits or adds an entry, without a readable file, or
// while a sequence runs (they are keyed by the place of their button).
func (u *Window) barDragAllowed() bool {
	return u.toolbarsState.readErr == nil && u.toolAddBlocked() == nil
}

// shownBar is a toolbar as shown: its index in toolbarsState and those of
// its buttons there.
type shownBar struct {
	bar     int
	buttons []int
}

// shownBars returns the toolbars as setToolbars shows them: those that can
// be read and are not hidden, with their good buttons, and only if they
// have any.
func (s *toolbarsState) shownBars() []shownBar {
	var sbs []shownBar
	for i, tb := range s.bars {
		if tb.err != nil || tb.hidden {
			continue
		}
		sb := shownBar{bar: i}
		for k, b := range tb.buttons {
			if b.err == nil {
				sb.buttons = append(sb.buttons, k)
			}
		}
		if len(sb.buttons) > 0 {
			sbs = append(sbs, sb)
		}
	}
	return sbs
}

// viewPlace returns the place in toolbarsState of shown button k of shown
// toolbar j; k past the last one is just behind it, so bad buttons after
// it stay where they are.
func (s *toolbarsState) viewPlace(j, k int) (toolRow, bool) {
	sbs := s.shownBars()
	if j < 0 || j >= len(sbs) || k < 0 {
		return toolRow{}, false
	}
	bs := sbs[j].buttons
	if k < len(bs) {
		return toolRow{bar: sbs[j].bar, button: bs[k]}, true
	}
	return toolRow{bar: sbs[j].bar, button: bs[len(bs)-1] + 1}, true
}

// barDragEvent handles the drag of bar i at the end of a frame; rs are the
// places of the bars in the window.
func (u *Window) barDragEvent(i int, d widget.ToolDrag, rs []image.Rectangle) {
	switch d.Kind {
	case widget.ToolDragMoved:
		u.barDrag = barDrag{on: true, bar: i, button: d.Index}
		u.barDropAt(i, d, rs)
	case widget.ToolDragEnded:
		// The end carries the button: moves and release may come in one
		// frame. A drag ended by Esc reports no end.
		u.barDrag = barDrag{on: true, bar: i, button: d.Index}
		u.barDropAt(i, d, rs)
		bd := u.barDrag
		u.barDrag = barDrag{}
		if bd.ok {
			u.dropBarButton(bd)
		}
	case widget.ToolDragCancel:
		u.barDrag = barDrag{}
	}
}

// barDropAt notes the place below the pointer of drag d of bar i; rs are
// the places of the bars in the window.
func (u *Window) barDropAt(i int, d widget.ToolDrag, rs []image.Rectangle) {
	bd := &u.barDrag
	bd.ok = false
	pt := rs[i].Min.Add(image.Pt(int(d.Pos.X), int(d.Pos.Y)))
	for j := range u.toolbars {
		if j < len(rs) && pt.In(rs[j]) {
			bd.ok, bd.toBar, bd.toSlot = true, j, u.toolbars[j].bar.InsertAt(pt.X-rs[j].Min.X)
		}
	}
}

// dropBarButton moves the dragged button to its place, shows and saves
// the toolbars; the panel puts its cursor on it.
func (u *Window) dropBarButton(bd barDrag) {
	st := &u.toolbarsState
	from, ok1 := st.viewPlace(bd.bar, bd.button)
	to, ok2 := st.viewPlace(bd.toBar, bd.toSlot)
	if !ok1 || !ok2 {
		return
	}
	at, err := st.moveTo(from, to, true)
	if err != nil {
		u.showError(i18n.T("Toolbars"), i18n.Tf("The button cannot go there:\n%v", err))
		return
	}
	u.toolStructChanged()
	if u.toolPanel.show {
		u.toolPanel.cursorTo(at)
	}
}

// cancelBarDrag ends a drag of a toolbar button or of a toolbar by its
// grip without moving it (Esc); false if there is none.
func (u *Window) cancelBarDrag() bool {
	if !u.barDrag.on && !u.barMove.on {
		return false
	}
	for i := range u.toolbars {
		u.toolbars[i].bar.CancelDrag()
	}
	u.barDrag, u.barMove = barDrag{}, barMove{}
	return true
}

// layoutBarDrag draws the line where the dragged button goes; rs are the
// places of the bars in the window.
func (u *Window) layoutBarDrag(gtx layout.Context, rs []image.Rectangle) {
	if bd := u.barDrag; bd.on && bd.ok {
		u.layoutBarLine(gtx, rs, bd.toBar, bd.toSlot)
	}
}

// layoutBarLine draws the line before gap slot of bar j (see
// widget.Toolbar.InsertAt); rs are the places of the bars in the window.
func (u *Window) layoutBarLine(gtx layout.Context, rs []image.Rectangle, j, slot int) {
	if j < 0 || j >= len(u.toolbars) || j >= len(rs) {
		return
	}
	b := &u.toolbars[j].bar
	w := gtx.Dp(2)
	x := rs[j].Min.X + max(b.InsertX(slot)-w/2, 0)
	st := op.Offset(image.Pt(x, rs[j].Min.Y)).Push(gtx.Ops)
	theme.Fill(gtx, u.th.Accent, image.Pt(w, b.Height(gtx, u.th)))
	st.Pop()
}
