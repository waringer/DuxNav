package ui

import (
	"time"

	"github.com/waringer/DuxNav/internal/app"
)

// freePoll rereads the free space in the status bars and of the drives in
// This PC regularly, so that it follows other programs (lister.freeSpaceLocal, lister.freeSpaceNetwork).
type freePoll struct {
	asked  [2][2]freeAsk // by pane, then local and network drives
	wakeAt time.Time
	wake   *time.Timer
}

// freeAsk is when tickFreeSpace last asked the lister l. It counts besides
// the last read, which stays old while a drive does not answer.
type freeAsk struct {
	l  *app.Lister
	at time.Time
}

// tickFreeSpace asks the listers on screen whose interval has passed to
// reread their free space, and arms a timer for the next one due. This PC
// may show local and network drives, each kind with its interval. While the
// window is minimized no frame is drawn, so nothing is read; the first
// frame after that catches up.
func (u *Window) tickFreeSpace() {
	f := &u.freePoll
	now := u.dates.now // of this frame (tickDates)
	var next time.Time
	for i, p := range u.ws.Panes {
		if u.panelShown() || !u.ws.Visible(i) {
			continue
		}
		l := p.Lister()
		for kind, network := range [2]bool{false, true} {
			if !l.HasFreeSpace(network) {
				continue // the end of a load draws a frame
			}
			every := u.settings.Lister.FreeSpaceEvery(network)
			if every <= 0 {
				continue
			}
			last := l.FreeReadAt(network)
			if a := f.asked[i][kind]; a.l == l && a.at.After(last) {
				last = a.at
			}
			due := last.Add(every)
			if !now.Before(due) {
				l.RefreshFreeOf(network)
				f.asked[i][kind] = freeAsk{l, now}
				due = now.Add(every)
			}
			if next.IsZero() || due.Before(next) {
				next = due
			}
		}
	}
	if next.Equal(f.wakeAt) {
		return
	}
	if f.wake != nil {
		f.wake.Stop()
		f.wake = nil
	}
	f.wakeAt = next
	if !next.IsZero() {
		f.wake = time.AfterFunc(next.Sub(now), u.invalidate)
	}
}
