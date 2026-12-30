package ui

import (
	"image"
	"strings"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/i18n"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// rowEdit is a row being edited (F2): a draft of area, key and command
// line, one cell at a time. The key and the command line use the rename
// editor of the table; the area is a choice cell the panel handles.
type rowEdit struct {
	on      bool
	idx     int    // the row in shown
	row     keyRow // the row as it was; keySrcNew for a key being added
	sec     string // the drafts
	target  string // section "mouse": the target
	key     string
	line    string
	cell    int    // keyColArea, keyColKey or keyColCommand
	confirm string // a key in use ("sec key") that the next commit replaces
}

// startCapture records a key (or a click on page Mouse) for p.target:
// to add one, or to move the target row there.
func (u *Window) startCapture(adding bool) {
	p := &u.keyPanel
	p.mode, p.adding, p.capErr = keyCapture, adding, ""
	p.clickWait = false
	u.invalidate()
}

// targetMenu opens the choice of a click target at pos, sel highlighted
// (and checked with check); chosen gets the one picked.
func (u *Window) targetMenu(pos image.Point, sel string, check bool, chosen func(t mouseTarget)) {
	var b menuBuilder
	for i, t := range mouseTargets {
		if t.name == sel {
			b.pre = i + 1
		}
		b.add(dwidget.MenuItem{Label: i18n.T(t.label), Checked: check && t.name == sel}, func(layout.Context) { chosen(t) })
	}
	u.openMenu(&b, pos)
}

// keyRecorded handles a key while one is recorded (keyCapture,
// keyConflict).
func (u *Window) keyRecorded(gtx layout.Context, e key.Event) {
	p := &u.keyPanel
	switch e.Name {
	case key.NameCtrl, key.NameShift, key.NameAlt, key.NameSuper, key.NameCommand:
		return // a modifier alone: wait for the key
	case key.NameEscape:
		p.mode, p.clickWait = keyView, false
		return
	}
	if p.mode == keyConflict && (e.Name == key.NameReturn || e.Name == key.NameEnter) && e.Modifiers == 0 {
		u.keyChosen(gtx, p.cand)
		return
	}
	if p.page == pageMouse {
		p.capErr = i18n.T("Keys do not count here: click into the field")
		return
	}
	n := keyCombo{e.Name, e.Modifiers}
	if e.Modifiers&key.ModSuper != 0 {
		p.capErr = i18n.T("the Windows key cannot be bound")
		p.mode = keyCapture
		return
	}
	if err := keyAllowed(n, p.target.sec); err != nil {
		p.capErr = comboShown(n) + " " + i18n.ErrText(err)
		p.mode = keyCapture
		return
	}
	if !p.adding && comboLabel(n) == comboLabel(p.target.combo) {
		p.mode = keyView // the same key: nothing changes
		return
	}
	p.capErr = ""
	if line, ok := boundElsewhere(*u.keys.section(p.target.sec), n, p.target.combo); ok {
		p.mode, p.cand, p.candLine = keyConflict, n, line
		return
	}
	u.keyChosen(gtx, n)
}

// The clicks on the field of the click recorder, by button.
var recordedButtons = []struct {
	b     pointer.Buttons
	click string
}{
	{pointer.ButtonSecondary, "RightClick"}, {pointer.ButtonTertiary, "MiddleClick"},
	{pointer.ButtonQuaternary, "Button4"}, {pointer.ButtonQuinary, "Button5"},
}

// clickEvents handles the presses on the field of the click recorder: a
// primary click waits for a second one, the others count at once.
func (u *Window) clickEvents(gtx layout.Context) {
	p := &u.keyPanel
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &p.clickTag, Kinds: pointer.Press})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok || p.mode == keyView || p.page != pageMouse {
			continue
		}
		mods := pe.Modifiers &^ key.ModSuper
		if pe.Buttons.Contain(pointer.ButtonPrimary) {
			if p.clickWait && pe.Time-p.clickAt < dwidget.DoubleClickTime {
				p.clickWait = false
				u.clickRecorded(gtx, "DoubleClick", mods)
				continue
			}
			p.clickWait, p.clickAt, p.clickMods, p.clickWoken = true, pe.Time, mods, false
			p.clickDue = gtx.Now.Add(dwidget.DoubleClickTime)
			p.capErr = ""
			continue
		}
		for _, rb := range recordedButtons {
			if pe.Buttons.Contain(rb.b) {
				p.clickWait = false
				u.clickRecorded(gtx, rb.click, mods)
				break
			}
		}
	}
	if !p.clickWait {
		return
	}
	if !gtx.Now.Before(p.clickDue) {
		p.clickWait = false
		u.clickRecorded(gtx, "Click", p.clickMods)
	} else if !p.clickWoken {
		p.clickWoken = true
		u.wakeAfter(p.clickDue.Sub(gtx.Now))
	}
}

// clickRecorded takes a recorded click on the target: as keyRecorded a
// key.
func (u *Window) clickRecorded(gtx layout.Context, click string, mods key.Modifiers) {
	p := &u.keyPanel
	n := keyCombo{gesture(p.target.target, click), mods}
	if err := gestureAllowed(n.name); err != nil {
		p.capErr = shownMods(mods) + i18n.ErrText(err) // "Ctrl+Click on Tab…"
		p.mode = keyCapture
		return
	}
	if !p.adding && comboLabel(n) == comboLabel(p.target.combo) {
		p.mode = keyView // the same click: nothing changes
		return
	}
	p.capErr = ""
	if line, ok := boundElsewhere(u.keys.mouse, n, p.target.combo); ok {
		p.mode, p.cand, p.candLine = keyConflict, n, line
		return
	}
	u.keyChosen(gtx, n)
}

// keyChosen takes the recorded key n: the target row moves there, or a
// key is added and its command line asked for.
func (u *Window) keyChosen(gtx layout.Context, n keyCombo) {
	p := &u.keyPanel
	p.mode = keyView
	r := p.target
	if p.adding {
		area, label := rowLabels(r.sec, n)
		nr := keyRow{area: area, sec: r.sec, target: r.target, combo: n, key: label, source: keySrcNew}
		p.rows = append(p.rows, nr)
		p.shown = append([]int{len(p.rows) - 1}, p.shown...)
		p.setCursor(0)
		u.startRowEdit(gtx, nr, keyColCommand)
		return
	}
	u.editKeys(r.sec, comboLabel(n), func() {
		e := u.entriesOf(r.sec)
		line := &r.line
		switch r.source {
		case keySrcError:
			line = e[r.entry]
			delete(e, r.entry)
		case keySrcDefault, keySrcFile:
			freeKey(e, sectionDefaults(r.sec), r.combo) // the old key is free
		}
		bindKey(e, sectionDefaults(r.sec), n, line)
	})
}

// startRowEdit edits r, the row at the cursor, starting in cell.
func (u *Window) startRowEdit(gtx layout.Context, r keyRow, cell int) {
	p := &u.keyPanel
	p.edit = rowEdit{on: true, idx: p.cursor, row: r, sec: r.sec, target: r.target, key: r.key, line: r.line}
	p.cmdSug.reset()                // list the folders again
	u.openCell(gtx, cell, caretAll) // as for renaming
}

// Where openCell puts the caret of a text cell.
const (
	caretAll   = iota // all of the text selected
	caretStart        // at the start, nothing selected
	caretEnd          // at the end, nothing selected
)

// text returns the draft of a text cell.
func (ed *rowEdit) text(cell int) string {
	if cell == keyColKey {
		return ed.key
	}
	return ed.line
}

// storeCell keeps the text of the editor as the draft of its cell.
func (u *Window) storeCell(s string) {
	ed := &u.keyPanel.edit
	switch ed.cell {
	case keyColKey:
		ed.key = s
	case keyColCommand:
		ed.line = s
	}
}

// openCell edits cell of the row being edited: the area cell, or the
// editor with the caret as caret (caretAll, caretStart, caretEnd) says.
func (u *Window) openCell(gtx layout.Context, cell, caret int) {
	p := &u.keyPanel
	cell = min(cell, keyColCommand)
	p.edit.cell = cell
	if cell == keyColArea {
		p.list.StopRename()
		gtx.Execute(key.FocusCmd{Tag: p.list.Tag()})
		return
	}
	s := p.edit.text(cell)
	n := utf8.RuneCountInString(s)
	p.list.EditCol = cell
	p.list.StartRename(p.edit.idx, s, n)
	switch caret {
	case caretStart:
		p.list.SetRenameCaret(0)
	case caretEnd:
		p.list.SetRenameCaret(n)
	}
}

// cancelRowEdit ends editing without a change; a key being added goes.
func (u *Window) cancelRowEdit() {
	p := &u.keyPanel
	added := p.edit.row.source == keySrcNew
	p.edit = rowEdit{}
	p.list.StopRename()
	if added {
		u.refreshKeyRows("", "")
	}
}

// areaCellKey handles a key in the area cell of the row being edited.
func (u *Window) areaCellKey(gtx layout.Context, e key.Event) {
	p := &u.keyPanel
	if e.Modifiers&(key.ModCtrl|key.ModAlt) != 0 && !(e.Name == key.NameDownArrow && e.Modifiers == key.ModAlt) {
		// A key of the panel, e.g. Ctrl+Tab: as in the text cells.
		if u.runKeyPanelKey(gtx, e) {
			return
		}
	}
	switch {
	case e.Name == key.NameRightArrow:
		u.openCell(gtx, keyColKey, caretStart)
	case e.Name == key.NameTab && e.Modifiers.Contain(key.ModShift):
		u.openCell(gtx, keyColCommand, caretAll) // round the cells of the row
	case e.Name == key.NameTab:
		u.openCell(gtx, keyColKey, caretAll)
	case e.Name == key.NameEscape:
		u.cancelRowEdit()
	case e.Name == key.NameReturn || e.Name == key.NameEnter:
		u.commitRow(gtx, 0)
	case e.Name == key.NameDownArrow && e.Modifiers.Contain(key.ModAlt), e.Name == key.NameSpace:
		u.areaMenu(gtx, p.cellPoint(gtx, u.th, p.edit.idx, keyColArea))
	case e.Name == key.NameUpArrow:
		u.commitRow(gtx, -1)
	case e.Name == key.NameDownArrow:
		u.commitRow(gtx, 1)
	case p.page == pageMouse: // the targets have no unique letters
	default:
		for _, sec := range pageSections[pageKeys] {
			if e.Name == areaLetter(sec) {
				p.edit.sec = sec
				break
			}
		}
	}
}

// areaMenu opens the choice of the area cell at pos: the areas of the
// keys, or the click targets.
func (u *Window) areaMenu(gtx layout.Context, pos image.Point) {
	if u.keyPanel.page == pageMouse {
		u.targetMenu(pos, u.keyPanel.edit.target, true, func(t mouseTarget) { u.keyPanel.edit.target = t.name })
		return
	}
	var b menuBuilder
	for _, sec := range pageSections[pageKeys] {
		b.add(dwidget.MenuItem{Label: areaOf(sec), Checked: u.keyPanel.edit.sec == sec}, func(layout.Context) {
			u.keyPanel.edit.sec = sec
		})
	}
	u.openMenu(&b, pos)
}

// leaveRowEdit applies the row being edited for leaving the key page (a
// change of page, closing the panel); it reports false if the row stays
// open. Only Enter answers the question about a key in use: a click that
// leaves also commits the editor first, so it would count as the second.
func (u *Window) leaveRowEdit(gtx layout.Context) bool {
	p := &u.keyPanel
	if !p.edit.on {
		return true
	}
	if p.list.Renaming() { // no event may have stored it yet (a command, the end)
		text, _ := p.list.RenameText()
		u.storeCell(text)
	}
	p.edit.confirm = ""
	u.commitRow(gtx, 0)
	return !p.edit.on
}

// commitRow checks the row being edited and applies it; a bad cell gets
// the editor with the reason. With move, the same cell of the next (+1)
// or previous (-1) row is edited next.
func (u *Window) commitRow(gtx layout.Context, move int) {
	p := &u.keyPanel
	ed := &p.edit
	r := ed.row
	keyText, line := strings.TrimSpace(ed.key), strings.TrimSpace(ed.line)
	fail := func(cell int, msg string) {
		u.openCell(gtx, cell, caretEnd)
		p.list.SetRenameError(msg)
	}
	// The key is read only if it changed: an entry with an error keeps its
	// spelling, and two keys may have the same name in an own translation.
	var n keyCombo
	moved := ed.sec != r.sec || ed.target != r.target
	same := keyText == strings.TrimSpace(r.key) && r.combo.name != ""
	if r.source == keySrcError {
		same = keyText == r.key
	}
	if !same || moved {
		var cs []keyCombo
		var err error
		if ed.sec == "mouse" { // a click on the target of the area cell
			var c keyCombo
			c, err = parseClick(ed.target, keyText)
			cs = []keyCombo{c}
		} else {
			cs, err = parseShownKey(keyText)
		}
		for i := 0; err == nil && i < len(cs); i++ {
			err = keyAllowed(cs[i], ed.sec)
		}
		if err != nil {
			fail(keyColKey, i18n.ErrText(err))
			return
		}
		n = cs[0]
		moved = moved || comboLabel(n) != comboLabel(r.combo) || r.source == keySrcError
	}
	err := i18n.Errorf("no command")
	if line != "" {
		err = lineValidator(ed.sec)(line)
	}
	if err != nil {
		fail(keyColCommand, i18n.ErrText(err))
		return
	}
	if moved {
		own := r.combo
		if ed.sec != r.sec {
			own = keyCombo{} // the row comes from another section
		}
		bound, ok := boundElsewhere(*u.keys.section(ed.sec), n, own)
		if ok && ed.confirm != ed.sec+" "+comboLabel(n) {
			ed.confirm = ed.sec + " " + comboLabel(n)
			fail(keyColKey, i18n.Tf(`%s runs "%s". Enter again replaces it.`, comboText(ed.sec, n), bound))
			return
		}
	}
	cell, sec := ed.cell, ed.sec
	p.edit = rowEdit{}
	p.list.StopRename()
	name := r.name() // of the row the cursor goes to
	switch {
	case !moved && line == r.line && (r.source == keySrcDefault || r.source == keySrcFile):
		// unchanged
	case !moved && r.source == keySrcError:
		u.editKeys(r.sec, name, func() { u.entriesOf(r.sec)[r.entry] = &line })
	default:
		if moved {
			name = comboLabel(n)
		} else {
			n = r.combo
		}
		u.editKeys(sec, name, func() {
			old := u.entriesOf(r.sec)
			switch {
			case r.source == keySrcError:
				delete(old, r.entry)
			case moved && (r.source == keySrcDefault || r.source == keySrcFile):
				freeKey(old, sectionDefaults(r.sec), r.combo) // the old key is free
			}
			bindKey(u.entriesOf(sec), sectionDefaults(sec), n, &line) // back to the default: no entry
		})
	}
	if move != 0 {
		i := p.cursor + move
		if i < 0 || i >= len(p.shown) {
			i = p.cursor // at the start or end the editor stays
		}
		p.setCursor(i)
		if nr, ok := p.cursorRow(); ok {
			u.startRowEdit(gtx, nr, cell)
		}
	}
}

// boundElsewhere returns the command line that n runs in bs, unless only
// the binding of own does (the row being moved, which also covers n by its
// optional modifiers: "Row MiddleClick" covers Ctrl+Row MiddleClick).
func boundElsewhere(bs []binding, n, own keyCombo) (string, bool) {
	e := key.Event{Name: n.name, Modifiers: n.mods}
	for _, b := range bs {
		if b.matches(e) && !(b.name == own.name && b.mods == own.mods) {
			return b.line, true
		}
	}
	return "", false
}

// sectionDefaults returns the default keys of a section of keymap.json.
func sectionDefaults(sec string) []binding {
	switch sec {
	case "tree":
		return defaultTreeBindings
	case "keys":
		return defaultKeysBindings
	case "menus":
		return defaultMenusBindings
	case "mouse":
		return defaultMouseBindings
	}
	return defaultListBindings
}

// section returns the keys of a section of keymap.json.
func (km *keymap) section(sec string) *[]binding {
	switch sec {
	case "tree":
		return &km.tree
	case "keys":
		return &km.keys
	case "menus":
		return &km.menus
	case "mouse":
		return &km.mouse
	}
	return &km.list
}

// entriesOf returns the entries of a section of keymap.json, to change.
func (u *Window) entriesOf(sec string) map[string]*string {
	st := &u.keymapState
	if st.entries[sec] == nil {
		st.entries[sec] = map[string]*string{}
	}
	return st.entries[sec]
}

// editKeys changes the entries with f (entriesOf): the keys apply at once,
// keymap.json is saved in the background and the cursor goes to the key
// name (keyRow.name) of section sec.
func (u *Window) editKeys(sec, name string, f func()) {
	u.applyPendingKeymap(true) // the change goes on top of the file as it is
	st := &u.keymapState
	if st.locked != nil { // it cannot be read now: not overwritten
		u.refreshKeyRows(sec, name)
		return
	}
	f()
	for _, sec := range keymapSections {
		bs, errs := applyKeymap(sectionDefaults(sec), st.entries[sec], sec, lineValidator(sec))
		*u.keys.section(sec) = bs
		st.errs[sec] = errs
	}
	st.exists, st.plain = true, true
	doc := st.doc()
	u.keymapOwn.Note(canonKey(doc))
	u.keymapSaver.save(doc)
	u.refreshKeyRows(sec, name)
}

// refreshKeyRows builds the rows again, sorted and filtered as before; the
// cursor goes to the key name (keyRow.name) of section sec, or stays where
// it was.
func (u *Window) refreshKeyRows(sec, name string) {
	p := &u.keyPanel
	cur := p.cursor
	was, ok := p.cursorRow()
	p.rows = keymapRows(u.keys, &u.keymapState, p.page)
	p.sortRows()
	p.refilter()
	p.setCursor(cur)
	if name == "" && ok {
		p.cursorToRow(was)
		return
	}
	for i, k := range p.shown {
		if r := p.rows[k]; r.sec == sec && r.name() == name {
			p.setCursor(i)
			break
		}
	}
}
