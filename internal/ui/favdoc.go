package ui

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// favDoc is favorites.json as the page "Favorites" shows it: flat, one
// row per favorite, in the order of the file (button is the row's index:
// that of Favorites.Items, past a draft one more). Its fields are Name,
// Path and Icon; a new favorite is a draft until its folder is good. Open
// (row menu) goes to the folder.
type favDoc struct{ u *Window }

// favState is what the page "Favorites" knows beyond the favorites: the
// folders found missing (favDoc.check), the path of the file and the
// favorite being added.
type favState struct {
	missing  map[string]bool
	checking map[string]bool // folders being checked: not checked again
	path     string          // of favorites.json, "" until the page was shown

	// draft is the place of the favorite being added (button: its row),
	// draftFav what it has so far, draftPath whether its Path is set
	// (ThisPC is "" too). It is not in Favorites until it is accepted.
	draft     *toolRow
	draftFav  app.Favorite
	draftPath bool
}

var (
	errFavOnce = toolNote{msg: "A folder can be a favorite only once."}
	errFavFlat = toolNote{msg: "Favorites have no submenus."}
)

// errFavMissing is why a favorite is shown red; a toolNote because the
// text is shown as is (capitalized, like "Not found" in the folder tree).
var errFavMissing = toolNote{msg: "Not found"}

// favMissingInfo is the remark below field Path for a folder not found.
const favMissingInfo i18n.Msg = "Folder not found; the favorite stays and shows red."

// noCommands reports whether the command list is of no use on the page of
// doc: its rows run no commands.
func noCommands(doc menuDoc) bool {
	_, fav := doc.(favDoc)
	return fav
}

func (d favDoc) st() *favState { return &d.u.favState }

func (d favDoc) title() i18n.Msg       { return "Favorites" }
func (d favDoc) file() string          { return app.FavoritesFile }
func (d favDoc) columns() []int        { return []int{toolColName, toolColPath} }
func (d favDoc) note() string          { return "" }
func (d favDoc) items() []app.Favorite { return d.u.favorites.Items }

// locked returns why the favorites cannot be changed: favorites.json
// cannot be read.
func (d favDoc) locked() error {
	if d.u.favorites.Err != nil {
		return errDocReadOnly(d)
	}
	return nil
}

// hint returns the line above the table: why the file cannot be read, ""
// if it can.
func (d favDoc) hint() string {
	err := d.u.favorites.Err
	switch {
	case err == nil:
		return ""
	case len(d.items()) == 0:
		return i18n.Tf("%s cannot be read: %v. No favorites are shown.", app.FavoritesFile, err)
	}
	return i18n.Tf("%s cannot be read: %v. The favorites stay as they were.", app.FavoritesFile, err)
}

func (d favDoc) path() string {
	if p := d.st().path; p != "" {
		return p
	}
	return app.FavoritesFile
}

// rows returns the rows of the favorites as they are now, with their
// icons, and the draft at its place.
func (d favDoc) rows() []toolRow {
	items := d.items()
	st := d.st()
	rows := favRows(items, st.missing)
	for i := range rows {
		rows[i].icon = d.rowIcon(items[i])
	}
	if st.draft == nil {
		return rows
	}
	k := min(st.draft.button, len(rows))
	f := st.draftFav
	r := toolRow{parent: -1, kind: toolKindItem, def: toolButton{Text: f.Name, Icon: f.Icon}, button: k, draft: true}
	if st.draftPath {
		r.path, r.pathEN = tabLabelFull(f.Path), englishPlace(f.Path)
		if r.def.Text == "" {
			r.def.Text = app.FavoriteName(f.Path)
		}
		r.icon = d.rowIcon(f)
		if st.missing[f.Path] {
			r.err = errFavMissing
		}
	}
	for i := k; i < len(rows); i++ {
		rows[i].button++
	}
	return slices.Insert(rows, k, r)
}

// rowIcon returns the icon of the row of f.
func (d favDoc) rowIcon(f app.Favorite) func(int, bool) dwidget.Icon {
	ic := d.u.favoriteIcon(f.Path, f.Icon, false)
	return func(px int, _ bool) dwidget.Icon { return ic(px) }
}

// favRows returns the rows of items, those in missing red.
func favRows(items []app.Favorite, missing map[string]bool) []toolRow {
	rows := make([]toolRow, len(items))
	for i, f := range items {
		rows[i] = toolRow{parent: -1, kind: toolKindItem, def: toolButton{Text: f.Name, Icon: f.Icon}, path: tabLabelFull(f.Path), pathEN: englishPlace(f.Path), button: i}
		if missing[f.Path] {
			rows[i].err = errFavMissing
		}
	}
	return rows
}

// englishPlace is the English name of This PC and the Recycle Bin, for the
// search; "" for a folder.
func englishPlace(path string) string {
	switch path {
	case app.ThisPC:
		return english(app.ThisPCLabel)
	case app.RecycleBin:
		return english(app.RecycleBinLabel)
	}
	return ""
}

// shown checks in the background which folders are missing; the page
// shows each red once it is known.
func (d favDoc) shown() {
	st, u := d.st(), d.u
	d.checkAll()
	go func() {
		file := app.FavoritesFile
		if dir, err := config.Dir(); err == nil {
			file = filepath.Join(dir, app.FavoritesFile)
		}
		u.post(func() { st.path = file })
	}()
}

// checkAll checks the folders of all favorites (check).
func (d favDoc) checkAll() {
	var paths []string
	for _, f := range d.items() {
		paths = append(paths, f.Path)
	}
	d.check(paths)
}

// checkPath checks the folder path, just given to a favorite, in the
// background; its row turns red, or normal again, once it is known.
func (d favDoc) checkPath(path string) { d.check([]string{path}) }

// favStat is winpath.Stat for the check of the favorites (a variable for
// the tests).
var favStat = winpath.Stat

// check stats the folders of paths (not This PC and the virtual ones) in
// the background, each on its own: a share that is away holds up only its
// own row. A folder still being checked is not checked again; its answer
// serves. Each answer reaches the page on the UI goroutine as it comes,
// unless no favorite (nor the draft) has the folder any more.
func (d favDoc) check(all []string) {
	st, u := d.st(), d.u
	if st.checking == nil {
		st.checking = map[string]bool{}
	}
	for _, p := range all {
		if p == app.ThisPC || app.VirtualName(p) != "" || st.checking[p] {
			continue
		}
		st.checking[p] = true
		go func() {
			_, err := favStat(p)
			gone := errors.Is(err, fs.ErrNotExist)
			u.post(func() {
				delete(st.checking, p)
				if !d.hasPath(p) {
					return
				}
				if st.missing == nil {
					st.missing = map[string]bool{}
				}
				if gone {
					st.missing[p] = true
				} else {
					delete(st.missing, p)
				}
				if fp := &u.favPanel; fp.show {
					fp.setRows(fp.loadRows())
				}
			})
		}()
	}
}

// hasPath reports whether a favorite or the draft has folder path.
func (d favDoc) hasPath(path string) bool {
	if st := d.st(); st.draft != nil && st.draftPath && st.draftFav.Path == path {
		return true
	}
	return slices.ContainsFunc(d.items(), func(f app.Favorite) bool { return f.Path == path })
}

// index returns the index of the favorite of r, -1 if it is none (the
// draft is none either).
func (d favDoc) index(r toolRow) int {
	i := r.button
	if dr := d.st().draft; dr != nil && i >= dr.button {
		if i == dr.button {
			return -1
		}
		i--
	}
	if i < 0 || i >= len(d.items()) || len(r.item) > 0 {
		return -1
	}
	return i
}

// isDraft reports whether r is the row of the favorite being added.
func (d favDoc) isDraft(r toolRow) bool {
	dr := d.st().draft
	return dr != nil && r.button == dr.button && len(r.item) == 0
}

// childCount returns the number of rows for the top entry (button < 0:
// the end of the list when dropped below it), none for a favorite.
func (d favDoc) childCount(r toolRow) int {
	if r.button < 0 {
		if d.st().draft != nil {
			return len(d.items()) + 1
		}
		return len(d.items())
	}
	return 0
}

// removeAt removes the favorite of r; with apply false it only reports
// whether it can.
func (d favDoc) removeAt(r toolRow, apply bool) error {
	i := d.index(r)
	if i < 0 {
		return errDocOutside(d)
	}
	if apply {
		d.u.favorites.Remove(i)
	}
	return nil
}

// move moves the favorite of r before the one above it (after the one
// below it if down).
func (d favDoc) move(r toolRow, down, apply bool) (toolRow, error) {
	i := d.index(r)
	if i < 0 {
		return r, errDocOutside(d)
	}
	k, edge := i-1, errToolTop
	if down {
		k, edge = i+1, errToolBottom
	}
	if k < 0 || k >= len(d.items()) {
		return r, edge
	}
	if apply {
		d.u.favorites.Move(i, k)
	}
	return toolRow{button: k}, nil
}

// moveTo moves the favorite of from to place to, given as where it is
// inserted before the move (to.button: before that favorite).
func (d favDoc) moveTo(from, to toolRow, apply bool) (toolRow, error) {
	i := d.index(from)
	switch {
	case i < 0 || to.bar != 0 || to.button < 0 || to.button > len(d.items()):
		return from, errDocOutside(d)
	case len(to.item) > 0:
		return from, errFavFlat
	}
	k := to.button
	if k > i {
		k--
	}
	if apply {
		d.u.favorites.Move(i, k)
	}
	return toolRow{button: k}, nil
}

// addAt: a favorite is added at its folder (★); a copy of one would be
// the same folder again.
func (d favDoc) addAt(_ toolButton, to toolRow, _ bool) (toolRow, error) {
	return to, errFavOnce
}

func (d favDoc) takeNotice() error      { return nil }
func (d favDoc) children(r toolRow) int { return d.childCount(r) }
func (d favDoc) tops() int              { return 1 }
func (d favDoc) topOK(bar int) bool     { return bar == 0 }
func (d favDoc) newKinds() []int        { return []int{toolNewItem} }

// newLabel names the one kind of entry in the menu "New".
func (d favDoc) newLabel(int) i18n.Msg { return "Favorite" }

// newPlace returns where a new favorite goes: after the cursor row, at the
// start without one.
func (d favDoc) newPlace(cur toolRow, ok bool, _ int) (toolRow, error) {
	if i := d.index(cur); ok && i >= 0 {
		return toolRow{button: i + 1}, nil
	}
	return toolRow{}, nil
}

// endPlace returns the end of the favorites.
func (d favDoc) endPlace(int) (toolRow, error) { return toolRow{button: len(d.items())}, nil }

// insertAt starts a new favorite at at (newPlace), with nothing yet.
func (d favDoc) insertAt(toolRow, int) {
	st := d.st()
	st.draftFav, st.draftPath = app.Favorite{}, false
}

func (d favDoc) draft() *toolRow     { return d.st().draft }
func (d favDoc) setDraft(r *toolRow) { d.st().draft = r }
func (d favDoc) dropDraft()          { d.st().draft = nil }

// draftErr returns why the new favorite cannot be added yet: it needs a
// folder that is no favorite yet (one may have come in over ★ since).
func (d favDoc) draftErr() ([]int, error) {
	st := d.st()
	if st.draft == nil {
		return nil, nil
	}
	if !st.draftPath {
		return nil, app.ErrFavoriteNoPath
	}
	_, err := d.u.favorites.CheckPath(typedPlace(st.draftFav.Path), -1)
	return nil, err
}

// typedPlace is path, as a favorite stores it, for CheckPath and Insert,
// which take it as typed: blank means nothing there, not This PC.
func typedPlace(path string) string {
	if path == app.ThisPC {
		return english(app.ThisPCLabel)
	}
	return path
}

// acceptDraft adds the new favorite at its place; a blank name is the
// folder's.
func (d favDoc) acceptDraft() {
	st := d.st()
	dr := st.draft
	st.draft = nil
	if dr != nil {
		st.draftFav.Path = typedPlace(st.draftFav.Path)
		_ = d.u.favorites.Insert(dr.button, st.draftFav) // checked by draftErr
	}
}

// fieldNames returns the fields of a favorite; a new one starts with its
// folder.
func (d favDoc) fieldNames(r toolRow) []string {
	switch {
	case d.isDraft(r):
		return []string{toolFieldDir, toolFieldName, toolFieldIcon}
	case d.index(r) < 0:
		return nil
	}
	return []string{toolFieldName, toolFieldDir, toolFieldIcon}
}

// fav returns the favorite of r, the new one too; ok false for none.
func (d favDoc) fav(r toolRow) (f app.Favorite, ok bool) {
	if d.isDraft(r) {
		return d.st().draftFav, true
	}
	if i := d.index(r); i >= 0 {
		return d.items()[i], true
	}
	return f, false
}

// fieldValue returns the text of field name of the favorite of r: its
// folder as the table shows it ("This PC", the Recycle Bin), the icon as
// stored ("" for the folder's own). A new one has no folder until set.
func (d favDoc) fieldValue(r toolRow, name string) string {
	f, ok := d.fav(r)
	if !ok {
		return ""
	}
	switch name {
	case toolFieldName:
		return f.Name
	case toolFieldDir:
		if d.isDraft(r) && !d.st().draftPath {
			return ""
		}
		return tabLabelFull(f.Path)
	case toolFieldIcon:
		return f.Icon
	}
	return ""
}

// setField applies text to field name of the favorite of r. A blank name
// restores the default; a folder must be a full path and no other
// favorite, but need not exist (it is checked, the row turns red).
func (d favDoc) setField(r toolRow, name, text string) error {
	if d.isDraft(r) {
		return d.setDraftField(name, text)
	}
	i := d.index(r)
	if i < 0 {
		return errDocOutside(d)
	}
	favs := d.u.favorites
	switch name {
	case toolFieldName:
		favs.Rename(i, strings.Trim(text, " \t\r\n"))
	case toolFieldDir:
		if err := favs.SetPath(i, text); err != nil {
			return err
		}
		d.checkPath(favs.Items[i].Path)
	case toolFieldIcon:
		icon := strings.Trim(text, " \t\r\n")
		if err := checkFavIcon(icon); err != nil {
			return err
		}
		favs.SetIcon(i, icon)
	}
	return nil
}

// setDraftField is setField for the favorite being added: checked like
// those of a favorite, kept on the page until it is accepted; a blank name
// stays blank until then.
func (d favDoc) setDraftField(name, text string) error {
	st := d.st()
	switch name {
	case toolFieldName:
		st.draftFav.Name = strings.Trim(text, " \t\r\n")
	case toolFieldDir:
		path, err := d.u.favorites.CheckPath(text, -1)
		if err != nil {
			return err
		}
		st.draftFav.Path, st.draftPath = path, true
		d.checkPath(path)
	case toolFieldIcon:
		icon := strings.Trim(text, " \t\r\n")
		if err := checkFavIcon(icon); err != nil {
			return err
		}
		st.draftFav.Icon = icon
	}
	return nil
}

// checkFavIcon reports why icon cannot be the icon of a favorite: one of
// the built-in icons, an icon in a file or none ("").
func checkFavIcon(icon string) error {
	if icon == "" {
		return nil
	}
	if name, ok := strings.CutPrefix(icon, app.IconTabler); ok {
		if !uiicons.HasNamed(name) {
			return i18n.Errorf("Unknown icon %s; Ctrl+Space shows the icons.", name)
		}
		return nil
	}
	if _, _, ok := app.ParseFileIcon(icon); !ok {
		return i18n.Errorf("Use %s<name> or <file>,<index>; Ctrl+Space shows the icons.", app.IconTabler)
	}
	return nil
}

// fieldInfo says below field Path that the folder was not found.
func (d favDoc) fieldInfo(r toolRow, name string) i18n.Msg {
	f, ok := d.fav(r)
	if !ok || name != toolFieldDir || d.isDraft(r) && !d.st().draftPath {
		return ""
	}
	if d.st().missing[f.Path] {
		return favMissingInfo
	}
	return ""
}

// changed shows the favorites anew; Favorites saves them and the tree
// follows (Favorites.OnChange).
func (d favDoc) changed() {
	p := &d.u.favPanel
	p.setRows(p.loadRows())
}

// rowMenu adds Open: to the folder in the active lister.
func (d favDoc) rowMenu(b *menuBuilder) {
	p := &d.u.favPanel
	r, ok := p.cursorRow()
	b.add(dwidget.MenuItem{Label: i18n.T("Open"), Disabled: !ok || d.index(r) < 0},
		func(gtx layout.Context) { d.openRow(gtx, r) })
}

func (d favDoc) newMenu(*menuBuilder, bool) {}
func (d favDoc) freeMenu(*menuBuilder)      {}

// openRow goes to the folder of r in the active lister; the panel
// "Settings" closes.
func (d favDoc) openRow(gtx layout.Context, r toolRow) {
	u := d.u
	i := d.index(r)
	if i < 0 || !u.closeSettingsPanel(gtx) {
		return
	}
	x := u.toolbarTarget()
	x.via = viaMenu
	u.runReported(gtx, x, goLine(u.favorites.Items[i].Path))
}

// openFavoritesPage opens the page "Favorites" of the panel "Settings"
// with the focus in the table and the cursor on the favorite of path, if
// it is one (its filter is cleared if it hides it).
func (u *Window) openFavoritesPage(gtx layout.Context, path string) bool {
	u.openSettingsPanel()
	if !u.setSettingsPage(gtx, setPageFavorites) {
		return false
	}
	u.setPanel.focusReq = false
	p := &u.favPanel
	p.focusReq = true
	if i := u.favorites.Index(path); i >= 0 && !p.cursorTo(toolRow{button: i}) {
		p.filter.Set("")
		p.refilter()
		p.cursorTo(toolRow{button: i})
	}
	return true
}
