package widget

import (
	"image"
	"path/filepath"
	"strings"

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

// Suggestion is a path offered below a PathField. Accepting a folder puts
// it into the field with a trailing separator, so that its contents are
// suggested next.
type Suggestion struct {
	Path string
	File bool
}

// PathEventKind tells what happened in a PathField.
type PathEventKind int

const (
	PathSubmit PathEventKind = iota // Enter or a click on a suggestion
	PathCancel                      // Esc without a suggestion list
	PathBlur                        // the field lost the keyboard focus
)

// PathEvent is the result of PathField.Layout.
type PathEvent struct {
	Kind PathEventKind
	Text string // PathSubmit: the typed text or the chosen suggestion
	File bool   // PathSubmit: a suggestion that is a file
}

// PathField is a single-line path editor with suggestions in a list below
// it: ↓ ↑ select, Tab or → (on a selected one) accept, Enter submits the
// selected suggestion or the text, Esc closes the list and then cancels.
// The owner answers Query with SetSuggestions.
type PathField struct {
	Hint string // shown while the field is empty

	editor   widget.Editor
	focusReq bool
	focused  bool

	lastText string
	query    bool
	suggest  []Suggestion
	sugSel   int
	sugTag   int
	sugRowH  int
}

// maxSuggestions is the number of suggestions shown below the editor.
const maxSuggestions = 12

// SetText puts s into the field without asking for suggestions; the caret
// goes to the end.
func (f *PathField) SetText(s string) {
	f.editor.SingleLine, f.editor.Submit = true, true
	f.editor.SetText(s)
	f.editor.SetCaret(len(f.editor.Text()), len(f.editor.Text()))
	f.lastText, f.query = f.editor.Text(), false
	f.suggest, f.sugSel = nil, -1
}

// Start puts s into the field, selects it all and focuses the field;
// suggestions follow once the user types.
func (f *PathField) Start(s string) {
	f.SetText(s)
	f.editor.SetCaret(len(f.editor.Text()), 0)
	f.Focus()
	f.focused = false
}

// Focus requests the keyboard focus in the next layout.
func (f *PathField) Focus() { f.focusReq = true }

// Focused reports whether the field has the keyboard focus.
func (f *PathField) Focused() bool { return f.focused }

// Text returns the text of the field.
func (f *PathField) Text() string { return f.editor.Text() }

// Query returns the text when it changed since the last call; the owner
// answers with SetSuggestions.
func (f *PathField) Query() (string, bool) {
	if !f.query {
		return "", false
	}
	f.query = false
	return f.lastText, true
}

// SetSuggestions shows s below the field (at most maxSuggestions).
func (f *PathField) SetSuggestions(s []Suggestion) {
	if len(s) > maxSuggestions {
		s = s[:maxSuggestions]
	}
	f.suggest = s
	if f.sugSel >= len(s) {
		f.sugSel = -1
	}
}

// Suggestions returns the shown suggestions and the selected one (-1).
func (f *PathField) Suggestions() ([]Suggestion, int) { return f.suggest, f.sugSel }

// CloseSuggestions hides the list.
func (f *PathField) CloseSuggestions() { f.suggest, f.sugSel = nil, -1 }

// Accept puts the folder path into the field with a trailing separator;
// its contents are suggested next.
func (f *PathField) Accept(path string) {
	if !strings.HasSuffix(path, string(filepath.Separator)) {
		path += string(filepath.Separator)
	}
	f.editor.SetText(path)
	f.editor.SetCaret(len(path), len(path))
	f.suggest, f.sugSel = nil, -1
}

// accept takes suggestion i: a folder goes into the field, a file submits.
func (f *PathField) accept(i int) (PathEvent, bool) {
	s := f.suggest[i]
	if s.File {
		f.suggest, f.sugSel = nil, -1
		return PathEvent{Kind: PathSubmit, Text: s.Path, File: true}, true
	}
	f.Accept(s.Path)
	return PathEvent{}, false
}

// Layout handles input and draws the field into the exact constraints of
// gtx, the suggestions below it over the rest of the window.
func (f *PathField) Layout(gtx layout.Context, th *theme.Theme) (ev PathEvent, ok bool) {
	f.editor.SingleLine, f.editor.Submit = true, true
	// Clicks on the suggestions first: the press may take the focus from
	// the editor.
	if s, picked := f.suggestionClicks(gtx); picked {
		f.suggest, f.sugSel = nil, -1
		gtx.Execute(op.InvalidateCmd{})
		return PathEvent{Kind: PathSubmit, Text: s.Path, File: s.File}, true
	}
	// The keys first: the editor itself also filters ↑ ↓ (caret movement).
	filters := []event.Filter{
		key.Filter{Focus: &f.editor, Name: key.NameEscape},
		key.Filter{Focus: &f.editor, Name: key.NameUpArrow},
		key.Filter{Focus: &f.editor, Name: key.NameDownArrow},
		key.Filter{Focus: &f.editor, Name: key.NameTab},
	}
	if f.sugSel >= 0 {
		// → takes a highlighted suggestion; otherwise it moves the caret.
		filters = append(filters, key.Filter{Focus: &f.editor, Name: key.NameRightArrow})
	}
	filters = append(filters, WordFilters(&f.editor)...)
	for {
		e, has := gtx.Event(filters...)
		if !has {
			break
		}
		ke, isKey := e.(key.Event)
		if !isKey || ke.State != key.Press {
			continue
		}
		if ok, _ := WordKey(&f.editor, ke); ok {
			continue // a change is noted below (lastText)
		}
		n := len(f.suggest)
		switch ke.Name {
		case key.NameEscape:
			if n > 0 {
				f.suggest, f.sugSel = nil, -1 // first Esc closes the list
			} else {
				ev, ok = PathEvent{Kind: PathCancel}, true
			}
		case key.NameDownArrow:
			if n > 0 {
				f.sugSel = min(f.sugSel+1, n-1)
			}
		case key.NameUpArrow:
			f.sugSel = max(f.sugSel-1, -1)
		case key.NameTab:
			if n > 0 {
				if e, sub := f.accept(max(f.sugSel, 0)); sub {
					ev, ok = e, true
				}
			}
		case key.NameRightArrow:
			if f.sugSel >= 0 && f.sugSel < n {
				if e, sub := f.accept(f.sugSel); sub {
					ev, ok = e, true
				}
			}
		}
	}
	for {
		e, has := f.editor.Update(gtx)
		if !has {
			break
		}
		if s, isSubmit := e.(widget.SubmitEvent); isSubmit {
			// ASCII blanks only: a name may be a no-break space (U+00A0). A
			// space at the end stays: a name may end with one.
			text := strings.TrimRight(strings.TrimLeft(s.Text, " \t\r\n"), "\t\r\n")
			ev, ok = PathEvent{Kind: PathSubmit, Text: text}, true
			if f.sugSel >= 0 && f.sugSel < len(f.suggest) {
				ev.Text, ev.File = f.suggest[f.sugSel].Path, f.suggest[f.sugSel].File
			}
			f.suggest, f.sugSel = nil, -1
		}
	}
	req := f.focusReq
	if req {
		gtx.Execute(key.FocusCmd{Tag: &f.editor})
		f.focusReq = false
	}
	if gtx.Focused(&f.editor) {
		f.focused = true
	} else if f.focused && !req { // a pending request is no blur
		f.focused = false
		f.suggest, f.sugSel, f.query = nil, -1, false
		if !ok {
			ev, ok = PathEvent{Kind: PathBlur}, true
		}
	}
	if t := f.editor.Text(); t != f.lastText {
		f.lastText, f.query = t, f.focused || f.focusReq
		f.sugSel = -1
	}

	size := gtx.Constraints.Max
	frame := clip.Rect{Max: size}.Push(gtx.Ops)
	theme.Fill(gtx, th.Bg, size)
	layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Min.Y = 0
		ed := material.Editor(th.Theme, &f.editor, f.Hint)
		ed.TextSize = th.TextSize
		ed.Color = th.Fg
		ed.HintColor = th.FgDim
		ed.SelectionColor = th.Sel
		return layout.Inset{Left: th.Pad, Right: th.Pad}.Layout(gtx, ed.Layout)
	})
	frame.Pop()
	f.layoutSuggestions(gtx, th)
	return ev, ok
}

// suggestionClicks returns a clicked suggestion.
func (f *PathField) suggestionClicks(gtx layout.Context) (Suggestion, bool) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &f.sugTag, Kinds: pointer.Press | pointer.Move})
		if !ok {
			return Suggestion{}, false
		}
		pe, ok := ev.(pointer.Event)
		if !ok || f.sugRowH <= 0 {
			continue
		}
		i := int(pe.Position.Y) / f.sugRowH
		if i < 0 || i >= len(f.suggest) {
			continue
		}
		if pe.Kind == pointer.Move {
			f.sugSel = i
			continue
		}
		if pe.Buttons.Contain(pointer.ButtonPrimary) {
			return f.suggest[i], true
		}
	}
}

// layoutSuggestions draws the suggestion list below the field, above the
// rest of the window.
func (f *PathField) layoutSuggestions(gtx layout.Context, th *theme.Theme) {
	if len(f.suggest) == 0 {
		return
	}
	f.sugRowH = gtx.Dp(th.RowHeight)
	size := image.Pt(gtx.Constraints.Max.X, f.sugRowH*len(f.suggest))
	m := op.Record(gtx.Ops)
	st := op.Offset(image.Pt(0, gtx.Constraints.Max.Y)).Push(gtx.Ops)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &f.sugTag)
	theme.Fill(gtx, th.Bar, size)
	// Below a typed folder only the names are shown; full paths would be
	// cut off once the path gets long.
	parent := f.editor.Text()
	parent = parent[:strings.LastIndexAny(parent, `\/`)+1]
	for i, s := range f.suggest {
		row := op.Offset(image.Pt(0, i*f.sugRowH)).Push(gtx.Ops)
		cg := gtx
		cg.Constraints = layout.Exact(image.Pt(size.X, f.sugRowH))
		if i == f.sugSel {
			theme.Fill(cg, th.Sel, cg.Constraints.Max)
		}
		th.Text(cg, suggestionLabel(s.Path, parent), text.Start, th.Fg)
		row.Pop()
	}
	theme.Frame(gtx, th.Border, size, 1)
	area.Pop()
	st.Pop()
	op.Defer(gtx.Ops, m.Stop())
}

// suggestionLabel is s without the typed parent folder.
func suggestionLabel(s, parent string) string {
	if parent != "" && len(s) > len(parent) && strings.HasPrefix(s, parent) {
		return s[len(parent):]
	}
	return s
}
