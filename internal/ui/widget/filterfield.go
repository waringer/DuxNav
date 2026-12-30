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

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// FilterField is the quick filter of a list: a one-line editor below the
// list. Typing edits the filter; the keys that move in the list or open
// an entry are passed on (FilterKey). It stays open without the focus as
// long as the caller keeps it open.
type FilterField struct {
	editor   widget.Editor
	open     bool
	focusReq bool
	text     string // text last reported or set

	// Pass are further keys the field passes on (FilterPass), such as
	// the keys of a panel; its own keys go first. Focus is ignored.
	Pass []key.Filter
	// Framed draws a frame around the text, in the cursor colour while
	// the field has the focus: for a field on a background of the colour
	// of the text area, such as a form.
	Framed bool
	// Label is the label at the left; "Filter:" if empty.
	Label string
	// Off draws the field grey, without its editor: it takes no input.
	Off bool
	// Clear draws a button × at the right end; a click reports
	// FilterEscape, as Esc does.
	Clear bool
	// MarkBlanks marks the blanks at the start and the end of the text as
	// InputBar.MarkBlanks does.
	MarkBlanks bool
	// ClearRect is where the button × was drawn last, relative to the
	// field (tests); empty without it.
	ClearRect image.Rectangle

	clearBtn Button
}

// FilterKind is the kind of a FilterEvent.
type FilterKind int

const (
	FilterChanged FilterKind = iota // Text is the new filter
	FilterKey                       // Key goes to the list
	FilterEscape                    // clear the filter and close (Esc, ×)
	FilterLeave                     // Tab: the focus goes back to the list
	FilterPass                      // Key is one of Pass
)

// matchesAny reports whether e matches one of the key filters fs.
func matchesAny(fs []event.Filter, e key.Event) bool {
	for _, f := range fs {
		k := f.(key.Filter)
		if k.Name == e.Name && e.Modifiers&^k.Optional == k.Required {
			return true
		}
	}
	return false
}

// FilterEvent is what the field reports.
type FilterEvent struct {
	Kind FilterKind
	Text string
	Key  key.Event
}

// Open reports whether the field is shown.
func (f *FilterField) Open() bool { return f.open }

// Text returns the text of the field.
func (f *FilterField) Text() string { return f.text }

// Tag is the focus tag of the field, for key.FocusCmd.
func (f *FilterField) Tag() event.Tag { return &f.editor }

// Editor is the editor of the field, for a Completer.
func (f *FilterField) Editor() *widget.Editor { return &f.editor }

// Focused reports whether the field has the keyboard focus.
func (f *FilterField) Focused(gtx layout.Context) bool { return f.open && gtx.Focused(&f.editor) }

// Show opens the field with text, the caret at its end, and gives it the
// focus.
func (f *FilterField) Show(text string) {
	f.Set(text)
	f.focusReq = true
}

// Set opens the field with text without taking the focus; the caret stays
// where it is if the text does not change.
func (f *FilterField) Set(text string) {
	f.open = true
	f.editor.SingleLine = true
	if text != f.editor.Text() {
		f.editor.SetText(text)
		n := utf8.RuneCountInString(text)
		f.editor.SetCaret(n, n)
	}
	f.text = text
}

// SelectAll selects the text of the field, for typing over it.
func (f *FilterField) SelectAll() {
	f.editor.SetCaret(utf8.RuneCountInString(f.editor.Text()), 0)
}

// Close hides and empties the field.
func (f *FilterField) Close() {
	f.open, f.focusReq, f.text = false, false, ""
	f.editor.SetText("")
}

// Update processes the keys and edits of the field. Its own key filters
// are polled before the editor's, which would take the arrows itself.
func (f *FilterField) Update(gtx layout.Context) []FilterEvent {
	if !f.open {
		return nil
	}
	const move = key.ModShift | key.ModShortcut
	k := func(name key.Name, required, optional key.Modifiers) event.Filter {
		return key.Filter{Focus: &f.editor, Name: name, Required: required, Optional: optional}
	}
	filters := []event.Filter{
		k(key.NameUpArrow, 0, move),
		k(key.NameDownArrow, 0, move),
		k(key.NamePageUp, 0, move),
		k(key.NamePageDown, 0, move),
		k(key.NameHome, key.ModShortcut, key.ModShift),
		k(key.NameEnd, key.ModShortcut, key.ModShift),
		k(key.NameReturn, 0, 0),
		k(key.NameEnter, 0, 0),
		k(key.NameEscape, 0, 0),
		k(key.NameTab, 0, 0),
	}
	filters = append(filters, WordFilters(&f.editor)...)
	own := len(filters)
	for _, p := range f.Pass {
		p.Focus = &f.editor
		filters = append(filters, p)
	}
	var evs []FilterEvent
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if !matchesAny(filters[:own], e) {
			evs = append(evs, FilterEvent{Kind: FilterPass, Key: e})
			continue
		}
		if ok, _ := WordKey(&f.editor, e); ok {
			continue // a change is reported below, with the editor's
		}
		switch e.Name {
		case key.NameEscape:
			evs = append(evs, FilterEvent{Kind: FilterEscape})
		case key.NameTab:
			evs = append(evs, FilterEvent{Kind: FilterLeave})
		default:
			evs = append(evs, FilterEvent{Kind: FilterKey, Key: e})
		}
	}
	if f.Clear && f.clearBtn.Clicked(gtx) {
		evs = append(evs, FilterEvent{Kind: FilterEscape})
	}
	for {
		if _, ok := f.editor.Update(gtx); !ok {
			break
		}
	}
	if t := f.editor.Text(); t != f.text {
		f.text = t
		evs = append(evs, FilterEvent{Kind: FilterChanged, Text: t})
	}
	if f.focusReq {
		gtx.Execute(key.FocusCmd{Tag: &f.editor})
		f.focusReq = false
	}
	return evs
}

// label is the text at the left.
func (f *FilterField) label() string {
	if f.Label != "" {
		return f.Label
	}
	return i18n.T("Filter:")
}

// Layout draws the field with the label "Filter:" and info at the right,
// with Clear the button × after it; zero size if it is closed.
func (f *FilterField) Layout(gtx layout.Context, th *theme.Theme, info string) layout.Dimensions {
	f.ClearRect = image.Rectangle{}
	if !f.open {
		return layout.Dimensions{}
	}
	// A Show after Update (typing in a list goes on here) takes the focus
	// in this frame: the editor reports its caret before the next key, which
	// would otherwise be inserted at the start of the text.
	if f.focusReq {
		gtx.Execute(key.FocusCmd{Tag: &f.editor})
		f.focusReq = false
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(th.BarHeight))
	theme.Fill(gtx, th.Bar, size)
	if f.Clear {
		f.ClearRect = image.Rect(size.X-size.Y, 0, size.X, size.Y)
		cst := op.Offset(f.ClearRect.Min).Push(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Exact(f.ClearRect.Size())
		f.clearBtn.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
			hot, pressed := f.clearBtn.Look(true)
			theme.ButtonFill(gtx, th, hot, pressed, gtx.Constraints.Max)
			return iconOrText(gtx, th, uiicons.TabClose, "×", th.Fg)
		})
		cst.Pop()
		size.X -= size.Y // the rest of the field is laid out left of it
	}
	pad := gtx.Dp(th.Pad)
	label := f.label()
	labelFg, fg := th.Accent, th.Fg
	if f.Off {
		labelFg, fg = th.FgOff, th.FgOff
	}
	labelW := th.TextWidth(gtx, label) + 2*pad
	lgtx := gtx
	lgtx.Constraints = layout.Exact(image.Pt(labelW, size.Y))
	layout.Inset{Left: th.Pad}.Layout(lgtx, func(gtx layout.Context) layout.Dimensions {
		return th.Text(gtx, label, text.Start, labelFg)
	})
	infoW := th.TextWidth(gtx, info) + 2*pad
	ist := op.Offset(image.Pt(size.X-infoW, 0)).Push(gtx.Ops)
	igtx := gtx
	igtx.Constraints = layout.Exact(image.Pt(infoW, size.Y))
	th.Text(igtx, info, text.Middle, th.FgDim)
	ist.Pop()

	w := max(size.X-labelW-infoW, 0)
	st := op.Offset(image.Pt(labelW, 0)).Push(gtx.Ops)
	egtx := gtx
	egtx.Constraints = layout.Exact(image.Pt(w, size.Y))
	theme.Fill(egtx, th.Bg, egtx.Constraints.Max)
	if f.Off {
		layout.Inset{Left: th.Pad, Right: th.Pad}.Layout(egtx, func(gtx layout.Context) layout.Dimensions {
			return th.Text(gtx, f.editor.Text(), text.Start, fg)
		})
	} else {
		layout.W.Layout(egtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			gtx.Constraints.Min.Y = 0
			ed := material.Editor(th.Theme, &f.editor, "")
			ed.TextSize = th.TextSize
			ed.Color = fg
			ed.SelectionColor = th.Sel
			return layout.Inset{Left: th.Pad, Right: th.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layoutEditor(gtx, th, ed, f.MarkBlanks, textBlanks)
			})
		})
	}
	if f.Framed {
		c := th.Border
		if gtx.Focused(&f.editor) && !f.Off {
			c = th.Cursor
		}
		theme.Frame(egtx, c, egtx.Constraints.Max, max(gtx.Dp(1), 1))
	}
	st.Pop()
	if f.Clear {
		size.X += size.Y
	}
	return layout.Dimensions{Size: size}
}
