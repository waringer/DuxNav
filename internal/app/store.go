package app

import (
	"slices"

	"github.com/waringer/DuxNav/internal/vfs"
)

// Flag holds per-entry state that the UI goroutine changes.
type Flag uint8

const (
	FlagSelected Flag = 1 << iota
	FlagRemoved
	FlagSized // a folder whose Size is its computed size
	FlagGhost // a placeholder for an entry a job has still to create (SetPlaceholders)
)

// store is an append-only list of entries. An entry never changes after it
// was appended: an update removes the old entry (tombstone) and appends a
// new one. Background goroutines may therefore read a prefix entries[:n:n]
// without locks while the UI goroutine appends. Flags are kept in a separate
// slice and are only accessed by the UI goroutine.
type store struct {
	entries []vfs.Entry
	keys    []NameKey // sort keys of the names (EntryKey), like entries
	flags   []Flag
	removed int
}

// add appends e with the sort key of its name.
func (s *store) add(e vfs.Entry, key NameKey) int32 {
	s.entries = append(s.entries, e)
	s.keys = append(s.keys, key)
	s.flags = append(s.flags, 0)
	return int32(len(s.entries) - 1)
}

func (s *store) live(id int32) bool { return s.flags[id]&FlagRemoved == 0 }

func (s *store) selected(id int32) bool { return s.flags[id]&FlagSelected != 0 }

func (s *store) remove(id int32) {
	if s.flags[id]&FlagRemoved == 0 {
		s.flags[id] |= FlagRemoved
		s.removed++
	}
}

// needsCompaction reports whether tombstones take up too much space.
func (s *store) needsCompaction() bool {
	return s.removed > 256 && s.removed*4 > len(s.entries)
}

// compact returns a store without removed entries and the old→new id map
// (-1 for removed ids). The receiver is left untouched, so snapshots held by
// background goroutines stay valid.
func (s *store) compact() (store, []int32) {
	n := len(s.entries) - s.removed
	ns := store{entries: make([]vfs.Entry, 0, n), keys: make([]NameKey, 0, n), flags: make([]Flag, 0, n)}
	remap := make([]int32, len(s.entries))
	for i := range s.entries {
		if s.flags[i]&FlagRemoved != 0 {
			remap[i] = -1
			continue
		}
		remap[i] = int32(len(ns.entries))
		ns.entries = append(ns.entries, s.entries[i])
		ns.keys = append(ns.keys, s.keys[i])
		ns.flags = append(ns.flags, s.flags[i])
	}
	return ns, remap
}

// remapIDs rewrites ids in place via remap and drops removed ones.
func remapIDs(ids []int32, remap []int32) []int32 {
	out := ids[:0]
	for _, id := range ids {
		if n := remap[id]; n >= 0 {
			out = append(out, n)
		}
	}
	return out
}

// remapID maps a single id; -1 stays -1.
func remapID(id int32, remap []int32) int32 {
	if id < 0 || int(id) >= len(remap) {
		return -1
	}
	return remap[id]
}

// sortIDs sorts ids by the entries they refer to.
func sortIDs(ids []int32, es []vfs.Entry, keys []NameKey, s SortSpec) {
	slices.SortFunc(ids, func(a, b int32) int { return Compare(&es[a], &es[b], keys[a], keys[b], s) })
}
