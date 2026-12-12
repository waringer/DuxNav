package app

import (
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// LinkTTL is how long a known number of hard links counts as current;
// after that it is asked again (a name may have been added or removed
// elsewhere, which no watcher of this folder reports).
const LinkTTL = 10 * time.Second

// linkInfo is the number of hard links of an entry and its other names
// (only with n > 1): n is 0 while unknown
// (not asked yet, or the query failed); at is when it was last asked.
type linkInfo struct {
	n     uint32
	names []string
	at    time.Time
}

// linkCounts holds the numbers of hard links of the entries of one load
// (gen); a new load starts empty.
type linkCounts struct {
	gen uint64
	m   map[string]linkInfo
}

// links returns the counts of the current load.
func (l *Lister) links() map[string]linkInfo {
	if l.linkCounts.m == nil || l.linkCounts.gen != l.gen {
		l.linkCounts = linkCounts{gen: l.gen, m: map[string]linkInfo{}}
	}
	return l.linkCounts.m
}

// LinkCountable reports whether row pos can have hard links worth asking
// for: a file of a folder (not a link, a placeholder or a cloud file that
// is not on the disk).
func (l *Lister) LinkCountable(pos int) bool {
	if IsPseudo(l.Path) || l.IsPlaceholder(pos) {
		return false
	}
	e := l.Entry(pos)
	return e.Attr&(vfs.AttrDir|vfs.AttrLink|vfs.AttrOffline) == 0
}

// LinkCount returns the number of hard links of row pos; ok is false while
// it is unknown. ask reports that the caller should query it now (in the
// background) and hand the result to SetLinkCount with LoadGen: it was
// never asked or longer than LinkTTL ago. Until the answer comes, the old
// number stays.
func (l *Lister) LinkCount(pos int, now time.Time) (n uint32, ok, ask bool) {
	if !l.LinkCountable(pos) {
		return 0, false, false
	}
	m := l.links()
	name := l.Entry(pos).Name
	li, seen := m[name]
	if !seen || now.Sub(li.at) >= LinkTTL {
		li.at = now
		m[name] = li
		ask = true
	}
	return li.n, li.n > 0, ask
}

// LoadGen identifies the current load, for SetLinkCount.
func (l *Lister) LoadGen() uint64 { return l.gen }

// SetLinkCount stores the number of hard links of entry name and its other
// names, asked during
// load gen; n 0 means unknown. It reports whether the number changed (the
// list needs to be drawn again). Answers for an earlier load are dropped.
func (l *Lister) SetLinkCount(gen uint64, name string, n uint32, names []string) bool {
	if gen != l.gen {
		return false
	}
	m := l.links()
	li := m[name]
	li.names = names
	if li.n == n {
		m[name] = li
		return false
	}
	li.n = n
	m[name] = li
	return true
}

// LinkNames returns the other names (full paths) of row pos as last
// asked; none while unknown or for a file with one name.
func (l *Lister) LinkNames(pos int) []string {
	if !l.LinkCountable(pos) {
		return nil
	}
	return l.links()[l.Entry(pos).Name].names
}
