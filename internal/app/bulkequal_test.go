package app

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs"
)

// listState describes everything a change of l may touch. Where the cursor
// row is only a clamped position (its entry is gone), exact tells whether it
// counts: it depends on how many entries there were in between.
func listState(l *Lister, exact bool) string {
	var b strings.Builder
	name := func(id int32) string {
		if id < 0 {
			return "-"
		}
		return l.st.entries[id].Name
	}
	for _, id := range l.view {
		e := &l.st.entries[id]
		fmt.Fprintf(&b, "%s %d %d %x|", e.Name, e.Size, e.ModTime, l.st.flags[id])
	}
	b.WriteString("\norder ")
	for _, id := range l.order {
		b.WriteString(name(id) + "|")
	}
	fmt.Fprintf(&b, "\n%d %d %d sel %d %d %d %d", l.Dirs, l.Files, l.Bytes, l.SelDirs, l.SelFiles, l.SelBytes, l.selDirsSized)
	fmt.Fprintf(&b, "\nanchor %s cursor %s", name(l.anchorID), name(l.cursorID))
	if exact || l.cursorID >= 0 {
		fmt.Fprintf(&b, " at %d", l.Cursor)
	}
	fmt.Fprintf(&b, "\nghosts %v", l.ghosts)
	fmt.Fprintf(&b, "\nindex %v", slices.Sorted(maps.Keys(l.byName)))
	fmt.Fprintf(&b, "\nsizes %v", slices.Sorted(maps.Keys(l.Sizes.m)))
	return b.String()
}

// collapsedState is listState without selection and cursor, with the groups.
func collapsedState(l *Lister) string {
	var b strings.Builder
	for _, id := range l.rows {
		e := &l.st.entries[id]
		fmt.Fprintf(&b, "%s %d %d|", e.Name, e.Size, e.ModTime)
	}
	fmt.Fprintf(&b, "\n%v\n%d %d %d %v", l.Groups(), l.Dirs, l.Files, l.Bytes, l.ghosts)
	return b.String()
}

// randomLister returns a listing of files and folders (some with a known
// size), sorted, filtered and with a selection by r.
func randomLister(r *rand.Rand) *Lister {
	var es []vfs.Entry
	for i := range 100 + r.IntN(200) {
		es = append(es, randomEntry(r, i))
	}
	l := newMemLister(nil)
	l.Sizes = NewDirSizes(nil, func() {})
	for _, p := range []string{"mem", "mem/d0001/x", "other"} {
		l.Sizes.m[pathKey(p)] = &sizeEntry{path: p, size: DirSize{Done: true, Bytes: 7}}
	}
	for _, e := range es {
		if e.IsDir() && r.IntN(2) == 0 {
			p := JoinChild("mem", e.Name)
			l.Sizes.m[pathKey(p)] = &sizeEntry{path: p, size: DirSize{Done: true, Bytes: int64(r.IntN(50))}}
		}
	}
	l.appendEntries(es, newNameCollator().keys(es))
	l.Sort = SortOf([]SortLevel{{Key: SortKey(r.IntN(int(ByCreated))), Desc: r.IntN(2) == 0}, {Key: BySize}})
	if keys := []SortKey{ByName, BySize, ByType, ByExt, ByModified}; r.IntN(2) == 0 {
		l.Sort.Group = GroupBy(keys[r.IntN(len(keys))])
	}
	l.recompute(true)
	if r.IntN(3) == 0 {
		l.SetFilter("1")
	}
	if gs := l.Groups(); r.IntN(2) == 0 {
		for _, g := range gs {
			if r.IntN(2) == 0 {
				l.Collapse(g.Label, true)
			}
		}
	}
	for i := range l.Len() {
		if r.IntN(4) == 0 {
			l.Click(i, true, false)
		}
	}
	return l
}

func randomEntry(r *rand.Rand, i int) vfs.Entry {
	if i%5 == 0 {
		return vfs.Entry{Name: fmt.Sprintf("d%04d", i), Attr: vfs.AttrDir, ModTime: int64(r.IntN(9))}
	}
	return vfs.Entry{Name: fmt.Sprintf("f%04d.txt", i), Size: int64(r.IntN(9)), ModTime: int64(r.IntN(9))}
}

// randomChanges are n changes, some of the same name.
func randomChanges(r *rand.Rand, n int) []watchItem {
	items := make([]watchItem, n)
	for i := range items {
		e := randomEntry(r, r.IntN(400))
		if items[i].name = e.Name; r.IntN(3) > 0 {
			items[i].entry, items[i].exists = e, true
		}
	}
	return items
}

// TestBulkEqualsSingly: changes applied together leave the listing as the
// same changes applied one by one, whatever its sort, filter, selection,
// placeholders and known folder sizes.
func TestBulkEqualsSingly(t *testing.T) {
	folded := 0 // listings with something in collapsed groups
	for seed := range uint64(400) {
		var ls [2]*Lister
		for i := range ls { // the same twice
			r := rand.New(rand.NewPCG(seed, 1))
			l := randomLister(r)
			var ghosts []vfs.Entry
			for range r.IntN(60) {
				ghosts = append(ghosts, randomEntry(r, r.IntN(400)))
			}
			l.SetPlaceholders(1, ghosts)
			for n := range l.ghosts {
				l.ghosts[n] = len(n)%2 == 0 // folders are not resolving
			}
			items := randomChanges(r, 1+r.IntN(200))
			if i == 0 {
				l.applyChanges(items)
			} else {
				for _, it := range items {
					l.applyChanges([]watchItem{it})
				}
			}
			ls[i] = l
		}
		state := func(l *Lister) string { return listState(l, false) }
		if len(ls[0].shut) > 0 {
			// One by one an entry may pass through a collapsed group, which
			// deselects it.
			state = collapsedState
		}
		if a, b := state(ls[0]), state(ls[1]); a != b {
			t.Fatalf("seed %d\ntogether:\n%s\n\none by one:\n%s", seed, a, b)
		}
		l := ls[0]
		sorted := slices.Clone(l.order)
		sortIDs(sorted, l.st.entries, l.st.keys, l.by)
		if !slices.Equal(sorted, l.order) || !slices.Equal(filterIDs(sorted, l.st.entries, l.filter), l.rows) {
			t.Fatalf("seed %d: order or rows are not sorted", seed)
		}
		var open []int32 // the rows of the groups that are not collapsed
		for _, id := range l.rows {
			if l.by.Group == GroupNone || !l.shut[foldKey(groupKeyOf(&l.st.entries[id], l.by))] {
				open = append(open, id)
			} else if l.st.selected(id) {
				t.Fatalf("seed %d: selected in a collapsed group", seed)
			}
		}
		if !slices.Equal(open, l.view) {
			t.Fatalf("seed %d: %d rows shown, want %d", seed, len(l.view), len(open))
		}
		if len(open) < len(l.rows) {
			folded++
		}
	}
	if folded < 20 {
		t.Fatalf("only %d listings with collapsed groups", folded)
	}
}

// groupKeyOf is the key of the group of e.
func groupKeyOf(e *vfs.Entry, s SortSpec) string {
	key, _ := groupTitle(e, s)
	return key
}
