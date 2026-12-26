package ui

import (
	"time"

	"gioui.org/layout"
	"github.com/waringer/DuxNav/internal/app"
)

// dateClock is the time the date columns of a frame are formatted at, and
// the timer that redraws at midnight what changes with the day.
type dateClock struct {
	now    time.Time
	wakeAt time.Time
	wake   *time.Timer
}

// tickDates takes the time of this frame for the date columns and arms a
// redraw for the next midnight if something on screen changes then: relative
// dates ("Today" turns into "Yesterday") or groups by date (the lister sorts
// anew). It uses a timer rather than an op.InvalidateCmd (see wakeAt).
func (u *Window) tickDates(gtx layout.Context) {
	c := &u.dates
	c.now = gtx.Now
	if c.now.IsZero() {
		c.now = time.Now()
	}
	var at time.Time
	if u.settings.Lister.RelativeDates || u.groupedByDate() {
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
		c.wake = time.AfterFunc(time.Until(at)+afterMidnight, u.invalidate)
	}
}

// afterMidnight is how late the redraw comes: one a little early by the
// clock would still draw the old day, and no other follows.
const afterMidnight = 100 * time.Millisecond

// groupedByDate reports whether a tab on screen is grouped by date.
func (u *Window) groupedByDate() bool {
	for i, p := range u.ws.Panes {
		if u.ws.Visible(i) && p.Lister().GroupedByDate() {
			return true
		}
	}
	return false
}

// formatDate is the text of a date column for unix.
func (u *Window) formatDate(unix int64) string {
	now := u.dates.now
	if now.IsZero() {
		now = time.Now()
	}
	return app.FormatTimeAt(unix, now, u.settings.Lister.RelativeDates)
}
