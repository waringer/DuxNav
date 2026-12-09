package app

// LockMode is how a tab is locked to a folder.
type LockMode uint8

const (
	LockOff  LockMode = iota
	LockHard          // navigating elsewhere opens a new tab
	LockSoft          // navigating is allowed; leaving the tab returns to LockPath
)

var lockModeNames = [...]string{"", "hard", "soft"}

// String is the name of m in the session ("" for LockOff).
func (m LockMode) String() string {
	if int(m) < len(lockModeNames) {
		return lockModeNames[m]
	}
	return ""
}

// LockOf returns the lock mode called name; unknown names give LockOff.
func LockOf(name string) LockMode {
	for i, n := range lockModeNames {
		if n != "" && n == name {
			return LockMode(i)
		}
	}
	return LockOff
}

// SetLock locks the lister to its current folder (or unlocks it).
// LockPath may be ThisPC, which is "": only Lock tells whether it is set.
func (l *Lister) SetLock(m LockMode) {
	l.Lock = m
	l.LockPath = ""
	if m != LockOff {
		l.LockPath = l.Path
	}
}

// Locked reports whether the lister is locked in any mode.
func (l *Lister) Locked() bool { return l.Lock != LockOff }

// ReturnToLock takes a soft locked lister that was navigated away back to
// its folder, as a step in the history. It reports whether it did.
func (l *Lister) ReturnToLock() bool {
	if l.Lock != LockSoft || l.Path == l.LockPath {
		return false
	}
	l.Navigate(l.LockPath)
	return true
}
