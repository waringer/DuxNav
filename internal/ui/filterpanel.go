package ui

import (
	"image"
	"slices"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/theme"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// advFields are the criteria of the panel "Filter" with a text field, in
// the order of the fields: row by row, left then right.
var advFields = [...]struct{ key, label, help string }{
	{"NAME", "Name", "report, *.txt, report*, re:^a.*z$"},
	{"EXT", "Extensions", "jpg,png, jp*, *.htm?"},
	{"SIZE", "Size", ">1MB, <=500KB, 1MB..10MB"},
	{"ATTR", "Attributes", "+r -h +s +a"},
	{"MODIFIED", "Modified", "<7d, >30d, >=2026-01-01, 30d..7d"},
	{"CREATED", "Created", "<7d, >30d, >=2026-01-01, 30d..7d"},
}

// advShow are the choices of SHOW, by the value of its RadioGroup.
var advShow = []struct{ label, value string }{{"All", ""}, {"Files", "files"}, {"Folders", "folders"}}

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
	bad     [len(advFields)]string // why the text of a field is not valid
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
		if !all && a.bad[j] != "" && a.focused[j] {
			continue
		}
		t := f.Get(fd.key)
		a.fields[j].Stay, a.fields[j].Boxed = true, true
		a.fields[j].Set(t)
		a.texts[j], a.bad[j] = t, ""
	}
	a.show.Horizontal = true
	a.show.Value = 0
	for i, s := range advShow {
		if s.value == f.Get("SHOW") {
			a.show.Value = i
		}
	}
}

// set applies criterion key with text to the filter of l; it returns why
// the text is not valid ("" if it is), the filter is unchanged then.
func (a *advPanel) set(l *app.Lister, key, text string) string {
	f := l.AdvFilter()
	if err := f.Set(key, text); err != nil {
		return strings.TrimPrefix(err.Error(), key+": ")
	}
	l.SetAdvFilter(f)
	a.applied = f
	return ""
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
		a.set(l, "SHOW", advShow[a.show.Value].value)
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
		lw = max(lw, th.TextWidth(gtx, f.label)+pad)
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
		_, submitted := f.Layout(fg, th, advFields[j].label)
		st.Pop()
		a.rects[j] = image.Rect(x, y, x+colW, y+f.Height(gtx, th))
		if u.advFieldEvents(gtx, p, j, submitted) {
			return layout.Dimensions{} // closed
		}
		if a.focused[j] {
			help = advFields[j].label + ": " + advFields[j].help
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
	at(pad, lw, func(gtx layout.Context) { th.Text(gtx, "Show", text.Start, th.FgDim) })
	rowH := gtx.Dp(th.RowHeight)
	showW := 0
	at(pad+lw, w-lw-pad, func(gtx layout.Context) {
		defer op.Offset(image.Pt(0, (barH-rowH)/2)).Push(gtx.Ops).Pop()
		labels := make([]string, len(advShow))
		for i, s := range advShow {
			labels[i] = s.label
		}
		showW = a.show.Layout(gtx, th, labels, false).Size.X
	})
	clearW := th.TextWidth(gtx, "Clear") + 4*pad
	right := w - barH - pad - clearW
	const presetsLabel = "Filters ▾"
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
		focusButton(g, th, &a.clear, "Clear", true)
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
		a.texts[j] = t
		a.bad[j] = a.set(p.l, advFields[j].key, t)
	}
	focused := gtx.Focused(f.Tag())
	left := f.Left()
	if left == dwidget.LeaveEscape {
		u.closeAdvPanel(p)
		return true
	}
	if (submitted || left != dwidget.LeaveNone || (a.focused[j] && !focused)) && f.Hint != a.bad[j] {
		f.Hint = a.bad[j]
		gtx.Execute(op.InvalidateCmd{})
	}
	a.focused[j] = focused
	switch {
	case left == dwidget.LeaveNext:
		a.focusStop(gtx, f.Tag(), 1)
	case left == dwidget.LeavePrevious:
		a.focusStop(gtx, f.Tag(), -1)
	case submitted && a.bad[j] == "":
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
