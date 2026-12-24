package app

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// bulkLister returns a sorted listing of n files, its name index built.
func bulkLister(n int) *Lister {
	es := make([]vfs.Entry, n)
	for i := range es {
		es[i] = vfs.Entry{Name: fmt.Sprintf("file%06d.txt", i), Size: 1}
	}
	l := newMemLister(es)
	for l.Sorting { // a large list is sorted in the background
		l.Update()
	}
	l.idByName("")
	return l
}

// BenchmarkBulkChanges measures what the UI goroutine does with many
// changes at once in a folder of 100,000 files.
func BenchmarkBulkChanges(b *testing.B) {
	const total = 100_000
	run := func(name string, prepare func(n int) (*Lister, func())) {
		for _, n := range []int{1000, 10_000, total} {
			b.Run(fmt.Sprintf("%s/%d", name, n), func(b *testing.B) {
				for b.Loop() {
					b.StopTimer()
					_, f := prepare(n)
					b.StartTimer()
					f()
				}
			})
		}
	}
	changes := func(n int, exists bool) []watchItem {
		items := make([]watchItem, n)
		for i, k := range rand.New(rand.NewPCG(1, 2)).Perm(total)[:n] {
			n := fmt.Sprintf("file%06d.txt", k)
			if items[i].name = n; exists {
				items[i] = foundItem(n, vfs.Entry{Name: n, Size: 2})
			}
		}
		return items
	}
	ghosts := func(n int) []vfs.Entry {
		es := make([]vfs.Entry, n)
		for i := range es {
			es[i] = vfs.Entry{Name: fmt.Sprintf("file%06dx.txt", i), Size: 1}
		}
		return es
	}
	run("modified", func(n int) (*Lister, func()) {
		l, items := bulkLister(total), changes(n, true)
		return l, func() { l.applyChanges(items) }
	})
	run("removed", func(n int) (*Lister, func()) {
		l, items := bulkLister(total), changes(n, false)
		return l, func() { l.applyChanges(items) }
	})
	run("placeholders", func(n int) (*Lister, func()) {
		l, es := bulkLister(total), ghosts(n)
		return l, func() { l.SetPlaceholders(1, es) }
	})
	run("resolved", func(n int) (*Lister, func()) {
		l, es := bulkLister(total), ghosts(n)
		l.SetPlaceholders(1, es)
		items := make([]watchItem, n)
		for i := range es {
			l.ghosts[es[i].Name] = true
			items[i].name = es[i].Name
		}
		return l, func() { l.applyChanges(items) }
	})
}

// TestWaitingChangesTogether: all changes that wait for a frame (the window
// was minimized) change the listing once, not once each; the last state of
// a name counts.
func TestWaitingChangesTogether(t *testing.T) {
	l := bulkLister(3000)
	l.Click(5, false, false)
	for size := range int64(20) {
		var u watchUpdate
		for i := range 500 {
			n := fmt.Sprintf("file%06d.txt", i)
			u.items = append(u.items, foundItem(n, vfs.Entry{Name: n, Size: size + 2}))
		}
		l.inbox.watch = append(l.inbox.watch, u)
	}
	l.inbox.watch = append(l.inbox.watch, watchUpdate{items: []watchItem{{name: "file000000.txt"}}})
	before := l.Content
	l.Update()
	if n := l.Content - before; n > 5 {
		t.Errorf("the rows changed %d times", n)
	}
	if l.Len() != 2999 || l.Files != 2999 || l.Bytes != 499*21+2500 {
		t.Errorf("%d rows, %d files, %d bytes", l.Len(), l.Files, l.Bytes)
	}
	if l.Cursor != 4 || l.Entry(4).Name != "file000005.txt" || !slices.Equal(l.SelectedNames(), []string{"file000005.txt"}) {
		t.Errorf("cursor %d on %s, selected %v", l.Cursor, l.Entry(l.Cursor).Name, l.SelectedNames())
	}
}

// TestJoinChanges: updates are joined up to an overflow; one with a renamed
// hit begins a new part, so a hit renamed twice keeps selection and cursor.
func TestJoinChanges(t *testing.T) {
	found := func(n, from string) watchItem {
		it := foundItem(n, vfs.Entry{Name: n})
		it.from = from
		return it
	}
	l := newMemLister(files("a", "x"))
	l.Click(0, false, false)
	l.inbox.watch = []watchUpdate{
		{items: []watchItem{found("y", "")}},
		{items: []watchItem{{name: "a"}, found("b", "a")}},
		{items: []watchItem{{name: "b"}, found("c", "b")}},
		{items: []watchItem{found("z", "")}},
	}
	parts, overflow := joinChanges(slices.Clone(l.inbox.watch))
	if len(parts) != 3 || len(parts[2]) != 3 || overflow {
		t.Fatalf("%d parts, overflow %v", len(parts), overflow)
	}
	l.Update()
	if got := viewNames(l); !slices.Equal(got, []string{"c", "x", "y", "z"}) {
		t.Fatalf("rows %v", got)
	}
	if !l.IsSelected(0) || l.Cursor != 0 || l.cursorID != l.view[0] {
		t.Fatalf("selected %v, cursor %d", l.SelectedNames(), l.Cursor)
	}
	us := []watchUpdate{{items: []watchItem{{name: "a"}}}, {overflow: true}, {items: []watchItem{{name: "b"}}}}
	if parts, overflow = joinChanges(us); len(parts) != 1 || len(parts[0]) != 1 || !overflow {
		t.Fatalf("with overflow: %v %v", parts, overflow)
	}
}

// TestMergeUnsorted: changes to a large listing not sorted yet lose no entry.
func TestMergeUnsorted(t *testing.T) {
	l := newMemLister(files("d", "a", "c", "b"))
	l.order, l.view = []int32{0, 1, 2, 3}, []int32{0, 1, 2, 3}
	l.applyChanges([]watchItem{foundItem("aa", vfs.Entry{Name: "aa"}), {name: "c"}, foundItem("e", vfs.Entry{Name: "e"})})
	got := viewNames(l)
	slices.Sort(got)
	if !slices.Equal(got, []string{"a", "aa", "b", "d", "e"}) || len(l.order) != 5 {
		t.Fatalf("rows %v, %d in order", got, len(l.order))
	}
}

// TestChangeKeysInBackground: the sort key of an entry read again comes
// with it from the goroutine that read it.
func TestChangeKeysInBackground(t *testing.T) {
	l := newMemLister(files("a"))
	l.fs = statFS{"g": {Name: "g"}}
	l.SetPlaceholders(1, files("g"))
	l.SetPlaceholders(2, nil)
	waiting := func() []watchUpdate {
		l.mu.Lock()
		defer l.mu.Unlock()
		return l.inbox.watch
	}
	for end := time.Now().Add(5 * time.Second); len(waiting()) == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the placeholder was not looked up")
		}
	}
	if it := waiting()[0].items[0]; it.key != EntryKey(&it.entry) {
		t.Fatalf("no sort key: %+v", it)
	}
}

// TestChangesDropSizes: a changed file drops the sizes of its folder and of
// those above, not of a subfolder; a changed subfolder also its own, and its
// row shows none, whatever size the disk names for the folder itself.
func TestChangesDropSizes(t *testing.T) {
	dir := vfs.Entry{Name: "d", Attr: vfs.AttrDir}
	l := newMemLister([]vfs.Entry{dir, {Name: "a"}})
	l.Sizes = NewDirSizes(nil, func() {})
	sub := JoinChild(l.Path, "d")
	know := func() {
		for _, p := range []string{l.Path, sub} {
			l.Sizes.m[pathKey(p)] = &sizeEntry{path: p, size: DirSize{Done: true, Bytes: 7}}
		}
	}
	know()
	l.applyChanges([]watchItem{foundItem("a", vfs.Entry{Name: "a", Size: 3})})
	if _, ok := l.Sizes.Get(l.Path); ok {
		t.Error("the size of the folder of a changed file stayed")
	}
	if _, ok := l.Sizes.Get(sub); !ok {
		t.Error("the size of an unchanged subfolder went")
	}
	know()
	dir.ModTime, dir.Size = 5, 4096
	l.applyChanges([]watchItem{foundItem("d", dir)})
	if _, ok := l.Sizes.Get(sub); ok {
		t.Error("the size of a changed subfolder stayed")
	}
	if e := l.Entry(0); e.Name != "d" || e.Size != 0 || l.Bytes != 3 {
		t.Errorf("%s shows %d bytes, %d in all", e.Name, e.Size, l.Bytes)
	}
}
