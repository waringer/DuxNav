package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/vfs"
)

// groupText shows the groups of l with the names of their rows.
func groupText(l *Lister) string {
	var gs []string
	for _, g := range l.Groups() {
		var ns []string
		for i := range g.N {
			ns = append(ns, l.Entry(g.First+i).DisplayName())
		}
		gs = append(gs, g.Label+": "+strings.Join(ns, " "))
	}
	return strings.Join(gs, " | ")
}

// TestGroups (L1b1): the groups of each column with folders in the group of
// their name, before the files, or in one of their own at the top; the sort
// orders the rows of a group, and the groups if it is by the same column.
func TestGroups(t *testing.T) {
	dir := func(n string) vfs.Entry { return vfs.Entry{Name: n, Attr: vfs.AttrDir} }
	file := func(n string, size int64) vfs.Entry { return vfs.Entry{Name: n, Size: size} }
	es := []vfs.Entry{
		file("apple.txt", 10), file("Äpfel.TXT", 5), dir("zoo"), dir("art"), file("_x", 0), file("7up.jpg", 2<<20),
		file("Šum.jpg", 16<<10), file("sun", 16<<10+1), file(".rc", 5<<30), file("я.txt", 4<<30),
	}
	for _, c := range []struct {
		group SortKey
		sort  SortSpec
		want  string
	}{
		{ByName, SortSpec{}, "Other: _x .rc | 0–9: 7up.jpg | A: art Äpfel.TXT apple.txt | S: Šum.jpg sun | Z: zoo | Я: я.txt"},
		{ByName, SortSpec{Key: BySize, Desc: true}, "Other: .rc _x | 0–9: 7up.jpg | A: art apple.txt Äpfel.TXT | S: sun Šum.jpg | Z: zoo | Я: я.txt"},
		{ByName, SortSpec{Desc: true}, "Я: я.txt | Z: zoo | S: sun Šum.jpg | A: art apple.txt Äpfel.TXT | 0–9: 7up.jpg | Other: .rc _x"},
		{ByType, SortSpec{}, "Folders: art zoo | File: _x .rc sun | JPG File: 7up.jpg Šum.jpg | TXT File: Äpfel.TXT apple.txt я.txt"},
		{ByType, SortSpec{Key: ByType, Desc: true}, "Folders: zoo art | TXT File: я.txt apple.txt Äpfel.TXT | JPG File: Šum.jpg 7up.jpg | File: .rc sun _x"},
		{ByExt, SortSpec{Key: BySize}, "Folders: art zoo | No extension: _x sun .rc | jpg: Šum.jpg 7up.jpg | txt: Äpfel.TXT apple.txt я.txt"},
		{BySize, SortSpec{}, "Folders: art zoo | Empty: _x | Up to 16 KB: Äpfel.TXT apple.txt Šum.jpg | 16 KB – 1 MB: sun | 1 – 128 MB: 7up.jpg | 1 – 4 GB: я.txt | Over 4 GB: .rc"},
	} {
		l := newMemLister(slices.Clone(es))
		l.SetGroup(GroupBy(c.group))
		l.SetSortSpec(c.sort) // keeps the group
		// The collation decides which of _x and .rc and of the apples is first.
		if got := groupText(l); normal(got) != normal(c.want) {
			t.Errorf("group %d, sort %+v:\n%s\nwant\n%s", c.group, c.sort, got, c.want)
		}
	}
	l := newMemLister(es)
	if l.Groups() != nil {
		t.Error("groups without SetGroup")
	}
	l.SetGroup(GroupBy(ByType))
	l.SetSort(BySize)
	l.SetSortSpec(l.Sort.Added(ByName))
	if l.Sort.Group != GroupBy(ByType) {
		t.Error("a click on a header dropped the grouping")
	}
	l.SetFilter("jpg")
	if got := groupText(l); got != "JPG File: Šum.jpg 7up.jpg" {
		t.Errorf("filtered: %s", got)
	}
	l.SetFilter("")
	l.SetGroup(GroupNone)
	if l.Groups() != nil || !l.Entry(0).IsDir() {
		t.Error("grouping not switched off")
	}
}

// normal gives the order the collation may decide otherwise one spelling.
func normal(s string) string {
	for _, p := range [][2]string{{"_x .rc", ".rc _x"}, {"Äpfel.TXT apple.txt", "apple.txt Äpfel.TXT"}} {
		s = strings.ReplaceAll(s, p[0], p[1])
	}
	return s
}

// TestGroupsVirtual: the columns of the recycle bin, of search results and
// of This PC; the drives are no folders there.
func TestGroupsVirtual(t *testing.T) {
	hit := func(name, folder string) vfs.Entry {
		return vfs.Entry{Name: name, Ext: &vfs.EntryExt{Origin: folder}}
	}
	drive := func(name string, kind i18n.Msg, fs string) vfs.Entry {
		return vfs.Entry{Name: name, Attr: vfs.AttrDir, Ext: &vfs.EntryExt{Kind: kind, FS: fs}}
	}
	hits := []vfs.Entry{hit("a", "x2"), hit("b", "x10"), hit("c", ""), hit("d", "X2")}
	drives := []vfs.Entry{drive("C", "Local Disk", "NTFS"), drive("D", "CD Drive", ""), drive("E", "Local Disk", "exFAT")}
	for _, c := range []struct {
		es    []vfs.Entry
		group SortKey
		want  string
	}{
		{hits, ByFolder, "Folder of the search: c | x2: a d | x10: b"},
		{hits, ByOrigin, "Unknown location: c | x2: a d | x10: b"},
		{drives, ByType, "CD Drive: D | Local Disk: C E"},
		{drives, ByFS, "Not ready: D | exFAT: E | NTFS: C"},
	} {
		l := newMemLister(slices.Clone(c.es))
		l.SetGroup(GroupBy(c.group))
		if got := groupText(l); got != c.want {
			t.Errorf("group %d: %s\nwant %s", c.group, got, c.want)
		}
	}
}

// TestGroupsView: List shows the entries without groups, and so sorted
// across them; the other views have them back.
func TestGroupsView(t *testing.T) {
	l := newMemLister([]vfs.Entry{{Name: "a.txt"}, {Name: "b.jpg"}, {Name: "c.txt"}})
	l.SetGroup(GroupBy(ByType))
	names := func() string {
		var ns []string
		for i := range l.Len() {
			ns = append(ns, l.Entry(i).Name)
		}
		return strings.Join(ns, " ")
	}
	for _, c := range []struct {
		view  ViewMode
		names string
		n     int
	}{{ViewDetails, "b.jpg a.txt c.txt", 2}, {ViewList, "a.txt b.jpg c.txt", 0}, {ViewPower, "b.jpg a.txt c.txt", 2}, {ViewList, "a.txt b.jpg c.txt", 0}, {ViewIcons, "b.jpg a.txt c.txt", 2}, {ViewHugeIcons, "b.jpg a.txt c.txt", 2}, {ViewDetails, "b.jpg a.txt c.txt", 2}} {
		l.SetView(c.view)
		if names() != c.names || len(l.Groups()) != c.n {
			t.Errorf("%v: %s, %d groups", c.view, names(), len(l.Groups()))
		}
	}
	if l.Sort.Group != GroupBy(ByType) {
		t.Error("List dropped the grouping")
	}
}

// checkGroups fails unless the groups of l cover its rows, neighbours
// differ and no label comes twice.
func checkGroups(t *testing.T, what string, l *Lister, want int) {
	t.Helper()
	gs, next, seen := l.Groups(), 0, map[string]bool{}
	for _, g := range gs {
		if g.First != next || g.N <= 0 || seen[g.Label] {
			t.Fatalf("%s: group %+v (next row %d) in %+v", what, g, next, gs)
		}
		for i := range g.N {
			if _, got := groupTitle(l.Entry(g.First+i), l.by); got != g.Label {
				t.Fatalf("%s: row %d of %s belongs to %s", what, g.First+i, g.Label, got)
			}
		}
		seen[g.Label], next = true, next+g.N
	}
	if len(gs) != want || next != l.Len() {
		t.Fatalf("%s: %d groups of %d rows, want %d of %d", what, len(gs), next, want, l.Len())
	}
}

// TestGroupsBackground: while a large listing is sorted in the background,
// changes the watcher reports go where the rows shown until then belong;
// afterwards the new groups hold them too. Switching the view back before
// the sort is done keeps the groups.
func TestGroupsBackground(t *testing.T) {
	es := make([]vfs.Entry, syncSortLimit*2)
	for i := range es {
		es[i] = vfs.Entry{Name: fmt.Sprintf("%c%05d.e%d", 'a'+i%7, i, i%3), Size: int64(i % 2)}
	}
	l := newMemLister(es)
	waitView(t, l)
	add := func(n string) { l.applyChanges([]watchItem{{name: n, entry: vfs.Entry{Name: n}, exists: true}}) }
	l.SetGroup(GroupBy(ByName))
	waitView(t, l)
	checkGroups(t, "by name", l, 7)
	l.SetGroup(GroupBy(ByExt))
	if !l.Sorting {
		t.Fatal("sorted at once")
	}
	add("c.new")
	add("a.e1")
	checkGroups(t, "sorting", l, 7)
	waitView(t, l)
	checkGroups(t, "by extension", l, 4)

	l.SetView(ViewList)
	l.SetView(ViewDetails)
	waitView(t, l)
	checkGroups(t, "List and back", l, 4)

	// A large listing that still loads is in no order.
	l.appendEntries([]vfs.Entry{{Name: "late.e0"}}, newNameCollator().keys([]vfs.Entry{{Name: "late.e0"}}))
	if l.Groups() != nil {
		t.Fatal("groups of an unsorted listing")
	}
}

// BenchmarkSortGrouped sorts 1M entries without and with groups.
func BenchmarkSortGrouped(b *testing.B) {
	es := make([]vfs.Entry, 1_000_000)
	for i := range es {
		n := i * 7919 % len(es)
		es[i] = vfs.Entry{Name: fmt.Sprintf("%c%06d.ex%d", 'a'+n%26, n, n%40), Size: int64(n), ModTime: 1_700_000_000 + int64(n)*80}
	}
	ks := newNameCollator().keys(es)
	ids := make([]int32, len(es))
	for _, c := range []struct {
		name string
		s    SortSpec
	}{{"none", SortSpec{}}, {"name", SortSpec{Group: GroupBy(ByName)}}, {"type", SortSpec{Group: GroupBy(ByType)}}, {"size", SortSpec{Group: GroupBy(BySize)}}, {"date", (&Lister{Sort: SortSpec{Group: GroupBy(ByModified)}}).orderSpec()}} {
		b.Run(c.name, func(b *testing.B) {
			for b.Loop() {
				for i := range ids {
					ids[i] = int32(i)
				}
				sortIDs(ids, es, ks, c.s)
			}
		})
	}
}
