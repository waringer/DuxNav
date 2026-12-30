package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/testtemp"
)

// renameSearch is a search below a searchRoot, with the hits at paths
// (relative to root) selected.
func renameSearch(t *testing.T, line string, paths ...string) (d *uiDriver, l *app.Lister, root string) {
	t.Helper()
	root = searchRoot(t)
	d = searchDriver(t, root)
	d.useQueue(&fakeRecycle{})
	l = searchHere(t, d, line)
	selectHits(t, l, root, paths...)
	return d, l, root
}

func selectHits(t *testing.T, l *app.Lister, root string, paths ...string) {
	t.Helper()
	names := map[string]bool{}
	for _, p := range paths {
		p = filepath.Join(root, p)
		if l.IndexOf(p) < 0 {
			t.Fatalf("no hit %s", p)
		}
		names[p] = true
	}
	l.ClearSelection()
	l.SelectNames(names)
}

// selectedHits waits until exactly paths (relative to root) are selected.
func selectedHits(d *uiDriver, l *app.Lister, root string, paths ...string) {
	d.t.Helper()
	slices.Sort(paths)
	d.waitFor("selected "+strings.Join(paths, ", "), func() bool {
		var got []string
		for _, n := range l.SelectedNames() {
			rel, _ := filepath.Rel(root, n)
			got = append(got, rel)
		}
		slices.Sort(got)
		return slices.Equal(got, paths) && !l.Awaiting()
	})
}

// Rename PATTERN on hits from two folders: the counter runs on, {parent} is
// the folder of the hit; the renamed hits are selected, also if they no
// longer match. Ctrl+Z brings the hits back under their old names.
func TestSearchRenamePattern(t *testing.T) {
	d, l, root := renameSearch(t, "Search *.txt", "a.txt", `sub\b.txt`)
	d.runReported(`Rename PATTERN="{parent}_{counter:3}.md"`)
	first, second := filepath.Base(root)+"_001.md", "sub_002.md"
	d.waitFor("renamed", func() bool {
		return exists(filepath.Join(root, first)) && exists(filepath.Join(root, "sub", second))
	})
	selectedHits(d, l, root, first, `sub\`+second)
	if l.Len() != 2 {
		t.Fatalf("hits %v", hitNames(l))
	}

	d.settleFocus()
	l.ClearSelection() // the undo selects them again
	d.key("Z", key.ModShortcut)
	d.waitFor("taken back", func() bool {
		return exists(filepath.Join(root, "a.txt")) && exists(filepath.Join(root, `sub\b.txt`))
	})
	selectedHits(d, l, root, "a.txt", `sub\b.txt`)
	hitsAre(d, l, "a.txt", "b.txt")
}

// Without a selection, the hit under the cursor is renamed and selected.
func TestSearchRenamePatternCursor(t *testing.T) {
	d, l, root := renameSearch(t, "Search *.txt")
	cursorOn(t, l, filepath.Join(root, `sub\b.txt`))
	d.runReported("Rename PATTERN=q{ext}")
	selectedHits(d, l, root, `sub\q.txt`)
	if !exists(filepath.Join(root, "a.txt")) {
		t.Error("a.txt renamed")
	}
}

// A target taken by a file that is no hit: the dialog names the path from
// the start of the search, nothing is renamed.
func TestSearchRenamePatternConflict(t *testing.T) {
	d, l, root := renameSearch(t, "Search *.txt", "a.txt", `sub\b.txt`)
	d.runReported("Rename PATTERN=c.go")
	d.waitFor("dialog", d.tq().IsOpen)
	if txt := d.tq().Text; !strings.Contains(txt, `sub\b.txt → c.go`) || strings.Contains(txt, "a.txt") {
		t.Errorf("dialog %q", txt)
	}
	if !exists(filepath.Join(root, "a.txt")) || !exists(filepath.Join(root, `sub\b.txt`)) || len(d.u.jobs.follow) != 0 {
		t.Errorf("renamed; jobs %v", d.u.jobs.follow)
	}
	hitsAre(d, l, "a.txt", "b.txt")
}

// A folder of a hit that cannot be read: nothing is renamed, also not the
// hits in other folders.
func TestSearchRenamePatternUnreadable(t *testing.T) {
	d, _, root := renameSearch(t, "Search *.txt", "a.txt", `sub\b.txt`)
	if err := testtemp.RemoveAll(filepath.Join(root, "sub")); err != nil {
		t.Fatal(err)
	}
	d.runReported("Rename PATTERN=x{ext}")
	d.waitFor("dialog", d.tq().IsOpen)
	if txt := d.tq().Text; !strings.Contains(txt, "1 folder could not be read") || !strings.Contains(txt, "\nsub") {
		t.Errorf("dialog %q", txt)
	}
	if !exists(filepath.Join(root, "a.txt")) {
		t.Error("a.txt renamed")
	}
}

// The list shows something else when the folders are read: nothing is
// renamed.
func TestSearchRenamePatternGone(t *testing.T) {
	d, l, root := renameSearch(t, "Search *.txt", "a.txt", `sub\b.txt`)
	d.u.runReported(d.gtx(), d.u.toolbarTarget(), "Rename PATTERN=x{ext}")
	l.Path = root // before the result comes in
	d.waitFor("dialog", d.tq().IsOpen)
	if txt := d.tq().Text; !strings.Contains(txt, "the list changed") {
		t.Errorf("dialog %q", txt)
	}
	if !exists(filepath.Join(root, "a.txt")) {
		t.Error("a.txt renamed")
	}
}

// A folder hit, a hit in it and one it takes along; all of it taken back.
func TestSearchRenamePatternNested(t *testing.T) {
	d, l, root := renameSearch(t, "Search", "sub", `sub\b.txt`)
	d.runReported("Rename PATTERN=x_{name}{ext}")
	d.waitFor("renamed", func() bool { return exists(filepath.Join(root, `x_sub\x_b.txt`)) })
	selectedHits(d, l, root, "x_sub", `x_sub\x_b.txt`)
	if l.IndexOf(filepath.Join(root, `x_sub\c.go`)) < 0 || l.Len() != 4 {
		t.Fatalf("hits %v", hitNames(l))
	}
	d.settleFocus()
	d.key("Z", key.ModShortcut)
	selectedHits(d, l, root, "sub", `sub\b.txt`)
	if l.IndexOf(filepath.Join(root, `sub\c.go`)) < 0 || l.Len() != 4 || !exists(filepath.Join(root, `sub\b.txt`)) {
		t.Fatalf("after undo: hits %v", hitNames(l))
	}
}

// A ring (b↔c) and a chain (b→c, c→d): each hit keeps its selection and
// the cursor under its new name, also if another had that name.
func TestSearchRenameChain(t *testing.T) {
	d, l, root := renameSearch(t, "Search")
	for n, s := range map[string]string{`sub\b.txt`: "longer", `sub\c.go`: "longest of all"} {
		if err := os.WriteFile(filepath.Join(root, n), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	l.Refresh()
	d.settle()
	b, c, e := filepath.Join(root, `sub\b.txt`), filepath.Join(root, `sub\c.go`), filepath.Join(root, `sub\d.go`)
	size := func(p string) int64 {
		if i := l.IndexOf(p); i >= 0 {
			return l.Entry(i).Size
		}
		return -1
	}
	cursor := func(p string) {
		t.Helper()
		if cur, _ := l.CursorEntry(); cur == nil || cur.Name != p {
			t.Errorf("cursor on %+v, want %s", cur, p)
		}
	}
	rename := func(names ...string) {
		// Not from this list (no follow.l): nothing is selected anew.
		d.u.addJob(job.Spec{Kind: job.BulkRename, Dest: root, Sources: []string{b, c}, Names: names}, jobFollow{})
	}
	d.waitFor("sizes", func() bool { return size(b) == 6 && size(c) == 14 })
	l.MoveCursor(l.IndexOf(b), false, false)
	selectHits(t, l, root, `sub\b.txt`)
	rename("c.go", "b.txt")
	d.waitFor("swapped", func() bool { return size(b) == 14 && size(c) == 6 })
	selectedHits(d, l, root, `sub\c.go`)
	cursor(c)
	rename("c.go", "d.go")
	d.waitFor("chain", func() bool { return size(b) == -1 && size(c) == 14 && size(e) == 6 })
	selectedHits(d, l, root, `sub\d.go`)
	cursor(e)
}

// Ctrl+Z of a single rename (F2) brings the hit back under its old name.
func TestSearchRenameHitUndo(t *testing.T) {
	d, l, root := renameSearch(t, "Search *.txt", `sub\b.txt`)
	d.u.addJob(job.Spec{Kind: job.Rename, Sources: []string{filepath.Join(root, `sub\b.txt`)}, Names: []string{"q.go"}}, jobFollow{})
	hitsAre(d, l, "a.txt", "q.go")
	d.settleFocus()
	d.key("Z", key.ModShortcut)
	hitsAre(d, l, "a.txt", "b.txt")
	selectedHits(d, l, root, `sub\b.txt`)
}

// A renamed folder hit: the hits in it stay selected.
func TestSearchRenameFolderKeepsSelection(t *testing.T) {
	d, l, root := renameSearch(t, "Search", `sub\c.go`)
	d.u.addJob(job.Spec{Kind: job.BulkRename, Dest: root, Sources: []string{filepath.Join(root, "sub")}, Names: []string{"dir"}}, jobFollow{})
	selectedHits(d, l, root, `dir\c.go`)
}

// waitHits waits until the rename panel has read the folders of the hits
// and shows their preview.
func (d *uiDriver) waitHits() *renamePanel {
	d.t.Helper()
	r := &d.u.renamePanel
	d.waitFor("preview of the hits", func() bool { return r.show && !r.scanning && r.previewed() && r.rows != nil })
	return r
}

// oldCells are the texts of the column "Old name" of the rename panel.
func oldCells(d *uiDriver) []string {
	r := &d.u.renamePanel
	var out []string
	for i := range r.items {
		out = append(out, r.cellOf(d.u.th, i, renameColOld).Text)
	}
	return out
}

// treeFiles lists the files and folders below root, slash separated.
func treeFiles(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
		if err != nil || p == root {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if e.IsDir() {
			rel += "/"
		}
		out = append(out, rel)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// The panel on hits from two folders: the title names the search, old names
// are paths from its start, the counter runs on; Rename renames in both
// folders and selects the hits. "Include subfolders" is off.
func TestSearchRenamePanel(t *testing.T) {
	d, l, root := renameSearch(t, "Search", "a.txt", "sub", `sub\b.txt`)
	d.runLine(`Rename PANEL PATTERN="{parent}_{counter:3}{ext}"`)
	r := d.waitHits()
	if got, want := r.place(), app.SearchTitle(l.Path); got != want || !strings.HasSuffix(got, " in "+root) {
		t.Errorf("place %q, want %q", got, want)
	}
	var want []string
	for _, p := range targets(l) {
		rel, _ := filepath.Rel(root, p)
		want = append(want, rel)
	}
	if got := oldCells(d); !slices.Equal(got, want) || len(got) != 3 {
		t.Errorf("old names %q, want %q", got, want)
	}
	if !r.hasDirs() || r.sub.Checked || !r.ready() {
		t.Errorf("subfolders %v %v, ready %v", r.hasDirs(), r.sub.Checked, r.ready())
	}
	for i, n := range newNames(r) {
		if !strings.Contains(n, "_00"+string(rune('1'+i))) {
			t.Errorf("new names %q", newNames(r))
		}
	}
	d.setPattern("x_{name}{ext}")
	d.u.runRenamePanel()
	selectedHits(d, l, root, "x_a.txt", "x_sub", `x_sub\x_b.txt`)
	if r.show || !exists(filepath.Join(root, `x_sub\x_b.txt`)) {
		t.Errorf("shown %v", r.show)
	}
}

// A name taken by a file that is no hit blocks; the same new name in two
// folders does not.
func TestSearchRenamePanelConflict(t *testing.T) {
	d, _, _ := renameSearch(t, "Search *.txt", "a.txt", `sub\b.txt`)
	d.runLine("Rename PANEL PATTERN=c.go")
	r := d.waitHits()
	if r.blocking != 1 || r.ready() {
		t.Errorf("blocking %d, ready %v", r.blocking, r.ready())
	}
	d.setPattern("same{ext}")
	if r.blocking != 0 || !r.ready() {
		t.Errorf("same name: blocking %d, ready %v", r.blocking, r.ready())
	}
}

// While the folders are read, the hits are shown, the status says so and
// Rename is off. A late result is dropped; closing stops the reading.
func TestSearchRenamePanelReading(t *testing.T) {
	d, l, _ := renameSearch(t, "Search *.txt", "a.txt", `sub\b.txt`)
	r := &d.u.renamePanel
	open := func() {
		d.u.openRenamePanel(l, renameItems(l), []renameStep{patternStep("x{ext}")}, nil, false)
	}
	open() // no frame: the result is not taken yet
	if line, bad := r.status(); line != "Reading folders…" || bad || r.ready() || !r.scanning {
		t.Errorf("status %q %v, ready %v", line, bad, r.ready())
	}
	if got := oldCells(d); !slices.Equal(got, []string{"a.txt", `sub\b.txt`}) {
		t.Errorf("items %q", got)
	}
	d.u.showHitFolders(r.scanGen-1, nil, []string{"", "sub"})
	if !r.scanning || len(r.items) != 2 {
		t.Error("a late result was taken")
	}
	stopped := false
	stop := r.scanStop
	r.scanStop = func() { stopped = true; stop() }
	gen := r.scanGen
	d.u.closeRenamePanel()
	if !stopped || r.scanning {
		t.Errorf("closing: stopped %v, reading %v", stopped, r.scanning)
	}
	d.u.showHitFolders(gen, map[string][]string{"": nil}, nil)
	if r.existing != nil || r.items != nil {
		t.Error("a result for the closed panel was taken")
	}
	open()
	d.waitHits()
	if !r.ready() {
		t.Error("not ready when read")
	}
}

// Hits in a folder that cannot be read are left out, with a note; the
// cursor stays within the rest. If the tab shows something else, Rename is
// off.
func TestSearchRenamePanelUnreadable(t *testing.T) {
	d, l, root := renameSearch(t, "Search *.txt", "a.txt", `sub\b.txt`)
	if err := testtemp.RemoveAll(filepath.Join(root, "sub")); err != nil {
		t.Fatal(err)
	}
	r := &d.u.renamePanel
	d.u.openRenamePanel(l, renameItems(l), []renameStep{patternStep("x{ext}")}, nil, false)
	r.cursor = 1
	d.waitHits()
	if got := oldCells(d); !slices.Equal(got, []string{"a.txt"}) || r.cursor != 0 {
		t.Errorf("items %q, cursor %d", got, r.cursor)
	}
	if got := r.leftOut(); got != "1 folder could not be read and is left out" || !r.ready() {
		t.Errorf("left out %q, ready %v", got, r.ready())
	}
	path := l.Path
	l.Path = root
	if r.ready() {
		t.Error("ready in another place")
	}
	l.Path = path
	d.u.runRenamePanel()
	d.waitFor("renamed", func() bool { return exists(filepath.Join(root, "x.txt")) })
}

// After a roll back the panel is back with the same hits and the reason.
func TestSearchRenamePanelReturns(t *testing.T) {
	d, _, root := renameSearch(t, "Search *.txt", "a.txt", `sub\b.txt`)
	d.runLine("Rename PANEL PATTERN=x_{name}{ext}")
	d.waitHits()
	// The deepest goes first: a.txt is gone, b.txt is renamed before.
	if err := testtemp.Remove(filepath.Join(root, "a.txt")); err != nil {
		t.Fatal(err)
	}
	d.u.runRenamePanel()
	d.waitFor("question", func() bool { return d.tq().IsOpen() && d.tq().Title == "Cannot rename" })
	d.key(key.NameEscape, 0) // Roll back
	r := d.waitHits()
	if got := oldCells(d); !slices.Equal(got, []string{"a.txt", `sub\b.txt`}) || !strings.HasPrefix(errStr(r.reason), "a.txt: ") {
		t.Errorf("items %q, reason %q", got, r.reason)
	}
	if !exists(filepath.Join(root, `sub\b.txt`)) {
		t.Error("not rolled back")
	}
}

// Rename PRESET works on hits; RECURSIVE without folders among them is
// Rename without it, in the panel too: counted over all hits.
func TestSearchRenamePreset(t *testing.T) {
	d, l, root := renameSearch(t, "Search *.txt", "a.txt", `sub\b.txt`)
	d.u.renamePresets = []renamePreset{{name: "num", steps: []renameStep{patternStep("n{counter}{ext}")}}}
	d.runReported("Rename PRESET=num")
	selectedHits(d, l, root, "n1.txt", `sub\n2.txt`)
	d.runReported("Rename PATTERN=m{counter}{ext} RECURSIVE")
	selectedHits(d, l, root, "m1.txt", `sub\m2.txt`)
	d.runLine("Rename PANEL PRESET=num RECURSIVE")
	r := d.waitHits()
	if r.sub.Checked || r.hasDirs() || !slices.Equal(newNames(r), []string{"n1.txt", "n2.txt"}) {
		t.Errorf("subfolders %v %v, new names %q", r.sub.Checked, r.hasDirs(), newNames(r))
	}
}

// RECURSIVE on a folder hit, a hit in it and one beside it: each file once,
// counted per folder, the folder keeps its name; only hits are selected.
func TestSearchRenameRecursive(t *testing.T) {
	d, l, root := renameSearch(t, "Search EXT=txt") // c.go is no hit
	if l.IndexOf(filepath.Join(root, "sub")) >= 0 {
		t.Fatal("folders among the hits")
	}
	d.runReported("Search HERE")
	d.settle()
	l = d.u.lister()
	before := treeFiles(t, root)
	// A file that came after the search is renamed, but is no hit.
	if err := os.WriteFile(filepath.Join(root, `sub\new.md`), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	selectHits(t, l, root, "a.txt", "sub", `sub\b.txt`)
	d.runReported("Rename PATTERN={parent}{counter}{ext} RECURSIVE")
	top := filepath.Base(root) + "1.txt"
	want := []string{top, "sub/", "sub/sub1.txt", "sub/sub2.go", "sub/sub3.md"}
	slices.Sort(want)
	d.waitFor("renamed", func() bool { return slices.Equal(treeFiles(t, root), want) })
	start := time.Now()
	selectedHits(d, l, root, top, `sub\sub1.txt`, `sub\sub2.go`)
	if dt := time.Since(start); dt > 2*time.Second {
		t.Errorf("waited %v, for a file that is no hit", dt)
	}
	if l.Len() != 4 {
		t.Errorf("hits %v", hitNames(l))
	}
	d.settleFocus()
	d.key("Z", key.ModShortcut)
	d.waitFor("taken back", func() bool {
		return slices.Equal(treeFiles(t, root), slices.Sorted(slices.Values(append([]string{"sub/new.md"}, before...))))
	})
	selectedHits(d, l, root, "a.txt", `sub\b.txt`, `sub\c.go`)
}

// RECURSIVE with a folder that cannot be read, or in a list that shows
// something else by then: a dialog, nothing is renamed.
func TestSearchRenameRecursiveRefused(t *testing.T) {
	d, l, root := renameSearch(t, "Search", "a.txt", "sub")
	d.u.runReported(d.gtx(), d.u.toolbarTarget(), "Rename PATTERN=x{ext} RECURSIVE")
	path := l.Path
	l.Path = root // before the result comes in
	d.waitFor("dialog", d.tq().IsOpen)
	if txt := d.tq().Text; !strings.Contains(txt, "the list changed") {
		t.Errorf("dialog %q", txt)
	}
	d.tq().Close()
	l.Path = path
	if err := testtemp.RemoveAll(filepath.Join(root, "sub")); err != nil {
		t.Fatal(err)
	}
	// Both in one frame: the list still shows the folder.
	d.u.runReported(d.gtx(), d.u.toolbarTarget(), "Rename PATTERN=x{ext} RECURSIVE")
	d.waitFor("dialog", d.tq().IsOpen)
	if txt := d.tq().Text; !strings.Contains(txt, "1 folder could not be read") || !strings.Contains(txt, "\nsub") {
		t.Errorf("dialog %q", txt)
	}
	if !exists(filepath.Join(root, "a.txt")) {
		t.Error("a.txt renamed")
	}
}

// "Include subfolders" in the panel on hits: on takes the files in the
// folder hit, counted per folder, off reads the folders of the hits again
// and counts over all of them.
func TestSearchRenamePanelSubfolders(t *testing.T) {
	d, l, root := renameSearch(t, "Search", "a.txt", "sub", `sub\b.txt`)
	d.runLine("Rename PANEL PATTERN={counter}{ext} RECURSIVE")
	r := d.waitHits()
	if got := oldCells(d); !r.sub.Checked || !slices.Equal(got, []string{"a.txt", `sub\b.txt`, `sub\c.go`}) {
		t.Fatalf("checked %v, old names %q", r.sub.Checked, got)
	}
	if got := newNames(r); !slices.Equal(got, []string{"1.txt", "1.txt", "2.go"}) || !r.ready() {
		t.Errorf("new names %q, ready %v", got, r.ready())
	}
	r.sub.Checked = false
	d.u.setRenameSub(false) // no frame: the result is not taken yet
	if line, _ := r.status(); line != "Reading folders…" || r.ready() || r.rows != nil || !slices.Contains(oldCells(d), "sub") {
		t.Errorf("status %q, ready %v, rows %v, items %q", line, r.ready(), r.rows, oldCells(d))
	}
	d.waitHits()
	for i, n := range newNames(r) {
		if !strings.HasPrefix(n, string(rune('1'+i))) {
			t.Errorf("new names %q", newNames(r))
		}
	}
	// Read while the list is elsewhere: below the start of the search.
	path := l.Path
	l.Path = filepath.Dir(root)
	d.u.setRenameSub(false)
	d.waitHits()
	if r.unreadable != 0 || len(r.items) != 3 || r.ready() {
		t.Errorf("elsewhere: unreadable %d, items %q, ready %v", r.unreadable, oldCells(d), r.ready())
	}
	l.Path = path
	r.sub.Checked = true
	d.u.setRenameSub(true)
	if line, _ := r.status(); !strings.HasPrefix(line, "Reading subfolders…") {
		t.Errorf("status %q", line)
	}
	d.waitHits()
	d.setPattern("x_{name}{ext}")
	d.u.runRenamePanel()
	selectedHits(d, l, root, "x_a.txt", `sub\x_b.txt`, `sub\x_c.go`)
}
