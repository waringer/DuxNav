package widget

import (
	"image"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// InputBar is a one-line prompt (label + editor). Enter submits, Esc or
// losing the focus closes it.
type InputBar struct {
	Open bool
	// Hint is shown below the input in the error colour, e.g. why the
	// submitted text was refused; editing clears it.
	Hint string
	// Info is shown below the input, dimmed, when there is no Hint (e.g.
	// the syntax of the command typed).
	Info string
	// History holds earlier inputs, the newest last; ↑ and ↓ browse it.
	// Without one the keys stay with the editor.
	History []string
	// Complete: the owner answers Query with SetCompletions. A list above
	// the bar offers them: ↓ ↑ select (the history only without a list),
	// Tab or → (on a selected one) take one, Enter takes the selected one
	// and submits, Esc closes the list first, Ctrl+Space asks for it.
	Complete bool
	// Stay keeps the bar open without the focus, as a field of a panel:
	// Esc (with no list open) and Tab or Shift+Tab (with none) are
	// reported by Left instead of closing the bar or asking for the list;
	// Ctrl+Space still asks for it.
	Stay bool
	// ListBelow shows the list of completions below the bar (and its hint)
	// instead of above it, for a bar at the top of a panel.
	ListBelow bool
	// LabelWidth is the least width of the label in pixels, so that the
	// fields of bars stacked in a panel start in line.
	LabelWidth int
	// Off shows the text dimmed and read-only, as a field of a panel that
	// does not count at the moment.
	Off bool
	// Boxed draws the field as a framed box narrower than the bar, with
	// room before the label, so that fields side by side and one above
	// the other stay apart (panel "Filter"); the frame is in the accent
	// colour while the field has the focus.
	Boxed bool
	// MarkBlanks marks the blanks at the start and the end of the text as
	// Cell.MarkBlanks does, for a part of a name; not while Off.
	MarkBlanks bool

	left     Leave
	fieldX   int // x of the field in the last Layout
	editor   widget.Editor
	focusReq bool
	focused  bool
	hist     int // position in History; len(History): the new input
	comp     Completer
}

// Show opens the bar with the given text, fully selected.
func (b *InputBar) Show(text string) {
	b.Open = true
	b.Hint = ""
	b.hist = len(b.History)
	b.editor.SingleLine = true
	b.editor.Submit = true
	b.editor.SetText(text)
	b.editor.SetCaret(len(b.editor.Text()), 0)
	b.focusReq = true
	b.focused = false
	b.left = LeaveNone
	b.comp.Reset(b.editor.Text())
}

// Leave is a key that leaves a bar with Stay.
type Leave uint8

const (
	LeaveNone     Leave = iota
	LeaveEscape         // Esc
	LeaveNext           // Tab
	LeavePrevious       // Shift+Tab
)

// Left returns the key that left the bar with Stay during the last
// Layout, LeaveNone if none did, and forgets it. Without Stay it tells Esc
// (LeaveEscape) from losing the focus: both close the bar.
func (b *InputBar) Left() Leave {
	l := b.left
	b.left = LeaveNone
	return l
}

// Tag is the focus tag of the bar, for key.FocusCmd.
func (b *InputBar) Tag() event.Tag { return &b.editor }

// Focus gives the open bar the focus in its next Layout.
func (b *InputBar) Focus() { b.focusReq = true }

// Set opens the bar with the given text, fully selected, like Show, but
// leaves the focus where it is.
func (b *InputBar) Set(text string) {
	req := b.focusReq
	b.Show(text)
	b.focusReq = req
}

// FieldX returns where the field started in the last Layout, relative to
// the bar.
func (b *InputBar) FieldX() int { return b.fieldX }

// Text returns the input.
func (b *InputBar) Text() string { return b.editor.Text() }

// Close hides the bar.
func (b *InputBar) Close() {
	b.Open = false
	b.focused = false
	b.comp.Close()
}

// Query returns the text and the caret (a byte offset) when the text
// changed since the last call, or the list was asked for; the owner
// answers with SetCompletions.
func (b *InputBar) Query() (string, int, bool) { return b.comp.Query(&b.editor) }

// Seq changes with each Query and whenever the list closes (Esc, submit,
// a taken completion): a late answer to an older query is stale.
func (b *InputBar) Seq() int { return b.comp.Seq() }

// Line returns the text and the caret as a byte offset.
func (b *InputBar) Line() (string, int) { return editorLine(&b.editor) }

// SetCompletions shows items above the bar (maxCompletions at a time);
// each replaces the bytes from:to of the text. A selected completion
// stays selected if items has it at the same place (more arrived).
func (b *InputBar) SetCompletions(from, to int, items []Completion) { b.comp.Set(from, to, items) }

// Completions returns the completions and the selected one (-1).
func (b *InputBar) Completions() ([]Completion, int) { return b.comp.Completions() }

// ShownCompletions returns the completions in view.
func (b *InputBar) ShownCompletions() []Completion { return b.comp.Shown() }

// Layout draws the bar and returns submitted text. Submitting keeps the bar
// open; the caller decides whether to close it.
func (b *InputBar) Layout(gtx layout.Context, th *theme.Theme, label string) (string, bool) {
	var out string
	var ok bool
	// Clicks on the list first: the press may take the focus.
	if i, picked := b.comp.Clicks(gtx); picked {
		b.comp.Take(&b.editor, i)
		b.Hint = ""
		b.focusReq = true
	}
	// Before the editor, which takes ↑ and ↓ itself.
	filters := []event.Filter{key.Filter{Focus: &b.editor, Name: key.NameEscape}}
	if b.Complete {
		filters = append(filters, b.comp.Filters(&b.editor)...)
	} else if b.History != nil {
		filters = append(filters,
			key.Filter{Focus: &b.editor, Name: key.NameUpArrow},
			key.Filter{Focus: &b.editor, Name: key.NameDownArrow})
	}
	if b.Stay {
		filters = append(filters, key.Filter{Focus: &b.editor, Name: key.NameTab, Optional: key.ModShift})
	}
	filters = append(filters, WordFilters(&b.editor)...)
	// With the list open Enter is read here too, in order with Esc: after
	// Enter, Esc leaves the bar instead of closing the list. The line is
	// submitted after the editor has taken the text typed before.
	submit := false
	if b.Complete && b.comp.Open() && !b.Off {
		filters = append(filters,
			key.Filter{Focus: &b.editor, Name: key.NameReturn},
			key.Filter{Focus: &b.editor, Name: key.NameEnter})
	}
	for {
		ev, has := gtx.Event(filters...)
		if !has {
			break
		}
		ke, isKey := ev.(key.Event)
		if !isKey || ke.State != key.Press {
			continue
		}
		if ok, changed := WordKey(&b.editor, ke); ok {
			if changed {
				b.Hint = ""
			}
			continue
		}
		taken := ke.Name == key.NameTab || ke.Name == key.NameRightArrow
		switch {
		case ke.Name == key.NameReturn || ke.Name == key.NameEnter:
			submit = true
		case b.Complete && !(submit && ke.Name == key.NameEscape) && b.comp.Key(&b.editor, ke):
			if taken {
				b.Hint = ""
			}
		case ke.Name == key.NameEscape && b.Stay:
			b.left = LeaveEscape
		case ke.Name == key.NameEscape:
			b.left = LeaveEscape
			b.Close()
		case ke.Name == key.NameUpArrow || ke.Name == key.NameDownArrow:
			if b.History != nil {
				b.browse(ke.Name == key.NameDownArrow)
			}
		case ke.Name == key.NameTab && b.Stay && ke.Modifiers == key.ModShift:
			b.left = LeavePrevious
		case ke.Name == key.NameTab && b.Stay && ke.Modifiers == 0:
			b.left = LeaveNext
		case ke.Name == key.NameTab:
			b.comp.Ask() // ask for the list
		}
	}
	for {
		ev, has := b.editor.Update(gtx)
		if !has {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			submit = true
		case widget.ChangeEvent:
			b.Hint = ""
		}
	}
	if submit {
		b.comp.TakeSelected(&b.editor)
		out, ok = b.editor.Text(), true
		b.comp.Close()
	}
	b.comp.Changed(b.editor.Text(), b.Complete)
	if b.focusReq {
		gtx.Execute(key.FocusCmd{Tag: &b.editor})
		b.focusReq = false
	}
	if gtx.Focused(&b.editor) {
		b.focused = true
	} else if b.focused && b.Stay {
		b.focused = false
		b.comp.Close() // the list belongs to the focused bar
	} else if b.focused {
		b.Close()
	}

	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(th.BarHeight))
	if !b.Open {
		gtx.Execute(op.InvalidateCmd{})
		return out, ok
	}
	theme.Fill(gtx, th.Bar, size)
	pad := gtx.Dp(th.Pad)
	labelX, boxY := 0, 0 // room before the label, above and below the box
	if b.Boxed {
		labelX, boxY = pad, gtx.Dp(3)
	}
	labelW := max(th.TextWidth(gtx, label), b.LabelWidth) + labelX
	b.fieldX = labelW
	lgtx := gtx
	lgtx.Constraints = layout.Exact(image.Pt(labelW-labelX, size.Y))
	lo := op.Offset(image.Pt(labelX, 0)).Push(gtx.Ops)
	th.Text(lgtx, label, text.Start, th.FgDim)
	lo.Pop()

	w := max(size.X-labelW-pad, 0)
	st := op.Offset(image.Pt(labelW, 0)).Push(gtx.Ops)
	egtx := gtx
	egtx.Constraints = layout.Exact(image.Pt(w, size.Y))
	bg, fg := th.Bg, th.Fg
	if b.Off {
		bg, fg = th.Bar, th.FgDim
	}
	b.editor.ReadOnly = b.Off
	if b.Boxed {
		box := image.Pt(w, max(size.Y-2*boxY, 0))
		bo := op.Offset(image.Pt(0, boxY)).Push(gtx.Ops)
		theme.Fill(egtx, bg, box)
		frame := th.Border
		if b.focused {
			frame = th.Accent
		}
		theme.Frame(egtx, frame, box, gtx.Dp(1))
		bo.Pop()
	} else {
		theme.Fill(egtx, bg, egtx.Constraints.Max)
	}
	if b.Off && !b.Boxed {
		theme.Frame(egtx, th.Border, egtx.Constraints.Max, gtx.Dp(1))
	}
	layout.W.Layout(egtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Min.Y = 0
		ed := material.Editor(th.Theme, &b.editor, "")
		ed.TextSize = th.TextSize
		ed.Color = fg
		ed.SelectionColor = th.Sel
		return layout.Inset{Left: th.Pad, Right: th.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layoutEditor(gtx, th, ed, b.MarkBlanks && !b.Off, textBlanks)
		})
	})
	// The list above the editor, over the rest of the window.
	pos := image.Pt(0, -b.comp.Size(gtx, th, w).Y)
	if b.ListBelow {
		pos.Y = b.Height(gtx, th)
	}
	b.comp.Layout(gtx, th, pos, w)
	st.Pop()
	if line, c := b.Hint, th.Error; line != "" || b.Info != "" {
		if line == "" {
			line, c = b.Info, th.FgDim
		}
		st := op.Offset(image.Pt(0, size.Y)).Push(gtx.Ops)
		hgtx := gtx
		hgtx.Constraints = layout.Exact(size)
		theme.Fill(hgtx, th.Bar, size)
		layout.Inset{Left: th.Pad, Right: th.Pad}.Layout(hgtx, func(gtx layout.Context) layout.Dimensions {
			th.Text(gtx, line, text.Start, c)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		st.Pop()
	}
	return out, ok
}

// browse shows the next newer (down) or older input of the history.
func (b *InputBar) browse(down bool) {
	switch {
	case down && b.hist < len(b.History)-1:
		b.hist++
		b.setText(b.History[b.hist])
	case down && b.hist < len(b.History):
		b.hist = len(b.History)
		b.setText("")
	case !down && b.hist > 0:
		b.hist--
		b.setText(b.History[b.hist])
	}
}

// setText puts s into the editor without asking for completions.
func (b *InputBar) setText(s string) {
	b.editor.SetText(s)
	n := utf8.RuneCountInString(s)
	b.editor.SetCaret(n, n)
	b.Hint = ""
	b.comp.Reset(b.editor.Text())
}

// Height is the height of the open bar in pixels, with its hint or info.
func (b *InputBar) Height(gtx layout.Context, th *theme.Theme) int {
	if !b.Open {
		return 0
	}
	h := gtx.Dp(th.BarHeight)
	if b.Hint != "" || b.Info != "" {
		h *= 2
	}
	return h
}
