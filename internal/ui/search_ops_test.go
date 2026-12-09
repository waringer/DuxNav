package ui

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
)

// searchHere runs Search line HERE in d and waits for the hits.
func searchHere(t *testing.T, d *uiDriver, line string) *app.Lister {
	t.Helper()
	if err := d.runOn(line + " HERE"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	l := d.u.lister()
	if !app.IsSearch(l.Path) {
		t.Fatalf("no search: %q", l.Path)
	}
	return l
}

// hitMenu is the menu of a file hit in a dual window.
var hitMenu = []string{"Open", "Open containing folder", "-", "Cut", "Copy",
	"Copy to other lister", "Move to other lister", "-", "Rename", "Delete", "Delete permanently", "-", "Copy path"}

// ownPart is a menu without the shell entries after the own ones (still
// loading: a separator and "Loading…").
func ownPart(labels []string) []string {
	if n := len(labels); n >= 2 && labels[n-1] == "Loading…" && labels[n-2] == "-" {
		return labels[:n-2]
	}
	return labels
}

// cursorOn puts the cursor of l on the hit path, alone.
func cursorOn(t *testing.T, l *app.Lister, path string) {
	t.Helper()
	i := l.IndexOf(path)
	if i < 0 {
		t.Fatalf("no hit %s in %v", path, hitNames(l))
	}
	l.ClearSelection()
	l.Cursor = i
}

// Open on a file hit opens the file, on a folder hit enters the real
// folder; Back returns to the search.
func TestSearchOpenHit(t *testing.T) {
	opener := useFakeOpener(t)
	root := searchRoot(t)
	d := searchDriver(t, root)
	l := searchHere(t, d, "Search *.txt")
	hit := filepath.Join(root, `sub\b.txt`)
	cursorOn(t, l, hit)
	if err := d.runOn("Open"); err != nil {
		t.Fatal(err)
	}
	d.waitFor("b.txt opened", func() bool { return slices.Equal(opener.got(), []string{hit}) })

	l = searchHere(t, d, "Search sub")
	search, sub := l.Path, filepath.Join(root, "sub")
	cursorOn(t, l, sub)
	if err := d.runOn("Open"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if !app.SamePath(l.Path, sub) {
		t.Fatalf("open folder: %q", l.Path)
	}
	d.runOn("Go BACK")
	d.settle()
	if l.Path != search {
		t.Fatalf("back: %q", l.Path)
	}
	// A folder hit opens in a new tab too.
	cursorOn(t, l, sub)
	pane := d.u.ws.Panes[d.u.ws.Active]
	if err := d.runOn("Open NEWTAB"); err != nil || len(pane.Tabs) != 2 {
		t.Fatalf("NEWTAB: %v, %d tabs", err, len(pane.Tabs))
	}
}

// In a search tab the path bar edits the folder the search started in, not
// the name of the search: Enter opens that folder and Back returns to the
// hits; a typed folder opens as anywhere else.
func TestSearchPathBarEdit(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	l := searchHere(t, d, "Search *.txt")
	search := l.Path
	edit := func() {
		t.Helper()
		if err := d.runOn("Focus PATH"); err != nil {
			t.Fatal(err)
		}
		d.frame()
		if c := &d.tv().crumb; !c.Editing || c.Text() != root {
			t.Fatalf("editing %v, text %q, want %q", c.Editing, c.Text(), root)
		}
	}
	edit()
	d.key(key.NameReturn, 0)
	d.settle()
	if l.Path != root || l.Missing {
		t.Fatalf("Enter: path %q, missing %v", l.Path, l.Missing)
	}
	d.runOn("Go BACK")
	d.settle()
	if l.Path != search {
		t.Fatalf("back: %q", l.Path)
	}

	edit()
	sub := filepath.Join(root, "sub")
	d.settleFocus() // the editor reports its selection to the router
	d.typeText(sub)
	d.key(key.NameReturn, 0)
	d.settle()
	if !app.SamePath(l.Path, sub) || l.Missing {
		t.Fatalf("typed folder: path %q, missing %v", l.Path, l.Missing)
	}
}

// Open CONTAINING shows the folder of the hit with the cursor on it, in
// the same tab (Back returns) or in a new one; it is off outside search
// results and takes no PATH.
func TestSearchOpenContaining(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	if err := d.runOn("Open CONTAINING"); !errors.Is(err, command.ErrDisabled) {
		t.Errorf("in a folder: %v", err)
	}
	if err := d.runOn("Open CONTAINING x.txt"); err == nil || !strings.Contains(err.Error(), "CONTAINING takes no PATH") {
		t.Errorf("PATH: %v", err)
	}
	l := searchHere(t, d, "Search")
	search, hit, sub := l.Path, filepath.Join(root, `sub\c.go`), filepath.Join(root, "sub")
	cursorOn(t, l, hit)
	if err := d.runOn("Open CONTAINING"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if e, ok := l.CursorEntry(); !app.SamePath(l.Path, sub) || !ok || e.Name != "c.go" {
		t.Fatalf("containing: %q cursor %v", l.Path, hitNames(l))
	}
	d.runOn("Go BACK")
	d.settle()
	if l.Path != search {
		t.Fatalf("back: %q", l.Path)
	}

	cursorOn(t, l, hit)
	pane := d.u.ws.Panes[d.u.ws.Active]
	if err := d.runOn("Open CONTAINING NEWTAB"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if len(pane.Tabs) != 2 || pane.Current != 0 || l.Path != search {
		t.Fatalf("newtab: %d tabs, current %d, %q", len(pane.Tabs), pane.Current, l.Path)
	}
	d.runOn("Tab NEXT")
	d.settle()
	nl := d.u.lister()
	if e, ok := nl.CursorEntry(); nl == l || !app.SamePath(nl.Path, sub) || !ok || e.Name != "c.go" {
		t.Fatalf("new tab: %q cursor ok %v", nl.Path, ok)
	}
}

// The menu of a hit opens it and its folder, of a folder hit also in a
// new tab; the placeholders name the hit, {dir} its folder, {source}
// fails; Clipboard COPYPATHS works by key.
func TestSearchHitMenu(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	l := searchHere(t, d, "Search")
	hit, sub := filepath.Join(root, `sub\b.txt`), filepath.Join(root, "sub")
	if got := ownPart(d.ctxMenuOn(hit)); !slices.Equal(got, hitMenu) {
		t.Errorf("file menu %q", got)
	}
	d.closeCtxMenu()
	if got := d.ctxMenuOn(sub); !slices.Contains(got, "Open in new tab") {
		t.Errorf("folder menu %q", got)
	}
	d.closeCtxMenu()

	x := cmdTarget{p: d.u.pane(d.u.ws.Active), items: []string{hit}}
	for _, c := range []struct{ line, want string }{
		{"Clipboard COPYPATHS {dir}", sub},
		{"Clipboard COPYPATHS {name}", "b"},
		{"Clipboard COPYPATHS {file}", hit},
	} {
		if err := d.u.runCommandOn(d.gtx(), x, c.line, nil); err != nil {
			t.Fatalf("%s: %v", c.line, err)
		}
		if _, data, ok := d.router.WriteClipboard(); !ok || string(data) != c.want {
			t.Errorf("%s: %q", c.line, data)
		}
	}
	if err := d.u.runCommandOn(d.gtx(), x, "Clipboard COPYPATHS {source}", nil); err == nil || !strings.Contains(err.Error(), "no folder for {source}") {
		t.Errorf("{source}: %v", err)
	}

	cursorOn(t, l, hit)
	if err := d.runOn("Clipboard COPYPATHS"); err != nil {
		t.Fatal(err)
	}
	if _, data, ok := d.router.WriteClipboard(); !ok || string(data) != hit {
		t.Errorf("COPYPATHS: %q", data)
	}
	if err := d.runOn("Clipboard COPYNAMES"); err != nil {
		t.Fatal(err)
	}
	if _, data, ok := d.router.WriteClipboard(); !ok || string(data) != "b.txt" {
		t.Errorf("COPYNAMES: %q", data)
	}
}

// The own entries of contextmenu.json appear on hits; their patterns see
// the name, not the full path. The free area of search results has none.
func TestSearchOwnEntries(t *testing.T) {
	useContextMenuFile(t, `{"version": 1, "entries": [
		{"text": "AnyFile", "match": ["re:^b\\.txt$"], "command": "Clipboard COPYPATHS {file}"},
		{"text": "FolderOnly", "folders": true, "match": [], "command": "Clipboard COPYPATHS {file}"}
	]}`)
	root := searchRoot(t)
	d := newDriver(t)
	d.u.Start("", root)
	d.u.setTreeShown(false)
	t.Cleanup(d.u.settingsSaver.wait)
	d.settle()
	d.settleFocus()
	searchHere(t, d, "Search *.txt")
	if got := ownLabels(d.ctxMenuOn(filepath.Join(root, `sub\b.txt`))); !slices.Equal(got, []string{"AnyFile"}) {
		t.Errorf("b.txt: %q", got)
	}
	d.closeCtxMenu()
	if got := ownLabels(d.ctxMenuOn(filepath.Join(root, "a.txt"))); len(got) != 0 {
		t.Errorf("a.txt: %q", got)
	}
	d.closeCtxMenu()
	if got := ownLabels(d.ctxFolderMenu()); len(got) != 0 {
		t.Errorf("free area: %q", got)
	}
	d.closeCtxMenu()
}
