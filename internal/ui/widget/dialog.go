package widget

import (
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// Dialog is a modal box over the window: title, text, optionally a text
// field and a check box, and a row of buttons. While it is open it takes
// all pointer input and the keyboard focus. Enter presses the selected
// button (initially the default), ← → move the selection, Esc presses the
// cancel button.
//
// Update must be called in every frame, also while the dialog is closed:
// the router only delivers focus and keys to tags it has seen before.
//
// Ctrl+Enter presses the selected button too and reports it in the result,
// as does a click on a button with Shift held (Shift in the result).
// A text field with Multiline takes several lines: Enter breaks the line,
// Shift+Enter presses the selected button.
type Dialog struct {
	Title   string
	Text    string
	Buttons []string
	Cancel  int  // button pressed by Esc
	Input   bool // show a text field (Enter in it presses the selected button)
	// MarkBlanks marks the blanks at the edges of the names in the text
	// field, one per line, as Cell.MarkBlanks does.
	MarkBlanks bool
	// Option labels the check box (none if empty, plain text); Alt with
	// OptionKey (a letter key, "" for none) toggles it.
	Option    string
	OptionKey key.Name
	Checked   bool // state of the check box
	// AllMods: Shift or Ctrl (Shift+click, Ctrl+Enter) work like the check
	// box, so while one is held the check box is drawn as set.
	AllMods bool
	// OnOption runs when the check box is toggled, with the dialog: it may
	// change the text, Multiline or the field.
	OnOption func(d *Dialog)
	// Options are further check boxes below Option, each toggled by a
	// click or Alt with its Key; toggling one clears the message of
	// SetError.
	Options []DialogOption
	// OptionColumns lays Options out in that many columns, read downwards,
	// if they fit the width (one if 0).
	OptionColumns int
	// OnOptions runs when a check box of Options is toggled, with the
	// dialog: it may change Note and the other check boxes (SetOption). A
	// dialog with it keeps its place while it is open and never shrinks, so
	// the check boxes do not move away under the pointer. What does not fit
	// the window scrolls (also by ↑ ↓ PgUp PgDn); the message and the
	// buttons stay.
	OnOptions func(d *Dialog)
	// Note is a text below the check boxes.
	Note string
	// Validate checks the result of every button but Cancel before the
	// dialog closes: a message keeps it open and is shown below the text
	// field, or without one above the buttons (SetError). It may move the caret to the culprit.
	Validate func(d *Dialog, r DialogResult) string
	// Body, if set, is drawn in place of Title and Text (the title still
	// names the dialog), in the full inner width; it may hold its own
	// clickable parts.
	Body func(gtx layout.Context, th *theme.Theme) layout.Dimensions
	// NoFocus: Show does not take the keyboard focus, Focus does (a dialog
	// of a tab that is not in front).
	NoFocus bool
	// NoTab: Tab does not move the selection between the buttons; the
	// owner may bind it to the dialog's Tag.
	NoTab bool

	bodyAt    image.Point   // where Body was drawn, in the coordinates of Layout
	modsDown  key.Modifiers // Shift and Ctrl held (AllMods)
	errMsg    string        // shown below the text field until its text changes
	errText   string        // the text errMsg is about
	multiline bool          // the text field takes several lines (SetMultiline)
	open      bool
	sel       int
	focusReq  bool
	tag       int // keys when there is no text field
	scrim     int // catches the pointer
	editor    widget.Editor
	btns      []Button
	check     widget.Bool
	opts      []widget.Bool // the check boxes of Options

	// Of the last Layout with OnOptions, see there; none if steadyIn is zero.
	steadyIn image.Point // the size of the window
	top      int
	contentH int // height above the message and the buttons
	footH    int // height of those
	scroll   widget.List
}

// DialogOption is one of the check boxes of Options.
type DialogOption struct {
	Label   string   // plain text
	Key     key.Name // letter key that toggles it with Alt ("" for none)
	Checked bool     // its state when the dialog is shown
}

// DialogResult is the outcome of a dialog.
type DialogResult struct {
	Button  int
	Text    string // the text field
	Checked bool   // the check box
	Options []bool // the check boxes of Options
	Ctrl    bool   // pressed with Ctrl+Enter
	Shift   bool   // a button clicked with Shift held
}

// Show opens the dialog. def is the button selected first.
func (d *Dialog) Show(def int) {
	d.open = true
	d.sel = min(max(def, 0), max(len(d.Buttons)-1, 0))
	d.focusReq = !d.NoFocus
	d.btns = make([]Button, len(d.Buttons))
	d.check.Value = d.Checked
	d.opts = make([]widget.Bool, len(d.Options))
	for i, o := range d.Options {
		d.opts[i].Value = o.Checked
	}
	d.modsDown = 0
	d.steadyIn = image.Point{}
	d.scroll = widget.List{List: layout.List{Axis: layout.Vertical}}
	d.errMsg = ""
	d.SetMultiline(false)
}

// SetError shows msg below the text field, or without one above the
// buttons, until the text changes or a check box is toggled (empty: none).
func (d *Dialog) SetError(msg string) { d.errMsg, d.errText = msg, d.editor.Text() }

// Error is the message shown below the text field.
func (d *Dialog) Error() string {
	if d.errMsg != "" && d.editor.Text() != d.errText {
		d.errMsg = ""
	}
	return d.errMsg
}

// SetInput sets the text field and selects it from rune 0 to sel.
func (d *Dialog) SetInput(s string, sel int) {
	d.Input = true
	d.editor.SetText(s)
	d.editor.SetCaret(sel, 0)
}

// SetMultiline switches the text field between one and several lines. The
// text is kept; set it afterwards to drop line breaks deliberately (one line
// joins them with spaces).
func (d *Dialog) SetMultiline(on bool) {
	d.multiline = on
	d.editor.SingleLine = !on
	d.editor.Submit = !on
}

// Multiline reports whether the text field takes several lines.
func (d *Dialog) Multiline() bool { return d.multiline }

// InputText is the text of the text field.
func (d *Dialog) InputText() string { return d.editor.Text() }

// SetCaret moves the caret of the text field to rune caret and the other
// end of the selection to anchor.
func (d *Dialog) SetCaret(caret, anchor int) { d.editor.SetCaret(caret, anchor) }

// OptionChecked is the current state of the check box.
func (d *Dialog) OptionChecked() bool { return d.check.Value }

// OptionsChecked is the current state of the check boxes of Options.
func (d *Dialog) OptionsChecked() []bool {
	vs := make([]bool, len(d.opts))
	for i := range d.opts {
		vs[i] = d.opts[i].Value
	}
	return vs
}

// SetOption sets the check box.
func (d *Dialog) SetOption(on bool) { d.check.Value = on }

// SetOptions sets all check boxes of Options to on.
func (d *Dialog) SetOptions(on bool) {
	for i := range d.opts {
		d.opts[i].Value = on
	}
	d.errMsg = ""
}

// toggleOptions toggles check box i of Options.
func (d *Dialog) toggleOptions(i int) {
	d.opts[i].Value = !d.opts[i].Value
	d.optionsToggled()
}

func (d *Dialog) optionsToggled() {
	d.errMsg = ""
	if d.OnOptions != nil {
		d.OnOptions(d)
	}
}

// optionsKeys returns the key toggling each check box of Options (""
// for none).
func (d *Dialog) optionsKeys() []key.Name {
	ks := make([]key.Name, len(d.opts))
	for i := range d.opts {
		if i < len(d.Options) {
			ks[i] = d.Options[i].Key
		}
	}
	return ks
}

// optionsKey toggles the check box of Options whose key is k.
func (d *Dialog) optionsKey(ks []key.Name, k key.Name) bool {
	for i, m := range ks {
		if m != "" && m == k {
			d.toggleOptions(i)
			return true
		}
	}
	return false
}

// Selected is the button Enter presses.
func (d *Dialog) Selected() int { return d.sel }

// Focus gives the open dialog the keyboard focus in the next Update.
func (d *Dialog) Focus() { d.focusReq = d.open }

// Tag is the tag that has the focus while the dialog has no text field:
// further key filters of the owner go there (see NoTab).
func (d *Dialog) Tag() event.Tag { return &d.tag }

// IsOpen reports whether the dialog is shown.
func (d *Dialog) IsOpen() bool { return d.open }

// Close hides the dialog without a result.
func (d *Dialog) Close() { d.open = false }

// Update processes input and returns the result once a button was pressed.
func (d *Dialog) Update(gtx layout.Context) (DialogResult, bool) {
	var res DialogResult
	done := false
	finishMod := func(b int, ctrl, shift bool) {
		if !d.open || done {
			return
		}
		r := DialogResult{Button: b, Text: d.editor.Text(), Checked: d.check.Value, Options: d.OptionsChecked(), Ctrl: ctrl, Shift: shift}
		if d.Validate != nil && b != d.Cancel {
			if msg := d.Validate(d, r); msg != "" {
				d.SetError(msg)
				d.focusReq = true // back to the field (a button may have been clicked)
				return
			}
		}
		res, done = r, true
		d.open = false
	}
	finish := func(b int) { finishMod(b, false, false) }
	for i := range d.btns {
		if c, ok := d.btns[i].Update(gtx); ok {
			finishMod(i, false, c.Modifiers.Contain(key.ModShift))
		}
	}
	if d.check.Update(gtx) {
		d.optionToggled()
	}
	for i := range d.opts {
		if d.opts[i].Update(gtx) {
			d.optionsToggled()
		}
	}
	optKeys := d.optionsKeys()
	optKey := d.OptionKey
	if d.Option == "" {
		optKey = ""
	}
	// Before editor.Update: the editor takes Shift+Enter as a line break.
	edFilters := []event.Filter{
		key.Filter{Focus: &d.editor, Name: key.NameReturn, Required: key.ModShortcut},
		key.Filter{Focus: &d.editor, Name: key.NameEnter, Required: key.ModShortcut},
	}
	edFilters = append(edFilters, WordFilters(&d.editor)...)
	if d.multiline {
		edFilters = append(edFilters,
			key.Filter{Focus: &d.editor, Name: key.NameReturn, Required: key.ModShift},
			key.Filter{Focus: &d.editor, Name: key.NameEnter, Required: key.ModShift})
	}
	if optKey != "" {
		edFilters = append(edFilters, key.Filter{Focus: &d.editor, Name: optKey, Required: key.ModAlt})
	}
	for _, k := range optKeys {
		if k != "" {
			edFilters = append(edFilters, key.Filter{Focus: &d.editor, Name: k, Required: key.ModAlt})
		}
	}
	for {
		ev, ok := gtx.Event(edFilters...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press || !d.open {
			continue
		}
		if ok, _ := WordKey(&d.editor, ke); ok {
			continue
		}
		switch {
		case ke.Modifiers.Contain(key.ModAlt):
			if !d.optionsKey(optKeys, ke.Name) {
				d.toggleOption()
			}
		case ke.Modifiers.Contain(key.ModShortcut):
			finishMod(d.sel, true, false)
		default: // Shift+Enter in several lines
			finish(d.sel)
		}
	}
	for {
		ev, ok := d.editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			finish(d.sel)
		}
	}
	filters := []event.Filter{
		key.FocusFilter{Target: &d.tag},
		key.Filter{Focus: &d.tag, Name: key.NameReturn, Optional: key.ModShortcut},
		key.Filter{Focus: &d.tag, Name: key.NameEnter, Optional: key.ModShortcut},
		key.Filter{Focus: &d.tag, Name: key.NameEscape},
		key.Filter{Focus: &d.tag, Name: key.NameLeftArrow},
		key.Filter{Focus: &d.tag, Name: key.NameRightArrow},
		key.Filter{Focus: &d.tag, Name: key.NameSpace},
		key.Filter{Focus: &d.tag, Name: key.NameShift, Optional: key.ModShift | key.ModCtrl | key.ModAlt},
		key.Filter{Focus: &d.tag, Name: key.NameCtrl, Optional: key.ModShift | key.ModCtrl | key.ModAlt},
		key.Filter{Focus: &d.editor, Name: key.NameEscape},
		pointer.Filter{Target: &d.scrim, Kinds: pointer.Press},
	}
	if d.OnOptions != nil {
		for _, k := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown} {
			filters = append(filters, key.Filter{Focus: &d.tag, Name: k})
		}
	}
	if !d.NoTab {
		filters = append(filters, key.Filter{Focus: &d.tag, Name: key.NameTab, Optional: key.ModShift})
	}
	if optKey != "" {
		filters = append(filters, key.Filter{Focus: &d.tag, Name: optKey, Required: key.ModAlt})
	}
	for _, k := range optKeys {
		if k != "" {
			filters = append(filters, key.Filter{Focus: &d.tag, Name: k, Required: key.ModAlt})
		}
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if ok && (ke.Name == key.NameShift || ke.Name == key.NameCtrl) {
			m := key.ModShift
			if ke.Name == key.NameCtrl {
				m = key.ModCtrl
			}
			if ke.State == key.Press {
				d.modsDown |= m
			} else {
				d.modsDown &^= m
			}
			continue
		}
		if !ok || ke.State != key.Press || !d.open {
			continue
		}
		n := len(d.Buttons)
		if ke.Modifiers.Contain(key.ModAlt) && d.optionsKey(optKeys, ke.Name) {
			continue
		}
		if optKey != "" && ke.Name == optKey {
			d.toggleOption()
			continue
		}
		switch ke.Name {
		case key.NameReturn, key.NameEnter:
			finishMod(d.sel, ke.Modifiers.Contain(key.ModShortcut), false)
		case key.NameEscape:
			finish(d.Cancel)
		case key.NameLeftArrow:
			d.sel = (d.sel + n - 1) % n
		case key.NameRightArrow:
			d.sel = (d.sel + 1) % n
		case key.NameUpArrow:
			d.scroll.Position.Offset -= gtx.Dp(36) // a check box
		case key.NameDownArrow:
			d.scroll.Position.Offset += gtx.Dp(36)
		case key.NamePageUp:
			d.scroll.Position.Offset -= d.contentH
		case key.NamePageDown:
			d.scroll.Position.Offset += d.contentH
		case key.NameTab:
			if ke.Modifiers.Contain(key.ModShift) {
				d.sel = (d.sel + n - 1) % n
			} else {
				d.sel = (d.sel + 1) % n
			}
		case key.NameSpace:
			if d.Option != "" {
				d.toggleOption()
			}
		}
	}
	if d.open && d.focusReq {
		var tag event.Tag = &d.tag
		if d.Input {
			tag = &d.editor
		}
		gtx.Execute(key.FocusCmd{Tag: tag})
		gtx.Execute(op.InvalidateCmd{})
		d.focusReq = false
	}
	return res, done
}

// toggleOption toggles the check box from the keyboard.
func (d *Dialog) toggleOption() {
	if d.Option == "" {
		return
	}
	d.check.Value = !d.check.Value
	d.optionToggled()
}

func (d *Dialog) optionToggled() {
	if d.OnOption != nil {
		d.OnOption(d)
	}
}

// inputLines is the visible height of a multi-line text field in rows.
const inputLines = 6

// dialogWidth is the width of the box (narrower on small windows).
const dialogWidth unit.Dp = 460

// Layout draws the dialog over everything drawn before.
func (d *Dialog) Layout(gtx layout.Context, th *theme.Theme) {
	if !d.open {
		return
	}
	size := gtx.Constraints.Max
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &d.scrim)
	event.Op(gtx.Ops, &d.tag)
	theme.Fill(gtx, th.Overlay, size)
	area.Pop()

	pad := gtx.Dp(16)
	// Wider than dialogWidth if the buttons need it, never wider than the window.
	w := min(max(gtx.Dp(dialogWidth), d.buttonsWidth(gtx, th)+2*pad), size.X-gtx.Dp(16))
	inner := max(w-2*pad, 0)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Min: image.Pt(inner, 0), Max: image.Pt(inner, size.Y)}
	m := op.Record(gtx.Ops)
	gap := func(dp unit.Dp) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(0, gtx.Dp(dp))}
		})
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if d.Body != nil {
				return d.Body(gtx, th)
			}
			l := material.Label(th.Theme, th.TextSize*1.15, d.Title)
			l.Color = th.Fg
			l.Font.Weight = font.Bold
			return l.Layout(gtx) // wraps in a narrow tab (U3d)
		}),
	}
	if d.Text != "" && d.Body == nil {
		children = append(children, gap(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := material.Label(th.Theme, th.TextSize, strings.TrimRight(d.Text, "\n"))
			l.Color = th.Fg
			return l.Layout(gtx)
		}))
	}
	layoutMessage := func(gtx layout.Context) layout.Dimensions {
		//i18n:skip Error is the message of the caller, no error
		l := material.Label(th.Theme, th.TextSize, d.Error())
		l.Color = th.Error
		return l.Layout(gtx)
	}
	if d.Input {
		children = append(children, gap(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lines, dir, inset := 1, layout.W, layout.Inset{Left: th.Pad, Right: th.Pad}
			if d.multiline {
				lines, dir = inputLines, layout.NW
				inset.Top, inset.Bottom = 3, 3
			}
			h := lines*gtx.Dp(th.RowHeight) + gtx.Dp(6)
			sz := image.Pt(gtx.Constraints.Max.X, h)
			theme.Fill(gtx, th.Bg, sz)
			theme.Frame(gtx, th.Accent, sz, gtx.Dp(1))
			egtx := gtx
			egtx.Constraints = layout.Exact(sz)
			dir.Layout(egtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				ed := material.Editor(th.Theme, &d.editor, "")
				ed.TextSize = th.TextSize
				ed.Color = th.Fg
				ed.SelectionColor = th.Sel
				return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layoutEditor(gtx, th, ed, d.MarkBlanks, lineBlanks)
				})
			})
			return layout.Dimensions{Size: sz}
		}))
		if d.Error() != "" {
			children = append(children, gap(6), layout.Rigid(layoutMessage))
		}
	}
	if d.Option != "" {
		children = append(children, gap(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			cb := material.CheckBox(th.Theme, &d.check, d.Option)
			cb.Color = th.Fg
			cb.IconColor = th.Accent
			cb.TextSize = th.TextSize
			if d.AllMods && d.modsDown != 0 && !d.check.Value {
				// Shift or Ctrl held: the click or Enter takes the option.
				d.check.Value = true
				defer func() { d.check.Value = false }()
			}
			return cb.Layout(gtx)
		}))
	}
	n := min(len(d.opts), len(d.Options))
	cols := d.optionColumns(gtx, th, inner)
	rows := (n + cols - 1) / cols
	for r := range rows {
		g := gap(10)
		if r > 0 {
			g = gap(2)
		}
		row := make([]layout.FlexChild, cols)
		for c := range row {
			row[c] = layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				i := c*rows + r
				if i >= n {
					return layout.Dimensions{Size: gtx.Constraints.Min}
				}
				cb := material.CheckBox(th.Theme, &d.opts[i], d.Options[i].Label)
				cb.Color = th.Fg
				cb.IconColor = th.Accent
				cb.TextSize = th.TextSize
				return cb.Layout(gtx)
			})
		}
		children = append(children, g, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx, row...)
		}))
	}
	if d.Note != "" {
		children = append(children, gap(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := material.Label(th.Theme, th.TextSize, strings.TrimRight(d.Note, "\n"))
			l.Color = th.Fg
			return l.Layout(gtx)
		}))
	}
	bm := op.Record(gtx.Ops)
	foot := []layout.FlexChild{gap(16), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return d.layoutButtons(gtx, th)
	})}
	if !d.Input && d.Error() != "" {
		foot = append([]layout.FlexChild{gap(6), layout.Rigid(layoutMessage)}, foot...)
	}
	footH := layout.Flex{Axis: layout.Vertical}.Layout(cgtx, foot...).Size.Y
	buttons := bm.Stop()
	steady := d.OnOptions != nil
	if steady {
		cgtx.Constraints.Max.Y = max(size.Y-footH-2*pad, 0)
	}
	content := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	var contentH int
	if steady {
		ls := material.List(th.Theme, &d.scroll)
		ls.AnchorStrategy = material.Overlay
		lgtx := cgtx
		lgtx.Constraints.Min.X, lgtx.Constraints.Max.X = inner+pad, inner+pad // the scrollbar goes into the margin
		contentH = ls.Layout(lgtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = inner, inner
			return content(gtx)
		}).Size.Y
		if d.steadyIn == size {
			contentH = min(max(contentH, d.contentH), cgtx.Constraints.Max.Y)
		}
	} else {
		contentH = content(cgtx).Size.Y
	}
	bst := op.Offset(image.Pt(0, contentH)).Push(gtx.Ops)
	buttons.Add(gtx.Ops)
	bst.Pop()
	call := m.Stop()

	box := image.Pt(w, contentH+footH+2*pad)
	off := image.Pt((size.X-box.X)/2, max((size.Y-box.Y)/3, 0))
	if steady {
		if d.steadyIn == size {
			off.Y = max(min(d.top, size.Y-box.Y), 0)
		}
		d.steadyIn, d.top, d.contentH, d.footH = size, off.Y, contentH, footH
	}
	d.bodyAt = off.Add(image.Pt(pad, pad))
	st := op.Offset(off).Push(gtx.Ops)
	theme.Fill(gtx, th.Bar, box)
	theme.Frame(gtx, th.Border, box, gtx.Dp(1))
	ist := op.Offset(image.Pt(pad, pad)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	ist.Pop()
	st.Pop()
}

// optionColumns is the number of columns of Options in the width w.
func (d *Dialog) optionColumns(gtx layout.Context, th *theme.Theme, w int) int {
	for _, o := range d.Options {
		if d.OptionColumns > 1 && (th.TextWidth(gtx, o.Label)+gtx.Dp(40))*d.OptionColumns > w {
			return 1
		}
	}
	return max(d.OptionColumns, 1)
}

// BodyOrigin returns where the last Layout drew Body (or the title), in
// its coordinates.
func (d *Dialog) BodyOrigin() image.Point { return d.bodyAt }

func (d *Dialog) buttonsWidth(gtx layout.Context, th *theme.Theme) int {
	_, total := buttonWidths(gtx, th, d.Buttons)
	return total
}

func (d *Dialog) layoutButtons(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return layoutButtonRows(gtx, th, d.Buttons, d.btns, d.sel, nil, true)
}

// ButtonsWrapped is Buttons with button sel framed in the accent color, the
// main one; buttons that do not fit the width go on to further rows (see
// ButtonsHeight).
func ButtonsWrapped(gtx layout.Context, th *theme.Theme, labels []string, btns []Button, sel int, enabled []bool) layout.Dimensions {
	return layoutButtonRows(gtx, th, labels, btns, sel, enabled, true)
}

// ButtonsHeight returns the height ButtonsWrapped needs in the width w.
func ButtonsHeight(gtx layout.Context, th *theme.Theme, labels []string, w int) int {
	h, space := gtx.Dp(th.BarHeight), gtx.Dp(8)
	widths, total := buttonWidths(gtx, th, labels)
	if total <= w {
		return h
	}
	for i := range widths {
		widths[i] = min(widths[i], w)
	}
	return len(buttonRows(widths, w, space))*(h+space) - space
}

// Buttons draws a row of buttons, right-aligned, none framed; button i is
// dimmed unless enabled[i] (the owner ignores clicks on it).
func Buttons(gtx layout.Context, th *theme.Theme, labels []string, btns []Button, enabled []bool) layout.Dimensions {
	return layoutButtons(gtx, th, labels, btns, -1, enabled)
}

// ButtonsWidth returns the width Buttons needs for labels.
func ButtonsWidth(gtx layout.Context, th *theme.Theme, labels []string) int {
	_, total := buttonWidths(gtx, th, labels)
	return total
}

// buttonWidths returns the width of each button and of the whole row.
func buttonWidths(gtx layout.Context, th *theme.Theme, labels []string) ([]int, int) {
	widths := make([]int, len(labels))
	total := gtx.Dp(8) * max(len(labels)-1, 0)
	for i, b := range labels {
		widths[i] = max(th.TextWidth(gtx, b)+gtx.Dp(8), gtx.Dp(80))
		total += widths[i]
	}
	return widths, total
}

// buttonRows splits buttons of widths into rows of at most maxW (with space
// between them), in order; a button wider than maxW gets a row of its own.
func buttonRows(widths []int, maxW, space int) [][]int {
	var rows [][]int
	var cur []int
	w := 0
	for i, bw := range widths {
		if len(cur) > 0 && w+space+bw > maxW {
			rows = append(rows, cur)
			cur, w = nil, 0
		}
		if len(cur) > 0 {
			w += space
		}
		cur = append(cur, i)
		w += bw
	}
	if len(cur) > 0 {
		rows = append(rows, cur)
	}
	return rows
}

// layoutButtons draws the buttons right-aligned in one row, button sel
// framed.
func layoutButtons(gtx layout.Context, th *theme.Theme, labels []string, btns []Button, sel int, enabledAt []bool) layout.Dimensions {
	return layoutButtonRows(gtx, th, labels, btns, sel, enabledAt, false)
}

// layoutButtonRows is layoutButtons; with wrap, buttons that do not fit the
// width go on to further rows, each right-aligned (a dialog in a narrow tab,
// U3d).
func layoutButtonRows(gtx layout.Context, th *theme.Theme, labels []string, btns []Button, sel int, enabledAt []bool, wrap bool) layout.Dimensions {
	h := gtx.Dp(th.BarHeight)
	space := gtx.Dp(8)
	maxW := gtx.Constraints.Max.X
	widths, total := buttonWidths(gtx, th, labels)
	rows := [][]int{make([]int, len(labels))}
	for i := range rows[0] {
		rows[0][i] = i
	}
	if wrap && total > maxW {
		for i := range widths {
			widths[i] = min(widths[i], maxW)
		}
		rows = buttonRows(widths, maxW, space)
	}
	y := 0
	for r, row := range rows {
		if r > 0 {
			y += h + space
		}
		rowW := space * (len(row) - 1)
		for _, i := range row {
			rowW += widths[i]
		}
		x := max(maxW-rowW, 0)
		for _, i := range row {
			x = layoutButton(gtx, th, labels[i], &btns[i], i == sel, enabledAt == nil || enabledAt[i], image.Pt(x, y), image.Pt(widths[i], h))
			x += space
		}
	}
	return layout.Dimensions{Size: image.Pt(maxW, y+h)}
}

// layoutButton draws button b with label at, of size sz, framed in the
// accent color if sel; it returns the x after it.
func layoutButton(gtx layout.Context, th *theme.Theme, label string, b *Button, sel, enabled bool, at, sz image.Point) int {
	st := op.Offset(at).Push(gtx.Ops)
	bgtx := gtx
	bgtx.Constraints = layout.Exact(sz)
	b.Layout(bgtx, func(gtx layout.Context) layout.Dimensions {
		sz := gtx.Constraints.Max
		hot, pressed := b.Look(enabled)
		theme.Fill(gtx, theme.ButtonBg(th, th.Bg, hot, pressed), sz)
		frame := th.Border
		if sel {
			frame = th.Accent
		}
		theme.Frame(gtx, frame, sz, gtx.Dp(1))
		fg := th.Fg
		if !enabled {
			fg = th.FgDim
		}
		th.Text(gtx, label, text.Middle, fg)
		return layout.Dimensions{Size: sz}
	})
	st.Pop()
	return at.X + sz.X
}
