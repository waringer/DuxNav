package widget

import (
	"image"
	"time"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// renameState is the inline rename editor of the name (first) column.
type renameState struct {
	renameRow int // -1 if none
	editor    widget.Editor
	editFocus bool   // give the editor the focus in the next Update
	edited    bool   // the editor had the focus
	renameExt bool   // F2 cycles through name, extension and all
	renameErr string // shown below the editor until the text changes
	errText   string // the text renameErr is about
	editPtr   int    // pointer tag over the editor (pass-through)
	inEditor  bool   // a press hit the editor in this frame
	comp      Completer
	editX     int // left of the editor in the rows area, px
	// cellClick is the column of a press on another cell of the rename
	// row (CellNav), -1 if none; it ends renaming with EditCell.
	cellClick int

	// Double click in the editor: Gio selects a whole word, dots included;
	// updateEditor narrows that to the part of the name (wordSpan).
	editClicks  int           // presses in the editor within DoubleClickTime
	editClickAt time.Duration // time of the last press in the editor
	dblX        float32       // x of the second press, in the editor
	dblPending  bool          // the second press arrived in this frame
	editTheme   *theme.Theme  // theme of the last drawn editor, to measure text
	pressed     bool          // NotePress: a press somewhere in the window
	refocus     bool          // give the rows the focus back in the next Update
	yield       bool          // a dialog has the focus in this frame (Yield)
}

func newRenameState() renameState {
	return renameState{renameRow: -1, cellClick: -1}
}

// StartRename shows an editor with s over the name cell of row i and
// selects s up to rune sel (the name without its extension). With sel <
// the length of s, F2 cycles the selection through the name, the extension
// and all of s.
func (c *ColumnList) StartRename(i int, s string, sel int) {
	c.renameRow = i
	c.editor.SingleLine = true
	c.editor.Submit = true
	c.editor.SetText(s)
	c.editor.SetCaret(sel, 0)
	c.renameExt = sel < utf8.RuneCountInString(s)
	c.renameErr = ""
	c.refocus = false
	c.editFocus = true
	c.edited = false
	c.comp.Reset(c.editor.Text())
	c.EnsureVisible(i)
}

// completing reports whether the open editor offers completions.
func (c *ColumnList) completing() bool { return c.renameRow >= 0 && c.EditCol == c.CompleteCol }

// RenameQuery returns the text of the editor and its caret (a byte
// offset) when the editor of CompleteCol asks for completions; answer with
// SetRenameCompletions.
func (c *ColumnList) RenameQuery() (string, int, bool) {
	if !c.completing() {
		return "", 0, false
	}
	return c.comp.Query(&c.editor)
}

// RenameLine returns the text of the editor and its caret (a byte offset).
func (c *ColumnList) RenameLine() (string, int) { return editorLine(&c.editor) }

// RenameSeq changes with each RenameQuery and whenever the completions
// close: a late answer to an older query is stale.
func (c *ColumnList) RenameSeq() int { return c.comp.Seq() }

// SetRenameCompletions shows items below the editor; each replaces the
// bytes from:to of its text.
func (c *ColumnList) SetRenameCompletions(from, to int, items []Completion) {
	if c.completing() {
		c.comp.Set(from, to, items)
	}
}

// RenameCompletions returns the completions of the editor and the
// selected one (-1).
func (c *ColumnList) RenameCompletions() ([]Completion, int) { return c.comp.Completions() }

// takeCompletion puts completion i into the editor.
func (c *ColumnList) takeCompletion(i int) {
	c.comp.Take(&c.editor, i)
	if c.editor.Text() != c.errText {
		c.renameErr = ""
	}
}

// SetRenameCaret puts the caret of the rename editor at rune pos, nothing
// selected.
func (c *ColumnList) SetRenameCaret(pos int) { c.editor.SetCaret(pos, pos) }

// SetRenameError shows msg below the open editor until its text changes.
func (c *ColumnList) SetRenameError(msg string) {
	c.renameErr, c.errText = msg, c.editor.Text()
}

// RenameText returns the text of the rename editor and its selected part.
func (c *ColumnList) RenameText() (text, selected string) {
	return c.editor.Text(), c.editor.SelectedText()
}

// RenameError is the message shown below the editor.
func (c *ColumnList) RenameError() string { return c.renameErr }

// Renaming reports whether the rename editor is open.
func (c *ColumnList) Renaming() bool { return c.renameRow >= 0 }

// RenameRow is the row of the rename editor, -1 if none.
func (c *ColumnList) RenameRow() int { return c.renameRow }

// MoveRename moves the open editor to row i (the entry moved in the view);
// i < 0 closes it.
func (c *ColumnList) MoveRename(i int) { c.renameRow = i }

// ResumeRename opens the editor again on row i with its text and
// selection as they were (after Tab or an arrow found no entry to go to).
func (c *ColumnList) ResumeRename(i int) {
	c.renameRow = i
	c.refocus = false
	c.editFocus = true
	c.edited = false
	c.comp.Reset(c.editor.Text())
}

// Yield keeps the list from taking the keyboard focus in the next Update:
// a dialog or menu has it. Neither the rows take it back after renaming nor
// the rename editor (opened on the next entry by ↑ ↓ or Tab) takes it; the
// editor does once the list no longer yields. Call it before Update, in
// every frame the dialog is open.
func (c *ColumnList) Yield() {
	c.refocus = false
	c.yield = true
}

// NotePress tells the list about a pointer press anywhere in the window:
// outside the editor it ends renaming like Enter. Call it before Update.
func (c *ColumnList) NotePress() {
	if c.renameRow >= 0 {
		c.pressed = true
	}
}

// StopRename closes the editor without a result.
func (c *ColumnList) StopRename() {
	c.renameRow = -1
	c.comp.Close()
}

// cycleSelection selects the next part of the name: name without the
// extension, extension, all.
func (c *ColumnList) cycleSelection() {
	n := c.editor.Len()
	dot := c.extDot()
	if dot < 0 {
		c.editor.SetCaret(n, 0)
		return
	}
	type span struct{ caret, anchor int }
	stages := []span{{dot, 0}, {n, dot + 1}, {n, 0}}
	a, b := c.editor.Selection()
	lo, hi := min(a, b), max(a, b)
	next := 0
	for k, st := range stages {
		if lo == min(st.caret, st.anchor) && hi == max(st.caret, st.anchor) {
			next = (k + 1) % len(stages)
			break
		}
	}
	c.editor.SetCaret(stages[next].caret, stages[next].anchor)
}

// extDot is the rune index of the dot before the extension of the name in
// the editor, -1 if it has none (or F2 does not cycle: a folder).
func (c *ColumnList) extDot() int {
	dot := -1
	if c.renameExt {
		for i, r := range []rune(c.editor.Text()) {
			if r == '.' && i > 0 {
				dot = i
			}
		}
	}
	return dot
}

// endKey handles End and Home (with Shift selecting) in two steps around
// the extension: End goes before its dot first, from there (or behind
// it) to the end; Home goes to the start of the extension first when the
// caret is inside it, from there (or before it) to the start.
func (c *ColumnList) endKey(home, shift bool) {
	caret, anchor := c.editor.Selection()
	dot := c.extDot()
	var p int
	switch {
	case home && dot >= 0 && caret > dot+1:
		p = dot + 1
	case home:
		p = 0
	case dot >= 0 && caret < dot:
		p = dot
	default:
		p = c.editor.Len()
	}
	if !shift {
		anchor = p
	}
	c.editor.SetCaret(p, anchor)
}

// narrowWordSelection limits the word the editor selected on a double click
// at x to the part of the name there (wordSpan: "file" in
// "my-file_v2.txt"; a dot or dash selects its run). The click position is
// mapped to the text by measuring prefixes.
func (c *ColumnList) narrowWordSelection(gtx layout.Context, x float32) {
	a, b := c.editor.Selection()
	lo, hi := min(a, b), max(a, b)
	if lo == hi || c.editTheme == nil {
		return // Gio selected nothing (no double click for it)
	}
	pad := gtx.Dp(c.editTheme.Pad)
	// TextWidth counts the padding on both sides, the editor has it left only.
	xOffset := func(prefix string) int { return c.editTheme.TextWidth(gtx, prefix) - pad }
	rs := []rune(c.editor.Text())
	if hi > len(rs) {
		return
	}
	i := lo
	for i < hi-1 && x >= float32(xOffset(string(rs[:i+1]))) {
		i++ // the click is behind rune i
	}
	s, e := wordSpan(rs, i)
	c.editor.SetCaret(min(e, hi), max(s, lo))
}

// moveCaret handles ← and → in the rename editor as Windows edit fields do:
// a selection collapses to its start or end, otherwise the caret moves by
// one character. (Gio's editor moves one character beyond the selection.)
// caretAtEdge reports whether nothing is selected and the caret is at the
// end (right) or the start of the editor.
func (c *ColumnList) caretAtEdge(right bool) bool {
	a, b := c.editor.Selection()
	if a != b {
		return false
	}
	if right {
		return a == c.editor.Len()
	}
	return a == 0
}

func (c *ColumnList) moveCaret(right bool) {
	a, b := c.editor.Selection()
	lo, hi := min(a, b), max(a, b)
	switch {
	case lo != hi && right:
		c.editor.SetCaret(hi, hi)
	case lo != hi:
		c.editor.SetCaret(lo, lo)
	case right:
		p := min(a+1, c.editor.Len())
		c.editor.SetCaret(p, p)
	default:
		p := max(a-1, 0)
		c.editor.SetCaret(p, p)
	}
}

func (c *ColumnList) updateEditor(gtx layout.Context, evs []ListEvent) []ListEvent {
	pressed, inEditor := c.pressed, c.inEditor
	c.pressed = false
	yield := c.yield
	c.yield = false
	if c.renameRow < 0 {
		if c.refocus {
			// Only if no one has the focus (Focused(nil)): the editor is gone,
			// or a click hit something that does not take it (a toolbar). A
			// click into the other pane or the folder tree gave it to them.
			if gtx.Focused(nil) {
				gtx.Execute(key.FocusCmd{Tag: &c.rowTag})
			}
			c.refocus = false
		}
		return evs
	}
	row := c.renameRow
	submit := func(move int) {
		evs = append(evs, ListEvent{Kind: RowRenamed, Index: row, Text: c.editor.Text(), Move: move})
		c.renameRow = -1
	}
	filters := []event.Filter{
		key.Filter{Focus: &c.editor, Name: key.NameEscape},
		key.Filter{Focus: &c.editor, Name: key.NameTab, Optional: key.ModShift},
		key.Filter{Focus: &c.editor, Name: key.NameF2},
		// Before editor.Update: the editor filters the arrows itself.
		key.Filter{Focus: &c.editor, Name: key.NameUpArrow},
		key.Filter{Focus: &c.editor, Name: key.NameDownArrow},
		// Without modifiers only: Shift/Ctrl+arrow stay with the editor.
		key.Filter{Focus: &c.editor, Name: key.NameLeftArrow},
		key.Filter{Focus: &c.editor, Name: key.NameRightArrow},
	}
	filters = append(filters, WordFilters(&c.editor)...)
	if c.renameExt {
		// End and Home stop at the extension first.
		filters = append(filters,
			key.Filter{Focus: &c.editor, Name: key.NameEnd, Optional: key.ModShift},
			key.Filter{Focus: &c.editor, Name: key.NameHome, Optional: key.ModShift})
	}
	completing := c.completing()
	if completing {
		filters = append(filters, c.comp.Filters(&c.editor)...)
	}
	own := len(filters)
	for _, f := range c.EditPass {
		f.Focus = &c.editor
		filters = append(filters, f)
	}
	for c.renameRow >= 0 {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		if completing && c.comp.Key(&c.editor, ke) {
			if c.editor.Text() != c.errText {
				c.renameErr = "" // a taken completion
			}
			continue
		}
		if !matchesAny(filters[:own], ke) {
			evs = append(evs, ListEvent{Kind: EditKey, Index: row, Text: c.editor.Text(), Key: ke})
			continue
		}
		if ok, _ := WordKey(&c.editor, ke); ok {
			if c.editor.Text() != c.errText {
				c.renameErr = ""
			}
			continue
		}
		switch ke.Name {
		case key.NameEnd, key.NameHome:
			c.endKey(ke.Name == key.NameHome, ke.Modifiers.Contain(key.ModShift))
		case key.NameEscape:
			c.renameRow = -1
		case key.NameTab:
			move := 1
			if ke.Modifiers.Contain(key.ModShift) {
				move = -1
			}
			if c.CellNav {
				evs = append(evs, ListEvent{Kind: EditCell, Index: row, Text: c.editor.Text(), Col: c.EditCol + move, Move: move})
				c.renameRow = -1
				continue
			}
			submit(move)
		case key.NameUpArrow:
			submit(-1)
		case key.NameDownArrow:
			submit(+1)
		case key.NameLeftArrow, key.NameRightArrow:
			right := ke.Name == key.NameRightArrow
			if c.CellNav && c.caretAtEdge(right) {
				to := -1
				if right {
					to = 1
				}
				evs = append(evs, ListEvent{Kind: EditCell, Index: row, Text: c.editor.Text(), Col: c.EditCol + to, To: to})
				c.renameRow = -1
				continue
			}
			c.moveCaret(right)
		case key.NameF2:
			c.cycleSelection()
		}
	}
	for c.renameRow >= 0 {
		ev, ok := c.editor.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			if completing {
				c.comp.TakeSelected(&c.editor)
			}
			submit(0)
		case widget.ChangeEvent:
			if c.editor.Text() != c.errText {
				c.renameErr = ""
			}
		}
	}
	if c.renameRow >= 0 {
		c.comp.Changed(c.editor.Text(), completing)
	}
	if c.dblPending {
		c.dblPending = false
		c.narrowWordSelection(gtx, c.dblX)
	}
	if c.renameRow >= 0 && pressed && !inEditor {
		if c.cellClick >= 0 {
			// Another cell of the row: the owner edits it.
			evs = append(evs, ListEvent{Kind: EditCell, Index: row, Text: c.editor.Text(), Col: c.cellClick})
			c.renameRow = -1
		} else {
			submit(0) // a click anywhere else ends renaming, like Enter
		}
	}
	if pressed || c.renameRow < 0 {
		c.cellClick = -1
	}
	switch {
	case c.renameRow < 0:
		// In the next Update: the owner may continue renaming (ResumeRename,
		// StartRename) without the rows taking the focus in between.
		c.refocus = !yield
	case yield:
		if !gtx.Focused(&c.editor) {
			c.editFocus = true // once the dialog is gone
		}
	case c.editFocus:
		gtx.Execute(key.FocusCmd{Tag: &c.editor})
		gtx.Execute(op.InvalidateCmd{})
		c.editFocus = false
	case gtx.Focused(&c.editor):
		c.edited = true
	case c.edited:
		submit(0) // the focus moved elsewhere (a click, a dialog): keep the name
	}
	if c.renameRow < 0 {
		c.comp.Close() // the editor closed: so do its completions
	}
	return evs
}

// layoutEditor draws the rename editor of cl into the exact constraints of
// gtx.
func (c *ColumnList) layoutEditor(gtx layout.Context, th *theme.Theme, cl Cell) {
	// Presses here belong to the editor; NotePress ends renaming for others.
	// A parent area of the editor: it sees presses on the text too, which
	// the editor's own handler would keep from a sibling.
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	pass.Pop()
	defer area.Pop()
	event.Op(gtx.Ops, &c.editPtr)
	theme.Fill(gtx, th.Bar, gtx.Constraints.Max)
	theme.Frame(gtx, th.Accent, gtx.Constraints.Max, gtx.Dp(1))
	c.editTheme = th
	layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		// The whole width: a click behind the text puts the caret at its
		// end instead of missing the editor.
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		ed := material.Editor(th.Theme, &c.editor, "")
		ed.TextSize = th.TextSize
		ed.Color = th.Fg
		ed.SelectionColor = th.Sel
		return layout.Inset{Left: th.Pad, Right: th.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layoutEditor(gtx, th, ed, cl.MarkBlanks || cl.MarkExt, func(s string) []bool {
				return nameBlanks(s, cl.MarkBlanks, cl.MarkExt)
			})
		})
	})
	if c.renameErr != "" {
		c.layoutRenameError(gtx, th)
	}
	if c.completing() {
		c.layoutCompletions(gtx, th)
	}
}

// layoutCompletions draws the completions of the editor below it (below
// its error, if any), or above it when they do not fit below the row in
// the rows area.
func (c *ColumnList) layoutCompletions(gtx layout.Context, th *theme.Theme) {
	cellH := gtx.Constraints.Max.Y
	w := max(c.width-c.editX, gtx.Constraints.Max.X)
	size := c.comp.Size(gtx, th, w)
	if size == (image.Point{}) {
		return
	}
	below := cellH
	if c.renameErr != "" {
		below += cellH // the error tooltip has the height of the cell
	}
	p := c.list.Position
	top := c.lineTop(c.lineOf(c.renameRow)) - c.lineTop(p.First) - p.Offset + c.textTop() // of the editor in the rows area
	y := below
	if top+below+size.Y > c.rowsH && top-size.Y >= 0 {
		y = -size.Y
	}
	c.comp.Layout(gtx, th, image.Pt(0, y), w)
}

// layoutRenameError draws the rename error as a tooltip below the editor,
// over the following rows (deferred, so no row paints over it).
func (c *ColumnList) layoutRenameError(gtx layout.Context, th *theme.Theme) {
	size := gtx.Constraints.Max
	w := max(size.X, th.TextWidth(gtx, c.renameErr)+gtx.Dp(th.Pad))
	m := op.Record(gtx.Ops)
	st := op.Offset(image.Pt(0, size.Y)).Push(gtx.Ops)
	box := image.Pt(w, size.Y)
	cl := clip.Rect{Max: box}.Push(gtx.Ops)
	theme.Fill(gtx, th.Bar, box)
	theme.Frame(gtx, th.Error, box, gtx.Dp(1))
	tgtx := gtx
	tgtx.Constraints = layout.Exact(box)
	th.Text(tgtx, c.renameErr, text.Start, th.Error)
	cl.Pop()
	st.Pop()
	op.Defer(gtx.Ops, m.Stop())
}

// editorPresses notes the presses on the rename editor of this frame
// (inEditor) and counts its clicks for a double click (dblPending).
func (c *ColumnList) editorPresses(gtx layout.Context) {
	c.inEditor = false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &c.editPtr, Kinds: pointer.Press})
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok {
			c.inEditor = true
			if !pe.Buttons.Contain(pointer.ButtonPrimary) {
				continue
			}
			if c.editClicks > 0 && pe.Time-c.editClickAt < DoubleClickTime {
				c.editClicks++
			} else {
				c.editClicks = 1
			}
			c.editClickAt = pe.Time
			if c.editClicks == 2 {
				c.dblPending, c.dblX = true, pe.Position.X
			}
		}
	}
}
