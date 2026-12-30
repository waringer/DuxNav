package ui

import (
	"image"
	"slices"
	"strings"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// The fields of the panel "Toolbars".
// toolFieldLabels has the texts.
const (
	toolFieldName    = "Name"
	toolFieldText    = "Text"
	toolFieldIcon    = "Icon"
	toolFieldTip     = "Tip"
	toolFieldCommand = "Command"
	// The filter of an entry of the context menu.
	toolFieldFiles    = "Files"
	toolFieldPatterns = "Patterns"
	toolFieldFolders  = "Folders"
	// The folder of a favorite: one line with folder suggestions.
	toolFieldDir = "Path"
)

// toolFieldLabels are the labels of the fields.
var toolFieldLabels = map[string]i18n.Msg{
	toolFieldName:        "Name",
	toolFieldText:        "Text",
	toolFieldIcon:        "Icon",
	toolFieldTip:         "Tip",
	toolFieldCommand:     "Command",
	toolFieldFiles:       "Files",
	toolFieldPatterns:    "Patterns",
	toolFieldFolders:     "Folders",
	toolFieldDir:         "Path",
	toolFieldItemText:    "Item text",
	toolFieldItemCommand: "Item command",
}

// checkOn is the text of a switch that is on; "" is off.
//
//i18n:skip a value, never shown
const checkOn = "on"

// checkValue returns the text of a switch.
func checkValue(on bool) string {
	if on {
		return checkOn
	}
	return ""
}

// isCheckField reports whether field name is a switch.
func isCheckField(name string) bool {
	return name == toolFieldFiles || name == toolFieldFolders
}

// checkLabels are the texts beside the switches.
var checkLabels = map[string]i18n.Msg{
	toolFieldFiles:   "shown for files",
	toolFieldFolders: "shown for folders and drives",
}

// toolField is a field of the row being edited in the panel "Toolbars".
type toolField struct {
	name    string
	editor  widget.Editor
	check   *dwidget.Checkbox // a switch instead of the editor; nil for text
	orig    string            // the text as applied
	err     error             // why the text cannot be applied; nil none
	errText string            // the text err is about: err goes when it changes
}

// fieldInfoer is a document with remarks on applied fields that do not
// stop them (a favorite's folder not found), shown below the field while
// it holds the applied text and has no err.
type fieldInfoer interface {
	fieldInfo(r toolRow, name string) i18n.Msg
}

// multi reports whether the field takes several lines: one command line
// each.
func (f *toolField) multi() bool {
	name, _ := toolFieldPath(f.name)
	return name == toolFieldCommand
}

// completes reports whether the field shows a list of completions: the
// command lines, or the folders of field Path.
func (f *toolField) completes() bool { return f.multi() || f.name == toolFieldDir }

// tag is the tag that has the focus in the field.
func (f *toolField) tag() event.Tag {
	if f.check != nil {
		return f.check
	}
	return &f.editor
}

// text returns the text of the field, that of a switch too.
func (f *toolField) text() string {
	if f.check != nil {
		return checkValue(f.check.Checked)
	}
	return f.editor.Text()
}

// fieldOff reports whether field f takes no input: Patterns while Files
// is off.
func (ed *toolEdit) fieldOff(f *toolField) bool {
	if f.name != toolFieldPatterns {
		return false
	}
	g := ed.field(toolFieldFiles)
	return g != nil && !g.check.Checked
}

// field returns the field called name, or nil.
func (ed *toolEdit) field(name string) *toolField {
	for _, f := range ed.fields {
		if f.name == name {
			return f
		}
	}
	return nil
}

// toolEdit is the row of the panel "Toolbars" being edited: its fields in
// place of the details. A field is applied when it is left (Tab, a click
// into another field or the table) or with Enter (Ctrl+Enter in Command).
type toolEdit struct {
	on       bool
	row      toolRow // its place in toolbarsState (samePlace)
	fields   []*toolField
	cur      int            // the field with the focus
	focusReq bool           // give the current field the focus
	drawn    bool           // the fields were laid out in the last frame
	active   bool           // a field had the focus: the table taking it leaves the field
	iconBtn  dwidget.Button // "..." at field Icon: the icon panel
}

// iconField returns the index of field Icon, or -1.
func (ed *toolEdit) iconField() int {
	for k, f := range ed.fields {
		if f.name == toolFieldIcon {
			return k
		}
	}
	return -1
}

// toolFieldNames returns the fields of row r; none for an entry that cannot
// be read and for a separator.
func toolFieldNames(r toolRow) []string {
	switch {
	case r.bar < 0 || r.raw != nil:
		return nil
	case r.kind == toolKindToolbar:
		return []string{toolFieldName}
	case len(r.item) == 0 && r.kind != toolKindSeparator:
		return []string{toolFieldText, toolFieldIcon, toolFieldTip, toolFieldCommand}
	case r.kind == toolKindItem:
		return []string{toolFieldText, toolFieldIcon, toolFieldTip, toolFieldCommand}
	case r.kind == toolKindSubmenu:
		return []string{toolFieldText, toolFieldIcon}
	}
	return nil
}

// toolFieldValue returns the text of field name of the entry at r.
func (s *toolbarsState) fieldValue(r toolRow, name string) string {
	if name == toolFieldName {
		return s.bars[r.bar].name
	}
	return buttonFieldValue(&s.bars[r.bar].buttons[r.button].def, r.item, name)
}

// buttonFieldValue returns the text of field name of the item at path of
// b (b itself for none).
func buttonFieldValue(b *toolButton, path []int, name string) string {
	name, item := toolFieldPath(name)
	b = itemAt(b, append(slices.Clone(path), item...))
	switch name {
	case toolFieldText:
		return b.Text
	case toolFieldIcon:
		return b.Icon
	case toolFieldTip:
		return b.Tip
	}
	return strings.Join(b.Command, "\n")
}

// startToolEdit edits the cursor row of panel p: its fields replace the
// details, the first one gets the focus with its text selected. A row
// without fields says why in the status row.
func (u *Window) startToolEdit(gtx layout.Context, p *toolPanel) {
	r, ok := p.cursorRow()
	if !ok {
		return
	}
	doc := p.doc
	names := doc.fieldNames(r) // a new menu comes with its first item
	if err := doc.locked(); err != nil {
		p.note = err
		return
	}
	switch {
	case len(names) == 0 && r.kind == toolKindSeparator:
		p.note = toolNote{msg: "A separator has no fields."}
		return
	case len(names) == 0:
		p.note = toolNote{"This entry cannot be read; fix it in %s.", doc.file()}
		return
	}
	ed := toolEdit{on: true, row: r, focusReq: true}
	for _, n := range names {
		f := &toolField{name: n}
		f.editor.SingleLine = !f.multi()
		f.orig = doc.fieldValue(r, n)
		if isCheckField(n) {
			f.check = &dwidget.Checkbox{Checked: f.orig == checkOn}
		} else {
			f.editor.SetText(f.orig)
		}
		ed.fields = append(ed.fields, f)
	}
	selectAll(&ed.fields[0].editor)
	p.edit = ed
	p.note = nil
	p.cmdComp.Reset("")
	p.cmdSug.reset() // list the folder anew
	gtx.Execute(op.InvalidateCmd{})
}

// selectAll selects all of the text of ed.
func selectAll(ed *widget.Editor) {
	ed.SetCaret(utf8.RuneCountInString(ed.Text()), 0)
}

// commandLines returns the command lines of the text of field Command:
// one per line, blank lines left out; nil for none.
func commandLines(s string) cmdLines {
	var c cmdLines
	for l := range strings.SplitSeq(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			c = append(c, l)
		}
	}
	return c
}

// commitToolField applies the current field of panel p
// (commitToolFieldAt).
func (u *Window) commitToolField(p *toolPanel) bool {
	return u.commitToolFieldAt(p, p.edit.cur)
}

// setToolIcon puts icon into field Icon of the entry being edited in
// panel p and applies it (commitToolFieldAt); the other fields stay as
// they are.
func (u *Window) setToolIcon(p *toolPanel, icon string) bool {
	ed := &p.edit
	k := ed.iconField()
	if !ed.on || k < 0 {
		return false
	}
	ed.fields[k].editor.SetText(icon)
	return u.commitToolFieldAt(p, k)
}

// commitToolFieldAt applies field k of panel p, if it changed. A text the
// document refuses (setField) stays in the field with the reason; it
// reports whether the field was applied.
func (u *Window) commitToolFieldAt(p *toolPanel, k int) bool {
	ed := &p.edit
	f := ed.fields[k]
	text := f.text()
	if text == f.orig || ed.fieldOff(f) {
		f.err = nil
		return true
	}
	if err := p.doc.setField(ed.row, f.name, text); err != nil {
		f.err, f.errText = err, text
		return false
	}
	if v := p.doc.fieldValue(ed.row, f.name); f.check == nil && !f.multi() && v != text {
		// The field shows what was applied: a blank name of a favorite
		// its default, a path its clean form.
		f.editor.SetText(v)
		text = v
	}
	f.orig, f.err = text, nil
	p.doc.changed()
	return true
}

// switchToolField applies switch k of panel p, switched just now; it gets
// the focus. Files off keeps the text of Patterns in the field but not in
// the entry; Files on applies it again (an error stays at Patterns).
func (u *Window) switchToolField(p *toolPanel, k int) {
	ed := &p.edit
	f := ed.fields[k]
	if k != ed.cur && !u.commitToolField(p) {
		f.check.Checked = !f.check.Checked // the other field keeps the focus
		ed.focusReq = true
		return
	}
	ed.cur = k
	if !u.commitToolFieldAt(p, k) {
		f.check.Checked = !f.check.Checked
		return
	}
	pf := ed.field(toolFieldPatterns)
	if f.name != toolFieldFiles || pf == nil {
		return
	}
	if !f.check.Checked {
		pf.orig, pf.err = "", nil
		return
	}
	if i := slices.Index(ed.fields, pf); !u.commitToolFieldAt(p, i) {
		ed.cur, ed.focusReq = i, true
	}
}

// toolbarsChanged shows the toolbars of toolbarsState and saves them in
// the background; the panel shows the rows anew. While a draft is edited
// only the rows change: the toolbar and the file go without it. A
// toolbars.json reloaded meanwhile is replaced (takePendingToolbars); one
// that cannot be read is never written over.
func (u *Window) toolbarsChanged() {
	st := &u.toolbarsState
	if st.draft != nil {
		u.toolPanel.setRows(u.toolPanelRows())
		return
	}
	u.takePendingToolbars()
	if st.readErr != nil {
		u.toolPanel.setRows(u.toolPanelRows())
		return
	}
	st.exists, st.plain = true, true
	u.setToolbars(st.defs())
	doc := st.doc()
	u.toolbarsOwn.Note(canonKey(doc))
	u.toolbarsSaver.save(doc)
	u.toolPanel.setRows(u.toolPanelRows())
}

// leaveToolEdit applies the current field of panel p and ends editing; a
// field that cannot be applied keeps the focus, and it reports false.
func (u *Window) leaveToolEdit(p *toolPanel) bool {
	ed := &p.edit
	if !u.commitToolField(p) {
		ed.focusReq = true
		return false
	}
	if doc := p.doc; doc.draft() != nil {
		// A draft becomes an entry once it is good as a whole.
		if rel, err := doc.draftErr(); err != nil {
			k := draftField(ed.fields, err, rel)
			if k < 0 {
				k = ed.cur
			}
			f := ed.fields[k]
			f.err, f.errText = innerErr(err), f.editor.Text()
			ed.cur, ed.focusReq = k, true
			return false
		}
		doc.acceptDraft()
		u.menuChanged(p)
	}
	p.edit = toolEdit{}
	p.cmdComp.Close()
	return true
}

// cancelToolEdit ends editing in panel p without applying the current
// field; the table gets the focus. A draft is dropped.
func (u *Window) cancelToolEdit(gtx layout.Context, p *toolPanel) {
	u.cancelDraftOf(p)
	p.edit = toolEdit{}
	p.cmdComp.Close()
	gtx.Execute(key.FocusCmd{Tag: p.list.Tag()})
}

// toolFieldTab applies the current field of panel p and goes to the next
// (the previous if back) one, round the fields.
func (u *Window) toolFieldTab(p *toolPanel, back bool) {
	ed := &p.edit
	if !u.commitToolField(p) {
		return
	}
	n, step := len(ed.fields), 1
	if back {
		step = n - 1
	}
	for range n { // a field that takes no input is passed
		if ed.cur = (ed.cur + step) % n; !ed.fieldOff(ed.fields[ed.cur]) {
			break
		}
	}
	selectAll(&ed.fields[ed.cur].editor)
	ed.focusReq = true
}

// toolEditEvents handles the keys of the fields of panel p before the
// editors take them, and a click into another field; called every frame.
func (u *Window) toolEditEvents(gtx layout.Context, p *toolPanel) {
	ed := &p.edit
	if !ed.on {
		return
	}
	for k, f := range ed.fields {
		if f.check != nil && f.check.Update(gtx, false) {
			u.switchToolField(p, k)
			if !ed.on {
				return
			}
		}
		tag := f.tag()
		enter := key.Filter{Focus: tag, Name: key.NameReturn, Optional: key.ModShortcut}
		enter2 := key.Filter{Focus: tag, Name: key.NameEnter, Optional: key.ModShortcut}
		if f.multi() { // Enter is a new line
			enter.Optional, enter.Required = 0, key.ModShortcut
			enter2.Optional, enter2.Required = 0, key.ModShortcut
		}
		filters := []event.Filter{enter, enter2,
			key.Filter{Focus: tag, Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Focus: tag, Name: key.NameEscape},
			ctrlTabFilter(tag),
		}
		if f.completes() {
			filters = append(filters, p.cmdComp.Filters(tag)...)
		}
		if f.name == toolFieldIcon {
			filters = append(filters, key.Filter{Focus: tag, Name: key.NameSpace, Required: key.ModShortcut})
		}
		if f.check == nil {
			filters = append(filters, dwidget.WordFilters(tag)...)
		}
		for {
			ev, ok := gtx.Event(filters...)
			if !ok {
				break
			}
			ke, ok := ev.(key.Event)
			if !ok || ke.State != key.Press {
				continue
			}
			if ke.Name == key.NameTab && ke.Modifiers.Contain(key.ModShortcut) {
				// The page changes once the field is taken (leaveMenuPage).
				u.stepSettingsPage(gtx, ke)
				if !ed.on {
					return
				}
				continue
			}
			if f.check == nil {
				if ok, _ := dwidget.WordKey(&f.editor, ke); ok {
					continue
				}
			}
			if f.completes() && p.cmdComp.Key(&f.editor, ke) {
				gtx.Execute(op.InvalidateCmd{})
				continue // the list's: select, take, close it
			}
			switch ke.Name {
			case key.NameSpace: // Ctrl+Space in field Icon
				u.openToolIconPanel()
			case key.NameTab:
				u.toolFieldTab(p, ke.Modifiers.Contain(key.ModShift))
			case key.NameEscape:
				u.cancelToolEdit(gtx, p)
			case key.NameReturn, key.NameEnter:
				if f.multi() && !ke.Modifiers.Contain(key.ModShortcut) {
					break // for a list closed meanwhile
				}
				if u.leaveToolEdit(p) {
					gtx.Execute(key.FocusCmd{Tag: p.list.Tag()})
				}
			}
			if !ed.on {
				return
			}
		}
	}
	if ed.iconBtn.Clicked(gtx) {
		u.openToolIconPanel()
	}
	// A click on a completion takes it; the field keeps the focus.
	if i, ok := p.cmdComp.Clicks(gtx); ok {
		if f := p.cmdField(); f != nil {
			p.cmdComp.Take(&f.editor, i)
			ed.focusReq = true
		}
	}
	// A click into another field leaves the current one.
	if ed.drawn && !ed.focusReq {
		for i, f := range ed.fields {
			if !gtx.Focused(f.tag()) {
				continue
			}
			ed.active = true
			if i != ed.cur {
				if u.commitToolField(p) {
					ed.cur = i
				} else {
					ed.focusReq = true
				}
			}
			break
		}
	}
	for _, f := range ed.fields {
		if f.err != nil && f.text() != f.errText {
			f.err = nil
		}
	}
	if ed.focusReq {
		// The router drops the focus of a tag that was not in the last frame.
		if ed.drawn {
			ed.focusReq = false
			gtx.Execute(key.FocusCmd{Tag: ed.fields[ed.cur].tag()})
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

// editorCaret returns the text of ed and its caret as a byte offset.
func editorCaret(ed *widget.Editor) (string, int) {
	t := ed.Text()
	caret, _ := ed.Selection()
	i := 0
	for ; caret > 0 && i < len(t); caret-- {
		_, n := utf8.DecodeRuneInString(t[i:])
		i += n
	}
	return t, i
}

// cmdField returns the field being edited if it shows completions
// (Command, Path), else nil.
func (p *toolPanel) cmdField() *toolField {
	ed := &p.edit
	if !p.show || !ed.on || ed.cur >= len(ed.fields) || !ed.fields[ed.cur].completes() {
		return nil
	}
	return ed.fields[ed.cur]
}

// initToolCompletion lets field Command of panel p show the completions
// of its last query, paths included, and field Path its folders.
func (u *Window) initToolCompletion(p *toolPanel) {
	p.cmdComp.MultiLine = true
	p.cmdSug.show = func(paths []dwidget.Suggestion) {
		if p.cmdQuery.dir {
			p.cmdComp.Set(0, len(p.cmdQuery.line), dirCompletions(p.cmdQuery.line, paths))
			return
		}
		from, to, items := cmdCompletions(p.cmdQuery.c, paths)
		if t := p.cmdQuery.line; len(items) == 1 && from <= to && to <= len(t) &&
			strings.EqualFold(strings.TrimSpace(items[0].Text), strings.TrimSpace(t[from:to])) {
			items = nil // only what is typed already: ↓ ↑ Tab keep their use
		}
		p.cmdComp.Set(from, to, items)
	}
	p.cmdSug.active = func() bool {
		f := p.cmdField()
		if f == nil || p.cmdComp.Seq() != p.cmdQuery.seq {
			return false
		}
		t, caret := editorCaret(&f.editor)
		return t == p.cmdQuery.line && caret == p.cmdQuery.caret
	}
}

// completeToolCommand notes the text of field f (Command) after the
// editor took its events and answers a query: the completions of the
// caret's line, shifted into the whole text, paths relative to the active
// lister.
func (u *Window) completeToolCommand(gtx layout.Context, p *toolPanel, f *toolField) {
	text := f.editor.Text()
	p.cmdComp.Changed(text, true)
	if _, caret := editorCaret(&f.editor); p.cmdComp.Open() && text == p.cmdQuery.line && caret != p.cmdQuery.caret {
		p.cmdComp.Close() // the caret left what the list is for
	}
	t, caret, ok := p.cmdComp.Query(&f.editor)
	if !ok {
		return
	}
	ls, le := cursorLine(t, caret)
	c := shiftCompletion(u.completeCmd(t[ls:le], caret-ls), ls)
	p.cmdQuery = cmdQuery{line: t, caret: caret, seq: p.cmdComp.Seq(), c: c}
	ap := u.pane(u.ws.Active)
	u.suggestCmdPaths(&p.cmdSug, c, ap.l.Path, u.otherFolder(ap.idx), ap.l.Visibility())
	gtx.Execute(op.InvalidateCmd{})
}

// completeToolPath notes the text of field f (Path) after the editor took
// its events and answers a query: the folders that start with the text,
// as in the path bar (folders only, no relative paths).
func (u *Window) completeToolPath(gtx layout.Context, p *toolPanel, f *toolField) {
	p.cmdComp.Changed(f.editor.Text(), true)
	t, caret, ok := p.cmdComp.Query(&f.editor)
	if !ok {
		return
	}
	p.cmdQuery = cmdQuery{line: t, caret: caret, seq: p.cmdComp.Seq(), dir: true}
	if s := &p.cmdSug; s.exts != nil || s.base != "" {
		s.exts, s.base = nil, "" // the command's: list anew
		s.reset()
	}
	u.suggest(&p.cmdSug, t, u.lister().Visibility())
	gtx.Execute(op.InvalidateCmd{})
}

// dirCompletions are the folders of paths for the typed text line of a
// path field: the full path with a separator at the end (its folders come
// next), listed by the part after the typed folder.
func dirCompletions(line string, paths []dwidget.Suggestion) []dwidget.Completion {
	parent, _ := splitQuery(line)
	var items []dwidget.Completion
	for _, s := range paths {
		if s.File {
			continue
		}
		p := s.Path
		if !strings.HasSuffix(p, `\`) && !strings.HasSuffix(p, "/") {
			p += `\`
		}
		label := p
		if parent != "" && strings.HasPrefix(p, parent) {
			label = p[len(parent):]
		}
		items = append(items, dwidget.Completion{Text: p, Label: label})
	}
	if len(items) == 1 && strings.EqualFold(items[0].Text, line) {
		return nil // only what is typed already: ↓ ↑ Tab keep their use
	}
	return items
}

// editRow returns the row being edited as shown now.
func (p *toolPanel) editRow() (toolRow, bool) {
	for _, r := range p.rows {
		if r.samePlace(p.edit.row) {
			return r, true
		}
	}
	return toolRow{}, false
}

// toolEditStatus is the status row while a row is edited: the keys.
func (p *toolPanel) toolEditStatus() string {
	ed := &p.edit
	if f := ed.fields[ed.cur]; f.check != nil {
		return i18n.T("Space switches, Enter applies, Esc cancels, Tab: next field")
	} else if ed.fieldOff(f) {
		return i18n.ErrText(errPatternsOff)
	} else if f.name == toolFieldPatterns {
		return i18n.T("Patterns separated by spaces, in quotes if they have one. Enter applies, Esc cancels, Tab: next field")
	} else if f.multi() {
		// The syntax of the command in the caret's line, as in the panel
		// "Keys".
		t, caret := editorCaret(&f.editor)
		if ls, le := cursorLine(t, caret); commandSyntax(t[ls:le]) != "" {
			return commandSyntax(t[ls:le])
		}
		return i18n.T("One command per line. Ctrl+Enter applies, Esc cancels, Tab: next field")
	} else if f.name == toolFieldIcon {
		return i18n.T("Enter applies, Esc cancels, Ctrl+Space: icons, Tab: next field")
	} else if f.name == toolFieldDir {
		return i18n.T("A full folder path. ↓ ↑ suggestions, Enter applies, Esc cancels, Tab: next field")
	}
	return i18n.T("Enter applies, Esc cancels, Tab: next field")
}

// layoutToolCompletions draws the completions of field f (Command, its box
// of size sz at the current offset) below the caret's line, above it when
// they do not fit into the box.
func (u *Window) layoutToolCompletions(gtx layout.Context, p *toolPanel, f *toolField, sz image.Point) {
	if !p.cmdComp.Open() {
		return
	}
	th := u.th
	x := gtx.Dp(th.Pad) // the editor's inset
	w := max(sz.X-x, 0)
	ls := p.cmdComp.Size(gtx, th, w)
	base := 1 + int(f.editor.CaretCoords().Y) // the caret's baseline, in the box
	ts := gtx.Sp(th.TextSize)
	y := base + ts*3/10 // below the descent
	if y+ls.Y > sz.Y {
		y = base - ts - ls.Y // above the line
	}
	p.cmdComp.Layout(gtx, th, image.Pt(x, y), w)
}

// toolFieldChildren returns the rows of the fields being edited in panel
// p: label and editor, the reason below a field that cannot be applied.
func (u *Window) toolFieldChildren(p *toolPanel, rowH, labelW int) []layout.FlexChild {
	th := u.th
	ed := &p.edit
	ed.drawn = true
	r, _ := p.editRow()
	var children []layout.FlexChild
	for i, f := range ed.fields {
		lines := 1
		if f.multi() {
			lines = min(max(strings.Count(f.editor.Text(), "\n")+2, 3), 8)
		}
		h := lines*rowH + 2
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			w := gtx.Constraints.Max.X
			lg := gtx
			lg.Constraints = layout.Exact(image.Pt(min(labelW, w), rowH))
			th.Text(lg, i18n.T(toolFieldLabels[f.name]), text.Start, th.FgDim)
			x := labelW
			if f.check != nil {
				cg := gtx
				cg.Constraints = layout.Exact(image.Pt(max(w-x, 0), rowH))
				st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
				f.check.Layout(cg, th, i18n.T(checkLabels[f.name]), false)
				st.Pop()
				return layout.Dimensions{Size: image.Pt(w, rowH)}
			}
			off := ed.fieldOff(f)
			f.editor.ReadOnly = off
			if f.name == toolFieldIcon && r.icon != nil {
				ic := r.icon
				st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
				ig := gtx
				ig.Constraints = layout.Exact(image.Pt(max(w-x, 0), rowH))
				x += dwidget.LayoutIcon(ig, th, func(px int) dwidget.Icon { return ic(px, false) })
				st.Pop()
			}
			sz := image.Pt(max(w-x, 0), h)
			st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
			defer st.Pop()
			if f.name == toolFieldIcon {
				// "..." at the right of the box: the icon panel.
				bw, gap := gtx.Dp(36), gtx.Dp(4)
				sz.X = max(sz.X-bw-gap, 0)
				bst := op.Offset(image.Pt(sz.X+gap, 0)).Push(gtx.Ops)
				bg := gtx
				bg.Constraints = layout.Exact(image.Pt(bw, h))
				panelButton(bg, th, &ed.iconBtn, "...", true, text.Middle)
				bst.Pop()
			}
			theme.Fill(gtx, th.Bg, sz)
			frame := th.Border
			if i == ed.cur {
				frame = th.Accent
			}
			theme.Frame(gtx, frame, sz, gtx.Dp(1))
			egtx := gtx
			egtx.Constraints = layout.Exact(sz)
			dir := layout.W
			if f.multi() {
				dir = layout.NW
			}
			dir.Layout(egtx, func(gtx layout.Context) layout.Dimensions {
				// The editor fills the box's width, so a click behind the
				// text reaches it; a single line stays centred by W (which
				// keeps Min.Y), the command fills the height (NW clears it)
				// so a click below the last line reaches it too.
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				if f.multi() {
					gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
				} else {
					gtx.Constraints.Min.Y = 0
				}
				e := material.Editor(th.Theme, &f.editor, "")
				e.TextSize = th.TextSize
				e.Color = th.Fg
				if off {
					e.Color = th.FgOff
				}
				e.SelectionColor = th.Sel
				return layout.Inset{Left: th.Pad, Right: th.Pad, Top: 1, Bottom: 1}.Layout(gtx, e.Layout)
			})
			if f.completes() {
				switch {
				case i != ed.cur:
					// No list for a field left; one entered asks once typed in.
					p.cmdComp.Reset(f.editor.Text())
				case f.multi():
					u.completeToolCommand(gtx, p, f)
				default:
					u.completeToolPath(gtx, p, f)
				}
				if i == ed.cur {
					u.layoutToolCompletions(gtx, p, f, sz)
				}
			}
			return layout.Dimensions{Size: image.Pt(w, h)}
		}))
		msg, col := i18n.ErrText(f.err), th.Error
		if fi, ok := p.doc.(fieldInfoer); ok && msg == "" && f.text() == f.orig {
			if info := fi.fieldInfo(r, f.name); info != "" {
				msg, col = i18n.T(info), th.FgDim
			}
		}
		if msg != "" {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				sz := image.Pt(gtx.Constraints.Max.X, rowH)
				st := op.Offset(image.Pt(labelW, 0)).Push(gtx.Ops)
				defer st.Pop()
				eg := gtx
				eg.Constraints = layout.Exact(image.Pt(max(sz.X-labelW, 0), rowH))
				th.Text(eg, msg, text.Start, col)
				return layout.Dimensions{Size: sz}
			}))
		}
	}
	return children
}
