package ui

import (
	"image"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/icons"
	"github.com/waringer/DuxNav/internal/platform/dnd"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// favoriteRow returns the tree row of the favorite at path.
func favoriteRow(t *testing.T, u *Window, path string) int {
	t.Helper()
	m := u.tree.model
	for _, n := range m.Group(app.GroupFavorites).Children {
		if n.Path == path {
			return indexOfNode(m, n)
		}
	}
	t.Fatalf("no favorite %s", path)
	return -1
}

// The icon panel opens from the tree menu of a favorite and stays open; a
// choice applies at once, Undo and Default work, the target follows the
// tree cursor, Esc gives the focus back to the tree.
func TestIconPanel(t *testing.T) {
	d, root := newTreeDriver(t, "a", "b")
	u := d.u
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	u.favorites.Add(a)
	u.favorites.Add(b)
	u.favorites.SetIcon(1, app.IconTabler+"home")
	d.frame()
	p := &u.iconPanel

	d.clickMods(d.treePoint(favoriteRow(t, u, a), 100), 0, true)
	m := u.menu.Menu(0)
	if m == nil {
		t.Fatal("no menu")
	}
	i := slices.IndexFunc(m.Items, func(it widget.MenuItem) bool { return it.Label == "Change icon…" })
	if i < 0 || m.Items[i].Icon != uiicons.MenuFavoriteIcon {
		t.Fatalf("no Change icon entry: %+v", m.Items)
	}
	d.key(key.NameEscape, 0)
	u.openIconPanel(a)
	d.settleFocus()
	if !p.show || p.target != a || p.file != "" || !p.grid.Focused() || p.grid.Sel != -1 {
		t.Fatalf("open: show %v target %q file %q focused %v sel %d", p.show, p.target, p.file, p.grid.Focused(), p.grid.Sel)
	}

	// Keys move, Enter applies at once; the panel stays.
	d.key(key.NameRightArrow, 0) // the first move puts the cursor on the first icon
	d.key(key.NameRightArrow, 0)
	d.key(key.NameReturn, 0)
	want := app.IconTabler + uiicons.FavoriteIcons[1]
	if u.favorites.Items[0].Icon != want || !p.show {
		t.Fatalf("enter: icon %q show %v", u.favorites.Items[0].Icon, p.show)
	}
	d.frame()
	if p.grid.Sel != 1 {
		t.Fatalf("chosen icon not marked: %d", p.grid.Sel)
	}
	// Undo restores the icon from before, Default the folder icon.
	p.undoBtn.Click()
	d.frame()
	if u.favorites.Items[0].Icon != "" {
		t.Fatalf("undo: %q", u.favorites.Items[0].Icon)
	}
	u.setTargetIcon(want)
	d.frame()
	p.defaultBtn.Click()
	d.frame()
	if u.favorites.Items[0].Icon != "" {
		t.Fatalf("default: %q", u.favorites.Items[0].Icon)
	}

	// Esc: the tree has the focus, the panel stays open.
	p.focusReq = true
	d.settleFocus()
	before := p.grid.Focused()
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if !before || p.grid.Focused() || !u.tree.focused || !p.show {
		t.Fatalf("esc: grid %v→%v tree %v show %v", before, p.grid.Focused(), u.tree.focused, p.show)
	}

	// A click on the other favorite retargets the panel, with its icon marked.
	d.clickMods(d.treePoint(favoriteRow(t, u, b), 100), 0, false)
	d.frame()
	if p.target != b || p.undo != app.IconTabler+"home" || p.grid.Sel != slices.Index(uiicons.FavoriteIcons, "home") {
		t.Fatalf("retarget: %q undo %q sel %d", p.target, p.undo, p.grid.Sel)
	}
	// The panel lies between the tree and the panes, which move to its right.
	if px := p.origin.X; px <= 0 || u.paneOrigin[0].X <= px+p.split.BarPos() {
		t.Fatalf("panel at %d, panes at %d", px, u.paneOrigin[0].X)
	}
	// Anything but another favorite under the tree cursor keeps the target:
	// a click into the list (the tree follows it) or on a group.
	rp := d.rowPoint(0).Add(f32.Pt(float32(u.paneOrigin[0].X), float32(u.paneOrigin[0].Y)))
	d.click(rp)
	d.frame()
	if !u.lister().IsSelected(0) {
		t.Fatal("the click missed the list")
	}
	u.tree.model.SetCursor(0) // the favorites group
	d.frame()
	if p.target != b || p.grid.Dim || !p.show {
		t.Fatalf("target lost: %q dim %v show %v", p.target, p.grid.Dim, p.show)
	}
	// A removed favorite leaves nothing to choose for.
	u.favorites.Remove(u.favorites.Index(b))
	d.frame()
	if !p.grid.Dim || u.iconPanelStatus(u.iconTarget()) != "Select a favorite in the tree." {
		t.Fatalf("removed target: dim %v", p.grid.Dim)
	}

	p.closeBtn.Click()
	d.settleFocus()
	if p.show || !u.tree.focused {
		t.Fatalf("close: show %v tree focused %v", p.show, u.tree.focused)
	}
}

// File sources: a missing file and one without icons show a message in
// the panel; icons of a file apply as "<file>,<index>" and the file is
// remembered for the source menu and the session.
func TestIconPanelFiles(t *testing.T) {
	d, root := newTreeDriver(t, "a")
	u := d.u
	a := filepath.Join(root, "a")
	u.favorites.Add(a)
	u.openIconPanel(a)
	d.settleFocus()
	p := &u.iconPanel

	missing := filepath.Join(root, "gone.dll")
	u.setIconSource(missing)
	d.waitFor("missing file", func() bool { return p.count >= 0 })
	d.frame()
	if p.grid.Message != "File not found: "+missing || !p.show {
		t.Fatalf("missing: %q", p.grid.Message)
	}
	empty := filepath.Join(root, "empty.dll")
	if err := os.WriteFile(empty, []byte("no icons"), 0o644); err != nil {
		t.Fatal(err)
	}
	u.setIconSource(empty)
	d.waitFor("empty file", func() bool { return p.count >= 0 })
	d.frame()
	if p.grid.Message != "No icons in empty.dll." || u.dlg.IsOpen() {
		t.Fatalf("empty: %q dialog %v", p.grid.Message, u.dlg.IsOpen())
	}
	if runtime.GOOS != "windows" {
		return
	}
	imageres := filepath.Join(os.Getenv("SystemRoot"), "System32", "imageres.dll")
	u.setIconSource(imageres)
	d.waitFor("imageres.dll", func() bool { return p.count >= 0 })
	d.frame()
	if p.count < 50 || p.grid.Message != "" {
		t.Fatalf("imageres: %d icons, %q", p.count, p.grid.Message)
	}
	d.key(key.NameRightArrow, 0)
	d.key(key.NameRightArrow, 0)
	d.key(key.NameReturn, 0)
	if got, want := u.favorites.Items[0].Icon, app.FileIcon(imageres, 1); got != want {
		t.Fatalf("icon %q; want %q", got, want)
	}
	if !slices.Equal(p.files, []string{imageres}) {
		t.Fatalf("recent %v", p.files)
	}
	if s := u.iconPanelStatus(0); s != "imageres.dll, icon 2 of "+strconv.Itoa(p.count) {
		t.Fatalf("status %q", s)
	}
	// The source menu offers the built-in icons and the file, checked.
	u.iconSourceMenu()
	sm := u.menu.Menu(0)
	if sm == nil || sm.Items[0].Label != "Built-in" || !slices.ContainsFunc(sm.Items, func(it widget.MenuItem) bool { return it.Label == "imageres.dll" && it.Checked }) {
		t.Fatalf("source menu %+v", sm)
	}
	u.menu.Close()
	d.frame()
	// Reopened on the favorite, the panel shows the file of its icon.
	p.closeBtn.Click()
	d.settleFocus()
	u.openIconPanel(a)
	d.waitFor("reopen", func() bool { return p.count >= 0 })
	d.frame()
	if !app.SamePath(p.file, imageres) || p.grid.Sel != 1 {
		t.Fatalf("reopen: file %q sel %d", p.file, p.grid.Sel)
	}

	// The session keeps the width and the recent files.
	p.split.Size = 300
	s := u.Snapshot()
	if s.IconPanel == nil || s.IconPanel.Width != 300 || !slices.Equal(s.IconPanel.Files, p.files) {
		t.Fatalf("snapshot %+v", s.IconPanel)
	}
	d2 := newDriver(t)
	d2.u.Restore(s)
	if d2.u.iconPanel.split.Size != unit.Dp(300) || !slices.Equal(d2.u.iconPanel.files, p.files) {
		t.Fatalf("restore %v %v", d2.u.iconPanel.split.Size, d2.u.iconPanel.files)
	}
}

// The path field suggests folders and icon files; Enter on a file makes it
// the source, on a folder lists its contents; Esc and leaving the field
// show the source again.
func TestIconPathField(t *testing.T) {
	d, root := newTreeDriver(t, "a", "icons/sub")
	u := d.u
	ico, err := os.ReadFile(filepath.Join("..", "..", "assets", "icon", "duxnav.ico"))
	if err != nil {
		t.Fatal(err)
	}
	icons := filepath.Join(root, "icons")
	for name, data := range map[string][]byte{"x.ico": ico, "readme.txt": nil} {
		if err := os.WriteFile(filepath.Join(icons, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := filepath.Join(root, "a")
	u.favorites.Add(a)
	u.openIconPanel(a)
	d.settleFocus()
	p := &u.iconPanel
	sep := string(filepath.Separator)
	names := func() []string {
		s, _ := p.path.Suggestions()
		var out []string
		for _, x := range s {
			out = append(out, x.Path)
		}
		return out
	}

	// Folders first, then the icon files; no other files.
	p.path.Start("")
	d.settleFocus()
	d.typeText(icons + sep)
	d.waitFor("suggestions", func() bool { return len(names()) == 2 })
	if got := names(); got[0] != icons+sep+"sub" || got[1] != icons+sep+"x.ico" {
		t.Fatalf("suggestions %v", got)
	}
	d.key(key.NameDownArrow, 0)
	d.key(key.NameDownArrow, 0)
	d.key(key.NameReturn, 0)
	x := filepath.Join(icons, "x.ico")
	d.waitFor("file source", func() bool { return p.file == x && p.count >= 0 })
	if p.path.Text() != x || !p.path.Focused() || u.dlg.IsOpen() {
		t.Fatalf("file: text %q focused %v", p.path.Text(), p.path.Focused())
	}
	if runtime.GOOS == "windows" && (p.count < 1 || errStr(p.problem) != "") {
		t.Fatalf("x.ico: %d icons, %q", p.count, errStr(p.problem))
	}

	// Enter on a typed folder opens it in the browser, which takes the
	// focus; the source stays, the field shows the folder.
	p.path.Start("")
	d.frame()
	d.typeText(icons)
	d.key(key.NameReturn, 0)
	d.waitFor("folder browsed", func() bool { return p.browse.dir == icons && !p.browse.loading })
	d.settleFocus()
	if p.path.Text() != icons+sep || p.file != x || !p.browse.focused || p.path.Focused() {
		t.Fatalf("folder: text %q file %q browser focused %v", p.path.Text(), p.file, p.browse.focused)
	}
	// Esc closes the suggestions, a second Esc gives the focus to the tree
	// and shows the browsed folder again.
	p.path.Start("")
	d.settleFocus()
	d.typeText(icons + sep)
	d.waitFor("suggestions again", func() bool { return len(names()) == 2 })
	d.key(key.NameEscape, 0)
	if len(names()) != 0 || !p.path.Focused() {
		t.Fatal("first Esc")
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if p.path.Focused() || !u.tree.focused || p.path.Text() != icons+sep || !p.show {
		t.Fatalf("second Esc: field %v tree %v text %q", p.path.Focused(), u.tree.focused, p.path.Text())
	}

	// A missing file: the message is in the grid, no dialog.
	p.path.Start("")
	d.settleFocus()
	gone := filepath.Join(root, "gone.dll")
	d.typeText(gone)
	d.key(key.NameReturn, 0)
	d.waitFor("missing", func() bool { return p.file == gone && p.count >= 0 })
	d.frame()
	if p.grid.Message != "File not found: "+gone || u.dlg.IsOpen() {
		t.Fatalf("missing: %q", p.grid.Message)
	}

	// Leaving the field drops what was typed.
	p.path.Start("")
	d.settleFocus()
	d.typeText("half")
	p.focusReq = true // the grid takes the focus
	d.settleFocus()
	if p.path.Focused() || p.path.Text() != gone {
		t.Fatalf("blur: focused %v text %q", p.path.Focused(), p.path.Text())
	}
	// Enter on an empty field shows the built-in icons.
	p.path.Start("")
	d.settleFocus()
	d.key(key.NameReturn, 0)
	if p.file != "" || p.count != len(uiicons.FavoriteIcons) {
		t.Fatalf("empty: file %q count %d", p.file, p.count)
	}
}

// The mini browser lists folders and icon files; a file under the cursor
// is the source at once, Enter or a double click opens a folder, Backspace
// goes up, Esc gives the focus to the tree.
func TestIconBrowser(t *testing.T) {
	d, root := newTreeDriver(t, "a", "icons/sub")
	u := d.u
	icons := filepath.Join(root, "icons")
	for _, name := range []string{"x.ico", "y.dll", "readme.txt"} {
		if err := os.WriteFile(filepath.Join(icons, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	x, y, sub := filepath.Join(icons, "x.ico"), filepath.Join(icons, "y.dll"), filepath.Join(icons, "sub")
	a := filepath.Join(root, "a")
	u.favorites.Add(a)
	u.openIconPanel(a)
	d.settleFocus()
	p := &u.iconPanel
	b := &p.browse
	sep := string(filepath.Separator)
	names := func() []string {
		var out []string
		for _, f := range b.entries {
			out = append(out, f.Name)
		}
		return out
	}
	listed := func(dir string) func() bool {
		return func() bool { return b.dir == dir && !b.loading }
	}

	// Opened with a file source: its folder, the cursor on the file.
	u.setIconSource(x)
	d.frame()
	b.btn.Click()
	d.waitFor("browser", listed(icons))
	d.settleFocus()
	if got := names(); !slices.Equal(got, []string{"..", "sub", "x.ico", "y.dll"}) || b.cursor != 2 || !b.focused {
		t.Fatalf("open: %v cursor %d focused %v", got, b.cursor, b.focused)
	}
	// A file under the cursor is the source; a folder is not.
	d.key(key.NameDownArrow, 0)
	if p.file != y || b.cursor != 3 {
		t.Fatalf("down: file %q cursor %d", p.file, b.cursor)
	}
	d.key(key.NameHome, 0)
	d.key(key.NameDownArrow, 0)
	if p.file != y || b.cursor != 1 {
		t.Fatalf("on sub: file %q cursor %d", p.file, b.cursor)
	}
	// Enter opens the folder, the field follows; Backspace goes back up
	// with the cursor on the folder.
	d.key(key.NameReturn, 0)
	d.waitFor("sub", listed(sub))
	if got := names(); !slices.Equal(got, []string{".."}) || p.path.Text() != sub+sep || p.file != y {
		t.Fatalf("sub: %v text %q file %q", got, p.path.Text(), p.file)
	}
	d.key(key.NameDeleteBackward, 0)
	d.waitFor("up", listed(icons))
	if b.cursor != 1 || p.path.Text() != icons+sep {
		t.Fatalf("up: cursor %d text %q", b.cursor, p.path.Text())
	}

	// Mouse: a click on a file makes it the source, a double click on a
	// folder opens it.
	d.frame()
	row := func(i int) f32.Point {
		top := p.origin.Add(b.rect.Min)
		rh := float32(u.th.RowHeight)
		return f32.Pt(float32(top.X)+40, float32(top.Y)+rh+4+float32(i)*rh+rh/2)
	}
	d.click(row(2))
	d.frame()
	if p.file != x || b.cursor != 2 {
		t.Fatalf("click: file %q cursor %d", p.file, b.cursor)
	}
	d.click(row(1))
	d.click(row(1))
	d.waitFor("double click", listed(sub))
	d.frame()
	// ".." with a double click, then Esc: the tree has the focus.
	d.click(row(0))
	d.click(row(0))
	d.waitFor("dotdot", listed(icons))
	d.settleFocus()
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if b.focused || !u.tree.focused || !b.open || !p.show {
		t.Fatalf("esc: browser %v tree %v open %v", b.focused, u.tree.focused, b.open)
	}
	// The button closes the browser again.
	b.btn.Click()
	d.frame()
	if b.open {
		t.Fatal("not closed")
	}
}

// Files dropped on the panel become the source (folders open in the
// browser); nothing is copied, also not with the right button. The source
// menu takes the entry under the cursor of the active lister.
func TestIconPanelDropAndLister(t *testing.T) {
	d, root := newTreeDriver(t, "a", "icons/sub")
	u := d.u
	icons := filepath.Join(root, "icons")
	x := filepath.Join(icons, "x.ico")
	if err := os.WriteFile(x, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(root, "a")
	u.favorites.Add(a)
	u.openIconPanel(a)
	d.settleFocus()
	p := &u.iconPanel
	tg := newDropTarget(u)
	tg.vol = fakeVolumes
	in := p.origin.Add(image.Pt(20, p.size.Y/2))

	if e, l := tg.Over([]string{x}, 0, in); e != dnd.Link || l.Text != "Use icons" {
		t.Fatalf("over the panel: %v %+v", e, l)
	}
	d.frame()
	if want := (image.Rectangle{Min: p.origin, Max: p.origin.Add(p.size)}); u.drop.hover != want {
		t.Fatalf("hover %v; want the panel %v", u.drop.hover, want)
	}
	if e, _ := tg.Over(nil, 0, in); e != dnd.None {
		t.Fatalf("nothing dragged: %v", e)
	}
	tg.Leave()
	tg.Drop([]string{x}, dnd.Right, in, dnd.Link, dnd.Copy|dnd.Move|dnd.Link)
	d.waitFor("dropped file", func() bool { return p.file == x })
	if u.menu.IsOpen() || u.dlg.IsOpen() || len(u.jobs.follow) != 0 {
		t.Fatal("the drop asked or started a job")
	}
	if es, _ := os.ReadDir(a); len(es) != 0 {
		t.Fatalf("something was put into the favorite: %v", es)
	}
	tg.Drop([]string{icons}, 0, in, dnd.Link, dnd.Copy|dnd.Move|dnd.Link)
	d.waitFor("dropped folder", func() bool { return p.browse.open && p.browse.dir == icons && !p.browse.loading })

	// From the lister: its cursor entry; This PC offers nothing.
	l := u.lister()
	l.Navigate(icons)
	d.waitFor("lister", func() bool { return app.SamePath(l.Path, icons) && !l.Loading })
	l.MoveCursor(l.IndexOf("x.ico"), false, false)
	u.setIconSource("")
	u.iconSourceMenu()
	m := u.menu.Menu(0)
	i := slices.IndexFunc(m.Items, func(it widget.MenuItem) bool { return it.Label == "From lister: x.ico" })
	if i < 0 || m.Items[i].Disabled {
		t.Fatalf("no lister entry: %+v", m.Items)
	}
	u.menuActs[m.Items[i].ID](layout.Context{}) // the action needs no context
	u.menu.Close()
	d.waitFor("from lister", func() bool { return p.file == x })
	l.Navigate(app.ThisPC)
	d.waitFor("this pc", func() bool { return l.Path == app.ThisPC && !l.Loading })
	u.iconSourceMenu()
	m = u.menu.Menu(0)
	if i := slices.IndexFunc(m.Items, func(it widget.MenuItem) bool { return it.Label == "From lister" }); i < 0 || !m.Items[i].Disabled {
		t.Fatalf("This PC: %+v", m.Items)
	}
	u.menu.Close()
}

// An unknown built-in icon falls back to the folder's own icon.
func TestFavoriteIconFallback(t *testing.T) {
	d := newDriver(t)
	for _, icon := range []string{"", app.IconTabler + "no-such-icon", app.IconTabler} {
		rec := &recIcons{}
		d.u.icons = icons.New(rec, nil)
		if ic := d.u.favoriteIcon(`C:\x`, icon, true)(16); !ic.Faded {
			t.Errorf("%q: not faded", icon)
		}
		for range 500 {
			if len(rec.asked()) > 0 {
				break
			}
			time.Sleep(time.Millisecond)
		}
		if got := rec.asked(); len(got) != 1 || got[0] != icons.ItemKey(`C:\x`, true) {
			t.Errorf("%q: asked %+v; want the folder icon", icon, got)
		}
	}
}
