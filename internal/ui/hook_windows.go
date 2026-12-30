//go:build windows

package ui

import (
	"time"

	gioapp "gioui.org/app"
	"gioui.org/io/event"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/dnd"
	"github.com/waringer/DuxNav/internal/platform/win"
	"github.com/waringer/DuxNav/internal/ui/theme"
)

// nativeHook adapts win.Hook to windowHook.
type nativeHook struct{ h *win.Hook }

func (n nativeHook) placement() *WindowPlacement {
	p, ok := n.h.Placement()
	if !ok {
		return nil
	}
	return &WindowPlacement{X: p.X, Y: p.Y, Width: p.Width, Height: p.Height, Maximized: p.Maximized}
}

func (n nativeHook) setPlacement(p WindowPlacement) {
	n.h.SetPlacement(win.Placement{X: p.X, Y: p.Y, Width: p.Width, Height: p.Height, Maximized: p.Maximized, Minimized: p.Minimized})
}

func (n nativeHook) activate() { n.h.Activate() }

// setOwner makes the window owned by the window owner.
func (n nativeHook) setOwner(owner uintptr) { n.h.SetOwner(owner) }

// closedInFront reports whether the destroyed window was the foreground.
func (n nativeHook) closedInFront() bool { return n.h.ClosedInFront() }

// setTitle sets the window title without Gio's Configure (see win.Hook.SetTitle).
func (n nativeHook) setTitle(s string) { n.h.SetTitle(s) }

// setCaption gives the title bar and the frame the colors of c (bar, fg,
// fgDim for inactive windows, border).
func (n nativeHook) setCaption(c theme.Colors) {
	n.h.SetCaption(win.Caption{Dark: c.DarkBar(), Bg: c.Bar, Fg: c.Fg, FgInactive: c.FgDim, Border: c.Border})
}

// viewEvent attaches to the native window once Gio reports it and moves it
// to the saved placement.
func (u *Window) viewEvent(e event.Event, invalidate func()) {
	ve, ok := e.(gioapp.Win32ViewEvent)
	if !ok || !ve.Valid() || u.hook != nil {
		return
	}
	h := win.Attach(ve.HWND, func() {
		u.moved.Store(true)
		invalidate()
	})
	h.OnDeviceChange(func() { u.post(u.drivesChanged) })
	// A network drive found disconnected or connected again (F1f).
	platform.SetOnDriveChange(func() { u.post(u.drivesChanged) })
	h.OnEndSession(func() { // log off or shut down: no question, just cancel
		if q := u.jobs.q; q != nil {
			q.CancelAll()
			q.Wait(3 * time.Second)
		}
	})
	hwnd := ve.HWND
	go func() { // the target gets a thread of its own
		if err := dnd.Register(hwnd, newDropTarget(u)); err != nil {
			u.post(func() { u.showError(i18n.T("Drag and drop"), i18n.ErrText(err)) })
		}
	}()
	u.drop.drag = func(paths []string, allowed dnd.Effect, right bool) {
		go func() { // blocks until the drag ends, on a thread of its own
			if _, err := dnd.DragFiles(hwnd, paths, allowed, right); err != nil {
				u.post(func() { u.showError(i18n.T("Drag and drop"), i18n.ErrText(err)) })
			}
		}()
	}
	u.drop.dragOwn = func(paths []string, allowed dnd.Effect) {
		go func() {
			_, err := dnd.DragFilesOwn(hwnd, paths, allowed)
			u.drop.bin.Store(nil) // the drop, if any, has taken its items
			if err != nil {
				u.post(func() { u.showError(i18n.T("Drag and drop"), i18n.ErrText(err)) })
			}
		}()
	}
	u.native.hwnd.Store(ve.HWND)
	// The list of the shell extensions is there before the first menu; an
	// error comes again with that.
	go u.menuSet()
	u.hook = nativeHook{h}
	u.setCaption()
	if u.placement != nil {
		u.hook.setPlacement(*u.placement)
	}
}

// attachHook attaches to the native window that a Win32ViewEvent reports;
// nil for other events. moved is called when the placement changed.
func attachHook(e event.Event, moved func()) windowHook {
	ve, ok := e.(gioapp.Win32ViewEvent)
	if !ok || !ve.Valid() {
		return nil
	}
	return nativeHook{win.Attach(ve.HWND, moved)}
}
