package ui

import (
	"time"

	"gioui.org/layout"
	"github.com/waringer/DuxNav/internal/app"
)

// dateClock is the time the date columns of a frame are formatted at, and
// the timer that redraws them at midnight with lister.relativeDates.
type dateClock struct {
	now    time.Time
	wakeAt time.Time
	wake   *time.Timer
}

// tickDates takes the time of this frame for the date columns and, with
// relative dates, arms a redraw for the next midnight, when "Today" turns
// into "Yesterday". It uses a timer rather than an op.InvalidateCmd (see
// wakeAt).
func (u *Window) tickDates(gtx layout.Context) {
	c := &u.dates
	c.now = gtx.Now
	if c.now.IsZero() {
		c.now = time.Now()
	}
	var at time.Time
	if u.settings.Lister.RelativeDates {
		at = app.NextMidnight(c.now)
	}
	if at.Equal(c.wakeAt) {
		return
	}
	if c.wake != nil {
		c.wake.Stop()
		c.wake = nil
	}
	c.wakeAt = at
	if !at.IsZero() {
		c.wake = time.AfterFunc(time.Until(at), u.invalidate)
	}
}

// formatDate is the text of a date column for unix.
func (u *Window) formatDate(unix int64) string {
	now := u.dates.now
	if now.IsZero() {
		now = time.Now()
	}
	return app.FormatTimeAt(unix, now, u.settings.Lister.RelativeDates)
}
