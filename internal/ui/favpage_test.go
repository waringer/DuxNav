package ui

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// favPageDriver starts a window on a folder with the favorites alpha,
// beta, gone (missing) and gamma, and opens the page Favorites with
// Favorite MANAGE for beta.
func favPageDriver(t *testing.T) (*uiDriver, map[string]string) {
	t.Helper()
	root := t.TempDir()
	dirs := map[string]string{}
	for _, n := range []string{"alpha", "beta", "gone", "gamma"} {
		dirs[n] = filepath.Join(root, n)
		if n != "gone" {
			if err := os.Mkdir(dirs[n], 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	for _, n := range []string{"alpha", "beta", "gone", "gamma"} {
		d.u.favorites.Add(dirs[n])
	}
	d.runLine("Favorite MANAGE PATH=" + command.Quote(dirs["beta"]))
	d.settleFocus()
	return d, dirs
}

// favNames returns the names of the favorites in their order.
func favNames(d *uiDriver) []string {
	var ns []string
	for _, f := range d.u.favorites.Items {
		ns = append(ns, f.Name)
	}
	return ns
}

// favCursor returns the label of the cursor row of the page Favorites.
func favCursor(d *uiDriver) string {
	r, ok := d.u.favPanel.cursorRow()
	if !ok {
		return ""
	}
	return r.label()
}

// TestFavPageOpen: Favorite MANAGE opens the page on the favorite of the
// folder, with name and path; the missing folder turns red once checked.
func TestFavPageOpen(t *testing.T) {
	d, dirs := favPageDriver(t)
	u, p := d.u, &d.u.favPanel
	if sp := &u.setPanel; !sp.show || sp.pages.Value != setPageFavorites || !p.show || u.menuPage != p || !p.focused {
		t.Fatalf("Favorite MANAGE: page %d, shown %v, focused %v", sp.pages.Value, p.show, p.focused)
	}
	if got := favCursor(d); got != "beta" {
		t.Fatalf("cursor on %q, want beta", got)
	}
	if len(p.rows) != 4 || p.rows[0].cell(toolColPath) != dirs["alpha"] || p.cols[1] != toolColPath {
		t.Fatalf("rows %+v", p.rows)
	}
	d.waitFor("gone red", func() bool { return p.rows[2].err != nil })
	for i, r := range p.rows {
		if (r.err != nil) != (i == 2) {
			t.Errorf("row %d (%s): err %v", i, r.label(), r.err)
		}
	}
	if ds := toolDetails(p.rows[2]); len(ds) != 3 || ds[1].value != dirs["gone"] || !ds[2].err {
		t.Fatalf("details %+v", ds)
	}
	// The filter takes the path too.
	d.typeText("gam")
	if len(p.shown) != 1 || favCursor(d) != "gamma" {
		t.Fatalf("filter: %d rows", len(p.shown))
	}
	d.key(key.NameEscape, 0)
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if u.setPanel.show {
		t.Fatal("Esc Esc: the panel is still open")
	}
	// The filter that hides the favorite of the folder is cleared.
	d.runLine("Settings PAGE=favorites")
	d.typeText("alp")
	d.runLine("Favorite MANAGE PATH=" + command.Quote(dirs["gamma"]))
	if got := favCursor(d); got != "gamma" || p.filter.Text() != "" {
		t.Fatalf("hidden: cursor %q, filter %q", got, p.filter.Text())
	}
}

// TestFavPageStructure: Alt+↑/↓ move, Del removes without asking, the row
// menu has Edit and Open but no Commands; Open goes to the folder.
func TestFavPageStructure(t *testing.T) {
	d, dirs := favPageDriver(t)
	u := d.u
	d.key(key.NameDownArrow, key.ModAlt)
	if got := favNames(d); !slices.Equal(got, []string{"alpha", "gone", "beta", "gamma"}) || favCursor(d) != "beta" {
		t.Fatalf("Alt+Down: %v, cursor %q", got, favCursor(d))
	}
	d.key(key.NameUpArrow, key.ModAlt)
	d.key(key.NameUpArrow, key.ModAlt)
	if got := favNames(d); !slices.Equal(got, []string{"beta", "alpha", "gone", "gamma"}) {
		t.Fatalf("Alt+Up Alt+Up: %v", got)
	}
	d.key(key.NameUpArrow, key.ModAlt)
	if errStr(u.favPanel.note) != errToolTop.Error() {
		t.Fatalf("at the top: note %q", errStr(u.favPanel.note))
	}
	d.key(key.NameDeleteForward, 0)
	if got := favNames(d); !slices.Equal(got, []string{"alpha", "gone", "gamma"}) || u.dlg.IsOpen() {
		t.Fatalf("Del: %v, dialog %v", got, u.dlg.IsOpen())
	}

	d.key(key.NameF10, key.ModShift)
	if !d.menuHas("Open") || !d.menuHas("Edit") || d.menuHas("Commands") {
		t.Fatal("row menu: Open and Edit, no Commands")
	}
	d.closeMenu()
	d.key("L", key.ModShortcut) // Toolbars COMMANDS
	if u.toolCmds.show {
		t.Fatal("Ctrl+L showed the command list")
	}
	d.key(key.NameEnd, 0)
	d.key(key.NameF10, key.ModShift)
	d.menuPick("Open")
	d.waitFor("gamma opened", func() bool { return !u.setPanel.show && u.lister().Path == dirs["gamma"] })
}

// favEdit edits the cursor row with Enter and goes on to field name.
func (d *uiDriver) favEdit(name string) *toolField {
	d.t.Helper()
	d.key(key.NameReturn, 0)
	d.settleFocus()
	ed := &d.u.favPanel.edit
	if !ed.on || !ed.active {
		d.t.Fatalf("Enter: editing %v, field focused %v (note %q)", ed.on, ed.active, errStr(d.u.favPanel.note))
	}
	for range len(ed.fields) {
		if ed.fields[ed.cur].name == name {
			return ed.fields[ed.cur]
		}
		d.key(key.NameTab, 0)
		d.settleFocus()
	}
	d.t.Fatalf("no field %s", name)
	return nil
}

// favApply presses Enter in the field being edited.
func (d *uiDriver) favApply() {
	d.key(key.NameReturn, 0)
	d.settleFocus()
}

// TestFavPageEditName: Enter edits Name, Path and Icon; a new name shows
// in the table and the tree, a blank one restores the folder's name.
func TestFavPageEditName(t *testing.T) {
	d, _ := favPageDriver(t)
	u, p := d.u, &d.u.favPanel
	f := d.favEdit(toolFieldName)
	if f.editor.Text() != "beta" || len(p.edit.fields) != 3 || p.edit.fields[1].name != toolFieldDir || p.edit.fields[2].name != toolFieldIcon {
		t.Fatalf("fields %q", f.editor.Text())
	}
	d.setText("Bee")
	d.favApply()
	if p.edit.on || u.favorites.Items[1].Name != "Bee" || favCursor(d) != "Bee" {
		t.Fatalf("Enter: editing %v, %v", p.edit.on, favNames(d))
	}
	f = d.favEdit(toolFieldName)
	d.setText("")
	d.key(key.NameTab, 0)
	d.settleFocus()
	if u.favorites.Items[1].Name != "beta" || f.editor.Text() != "beta" {
		t.Fatalf("blank name: %q, field %q", u.favorites.Items[1].Name, f.editor.Text())
	}
}

// TestFavPageEditPath: a folder that is a favorite already, a blank or a
// relative one is refused at the field; another one is taken, the default
// name follows; one not found is taken, red and remarked on. Typing
// suggests folders, Tab takes one.
func TestFavPageEditPath(t *testing.T) {
	d, dirs := favPageDriver(t)
	u, p := d.u, &d.u.favPanel
	root := filepath.Dir(dirs["alpha"])
	delta := filepath.Join(root, "delta")
	if err := os.Mkdir(delta, 0o755); err != nil {
		t.Fatal(err)
	}
	f := d.favEdit(toolFieldDir)
	if f.editor.Text() != dirs["beta"] {
		t.Fatalf("Path %q", f.editor.Text())
	}
	for _, c := range []struct{ text, err string }{
		{dirs["alpha"], "alpha is already a favorite."},
		{`rel\x`, "Enter a full path."},
		{"  ", "Enter a folder."},
	} {
		d.setText(c.text)
		d.favApply()
		if !p.edit.on || errStr(f.err) != c.err || u.favorites.Items[1].Path != dirs["beta"] {
			t.Fatalf("%q: editing %v, err %q, path %q", c.text, p.edit.on, errStr(f.err), u.favorites.Items[1].Path)
		}
	}
	// Suggestions: the folders starting with what is typed.
	d.setText(root + `\de`)
	d.waitFor("delta suggested", func() bool {
		cs, _ := p.cmdComp.Completions()
		return len(cs) == 1 && cs[0].Text == delta+`\`
	})
	d.key(key.NameTab, 0)
	d.frame()
	if f.editor.Text() != delta+`\` || !p.edit.on || f.name != toolFieldDir {
		t.Fatalf("Tab: %q, field %s", f.editor.Text(), p.edit.fields[p.edit.cur].name)
	}
	d.favApply()
	if p.edit.on || u.favorites.Items[1] != (app.Favorite{Name: "delta", Path: delta}) {
		t.Fatalf("delta: editing %v, %+v", p.edit.on, u.favorites.Items[1])
	}
	// A folder not found: taken, red, remarked on below the field.
	away := filepath.Join(root, "away")
	f = d.favEdit(toolFieldDir)
	d.setText(away)
	d.key(key.NameTab, 0)
	d.settleFocus()
	if u.favorites.Items[1].Path != away || errStr(f.err) != "" {
		t.Fatalf("away: %+v, err %q", u.favorites.Items[1], errStr(f.err))
	}
	d.waitFor("away red", func() bool { return p.rows[1].err != nil })
	if got := p.doc.(fieldInfoer).fieldInfo(p.edit.row, toolFieldDir); got != favMissingInfo {
		t.Fatalf("remark %q", got)
	}
	if got := p.doc.(fieldInfoer).fieldInfo(p.edit.row, toolFieldName); got != "" {
		t.Fatalf("remark at Name %q", got)
	}
}

// TestFavPageNew: Ins adds a favorite after the cursor row as a draft,
// starting in field Path; it needs a folder that is no favorite, Esc drops
// it, Enter adds it with the folder's name. New in the menus says
// "Favorite"; the one of the free area adds at the end.
func TestFavPageNew(t *testing.T) {
	d, dirs := favPageDriver(t)
	u, p := d.u, &d.u.favPanel
	root := filepath.Dir(dirs["alpha"])
	delta := filepath.Join(root, "delta")
	if err := os.Mkdir(delta, 0o755); err != nil {
		t.Fatal(err)
	}
	before := slices.Clone(u.favorites.Items)
	d.key(key.NameInsert, 0)
	d.settleFocus()
	ed := &p.edit
	if u.menu.IsOpen() || !ed.on || !ed.active || ed.fields[ed.cur].name != toolFieldDir || len(ed.fields) != 3 {
		t.Fatalf("Ins: menu %v, editing %v %v, note %q", u.menu.IsOpen(), ed.on, ed.active, errStr(p.note))
	}
	if r, _ := p.cursorRow(); !r.draft || r.button != 2 || r.label() != "(new)" {
		t.Fatalf("draft row %+v", r)
	}
	// The rows after the draft are still their favorites.
	fd := p.doc.(favDoc)
	if r := p.rows[3]; r.label() != "gone" || fd.index(r) != 2 || fd.index(p.rows[2]) != -1 {
		t.Fatalf("after the draft: %q is %d, the draft %d", r.label(), fd.index(r), fd.index(p.rows[2]))
	}
	f := ed.fields[ed.cur]
	d.key(key.NameTab, 0)
	d.settleFocus()
	d.favApply() // in Name, no folder yet: back to Path
	if !ed.on || ed.fields[ed.cur] != f || errStr(f.err) != app.ErrFavoriteNoPath.Error() {
		t.Fatalf("empty: editing %v, in %s, err %q", ed.on, ed.fields[ed.cur].name, errStr(f.err))
	}
	for _, c := range []struct{ text, err string }{
		{dirs["alpha"], "alpha is already a favorite."},
		{`rel\x`, "Enter a full path."},
	} {
		d.setText(c.text)
		d.favApply()
		if !ed.on || errStr(f.err) != c.err {
			t.Fatalf("%q: editing %v, err %q", c.text, ed.on, errStr(f.err))
		}
	}
	if !slices.Equal(u.favorites.Items, before) {
		t.Fatalf("favorites while a draft: %v", favNames(d))
	}
	d.key(key.NameEscape, 0)
	d.settleFocus()
	if ed.on || p.doc.draft() != nil || favCursor(d) != "beta" || len(p.rows) != 4 || !slices.Equal(u.favorites.Items, before) {
		t.Fatalf("Esc: editing %v, cursor %q, %d rows", ed.on, favCursor(d), len(p.rows))
	}

	d.key(key.NameInsert, 0)
	d.settleFocus()
	d.setText(root + `\de`)
	d.waitFor("delta suggested", func() bool {
		cs, _ := p.cmdComp.Completions()
		return len(cs) == 1 && cs[0].Text == delta+`\`
	})
	d.key(key.NameTab, 0) // takes the suggestion
	d.frame()
	d.favApply()
	want := slices.Insert(slices.Clone(before), 2, app.Favorite{Name: "delta", Path: delta})
	if ed.on || !slices.Equal(u.favorites.Items, want) || favCursor(d) != "delta" {
		t.Fatalf("Enter: editing %v, %v, cursor %q (err %q)", ed.on, favNames(d), favCursor(d), errStr(f.err))
	}

	// New of the free area: at the end, with a name and a folder not found.
	away := filepath.Join(root, "away")
	u.toolFreeMenu(p, image.Point{})
	d.frame()
	if it := u.menu.Menu(0).Items[0]; it.Label != "New" || it.Sub == nil || len(it.Sub.Items) != 1 || it.Sub.Items[0].Label != "Favorite" {
		t.Fatalf("free menu %+v", it)
	}
	d.key(key.NameHome, 0)
	d.key(key.NameRightArrow, 0)
	d.frame()
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if r, _ := p.cursorRow(); !ed.on || !r.draft || r.button != len(want) {
		t.Fatalf("free New: editing %v, row %+v", ed.on, r)
	}
	d.setText(away)
	d.key(key.NameTab, 0)
	d.settleFocus()
	d.setText("Far")
	d.favApply()
	want = append(want, app.Favorite{Name: "Far", Path: away})
	if ed.on || !slices.Equal(u.favorites.Items, want) {
		t.Fatalf("free New: editing %v, %v", ed.on, u.favorites.Items)
	}
	d.waitFor("away red", func() bool { return p.rows[len(want)-1].err != nil })
}

// TestFavPageEditIcon: an unknown icon is refused at the field, a built-in
// one taken; Ctrl+Space opens the icon panel for the favorite.
func TestFavPageEditIcon(t *testing.T) {
	d, _ := favPageDriver(t)
	u, p, ip := d.u, &d.u.favPanel, &d.u.iconPanel
	f := d.favEdit(toolFieldIcon)
	d.setText("tabler:nope")
	d.favApply()
	if !p.edit.on || !strings.HasPrefix(errStr(f.err), "Unknown icon nope") {
		t.Fatalf("tabler:nope: editing %v, err %q", p.edit.on, errStr(f.err))
	}
	d.setText("tabler:" + uiicons.FavoriteIcons[0])
	d.favApply()
	if p.edit.on || u.favorites.Items[1].Icon != "tabler:"+uiicons.FavoriteIcons[0] {
		t.Fatalf("built-in: editing %v, icon %q", p.edit.on, u.favorites.Items[1].Icon)
	}
	f = d.favEdit(toolFieldIcon)
	d.key(key.NameSpace, key.ModShortcut)
	d.settleFocus()
	if name, ok := u.iconTargetName(); !ip.show || !ip.grid.Focused() || !ok || name != "beta" {
		t.Fatalf("Ctrl+Space: show %v, grid focused %v, target %q %v", ip.show, ip.grid.Focused(), name, ok)
	}
	d.key(key.NameRightArrow, 0)
	c := ip.grid.Cursor
	d.key(key.NameReturn, 0)
	d.frame()
	want := "tabler:" + uiicons.FavoriteIcons[c]
	if f.editor.Text() != want || u.favorites.Items[1].Icon != want {
		t.Fatalf("icon panel: field %q, icon %q, want %q", f.editor.Text(), u.favorites.Items[1].Icon, want)
	}
}

// favDrag drags the row labelled from to frac of the row labelled to and
// lets go, the press in a frame of its own as in the window: a press
// moves the cursor, and the list keeps it visible only when laid out.
func (d *uiDriver) favDrag(from, to string, frac float32) {
	d.t.Helper()
	d.now += time.Second // never a double click
	b := pointer.ButtonPrimary
	at := d.toolRowAt(from, 0.5)
	d.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at, Time: d.now},
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: b, Position: at, Time: d.now},
	)
	d.frame()
	pt := d.toolRowAt(to, frac)
	d.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: b, Position: at.Add(f32.Pt(5, 0)), Time: d.now},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: b, Position: pt, Time: d.now},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pt, Time: d.now},
	)
	d.frame()
}

// TestFavPageDrag: a row dragged above another moves there; dropped files
// are not taken.
func TestFavPageDrag(t *testing.T) {
	d, _ := favPageDriver(t)
	u := d.u
	d.frame()
	d.favDrag("gamma", "alpha", 0.1)
	if got := favNames(d); !slices.Equal(got, []string{"gamma", "alpha", "beta", "gone"}) {
		t.Fatalf("drag: %v", got)
	}
	d.favDrag("gamma", "gone", 0.9)
	if got := favNames(d); !slices.Equal(got, []string{"alpha", "beta", "gone", "gamma"}) {
		t.Fatalf("drag to the end: %v", got)
	}
	// Below the last row: at the end.
	d.favDrag("alpha", "gamma", 3)
	if got := favNames(d); !slices.Equal(got, []string{"beta", "gone", "gamma", "alpha"}) {
		t.Fatalf("drag below the rows: %v", got)
	}
	pt := d.toolRowAt("beta", 0.5)
	if fd := u.fileDropAt(pt.Round(), true, false); fd.on {
		t.Fatalf("a file drop on the page: %+v", fd)
	}
}

// TestFavPageFollows: a favorite added elsewhere shows at once.
func TestFavPageFollows(t *testing.T) {
	d, _ := favPageDriver(t)
	p := &d.u.favPanel
	d.u.favorites.Add(filepath.Join(t.TempDir(), "delta"))
	d.frame()
	if len(p.rows) != 5 || p.rows[4].label() != "delta" {
		t.Fatalf("rows %d", len(p.rows))
	}
}

// TestFavPageNewPlace: This PC and the Recycle Bin can be added on the page
// by their names, each only once.
func TestFavPageNewPlace(t *testing.T) {
	for _, tag := range []string{i18n.English, "de"} {
		for _, c := range []struct {
			label i18n.Msg
			path  string
		}{{app.ThisPCLabel, app.ThisPC}, {app.RecycleBinLabel, app.RecycleBin}} {
			d, _ := favPageDriver(t)
			u, p := d.u, &d.u.favPanel
			a := newPageAsker(t, d, p, tag)
			a.cursor("beta")
			name := i18n.T(c.label)
			n := len(u.favorites.Items)
			add := func() bool {
				u.toolNewAction(d.gtx(), p, toolNewItem)
				a.put(toolFieldDir, name)
				return u.leaveToolEdit(p)
			}
			if !add() {
				t.Errorf("%s: %s is refused: %q", tag, name, a.below())
				continue
			}
			i := u.favorites.Index(c.path)
			if len(u.favorites.Items) != n+1 || i != 2 || u.favorites.Items[i].Name != name {
				t.Errorf("%s: %s: %+v", tag, name, u.favorites.Items)
			}
			if add() || len(u.favorites.Items) != n+1 {
				t.Errorf("%s: %s is added twice", tag, name)
			}
			u.cancelToolEdit(d.gtx(), p)
		}
	}
}
