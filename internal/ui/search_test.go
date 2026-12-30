package ui

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// searchRoot makes a folder with a.txt, sub\b.txt and sub\c.go.
func searchRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"a.txt", `sub\b.txt`, `sub\c.go`} {
		if err := os.WriteFile(filepath.Join(root, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// searchDriver is a window on root, with a configuration of its own.
func searchDriver(t *testing.T, root string) *uiDriver {
	t.Helper()
	useToolbarsFile(t, "")
	d := newDriver(t)
	d.u.Start(nil, root)
	d.u.setTreeShown(false)
	t.Cleanup(d.u.settingsSaver.wait)
	d.settle()
	d.settleFocus()
	return d
}

// hitNames are the names of the entries of l, sorted.
func hitNames(l *app.Lister) []string {
	var ns []string
	for i := range l.Len() {
		ns = append(ns, l.Entry(i).DisplayName())
	}
	slices.Sort(ns)
	return ns
}

// Search opens its results in a new tab beside the current one, with the
// column Folder; F5 searches again, Go UP leads to where it started, Back
// and Forward search again. From the results, HERE replaces them.
func TestSearchCommand(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	u := d.u
	if err := d.runOn("Search *.txt"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	pane := u.ws.Panes[u.ws.Active]
	l := u.lister()
	if len(pane.Tabs) != 2 || pane.Current != 1 || !app.IsSearch(l.Path) {
		t.Fatalf("tabs %d current %d path %q", len(pane.Tabs), pane.Current, l.Path)
	}
	if got := hitNames(l); !slices.Equal(got, []string{"a.txt", "b.txt"}) {
		t.Fatalf("hits %v", got)
	}
	if q, _ := app.ParseSearchPath(l.Path); q.From != root {
		t.Errorf("from %q", q.From)
	}
	cs := d.tv().list.Columns
	if columnIndex(cs, idFolder) < 0 || columnIndex(u.view(pane.Tabs[0]).list.Columns, idFolder) >= 0 {
		t.Errorf("columns %v", colIDs(cs))
	}
	if i := l.IndexOf(filepath.Join(root, `sub\b.txt`)); i < 0 || u.cell(l, cs, i, columnIndex(cs, idFolder)).Text != "sub" {
		t.Errorf("folder cell of b.txt")
	}
	if s := u.status(l).Left; !strings.HasSuffix(s, "·  2 found") {
		t.Errorf("status %q", s)
	}
	if !strings.Contains(u.title, "Search *.txt in "+root) {
		t.Errorf("title %q", u.title)
	}

	if err := os.WriteFile(filepath.Join(root, "new.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	d.key(key.NameF5, 0)
	d.settle()
	if got := hitNames(l); len(got) != 3 {
		t.Fatalf("F5: %v", got)
	}
	search := l.Path
	if err := d.runOn("Go UP"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if l.Path != root {
		t.Fatalf("up: %q", l.Path)
	}
	d.runOn("Go BACK")
	d.settle()
	if l.Path != search || l.Len() != 3 {
		t.Fatalf("back: %q %d", l.Path, l.Len())
	}
	d.runOn("Go FORWARD")
	d.settle()
	if l.Path != root {
		t.Fatalf("forward: %q", l.Path)
	}
	d.runOn("Go BACK")
	d.settle()
	if err := d.runOn("Search *.go HERE"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if got := hitNames(l); len(pane.Tabs) != 2 || u.lister() != l || !slices.Equal(got, []string{"c.go"}) {
		t.Fatalf("here: %d tabs, %v", len(pane.Tabs), got)
	}
	if q, _ := app.ParseSearchPath(l.Path); q.From != root {
		t.Errorf("from the results: %q", q.From)
	}
}

// The setting tabs.searchResults=current makes Search replace the current
// tab; NEWTAB still opens one.
func TestSearchResultsSetting(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	u := d.u
	d.runBar("Settings tabs.searchResults=current")
	if u.settings.Tabs.SearchPlace() != app.SearchCurrent {
		t.Fatalf("setting %q", u.settings.Tabs.SearchResults)
	}
	pane := u.ws.Panes[u.ws.Active]
	if err := d.runOn("Search *.go"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if len(pane.Tabs) != 1 || !app.IsSearch(u.lister().Path) {
		t.Fatalf("current: %d tabs, %q", len(pane.Tabs), u.lister().Path)
	}
	if err := d.runOn("Search *.txt NEWTAB"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if len(pane.Tabs) != 2 || pane.Current != 1 {
		t.Fatalf("newtab: %d tabs", len(pane.Tabs))
	}
}

// A new results tab starts without the advanced filter of the tab it came
// from, which keeps its own; HERE keeps the filter of the tab.
func TestSearchNewTabFilter(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	u := d.u
	if err := d.runOn("Filter EXT=go"); err != nil {
		t.Fatal(err)
	}
	src := u.lister()
	if err := d.runOn("Search *.txt"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	l := u.lister()
	if l == src || !l.AdvFilter().Empty() {
		t.Fatalf("new tab filter %v", l.AdvFilter().Terms())
	}
	if got := hitNames(l); !slices.Equal(got, []string{"a.txt", "b.txt"}) {
		t.Fatalf("new tab hits %v", got)
	}
	if src.AdvFilter().Get("EXT") != "go" {
		t.Errorf("source tab filter %v", src.AdvFilter().Terms())
	}
	u.ws.Panes[u.ws.Active].Current = 0
	if err := d.runOn("Search *.txt HERE"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if u.lister() != src || src.AdvFilter().Get("EXT") != "go" || src.Len() != 0 {
		t.Fatalf("here: filter %v, %v", src.AdvFilter().Terms(), hitNames(src))
	}
}

// Bad criteria and flags fail before anything starts; at This PC, Search
// needs FROM; STOP is off without a running search.
func TestSearchErrors(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	u := d.u
	pane := u.ws.Panes[u.ws.Active]
	for _, line := range []string{"Search SIZE=huge", "Search NEWTAB HERE", "Search STOP NAME=x"} {
		if err := d.runOn(line); err == nil {
			t.Errorf("%s: no error", line)
		}
	}
	if err := d.runOn("Search STOP"); !errors.Is(err, command.ErrDisabled) {
		t.Errorf("stop: %v", err)
	}
	if len(pane.Tabs) != 1 || u.lister().Path != root {
		t.Fatalf("started: %d tabs, %q", len(pane.Tabs), u.lister().Path)
	}
	u.lister().Navigate(app.ThisPC)
	d.settle()
	if err := d.runOn("Search *.go"); !errors.Is(err, command.ErrDisabled) {
		t.Errorf("this pc: %v", err)
	}
	if err := d.runOn("Search *.go HERE FROM=" + command.Quote(root)); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if got := hitNames(u.lister()); !slices.Equal(got, []string{"c.go"}) {
		t.Fatalf("from: %v", got)
	}
}

// Esc while a search runs stops it: the hits found stay, the status bar
// says it stopped, Search STOP is off again.
func TestSearchStop(t *testing.T) {
	root := searchRoot(t)
	gateListing(t, filepath.Join(root, "sub"))
	d := searchDriver(t, root)
	u := d.u
	if err := d.runOn("Search *.txt HERE"); err != nil {
		t.Fatal(err)
	}
	l := u.lister()
	d.waitFor("a.txt", func() bool { d.frame(); return l.Len() == 1 })
	if u.commandDisabled(cmdTarget{p: u.pane(u.ws.Active)}, "Search STOP") {
		t.Fatal("stop off while searching")
	}
	if s := u.status(l).Left; !strings.Contains(s, "searching… 1 found") {
		t.Errorf("status %q", s)
	}
	// Esc stops (Search STOP was only checked).
	d.key(key.NameEscape, 0)
	d.settle()
	if !l.Stopped || l.Loading || !slices.Equal(hitNames(l), []string{"a.txt"}) {
		t.Fatalf("stopped %v loading %v hits %v", l.Stopped, l.Loading, hitNames(l))
	}
	if s := u.status(l).Left; !strings.HasSuffix(s, "stopped, 1 found") {
		t.Errorf("status %q", s)
	}
	if err := d.runOn("Search STOP"); !errors.Is(err, command.ErrDisabled) {
		t.Errorf("stop after: %v", err)
	}
	// Esc with no search running clears the selection as before.
	l.SelectAll()
	d.key(key.NameEscape, 0)
	d.frame()
	if l.SelFiles != 0 || !l.Stopped {
		t.Errorf("esc after: %d selected, stopped %v", l.SelFiles, l.Stopped)
	}
}

// denyListFS is the local file system that cannot list deny.
type denyListFS struct {
	local.FS
	deny string
}

func (f denyListFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	if app.SamePath(dir, f.deny) {
		return &fs.PathError{Op: "open", Path: dir, Err: fs.ErrPermission}
	}
	return f.FS.List(ctx, dir, out)
}

// A folder the search cannot read is skipped; the status bar counts it and
// lists it in a dialog.
func TestSearchSkipped(t *testing.T) {
	root := searchRoot(t)
	sub := filepath.Join(root, "sub")
	old := localFS
	localFS = func() vfs.Provider { return denyListFS{deny: sub} }
	t.Cleanup(func() { localFS = old })
	d := searchDriver(t, root)
	u := d.u
	if err := d.runOn("Search HERE"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	l := u.lister()
	if got := hitNames(l); !slices.Equal(got, []string{"a.txt", "sub"}) {
		t.Fatalf("hits %v", got)
	}
	n, list := l.SearchSkipped()
	if n != 1 || len(list) != 1 || !strings.Contains(list[0].Error(), sub) {
		t.Fatalf("skipped %d %v", n, list)
	}
	u.showSkipped(l)
	d.tabDialogIs("1 folder skipped")
	if !strings.Contains(d.tq().Text, sub) {
		t.Errorf("dialog %q", d.tq().Text)
	}
}

// The session keeps a results tab and its columns; restored, it searches
// again.
func TestSearchSession(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	if err := d.runOn("Search *.txt"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	list := d.tv().list
	list.Columns[columnIndex(list.Columns, idFolder)].Width = 333
	d.frame()
	if err := os.WriteFile(filepath.Join(root, "new.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s := d.u.Snapshot()
	if s.Search == nil {
		t.Fatal("no search view in the session")
	}
	d2 := newDriver(t)
	d2.u.Restore(s)
	d2.settle()
	l := d2.u.lister()
	if !app.IsSearch(l.Path) || len(hitNames(l)) != 3 {
		t.Fatalf("restored %q %v", l.Path, hitNames(l))
	}
	cs := d2.tv().list.Columns
	if i := columnIndex(cs, idFolder); i < 0 || cs[i].Width != 333 {
		t.Fatalf("columns %v", colIDs(cs))
	}
}

// What stays closed in search results: restoring, pasting or creating in
// the results themselves.
func TestSearchClosed(t *testing.T) {
	root := searchRoot(t)
	d := searchDriver(t, root)
	if err := d.runOn("Search HERE"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	hit := filepath.Join(root, `sub\b.txt`) // Ext.Origin "sub": Restore must not take it
	if got := ownPart(d.ctxMenuOn(hit)); !slices.Equal(got, hitMenu) {
		t.Fatalf("entry menu %q", got)
	}
	d.closeCtxMenu()
	// The keys and buttons work on the selection.
	d.u.lister().SelectNames(map[string]bool{hit: true})
	for _, line := range []string{"Restore", "Clipboard PASTE", "CreateFolder"} {
		if err := d.runOn(line); !errors.Is(err, command.ErrDisabled) {
			t.Errorf("%s: %v", line, err)
		}
	}
	if _, err := os.Stat(hit); err != nil {
		t.Fatal(err)
	}
}

// contentRoot makes a folder with files and their content: a.txt and
// sub\c.go hold needle, b.txt not, Big.txt holds it past 1 MB.
func contentRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for f, s := range map[string]string{
		"a.txt":    "a Needle here",
		"b.txt":    "nothing",
		`sub\c.go`: "// needle",
		"Big.txt":  strings.Repeat(" ", 1<<20) + "needle",
	} {
		if err := os.WriteFile(filepath.Join(root, f), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// Search CONTAINS lists the files that hold the text, the tab says so;
// CASE tells the case apart. CASE alone and an empty text are errors.
func TestSearchContains(t *testing.T) {
	root := contentRoot(t)
	d := searchDriver(t, root)
	u := d.u
	if err := d.runOn("Search CONTAINS=needle HERE"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	l := u.lister()
	if got := hitNames(l); !slices.Equal(got, []string{"Big.txt", "a.txt", "c.go"}) {
		t.Fatalf("hits %v", got)
	}
	if q, err := app.ParseSearchPath(l.Path); err != nil || q.Contains != "needle" || q.Case {
		t.Fatalf("path %q %v", l.Path, err)
	}
	if got := app.VirtualName(l.Path); got != `Search: containing "needle"` {
		t.Errorf("name %q", got)
	}
	if err := d.runOn("Search *.txt CONTAINS=Needle CASE"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if got := hitNames(u.lister()); !slices.Equal(got, []string{"a.txt"}) {
		t.Fatalf("CASE hits %v", got)
	}
	for _, bad := range []string{"Search CASE", `Search CONTAINS=""`} {
		if err := d.runOn(bad); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

// The setting tabs.searchMaxFileSize reaches the searches: a file larger
// than it is not read.
func TestSearchMaxFileSize(t *testing.T) {
	root := contentRoot(t)
	d := searchDriver(t, root)
	u := d.u
	if got := u.searchMax.Load(); got != app.DefaultSearchMaxFileSize<<20 {
		t.Fatalf("at start %d", got)
	}
	d.runBar("Settings tabs.searchMaxFileSize=1")
	if got := u.searchMax.Load(); got != 1<<20 {
		t.Fatalf("after Setting %d", got)
	}
	if err := d.runOn("Search CONTAINS=needle HERE"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if got := hitNames(u.lister()); !slices.Equal(got, []string{"a.txt", "c.go"}) {
		t.Fatalf("hits %v", got)
	}
}

// denyOpenFS is the local file system that cannot open deny.
type denyOpenFS struct {
	local.FS
	deny string
}

func (f denyOpenFS) Open(path string) (io.ReadCloser, error) {
	if app.SamePath(path, f.deny) {
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrPermission}
	}
	return f.FS.Open(path)
}

// A file whose content the search cannot read is skipped: the status bar
// counts it, the dialog names it as a file.
func TestSearchSkippedFile(t *testing.T) {
	root := contentRoot(t)
	deny := filepath.Join(root, "a.txt")
	old := localFS
	localFS = func() vfs.Provider { return denyOpenFS{deny: deny} }
	t.Cleanup(func() { localFS = old })
	d := searchDriver(t, root)
	u := d.u
	if err := d.runOn("Search CONTAINS=needle HERE"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	l := u.lister()
	if got := hitNames(l); !slices.Equal(got, []string{"Big.txt", "c.go"}) {
		t.Fatalf("hits %v", got)
	}
	if n, _ := l.SearchSkipped(); n != 1 || l.SearchSkippedFiles() != 1 || skippedText(n, 1) != "1 skipped" {
		t.Fatalf("skipped %d files %d", n, l.SearchSkippedFiles())
	}
	u.showSkipped(l)
	d.tabDialogIs("1 skipped")
	if txt := d.tq().Text; !strings.Contains(txt, deny) || !strings.HasPrefix(txt, "These files could not be read") {
		t.Errorf("dialog %q", txt)
	}
}

// TestSearchTabIcon: the tab and the path bar of a search show the
// magnifier of the theme (F9i); the shell has no icon for a search.
func TestSearchTabIcon(t *testing.T) {
	d := searchDriver(t, searchRoot(t))
	u := d.u
	if err := d.runOn("Search *.txt"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	l := u.lister()
	if !app.IsSearch(l.Path) {
		t.Fatalf("path %q", l.Path)
	}
	const px = 16
	want, ok := u.th.Icons.Icon(uiicons.LocationSearch, px, u.th.Fg)
	if !ok {
		t.Fatal("no magnifier in the theme")
	}
	if ic := u.tabItem(d.gtx(), l).Icon(px); !ic.Ok || ic.Op != want {
		t.Errorf("tab icon %v, want the magnifier", ic.Ok)
	}
	if ic := d.tv().crumb.Icon(px); !ic.Ok || ic.Op != want {
		t.Errorf("path bar icon %v, want the magnifier", ic.Ok)
	}
}
