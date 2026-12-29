package ui

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/dnd"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// fakeBinDeleted is when the last item of a fake recycle bin was deleted.
var fakeBinDeleted = time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)

// fakeBinItems is the content of the fake recycle bin (fakeBin).
var fakeBinItems struct {
	sync.Mutex
	items []string
}

// fakeBin is a recycle bin in a temporary folder: a $R entry and a v2 $I
// record for each original path. It replaces binSource for the test; a
// later call replaces the content, also for windows made before.
func fakeBin(t *testing.T, originals ...string) (dir string, items []string) {
	t.Helper()
	dir = t.TempDir()
	le := binary.LittleEndian
	for i, orig := range originals {
		id := fmt.Sprintf("A%03d%s", i, filepath.Ext(orig))
		r := filepath.Join(dir, "$R"+id)
		if err := os.WriteFile(r, []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
		u := append(utf16.Encode([]rune(orig)), 0)
		b := make([]byte, 24)
		le.PutUint64(b, 2)
		le.PutUint64(b[8:], 4)
		// Deleted one minute before the one before: against the order of
		// the $R names, which break ties.
		deleted := fakeBinDeleted.Add(time.Duration(len(originals)-1-i) * time.Minute)
		le.PutUint64(b[16:], uint64(deleted.UnixNano()/100+116444736000000000))
		b = le.AppendUint32(b, uint32(len(u)))
		for _, c := range u {
			b = le.AppendUint16(b, c)
		}
		if err := os.WriteFile(filepath.Join(dir, "$I"+id), b, 0o644); err != nil {
			t.Fatal(err)
		}
		items = append(items, r)
	}
	fakeBinItems.Lock()
	fakeBinItems.items = items
	fakeBinItems.Unlock()
	old := binSource
	binSource = func(*Window) func(context.Context) ([]string, error) {
		return func(context.Context) ([]string, error) {
			fakeBinItems.Lock()
			defer fakeBinItems.Unlock()
			return slices.Clone(fakeBinItems.items), nil
		}
	}
	t.Cleanup(func() { binSource = old })
	return dir, items
}

// binDriver is a window whose active lister shows the fake recycle bin
// with the given original paths; the other pane shows a folder.
func binDriver(t *testing.T, originals ...string) (*uiDriver, []string) {
	t.Helper()
	if !hasRecycleBin {
		t.Skip("no recycle bin on this platform")
	}
	_, items := fakeBin(t, originals...)
	d := newDriver(t)
	d.u.Open(t.TempDir())
	d.settle()
	d.runLine("Go RECYCLEBIN")
	d.settle()
	if l := d.u.lister(); l.Path != app.RecycleBin || l.Message != "" {
		t.Fatalf("not in the recycle bin: %q %q", l.Path, l.Message)
	}
	return d, items
}

// Go RECYCLEBIN shows the items by their original names; the location is
// named "Recycle Bin" in tab, title, breadcrumb and Go line.
func TestRecycleBinShown(t *testing.T) {
	d, items := binDriver(t, `C:\docs\a.txt`, `D:\other\a.txt`, `C:\b.log`)
	l := d.u.lister()
	if l.Len() != 3 {
		t.Fatalf("%d entries", l.Len())
	}
	l.SetSortSpec(app.SortSpec{Key: app.ByName})
	d.settle()
	var shown []string
	for i := range l.Len() {
		shown = append(shown, l.Entry(i).DisplayName())
	}
	if !slices.Equal(shown, []string{"a.txt", "a.txt", "b.log"}) {
		t.Fatalf("shown %v", shown)
	}
	if e := l.Entry(l.IndexOf(items[0])); e.Ext == nil || e.Ext.Origin != `C:\docs` {
		t.Fatalf("entry %+v", e)
	}
	if got := tabLabel(l.Path, true); got != "Recycle Bin" {
		t.Errorf("tab label %q", got)
	}
	if d.u.title != "DuxNav – Recycle Bin" {
		t.Errorf("title %q", d.u.title)
	}
	if got := goLine(l.Path); got != "Go RECYCLEBIN" {
		t.Errorf("go line %q", got)
	}
	if l.CanUp() {
		t.Error("CanUp")
	}
}

// In the recycle bin nothing writes, opens or pastes; the menus offer
// neither the file entries nor the shell menu.
func TestRecycleBinLocked(t *testing.T) {
	d, items := binDriver(t, `C:\docs\a.txt`, `C:\docs\sub`)
	u, l := d.u, d.u.lister()
	l.MoveCursor(l.IndexOf(items[0]), false, false)
	x := cmdTarget{p: u.pane(u.ws.Active)}
	for _, line := range []string{
		"Open", "Open NEWTAB", "Rename", "CreateFolder", "Clipboard COPY", "Clipboard CUT",
		"Clipboard PASTE", "Clipboard PASTELINK", "Copy", "Move",
	} {
		if err := u.runCommandOn(d.gtx(), x, line, nil); !errors.Is(err, command.ErrDisabled) {
			t.Errorf("%s: %v, want disabled", line, err)
		}
	}
	got := d.ctxMenuOn(items[0])
	d.closeCtxMenu()
	for _, no := range []string{"Open", "Rename", "Delete", "Cut", "Copy"} {
		if slices.Contains(got, no) {
			t.Errorf("entry menu has %q: %q", no, got)
		}
	}
	if shellMenuBuilt(u) {
		t.Error("shell menu built in the recycle bin")
	}
	u.entryMenu(u.pane(u.ws.Active), -1, d.rowPoint(0).Round(), false)
	d.frame()
	got = d.menuLabels(0)
	d.closeCtxMenu()
	for _, no := range []string{"Paste", "New folders…"} {
		if slices.Contains(got, no) {
			t.Errorf("folder menu has %q: %q", no, got)
		}
	}
	// Nothing is dropped into it, and the other lister copies nothing
	// into it.
	if e := dropEffect([]string{`C:\x.txt`}, 0, l.Path, func(a, b string) bool { return true }); e != dnd.None {
		t.Errorf("drop into the recycle bin: %v", e)
	}
	if e := dragEffects(l.Path); e != dnd.None {
		t.Errorf("drag from the recycle bin: %v", e)
	}
	u.ws.Active = 1 - u.ws.Active
	d.settle()
	if err := u.runCommandOn(d.gtx(), cmdTarget{p: u.pane(u.ws.Active)}, "Copy", nil); err == nil {
		t.Error("Copy into the recycle bin")
	}
}

// The tree shows the recycle bin last among the known folders; its menu has
// neither shell nor favorite entries.
func TestRecycleBinTreeNode(t *testing.T) {
	if !hasRecycleBin {
		t.Skip("no recycle bin on this platform")
	}
	old := knownFolders
	knownFolders = func() []platform.KnownFolder { return []platform.KnownFolder{{Name: "Docs", Path: `X:\Docs`}} }
	t.Cleanup(func() { knownFolders = old })
	d := newDriver(t)
	d.u.Open(t.TempDir())
	d.settle()
	d.u.initTree()
	g := d.u.tree.model.Group(app.GroupKnown)
	if g == nil || len(g.Children) != 2 {
		t.Fatalf("known group %+v", g)
	}
	n := g.Children[1]
	if n.Path != app.RecycleBin || n.Label != "Recycle Bin" || !n.Navigable() {
		t.Fatalf("last known node %+v", n)
	}
	got := d.ctxTreeMenu(n)
	d.closeCtxMenu()
	for _, it := range got {
		if it == "Add to favorites" || it == "Refresh" || it == "Rename" {
			t.Errorf("tree menu has %q: %q", it, got)
		}
	}
}

// Settings tree.recycleBin moves the recycle bin in the tree after the
// drives of This PC or takes it out, and saves the place; the path field
// suggests it anyway.
func TestRecycleBinTreeSetting(t *testing.T) {
	if !hasRecycleBin {
		t.Skip("no recycle bin on this platform")
	}
	old := knownFolders
	knownFolders = func() []platform.KnownFolder {
		return []platform.KnownFolder{{ID: app.UserDocuments, Name: "Docs", Path: `X:\Docs`}}
	}
	t.Cleanup(func() { knownFolders = old })
	d, file := setPanelDriver(t, "")
	m := d.u.tree.model
	pc := m.Group(app.GroupThisPC)
	m.Expand(pc)
	for range 200 {
		if d.settle(); pc.Loaded && !pc.Loading {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	place := func(what string, inKnown, inPC bool, saved any) {
		t.Helper()
		k := m.Group(app.GroupKnown).Children
		if got := k[len(k)-1].Path == app.RecycleBin; got != inKnown {
			t.Fatalf("%s: user folders %v", what, len(k))
		}
		c := pc.Children
		if got := len(c) > 0 && c[len(c)-1].Path == app.RecycleBin && c[0].Kind == app.NodeDrive; got != inPC {
			t.Fatalf("%s: this pc %d children, last %q", what, len(c), c[len(c)-1].Path)
		}
		tr, _ := savedSettings(t, d.u, file)["tree"].(map[string]any)
		if tr["recycleBin"] != saved {
			t.Fatalf("%s: saved %v", what, tr["recycleBin"])
		}
		ss := d.u.rootSuggestions("rec")
		if !slices.ContainsFunc(ss, func(s widget.Suggestion) bool { return s.Path == app.RecycleBin }) {
			t.Fatalf("%s: suggestions %+v", what, ss)
		}
	}
	d.runBar("Settings tree.recycleBin=thisPC")
	place("thisPC", false, true, app.BinThisPC)
	d.runBar("Settings tree.recycleBin=none")
	place("none", false, false, app.BinNone)
	d.runBar("Settings tree.recycleBin=userFolders")
	place("userFolders", true, false, app.BinUserFolders)
}

// A tab in the recycle bin is restored there.
func TestRecycleBinSession(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	d, _ := binDriver(t, `C:\a.txt`)
	if err := config.Save(sessionFile, d.u.Snapshot()); err != nil {
		t.Fatal(err)
	}
	d2 := newDriver(t)
	d2.u.Start(nil, t.TempDir())
	d2.settle()
	if l := d2.u.lister(); l.Path != app.RecycleBin || l.Len() != 1 {
		t.Fatalf("restored %q with %d entries", l.Path, l.Len())
	}
}

// After a recycle job (or its undo), a lister in the recycle bin reads it
// again.
func TestRecycleBinTouched(t *testing.T) {
	for _, tc := range []struct {
		spec job.Spec
		want bool
	}{
		{job.Spec{Kind: job.Recycle}, true},
		{job.Spec{Kind: job.Delete}, false},
		{job.Spec{Kind: job.Undo, Undo: []job.UndoStep{{Op: job.UndoRestore}}}, true},
		{job.Spec{Kind: job.Undo, Undo: []job.UndoStep{{Op: job.UndoRecycle}}}, true},
		{job.Spec{Kind: job.Undo, Undo: []job.UndoStep{{Op: job.UndoMove}}}, false},
	} {
		if got := touchesBin(tc.spec); got != tc.want {
			t.Errorf("touchesBin(%v %v) = %v", tc.spec.Kind, tc.spec.Undo, got)
		}
	}
	d, items := binDriver(t, `C:\a.txt`)
	more, _ := fakeBin(t, `C:\a.txt`, `C:\b.txt`)
	_ = more
	d.useQueue(&fakeRecycle{})
	d.u.jobDone(job.Info{Spec: job.Spec{Kind: job.Recycle}})
	d.settle()
	if l := d.u.lister(); l.Len() != 2 || l.IndexOf(items[0]) >= 0 {
		t.Fatalf("not read again: %d entries", l.Len())
	}
}

// The recycle bin shows its own columns and sort, shared by all tabs
// there; a tab gets its own back when it leaves.
func TestRecycleBinColumns(t *testing.T) {
	if !hasRecycleBin {
		t.Skip("no recycle bin on this platform")
	}
	_, items := fakeBin(t, `C:\docs\a.txt`, `D:\other\b.txt`, `C:\x\c.txt`)
	d := newDriver(t)
	d.u.Open(t.TempDir())
	d.settle()
	u := d.u
	d.runLine("Column HIDE=attr")
	d.tv().list.Columns[0].Width = 222
	own := slices.Clone(d.tv().list.Columns)
	l := u.lister()
	l.SetSortSpec(app.SortSpec{Key: app.BySize})

	d.runLine("Go RECYCLEBIN")
	d.settle()
	if got := colIDs(d.tv().list.Columns); !slices.Equal(got, []string{idName, idOrigin, idDeleted, idSize, idType}) {
		t.Fatalf("columns in the bin %v", got)
	}
	// The most recently deleted (the first one of fakeBin) first.
	if l.Sort.Key != app.ByDeleted || !l.Sort.Desc || l.Entry(0).Name != items[0] || l.Entry(2).Name != items[2] {
		t.Fatalf("sort %+v, first %q", l.Sort, l.Entry(0).Name)
	}
	cs := d.tv().list.Columns
	i := l.IndexOf(items[1])
	if c := u.cell(l, cs, i, 1); c.Text != `D:\other` {
		t.Errorf("origin cell %q", c.Text)
	}
	if c := u.cell(l, cs, i, 2); c.Text != app.FormatTime(fakeBinDeleted.Add(time.Minute).Unix()) {
		t.Errorf("deleted cell %q", c.Text)
	}
	// Sorted by origin: C:\docs, C:\x, D:\other.
	l.SetSort(app.ByOrigin)
	d.settle()
	if l.Entry(0).Name != items[0] || l.Entry(1).Name != items[2] {
		t.Fatalf("by origin: %q %q", l.Entry(0).Name, l.Entry(1).Name)
	}
	d.tv().list.Columns[1].Width = 333
	d.runLine("Column SHOW=modified")
	d.frame()

	// Back in the folder: the tab's own columns and sort.
	d.runLine("Go BACK")
	d.settle()
	if !slices.Equal(d.tv().list.Columns, own) || l.Sort.Key != app.BySize {
		t.Fatalf("after leaving: %v sort %+v", d.tv().list.Columns, l.Sort)
	}
	if err := u.runCommandOn(d.gtx(), cmdTarget{p: u.pane(u.ws.Active)}, "Column SHOW=origin", nil); !errors.Is(err, command.ErrDisabled) {
		t.Errorf("origin column in a folder: %v", err)
	}
	if err := u.runCommandOn(d.gtx(), cmdTarget{p: u.pane(u.ws.Active)}, "Set SORT=deleted", nil); !errors.Is(err, command.ErrDisabled) {
		t.Errorf("sort by date deleted in a folder: %v", err)
	}
	// Presets for folders know no columns of the bin, those for the bin do.
	if err := checkPreset(viewPreset{Columns: []presetColumn{{ID: idOrigin}}}); err == nil {
		t.Error("folder preset with the origin column accepted")
	}
	if err := checkPreset(viewPreset{Sort: []presetSort{{By: "deleted"}}}); err == nil {
		t.Error("folder preset sorted by date deleted accepted")
	}
	if err := checkPreset(viewPreset{Location: "recycleBin", Columns: []presetColumn{{ID: idOrigin}}, Sort: []presetSort{{By: "deleted"}}}); err != nil {
		t.Errorf("bin preset: %v", err)
	}
	if err := checkPreset(viewPreset{Location: "recycleBin", Columns: []presetColumn{{ID: idLinks}}}); err == nil {
		t.Error("bin preset with the links column accepted")
	}

	// Another tab in the bin takes the changed columns and sort.
	d.runLine("Go RECYCLEBIN NEWTAB")
	d.settle()
	l2 := u.lister()
	if l2 == l || l2.Sort.Key != app.ByOrigin {
		t.Fatalf("new tab sort %+v", l2.Sort)
	}
	if got := colIDs(d.tv().list.Columns); !slices.Equal(got, []string{idName, idOrigin, idDeleted, idSize, idType, idModified}) || d.tv().list.Columns[1].Width != 333 {
		t.Fatalf("new tab columns %v", d.tv().list.Columns)
	}
	// It keeps the columns of the tab it opened from as its own (Go NEWTAB
	// takes no sort).
	if got := u.tabColumnsOf(l2); !slices.Equal(got, own) {
		t.Fatalf("own columns of the new tab: %v", got)
	}
	// Reset gives the bin's default columns.
	d.runLine("Column RESET")
	d.frame()
	if got := colIDs(d.tv().list.Columns); !slices.Equal(got, []string{idName, idOrigin, idDeleted, idSize, idType}) {
		t.Fatalf("reset in the bin %v", got)
	}
}

// The view of the recycle bin is kept in the session, and a tab in the bin
// keeps its own columns and sort there.
func TestRecycleBinSessionView(t *testing.T) {
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	d, _ := binDriver(t, `C:\a.txt`)
	u, l := d.u, d.u.lister()
	l.SetSort(app.ByOrigin)
	d.tv().list.Columns[1].Width = 321
	d.frame()
	if err := config.Save(sessionFile, u.Snapshot()); err != nil {
		t.Fatal(err)
	}
	s := u.Snapshot()
	ts := s.Panes[u.ws.Active].Tabs[u.ws.Panes[u.ws.Active].Current]
	if ts.Sort != "name" || slices.ContainsFunc(ts.Cols, func(c ColState) bool { return c.ID == idOrigin }) {
		t.Fatalf("tab saved with the bin's view: %+v", ts)
	}
	if b := s.RecycleBin; b == nil || b.Sort != "origin" || len(b.Cols) != 5 || b.Cols[1].Width != 321 {
		t.Fatalf("bin view %+v", s.RecycleBin)
	}

	d2 := newDriver(t)
	d2.u.Start(nil, t.TempDir())
	d2.settle()
	l2 := d2.u.lister()
	if l2.Path != app.RecycleBin || l2.Sort.Key != app.ByOrigin || l2.TabSort().Key != app.ByName {
		t.Fatalf("restored %q sort %+v own %+v", l2.Path, l2.Sort, l2.TabSort())
	}
	if cs := d2.tv().list.Columns; len(cs) != 5 || cs[1].ID != idOrigin || cs[1].Width != 321 {
		t.Fatalf("restored columns %v", cs)
	}
}

// Neither the own entries of the context menu nor the placeholders for
// the folder and its entries reach the $R files of the recycle bin.
func TestRecycleBinNoFiles(t *testing.T) {
	calls := holdRun(t, nil)
	useContextMenuFile(t, `{"version": 1, "entries": [
		{"text": "AnyFile", "command": "Run PATH=x.exe {file}"},
		{"text": "FolderOnly", "folders": true, "command": "Run PATH=y.exe {file}"}
	]}`)
	d, items := binDriver(t, `C:\docs\a.txt`, `C:\docs\sub`)
	u, l := d.u, d.u.lister()
	u.reloadContextMenu(readContextMenu())
	if len(u.ctxMenu) == 0 {
		t.Fatal("no own entries")
	}
	if got := d.ctxMenuOn(items[0]); len(ownLabels(got)) != 0 {
		t.Errorf("entry menu %q", got)
	}
	d.closeCtxMenu()
	if got := d.ctxMenuOn(items[1]); len(ownLabels(got)) != 0 {
		t.Errorf("folder entry menu %q", got)
	}
	d.closeCtxMenu()
	if got := d.ctxFolderMenu(); len(ownLabels(got)) != 0 {
		t.Errorf("free area menu %q", got)
	}
	d.closeCtxMenu()

	// Without a target the commands have no items in the bin (targets);
	// with the $R paths as items, like the menu of an entry, the
	// placeholders still name none of them.
	x := cmdTarget{p: u.pane(u.ws.Active), items: []string{l.Join(items[0])}}
	for _, c := range []struct{ line, want string }{
		{"Run PATH=x.exe {file}", "no file for {file}"},
		{"Run PATH=x.exe {selpaths}", "no files for {selpaths}"},
		{"Run PATH=x.exe {source}", "no folder for {source}"},
		{"Run EACH PATH=x.exe {name}", "no file for {name}"},
	} {
		if err := u.runCommandOn(d.gtx(), x, c.line, nil); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.line, err, c.want)
		}
	}
	d.settle()
	if got := calls(); len(got) != 0 {
		t.Fatalf("started %+v", got)
	}
	// A line without them still runs.
	if err := u.runCommandOn(d.gtx(), x, "Run PATH=x.exe", nil); err != nil && !errors.Is(err, errPending) {
		t.Fatal(err)
	}
	d.settle()
	d.waitFor("start", func() bool { return len(calls()) == 1 })
}

// Restore puts entries of the recycle bin back where they came from: from
// the first item of the entry menu or the command line, missing folders
// created. The bin reads itself again, and Strg+Z recycles them again.
func TestRecycleBinRestore(t *testing.T) {
	src := t.TempDir()
	a, b := filepath.Join(src, "a.txt"), filepath.Join(src, "new", "b.txt")
	d, items := binDriver(t, a, b)
	u, l := d.u, d.u.lister()
	rec := &fakeRecycle{bin: t.TempDir()}
	d.useQueue(rec)

	got := d.ctxMenuOn(items[0])
	if len(got) == 0 || got[0] != "Restore" {
		t.Fatalf("entry menu %q", got)
	}
	d.choose(0, "Restore")
	d.waitFor("a.txt restored", func() bool { return exists(a) && !exists(items[0]) })
	d.waitFor("record dropped", func() bool { return !exists(filepath.Join(filepath.Dir(items[0]), "$I"+filepath.Base(items[0])[2:])) })
	d.waitFor("bin read again", func() bool { return l.IndexOf(items[0]) < 0 && l.Len() == 1 })
	if n := len(u.jobs.undo); n != 1 || !slices.Equal(unstampedUI(u.jobs.undo[0]), []job.UndoStep{{Op: job.UndoRecycle, To: a}}) {
		t.Fatalf("undo %+v", u.jobs.undo)
	}

	d.runLine("Undo")
	d.waitFor("a.txt recycled again", func() bool { return !exists(a) })
	if got := rec.got(); !slices.Equal(got, []string{a}) {
		t.Fatalf("recycled %v", got)
	}

	l.MoveCursor(l.IndexOf(items[1]), false, false)
	d.runLine("Restore")
	d.waitFor("b.txt restored", func() bool { return exists(b) && !exists(items[1]) })
}

// Restore needs entries of the recycle bin with a record of their place.
func TestRecycleBinRestoreDisabled(t *testing.T) {
	docs := filepath.Join(t.TempDir(), "docs") // restoring a.txt really creates it
	a := filepath.Join(docs, "a.txt")
	d, items := binDriver(t, a, filepath.Join(docs, "b.txt"))
	u, l := d.u, d.u.lister()
	x := cmdTarget{p: u.pane(u.ws.Active)}
	l.MoveCursor(l.IndexOf(items[0]), false, false)
	if err := u.runCommandOn(d.gtx(), x, "Restore", nil); errors.Is(err, command.ErrDisabled) {
		t.Fatal("Restore disabled on an entry with a record")
	}
	d.waitFor("a.txt restored", func() bool { return exists(a) && !exists(items[0]) })
	// Without the record of b.txt its place is unknown.
	if err := testtemp.Remove(filepath.Join(filepath.Dir(items[1]), "$I"+filepath.Base(items[1])[2:])); err != nil {
		t.Fatal(err)
	}
	d.runLine("Go REFRESH")
	d.settle()
	d.waitFor("read again", func() bool {
		i := l.IndexOf(items[1])
		return i >= 0 && l.Entry(i).Ext != nil && l.Entry(i).Ext.Origin == ""
	})
	l.MoveCursor(l.IndexOf(items[1]), false, false)
	if err := u.runCommandOn(d.gtx(), x, "Restore", nil); !errors.Is(err, command.ErrDisabled) {
		t.Errorf("Restore without a record: %v", err)
	}
	if err := u.runCommandOn(d.gtx(), cmdTarget{p: x.p, items: []string{items[1]}}, "Restore", nil); !errors.Is(err, command.ErrDisabled) {
		t.Errorf("Restore of the menu without a record: %v", err)
	}
	// Outside the recycle bin it has nothing to work on.
	u.ws.Active = 1 - u.ws.Active
	d.settle()
	if err := u.runCommandOn(d.gtx(), cmdTarget{p: u.pane(u.ws.Active)}, "Restore", nil); !errors.Is(err, command.ErrDisabled) {
		t.Errorf("Restore in a folder: %v", err)
	}
}

// When the recycle bin reads itself again after a restore, the list keeps
// its scroll position and the cursor stays on the row of the restored
// entry.
func TestRecycleBinRestoreKeepsPlace(t *testing.T) {
	src := t.TempDir()
	var origs []string
	for i := range 80 {
		origs = append(origs, filepath.Join(src, fmt.Sprintf("f%02d.txt", i)))
	}
	d, items := binDriver(t, origs...)
	l := d.u.lister()
	d.useQueue(&fakeRecycle{})
	const row = 50
	if got := l.IndexOf(items[row]); got != row {
		t.Fatalf("entry %d at row %d", row, got)
	}
	l.MoveCursor(row, false, false)
	d.frame()
	first, _ := d.tv().list.RowAt(0)
	if first <= 0 {
		t.Fatalf("not scrolled: first row %d", first)
	}
	d.runLine("Restore")
	d.waitFor("restored and read again", func() bool { return exists(origs[row]) && l.Len() == len(origs)-1 })
	d.frame()
	if l.Cursor != row || l.Entry(l.Cursor).Name != items[row+1] {
		t.Errorf("cursor at %d", l.Cursor)
	}
	if got, _ := d.tv().list.RowAt(0); got != first {
		t.Errorf("first row %d, was %d", got, first)
	}
}

// recordOf is the record ($I…) of the fake recycle bin item p ($R…).
func recordOf(p string) string {
	return filepath.Join(filepath.Dir(p), "$I"+filepath.Base(p)[2:])
}

// In the recycle bin Entf, Shift+Entf and "Delete permanently" delete
// entries for good, with their records, after a question naming them as
// shown.
func TestRecycleBinDelete(t *testing.T) {
	d, items := binDriver(t, `C:\docs\a.txt`, `C:\docs\b.txt`, `C:\docs\c.txt`, `C:\docs\d.txt`)
	l := d.u.lister()
	d.useQueue(&fakeRecycle{})
	gone := func(p string) func() bool { return func() bool { return !exists(p) && !exists(recordOf(p)) } }

	for k, mods := range []key.Modifiers{0, key.ModShift} {
		l.ClearSelection()
		l.MoveCursor(l.IndexOf(items[k]), false, false)
		d.settleFocus()
		d.key(key.NameDeleteForward, mods)
		d.tabDialogIs("Delete permanently")
		want := `"` + string(rune('a'+k)) + `.txt"`
		if !strings.Contains(d.tq().Text, want) {
			t.Fatalf("question %q, want %s", d.tq().Text, want)
		}
		// Esc keeps it; Enter (Delete) removes it.
		d.key(key.NameEscape, 0)
		time.Sleep(50 * time.Millisecond)
		if !exists(items[k]) {
			t.Fatal("deleted although cancelled")
		}
		d.settleFocus()
		d.key(key.NameDeleteForward, mods)
		d.tabDialogIs("Delete permanently")
		d.key(key.NameReturn, 0)
		d.waitFor("deleted with its record", gone(items[k]))
		d.waitFor("bin read again", func() bool { return l.IndexOf(items[k]) < 0 })
	}

	got := d.ctxMenuOn(items[2], items[3])
	// After the restores, before the first separator.
	if i := slices.Index(got, "Delete permanently"); i < 1 || i > slices.Index(got, "-") {
		t.Fatalf("entry menu %q", got)
	}
	d.choose(0, "Delete permanently")
	d.tabDialogIs("Delete permanently")
	if !strings.Contains(d.tq().Text, "2 items") {
		t.Fatalf("question %q", d.tq().Text)
	}
	d.key(key.NameReturn, 0)
	d.waitFor("both deleted", func() bool { return gone(items[2])() && gone(items[3])() })
	d.waitFor("bin empty", func() bool { return l.Len() == 0 })
}

// Delete RECYCLEBIN empties the bin from anywhere: it reads the bin
// itself and asks with Cancel as default; an empty bin is reported. The
// menus of the free area in the bin and of its tree node offer it.
func TestRecycleBinEmpty(t *testing.T) {
	d, items := binDriver(t, `C:\docs\a.txt`, `C:\docs\b.txt`, `C:\docs\c.txt`)
	u := d.u
	d.useQueue(&fakeRecycle{})
	folderMenu := func() []string {
		u.entryMenu(u.pane(u.ws.Active), -1, image.Pt(50, 50), false)
		d.frame()
		got := d.menuLabels(0)
		d.closeCtxMenu()
		return got
	}
	if got := folderMenu(); !slices.Contains(got, "Empty recycle bin") {
		t.Errorf("free area menu %q", got)
	}
	u.ws.Active = 1 - u.ws.Active // a folder tab
	d.settle()
	u.lister().Navigate(t.TempDir())
	d.settle()
	if got := folderMenu(); slices.Contains(got, "Empty recycle bin") {
		t.Errorf("folder menu %q", got)
	}
	empty := func() {
		t.Helper()
		if err := u.runCommandOn(d.gtx(), cmdTarget{p: u.pane(u.ws.Active)}, "Delete RECYCLEBIN", nil); err != nil && !errors.Is(err, errPending) {
			t.Fatal(err)
		}
	}

	empty()
	d.tabDialogIs("Empty recycle bin")
	if !strings.Contains(d.tq().Text, "all 3 items") {
		t.Fatalf("question %q", d.tq().Text)
	}
	d.key(key.NameReturn, 0) // Cancel
	time.Sleep(50 * time.Millisecond)
	d.settle()
	for _, p := range items {
		if !exists(p) || !exists(recordOf(p)) {
			t.Fatalf("%s deleted although cancelled", p)
		}
	}
	empty()
	d.tabDialogIs("Empty recycle bin")
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0) // Delete
	d.waitFor("emptied", func() bool {
		for _, p := range items {
			if exists(p) || exists(recordOf(p)) {
				return false
			}
		}
		return true
	})

	fakeBin(t) // the shell lists nothing now
	d.waitFor("job done", func() bool { return u.queue().Active() == 0 })
	empty()
	d.dialogIs("Empty recycle bin")
	if u.dlg.Text != "The recycle bin is already empty." || len(u.dlg.Buttons) != 1 {
		t.Fatalf("dialog %q %v", u.dlg.Text, u.dlg.Buttons)
	}
}

// The tree node of the recycle bin offers to empty it.
func TestRecycleBinEmptyTree(t *testing.T) {
	if !hasRecycleBin {
		t.Skip("no recycle bin on this platform")
	}
	d := newDriver(t)
	d.u.Open(t.TempDir())
	d.settle()
	d.u.initTree()
	g := d.u.tree.model.Group(app.GroupKnown)
	n := g.Children[len(g.Children)-1]
	if n.Path != app.RecycleBin {
		t.Fatalf("last known node %+v", n)
	}
	got := d.ctxTreeMenu(n)
	d.closeCtxMenu()
	if !slices.Contains(got, "Empty recycle bin") {
		t.Fatalf("tree menu %q", got)
	}
}

// A delete of recycle bin items names the bin, not the $R entries.
func TestRecycleBinJobLabels(t *testing.T) {
	one := job.Spec{Kind: job.Delete, Bin: true, Sources: []string{`C:\$Recycle.Bin\S\$RA1.txt`}}
	two := job.Spec{Kind: job.Delete, Bin: true, Sources: []string{`C:\$Recycle.Bin\S\$RA1.txt`, `D:\$Recycle.Bin\S\$RB2`}}
	if from, _ := jobFromTo(one); from != "1 item in Recycle Bin" {
		t.Errorf("one: %q", from)
	}
	if from, _ := jobFromTo(two); from != "2 items in Recycle Bin" {
		t.Errorf("two: %q", from)
	}
	if got := jobCount(one); got != "1 item" {
		t.Errorf("count %q", got)
	}
}

// TestUndoJobNotStacked: the steps of an Undo job never go onto the stack,
// also of one retried (Retry failed), which has no follow of its own.
func TestUndoJobNotStacked(t *testing.T) {
	d, _ := binDriver(t, `C:\a.txt`)
	d.useQueue(&fakeRecycle{})
	d.u.jobDone(job.Info{Spec: job.Spec{Kind: job.Undo}, Undo: []job.UndoStep{{Op: job.UndoRestore, From: `C:\a.txt`, To: `C:\$R1.txt`}}})
	d.settle()
	if n := len(d.u.jobs.undo); n != 0 {
		t.Fatalf("%d on the stack", n)
	}
}
