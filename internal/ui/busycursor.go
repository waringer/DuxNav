package ui

import (
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
)

// busyCursorDelay is how long the active lister loads before the pointer
// shows that it works: quick folders do not make it flicker.
const busyCursorDelay = 150 * time.Millisecond

// busyCursor shows the "working" pointer (arrow with circle; DuxNav stays
// usable) while the active lister loads.
type busyCursor struct {
	tag int // handler under everything, so free areas get the pointer too
}

// pushBusyCursor pushes the area around the window content that sets the
// pointer. Gio takes the pointer of the topmost hit handler and of the areas
// around it, inner first: buttons, splitters and editors keep their own.
// Whatever is laid out after Pop (menus, dialogs, the passing ptrTag area)
// keeps the arrow; ptrTag inside would win over the buttons.
func (u *Window) pushBusyCursor(gtx layout.Context) clip.Stack {
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	if u.busyNow(gtx.Now) {
		pointer.CursorProgress.Add(gtx.Ops)
	}
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &u.busy.tag)
	pass.Pop()
	return area
}

// busyNow reports whether the active lister has been loading for
// busyCursorDelay at now (loadShown).
func (u *Window) busyNow(now time.Time) bool { return u.loadShown(u.lister(), now) }
