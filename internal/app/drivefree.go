package app

import (
	"sync/atomic"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
)

// The free space of the drives in ThisPC is reread drive by drive, not with
// platform.Drives: a late answer there reloads the list, the tree and the
// icons, and so would every round with a slow drive.

// driveAsk is the state of the rereads of one drive.
type driveAsk struct {
	due bool      // a reread is wanted
	at  time.Time // when the last one began
}

// drivesOf stands in for platform.Drives (tests); nil is the system.
var drivesOf atomic.Pointer[func() []platform.Drive]

// listDrives lists the drives for This PC, the folder tree and the path bar.
func listDrives() []platform.Drive {
	if f := drivesOf.Load(); f != nil {
		return (*f)()
	}
	return platform.Drives()
}

// SetDrives replaces how the drives are listed: the tests of other packages
// do not depend on those of the machine.
func SetDrives(f func() []platform.Drive) { drivesOf.Store(&f) }

// onNetwork reports whether d counts as a network drive for the free space.
func onNetwork(d platform.Drive) bool { return d.Type == platform.DriveNetwork }

// wantDrives asks for a reread of the ready drives that match: those
// disconnected, empty or not answering are not asked.
func (l *Lister) wantDrives(match func(platform.Drive) bool) {
	for root, d := range l.drives {
		if !d.Ready || !match(d) {
			continue
		}
		if l.driveAsks == nil {
			l.driveAsks = map[string]driveAsk{}
		}
		a := l.driveAsks[root]
		a.due = true
		l.driveAsks[root] = a
	}
}

// tickDrives is tickFree for ThisPC. A drive that does not answer stays due
// and does not hold up the others.
func (l *Lister) tickDrives() {
	if l.Loading {
		return
	}
	if l.freeDue {
		l.freeDue = false
		l.wantDrives(func(platform.Drive) bool { return true })
	}
	now := time.Now()
	for root, a := range l.driveAsks {
		if !a.due || l.freeWait(now, a.at) {
			continue
		}
		if d := l.drives[root]; l.readFree(root, d.Free, d.Total) {
			l.driveAsks[root] = driveAsk{at: now}
		}
	}
}

// applyDrives puts reread free space into the drives and their entries and
// sorts anew if something changed. The cursor stays on its drive, also if
// the user did not move it yet: Enter must not open another one. The list
// does not scroll.
func (l *Lister) applyDrives(results map[string]freeResult) {
	changed := false
	for _, r := range results {
		d, ok := l.drives[r.path]
		if r.gen != l.gen || !ok || r.total == 0 || r.free == d.Free && r.total == d.Total {
			continue
		}
		id, ok := l.idByName(r.path)
		if !ok {
			continue
		}
		d.Free, d.Total = r.free, r.total
		l.drives[r.path] = d
		l.st.entries[id] = driveEntry(d)
		changed = true
	}
	if !changed {
		return
	}
	scrollTo, anchored, unmoved := l.ScrollTo, l.Anchored, l.cursorID < 0
	if unmoved && l.Cursor >= 0 && l.Cursor < len(l.view) {
		l.cursorID = l.view[l.Cursor]
	}
	l.recompute(true)
	if unmoved {
		l.cursorID = -1
	}
	l.ScrollTo, l.Anchored = scrollTo, anchored
}
