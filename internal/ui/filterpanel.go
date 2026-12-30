package ui

import (
	"errors"
	"image"
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// panelField is a text field of the panel "Filter" or "Search": the
// argument it is for, its label and what can be typed: examples, the same in
// every language, or help.
type panelField struct {
	key      string
	label    i18n.Msg
	examples string
	help     i18n.Msg
}

// helpLine is the line below the fields while f has the focus.
func (f panelField) helpLine() string {
	if f.examples != "" {
		return i18n.T(f.label) + ": " + f.examples
	}
	return i18n.T(f.label) + ": " + i18n.T(f.help)
}

// shown is text, the criterion f as filters have it, as the field shows it:
// a size with the decimals as the language writes them.
func (f panelField) shown(text string) string {
	if f.key == app.FilterKeys[app.FilterSize] {
		return i18n.Decimals(text)
	}
	return text
}

// typed is the text of the field as filters have it, the opposite of shown;
// a size may also be typed as filters have it.
func (f panelField) typed(text string) string {
	if f.key == app.FilterKeys[app.FilterSize] {
		return i18n.ParseDecimals(text)
	}
	return text
}

// advFields are the criteria of the panel "Filter" with a text field, in
// the order of the fields: row by row, left then right.
//
//i18n:skip the examples are the same in every language
var advFields = [...]panelField{
	{key: "NAME", label: "Name", examples: "report, *.txt, report*, re:^a.*z$"},
	{key: "EXT", label: "Extensions", examples: "jpg,png, jp*, *.htm?"},
	{key: "SIZE", label: "Size", examples: ">1MB, <=500KB, 1MB..10MB"},
	{key: "ATTR", label: "Attributes", examples: "+r -h +s +a"},
	{key: "MODIFIED", label: "Modified", examples: "<7d, >30d, >=2026-01-01, 30d..7d"},
	{key: "CREATED", label: "Created", examples: "<7d, >30d, >=2026-01-01, 30d..7d"},
}

// advShow are the values of SHOW by that of its RadioGroup, advShowLabels
// their labels.
var (
	advShow       = []string{"", "files", "folders"} //i18n:skip as typed
	advShowLabels = []i18n.Msg{"show\x04All", "show\x04Files", "show\x04Folders"}
)

// The labels both panels have.
const (
	panelShow  i18n.Msg = "panel\x04Show"
	panelClear i18n.Msg = "panel\x04Clear"
)

// advMinColumn is the least width of a column of the panel; a narrower pane
// shows the fields in one column.
const advMinColumn = unit.Dp(260)

// advPanel is the panel "Filter" of a tab: fields for the criteria of the
// advanced filter of its lister below the list, which apply as they are
// typed (Filter PANEL).
type advPanel struct {
	open   bool
	fields [len(advFields)]dwidget.InputBar
	show   dwidget.RadioGroup
	clear  dwidget.Button
	close  dwidget.Button
	// presets is the button "Filters ▾" with the named filters
	// (filterpresets.go); its menu opens in the frame after the click
	// (presetsOpen, filterMenus), above presetsRect (in the panel), and
	// gives the focus back to it when it closes (refocus).
	presets     dwidget.Button
	presetsRect image.Rectangle
	presetsOpen bool
	refocus     bool
	// applied is the filter the fields show: loaded or set by the panel.
	// A filter of the lister that differs came from elsewhere (a command,
	// a menu) and is loaded.
	applied app.AdvFilter
	texts   [len(advFields)]string // the texts of the fields last seen
	raw     [len(advFields)]string // these as filters have them (panelField.typed)
	bad     [len(advFields)]error  // why the text of a field is not valid
	focused [len(advFields)]bool   // the field had the focus in the last frame
	// wantFocus counts down the frames after opening in which the panel
	// keeps the focus meant for the list (a menu that closes gives it back
	// to the list).
	wantFocus int
	rects     [len(advFields)]image.Rectangle // of the fields, in the panel
}

// openAdvPanel opens the panel of the tab of p with the focus in its first
// field; an open one only takes the focus. The panel "Search" closes.
func (u *Window) openAdvPanel(p paneParts) {
	u.closeSearchPanel(p)
	a := &p.tv.adv
	if !a.open {
		a.open = true
		a.load(p.l.AdvFilter(), true)
	}
	a.fields[0].Focus()
	a.wantFocus = 3
}

// closeAdvPanel closes the panel of the tab of p; the filter stays.
func (u *Window) closeAdvPanel(p paneParts) {
	a := &p.tv.adv
	if !a.open {
		return
	}
	a.open = false
	a.wantFocus = 0
	a.presetsOpen, a.refocus = false, false
	a.focused = [len(advFields)]bool{}
	u.focusList = true
}

// load shows f in the fields; with all, also fields being typed in with a
// text that is not valid (else those keep it).
func (a *advPanel) load(f app.AdvFilter, all bool) {
	a.applied = f
	for j, fd := range advFields {
		if !all && a.bad[j] != nil && a.focused[j] {
			continue
		}
		a.raw[j] = f.Get(fd.key)
		t := fd.shown(a.raw[j])
		a.fields[j].Stay, a.fields[j].Boxed = true, true
		a.fields[j].Set(t)
		a.texts[j], a.bad[j] = t, nil
	}
	a.show.Horizontal = true
	a.show.Value = 0
	a.show.Value = max(slices.Index(advShow, f.Get("SHOW")), 0)
}

// languageChanged shows the sizes and the reasons in the fields in another
// language; l is the lister of the panel. A closed one loads its fields when
// it opens.
func (a *advPanel) languageChanged(l *app.Lister) {
	if !a.open {
		return
	}
	for j, fd := range advFields {
		f := &a.fields[j]
		hint := f.Hint != ""
		if t := fd.shown(a.raw[j]); t != f.Text() {
			f.Set(t)
			a.texts[j] = t
		}
		if a.bad[j] != nil { // a comma may be valid now
			a.raw[j] = fd.typed(f.Text())
			a.bad[j] = a.set(l, fd.key, a.raw[j])
		}
		if hint {
			f.Hint = i18n.ErrText(a.bad[j])
		}
	}
}

// filterReason is err (AdvFilter.Set) for the field of the criterion, which
// shows its name already.
func filterReason(err error) error {
	if fe, ok := errors.AsType[app.FilterError](err); ok {
		return fe.Reason
	}
	return err
}

// set applies criterion key with text to the filter of l; it returns why
// the text is not valid (nil if it is), the filter is unchanged then.
func (a *advPanel) set(l *app.Lister, key, text string) error {
	f := l.AdvFilter()
	if err := f.Set(key, text); err != nil {
		return filterReason(err)
	}
	l.SetAdvFilter(f)
	a.applied = f
	return nil
}

// advStops are the tags Tab goes through in the panel.
func (a *advPanel) stops() []event.Tag {
	var s []event.Tag
	for j := range a.fields {
		s = append(s, a.fields[j].Tag())
	}
	return append(s, a.show.Tag(), &a.presets.Clickable, &a.clear.Clickable, &a.close.Clickable)
}

// focusAdvStop moves the focus from tag by step through the stops of the
// panel (wrapping around).
func (a *advPanel) focusStop(gtx layout.Context, tag event.Tag, step int) {
	s := a.stops()
	k := max(slices.Index(s, tag), 0)
	gtx.Execute(key.FocusCmd{Tag: s[(k+step+len(s))%len(s)]})
}

// layoutAdvPanel draws the panel of the tab of p below its list and
// handles its input; nothing while it is closed.
func (u *Window) layoutAdvPanel(gtx layout.Context, p paneParts) layout.Dimensions {
	a := &p.tv.adv
	if !a.open {
		return layout.Dimensions{}
	}
	th, l := u.th, p.l
	if !l.AdvFilter().Equal(a.applied) {
		a.load(l.AdvFilter(), false) // changed elsewhere
	}
	if u.advPanelKeys(gtx, p) {
		return layout.Dimensions{} // closed
	}
	if a.show.Update(gtx, len(advShow), false) {
		a.set(l, "SHOW", advShow[a.show.Value])
	}
	if a.clear.Clicked(gtx) {
		u.runReported(gtx, cmdTarget{p: p, via: viaButton}, "Filter CLEAR")
		a.load(l.AdvFilter(), true) // also a field with a bad text
	}
	if a.close.Clicked(gtx) {
		u.runReported(gtx, cmdTarget{p: p, via: viaButton}, "Filter PANEL CLOSE")
		return layout.Dimensions{}
	}
	if a.presets.Clicked(gtx) {
		a.presetsOpen = true // opened next frame, when the pane origins are known
		gtx.Execute(op.InvalidateCmd{})
	}
	if a.refocus && !a.presetsOpen && !u.menu.IsOpen() {
		a.refocus = false                                    // the menu closed: back to the button
		gtx.Execute(key.FocusCmd{Tag: &a.presets.Clickable}) // after the list took it
	}

	w := gtx.Constraints.Max.X
	pad := gtx.Dp(th.Pad)
	barH := gtx.Dp(th.BarHeight)
	cols := 2
	if w < 2*gtx.Dp(advMinColumn) {
		cols = 1
	}
	colW := (w - (cols-1)*pad) / cols
	lw := 0
	for _, f := range advFields {
		lw = max(lw, th.TextWidth(gtx, i18n.T(f.label))+pad)
	}
	// The rows, each as high as its highest field (one with a hint is
	// twice as high).
	var rowY []int
	h := 1 // the line above
	for r := 0; r < len(a.fields); r += cols {
		rh := 0
		for j := r; j < min(r+cols, len(a.fields)); j++ {
			rh = max(rh, a.fields[j].Height(gtx, th))
		}
		rowY = append(rowY, h)
		h += rh
	}
	size := image.Pt(w, h+barH)
	theme.Fill(gtx, th.Bar, size)
	theme.Fill(gtx, th.Border, image.Pt(w, 1))

	help := ""
	for j := range a.fields {
		r := j / cols
		x := (j % cols) * (colW + pad)
		y := rowY[r]
		f := &a.fields[j]
		f.LabelWidth = lw
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		fg := gtx
		fg.Constraints = layout.Exact(image.Pt(colW, f.Height(gtx, th)))
		_, submitted := f.Layout(fg, th, i18n.T(advFields[j].label))
		st.Pop()
		a.rects[j] = image.Rect(x, y, x+colW, y+f.Height(gtx, th))
		if u.advFieldEvents(gtx, p, j, submitted) {
			return layout.Dimensions{} // closed
		}
		if a.focused[j] {
			help = advFields[j].helpLine()
		}
	}
	if a.wantFocus > 0 {
		a.wantFocus--
		gtx.Execute(op.InvalidateCmd{})
	}

	// The last row: SHOW, the syntax of the focused field, the named
	// filters, Clear and ×.
	y := h
	at := func(x, w int, f func(gtx layout.Context)) {
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(max(w, 0), barH))
		f(g)
		st.Pop()
	}
	at(pad, lw, func(gtx layout.Context) { th.Text(gtx, i18n.T(panelShow), text.Start, th.FgDim) })
	rowH := gtx.Dp(th.RowHeight)
	showW := 0
	at(pad+lw, w-lw-pad, func(gtx layout.Context) {
		defer op.Offset(image.Pt(0, (barH-rowH)/2)).Push(gtx.Ops).Pop()
		showW = a.show.Layout(gtx, th, texts(advShowLabels), false).Size.X
	})
	clearLabel, presetsLabel := i18n.T(panelClear), i18n.T("Filters ▾")
	clearW := th.TextWidth(gtx, clearLabel) + 4*pad
	right := w - barH - pad - clearW
	presetsW := th.TextWidth(gtx, presetsLabel) + 4*pad
	presetsX := right - pad - presetsW
	at(pad+lw+showW+pad, presetsX-pad-(pad+lw+showW+pad), func(gtx layout.Context) {
		th.Text(gtx, help, text.Start, th.FgDim)
	})
	at(presetsX, presetsW, func(gtx layout.Context) {
		g := gtx
		g.Constraints = layout.Exact(image.Pt(presetsW, barH-2))
		u.markOpen(&a.presets)
		focusButton(g, th, &a.presets, presetsLabel, true)
	})
	a.presetsRect = image.Rect(presetsX, y, presetsX+presetsW, y+barH-2)
	at(right, clearW, func(gtx layout.Context) {
		g := gtx
		g.Constraints = layout.Exact(image.Pt(clearW, barH-2))
		focusButton(g, th, &a.clear, clearLabel, true)
	})
	at(w-barH, barH, func(gtx layout.Context) {
		closeButton(gtx, th, &a.close, gtx.Focused(&a.close.Clickable))
	})
	return layout.Dimensions{Size: size}
}

// advFieldEvents handles field j after its Layout: an edit applies at once
// if it is valid; Enter, Tab and leaving the field show why it is not.
// Enter goes to the list, Esc closes the panel; it reports whether it did.
func (u *Window) advFieldEvents(gtx layout.Context, p paneParts, j int, submitted bool) bool {
	a := &p.tv.adv
	f := &a.fields[j]
	if t := f.Text(); t != a.texts[j] {
		a.texts[j], a.raw[j] = t, advFields[j].typed(t)
		a.bad[j] = a.set(p.l, advFields[j].key, a.raw[j])
	}
	focused := gtx.Focused(f.Tag())
	left := f.Left()
	if left == dwidget.LeaveEscape {
		u.closeAdvPanel(p)
		return true
	}
	if why := i18n.ErrText(a.bad[j]); (submitted || left != dwidget.LeaveNone || (a.focused[j] && !focused)) && f.Hint != why {
		f.Hint = why
		gtx.Execute(op.InvalidateCmd{})
	}
	a.focused[j] = focused
	switch {
	case left == dwidget.LeaveNext:
		a.focusStop(gtx, f.Tag(), 1)
	case left == dwidget.LeavePrevious:
		a.focusStop(gtx, f.Tag(), -1)
	case submitted && a.bad[j] == nil:
		u.focusList = true
		gtx.Execute(op.InvalidateCmd{})
	}
	return false
}

// advPanelKeys handles Tab and Esc on the stops of the panel that are not
// fields (they report their keys in Layout); it reports whether the panel
// closed.
func (u *Window) advPanelKeys(gtx layout.Context, p paneParts) bool {
	a := &p.tv.adv
	for _, tag := range []event.Tag{a.show.Tag(), &a.presets.Clickable, &a.clear.Clickable, &a.close.Clickable} {
		for {
			ev, ok := gtx.Event(
				key.Filter{Focus: tag, Name: key.NameTab, Optional: key.ModShift},
				key.Filter{Focus: tag, Name: key.NameEscape})
			if !ok {
				break
			}
			e, ok := ev.(key.Event)
			if !ok || e.State != key.Press {
				continue
			}
			if e.Name == key.NameEscape {
				u.closeAdvPanel(p)
				return true
			}
			step := 1
			if e.Modifiers&key.ModShift != 0 {
				step = -1
			}
			a.focusStop(gtx, tag, step)
		}
	}
	return false
}
