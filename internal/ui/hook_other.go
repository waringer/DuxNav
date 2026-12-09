//go:build !windows

package ui

import "gioui.org/io/event"

// viewEvent does nothing: the window placement is only kept on Windows.
func (u *Window) viewEvent(event.Event, func()) {}

// attachHook returns nil: native windows are only hooked on Windows.
func attachHook(event.Event, func()) windowHook { return nil }
