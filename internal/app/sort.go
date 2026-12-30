package app

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/vfs"
)

// SortKey selects the column to sort by.
type SortKey uint8

const (
	ByName SortKey = iota
	BySize
	ByType
	ByModified
	ByAttr
	ByCreated
	ByExt
	ByOrigin  // original location of a recycle bin item
	ByDeleted // deletion time of a recycle bin item
	ByFolder  // folder of a search hit, relative to where the search started
	ByFree    // free space of a drive (ThisPC)
	ByUsed    // used space of a drive
	ByFS      // file system of a drive
)

// maxSortLevels is the number of sort levels a SortSpec can hold.
const maxSortLevels = 3

// SortLevel is one level of a sort: a column and its direction.
type SortLevel struct {
	Key  SortKey
	Desc bool
}

// SortSpec is a sort over up to maxSortLevels levels: Key and Desc are the
// first, Then[:NThen] the further ones. Folders always come first,
// independent of the direction; ties of all levels are broken by name in
// the direction of the first level. A SortSpec is a plain value, so copies
// (background sorts, new tabs) are independent.
type SortSpec struct {
	Key   SortKey
	Desc  bool
	Then  [maxSortLevels - 1]SortLevel
	NThen uint8
	// Group is the column the entries are grouped by: the groups come before
	// everything else, folders first and the levels order each of them.
	Group GroupKey
	// dates are the groups if Group is a date column. Only the order the rows
	// are in has them (orderSpec), not a sort that was chosen.
	dates *dateSteps
}

// Levels returns all levels, the first one first.
func (s SortSpec) Levels() []SortLevel {
	ls := []SortLevel{{s.Key, s.Desc}}
	return append(ls, s.Then[:s.NThen]...)
}

// SortOf returns the sort over the levels ls: the first maxSortLevels,
// without repeated keys; no levels sort by name.
func SortOf(ls []SortLevel) SortSpec {
	var out []SortLevel
	for _, l := range ls {
		if len(out) < maxSortLevels && !slices.ContainsFunc(out, func(o SortLevel) bool { return o.Key == l.Key }) {
			out = append(out, l)
		}
	}
	if len(out) == 0 {
		return SortSpec{}
	}
	return withLevels(out)
}

// withLevels returns s with the levels ls (at least one, at most
// maxSortLevels).
func withLevels(ls []SortLevel) SortSpec {
	s := SortSpec{Key: ls[0].Key, Desc: ls[0].Desc}
	s.NThen = uint8(copy(s.Then[:], ls[1:]))
	return s
}

// Single reports whether s sorts by one level only.
func (s SortSpec) Single() bool { return s.NThen == 0 }

// Clicked returns the sort after a plain click on the header of key: only
// key, its direction flipped if it already was the first level.
func (s SortSpec) Clicked(key SortKey) SortSpec {
	if s.Key == key {
		return SortSpec{Key: key, Desc: !s.Desc}.keepGroup(s)
	}
	return SortSpec{Key: key}.keepGroup(s)
}

// Added returns the sort after a Shift click on the header of key: a key
// already sorted by flips its direction at its level, another one is
// appended ascending, replacing the last level if all are taken.
func (s SortSpec) Added(key SortKey) SortSpec {
	ls := s.Levels()
	for i := range ls {
		if ls[i].Key == key {
			ls[i].Desc = !ls[i].Desc
			return withLevels(ls).keepGroup(s)
		}
	}
	if len(ls) == maxSortLevels {
		ls = ls[:maxSortLevels-1]
	}
	return withLevels(append(ls, SortLevel{Key: key})).keepGroup(s)
}

// Compare orders two entries according to s; ka and kb are the sort keys
// of their names (see EntryKey).
func Compare(a, b *vfs.Entry, ka, kb NameKey, s SortSpec) int {
	if s.Group != GroupNone {
		if c := compareGroup(a, b, s); c != 0 {
			return c
		}
	}
	if ad, bd := a.IsDir(), b.IsDir(); ad != bd {
		if ad {
			return -1
		}
		return 1
	}
	if c := compareKey(a, b, ka, kb, s.Key, s.Desc); c != 0 {
		return c
	}
	for _, l := range s.Then[:s.NThen] {
		if c := compareKey(a, b, ka, kb, l.Key, l.Desc); c != 0 {
			return c
		}
	}
	c := compareByKey(a.Name, b.Name, ka.s, kb.s)
	if s.Desc {
		c = -c
	}
	return c
}

// compareKey compares two entries by one column; 0 for ties.
func compareKey(a, b *vfs.Entry, ka, kb NameKey, k SortKey, desc bool) int {
	var c int
	switch k {
	case ByName:
		c = strings.Compare(ka.Base(), kb.Base())
	case BySize:
		c = cmp.Compare(a.Size, b.Size)
	case ByType:
		if a.Ext != nil && a.Ext.Kind != "" || b.Ext != nil && b.Ext.Kind != "" { // drives
			c = NaturalCompare(string(DriveKind(a)), string(DriveKind(b)))
			break
		}
		c = NaturalCompare(filepath.Ext(a.DisplayName()), filepath.Ext(b.DisplayName()))
	case ByModified:
		c = cmp.Compare(a.ModTime, b.ModTime)
	case ByAttr:
		c = cmp.Compare(a.Attr, b.Attr)
	case ByCreated:
		c = cmp.Compare(a.Created, b.Created)
	case ByExt:
		c = NaturalCompare(Extension(a), Extension(b))
	case ByOrigin:
		c = NaturalCompare(Origin(a), Origin(b))
	case ByDeleted:
		c = cmp.Compare(Deleted(a), Deleted(b))
	case ByFolder:
		c = NaturalCompare(Origin(a), Origin(b))
	case ByFree:
		c = cmp.Compare(DriveFree(a), DriveFree(b))
	case ByUsed:
		c = cmp.Compare(a.Size-DriveFree(a), b.Size-DriveFree(b))
	case ByFS:
		c = NaturalCompare(DriveFS(a), DriveFS(b))
	}
	if desc {
		c = -c
	}
	return c
}

// SortEntries sorts es in place.
func SortEntries(es []vfs.Entry, s SortSpec) {
	ks := newNameCollator().keys(es)
	ids := make([]int32, len(es))
	for i := range ids {
		ids[i] = int32(i)
	}
	sortIDs(ids, es, ks, s)
	sorted := make([]vfs.Entry, len(es))
	for i, id := range ids {
		sorted[i] = es[id]
	}
	copy(es, sorted)
}

// NaturalCompare compares case-insensitively and treats runs of digits as
// numbers, so "file2" sorts before "file10" (like Explorer). It does not
// allocate.
func NaturalCompare(a, b string) int {
	for a != "" && b != "" {
		if isDigit(a[0]) && isDigit(b[0]) {
			na, ra := splitDigits(a)
			nb, rb := splitDigits(b)
			if c := compareNumbers(na, nb); c != 0 {
				return c
			}
			a, b = ra, rb
			continue
		}
		var ca, cb rune
		var sa, sb int
		if a[0] < utf8.RuneSelf {
			ca, sa = rune(a[0]), 1
		} else {
			ca, sa = utf8.DecodeRuneInString(a)
		}
		if b[0] < utf8.RuneSelf {
			cb, sb = rune(b[0]), 1
		} else {
			cb, sb = utf8.DecodeRuneInString(b)
		}
		if ca != cb {
			if la, lb := foldRune(ca), foldRune(cb); la != lb {
				return cmp.Compare(la, lb)
			}
		}
		a, b = a[sa:], b[sb:]
	}
	return cmp.Compare(len(a), len(b))
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

func splitDigits(s string) (digits, rest string) {
	i := 0
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	return s[:i], s[i:]
}

// compareNumbers compares two ASCII digit runs by value without parsing, so
// arbitrarily long numbers work. Equal values with different leading zeros
// sort the shorter run first.
func compareNumbers(a, b string) int {
	ta, tb := trimZeros(a), trimZeros(b)
	if c := cmp.Compare(len(ta), len(tb)); c != 0 {
		return c
	}
	if c := cmp.Compare(ta, tb); c != 0 {
		return c
	}
	return cmp.Compare(len(a), len(b))
}

func trimZeros(s string) string {
	for len(s) > 1 && s[0] == '0' {
		s = s[1:]
	}
	return s
}

// latin1Base maps U+00C0..U+00FF to its lower-case base letter so that
// accented letters sort next to their base ("Ü" near "u", like Explorer).
// '*' marks characters without a base letter. Full locale collation is out
// of scope here.
const latin1Base = "aaaaaaaceeeeiiiidnooooo*ouuuuy*s" + "aaaaaaaceeeeiiiidnooooo*ouuuuy*y"

func foldRune(r rune) rune {
	if 'A' <= r && r <= 'Z' {
		return r + ('a' - 'A')
	}
	if r < utf8.RuneSelf {
		return r
	}
	if 0xC0 <= r && r <= 0xFF {
		if b := latin1Base[r-0xC0]; b != '*' {
			return rune(b)
		}
		return r
	}
	return unicode.ToLower(r)
}

// Origin is the original location of a recycle bin item, "" for others.
func Origin(e *vfs.Entry) string {
	if e.Ext == nil {
		return ""
	}
	return e.Ext.Origin
}

// Deleted is the deletion time of a recycle bin item (Unix seconds), 0
// for others.
func Deleted(e *vfs.Entry) int64 {
	if e.Ext == nil {
		return 0
	}
	return e.Ext.Deleted
}

// DriveFree is the free space of a drive in ThisPC, 0 for others.
func DriveFree(e *vfs.Entry) int64 {
	if e.Ext == nil {
		return 0
	}
	return e.Ext.Free
}

// DriveFS is the file system of a drive in ThisPC, "" for others.
func DriveFS(e *vfs.Entry) string {
	if e.Ext == nil {
		return ""
	}
	return e.Ext.FS
}

// DriveKind is the type name of a drive in ThisPC, "" for others.
func DriveKind(e *vfs.Entry) i18n.Msg {
	if e.Ext == nil {
		return ""
	}
	return e.Ext.Kind
}
