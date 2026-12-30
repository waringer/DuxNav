package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/dnd"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// fakeLinks answers linkCountOf from counts by file name (1 for others)
// and records which files were asked.
type fakeLinks struct {
	mu     sync.Mutex
	counts map[string]uint32
	asked  map[string]int
}

// waitLinks waits until no query for hard links runs: they call linkCountOf
// and linkNamesOf in the background, which must not be replaced meanwhile.
func waitLinks() {
	for end := time.Now().Add(20 * time.Second); linksAsking.Load() > 0 && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}
}

func useFakeLinks(t *testing.T, counts map[string]uint32) *fakeLinks {
	f := &fakeLinks{counts: counts, asked: map[string]int{}}
	waitLinks()
	old := linkCountOf
	linkCountOf = func(path string) (uint32, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		name := filepath.Base(path)
		f.asked[name]++
		if n, ok := f.counts[name]; ok {
			return n, nil
		}
		return 1, nil
	}
	t.Cleanup(func() { waitLinks(); linkCountOf = old })
	return f
}

func (f *fakeLinks) askedFor(name string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asked[name]
}

// TestHardLinkColumnAndMark: files with more than one name carry the mark
// at the icon; the column "Links" shows the number; only visible files of
// folders are asked, folders are not.
func TestHardLinkColumnAndMark(t *testing.T) {
	names := []string{"a.txt", "b.txt", "c.txt"}
	for i := range 200 {
		names = append(names, fmt.Sprintf("z%03d.txt", i))
	}
	f := useFakeLinks(t, map[string]uint32{"a.txt": 2, "b.txt": 3})
	d := newFileDriver(t, names...)
	l := d.u.lister()
	d.run("Column SHOW=" + idLinks)
	cs := d.tv().list.Columns
	col := columnIndex(cs, idLinks)
	if col < 0 {
		t.Fatalf("no column Links in %v", colIDs(cs))
	}
	cell := func(name string) string { return d.u.cell(l, cs, l.IndexOf(name), col).Text }
	d.waitFor("the numbers", func() bool { return cell("a.txt") == "2" && cell("b.txt") == "3" && cell("c.txt") == "1" })
	px := 16
	for name, want := range map[string]bool{"a.txt": true, "b.txt": true, "c.txt": false} {
		ic := d.u.rowIcon(l, l.IndexOf(name), px)
		if got := ic.Mark.Size().X > 0; got != want {
			t.Errorf("%s: mark %v, want %v", name, got, want)
		}
	}
	// Only the rows on screen are asked, not the last ones.
	if n := f.askedFor("z199.txt"); n != 0 {
		t.Errorf("an invisible row was asked %d times", n)
	}
	// Each lister asks once (both panes may show the folder), not again
	// with every frame.
	d.waitFor("all queries", func() bool { return linksAsking.Load() == 0 })
	n0 := f.askedFor("a.txt")
	for range 5 {
		d.frame()
	}
	if n := f.askedFor("a.txt"); n0 == 0 || n != n0 {
		t.Errorf("a.txt asked %d times, then %d", n0, n)
	}

	// Not sortable: a click on its header keeps the order (Name, not by
	// the Sort zero value of its definition) and shows no sort mark there.
	d.run("Set SORT=size")
	for k := range cs[:col] { // make Links visible in the pane
		cs[k].Width = 60
	}
	d.frame()
	before := l.Sort
	d.click(d.headerPoint(col))
	d.frame()
	if l.Sort != before {
		t.Errorf("sort changed from %+v to %+v", before, l.Sort)
	}
	d.run("Set SORT=name")
	if sortColumn(cs, app.ByName) != columnIndex(cs, idName) {
		t.Errorf("name sorts at column %d", sortColumn(cs, app.ByName))
	}
	// Not in the recycle bin or search results.
	if columnIn(idLinks, app.KindBin) || columnIn(idLinks, app.KindSearch) || !columnIn(idLinks, app.KindNone) {
		t.Error("column Links outside folders")
	}
}

// TestHardLinkFolderNotAsked: folders have no hard links and are not
// asked.
func TestHardLinkFolderNotAsked(t *testing.T) {
	f := useFakeLinks(t, nil)
	root := t.TempDir()
	mkdir(t, filepath.Join(root, "sub"))
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	d.run("Column SHOW=" + idLinks)
	d.settle()
	if n := f.askedFor("sub"); n != 0 {
		t.Fatalf("folder asked %d times", n)
	}
}

// useFakeLinkNames answers linkNamesOf from names by file name.
func useFakeLinkNames(t *testing.T, names map[string][]string) {
	waitLinks()
	old := linkNamesOf
	linkNamesOf = func(path string, limit int) ([]string, error) {
		ns := names[filepath.Base(path)]
		return ns[:min(len(ns), limit)], nil
	}
	t.Cleanup(func() { waitLinks(); linkNamesOf = old })
}

// TestHardLinkMenu: the menu of a file with hard links lists its other
// names; a click shows the folder of one with the cursor on it. Files with
// one name and several selected files have no such submenu.
func TestHardLinkMenu(t *testing.T) {
	d := newFileDriver(t, "a.txt", "c.txt", "d.txt")
	root := d.u.lister().Path
	sub := mkdir(t, filepath.Join(root, "sub"))
	b := filepath.Join(sub, "b.txt")
	if err := os.WriteFile(b, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	many := make([]string, 25)
	for i := range many {
		many[i] = fmt.Sprintf(`C:\x\n%02d.txt`, i)
	}
	useFakeLinks(t, map[string]uint32{"a.txt": 2, "d.txt": 26})
	useFakeLinkNames(t, map[string][]string{"a.txt": {b}, "d.txt": many})
	d.run("Go REFRESH")
	l := d.u.lister()
	d.waitFor("the names", func() bool { return len(l.LinkNames(l.IndexOf("a.txt"))) == 1 })

	d.ctxMenuOn("a.txt")
	other := d.menuItem(0, "Other hard links")
	if other.Sub == nil || len(other.Sub.Items) != 1 || other.Sub.Items[0].Label != b {
		t.Fatalf("submenu %+v", other.Sub)
	}
	d.u.menuActs[other.Sub.Items[0].ID](d.gtx())
	d.settle()
	if !app.SamePath(l.Path, sub) || l.Cursor != l.IndexOf("b.txt") {
		t.Fatalf("in %s, cursor %d", l.Path, l.Cursor)
	}

	d.run("Go BACK")
	d.waitFor("the names", func() bool { return len(l.LinkNames(l.IndexOf("d.txt"))) == 25 })
	labels := d.ctxMenuOn("d.txt")
	other = d.menuItem(0, "Other hard links")
	if n := len(other.Sub.Items); n != menuLinkNames+1 || other.Sub.Items[n-1].Label != "… 5 more" || !other.Sub.Items[n-1].Disabled {
		t.Fatalf("long submenu: %d items, last %+v (%v)", n, other.Sub.Items[n-1], labels)
	}
	d.closeCtxMenu()
	useLanguage(t, "de")
	d.ctxMenuOn("d.txt")
	if items := d.menuItem(0, "Andere Hardlinks").Sub.Items; items[len(items)-1].Label != "… 5 weitere" {
		t.Errorf("in German: %+v", items[len(items)-1])
	}
	d.closeCtxMenu()
	useLanguage(t, "en")
	for _, sel := range [][]string{{"c.txt"}, {"a.txt", "c.txt"}} {
		if labels := d.ctxMenuOn(sel...); slices.Contains(labels, "Other hard links") || slices.Contains(labels, "Go to link target") {
			t.Errorf("menu of %v: %v", sel, labels)
		}
		d.closeCtxMenu()
	}
}

// TestOpenContainingPath: Open CONTAINING PATH= shows the folder of a file
// with the cursor on it, outside search results too; without PATH it stays
// a command of search hits.
func TestOpenContainingPath(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	root := d.u.lister().Path
	sub := mkdir(t, filepath.Join(root, "sub"))
	for _, n := range []string{"x.txt", "y.txt"} {
		if err := os.WriteFile(filepath.Join(sub, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	l := d.u.lister()
	if !d.u.commandDisabled(cmdTarget{p: d.u.pane(0)}, "Open CONTAINING") {
		t.Fatal("Open CONTAINING without PATH outside a search")
	}
	d.run(`Open CONTAINING PATH="sub\y.txt"`)
	d.settle()
	if !app.SamePath(l.Path, sub) || l.Cursor != l.IndexOf("y.txt") {
		t.Fatalf("in %s, cursor %d", l.Path, l.Cursor)
	}
	if err := d.runOn("Open CONTAINING LINKTARGET"); !errors.Is(err, errContainingLinkTarget) {
		t.Fatalf("CONTAINING with LINKTARGET: %v", err)
	}
}

// pasteLinkLabels returns the labels of the submenu "Paste as link" of the
// folder menu, nil if there is none.
func pasteLinkLabels(d *uiDriver) []string {
	var b menuBuilder
	d.u.folderMenu(&b, d.u.pane(0))
	for _, it := range b.items {
		if it.Label == "Paste as link" && it.Sub != nil {
			var labels []string
			for _, s := range it.Sub.Items {
				labels = append(labels, s.Label)
			}
			return labels
		}
	}
	return nil
}

// clickDropLink runs the entry label of the submenu "Create links here".
func clickDropLink(t *testing.T, d *uiDriver, label string) {
	t.Helper()
	items := dropLinkItems(d)
	i := slices.IndexFunc(items, func(it widget.MenuItem) bool { return it.Label == label })
	if i < 0 {
		t.Fatalf("no %q in %v", label, dropLinkLabels(d))
	}
	d.u.menuActs[items[i].ID](d.gtx())
	d.u.menu.Close()
}

// canSymlink reports whether this process may create symbolic links
// (developer mode or elevated).
func canSymlink(t *testing.T) bool {
	dir := t.TempDir()
	return os.Symlink(filepath.Join(dir, "x"), filepath.Join(dir, "l")) == nil
}

// TestPasteAsHardLink: the folder menu has "Paste as link ▸ Hard link",
// which gives the file on the clipboard a further name in the folder; TYPE
// needs PASTELINK.
func TestPasteAsHardLink(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	l := d.u.lister()
	sub := mkdir(t, filepath.Join(l.Path, "sub"))

	if got, want := pasteLinkLabels(d), []string{"Shortcut", "Hard link", "Symbolic link", "Junction"}; !slices.Equal(got, want) {
		t.Fatalf("Paste as link %v, want %v", got, want)
	}
	src := l.Join("a.txt")
	if err := osClip.WriteFiles([]string{src}, false); err != nil {
		t.Fatal(err)
	}
	if err := d.runOn(`Clipboard PASTELINK TYPE=hard TO="sub"`); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(sub, "a.txt")
	d.waitFor("the hard link", func() bool { return exists(dst) && d.u.queue().Active() == 0 })
	s, _ := os.Stat(src)
	if n, err := os.Stat(dst); err != nil || !os.SameFile(s, n) {
		t.Fatalf("no hard link: %v", err)
	}
	if err := d.runOn("Clipboard PASTE TYPE=hard"); !errors.Is(err, errTypeNeedsPasteLink) {
		t.Fatalf("TYPE with PASTE: %v", err)
	}
}

// TestPasteAsJunctionAndSymlink: TYPE=junction and TYPE=symbolic RELATIVE
// create them; RELATIVE needs TYPE=symbolic.
func TestPasteAsJunctionAndSymlink(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	l := d.u.lister()
	sub := mkdir(t, filepath.Join(l.Path, "sub"))
	tgt := mkdir(t, filepath.Join(l.Path, "tgt"))

	for _, c := range []string{"Clipboard PASTELINK TYPE=hard RELATIVE", "Clipboard PASTELINK RELATIVE", "Clipboard PASTE RELATIVE"} {
		if err := d.runOn(c); !errors.Is(err, errRelativeNeedsSymbolic) {
			t.Fatalf("%s: %v", c, err)
		}
	}
	if err := osClip.WriteFiles([]string{tgt}, false); err != nil {
		t.Fatal(err)
	}
	if err := d.runOn(`Clipboard PASTELINK TYPE=junction TO="sub"`); err != nil {
		t.Fatal(err)
	}
	j := filepath.Join(sub, "tgt")
	d.waitFor("the junction", func() bool { return exists(j) && d.u.queue().Active() == 0 })
	if got, err := os.Readlink(j); err != nil || got != tgt {
		t.Fatalf("junction to %q (%v), want %q", got, err, tgt)
	}

	if !canSymlink(t) {
		t.Skip("no right to create symbolic links")
	}
	if err := osClip.WriteFiles([]string{l.Join("a.txt")}, false); err != nil {
		t.Fatal(err)
	}
	if err := d.runOn(`Clipboard PASTELINK TYPE=symbolic RELATIVE TO="sub"`); err != nil {
		t.Fatal(err)
	}
	s := filepath.Join(sub, "a.txt")
	d.waitFor("the symbolic link", func() bool { return exists(s) && d.u.queue().Active() == 0 })
	if got, err := os.Readlink(s); err != nil || got != filepath.Join("..", "a.txt") {
		t.Fatalf("symbolic link to %q (%v)", got, err)
	}
}

// TestDropLinks: the submenu "Create links here" of a right drag offers
// hard links for files on the volume of the target folder, junctions for
// local folders, symbolic links for both; its entries create them.
func TestDropLinks(t *testing.T) {
	d, root, _ := dropDriver(t)
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	f, sub := filepath.Join(root, "f.txt"), filepath.Join(root, "sub")
	free := pt(d.rowPoint(10))
	all := dnd.Copy | dnd.Move | dnd.Link
	drop := func(tg *dropTarget, paths ...string) []string {
		t.Helper()
		tg.Drop(paths, dnd.Right, free, dnd.Copy, all)
		d.frame()
		return dropLinkLabels(d)
	}
	newTarget := func() *dropTarget {
		tg := newDropTarget(d.u)
		tg.vol = fakeVolumes
		return tg
	}

	if got, want := drop(newTarget(), f), []string{"Shortcuts", "Hard links", "Symbolic links"}; !slices.Equal(got, want) {
		t.Fatalf("file: %v, want %v", got, want)
	}
	clickDropLink(t, d, "Hard links")
	n := filepath.Join(root, "f (2).txt")
	d.waitFor("the hard link", func() bool { return exists(n) && d.u.queue().Active() == 0 })
	s, _ := os.Stat(f)
	if c, err := os.Stat(n); err != nil || !os.SameFile(s, c) {
		t.Fatalf("no hard link: %v", err)
	}

	if got, want := drop(newTarget(), sub), []string{"Shortcuts", "Symbolic links", "Junctions"}; !slices.Equal(got, want) {
		t.Fatalf("folder: %v, want %v", got, want)
	}
	clickDropLink(t, d, "Junctions")
	j := filepath.Join(root, "sub (2)")
	d.waitFor("the junction", func() bool { return exists(j) && d.u.queue().Active() == 0 })
	if got, err := os.Readlink(j); err != nil || got != sub {
		t.Fatalf("junction to %q (%v), want %q", got, err, sub)
	}

	other := newTarget()
	other.vol = func(p string) (platform.Volume, error) {
		if filepath.Ext(p) == ".txt" {
			return platform.Volume{ID: "files"}, nil
		}
		return platform.Volume{ID: "folders"}, nil
	}
	if got := drop(other, f); slices.Contains(got, "Hard links") {
		t.Fatalf("hard links across volumes: %v", got)
	}
	d.u.menu.Close()
	net := newTarget()
	net.isNet = func(string) bool { return true }
	if got := drop(net, sub, f); slices.Contains(got, "Junctions") || !slices.Contains(got, "Hard links") {
		t.Fatalf("network folder: %v", got)
	}
	d.u.menu.Close()
}

// TestLinkMenusByKind: "Paste as link" leaves out hard links when our own
// copy holds only folders and junctions when it holds only files (another
// program's clipboard we cannot know); a drag of folders alone offers no
// hard links, one of files alone no junctions.
func TestLinkMenusByKind(t *testing.T) {
	d, root, _ := dropDriver(t)
	testClip(t)
	d.settleFocus()
	sub, f := filepath.Join(root, "sub"), filepath.Join(root, "f.txt")
	copyOwn := func(p string) {
		t.Helper()
		before := d.u.clipOwn.seq
		if err := d.runOn("Clipboard COPY FILES=" + command.Quote(p)); err != nil {
			t.Fatal(err)
		}
		d.waitFor("the copy", func() bool { return d.u.clipOwn.set && d.u.clipOwn.seq != before })
	}
	all4 := []string{"Shortcut", "Hard link", "Symbolic link", "Junction"}

	copyOwn(sub)
	if got, want := pasteLinkLabels(d), []string{"Shortcut", "Symbolic link", "Junction"}; !slices.Equal(got, want) {
		t.Fatalf("copied folder: %v, want %v", got, want)
	}
	copyOwn(f)
	if got, want := pasteLinkLabels(d), []string{"Shortcut", "Hard link", "Symbolic link"}; !slices.Equal(got, want) {
		t.Fatalf("copied file: %v, want %v", got, want)
	}
	if err := osClip.WriteFiles([]string{sub}, false); err != nil { // another program
		t.Fatal(err)
	}
	if got := pasteLinkLabels(d); !slices.Equal(got, all4) {
		t.Fatalf("another program's clipboard: %v", got)
	}

	free := pt(d.rowPoint(10))
	all := dnd.Copy | dnd.Move | dnd.Link
	for _, c := range []struct {
		paths []string
		want  []string
	}{
		{[]string{sub}, []string{"Shortcuts", "Symbolic links", "Junctions"}},
		{[]string{f}, []string{"Shortcuts", "Hard links", "Symbolic links"}},
		{[]string{sub, f}, []string{"Shortcuts", "Hard links", "Symbolic links", "Junctions"}},
	} {
		tg := newDropTarget(d.u)
		tg.vol = fakeVolumes
		tg.Drop(c.paths, dnd.Right, free, dnd.Copy, all)
		d.frame()
		if got := dropLinkLabels(d); !slices.Equal(got, c.want) {
			t.Fatalf("%v: %v, want %v", c.paths, got, c.want)
		}
		d.u.menu.Close()
		d.frame()
	}
}

// TestKeepHardLinksSetting: Settings jobs.keepHardLinks switches it; Copy
// and Move take it into their jobs, so the names of a file copied together
// stay one file.
func TestKeepHardLinksSetting(t *testing.T) {
	d := toolbarDriver(t, "", "a.txt")
	t.Cleanup(d.u.settingsSaver.wait)
	d.useQueue(&fakeRecycle{})
	d.settleFocus()
	l := d.u.lister()
	a, b := l.Join("a.txt"), l.Join("b.txt")
	if err := os.Link(a, b); err != nil {
		t.Skipf("hard links not supported here: %v", err)
	}
	copyBoth := func() (string, string) {
		dst := t.TempDir()
		if err := d.runOn("Copy TO="+command.Quote(dst), a, b); err != nil {
			t.Fatal(err)
		}
		ca, cb := filepath.Join(dst, "a.txt"), filepath.Join(dst, "b.txt")
		d.waitFor("the copies", func() bool { return exists(ca) && exists(cb) && d.u.queue().Active() == 0 })
		return ca, cb
	}
	same := func(p, q string) bool {
		s, _ := os.Stat(p)
		n, err := os.Stat(q)
		return err == nil && os.SameFile(s, n)
	}
	if ca, cb := copyBoth(); same(ca, cb) {
		t.Fatal("hard link kept without the setting")
	}
	d.run("Settings jobs.keepHardLinks=on")
	if !d.u.settings.Jobs.KeepHardLinks {
		t.Fatal("setting not switched")
	}
	if ca, cb := copyBoth(); !same(ca, cb) {
		t.Fatal("hard link not kept")
	}
}
