package ui

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
)

// hitsAre waits until the hits of l are want (names, sorted).
func hitsAre(d *uiDriver, l *app.Lister, want ...string) {
	d.t.Helper()
	d.waitFor(fmt.Sprintf("hits %v", want), func() bool { return slices.Equal(hitNames(l), want) })
}

// Deleting hits takes them out of the results, also those below a deleted
// folder hit; the selection of the others stays.
func TestSearchDeleteHits(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	rec := &fakeRecycle{}
	d.useQueue(rec)
	l := searchHere(t, d, "Search")
	a, b, sub := filepath.Join(root, "a.txt"), filepath.Join(root, `sub\b.txt`), filepath.Join(root, "sub")
	hitsAre(d, l, "a.txt", "b.txt", "c.go", "sub")
	l.SelectNames(map[string]bool{b: true})

	if err := d.runOn("Delete", a); err != nil {
		t.Fatal(err)
	}
	d.waitFor("a.txt recycled", func() bool { return !exists(a) })
	hitsAre(d, l, "b.txt", "c.go", "sub")
	if i := l.IndexOf(b); i < 0 || !l.IsSelected(i) {
		t.Fatalf("b.txt no longer selected (%d)", i)
	}

	// The hits below a deleted folder go with it.
	if err := d.runOn("Delete", sub); err != nil {
		t.Fatal(err)
	}
	d.waitFor("sub recycled", func() bool { return !exists(sub) })
	hitsAre(d, l)
}

// A hit moved away leaves the results; one copied stays.
func TestSearchMoveCopyHits(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	d.useQueue(&fakeRecycle{})
	l := searchHere(t, d, "Search *.txt")
	a, b := filepath.Join(root, "a.txt"), filepath.Join(root, `sub\b.txt`)
	dst := t.TempDir()

	if err := d.runOn("Copy TO="+command.Quote(dst), a); err != nil {
		t.Fatal(err)
	}
	d.waitFor("a.txt copied", func() bool { return exists(filepath.Join(dst, "a.txt")) })
	if err := d.runOn("Move TO="+command.Quote(dst), b); err != nil {
		t.Fatal(err)
	}
	d.waitFor("b.txt moved", func() bool { return !exists(b) && exists(filepath.Join(dst, "b.txt")) })
	hitsAre(d, l, "a.txt")
}

// Cut and Copy put the hits on the clipboard by their paths; a folder hit
// takes a paste, the results themselves do not.
func TestSearchClipboardHits(t *testing.T) {
	fc := testClip(t)
	root := searchRoot(t)
	d := searchDriver(t, root)
	l := searchHere(t, d, "Search")
	a, b, sub := filepath.Join(root, "a.txt"), filepath.Join(root, `sub\b.txt`), filepath.Join(root, "sub")

	cursorOn(t, l, a)
	if err := d.runOn("Clipboard COPY"); err != nil {
		t.Fatal(err)
	}
	d.waitFor("COPY", func() bool {
		files, move, _ := fc.ReadFiles()
		return slices.Equal(files, []string{a}) && !move
	})
	l.SelectNames(map[string]bool{a: true, b: true})
	if err := d.runOn("Clipboard CUT"); err != nil {
		t.Fatal(err)
	}
	d.waitFor("CUT", func() bool {
		files, move, _ := fc.ReadFiles()
		slices.Sort(files)
		return slices.Equal(files, []string{a, b}) && move
	})

	if got := d.ctxMenuOn(sub); !slices.Contains(got, "Paste into folder") {
		t.Errorf("folder hit menu %q", got)
	}
	d.closeCtxMenu()
	for _, line := range []string{"Clipboard PASTE", "CreateFolder"} {
		if err := d.runOn(line); !errors.Is(err, command.ErrDisabled) {
			t.Errorf("%s in the results: %v", line, err)
		}
	}
	if err := d.runOn("Clipboard PASTE TO=" + command.Quote(sub)); err != nil {
		t.Errorf("PASTE TO a folder hit: %v", err)
	}
}

// A folder hit takes a drop, as a folder row does; a file hit, the free
// area and the tab of the results take none.
func TestSearchDropOnHit(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	searchHere(t, d, "Search")
	d.frame()
	d.frame()
	// The zones in the list of the results: only the folder hit.
	pi := d.u.ws.Active
	list := d.u.pane(pi).pv.listRect.Add(d.u.paneOrigin[pi])
	var dirs []string
	for _, z := range d.u.drop.zones.Load().zones {
		if z.r.In(list) {
			dirs = append(dirs, z.dir)
		}
	}
	if want := []string{filepath.Join(root, "sub")}; !slices.Equal(dirs, want) {
		t.Errorf("zones of the results %q, want %q", dirs, want)
	}
}

// F2 on a hit edits its name; the renamed hit keeps its place with the new
// name, selected under the cursor, also if it no longer matches. An
// unchanged name starts no job.
func TestSearchRenameHit(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	d.useQueue(&fakeRecycle{})
	l := searchHere(t, d, "Search *.txt")
	a, b := filepath.Join(root, "a.txt"), filepath.Join(root, `sub\b.txt`)
	tv := d.tv()
	d.settleFocus()

	cursorOn(t, l, a)
	l.SelectNames(map[string]bool{a: true})
	d.key(key.NameF2, 0)
	d.frame()
	if txt, _ := renameText(tv); !tv.list.Renaming() || txt != "a.txt" || tv.renaming != a {
		t.Fatalf("editor %v %q on %q", tv.list.Renaming(), txt, tv.renaming)
	}
	d.key(key.NameReturn, 0)
	if len(d.u.jobs.follow) != 0 {
		t.Fatalf("unchanged name: jobs %v", d.u.jobs.follow)
	}
	d.settle()
	if tv.list.Renaming() || d.u.dlg.IsOpen() {
		t.Fatalf("unchanged name: editor %v, dialog %q", tv.list.Renaming(), d.u.dlg.Text)
	}

	d.settleFocus()
	cursorOn(t, l, b)
	l.SelectNames(map[string]bool{b: true})
	d.key(key.NameF2, 0)
	d.frame()
	d.key(key.NameF2, 0) // the extension
	d.key(key.NameF2, 0) // the whole name
	d.typeText("q.go")
	d.key(key.NameReturn, 0)
	q := filepath.Join(root, `sub\q.go`)
	d.waitFor("renamed", func() bool { return exists(q) })
	hitsAre(d, l, "a.txt", "q.go")
	d.waitFor("q.go selected under the cursor", func() bool {
		i := l.IndexOf(q)
		cur, _ := l.CursorEntry()
		return i >= 0 && l.IsSelected(i) && cur.Name == q
	})
}

// A renamed folder hit takes the hits in it along.
func TestSearchRenameFolderHit(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	d.useQueue(&fakeRecycle{})
	l := searchHere(t, d, "Search")
	sub := filepath.Join(root, "sub")
	d.settleFocus()
	cursorOn(t, l, sub)
	d.key(key.NameF2, 0)
	d.frame()
	d.typeText("dir")
	d.key(key.NameReturn, 0)
	hitsAre(d, l, "a.txt", "b.txt", "c.go", "dir")
	for _, p := range []string{`dir`, `dir\b.txt`, `dir\c.go`} {
		if l.IndexOf(filepath.Join(root, p)) < 0 {
			t.Errorf("no hit %s", p)
		}
	}
}

// A failed rename of a hit opens the editor on it again with the reason;
// Tab goes on to the next hit.
func TestSearchRenameAgainAndTab(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	d.useQueue(&fakeRecycle{})
	l := searchHere(t, d, "Search")
	b, c := filepath.Join(root, `sub\b.txt`), filepath.Join(root, `sub\c.go`)
	tv := d.tv()
	d.settleFocus()
	cursorOn(t, l, b)
	d.key(key.NameF2, 0)
	d.frame()
	d.key(key.NameF2, 0)
	d.key(key.NameF2, 0) // the whole name
	d.typeText("c.go")   // taken in sub
	d.key(key.NameReturn, 0)
	d.waitFor("editor again", func() bool { return tv.list.Renaming() && tv.list.RenameError() != "" })
	if txt, _ := renameText(tv); tv.renaming != b || txt != "c.go" {
		t.Fatalf("again on %q with %q", tv.renaming, txt)
	}
	d.key(key.NameEscape, 0)
	d.frame()

	// Tab: the next hit in the list (sorted by folder, then name).
	d.settleFocus()
	cursorOn(t, l, b)
	d.key(key.NameF2, 0)
	d.frame()
	d.key(key.NameTab, 0)
	d.frame()
	d.frame()
	if txt, _ := renameText(tv); tv.renaming != c || txt != "c.go" {
		t.Fatalf("tab went to %q with %q", tv.renaming, txt)
	}
}
