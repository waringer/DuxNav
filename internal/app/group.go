package app

import (
	"cmp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/vfs"
)

// GroupKey selects the column a listing is grouped by: GroupBy of a sort
// key, or GroupNone.
type GroupKey uint8

// GroupNone is no grouping.
const GroupNone GroupKey = 0

// GroupBy returns the grouping by the column of k.
func GroupBy(k SortKey) GroupKey { return GroupKey(k) + 1 }

// Column returns the column g groups by, false for GroupNone.
func (g GroupKey) Column() (SortKey, bool) { return SortKey(max(g, 1) - 1), g != GroupNone }

// Groupable reports whether listings can be grouped by the column of k.
func Groupable(k SortKey) bool {
	switch k {
	case ByName, BySize, ByType, ByExt, ByModified, ByCreated, ByOrigin, ByDeleted, ByFolder, ByFS:
		return true
	}
	return false
}

// Group is a group of neighbouring rows of a listing: the N rows from
// First on. A collapsed one shows none of its N entries; First is the row
// below it.
type Group struct {
	Key       string // tells the groups of a listing apart, the same in all languages
	Label     string // the title shown
	First, N  int
	Collapsed bool
}

// ShowsGroups reports whether view v shows groups; ViewList lists the
// entries without.
func (v ViewMode) ShowsGroups() bool { return v != ViewList }

// SetGroup groups the listing by g. As the sort, the grouping is shared by
// the tabs of a kind of virtual location (VirtualSort).
func (l *Lister) SetGroup(g GroupKey) {
	if g == l.Sort.Group {
		return
	}
	s := l.Sort
	s.Group = g
	l.setSortSpec(s)
}

// InheritGroup takes the grouping of src as the tab's own (TabSort), for a
// tab opened from it; that of the virtual locations stays.
func (l *Lister) InheritGroup(src *Lister) {
	g := src.TabSort().Group
	if l.shared != nil {
		l.ownSort.Group = g
		return
	}
	l.SetGroup(g)
}

// orderSpec is the sort wanted for order and view: Sort, without the
// grouping if the view does not show it; with the date steps of
// today if it is grouped by date, the same ones all day.
func (l *Lister) orderSpec() SortSpec {
	s := l.Sort
	if !l.View.ShowsGroups() {
		s.Group = GroupNone
	}
	if k, ok := s.Group.Column(); ok && isDate(k) {
		if l.dates == nil {
			l.dates = newDateSteps(time.Unix(filterNow(), 0))
		}
		s.dates = l.dates
	}
	return s
}

// Groups returns the groups of the rows, nil if the listing is not grouped
// or not sorted yet (a large one that still loads). The slice is a new one
// whenever the rows change; it must not be modified.
func (l *Lister) Groups() []Group {
	if l.by.Group == GroupNone || l.unsorted || len(l.rows) == 0 {
		return nil
	}
	if c := &l.groups; c.of == nil || c.content != l.Content || c.by != l.by {
		gs, hidden := l.findGroups(), 0
		for i := range gs {
			gs[i].First -= hidden
			if gs[i].Collapsed {
				hidden += gs[i].N
			}
		}
		*c = groupCache{l.Content, l.by, gs}
	}
	return l.groups.of
}

// LanguageChanged makes the titles of the groups anew.
func (l *Lister) LanguageChanged() { l.groups = groupCache{} }

// groupCache holds the groups found for a content and sort of the view.
type groupCache struct {
	content uint64
	by      SortSpec
	of      []Group
}

// findGroups finds the groups in the sorted rows, First by rows: from the
// start of each one in growing steps to its end.
func (l *Lister) findGroups() []Group {
	var gs []Group
	for first := 0; first < len(l.rows); {
		e := &l.st.entries[l.rows[first]]
		same := func(pos int) bool { return compareGroup(e, &l.st.entries[l.rows[pos]], l.by) == 0 }
		in, step := first, 1 // in: in the group
		for in+step < len(l.rows) && same(in+step) {
			in += step
			step *= 2
		}
		out := min(in+step, len(l.rows)) // behind the group
		for out-in > 1 {
			if mid := in + (out-in)/2; same(mid) {
				in = mid
			} else {
				out = mid
			}
		}
		key, label := groupTitle(e, l.by)
		gs = append(gs, Group{Key: key, Label: label, First: first, N: out - first, Collapsed: l.shut[foldKey(key)]})
		first = out
	}
	return gs
}

// compareGroup orders two entries by their groups after s; 0 if they are
// in the same one. The folders are first of the groups by type, extension
// and size, whatever the direction. The others are ascending, dates newest
// first, or in the direction of the first sort level if that is the same
// column.
func compareGroup(a, b *vfs.Entry, s SortSpec) int {
	k, ok := s.Group.Column()
	if !ok {
		return 0
	}
	if k == ByType || k == ByExt || k == BySize {
		if ad, bd := inFolders(a), inFolders(b); ad || bd {
			switch {
			case ad && bd:
				return 0
			case ad:
				return -1
			}
			return 1
		}
	}
	var c int
	switch k {
	case ByName:
		c = cmp.Compare(initialOf(a), initialOf(b))
	case BySize:
		c = cmp.Compare(sizeStep(a.Size), sizeStep(b.Size))
	case ByModified, ByCreated, ByDeleted:
		c = cmp.Compare(s.dates.of(dateOf(a, k)), s.dates.of(dateOf(b, k)))
		if s.Key == k { // from newest first to the direction of the column
			c = -c
		}
	case ByType:
		if isDrive(a) || isDrive(b) {
			c = compareLabels(string(DriveKind(a)), string(DriveKind(b)))
			break
		}
		c = compareLabels(Extension(a), Extension(b))
	case ByExt:
		c = compareLabels(Extension(a), Extension(b))
	case ByOrigin, ByFolder:
		c = compareLabels(Origin(a), Origin(b))
	case ByFS:
		c = compareLabels(DriveFS(a), DriveFS(b))
	}
	if s.Desc && s.Key == k {
		c = -c
	}
	return c
}

// groupTitle is the key of the group of e in a listing sorted by s and the
// title shown. The key is the English title.
func groupTitle(e *vfs.Entry, s SortSpec) (key, label string) {
	text := func(m i18n.Msg) (key, label string) {
		_, key = i18n.Split(m)
		return key, i18n.T(m)
	}
	k, _ := s.Group.Column()
	if (k == ByType || k == ByExt || k == BySize) && inFolders(e) {
		return text("Folders")
	}
	or := func(name string, empty i18n.Msg) (key, label string) {
		if name == "" {
			return text(empty)
		}
		return name, name
	}
	switch k {
	case ByName:
		switch r := initialOf(e); r {
		case initialOther:
			return text("Other")
		case initialDigit:
			return "0–9", "0–9"
		default:
			return string(r), string(r)
		}
	case BySize:
		return text(sizeSteps[sizeStep(e.Size)].label)
	case ByModified, ByCreated, ByDeleted:
		return text(dateLabels[s.dates.of(dateOf(e, k))])
	case ByType:
		if isDrive(e) {
			return text(e.Ext.Kind)
		}
		if m := plainType(e); m != "" {
			return text(m)
		}
		return "." + Extension(e), TypeName(e)
	case ByExt:
		return or(strings.ToLower(Extension(e)), "No extension")
	case ByOrigin:
		return or(Origin(e), "Unknown location")
	case ByFolder:
		return or(Origin(e), "Folder of the search")
	case ByFS:
		return or(DriveFS(e), "Not ready")
	}
	return "", ""
}

func isDrive(e *vfs.Entry) bool { return e.Ext != nil && e.Ext.Kind != "" }

// inFolders reports whether e is in the group of the folders.
func inFolders(e *vfs.Entry) bool { return e.IsDir() && !isDrive(e) }

// compareLabels compares two names of groups as columns do; 0 only for
// names equal but for case.
func compareLabels(a, b string) int {
	if a == b {
		return 0
	}
	if c := NaturalCompare(a, b); c != 0 {
		return c
	}
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

// The initials that stand for several characters; they sort before the
// letters.
const (
	initialOther rune = 0
	initialDigit rune = 1
)

// initialOf returns the group of e by name: the first letter in upper
// case, without its accent, initialDigit or initialOther.
func initialOf(e *vfs.Entry) rune {
	r, _ := utf8.DecodeRuneInString(e.DisplayName())
	switch {
	case 'a' <= r && r <= 'z':
		return r - ('a' - 'A')
	case 'A' <= r && r <= 'Z':
		return r
	case unicode.IsDigit(r):
		return initialDigit
	case !unicode.IsLetter(r):
		return initialOther
	case r <= 0xFF:
		r = foldRune(r)
	default:
		// The base letter; only of alphabets that are written with accents
		// (Hangul would fall apart).
		if d := norm.NFD.PropertiesString(string(r)).Decomposition(); len(d) > 0 {
			if base, _ := utf8.DecodeRune(d); base < 0x530 {
				r = base
			}
		}
	}
	return unicode.ToUpper(r)
}

// sizeSteps are the groups by size: the files up to max bytes that are in
// none before.
var sizeSteps = []struct {
	max   int64
	label i18n.Msg
}{
	{0, "Empty"},
	{16 << 10, "Up to 16 KB"},
	{1 << 20, "16 KB – 1 MB"},
	{128 << 20, "1 – 128 MB"},
	{1 << 30, "128 MB – 1 GB"},
	{4 << 30, "1 – 4 GB"},
	{1<<63 - 1, "Over 4 GB"},
}

// sizeStep returns the index in sizeSteps of a file of size bytes.
func sizeStep(size int64) int {
	for i := range sizeSteps {
		if size <= sizeSteps[i].max {
			return i
		}
	}
	return len(sizeSteps) - 1
}

// keepGroup returns s with the grouping of old.
func (s SortSpec) keepGroup(old SortSpec) SortSpec {
	s.Group = old.Group
	return s
}
