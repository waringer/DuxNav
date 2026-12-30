package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/vfs"
)

func mustSearch(t *testing.T, from string, terms map[string]string, vis Visibility) string {
	t.Helper()
	f, err := ParseAdvFilter(terms)
	if err != nil {
		t.Fatal(err)
	}
	return FormatSearchPath(SearchQuery{From: from, Filter: f, Vis: vis})
}

// searchText is the text s about a search with the folders in it (C:\x, C:\y,
// C:\My Files) as winPath gives them.
func searchText(s string) string {
	for _, p := range []string{`C:\x`, `C:\y`, `C:\My Files`} {
		s = strings.ReplaceAll(s, p, testtemp.Path(p))
	}
	return s
}

// The location carries the whole search: in a fixed order, quoted where
// needed, and it reads back to the same search.
func TestSearchPath(t *testing.T) {
	p := mustSearch(t, winPath(`C:\My Files`), map[string]string{"SIZE": ">1MB", "NAME": `re:a "b"`, "EXT": "go"}, Visibility{Hidden: true})
	want := searchText(`::search\FROM="C:\My Files" NAME="re:a ""b""" SIZE=>1MB EXT=go HIDDEN=yes SYSTEM=no`)
	if p != want {
		t.Fatalf("format:\n got %s\nwant %s", p, want)
	}
	q, err := ParseSearchPath(p)
	if err != nil {
		t.Fatal(err)
	}
	if q.From != winPath(`C:\My Files`) || q.Filter.Get("NAME") != `re:a "b"` || q.Filter.Get("SIZE") != ">1MB" || q.Vis != (Visibility{Hidden: true}) {
		t.Fatalf("parse: %+v", q)
	}
	if got := FormatSearchPath(q); got != p {
		t.Errorf("round trip: %s", got)
	}
	// Any order and case of keys, the same search.
	if q2, err := ParseSearchPath(searchText(`::search\system=no ext=go HIDDEN=yes NAME="re:a ""b""" SIZE=>1MB FROM="C:\My Files"`)); err != nil || FormatSearchPath(q2) != p {
		t.Errorf("other order: %v %v", FormatSearchPath(q2), err)
	}
	// normalize leaves it alone (no trailing quote to trim).
	if got := normalize(p); got != p {
		t.Errorf("normalize: %s", got)
	}
	if !IsSearch(p) || VirtualKind(p) != KindSearch || VirtualKind(RecycleBin) != KindBin || VirtualKind(winPath(`C:\x`)) != KindNone {
		t.Errorf("kinds")
	}
	if got := VirtualName(p); got != `Search: re:a "b"` {
		t.Errorf("name: %s", got)
	}
	if got := SearchTitle(mustSearch(t, winPath(`C:\x`), map[string]string{"NAME": "*.go"}, Visibility{})); got != searchText(`Search *.go in C:\x`) {
		t.Errorf("title: %s", got)
	}
	if got := VirtualName(mustSearch(t, winPath(`C:\x`), map[string]string{"SIZE": ">1MB"}, Visibility{})); got != "Search: SIZE=>1MB" {
		t.Errorf("name without NAME: %s", got)
	}
	for _, bad := range []string{
		`::search\NAME=x HIDDEN=no SYSTEM=no`,                    // no FROM
		`::search\FROM=x HIDDEN=no SYSTEM=no`,                    // not absolute
		`::search\FROM=C:\x COLOR=red`,                           // unknown part
		`::search\FROM="C:\x NAME=a`,                             // no closing quote
		`::search\FROM=C:\x NAME=a"b`,                            // stray quote
		`::search\FROM="C:\x"NAME=a`,                             // no blank after quote
		`::search\FROM=C:\x FROM=C:\y`,                           // twice
		`::search\FROM=C:\x HIDDEN=maybe`,                        // yes or no
		`::search\FROM=C:\x SIZE=huge`,                           // criterion
		`::search\FROM=::{645FF040-5081-101B-9F08-00AA002F954E}`, // no folder
		`::search`, `::searchx\FROM=C:\x`,
	} {
		if _, err := ParseSearchPath(searchText(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

// Go UP leads from a search to where it started; it has no children.
func TestSearchParent(t *testing.T) {
	p := mustSearch(t, winPath(`X:\r`), map[string]string{"NAME": "*.go"}, Visibility{})
	if parent, name := parentOf(p); parent != winPath(`X:\r`) || name != "" {
		t.Errorf("parent %q %q", parent, name)
	}
	if childOf(p, winPath(`X:\r\a`)) != "" || childOf(winPath(`X:\`), p) != "" {
		t.Error("child")
	}
}

// searchTree is a folder tree for SearchFS: X:\r with files, a subfolder,
// a hidden folder, a link to a folder and a folder that cannot be read.
func searchTree() denyFS {
	hidden := vfs.Entry{Name: "hid", Attr: vfs.AttrDir | vfs.AttrHidden}
	link := vfs.Entry{Name: "lnk", Attr: vfs.AttrDir | vfs.AttrLink}
	return denyFS{
		dirs: map[string][]vfs.Entry{
			winPath(`X:\r`):          {fileE("a.go", 10), fileE("b.txt", 20), dirE("sub"), hidden, link, dirE("deny")},
			winPath(`X:\r\sub`):      {fileE("c.go", 3000), dirE("d.go")},
			winPath(`X:\r\sub\d.go`): {},
			winPath(`X:\r\hid`):      {fileE("e.go", 1)},
			winPath(`X:\r\lnk`):      {fileE("f.go", 1)},
		},
		deny: map[string]bool{winPath(`X:\r\deny`): true},
	}
}

// runSearch lists the search p with s and returns the hits as "origin|name"
// (sorted) and the report.
func runSearch(t *testing.T, s SearchFS, p string) ([]string, *SearchReport, error) {
	t.Helper()
	r := &SearchReport{}
	var mu sync.Mutex
	var got []string
	err := s.List(WithSearchReport(context.Background(), r), p, func(b []vfs.Entry) {
		mu.Lock()
		defer mu.Unlock()
		for _, e := range b {
			if e.Ext == nil || !strings.HasSuffix(e.Name, string(filepath.Separator)+e.Ext.Display) {
				t.Errorf("hit %+v: no full path with Ext", e)
				continue
			}
			got = append(got, e.Ext.Origin+"|"+e.DisplayName())
		}
	})
	slices.Sort(got)
	return got, r, err
}

func TestSearchFS(t *testing.T) {
	s := SearchFS{Base: searchTree(), Slots: 3}
	for _, tc := range []struct {
		name  string
		terms map[string]string
		vis   Visibility
		want  []string
	}{
		// Folders whose name matches are hits; hidden folders are not
		// searched in, links to folders are not followed.
		{"name", map[string]string{"NAME": "*.go"}, Visibility{}, []string{"sub|c.go", "sub|d.go", "|a.go"}},
		{"hidden", map[string]string{"NAME": "*.go"}, Visibility{Hidden: true}, []string{"hid|e.go", "sub|c.go", "sub|d.go", "|a.go"}},
		{"files", map[string]string{"NAME": "*.go", "SHOW": "files"}, Visibility{}, []string{"sub|c.go", "|a.go"}},
		{"folders", map[string]string{"SHOW": "folders"}, Visibility{}, []string{"sub|d.go", "|deny", "|lnk", "|sub"}},
		// SIZE and EXT are about files: no folders.
		{"size", map[string]string{"SIZE": ">=20"}, Visibility{}, []string{"sub|c.go", "|b.txt"}},
		{"ext", map[string]string{"EXT": "go"}, Visibility{}, []string{"sub|c.go", "|a.go"}},
		// A NAME without wildcards also matches the name without its
		// extension (F9h), for folders too.
		{"stem", map[string]string{"NAME": "c", "EXT": "go"}, Visibility{}, []string{"sub|c.go"}},
		{"stem folder", map[string]string{"NAME": "d"}, Visibility{}, []string{"sub|d.go"}},
		// No criteria: everything there is.
		{"all", nil, Visibility{}, []string{"sub|c.go", "sub|d.go", "|a.go", "|b.txt", "|deny", "|lnk", "|sub"}},
	} {
		got, r, err := runSearch(t, s, mustSearch(t, winPath(`X:\r`), tc.terms, tc.vis))
		want := slices.Clone(tc.want)
		slices.Sort(want)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %v %v, want %v", tc.name, got, err, want)
		}
		if n, list := r.Skipped(); n != 1 || len(list) != 1 || !strings.Contains(list[0].Error(), winPath(`X:\r\deny`)) {
			t.Errorf("%s: skipped %d %v", tc.name, n, list)
		}
	}
	// FROM itself unreadable or gone: the error of the listing.
	if _, _, err := runSearch(t, s, mustSearch(t, winPath(`X:\r\deny`), nil, Visibility{})); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("deny: %v", err)
	}
	if _, _, err := runSearch(t, s, mustSearch(t, winPath(`X:\gone`), nil, Visibility{})); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("gone: %v", err)
	}
	// Stat builds the hit like List.
	e, err := s.Stat(mustSearch(t, winPath(`X:\r`), nil, Visibility{}), winPath(`X:\r\sub\c.go`))
	if err != nil || e.Name != winPath(`X:\r\sub\c.go`) || e.DisplayName() != "c.go" || Origin(&e) != "sub" || e.Size != 3000 {
		t.Errorf("stat: %+v %v", e, err)
	}
}

// gateFS holds the listing of one folder until gate is closed (or the
// context is cancelled).
type gateFS struct {
	denyFS
	hold string
	gate chan struct{}
}

func (f gateFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	if dir == f.hold {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return f.denyFS.List(ctx, dir, out)
}

// Hits arrive while the search still runs; a cancel ends it at once.
func TestSearchFSStreams(t *testing.T) {
	g := gateFS{denyFS: searchTree(), hold: winPath(`X:\r\sub`), gate: make(chan struct{})}
	s := SearchFS{Base: g, Slots: 2}
	p := mustSearch(t, winPath(`X:\r`), map[string]string{"NAME": "*.go"}, Visibility{})
	first := make(chan string, 10)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- s.List(ctx, p, func(b []vfs.Entry) {
			for _, e := range b {
				first <- e.DisplayName()
			}
		})
	}()
	select {
	case n := <-first:
		if n != "a.go" {
			t.Errorf("first hit %s", n)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no hit before the end")
	}
	select {
	case err := <-done:
		t.Fatalf("ended while held: %v", err)
	default:
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("cancel: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancel did not end the search")
	}
}

// Full batches go on at once, not only when the flush timer fires.
func TestSearchFSBatches(t *testing.T) {
	f := denyFS{dirs: map[string][]vfs.Entry{winPath(`X:\r`): {dirE("a"), dirE("b"), dirE("c")}}}
	for _, d := range []string{"a", "b", "c"} {
		var es []vfs.Entry
		for i := range searchBatch * 2 / 3 {
			es = append(es, fileE(fmt.Sprintf("%s%d.go", d, i), 1))
		}
		f.dirs[winPath(`X:\r\`+d)] = es
	}
	var sizes []int
	err := SearchFS{Base: f, Slots: 1}.List(context.Background(), mustSearch(t, winPath(`X:\r`), map[string]string{"NAME": "*.go"}, Visibility{}), func(b []vfs.Entry) {
		sizes = append(sizes, len(b))
	})
	if err != nil || len(sizes) < 2 {
		t.Fatalf("batches %v, %v", sizes, err)
	}
}

// lateFS lists one entry, waits for the cancel and then sends another, as
// a search whose flush was under way when it was stopped.
type lateFS struct{}

func (lateFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	out([]vfs.Entry{fileE(winPath(`X:\r\a.go`), 1)})
	<-ctx.Done()
	out([]vfs.Entry{fileE(winPath(`X:\r\late.go`), 1)})
	return ctx.Err()
}

func (lateFS) Stat(string, string) (vfs.Entry, error) { return vfs.Entry{}, fs.ErrNotExist }

// After StopLoading, nothing the search still sends reaches the list.
func TestListerStopLate(t *testing.T) {
	h := newDenyHarness(t, searchTree(), winPath(`X:\r`))
	h.l.fs = vfs.Mux{Default: searchTree(), Routes: map[string]vfs.Provider{SearchRoot: lateFS{}}}
	p := mustSearch(t, winPath(`X:\r`), nil, Visibility{})
	h.l.Navigate(p)
	deadline := time.After(5 * time.Second)
	for h.l.Path != p || h.l.Len() == 0 {
		select {
		case <-h.dirty:
			h.l.Update()
		case <-deadline:
			t.Fatal("no hit while searching")
		}
	}
	h.l.StopLoading()
	time.Sleep(100 * time.Millisecond) // the late batch
	h.settle(t)
	if !h.l.Stopped || h.l.Len() != 1 || h.l.Message != "" {
		t.Fatalf("stopped %v, %d entries, %q", h.l.Stopped, h.l.Len(), h.l.Message)
	}
}

// searchHarness is a lister over the tree of searchTree (held at hold, if
// set) that shows X:\r, with search results and the recycle bin.
func searchHarness(t *testing.T, g gateFS) *harness {
	t.Helper()
	mux := vfs.Mux{Default: g, Routes: map[string]vfs.Provider{
		SearchRoot: SearchFS{Base: g, Slots: 2},
		RecycleBin: binFS{es: []vfs.Entry{binE(`C:\$R1`, "a", false)}},
	}}
	h := newDenyHarness(t, g.denyFS, winPath(`X:\r`))
	h.l.fs = mux
	return h
}

// A search is a location: its hits are listed, Go UP returns to FROM,
// Back and Forward move between them.
func TestListerSearch(t *testing.T) {
	h := searchHarness(t, gateFS{denyFS: searchTree()})
	p := mustSearch(t, winPath(`X:\r`), map[string]string{"NAME": "*.go"}, Visibility{})
	h.l.Navigate(p)
	h.settle(t)
	if h.l.Path != p || h.l.Len() != 3 || h.l.Message != "" {
		t.Fatalf("search: %q %d %q", h.l.Path, h.l.Len(), h.l.Message)
	}
	if n, _ := h.l.SearchSkipped(); n != 1 {
		t.Errorf("skipped %d", n)
	}
	if !h.l.CanUp() {
		t.Fatal("no Up")
	}
	h.l.Up()
	h.settle(t)
	if h.l.Path != winPath(`X:\r`) {
		t.Fatalf("up: %s", h.l.Path)
	}
	if n, _ := h.l.SearchSkipped(); n != 0 {
		t.Errorf("skipped in a folder: %d", n)
	}
	h.l.Back()
	h.settle(t)
	if h.l.Path != p || h.l.Len() != 3 {
		t.Errorf("back: %s %d", h.l.Path, h.l.Len())
	}
	// A search whose folder is gone: shown empty with the reason, no
	// fallback to a parent.
	gone := mustSearch(t, winPath(`X:\r\gone`), nil, Visibility{})
	h.l.Navigate(gone)
	h.settle(t)
	if h.l.Path != gone || h.l.Len() != 0 || h.l.Missing || !strings.Contains(h.l.Message, "Not found: "+winPath(`X:\r\gone`)) {
		t.Errorf("gone: %q %d %v %q", h.l.Path, h.l.Len(), h.l.Missing, h.l.Message)
	}
}

// StopLoading keeps the hits found so far, Stopped says so; a refresh
// searches again.
func TestListerStopSearch(t *testing.T) {
	g := gateFS{denyFS: searchTree(), hold: winPath(`X:\r\sub`), gate: make(chan struct{})}
	h := searchHarness(t, g)
	p := mustSearch(t, winPath(`X:\r`), map[string]string{"NAME": "*.go"}, Visibility{})
	h.l.Navigate(p)
	deadline := time.After(5 * time.Second)
	for h.l.Path != p || h.l.Len() == 0 { // X:\r is shown until the first hit
		select {
		case <-h.dirty:
			h.l.Update()
		case <-deadline:
			t.Fatal("no hit while searching")
		}
	}
	if !h.l.Loading || h.l.LoadingPath() != p {
		t.Fatal("not searching")
	}
	h.l.StopLoading()
	h.settle(t)
	if !h.l.Stopped || h.l.Len() != 1 || h.l.Path != p || h.l.Message != "" {
		t.Fatalf("stopped: %v %d %q", h.l.Stopped, h.l.Len(), h.l.Message)
	}
	close(g.gate)
	h.l.Refresh()
	h.settle(t)
	if h.l.Stopped || h.l.Len() != 3 {
		t.Errorf("refresh: %v %d", h.l.Stopped, h.l.Len())
	}
}

// Search results and the recycle bin each have their own shared sort.
func TestSearchSort(t *testing.T) {
	h := searchHarness(t, gateFS{denyFS: searchTree()})
	bin, search := SortSpec{Key: ByDeleted, Desc: true}, SortSpec{Key: ByFolder}
	h.l.VirtualSort = map[int]*SortSpec{KindBin: &bin, KindSearch: &search}
	h.l.SetSortSpec(SortSpec{Key: BySize})
	h.l.Navigate(RecycleBin)
	h.settle(t)
	if h.l.Sort != bin {
		t.Fatalf("bin: %+v", h.l.Sort)
	}
	h.l.Navigate(mustSearch(t, winPath(`X:\r`), map[string]string{"NAME": "*.go", "SHOW": "files"}, Visibility{Hidden: true}))
	h.settle(t)
	if h.l.Sort != search || h.l.TabSort().Key != BySize {
		t.Fatalf("search: %+v own %+v", h.l.Sort, h.l.TabSort())
	}
	// By folder, then by name: a.go (in X:\r), e.go (hid), c.go (sub).
	var names []string
	for i := range h.l.Len() {
		names = append(names, h.l.Entry(i).DisplayName())
	}
	if !slices.Equal(names, []string{"a.go", "e.go", "c.go"}) {
		t.Errorf("order %v", names)
	}
	h.l.SetSort(ByName)
	if search.Key != ByName || bin.Key != ByDeleted {
		t.Errorf("shared: search %+v bin %+v", search, bin)
	}
	h.l.Navigate(winPath(`X:\r`))
	h.settle(t)
	if h.l.Sort.Key != BySize {
		t.Errorf("back home: %+v", h.l.Sort)
	}
}

// CONTAINS and CASE are parts of the location: after the criteria, CASE
// only when it is yes, and they read back.
func TestSearchPathContains(t *testing.T) {
	f, _ := ParseAdvFilter(map[string]string{"NAME": "*.go"})
	q := SearchQuery{From: winPath(`C:\x`), Filter: f, Contains: `say "hi"`, Case: true}
	p := FormatSearchPath(q)
	want := searchText(`::search\FROM=C:\x NAME=*.go CONTAINS="say ""hi""" CASE=yes HIDDEN=no SYSTEM=no`)
	if p != want {
		t.Fatalf("format:\n got %s\nwant %s", p, want)
	}
	q2, err := ParseSearchPath(p)
	if err != nil || q2.Contains != `say "hi"` || !q2.Case || FormatSearchPath(q2) != p {
		t.Fatalf("parse: %+v %v", q2, err)
	}
	q.Case = false
	if p := FormatSearchPath(q); strings.Contains(p, "CASE") {
		t.Errorf("CASE=no written: %s", p)
	}
	if q3, err := ParseSearchPath(searchText(`::search\FROM=C:\x CONTAINS=a case=No`)); err != nil || q3.Case || q3.Contains != "a" {
		t.Errorf("CASE=no: %+v %v", q3, err)
	}
	if got := SearchLabel(p); got != `Search: *.go containing "say "hi""` {
		t.Errorf("label %s", got)
	}
	if got := SearchLabel(FormatSearchPath(SearchQuery{From: winPath(`C:\x`), Contains: "foo"})); got != `Search: containing "foo"` {
		t.Errorf("label without NAME: %s", got)
	}
	if got := SearchTitle(FormatSearchPath(SearchQuery{From: winPath(`C:\x`), Contains: "foo"})); got != searchText(`Search containing "foo" in C:\x`) {
		t.Errorf("title: %s", got)
	}
	for _, bad := range []string{
		`::search\FROM=C:\x CASE=yes`,              // CASE without CONTAINS
		`::search\FROM=C:\x CONTAINS=""`,           // empty text
		`::search\FROM=C:\x CONTAINS=a CASE=maybe`, // yes or no
		`::search\FROM=C:\x CONTAINS=a CONTAINS=b`, // twice
	} {
		if _, err := ParseSearchPath(searchText(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

// contentFS is a searchTree whose files can be read: their content by full
// path; a missing one cannot be opened.
type contentFS struct {
	denyFS
	files map[string]string
}

func (f contentFS) Open(path string) (io.ReadCloser, error) {
	s, ok := f.files[path]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrPermission}
	}
	return io.NopCloser(strings.NewReader(s)), nil
}

// With CONTAINS only files whose content holds the text are hits: no
// folders, no files larger than the limit, no placeholders, no links;
// files that cannot be read are in the report.
func TestSearchFSContains(t *testing.T) {
	offline := vfs.Entry{Name: "o.txt", Size: 5, Attr: vfs.AttrOffline}
	link := vfs.Entry{Name: "l.txt", Size: 5, Attr: vfs.AttrLink}
	f := contentFS{
		denyFS: denyFS{dirs: map[string][]vfs.Entry{
			winPath(`X:\r`):        {fileE("a.txt", 9), fileE("b.txt", 9), fileE("big.txt", 200), dirE("needle"), offline, link, fileE("locked.txt", 9)},
			winPath(`X:\r\sub`):    {},
			winPath(`X:\r\needle`): {fileE("c.go", 12), fileE("d.txt", 12)},
		}},
		files: map[string]string{
			winPath(`X:\r\a.txt`):        "a Needle",
			winPath(`X:\r\b.txt`):        "nothing",
			winPath(`X:\r\big.txt`):      "needle" + strings.Repeat(" ", 194),
			winPath(`X:\r\o.txt`):        "needle",
			winPath(`X:\r\l.txt`):        "needle",
			winPath(`X:\r\needle\c.go`):  "// needle go",
			winPath(`X:\r\needle\d.txt`): "NEEDLE again",
		},
	}
	s := SearchFS{Base: f, Slots: 2, MaxContent: func() int64 { return 100 }}
	run := func(terms map[string]string, text string, cased bool) ([]string, *SearchReport) {
		t.Helper()
		ft, err := ParseAdvFilter(terms)
		if err != nil {
			t.Fatal(err)
		}
		got, r, err := runSearch(t, s, FormatSearchPath(SearchQuery{From: winPath(`X:\r`), Filter: ft, Contains: text, Case: cased}))
		if err != nil {
			t.Fatal(err)
		}
		return got, r
	}
	got, r := run(nil, "needle", false)
	if want := []string{`needle|c.go`, `needle|d.txt`, "|a.txt"}; !slices.Equal(got, want) {
		t.Errorf("hits %v, want %v", got, want)
	}
	if n, list := r.Skipped(); n != 1 || r.SkippedFiles() != 1 || len(list) != 1 || !strings.Contains(list[0].Error(), winPath(`X:\r\locked.txt`)) {
		t.Errorf("skipped %d %v files %d", n, list, r.SkippedFiles())
	}
	if got, _ := run(nil, "Needle", true); !slices.Equal(got, []string{"|a.txt"}) {
		t.Errorf("CASE: %v", got)
	}
	// The criteria come first: only *.go is read.
	if got, _ := run(map[string]string{"EXT": "go"}, "needle", false); !slices.Equal(got, []string{`needle|c.go`}) {
		t.Errorf("EXT: %v", got)
	}
	// Without a limit of its own the default reads big.txt.
	s.MaxContent = nil
	if got, _ := run(map[string]string{"NAME": "big*"}, "needle", false); !slices.Equal(got, []string{"|big.txt"}) {
		t.Errorf("default limit: %v", got)
	}
}

// A file that grew since it was listed is read only up to the limit: a
// hit behind it does not count, the file is in the report (R12).
func TestContentSearchGrown(t *testing.T) {
	f := contentFS{
		denyFS: denyFS{dirs: map[string][]vfs.Entry{
			winPath(`X:\r`): {fileE("grew.txt", 10), fileE("ok.txt", 10)},
		}},
		files: map[string]string{
			winPath(`X:\r\grew.txt`): strings.Repeat(" ", 150) + "needle",
			winPath(`X:\r\ok.txt`):   "needle",
		},
	}
	s := SearchFS{Base: f, Slots: 1, MaxContent: func() int64 { return 100 }}
	got, r, err := runSearch(t, s, FormatSearchPath(SearchQuery{From: winPath(`X:\r`), Contains: "needle"}))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"|ok.txt"}) {
		t.Errorf("hits %v", got)
	}
	if n, list := r.Skipped(); n != 1 || len(list) != 1 || !strings.Contains(list[0].Error(), "grew.txt") || !strings.Contains(list[0].Error(), "grew beyond") {
		t.Errorf("skipped %d %v", n, list)
	}
}
