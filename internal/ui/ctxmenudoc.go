package ui

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ctxMenuDoc is contextmenu.json as the page "Context menu" shows it: its
// entries are the buttons of one top entry (bar 0) that has no row.
type ctxMenuDoc struct{ u *Window }

func (d ctxMenuDoc) st() *ctxMenuState { return &d.u.ctxMenuState }

func (d ctxMenuDoc) title() string { return "Context menu" }
func (d ctxMenuDoc) file() string  { return contextMenuFile }

func (d ctxMenuDoc) locked() error {
	if d.st().readErr != nil {
		return errDocReadOnly(d)
	}
	return nil
}

func (d ctxMenuDoc) columns() []int {
	return []int{toolColName, toolColKind, toolColFor, toolColCommand, toolColIcon}
}

// rows returns the rows of the entries as they are now, with their icons.
func (d ctxMenuDoc) rows() []toolRow {
	rows := ctxRows(d.st())
	for i := range rows {
		if r := &rows[i]; r.def.Icon != "" {
			r.icon = d.u.toolIcon(r.def.Icon)
		}
	}
	return rows
}

// ctxRows returns the rows of the context menu entries of st: first the
// unknown fields of the file, then the entries, those left out too, each
// at its place in the file (button).
func ctxRows(st *ctxMenuState) []toolRow {
	var rows []toolRow
	for _, k := range slices.Sorted(maps.Keys(st.rawOther)) {
		err := fmt.Errorf(`unknown field "%s"`, k)
		rows = append(rows, toolRow{parent: -1, kind: toolKindError, name: err.Error(), raw: st.rawOther[k], err: err, bar: -1, button: -1})
	}
	for i, e := range st.entries {
		r := toolRow{parent: -1, kind: itemKind(e.def.toolButton), def: e.def.toolButton, err: e.err, button: i}
		if e.err != nil {
			r.kind = toolKindError
		}
		if !e.decoded {
			r.raw = e.raw
			rows = append(rows, r)
			continue
		}
		if !e.def.Separator {
			r.forText = ctxForText(e.def)
		}
		rows = append(rows, r)
		var mark []int
		if e.err != nil {
			mark = errPath(e.err)
		}
		rows = menuItemRows(rows, e.def.Menu, 1, len(rows)-1, r, mark, e.err)
	}
	return rows
}

// ctxForText returns what entry e is for, as the column For shows it:
// "Files" (no match), the patterns of match, "folders" added for Folders;
// "Nothing" if it is for none.
func ctxForText(e ctxMenuEntry) string {
	var parts []string
	switch {
	case e.Match == nil:
		parts = append(parts, "Files")
	case len(*e.Match) > 0:
		ps := make([]string, len(*e.Match))
		for i, s := range *e.Match {
			ps[i] = quotePattern(s)
		}
		parts = append(parts, strings.Join(ps, " "))
	}
	switch {
	case e.Folders && len(parts) == 0:
		return "Folders"
	case e.Folders:
		parts = append(parts, "folders")
	case len(parts) == 0:
		return "Nothing"
	}
	return strings.Join(parts, ", ")
}

// quotePattern returns pattern s as one word: in quotes, with " doubled,
// if it is empty or has a space, a comma or a quote.
func quotePattern(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\",") {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// hint returns the line above the table: what is wrong with the file, ""
// if nothing.
func (d ctxMenuDoc) hint() string {
	st := d.st()
	if st.readErr != nil {
		if len(st.entries) > 0 {
			return fmt.Sprintf("%s cannot be read: %v. The own entries stay as they were.", contextMenuFile, st.readErr)
		}
		return fmt.Sprintf("%s cannot be read: %v. No own entries are shown.", contextMenuFile, st.readErr)
	}
	n := len(st.rawOther)
	for _, e := range st.entries {
		if e.err != nil {
			n++
		}
	}
	switch n {
	case 0:
		return ""
	case 1:
		return "1 entry is left out because of an error (Kind Error)."
	}
	return fmt.Sprintf("%d entries are left out because of errors (Kind Error).", n)
}

// note returns the grey line above the table: that comments are lost by a
// change; "" if there are none.
func (d ctxMenuDoc) note() string {
	if st := d.st(); st.exists && !st.plain && st.readErr == nil {
		return contextMenuFile + " has comments or trailing commas; they are lost when something is changed here."
	}
	return ""
}

// path returns the path shown in the title row.
func (d ctxMenuDoc) path() string {
	st := d.st()
	switch {
	case st.path == "":
		return contextMenuFile
	case !st.exists:
		return st.path + " (not created yet)"
	}
	return st.path
}

// entry returns the entry of r, nil for a row that is none (an unknown
// field of the file).
func (d ctxMenuDoc) entry(r toolRow) *ctxEntryState {
	es := d.st().entries
	if r.button < 0 || r.button >= len(es) {
		return nil
	}
	return &es[r.button]
}

// removeAt removes the entry at r with all below it; with apply false it
// only reports whether it can. The last item of a submenu cannot go, nor
// can a good entry become bad.
func (d ctxMenuDoc) removeAt(r toolRow, apply bool) error {
	if err := d.locked(); err != nil {
		return err
	}
	es := d.entry(r)
	switch {
	case es == nil:
		return errDocOutside(d)
	case len(r.item) == 0:
		if apply {
			st := d.st()
			st.entries = slices.Delete(st.entries, r.button, r.button+1)
		}
		return nil
	}
	ne := cloneCtxEntry(es.def)
	if err := removeItem(&ne.toolButton, r.item, es.err != nil); err != nil {
		return err
	}
	ce := checkCtxMenuEntry(&ne)
	if es.err == nil && ce != nil {
		return ce
	}
	if apply {
		es.def, es.err = ne, ce
	}
	return nil
}

// move moves the entry at r before its previous sibling (after its next
// one if down); with apply false it only reports whether it can. An item
// stays in its menu. It returns the new place.
func (d ctxMenuDoc) move(r toolRow, down, apply bool) (toolRow, error) {
	if err := d.locked(); err != nil {
		return r, err
	}
	es := d.entry(r)
	if es == nil {
		return r, errDocOutside(d)
	}
	to := r
	if len(r.item) == 0 {
		all := d.st().entries
		k, edge := r.button-1, errToolTop
		if down {
			k, edge = r.button+1, errToolBottom
		}
		if k < 0 || k >= len(all) {
			return r, edge
		}
		to.button = k
		if apply {
			all[r.button], all[k] = all[k], all[r.button]
		}
		return to, nil
	}
	ne := cloneCtxEntry(es.def)
	item, err := moveItem(&ne.toolButton, r.item, down)
	if err != nil {
		return r, err
	}
	to.item = item
	if apply {
		es.def, es.err = ne, checkCtxMenuEntry(&ne)
	}
	return to, nil
}

// moveTo moves the entry at from to place to, given as where it is
// inserted before the move; with apply false it only reports whether it
// can. An entry that goes into a submenu loses its filter (with a notice,
// takeNotice, if it had one of its own); an item that comes to the top is
// for every file. An entry that cannot be read stays at the top. A good
// entry stays good, at both ends. It returns the new place.
func (d ctxMenuDoc) moveTo(from, to toolRow, apply bool) (toolRow, error) {
	if err := d.locked(); err != nil {
		return from, err
	}
	st := d.st()
	src := d.entry(from)
	switch {
	case src == nil || from.bar != 0 || to.bar != 0 || to.button < 0:
		return from, errDocOutside(d)
	case len(from.item) > 0 && (!src.decoded || !validInsert(src.def.toolButton, from.item, false)):
		return from, errDocOutside(d)
	case to.button == from.button && len(to.item) > len(from.item) && slices.Equal(to.item[:len(from.item)], from.item):
		return from, errToolIntoItself
	}
	to = toolRow{bar: 0, button: to.button, item: slices.Clone(to.item)}
	es := slices.Clone(st.entries)
	// Take the entry out.
	var moved ctxEntryState
	var srcErr error // of the entry the item comes from, before
	if len(from.item) == 0 {
		moved = es[from.button]
		es = slices.Delete(es, from.button, from.button+1)
		if to.button > from.button {
			to.button--
		}
	} else {
		s := &es[from.button]
		srcErr = s.err
		ne := cloneCtxEntry(s.def)
		it := cloneButton(*itemAt(&ne.toolButton, from.item))
		if err := removeItem(&ne.toolButton, from.item, srcErr != nil); err != nil {
			if err == errToolLastItem {
				err = errToolLastMove
			}
			return from, err
		}
		ce := checkCtxMenuEntry(&ne)
		if srcErr == nil && ce != nil {
			return from, ce
		}
		s.def, s.err = ne, ce
		moved = ctxEntryState{def: ctxMenuEntry{toolButton: it}, decoded: true}
		moved.err = checkCtxMenuEntry(&moved.def)
		m := len(from.item) - 1
		if to.button == from.button && len(to.item) > m &&
			slices.Equal(to.item[:m], from.item[:m]) && to.item[m] > from.item[m] {
			to.item[m]--
		}
	}
	// Put it in.
	notice := ""
	if len(to.item) == 0 {
		if to.button > len(es) {
			return from, errDocOutside(d)
		}
		if len(from.item) > 0 && srcErr == nil && moved.err != nil {
			return from, moved.err
		}
		es = slices.Insert(es, to.button, moved)
	} else {
		if to.button >= len(es) {
			return from, errDocOutside(d)
		}
		dst := &es[to.button]
		if !moved.decoded || !dst.decoded || !validInsert(dst.def.toolButton, to.item, true) {
			return from, errDocOutside(d)
		}
		before := dst.err
		if len(from.item) > 0 && to.button == from.button {
			before = srcErr
		}
		ne := cloneCtxEntry(dst.def)
		n := len(to.item) - 1
		parent := itemAt(&ne.toolButton, to.item[:n])
		if parent.Separator {
			return from, errToolNeedButton
		}
		parent.Menu = slices.Insert(parent.Menu, to.item[n], cloneButton(moved.def.toolButton))
		ce := checkCtxMenuEntry(&ne)
		if before == nil && ce != nil {
			return from, ce
		}
		dst.def, dst.err = ne, ce
		if len(from.item) == 0 && (moved.def.Match != nil || moved.def.Folders) {
			notice = fmt.Sprintf(`The filter of "%s" was dropped.`, moved.def.Text)
		}
	}
	if apply {
		st.entries, st.notice = es, notice
	}
	return to, nil
}

// addAt adds b at to (as moveTo takes it) by the rules of moveTo, at the
// top for every file; with apply false it only reports whether it can. It
// returns the new place.
func (d ctxMenuDoc) addAt(b toolButton, to toolRow, apply bool) (toolRow, error) {
	if err := d.locked(); err != nil {
		return to, err
	}
	e := ctxMenuEntry{toolButton: cloneButton(b)}
	if err := checkCtxMenuEntry(&e); err != nil {
		return to, err
	}
	// From behind the others: no place moves.
	st := d.st()
	saved := st.entries
	n := len(saved)
	st.entries = append(slices.Clone(saved), ctxEntryState{def: e, decoded: true})
	at, err := d.moveTo(toolRow{button: n}, to, true)
	if err != nil || !apply {
		st.entries = saved
	}
	st.notice = ""
	return at, err
}

// takeNotice returns what the last change should tell beyond its effect,
// once; "" if nothing.
func (d ctxMenuDoc) takeNotice() string {
	st := d.st()
	n := st.notice
	st.notice = ""
	return n
}

// children returns the number of the items in the menu of r, of the
// entries for none (button < 0).
func (d ctxMenuDoc) children(r toolRow) int {
	es := d.st().entries
	if r.button < 0 {
		return len(es)
	}
	if r.button >= len(es) {
		return 0
	}
	return len(itemAt(&es[r.button].def.toolButton, r.item).Menu)
}

func (d ctxMenuDoc) tops() int { return 1 }
func (d ctxMenuDoc) topOK(bar int) bool {
	return bar == 0 && d.st().readErr == nil
}

// newKinds: every entry is a menu item, at the top too.
func (d ctxMenuDoc) newKinds() []int {
	return []int{toolNewItem, toolNewSubmenu, toolNewSeparator}
}

// newPlace returns where a new entry goes for the cursor row cur (ok false
// for none): the first item of a submenu, else after cur at its level; at
// the start without a cursor or on an unknown field of the file. Any kind
// goes anywhere.
func (d ctxMenuDoc) newPlace(cur toolRow, ok bool, _ int) (toolRow, error) {
	if err := d.locked(); err != nil {
		return cur, err
	}
	var at toolRow
	es := d.entry(cur)
	if !ok || es == nil {
		return at, nil
	}
	at.button = cur.button
	b := es.def.toolButton
	switch {
	case es.decoded && itemAt(&b, cur.item).Menu != nil: // a submenu: its first item
		at.item = append(slices.Clone(cur.item), 0)
	case len(cur.item) == 0:
		at.button++
	default:
		at.item = slices.Clone(cur.item)
		at.item[len(at.item)-1]++
	}
	return at, nil
}

// endPlace: after the last entry of the top level, any kind.
func (d ctxMenuDoc) endPlace(int) (toolRow, error) {
	if err := d.locked(); err != nil {
		return toolRow{}, err
	}
	return toolRow{button: len(d.st().entries)}, nil
}

// insertAt adds a new entry of kind at at (newPlace). An entry stays as
// good or bad as it was: the new one is a draft, or a separator.
func (d ctxMenuDoc) insertAt(at toolRow, kind int) {
	st := d.st()
	if len(at.item) == 0 {
		e := ctxEntryState{def: ctxMenuEntry{toolButton: newEntry(kind)}, decoded: true}
		st.entries = slices.Insert(st.entries, at.button, e)
		return
	}
	es := &st.entries[at.button]
	ne := cloneCtxEntry(es.def)
	n := len(at.item) - 1
	parent := itemAt(&ne.toolButton, at.item[:n])
	parent.Menu = slices.Insert(parent.Menu, at.item[n], newEntry(kind))
	es.def = ne
}

func (d ctxMenuDoc) draft() *toolRow     { return d.st().draft }
func (d ctxMenuDoc) setDraft(r *toolRow) { d.st().draft = r }

// dropDraft removes the draft; the entries are as before it was added.
func (d ctxMenuDoc) dropDraft() {
	st := d.st()
	dr := st.draft
	if dr == nil {
		return
	}
	st.draft = nil
	if len(dr.item) == 0 {
		st.entries = slices.Delete(st.entries, dr.button, dr.button+1)
		return
	}
	es := &st.entries[dr.button]
	ne := cloneCtxEntry(es.def)
	n := len(dr.item) - 1
	parent := itemAt(&ne.toolButton, dr.item[:n])
	parent.Menu = slices.Delete(parent.Menu, dr.item[n], dr.item[n]+1)
	es.def = ne
}

// draftErr returns why the draft cannot be used yet, nil if it can, and
// the path of the item it is about relative to the draft. A new item of a
// bad entry only needs to be good itself.
func (d ctxMenuDoc) draftErr() ([]int, error) {
	st := d.st()
	dr := st.draft
	if dr == nil {
		return nil, nil
	}
	es := st.entries[dr.button]
	ne := cloneCtxEntry(es.def)
	if len(dr.item) == 0 || es.err == nil {
		err := checkCtxMenuEntry(&ne)
		p := errPath(err)
		if len(p) < len(dr.item) || !slices.Equal(p[:len(dr.item)], dr.item) {
			return nil, err // about another item: cannot be, but say it
		}
		return p[len(dr.item):], err
	}
	err := checkMenu([]toolButton{*itemAt(&ne.toolButton, dr.item)})
	var rel []int
	if p := errPath(err); len(p) > 0 {
		rel = p[1:]
	}
	return rel, err
}

// acceptDraft ends the draft: its entry is checked as it is now.
func (d ctxMenuDoc) acceptDraft() {
	st := d.st()
	dr := st.draft
	st.draft = nil
	if dr != nil {
		es := &st.entries[dr.button]
		ne := cloneCtxEntry(es.def)
		es.err = checkCtxMenuEntry(&ne)
		es.def = ne
	}
}

// fieldNames returns the fields of r: every entry is a menu item, at the
// top too (a submenu has no command); none for a separator and an entry
// that cannot be read. An entry at the top has its filter too.
func (d ctxMenuDoc) fieldNames(r toolRow) []string {
	var names []string
	switch {
	case r.button < 0 || r.raw != nil || r.def.Separator:
		return nil
	case r.def.Menu != nil:
		names = []string{toolFieldText, toolFieldIcon}
	default:
		names = []string{toolFieldText, toolFieldIcon, toolFieldTip, toolFieldCommand}
	}
	if dr := d.st().draft; dr != nil && r.samePlace(*dr) && r.def.Menu != nil {
		// A new submenu comes with its first item.
		names = append(names, toolFieldItemText, toolFieldItemCommand)
	}
	if len(r.item) == 0 {
		names = append(names, toolFieldFiles, toolFieldPatterns, toolFieldFolders)
	}
	return names
}

func (d ctxMenuDoc) fieldValue(r toolRow, name string) string {
	e := &d.st().entries[r.button].def
	switch name {
	case toolFieldFiles:
		return checkValue(e.Match == nil || len(*e.Match) > 0)
	case toolFieldPatterns:
		if e.Match == nil {
			return ""
		}
		ps := make([]string, len(*e.Match))
		for i, s := range *e.Match {
			ps[i] = quotePattern(s)
		}
		return strings.Join(ps, " ")
	case toolFieldFolders:
		return checkValue(e.Folders)
	}
	return buttonFieldValue(&e.toolButton, r.item, name)
}

// errPatternsOff is why the patterns of an entry for no file cannot be set.
const errPatternsOff = toolNote("Patterns apply while Files is on.")

// setFilterField applies field name of the filter of e, a copy; false if
// it is no field of the filter.
func setFilterField(e *ctxMenuEntry, name, text string) (bool, error) {
	switch name {
	case toolFieldFiles:
		switch {
		case text != checkOn:
			e.Match = &[]string{}
		case e.Match != nil && len(*e.Match) == 0:
			e.Match = nil // the patterns follow (field Patterns)
		}
	case toolFieldPatterns:
		if e.Match != nil && len(*e.Match) == 0 {
			return true, errPatternsOff
		}
		ps, err := splitPatterns(text)
		if err != nil {
			return true, err
		}
		e.Match = nil
		if len(ps) > 0 {
			e.Match = &ps
		}
	case toolFieldFolders:
		e.Folders = text == checkOn
	default:
		return false, nil
	}
	return true, nil
}

// splitPatterns returns the patterns of s, as quotePattern writes them:
// separated by spaces, in quotes with " doubled if need be.
func splitPatterns(s string) ([]string, error) {
	var ps []string
	i := 0
	for {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			return ps, nil
		}
		var b strings.Builder
		quoted := false
		for ; i < len(s) && (quoted || (s[i] != ' ' && s[i] != '\t')); i++ {
			switch {
			case s[i] != '"':
				b.WriteByte(s[i])
			case quoted && i+1 < len(s) && s[i+1] == '"':
				b.WriteByte('"')
				i++
			default:
				quoted = !quoted
			}
		}
		if quoted {
			return nil, errors.New("unclosed quote")
		}
		ps = append(ps, b.String())
	}
}

// setField applies a field of an entry: a text that cannot be used, or
// that would make a good entry bad, is refused; a bad entry may stay bad
// while it is fixed, and is used once it is good.
func (d ctxMenuDoc) setField(r toolRow, name, text string) error {
	if err := d.locked(); err != nil {
		return err
	}
	es := &d.st().entries[r.button]
	ne := cloneCtxEntry(es.def)
	ok, err := setFilterField(&ne, name, text)
	if !ok {
		err = setButtonField(&ne.toolButton, r.item, name, text)
	}
	// A draft is checked as a whole when it is left.
	draft := d.st().draft != nil
	ce := checkCtxMenuEntry(&ne)
	if err == nil && es.err == nil && ce != nil && !draft {
		err = ce
	}
	if err != nil {
		return err
	}
	es.def = ne
	if !draft {
		es.err = ce
	}
	return nil
}

// cloneCtxEntry returns a copy of e that shares nothing with it; its
// patterns are parsed anew (checkCtxMenuEntry).
func cloneCtxEntry(e ctxMenuEntry) ctxMenuEntry {
	e.toolButton = cloneButton(e.toolButton)
	if e.Match != nil {
		m := slices.Clone(*e.Match)
		e.Match = &m
	}
	e.pats = nil
	return e
}

// changed applies and saves the entries; a contextmenu.json reloaded
// meanwhile is replaced (takePendingCtxMenu).
func (d ctxMenuDoc) changed() {
	u := d.u
	if d.st().draft != nil { // only the rows: the menus and the file go without it
		u.ctxPanel.setRows(u.ctxPanel.loadRows())
		return
	}
	u.takePendingCtxMenu()
	u.ctxMenuChanged()
	u.ctxPanel.setRows(u.ctxPanel.loadRows())
}

func (d ctxMenuDoc) rowMenu(*menuBuilder) {}

func (d ctxMenuDoc) newMenu(*menuBuilder, bool) {}

func (d ctxMenuDoc) freeMenu(*menuBuilder) {}
