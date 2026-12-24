package app

import (
	"fmt"
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs"
)

func files(names ...string) []vfs.Entry {
	es := make([]vfs.Entry, len(names))
	for i, n := range names {
		es[i] = vfs.Entry{Name: n, Size: int64(len(n))}
	}
	return es
}

func TestMatcher(t *testing.T) {
	cases := []struct {
		pat, name string
		want      bool
	}{
		{"", "anything", true},
		{"doc", "MyDocument.txt", true},
		{"DOC", "mydocument.txt", true},
		{"xyz", "MyDocument.txt", false},
		{"*.go", "main.go", true},
		{"*.go", "main.gox", false},
		{"*.GO", "Main.go", true},
		{"m?in*", "main.go", true},
		{"*a*b*c", "xaxxbxxc", true},
		{"*a*b*c", "xaxxbxx", false},
		{"ub", "Übel", true},
		{"übel", "UBEL.txt", true},
	}
	for _, c := range cases {
		m := newMatcher(c.pat, false)
		if got := m.match(c.name); got != c.want {
			t.Errorf("match(%q, %q) = %v, want %v", c.pat, c.name, got, c.want)
		}
	}
}

func TestParsePattern(t *testing.T) {
	p, err := ParsePattern("re:^a.*\\.txt$")
	if err != nil || !p.Match("ABC.TXT") || p.Match("b.txt") {
		t.Fatalf("regex pattern: err %v", err)
	}
	p, _ = ParsePattern("abc") // wildcard semantics: whole name
	if p.Match("xabcx") || !p.Match("ABC") {
		t.Fatal("plain pattern must match the whole name")
	}
	if _, err := ParsePattern("re:("); err == nil {
		t.Fatal("invalid regex accepted")
	}
}

func TestFilterAndHidden(t *testing.T) {
	es := files("alpha.go", "beta.txt", "gamma.go", "delta.md")
	es = append(es, vfs.Entry{Name: ".hidden.go", Attr: vfs.AttrHidden})
	l := newMemLister(es)

	l.SetFilter("*.go")
	if got := viewNames(l); !slices.Equal(got, []string{".hidden.go", "alpha.go", "gamma.go"}) {
		t.Fatalf("filter: %v", got)
	}
	if l.FilteredOut() != 2 {
		t.Fatalf("FilteredOut = %d", l.FilteredOut())
	}
	l.SetShowHidden(false)
	if got := viewNames(l); !slices.Equal(got, []string{"alpha.go", "gamma.go"}) {
		t.Fatalf("filter + hidden: %v", got)
	}
	l.SetFilter("")
	if l.Len() != 4 {
		t.Fatalf("without filter: %v", viewNames(l))
	}
}

func TestSelectionModes(t *testing.T) {
	l := newMemLister(files("a", "b", "c", "d", "e"))
	sel := func() []string { return l.SelectedNames() }

	l.Click(1, false, false)
	if !slices.Equal(sel(), []string{"b"}) {
		t.Fatalf("click: %v", sel())
	}
	l.Click(3, false, true) // shift: range from anchor b
	if !slices.Equal(sel(), []string{"b", "c", "d"}) {
		t.Fatalf("shift click: %v", sel())
	}
	l.Click(2, true, false) // ctrl: toggle c
	if !slices.Equal(sel(), []string{"b", "d"}) {
		t.Fatalf("ctrl click: %v", sel())
	}
	l.Click(4, true, true) // ctrl+shift: add range from anchor c
	if !slices.Equal(sel(), []string{"b", "c", "d", "e"}) {
		t.Fatalf("ctrl+shift click: %v", sel())
	}
	if l.SelFiles != 4 || l.SelBytes != 4 {
		t.Fatalf("counters: files %d bytes %d", l.SelFiles, l.SelBytes)
	}

	l.MoveCursor(0, false, false)
	if !slices.Equal(sel(), []string{"a"}) || l.Cursor != 0 {
		t.Fatalf("move: %v cursor %d", sel(), l.Cursor)
	}
	l.MoveCursor(2, false, true)
	if !slices.Equal(sel(), []string{"a", "b", "c"}) {
		t.Fatalf("shift move: %v", sel())
	}
	l.MoveCursor(4, true, false) // ctrl: cursor only
	if !slices.Equal(sel(), []string{"a", "b", "c"}) || l.Cursor != 4 {
		t.Fatalf("ctrl move: %v cursor %d", sel(), l.Cursor)
	}
	l.ToggleAtCursor()
	l.InvertSelection()
	if !slices.Equal(sel(), []string{"d"}) {
		t.Fatalf("toggle + invert: %v", sel())
	}
	l.RightClick(3) // already selected: keeps selection
	l.RightClick(0) // not selected: selects alone
	if !slices.Equal(sel(), []string{"a"}) {
		t.Fatalf("right click: %v", sel())
	}
	p, _ := ParsePattern("[bd]")
	if n := l.SelectPattern(p, true); n != 0 {
		t.Fatalf("pattern matched %d", n) // brackets are not wildcards
	}
	p, _ = ParsePattern("re:^[bd]$")
	l.SelectPattern(p, true)
	l.SelectAll()
	p, _ = ParsePattern("?")
	l.SelectPattern(p, false)
	if l.SelDirs+l.SelFiles != 0 || len(sel()) != 0 {
		t.Fatalf("deselect by pattern: %v", sel())
	}
}

func TestSelectionSurvivesSortAndDropsOnFilter(t *testing.T) {
	l := newMemLister(files("a.go", "b.txt", "c.go"))
	l.Click(0, false, false)
	l.Click(1, true, false)
	l.SetSort(ByName) // already sorted by name: flips to descending
	if !slices.Equal(l.SelectedNames(), []string{"b.txt", "a.go"}) {
		t.Fatalf("after sort: %v", l.SelectedNames())
	}
	l.SetFilter("*.go")
	if !slices.Equal(l.SelectedNames(), []string{"a.go"}) || l.SelFiles != 1 {
		t.Fatalf("filter must deselect hidden entries: %v (%d)", l.SelectedNames(), l.SelFiles)
	}
}

func TestInsertRemoveAndCompaction(t *testing.T) {
	var es []vfs.Entry
	for i := range 2000 {
		es = append(es, vfs.Entry{Name: fmt.Sprintf("f%04d", i), Size: 1})
	}
	l := newMemLister(es)
	l.MoveCursor(1999, false, false) // f1999, selected

	// Remove 1500 entries (enough tombstones to compact), then insert one.
	var ed edit
	for id := int32(0); id < 1500; id++ {
		l.removeID(id, &ed)
	}
	l.commit(ed)
	id := l.st.add(vfs.Entry{Name: "f0000x", Size: 5}, EntryKey(&vfs.Entry{Name: "f0000x"}))
	l.count(&l.st.entries[id], 1)
	l.insertIDs([]int32{id}, true)
	l.fixCursor()
	if l.Len() != 501 || l.Entry(0).Name != "f0000x" || l.Files != 501 || l.Bytes != 505 {
		t.Fatalf("len %d first %q files %d bytes %d", l.Len(), l.Entry(0).Name, l.Files, l.Bytes)
	}
	l.recompute(true) // compacts
	if len(l.st.entries) != 501 || l.st.removed != 0 {
		t.Fatalf("not compacted: %d entries, %d removed", len(l.st.entries), l.st.removed)
	}
	if l.Entry(l.Cursor).Name != "f1999" || !l.IsSelected(l.Cursor) || l.SelFiles != 1 {
		t.Fatalf("cursor/selection lost: %q", l.Entry(l.Cursor).Name)
	}
}

func BenchmarkFilter1M(b *testing.B) {
	es := make([]vfs.Entry, 1_000_000)
	for i := range es {
		es[i] = vfs.Entry{Name: fmt.Sprintf("Some_File_Name_%07d.txt", i)}
	}
	order := make([]int32, len(es))
	for i := range order {
		order[i] = int32(i)
	}
	for _, pat := range []string{"name_00042", "*_00042*.txt"} {
		b.Run(pat, func(b *testing.B) {
			f := viewFilter{m: newMatcher(pat, false), vis: ShowAll}
			for b.Loop() {
				filterIDs(order, es, f)
			}
		})
	}
}

// BenchmarkWatcherChanges applies 1,000 modified entries to a 100k listing.
func BenchmarkWatcherChanges(b *testing.B) {
	es := make([]vfs.Entry, 100_000)
	for i := range es {
		es[i] = vfs.Entry{Name: fmt.Sprintf("file%06d.txt", i), Size: 1}
	}
	items := make([]watchItem, 1000)
	for i := range items {
		n := fmt.Sprintf("file%06d.txt", i*97)
		items[i] = watchItem{name: n, entry: vfs.Entry{Name: n, Size: 2}, exists: true}
	}
	for b.Loop() {
		b.StopTimer()
		l := newMemLister(es)
		l.applyChanges(nil) // builds the name index outside the measurement
		b.StartTimer()
		l.applyChanges(items)
	}
}

func TestBandSelection(t *testing.T) {
	l := newMemLister(files("a", "b", "c", "d", "e"))
	sel := func() []string { return l.SelectedNames() }

	// Plain: the band replaces the selection; shrinking gives rows back.
	l.Click(0, false, false)
	l.BeginBand(false, false)
	if len(sel()) != 0 {
		t.Fatalf("plain start keeps %v", sel())
	}
	l.SetBand(1, 3)
	if !slices.Equal(sel(), []string{"b", "c", "d"}) {
		t.Fatalf("band 1..3: %v", sel())
	}
	l.SetBand(1, 2)
	if !slices.Equal(sel(), []string{"b", "c"}) {
		t.Fatalf("shrunk: %v", sel())
	}
	l.SetBand(9, 3) // from below the rows up to d
	if !slices.Equal(sel(), []string{"d", "e"}) {
		t.Fatalf("from below: %v", sel())
	}
	l.EndBand(9, 3)
	if l.Cursor != 3 || l.anchorPos() != 4 {
		t.Fatalf("cursor %d anchor %d", l.Cursor, l.anchorPos())
	}
	if l.SelFiles != 2 || l.SelBytes != 2 || l.Banding() {
		t.Fatalf("counters %d %d, banding %v", l.SelFiles, l.SelBytes, l.Banding())
	}

	// Shift adds to the selection at the start.
	l.BeginBand(false, true)
	l.SetBand(0, 1)
	if !slices.Equal(sel(), []string{"a", "b", "d", "e"}) {
		t.Fatalf("shift: %v", sel())
	}
	l.SetBand(0, 3) // over d: stays selected
	l.SetBand(0, 0)
	if !slices.Equal(sel(), []string{"a", "d", "e"}) {
		t.Fatalf("shift shrunk: %v", sel())
	}
	l.EndBand(0, 0)

	// Ctrl inverts the covered rows; leaving them restores them.
	l.BeginBand(true, false)
	l.SetBand(0, 3)
	if !slices.Equal(sel(), []string{"b", "c", "e"}) {
		t.Fatalf("ctrl: %v", sel())
	}
	l.SetBand(-5, -1) // above the rows: nothing covered
	if !slices.Equal(sel(), []string{"a", "d", "e"}) {
		t.Fatalf("ctrl, nothing covered: %v", sel())
	}
	l.EndBand(0, 0)
	if l.SelFiles != 3 {
		t.Fatalf("counter %d", l.SelFiles)
	}
}

// TestBandSelectionHit: a band with a hit test covers only the rows it
// hits; rows it no longer hits get their state from the start back.
func TestBandSelectionHit(t *testing.T) {
	l := newMemLister(files("a", "bbbb", "c", "dddd", "e"))
	sel := func() []string { return l.SelectedNames() }
	long := func(pos int) bool { return pos == 1 || pos == 3 } // the band right of short names

	l.BeginBand(false, false)
	l.SetBandHit(0, 4, nil)
	if len(sel()) != 5 {
		t.Fatalf("without hit test: %v", sel())
	}
	l.SetBandHit(0, 4, long)
	if !slices.Equal(sel(), []string{"bbbb", "dddd"}) {
		t.Fatalf("long names: %v", sel())
	}
	l.SetBandHit(0, 4, func(int) bool { return false })
	if len(sel()) != 0 {
		t.Fatalf("hits none: %v", sel())
	}
	l.EndBand(0, 4)
	if l.Cursor != 0 {
		t.Fatalf("a band that hit nothing moved the cursor to %d", l.Cursor)
	}

	// Shift keeps the start; Ctrl inverts only what it hits.
	l.Click(0, false, false)
	l.BeginBand(false, true)
	l.SetBandHit(0, 4, long)
	if !slices.Equal(sel(), []string{"a", "bbbb", "dddd"}) {
		t.Fatalf("shift: %v", sel())
	}
	l.SetBandHit(0, 4, func(pos int) bool { return pos == 3 })
	if !slices.Equal(sel(), []string{"a", "dddd"}) {
		t.Fatalf("shift, band moved right: %v", sel())
	}
	l.EndBand(0, 4)
	l.BeginBand(true, false)
	l.SetBandHit(0, 4, long)
	if !slices.Equal(sel(), []string{"a", "bbbb"}) {
		t.Fatalf("ctrl: %v", sel())
	}
	l.EndBand(0, 4)
	if l.Cursor != 4 {
		t.Fatalf("cursor %d", l.Cursor)
	}
}

func TestSortCreatedAndExt(t *testing.T) {
	es := []vfs.Entry{
		{Name: "b.txt", Created: 30},
		{Name: "a.zip", Created: 10},
		{Name: ".gitignore", Created: 20},
		{Name: "dir", Created: 40, Attr: vfs.AttrDir},
	}
	names := func() []string {
		var out []string
		for _, e := range es {
			out = append(out, e.Name)
		}
		return out
	}
	SortEntries(es, SortSpec{Key: ByCreated})
	if want := []string{"dir", "a.zip", ".gitignore", "b.txt"}; !slices.Equal(names(), want) {
		t.Fatalf("by created: %v", names())
	}
	SortEntries(es, SortSpec{Key: ByExt, Desc: true})
	if want := []string{"dir", "a.zip", "b.txt", ".gitignore"}; !slices.Equal(names(), want) {
		t.Fatalf("by ext desc: %v", names())
	}
	for name, want := range map[string]string{"a.zip": "zip", ".gitignore": "", "noext": "", "x.tar.gz": "gz"} {
		if got := Extension(&vfs.Entry{Name: name}); got != want {
			t.Errorf("Extension(%q) = %q, want %q", name, got, want)
		}
	}
	if got := Extension(&vfs.Entry{Name: "d.x", Attr: vfs.AttrDir}); got != "" {
		t.Errorf("folder extension %q", got)
	}
}

func TestSortLevels(t *testing.T) {
	es := []vfs.Entry{
		{Name: "c.txt", Size: 1, ModTime: 2},
		{Name: "a.txt", Size: 2, ModTime: 1},
		{Name: "b.zip", Size: 1, ModTime: 1},
		{Name: "d.zip", Size: 2, ModTime: 1},
		{Name: "e.txt", Size: 1, ModTime: 1},
		{Name: "dir", Size: 9, Attr: vfs.AttrDir},
	}
	names := func() []string {
		var out []string
		for _, e := range es {
			out = append(out, e.Name)
		}
		return out
	}
	// Size ascending, then modified descending, ties by name.
	s := SortSpec{Key: BySize}.Added(ByModified).Added(ByModified)
	SortEntries(es, s)
	if want := []string{"dir", "c.txt", "b.zip", "e.txt", "a.txt", "d.zip"}; !slices.Equal(names(), want) {
		t.Fatalf("size, modified desc: %v", names())
	}
	// Three levels: type descending, size, name.
	s = SortSpec{Key: ByType, Desc: true}.Added(BySize).Added(ByModified)
	SortEntries(es, s)
	if want := []string{"dir", "b.zip", "d.zip", "e.txt", "c.txt", "a.txt"}; !slices.Equal(names(), want) {
		t.Fatalf("type desc, size, modified: %v", names())
	}

	// Building the levels.
	lv := func(s SortSpec) []SortLevel { return s.Levels() }
	s = SortSpec{Key: ByName}
	s = s.Added(BySize)
	if got := lv(s); !slices.Equal(got, []SortLevel{{ByName, false}, {BySize, false}}) {
		t.Fatalf("added: %v", got)
	}
	s = s.Added(ByName) // flips at its level
	if got := lv(s); !slices.Equal(got, []SortLevel{{ByName, true}, {BySize, false}}) {
		t.Fatalf("flipped: %v", got)
	}
	s = s.Added(ByType).Added(ByModified) // replaces the last of three
	if got := lv(s); !slices.Equal(got, []SortLevel{{ByName, true}, {BySize, false}, {ByModified, false}}) {
		t.Fatalf("replaced: %v", got)
	}
	if got := lv(s.Clicked(ByName)); !slices.Equal(got, []SortLevel{{ByName, false}}) {
		t.Fatalf("click on the first: %v", got)
	}
	if got := lv(s.Clicked(BySize)); !slices.Equal(got, []SortLevel{{BySize, false}}) {
		t.Fatalf("click on another: %v", got)
	}
	if got := SortOf([]SortLevel{{BySize, true}, {BySize, false}, {ByName, false}, {ByType, false}, {ByAttr, false}}); !slices.Equal(lv(got), []SortLevel{{BySize, true}, {ByName, false}, {ByType, false}}) {
		t.Fatalf("SortOf: %v", lv(got))
	}
	if SortOf(nil) != (SortSpec{}) {
		t.Fatal("SortOf(nil)")
	}
}

// A band over a grid (list view: 3 per column) covers a rectangle.
func TestBandGrid(t *testing.T) {
	// Columns: a b c | d e f | g h
	l := newMemLister(files("a", "b", "c", "d", "e", "f", "g", "h"))
	sel := func() []string { return l.SelectedNames() }
	l.BeginBand(false, false)
	l.SetBandGrid(1, 7, 3) // b to h: places 1 of columns 0..2
	if !slices.Equal(sel(), []string{"b", "e", "h"}) {
		t.Fatalf("one place: %v", sel())
	}
	l.SetBandGrid(4, 2, 3) // e to c: places 1..2 of columns 0..1
	if !slices.Equal(sel(), []string{"b", "c", "e", "f"}) {
		t.Fatalf("rectangle: %v", sel())
	}
	l.SetBandGrid(13, 7, 3) // from right of the columns (column 4) to h
	if !slices.Equal(sel(), []string{"h"}) {
		t.Fatalf("from the right: %v", sel())
	}
	l.SetBandGrid(-3, 0, 3) // left of the columns (column -1, place 0) to a
	if !slices.Equal(sel(), []string{"a"}) {
		t.Fatalf("from the left: %v", sel())
	}
	l.EndBand(-3, 0)

	// Ctrl inverts the rectangle only.
	l.BeginBand(true, false)
	l.SetBandGrid(0, 4, 3)
	if !slices.Equal(sel(), []string{"b", "d", "e"}) {
		t.Fatalf("ctrl: %v", sel())
	}
	l.EndBand(0, 4)
}

// Jump goes to the next name with a prefix, from the cursor and around;
// without a match the cursor stays.
func TestJump(t *testing.T) {
	l := newMemLister(files("Alpha", "apple", "beta", "Bravo", "cherry"))
	at := func() string { return l.Entry(l.Cursor).Name }
	l.MoveCursor(2, false, false) // beta
	if !l.Jump("B", false) || at() != "beta" {
		t.Fatalf("from the cursor: %q", at())
	}
	if !l.Jump("b", true) || at() != "Bravo" || !slices.Equal(l.SelectedNames(), []string{"Bravo"}) {
		t.Fatalf("next: %q %v", at(), l.SelectedNames())
	}
	if !l.Jump("b", true) || at() != "beta" {
		t.Fatalf("around: %q", at())
	}
	if !l.Jump("ap", false) || at() != "apple" {
		t.Fatalf("prefix: %q", at())
	}
	if l.Jump("x", true) || at() != "apple" {
		t.Fatal("no match must not move")
	}
}

// TestListerStartsWithoutSystem: a new lister shows hidden entries but no
// system entries until asked.
func TestListerStartsWithoutSystem(t *testing.T) {
	es := append(files("plain.txt"),
		vfs.Entry{Name: "hid.txt", Attr: vfs.AttrHidden},
		vfs.Entry{Name: "sys.txt", Attr: vfs.AttrSystem})
	l := newMemLister(es)
	if !l.ShowHidden || l.ShowSystem {
		t.Fatalf("hidden %v system %v", l.ShowHidden, l.ShowSystem)
	}
	if got := viewNames(l); !slices.Equal(got, []string{"hid.txt", "plain.txt"}) {
		t.Fatalf("shown %v", got)
	}
}

func TestHiddenAndSystemSeparate(t *testing.T) {
	es := files("plain.txt")
	es = append(es,
		vfs.Entry{Name: "hid.txt", Attr: vfs.AttrHidden},
		vfs.Entry{Name: "sys.txt", Attr: vfs.AttrSystem},
		vfs.Entry{Name: "both.txt", Attr: vfs.AttrHidden | vfs.AttrSystem})
	l := newMemLister(es)
	cases := []struct {
		hidden, system bool
		want           []string
	}{
		{true, true, []string{"both.txt", "hid.txt", "plain.txt", "sys.txt"}},
		{true, false, []string{"hid.txt", "plain.txt"}},
		{false, true, []string{"plain.txt", "sys.txt"}},
		{false, false, []string{"plain.txt"}},
	}
	for _, c := range cases {
		l.SetShowHidden(c.hidden)
		l.SetShowSystem(c.system)
		if got := viewNames(l); !slices.Equal(got, c.want) {
			t.Fatalf("hidden %v system %v: %v, want %v", c.hidden, c.system, got, c.want)
		}
	}
	if (Visibility{Hidden: true}).Shows(&es[3]) {
		t.Fatal("an entry with both attributes needs both switches")
	}
}

func TestTreeSettingsSystemFallback(t *testing.T) {
	if !(TreeSettings{ShowHidden: true}).SystemShown() || (TreeSettings{}).SystemShown() {
		t.Fatal("missing showSystem should follow showHidden")
	}
	off := false
	if (TreeSettings{ShowHidden: true, ShowSystem: &off}).SystemShown() {
		t.Fatal("explicit showSystem ignored")
	}
}

// A file that changes over and over (a growing log) does not grow the
// store without bound; selection and cursor stay on their entries.
func TestWatcherChangesCompact(t *testing.T) {
	l := newMemLister(files("a", "b", "log.txt"))
	l.Click(2, false, false)
	for i := range 2000 {
		l.applyChanges([]watchItem{{name: "log.txt", entry: vfs.Entry{Name: "log.txt", Size: int64(i)}, exists: true}})
	}
	if n := len(l.st.entries); n > 1000 {
		t.Fatalf("store holds %d entries for 3 files", n)
	}
	if got := l.SelectedNames(); !slices.Equal(got, []string{"log.txt"}) {
		t.Fatalf("selection %v", got)
	}
	if e, ok := l.CursorEntry(); !ok || e.Name != "log.txt" || e.Size != 1999 {
		t.Fatalf("cursor on %v", e)
	}
}
