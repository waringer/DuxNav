package ui

import (
	"slices"
	"strings"

	"github.com/waringer/DuxNav/internal/i18n"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// menuDoc is what the panel of a settings page edits: the menu trees of a
// file (toolbars.json). The panel (toolPanel) keeps the rows, cursor,
// filter, drag and draft place; the document knows its entries and their
// rules. Rows address entries as in toolbars.json: bar is the top entry
// (a toolbar), button an entry in it, item the path in its menu.
type menuDoc interface {
	title() i18n.Msg // of the page: dialogs, and commands in English ("Toolbars")
	file() string    // the file, for the notes ("Fix it in …")
	locked() error   // why nothing can be edited (the file cannot be read); nil if it can
	columns() []int  // the columns of the table (toolCol*), in their order
	rows() []toolRow
	hint() string // what is wrong with the file, "" if nothing
	note() string // that comments are lost by a change, "" if none
	path() string // shown in the title row

	removeAt(r toolRow, apply bool) error
	move(r toolRow, down, apply bool) (toolRow, error)
	moveTo(from, to toolRow, apply bool) (toolRow, error)
	children(r toolRow) int // the entries that go with r
	tops() int              // the number of top entries
	topOK(bar int) bool     // top entry bar exists and can be read

	// newKinds returns the kinds of entries the menu "New" offers
	// (toolNew*); the first goes wherever any can.
	newKinds() []int
	newPlace(cur toolRow, ok bool, kind int) (toolRow, error)
	// endPlace is newPlace for the end of the entries (a click on the
	// free area of the list).
	endPlace(kind int) (toolRow, error)
	insertAt(at toolRow, kind int)
	draft() *toolRow
	setDraft(d *toolRow)
	dropDraft()
	// draftErr returns why the draft cannot be used yet, nil if it can,
	// and the path of the item it is about relative to the draft.
	draftErr() ([]int, error)
	// acceptDraft makes the draft, good as a whole, an entry like any.
	acceptDraft()
	// addAt adds b at to (a place as moveTo takes it); with apply false it
	// only reports whether it can. It returns the new place.
	addAt(b toolButton, to toolRow, apply bool) (toolRow, error)
	// takeNotice returns, once, what the last change made with moveTo
	// should tell beyond its effect (nil if nothing), for the status row.
	takeNotice() error

	// fieldNames returns the fields of row r; none for one that cannot be
	// edited (a separator, an entry that cannot be read).
	fieldNames(r toolRow) []string
	fieldValue(r toolRow, name string) string
	// setField applies text to field name of the entry at r, without
	// saving; why it cannot (the text stays in the field) if so.
	setField(r toolRow, name, text string) error

	// changed shows and saves the entries after a change; the panel shows
	// the rows anew.
	changed()
	// rowMenu adds the items of the document's own to the menu of the
	// cursor row (after Move and Remove).
	rowMenu(b *menuBuilder)
	// newMenu adds the items of the document's own to the menu "New"
	// (with end that of the free area of the list).
	newMenu(b *menuBuilder, end bool)
	// freeMenu adds the items of the document's own to the menu of the
	// free area of the list (after New).
	freeMenu(b *menuBuilder)
}

// errDocOutside is the note for an entry outside what the panel edits.
func errDocOutside(d menuDoc) toolNote { return fixIn(d.file()) }

// errDocReadOnly is the note while the file of the document cannot be read.
func errDocReadOnly(d menuDoc) toolNote { return readOnly(d.file()) }

// toolbarsDoc is toolbars.json as the panel "Toolbars" edits it.
type toolbarsDoc struct{ u *Window }

func (d toolbarsDoc) st() *toolbarsState { return &d.u.toolbarsState }

func (d toolbarsDoc) title() i18n.Msg { return "Toolbars" }
func (d toolbarsDoc) file() string    { return toolbarsFile }
func (d toolbarsDoc) hint() string    { return d.u.toolPanelHint() }
func (d toolbarsDoc) note() string    { return d.u.toolPanelNote() }
func (d toolbarsDoc) path() string    { return d.u.toolPanelPath() }

func (d toolbarsDoc) locked() error {
	if d.st().readErr != nil {
		return errDocReadOnly(d)
	}
	return nil
}

func (d toolbarsDoc) columns() []int {
	return []int{toolColName, toolColKind, toolColCommand, toolColIcon}
}

// rows returns the rows of the toolbars as they are now, with their icons.
func (d toolbarsDoc) rows() []toolRow {
	rows := toolRows(d.st(), defaultToolbars())
	for i := range rows {
		if r := &rows[i]; r.def.Icon != "" {
			r.icon = d.u.toolIcon(r.def.Icon)
		}
	}
	return rows
}

func (d toolbarsDoc) removeAt(r toolRow, apply bool) error { return d.st().removeAt(r, apply) }
func (d toolbarsDoc) move(r toolRow, down, apply bool) (toolRow, error) {
	return d.st().move(r, down, apply)
}
func (d toolbarsDoc) moveTo(from, to toolRow, apply bool) (toolRow, error) {
	return d.st().moveTo(from, to, apply)
}
func (d toolbarsDoc) children(r toolRow) int { return d.st().toolChildren(r) }
func (d toolbarsDoc) tops() int              { return len(d.st().bars) }
func (d toolbarsDoc) topOK(bar int) bool {
	return bar >= 0 && bar < len(d.st().bars) && d.st().bars[bar].err == nil
}

func (d toolbarsDoc) newKinds() []int {
	return []int{toolNewToolbar, toolNewButton, toolNewMenu, toolNewSeparator, toolNewItem, toolNewSubmenu}
}

func (d toolbarsDoc) newPlace(cur toolRow, ok bool, kind int) (toolRow, error) {
	return d.st().newPlace(cur, ok, kind)
}
func (d toolbarsDoc) endPlace(kind int) (toolRow, error) {
	return d.st().endPlace(kind)
}
func (d toolbarsDoc) insertAt(at toolRow, kind int) { d.st().insertAt(at, kind) }
func (d toolbarsDoc) draft() *toolRow               { return d.st().draft }
func (d toolbarsDoc) setDraft(r *toolRow)           { d.st().draft = r }
func (d toolbarsDoc) dropDraft()                    { d.st().dropDraft() }
func (d toolbarsDoc) draftErr() ([]int, error)      { return d.st().draftErr() }
func (d toolbarsDoc) changed()                      { d.u.toolbarsChanged() }

// acceptDraft ends the draft: its button is checked as it is now.
func (d toolbarsDoc) acceptDraft() {
	st := d.st()
	dr := st.draft
	st.draft = nil
	if dr != nil && dr.button >= 0 {
		bs := &st.bars[dr.bar].buttons[dr.button]
		bs.err = checkToolButton(bs.def)
	}
}

func (d toolbarsDoc) addAt(b toolButton, to toolRow, apply bool) (toolRow, error) {
	return d.st().addAt(b, to, apply)
}

func (d toolbarsDoc) takeNotice() error { return nil }

// fieldNames returns the fields of r; a new menu (the draft) comes with
// those of its first item.
func (d toolbarsDoc) fieldNames(r toolRow) []string {
	names := toolFieldNames(r)
	if dr := d.st().draft; len(names) > 0 && dr != nil && r.samePlace(*dr) && r.def.Menu != nil {
		names = append(slices.Clone(names), toolFieldItemText, toolFieldItemCommand)
	}
	return names
}

func (d toolbarsDoc) fieldValue(r toolRow, name string) string { return d.st().fieldValue(r, name) }

// setField applies a field of a toolbar or an entry: a text that cannot be
// used, or that would make a good button bad, is refused. A draft is
// checked as a whole when it is left.
func (d toolbarsDoc) setField(r toolRow, name, text string) error {
	st := d.st()
	if name == toolFieldName {
		st.bars[r.bar].name = strings.TrimSpace(text)
		return nil
	}
	bs := &st.bars[r.bar].buttons[r.button]
	nb := cloneButton(bs.def)
	err := setButtonField(&nb, r.item, name, text)
	// A good button stays good; a bad one may stay bad while it is fixed.
	draft := st.draft != nil
	if be := checkToolButton(nb); err == nil && bs.err == nil && be != nil && !draft {
		err = be
	}
	if err != nil {
		return err
	}
	bs.def = nb
	if !draft {
		bs.err = checkToolButton(nb)
	}
	return nil
}

// setButtonField applies text to field name of the item at path of b (b
// itself for none); why the text cannot be used if so, b changed all the
// same. The rules of the whole are the caller's.
func setButtonField(b *toolButton, path []int, name, text string) error {
	name, item := toolFieldPath(name)
	path = append(slices.Clone(path), item...)
	it := itemAt(b, path)
	v := strings.TrimSpace(text)
	var err error
	switch name {
	case toolFieldText:
		if len(path) > 0 && v == "" {
			err = i18n.Errorf("a menu item needs a text")
		}
		it.Text = v
	case toolFieldIcon:
		err = checkIcon(v)
		it.Icon = v
	case toolFieldTip:
		it.Tip = v
	case toolFieldCommand:
		it.Command = commandLines(text)
		if it.Command != nil {
			err = checkLines(it.Command)
		}
	}
	return err
}

// rowMenu adds Shown and the layout of the toolbar of the cursor row.
func (d toolbarsDoc) rowMenu(b *menuBuilder) {
	u := d.u
	bar, err := u.toolCursorBar("SHOW")
	u.pageItem(b, dwidget.MenuItem{Label: i18n.T("Shown"), Checked: err == nil && !u.toolbarsState.bars[bar].hidden},
		u.keys.menus, "Toolbars SHOW")
	u.toolbarLayoutMenu(b, bar, err != nil, func(b *menuBuilder, it dwidget.MenuItem, arg string, _ func(tb *toolbarState)) {
		u.pageItem(b, it, u.keys.menus, "Toolbars "+arg)
	})
	u.toolResetMenu(b, true)
}

// newMenu adds "Default toolbar" with the default toolbars.
func (d toolbarsDoc) newMenu(b *menuBuilder, end bool) { d.u.toolRestoreMenu(b, end) }

// freeMenu adds "Reset all toolbars…".
func (d toolbarsDoc) freeMenu(b *menuBuilder) { d.u.toolResetMenu(b, false) }
