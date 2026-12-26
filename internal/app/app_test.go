package app

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

func TestNaturalCompare(t *testing.T) {
	ordered := []string{
		"", "1", "01", "2", "10", "a", "A1", "a2", "a10", "a10b", "ab", "B", "file2.txt",
		"file10.txt", "file100.txt", "ta", "Übel", "uc", "x99999999999999999999", "x100000000000000000000", "z",
	}
	for i := 0; i < len(ordered); i++ {
		for j := 0; j < len(ordered); j++ {
			got := NaturalCompare(ordered[i], ordered[j])
			want := 0
			switch {
			case i < j:
				want = -1
			case i > j:
				want = 1
			}
			if sign(got) != want {
				t.Errorf("NaturalCompare(%q, %q) = %d, want %d", ordered[i], ordered[j], got, want)
			}
		}
	}
	if NaturalCompare("ABC", "abc") != 0 {
		t.Error("comparison should be case-insensitive")
	}
}

func sign(c int) int {
	switch {
	case c < 0:
		return -1
	case c > 0:
		return 1
	}
	return 0
}

func TestCompareFoldersFirst(t *testing.T) {
	es := []vfs.Entry{
		{Name: "b.txt", Size: 1},
		{Name: "zdir", Attr: vfs.AttrDir},
		{Name: "a.txt", Size: 9},
		{Name: "adir", Attr: vfs.AttrDir},
	}
	SortEntries(es, SortSpec{Key: ByName, Desc: true})
	got := names(es)
	want := []string{"zdir", "adir", "b.txt", "a.txt"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	SortEntries(es, SortSpec{Key: BySize})
	if got := names(es); !slices.Equal(got, []string{"adir", "zdir", "b.txt", "a.txt"}) {
		t.Fatalf("by size: got %v", got)
	}
}

func names(es []vfs.Entry) []string {
	out := make([]string, len(es))
	for i := range es {
		out[i] = es[i].Name
	}
	return out
}

func TestHistory(t *testing.T) {
	var h History
	h.Push(HistEntry{Path: "a"})
	h.Push(HistEntry{Path: "b", Name: "x", Top: -40, HasTop: true}) // now at c
	if p, _ := h.PeekBack(); p != "b" {
		t.Fatalf("PeekBack = %q", p)
	}
	if e, _ := h.PeekBackEntry(); e != (HistEntry{Path: "b", Name: "x", Top: -40, HasTop: true}) {
		t.Fatalf("PeekBackEntry = %+v", e) // where the list of b stood
	}
	h.GoBack(HistEntry{Path: "c", Name: "y", Top: 7, HasTop: true}) // now at b
	h.GoBack(HistEntry{Path: "b"})                                  // now at a
	if p, _ := h.PeekForward(); p != "b" {
		t.Fatalf("PeekForward = %q", p)
	}
	h.GoForward(HistEntry{Path: "a"}) // now at b
	if e := h.ForwardEntry(0); e != (HistEntry{Path: "c", Name: "y", Top: 7, HasTop: true}) {
		t.Fatalf("ForwardEntry(0) = %+v", e)
	}
	if !slices.Equal(h.BackList(), []string{"a"}) || !slices.Equal(h.ForwardList(), []string{"c"}) {
		t.Fatalf("back %v fwd %v", h.BackList(), h.ForwardList())
	}
	h.Push(HistEntry{Path: "b"}) // new navigation drops forward
	if _, ok := h.PeekForward(); ok {
		t.Fatal("forward stack not cleared")
	}
}

func TestFormat(t *testing.T) {
	cases := map[int64]string{0: "0 B", 1023: "1023 B", 1024: "1.0 KB", 1536: "1.5 KB", 5 << 30: "5.0 GB"}
	for n, want := range cases {
		if got := FormatSize(n); got != want {
			t.Errorf("FormatSize(%d) = %q, want %q", n, got, want)
		}
	}
	if got := AttrString(vfs.AttrHidden | vfs.AttrArchive); got != "-h-a-" {
		t.Errorf("AttrString = %q", got)
	}
	if got := TypeName(&vfs.Entry{Name: "x.tar.gz"}); got != "GZ File" {
		t.Errorf("TypeName = %q", got)
	}
	if got := TypeName(&vfs.Entry{Name: "a."}); got != "File" {
		t.Errorf("TypeName of a dot at the end = %q", got)
	}
}

func TestChildOf(t *testing.T) {
	root := filepath.Join(t.TempDir(), "r")
	cases := []struct{ parent, path, want string }{
		{root, filepath.Join(root, "a", "b"), "a"},
		{filepath.Join(root, "a"), root, ""},
		{root, root, ""},
	}
	if runtime.GOOS == "windows" {
		cases = append(cases, []struct{ parent, path, want string }{
			{`\\srv`, `\\SRV\share\a`, "share"},
			{`\\srv`, `\\other\share`, ""},
			{`\\srv\share`, `\\srv\share\a\b`, "a"},
		}...)
	}
	for _, c := range cases {
		if got := childOf(c.parent, c.path); got != c.want {
			t.Errorf("childOf(%q, %q) = %q, want %q", c.parent, c.path, got, c.want)
		}
	}
}

func TestNormalizeUNC(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("UNC paths are Windows only")
	}
	for in, want := range map[string]string{
		`\\srv\`:          `\\srv`,
		`\\srv\share\`:    `\\srv\share`,
		`//srv/share/a/`:  `\\srv\share\a`,
		`\\srv\share\a\b`: `\\srv\share\a\b`,
		`c:`:              `c:\`,
	} {
		if got := normalize(in); got != want {
			t.Errorf("normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

// A folder named a no-break space (U+00A0) opens: normalize trims ASCII
// blanks only.
func TestListerNoBreakSpaceFolder(t *testing.T) {
	root := makeTree(t, 0)
	nbsp := filepath.Join(root, " ")
	if err := os.Mkdir(nbsp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nbsp, "x.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := normalize(" \t" + nbsp + "\r\n"); got != nbsp {
		t.Fatalf("normalize: %q, want %q", got, nbsp)
	}
	h := newHarness(t)
	l := h.l
	l.Navigate(root)
	h.settle(t)
	l.Activate(l.IndexOf(" "))
	h.settle(t)
	if l.Path != nbsp || l.Message != "" || l.IndexOf("x.txt") < 0 {
		t.Fatalf("path %q message %q names %v", l.Path, l.Message, viewNames(l))
	}
}

// TestListerUNC walks This PC > \\server > share and back up. The server is
// DUXNAV_TEST_SERVER (default localhost); it needs at least one visible share.
func TestListerUNC(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("UNC paths are Windows only")
	}
	srv := cmp.Or(os.Getenv("DUXNAV_TEST_SERVER"), "localhost")
	shares, err := platform.Shares(srv)
	if err != nil || len(shares) == 0 {
		t.Skipf("no shares on %s (%v)", srv, err)
	}
	root := `\\` + srv
	h := newHarness(t)
	h.l.Navigate(root + `\`)
	h.settle(t)
	if h.l.Path != root || h.l.Message != "" || h.l.Len() != len(shares) {
		t.Fatalf("server: path %q, message %q, %d entries, want %v", h.l.Path, h.l.Message, h.l.Len(), shares)
	}
	share := h.l.Entry(0).Name
	h.l.Activate(0)
	h.settle(t)
	if want := root + `\` + share; h.l.Path != want {
		t.Fatalf("activate share: path %q, want %q (%s)", h.l.Path, want, h.l.Message)
	}
	h.l.Up()
	h.settle(t)
	if h.l.Path != root || h.l.Entry(h.l.Cursor).Name != share {
		t.Fatalf("up from share: path %q, cursor %q", h.l.Path, h.l.Entry(h.l.Cursor).Name)
	}
	h.l.Up()
	h.settle(t)
	if h.l.Path != ThisPC {
		t.Fatalf("up from server: path %q", h.l.Path)
	}
}

// harness drives a Lister like the UI does: Update on every invalidate.
type harness struct {
	l       *Lister
	dirty   chan struct{}
	redraws atomic.Int32 // calls of wake
}

// wake is the invalidate of the lister.
func (h *harness) wake() {
	h.redraws.Add(1)
	select {
	case h.dirty <- struct{}{}:
	default:
	}
}

// quiet waits until no redraw has been asked for in 50 ms and returns how
// many there were. After settle one of the load may still come: the loader
// delivers its result first and wakes the list then.
func (h *harness) quiet(t *testing.T) int32 {
	t.Helper()
	n := h.redraws.Load()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		time.Sleep(50 * time.Millisecond)
		now := h.redraws.Load()
		if now == n {
			return n
		}
		n = now
	}
	t.Fatal("redraws do not end")
	return 0
}

func newHarness(t *testing.T) *harness {
	h := &harness{dirty: make(chan struct{}, 1)}
	h.l = NewLister(local.FS{Batch: 100}, h.wake)
	t.Cleanup(h.l.Close) // ends the watch: Linux has few of them per user
	return h
}

// settle runs Update until loading and sorting are finished.
func (h *harness) settle(t *testing.T) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		h.l.Update()
		if !h.l.Loading && !h.l.Sorting && h.l.wantSelect == "" {
			return
		}
		select {
		case <-h.dirty:
		case <-deadline:
			t.Fatal("lister did not settle")
		}
	}
}

func makeTree(t *testing.T, files int) string {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"alpha", "beta", filepath.Join("beta", "inner")} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for i := range files {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("file%d.txt", i)), []byte("abc"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestListerNavigation(t *testing.T) {
	root := makeTree(t, 12)
	h := newHarness(t)
	l := h.l

	l.Navigate(root)
	h.settle(t)
	if l.Path != root || l.Dirs != 2 || l.Files != 12 || l.Bytes != 36 {
		t.Fatalf("path %q dirs %d files %d bytes %d", l.Path, l.Dirs, l.Files, l.Bytes)
	}
	if got := viewNames(l)[:4]; !slices.Equal(got, []string{"alpha", "beta", "file0.txt", "file1.txt"}) {
		t.Fatalf("order %v", got)
	}
	if l.Entry(l.Len()-1).Name != "file11.txt" {
		t.Fatalf("natural order broken: last = %q", l.Entry(l.Len()-1).Name)
	}

	l.Click(1, false, false) // the UI opens the entry under the cursor
	l.Activate(1)            // beta
	h.settle(t)
	if l.Path != filepath.Join(root, "beta") {
		t.Fatalf("activate: path %q", l.Path)
	}

	l.Up()
	h.settle(t)
	if l.Path != root || l.Entry(l.Cursor).Name != "beta" {
		t.Fatalf("up: path %q cursor on %q", l.Path, l.Entry(l.Cursor).Name)
	}

	l.Back()
	h.settle(t)
	if l.Path != filepath.Join(root, "beta") {
		t.Fatalf("back: path %q", l.Path)
	}
	l.Back()
	h.settle(t)
	if l.Path != root || l.Entry(l.Cursor).Name != "beta" {
		t.Fatalf("back 2: path %q cursor on %q", l.Path, l.Entry(l.Cursor).Name)
	}
	l.Forward()
	h.settle(t)
	if l.Path != filepath.Join(root, "beta") {
		t.Fatalf("forward: path %q", l.Path)
	}
}

// Navigating to a file opens its folder with the cursor on it, with a
// history entry; a file not found stays Missing. Restore does not look
// for a file.
func TestListerNavigateFile(t *testing.T) {
	root := makeTree(t, 5)
	h := newHarness(t)
	alpha := filepath.Join(root, "alpha")
	h.l.Navigate(alpha)
	h.settle(t)
	file := filepath.Join(root, "file3.txt")
	h.l.Navigate(file)
	h.settle(t)
	e, ok := h.l.CursorEntry()
	if h.l.Missing || h.l.Path != root || h.l.Message != "" || !ok || e.Name != "file3.txt" {
		t.Fatalf("missing %v, path %q, message %q, cursor %v %v", h.l.Missing, h.l.Path, h.l.Message, ok, e)
	}
	h.l.Back()
	h.settle(t)
	if h.l.Path != alpha {
		t.Fatalf("back: path %q", h.l.Path)
	}

	gone := filepath.Join(root, "gone.txt")
	h.l.Navigate(gone)
	h.settle(t)
	if !h.l.Missing || h.l.Path != gone {
		t.Fatalf("not found: missing %v, path %q", h.l.Missing, h.l.Path)
	}

	h.l.Restore(file)
	h.settle(t)
	if h.l.Path == root {
		t.Fatal("Restore opened the folder of a file")
	}
}

// Navigating to a folder not found shows it as Missing, no dialog, with a
// history entry: Back returns to the folder before.
func TestListerNavigateMissing(t *testing.T) {
	root := makeTree(t, 3)
	h := newHarness(t)
	h.l.Navigate(root)
	h.settle(t)
	missing := filepath.Join(root, "missing")
	h.l.Navigate(missing)
	h.settle(t)
	if !h.l.Missing || h.l.Path != missing || h.l.Len() != 0 || h.l.Message != "" {
		t.Fatalf("missing %v, path %q, entries %d, message %q", h.l.Missing, h.l.Path, h.l.Len(), h.l.Message)
	}
	if !h.l.CanBack() {
		t.Fatal("no history entry")
	}
	h.l.Back()
	h.settle(t)
	if h.l.Missing || h.l.Path != root || h.l.Len() != 5 {
		t.Fatalf("back: missing %v, path %q, entries %d", h.l.Missing, h.l.Path, h.l.Len())
	}
}

// A first location not found is shown as Missing, like a restored one.
func TestListerStartMissing(t *testing.T) {
	h := newHarness(t)
	missing := filepath.Join(t.TempDir(), "missing")
	h.l.Navigate(missing)
	h.settle(t)
	if !h.l.Missing || h.l.Path != missing || h.l.Message != "" || h.l.CanBack() {
		t.Fatalf("missing %v, path %q, message %q, back %v", h.l.Missing, h.l.Path, h.l.Message, h.l.CanBack())
	}
}

// Back and Forward to a folder deleted meanwhile show it as Missing and
// still move in the history; so does Up to a parent deleted meanwhile.
func TestListerHistoryMissing(t *testing.T) {
	root := makeTree(t, 1)
	beta, inner := filepath.Join(root, "beta"), filepath.Join(root, "beta", "inner")
	h := newHarness(t)
	h.l.Navigate(beta)
	h.settle(t)
	h.l.Navigate(inner)
	h.settle(t)
	h.l.Navigate(root)
	h.settle(t)
	if err := os.RemoveAll(inner); err != nil {
		t.Fatal(err)
	}
	h.l.Back()
	h.settle(t)
	if !h.l.Missing || h.l.Path != inner || h.l.Message != "" || !h.l.CanForward() {
		t.Fatalf("back: missing %v, path %q, message %q, forward %v", h.l.Missing, h.l.Path, h.l.Message, h.l.CanForward())
	}
	h.l.Back()
	h.settle(t)
	if h.l.Missing || h.l.Path != beta {
		t.Fatalf("back to beta: missing %v, path %q", h.l.Missing, h.l.Path)
	}
	h.l.Forward()
	h.settle(t)
	if !h.l.Missing || h.l.Path != inner || h.l.Message != "" {
		t.Fatalf("forward: missing %v, path %q, message %q", h.l.Missing, h.l.Path, h.l.Message)
	}

	// Up from a folder whose parent was deleted meanwhile.
	deep := filepath.Join(root, "x", "y")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	h.l.Navigate(deep)
	h.settle(t)
	if err := os.RemoveAll(filepath.Join(root, "x")); err != nil {
		t.Fatal(err)
	}
	h.l.Up()
	h.settle(t)
	if x := filepath.Join(root, "x"); !h.l.Missing || h.l.Path != x || h.l.Message != "" {
		t.Fatalf("up: missing %v, path %q, message %q", h.l.Missing, h.l.Path, h.l.Message)
	}
}

func TestListerUpToThisPC(t *testing.T) {
	h := newHarness(t)
	vol := filepath.VolumeName(os.TempDir()) + string(filepath.Separator)
	h.l.Navigate(vol)
	h.settle(t)
	h.l.Up()
	h.settle(t)
	if h.l.Path != ThisPC {
		t.Fatalf("path %q, want ThisPC", h.l.Path)
	}
	if _, ok := h.l.Drive(h.l.Entry(h.l.Cursor).Name); !ok || h.l.Entry(h.l.Cursor).Name != vol {
		t.Fatalf("cursor on %q, want %q", h.l.Entry(h.l.Cursor).Name, vol)
	}
	if h.l.CanUp() {
		t.Fatal("ThisPC has no parent")
	}
}

// TestListerBackgroundSort checks that a large listing is sorted off the UI
// goroutine and that a stale sort result is discarded.
func TestListerBackgroundSort(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	es := make([]vfs.Entry, syncSortLimit*4)
	for i := range es {
		es[i] = vfs.Entry{Name: fmt.Sprintf("n%d", r.IntN(1e9)), Size: int64(i)}
	}
	l := newMemLister(es)
	l.MoveCursor(7, false, false)
	cursorName := l.Entry(7).Name

	l.SetSort(BySize) // async
	if !l.Sorting {
		t.Fatal("expected background sort")
	}
	firstViewGen := l.viewGen
	l.SetSort(BySize) // flip direction: supersedes the first sort
	// An entry appended while the sort runs must not get lost.
	l.appendEntries([]vfs.Entry{{Name: "late", Size: -1}}, []NameKey{EntryKey(&vfs.Entry{Name: "late"})})
	waitView(t, l)
	if l.viewGen == firstViewGen {
		t.Fatal("sort did not finish with the latest generation")
	}
	if !l.Sort.Desc || l.Entry(0).Size < l.Entry(l.Len()-1).Size {
		t.Fatal("entries not sorted descending by size")
	}
	if l.Len() != len(es)+1 || l.Entry(l.Len()-1).Name != "late" {
		t.Fatalf("late entry lost or misplaced: len %d last %q", l.Len(), l.Entry(l.Len()-1).Name)
	}
	if l.Entry(l.Cursor).Name != cursorName || !l.IsSelected(l.Cursor) {
		t.Fatalf("cursor moved to %q, want %q", l.Entry(l.Cursor).Name, cursorName)
	}
}

// TestFilterWhileSorting: a filter set while the listing is sorted in the
// background drops that result, but not the sorting.
func TestFilterWhileSorting(t *testing.T) {
	// Above the limit of the sort only, and above that of the filter.
	for _, n := range []int{syncSortLimit * 2, syncFilterLimit + 10} {
		es := make([]vfs.Entry, n)
		for i, k := range rand.New(rand.NewPCG(1, 2)).Perm(n) {
			es[i] = vfs.Entry{Name: fmt.Sprintf("n%06d", k), Size: int64(n - k)}
		}
		sorted := func(l *Lister, what string, want int) {
			t.Helper()
			waitView(t, l)
			if l.Len() != want {
				t.Fatalf("%d entries, %s: %d shown, want %d", n, what, l.Len(), want)
			}
			for i := 1; i < l.Len(); i++ {
				if l.Entry(i-1).Size > l.Entry(i).Size {
					t.Fatalf("%d entries, %s: not sorted at row %d", n, what, i)
				}
			}
		}
		l := newMemLister(es)
		waitView(t, l)
		l.SetSort(BySize)
		if !l.Sorting {
			t.Fatal("expected background sort")
		}
		l.SetFilter("n0")
		l.SetFilter("n00") // a second one while the first still runs
		sorted(l, "filtered", min(n, 10_000))
		l.SetFilter("")
		sorted(l, "filter removed", n)
	}
}

// newMemLister returns a lister showing es without touching the file system.
func newMemLister(es []vfs.Entry) *Lister {
	var invalidations atomic.Int32
	l := NewLister(nil, func() { invalidations.Add(1) })
	l.gen, l.inbox.gen = 1, 1
	l.switched, l.hasPath = true, true
	l.Path = "mem"
	l.appendEntries(es, newNameCollator().keys(es))
	l.recompute(true)
	return l
}

// waitView runs Update until no background view rebuild is pending.
func waitView(t *testing.T, l *Lister) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for l.Sorting {
		if time.Now().After(deadline) {
			t.Fatal("view rebuild did not finish")
		}
		l.Update()
		time.Sleep(time.Millisecond)
	}
}

func viewNames(l *Lister) []string {
	out := make([]string, l.Len())
	for i := range out {
		out[i] = l.Entry(i).Name
	}
	return out
}

func BenchmarkSortByName(b *testing.B) {
	for _, n := range []int{100_000, 1_000_000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			r := rand.New(rand.NewPCG(1, 2))
			src := make([]vfs.Entry, n)
			for i := range src {
				src[i] = vfs.Entry{Name: fmt.Sprintf("File_%d_%s.txt", r.IntN(n), "abc")}
			}
			es := make([]vfs.Entry, n)
			b.ResetTimer()
			for b.Loop() {
				copy(es, src)
				SortEntries(es, SortSpec{})
			}
		})
	}
}

// waitFor runs Update until cond holds.
func (h *harness) waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		h.l.Update()
		if cond() {
			return
		}
		select {
		case <-h.dirty:
		case <-time.After(20 * time.Millisecond):
		case <-deadline:
			t.Fatalf("timeout waiting for %s; view %v", what, viewNames(h.l))
		}
	}
}

// waitWatching waits until the watch of the shown folder runs: it starts in
// a goroutine after loading, and changes before it are not reported. A
// probe file, written again until the listing shows it, has to come and go.
func (h *harness) waitWatching(t *testing.T) {
	t.Helper()
	p := filepath.Join(h.l.Path, "watch-probe")
	var last time.Time
	h.waitFor(t, "watch probe", func() bool {
		if h.l.IndexOf("watch-probe") >= 0 {
			return true
		}
		if time.Since(last) >= 50*time.Millisecond {
			last = time.Now()
			if err := os.WriteFile(p, []byte(last.String()), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return false
	})
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "watch probe gone", func() bool { return h.l.IndexOf("watch-probe") < 0 })
}

// renameDir moves a folder that was shown or watched just before. Windows
// refuses while a handle below it is open, and a stopped watch closes its
// handle in its goroutine, a moment later: try again for a while.
func renameDir(t *testing.T, from, to string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		err := os.Rename(from, to)
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestListerWatcher(t *testing.T) {
	root := makeTree(t, 3)
	h := newHarness(t)
	l := h.l
	l.Navigate(root)
	h.settle(t)
	if l.WatchFailed {
		t.Fatal("watching failed")
	}
	h.waitWatching(t)

	// Select file1.txt and put the cursor on it, then change it on disk.
	pos := slices.Index(viewNames(l), "file1.txt")
	l.Click(pos, false, false)
	if err := os.WriteFile(filepath.Join(root, "file1.txt"), []byte("longer content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "added.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "file0.txt")); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "changes", func() bool {
		n := viewNames(l)
		return slices.Contains(n, "added.txt") && !slices.Contains(n, "file0.txt") && l.Bytes == 3+14
	})
	if got := viewNames(l); !slices.Equal(got, []string{"alpha", "beta", "added.txt", "file1.txt", "file2.txt"}) {
		t.Fatalf("view %v", got)
	}
	if e, _ := l.CursorEntry(); e.Name != "file1.txt" || e.Size != 14 || !l.IsSelected(l.Cursor) {
		t.Fatalf("cursor/selection not kept: %+v", e)
	}
	if l.Files != 3 || l.SelFiles != 1 || l.SelBytes != 14 {
		t.Fatalf("counters: files %d sel %d selBytes %d", l.Files, l.SelFiles, l.SelBytes)
	}
}

// A location that cannot be read keeps the folder shown, and it is
// watched again (loading the location stopped its watch).
func TestListerWatchesAfterFailedNavigate(t *testing.T) {
	root := makeTree(t, 3)
	h := newHarness(t)
	l := h.l
	l.fs = vfs.Mux{Default: l.fs, Routes: map[string]vfs.Provider{RecycleBin: errFS{}}}
	l.Navigate(root)
	h.settle(t)
	h.waitWatching(t)
	l.Navigate(RecycleBin)
	h.settle(t)
	if !SamePath(l.Path, root) || l.Message == "" {
		t.Fatalf("path %q, message %q", l.Path, l.Message)
	}
	h.waitWatching(t)
}

func TestListerWatcherBurstRefreshes(t *testing.T) {
	root := makeTree(t, 0)
	h := newHarness(t)
	h.l.Navigate(root)
	h.settle(t)
	h.waitWatching(t)
	for i := range maxWatchBatch + 200 {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("burst%d", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h.waitFor(t, "burst", func() bool { return !h.l.Loading && h.l.Files == maxWatchBatch+200 })
}

func TestListerNoGoroutineLeak(t *testing.T) {
	root := makeTree(t, 3)
	before := runtime.NumGoroutine()
	h := newHarness(t)
	for range 5 {
		h.l.Navigate(root)
		h.settle(t)
		h.l.Navigate(filepath.Join(root, "beta"))
		h.settle(t)
	}
	h.l.Navigate(filepath.Join(root, "missing")) // keeps beta; its watcher stays
	h.settle(t)
	h.l.cancel()
	deadline := time.Now().Add(3 * time.Second)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if n := runtime.NumGoroutine(); n > before {
		t.Fatalf("goroutines: %d before, %d after", before, n)
	}
}

func TestActivateFollowsFolderShortcut(t *testing.T) {
	root := makeTree(t, 0)
	lnk := filepath.Join(root, "to alpha.lnk")
	if err := os.WriteFile(lnk, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	alpha := filepath.Join(root, "alpha")
	old := linkedDir
	t.Cleanup(func() { linkedDir = old })
	linkedDir = func(p string) (string, error) {
		if p == lnk {
			return alpha, nil
		}
		return "", nil
	}
	h := newHarness(t)
	l := h.l
	l.Navigate(root)
	h.settle(t)
	if l.Entry(2).Name != "to alpha.lnk" {
		t.Fatalf("order %v", viewNames(l))
	}
	l.Activate(2)
	h.waitFor(t, "follow the shortcut", func() bool { return l.Path == alpha && !l.Loading })
	if back, _ := l.History(); len(back) != 1 || back[0] != root {
		t.Fatalf("history %v", back)
	}
}
