package ui

import (
	"slices"

	"gioui.org/text"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// Column IDs; they name the columns in the session.
const (
	idName     = "name"
	idSize     = "size"
	idType     = "type"
	idModified = "modified"
	idCreated  = "created"
	idExt      = "ext"
	idAttr     = "attr"
	idOrigin   = "origin"  // recycle bin only
	idDeleted  = "deleted" // recycle bin only
	idFolder   = "folder"  // search results only
	idLinks    = "links"   // folders only: hard links of a file
)

// colDef describes a column the lists can show.
type colDef struct {
	ID       string
	Title    string // header
	Label    string // in the header menu
	Width    unit.Dp
	MinWidth unit.Dp
	Align    text.Alignment
	Sort     app.SortKey
	// Only, if set, is the kind of location (app.KindBin, app.KindSearch)
	// the column exists in, else it exists everywhere. DefaultIn are the
	// kinds of location where it is shown by default (bits 1<<kind).
	Only      int
	DefaultIn uint8
	// FoldersOnly: the column exists in folders only (Only cannot say so,
	// app.KindNone is 0). NoSort: a click on the header does not sort (not
	// all values are known, e.g. only those of visible rows).
	FoldersOnly bool
	NoSort      bool
}

// columnDefs are all columns in their standard order. Name is always the
// first column: the icon slot, the rename editor and the rubber band's
// start zone belong to it.
var columnDefs = []colDef{
	{ID: idName, Title: "Name", Label: "Name", Width: 360, MinWidth: 80, Sort: app.ByName, DefaultIn: inAll},
	{ID: idOrigin, Title: "Original location", Label: "Original location", Width: 260, Sort: app.ByOrigin, Only: app.KindBin, DefaultIn: inBin},
	{ID: idDeleted, Title: "Date deleted", Label: "Date deleted", Width: 130, Sort: app.ByDeleted, Only: app.KindBin, DefaultIn: inBin},
	{ID: idFolder, Title: "Folder", Label: "Folder", Width: 260, Sort: app.ByFolder, Only: app.KindSearch, DefaultIn: inSearch},
	{ID: idSize, Title: "Size", Label: "Size", Width: 90, Align: text.End, Sort: app.BySize, DefaultIn: inAll},
	{ID: idType, Title: "Type", Label: "Type", Width: 150, Sort: app.ByType, DefaultIn: inAll},
	{ID: idModified, Title: "Modified", Label: "Modified", Width: 130, Sort: app.ByModified, DefaultIn: inFolders | inSearch},
	{ID: idCreated, Title: "Created", Label: "Created", Width: 130, Sort: app.ByCreated},
	{ID: idExt, Title: "Ext", Label: "Extension", Width: 60, Sort: app.ByExt},
	{ID: idAttr, Title: "Attr", Label: "Attributes", Width: 60, Sort: app.ByAttr, DefaultIn: inFolders},
	{ID: idLinks, Title: "Links", Label: "Hard links", Width: 50, Align: text.End, FoldersOnly: true, NoSort: true},
}

// The kinds of location for colDef.DefaultIn.
const (
	inFolders = 1 << app.KindNone
	inBin     = 1 << app.KindBin
	inSearch  = 1 << app.KindSearch
	inAll     = inFolders | inBin | inSearch
)

// colKind is the kind of location of path for the columns: folders,
// the recycle bin or search results (other virtual locations count as
// folders).
func colKind(path string) int {
	if k := app.VirtualKind(path); k == app.KindBin || k == app.KindSearch {
		return k
	}
	return app.KindNone
}

// in reports whether the column exists at locations of kind.
func (d colDef) in(kind int) bool {
	if d.FoldersOnly {
		return kind == app.KindNone
	}
	return d.Only == 0 || d.Only == kind
}

// legacyColumns is the order of the widths in sessions before M5b1.
var legacyColumns = []string{idName, idSize, idType, idModified, idAttr}

// colDefOf returns the definition of column id.
func colDefOf(id string) (colDef, bool) {
	i := slices.IndexFunc(columnDefs, func(d colDef) bool { return d.ID == id })
	if i < 0 {
		return colDef{}, false
	}
	return columnDefs[i], true
}

// column builds a list column of d at its default width.
func (d colDef) column() widget.Column {
	return widget.Column{ID: d.ID, Title: d.Title, Width: d.Width, MinWidth: d.MinWidth, Align: d.Align}
}

// defaultColumns returns the columns shown by default in folders.
func defaultColumns() []widget.Column { return defaultColumnsIn(app.KindNone) }

// defaultColumnsIn returns the columns shown by default at locations of
// kind (colKind).
func defaultColumnsIn(kind int) []widget.Column {
	var cs []widget.Column
	for _, d := range columnDefs {
		if d.DefaultIn&(1<<kind) != 0 {
			cs = append(cs, d.column())
		}
	}
	return cs
}

// columnsOf builds columns of folders from saved IDs and widths: unknown
// IDs are skipped, Name comes first, nothing at all gives the default
// columns.
func columnsOf(ids []string, widths []float32) []widget.Column {
	return columnsIn(app.KindNone, ids, widths)
}

// columnsIn is columnsOf for locations of kind; columns that do not exist
// there are skipped.
func columnsIn(kind int, ids []string, widths []float32) []widget.Column {
	var cs []widget.Column
	for i, id := range ids {
		d, ok := colDefOf(id)
		if !ok || !d.in(kind) || slices.ContainsFunc(cs, func(c widget.Column) bool { return c.ID == id }) {
			continue
		}
		c := d.column()
		if i < len(widths) && widths[i] > 0 {
			c.Width = max(unit.Dp(widths[i]), c.MinWidth, 24)
		}
		if id == idName {
			cs = slices.Insert(cs, 0, c)
		} else {
			cs = append(cs, c)
		}
	}
	if len(cs) == 0 {
		return defaultColumnsIn(kind)
	}
	if cs[0].ID != idName {
		d, _ := colDefOf(idName)
		cs = slices.Insert(cs, 0, d.column())
	}
	return cs
}

// columnIndex returns the position of column id in cs, or -1.
func columnIndex(cs []widget.Column, id string) int {
	return slices.IndexFunc(cs, func(c widget.Column) bool { return c.ID == id })
}

// setColumnShown shows or hides column id in cs. A shown column goes
// behind the last visible column that precedes it in the standard order,
// at its default width. Name cannot be hidden.
func setColumnShown(cs []widget.Column, id string, on bool) []widget.Column {
	i := columnIndex(cs, id)
	switch {
	case id == idName || on == (i >= 0):
		return cs
	case !on:
		return slices.Delete(cs, i, i+1)
	}
	d, ok := colDefOf(id)
	if !ok {
		return cs
	}
	at := 1
	for _, prev := range columnDefs {
		if prev.ID == id {
			break
		}
		if k := columnIndex(cs, prev.ID); k >= 0 {
			at = k + 1
		}
	}
	return slices.Insert(cs, at, d.column())
}

// sortColumn returns the position of the column sorting by k, or -1.
func sortColumn(cs []widget.Column, k app.SortKey) int {
	for i, c := range cs {
		if d, ok := colDefOf(c.ID); ok && !d.NoSort && d.Sort == k {
			return i
		}
	}
	return -1
}

// sortMarks returns the header marks of the levels of s whose columns are
// shown, appended to buf; with several levels they carry their numbers.
func sortMarks(cs []widget.Column, s app.SortSpec, buf []widget.SortMark) []widget.SortMark {
	ls := s.Levels()
	for k, l := range ls {
		if j := sortColumn(cs, l.Key); j >= 0 {
			m := widget.SortMark{Col: j, Desc: l.Desc}
			if len(ls) > 1 {
				m.Level = k + 1
			}
			buf = append(buf, m)
		}
	}
	return buf
}

// columnMenu opens the menu of the list header: a check per column and a
// reset to the default columns.
func (u *Window) columnMenu(p paneParts, _ int) {
	list := p.tv.list
	x := cmdTarget{p: p}
	var b menuBuilder
	kind := colKind(p.l.Path)
	for _, d := range columnDefs {
		if !d.in(kind) {
			continue
		}
		shown := columnIndex(list.Columns, d.ID) >= 0
		u.cmdItem(&b, widget.MenuItem{Label: d.Label, Checked: shown}, x, "Column TOGGLE="+d.ID)
	}
	b.sep()
	u.cmdItem(&b, widget.MenuItem{Label: "Reset columns", Icon: uiicons.MenuReset}, x, "Column RESET")
	u.openMenu(&b, u.pointer)
}

// columnIDs are the values of the Column command: the IDs of all columns.
func columnIDs() []string {
	ids := make([]string, len(columnDefs))
	for i, d := range columnDefs {
		ids[i] = d.ID
	}
	return ids
}

// columnTarget returns what Column a does, the column and whether it is
// to be shown afterwards (RESET: id "").
func columnTarget(c *cmdCtx, a command.Args) (what, id string, show bool, err error) {
	if what, err = one("Column", a, "SHOW", "HIDE", "TOGGLE", "RESET"); err != nil || what == "RESET" {
		return what, "", false, err
	}
	id = a.String(what)
	switch what {
	case "SHOW":
		show = true
	case "TOGGLE":
		show = columnIndex(c.p.tv.list.Columns, id) < 0
	}
	return what, id, show, nil
}

// columnEnabled: Name always stays; a column already shown or hidden has
// nothing to do.
func columnEnabled(c *cmdCtx, a command.Args) error {
	what, id, show, err := columnTarget(c, a)
	switch {
	case err != nil || what == "RESET":
		return nil
	case id == idName && !show,
		show == (columnIndex(c.p.tv.list.Columns, id) >= 0),
		show && !columnIn(id, colKind(c.p.l.Path)):
		return notHere("Column " + what)
	}
	return nil
}

func runColumn(c *cmdCtx, a command.Args) error {
	what, id, show, err := columnTarget(c, a)
	if err != nil {
		return err
	}
	list := c.p.tv.list
	if what == "RESET" {
		list.Columns = defaultColumnsIn(colKind(c.p.l.Path))
	} else {
		list.Columns = setColumnShown(list.Columns, id, show)
	}
	return nil
}

// addTab opens path in a new tab like Workspace.AddTab; the tab takes the
// columns and the folder sizes switch of src (the tab it was opened from),
// if any.
func (u *Window) addTab(pane int, path string, after int, activate bool, src *app.Lister) *app.Lister {
	var cs []widget.Column
	if src != nil {
		cs = slices.Clone(u.tabColumnsOf(src))
	}
	l := u.ws.AddTab(pane, path, after, activate)
	if cs != nil {
		u.view(l).list.Columns = cs
		l.FolderSizes, l.View = src.FolderSizes, src.View
	}
	return l
}

// duplicateTab duplicates tab i of pane with its columns.
func (u *Window) duplicateTab(pane, i int) *app.Lister {
	return u.duplicateTabAfter(pane, i, i)
}

// newTab opens the current folder of pane in a new tab behind the last one
// (the + of the tab bar), as duplicateTab.
func (u *Window) newTab(pane int) *app.Lister {
	return u.duplicateTabAfter(pane, u.ws.Panes[pane].Current, -1)
}

// duplicateTabAfter duplicates tab i of pane behind tab after (-1: the
// last), with its columns.
func (u *Window) duplicateTabAfter(pane, i, after int) *app.Lister {
	cs := slices.Clone(u.tabColumnsOf(u.ws.Panes[pane].Tabs[i]))
	l := u.ws.DuplicateTabAfter(pane, i, after)
	if l != nil {
		u.view(l).list.Columns = cs
	}
	return l
}

// columnIn reports whether column id exists at locations of kind.
func columnIn(id string, kind int) bool {
	d, ok := colDefOf(id)
	return ok && d.in(kind)
}

// sortIn reports whether k can sort at locations of kind: its column
// exists there.
func sortIn(k app.SortKey, kind int) bool {
	return slices.ContainsFunc(columnDefs, func(d colDef) bool { return !d.NoSort && d.Sort == k && d.in(kind) })
}

// folderColumnIDs are the IDs of the columns folders can show.
func folderColumnIDs() []string {
	return slices.DeleteFunc(columnIDs(), func(id string) bool { return !columnIn(id, app.KindNone) })
}

// folderSortNames are the sort names usable in folders.
func folderSortNames() []string {
	var ns []string
	for k, n := range sortNames {
		if sortIn(app.SortKey(k), app.KindNone) {
			ns = append(ns, n)
		}
	}
	return ns
}
