package widget

import "gioui.org/widget"

// Button is a Clickable of a dialog or panel that remembers whether it was
// last drawn pressed.
type Button struct {
	widget.Clickable
	// Open draws the button pressed: the menu it opened is open. The
	// caller sets it before each layout.
	Open bool
	// MenuGen identifies the menu the button opened last, for the caller
	// to set Open while that menu is open (0: none).
	MenuGen int

	drawn bool
}

// Look returns how to draw b now: hovered while the pointer is over it,
// pressed while the primary button is held on it or Open is set. A
// disabled button is neither.
func (b *Button) Look(enabled bool) (hovered, pressed bool) {
	hovered = enabled && b.Hovered()
	pressed = enabled && (hovered && b.Pressed() || b.Open)
	b.drawn = pressed
	return hovered, pressed
}

// DrawnPressed reports whether b was drawn pressed in its last layout.
func (b *Button) DrawnPressed() bool { return b.drawn }
