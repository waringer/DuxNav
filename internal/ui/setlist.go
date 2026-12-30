package ui

import (
	"image"
	"slices"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// setListRows is how many options a setList shows at a time.
const setListRows = 10

// setList is a setting with many options (settingDef.list) in the panel
// "Settings", built as the panel "Toolbars": a filter field above a list
// of the options. Typing filters (in the field, or in the list, which
// passes it on); ↑ ↓ Page↑ Page↓ Home End move the cursor, also from the
// field; Enter or a click chooses. Moving does not choose: each choice may
// be costly. The chosen option is shown selected.
type setList struct {
	filter        dwidget.FilterField
	list          *dwidget.ColumnList
	values        []string // the options at the last refilter
	shown         []int    // the options that pass the filter
	cursor        int      // index into shown, -1 if none passes
	focused       bool     // the list has the focus
	filterFocused bool     // the field had the focus in the last frame
	value         int      // the chosen option
}

// init makes the list on first use, with the title of its column.
func (l *setList) init(column i18n.Msg) {
	if l.list != nil {
		return
	}
	l.list = dwidget.NewColumnList([]dwidget.Column{{Head: column, Width: 400, MinWidth: 100}})
	l.list.FixedCols = 1
	l.list.SlowWindow = -1 // no renaming
	l.filter.Set("")
	l.filter.Framed = true // the form has the colour of the text area
	l.cursor = -1
}

// tags are the focus stops of the list: the field, then the list.
func (l *setList) tags() []event.Tag { return []event.Tag{l.filter.Tag(), l.list.Tag()} }

// Focused reports whether the field or the list has the focus.
func (l *setList) Focused() bool { return l.focused || l.filterFocused }

// Filter returns the text of the filter field.
func (l *setList) Filter() string { return l.filter.Text() }

// Current returns the option of the cursor, -1 if none.
func (l *setList) Current() int {
	if l.cursor < 0 || l.cursor >= len(l.shown) {
		return -1
	}
	return l.shown[l.cursor]
}

// clearFilter empties the filter and reports whether it had text.
func (l *setList) clearFilter() bool {
	if l.filter.Text() == "" {
		return false
	}
	l.filter.Set("")
	return true
}

// refilter computes the options whose label, or alias if there are any,
// contains the filter, ignoring case. The options may have changed since the
// last time, such as their order with the language. The cursor stays on its
// option if it passes, else it goes to the chosen one, else to the first.
func (l *setList) refilter(values, labels, aliases []string) {
	cur := l.Current()
	moved := !slices.Equal(values, l.values)
	if moved {
		if cur >= 0 && cur < len(l.values) {
			cur = slices.Index(values, l.values[cur])
		}
		l.values = slices.Clone(values)
	}
	q := strings.ToLower(strings.TrimSpace(l.filter.Text()))
	l.shown = l.shown[:0]
	for i, s := range labels {
		if q == "" || matchesQuery(q, s) || i < len(aliases) && matchesQuery(q, aliases[i]) {
			l.shown = append(l.shown, i)
		}
	}
	l.cursor = slices.Index(l.shown, cur)
	if l.cursor < 0 {
		l.cursor = slices.Index(l.shown, l.value)
	}
	if l.cursor < 0 && len(l.shown) > 0 {
		l.cursor = 0
	}
	if l.cursor >= 0 && (moved || cur != l.Current()) {
		l.list.EnsureVisible(l.cursor)
	}
}

func (l *setList) setCursor(i int) {
	if len(l.shown) == 0 {
		l.cursor = -1
		return
	}
	l.cursor = max(min(i, len(l.shown)-1), 0)
	l.list.EnsureVisible(l.cursor)
}

// moveKey moves the cursor by a key of panelFixedKeys.
func (l *setList) moveKey(e key.Event) {
	page := l.list.PageRows()
	switch e.Name {
	case key.NameUpArrow:
		l.setCursor(l.cursor - 1)
	case key.NameDownArrow:
		l.setCursor(l.cursor + 1)
	case key.NamePageUp:
		l.setCursor(l.cursor - page)
	case key.NamePageDown:
		l.setCursor(l.cursor + page)
	case key.NameHome:
		l.setCursor(0)
	case key.NameEnd:
		l.setCursor(len(l.shown) - 1)
	}
}

// setListEvents handles the input of the list of setting i: a choice sets
// the setting (setSetting does nothing if the file is locked); Esc in the
// field empties it, or closes the panel.
func (u *Window) setListEvents(gtx layout.Context, i int) {
	d := settingDefs[i]
	l := &u.setPanel.lists[i]
	l.init(d.column)
	l.filterFocused = l.filter.Focused(gtx)
	values, labels := d.choices(&u.settings)
	l.value = d.valueIndex(&u.settings) // as it is now
	aliases := d.aliasesOf(values)
	l.refilter(values, labels, aliases) // the options may be others by now
	choose := func() {
		if c := l.Current(); c >= 0 && c != l.value {
			l.value = c
			u.setSetting(d, values[c])
		}
	}
	keys := u.toolPanelKeys()
	l.filter.Pass = append(filterPassKeys(keys), ctrlTabFilter(nil), ctrlFFilter(nil))
	for _, e := range l.filter.Update(gtx) {
		switch e.Kind {
		case dwidget.FilterChanged:
			l.refilter(values, labels, aliases)
		case dwidget.FilterKey:
			if e.Key.Name == key.NameReturn || e.Key.Name == key.NameEnter {
				choose()
			} else {
				l.moveKey(e.Key)
			}
		case dwidget.FilterPass:
			u.runSettingsKey(gtx, keys, e.Key)
			if !u.setPanel.show {
				return
			}
		case dwidget.FilterEscape:
			switch {
			case l.clearFilter():
			case u.setPanel.searching():
				u.escapeSettingsSearch()
			default:
				u.closeSettingsPanel(gtx)
			}
		case dwidget.FilterLeave:
			gtx.Execute(key.FocusCmd{Tag: l.list.Tag()})
		}
	}
	l.refilter(values, labels, aliases)
	for _, ev := range l.list.Update(gtx, len(l.shown)) {
		if ev.Kind != dwidget.RowClicked {
			continue
		}
		gtx.Execute(key.FocusCmd{Tag: l.list.Tag()})
		if ev.Index >= 0 && ev.Index < len(l.shown) {
			l.setCursor(ev.Index)
			if !ev.Secondary && ev.Extra == 0 && !ev.Middle {
				choose()
			}
		}
	}
	tag := l.list.Tag()
	k := func(name key.Name) event.Filter { return key.Filter{Focus: tag, Name: name} }
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: tag},
			k(key.NameUpArrow), k(key.NameDownArrow), k(key.NameHome), k(key.NameEnd),
			k(key.NamePageUp), k(key.NamePageDown), k(key.NameReturn), k(key.NameEnter))
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			l.focused = e.Focus
		case key.EditEvent:
			// Typing goes on in the field, as in the panel "Toolbars".
			if t := printable(e.Text); t != "" {
				l.filter.Show(l.filter.Text() + t)
				l.refilter(values, labels, aliases)
			}
		case key.Event:
			if e.State != key.Press || e.Modifiers != 0 {
				continue
			}
			if e.Name == key.NameReturn || e.Name == key.NameEnter {
				choose()
			} else {
				l.moveKey(e)
			}
		}
	}
}

// setListHeight is the height of a setList: the field, a gap and the list
// with its header and frame.
func setListHeight(gtx layout.Context, th *theme.Theme) int {
	return gtx.Dp(th.BarHeight) + gtx.Dp(unit.Dp(6)) + gtx.Dp(th.RowHeight) + gtx.Dp(4) + setListRows*gtx.Dp(th.RowHeight) + 2*max(gtx.Dp(1), 1)
}

// layout draws the field and below it the list, as wide as the
// constraints.
func (l *setList) layout(gtx layout.Context, th *theme.Theme, labels []string, off bool) {
	w := gtx.Constraints.Max.X
	fh := gtx.Dp(th.BarHeight)
	fg := gtx
	fg.Constraints = layout.Exact(image.Pt(w, fh))
	l.filter.Layout(fg, th, i18n.Tf("%d of %d", len(l.shown), len(labels)))
	y := fh + gtx.Dp(unit.Dp(6))
	lh := gtx.Dp(th.RowHeight) + gtx.Dp(4) + setListRows*gtx.Dp(th.RowHeight) + 2*max(gtx.Dp(1), 1)
	st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	lg := gtx
	lg.Constraints = layout.Exact(image.Pt(w, lh))
	theme.Fill(lg, th.Bg, lg.Constraints.Max)
	color := th.Fg
	if off {
		color = th.FgOff
	}
	l.list.Layout(lg, th, dwidget.Rows{
		N:        len(l.shown),
		Cursor:   l.cursor,
		Focused:  l.focused,
		Selected: func(i int) bool { return l.shown[i] == l.value },
		Cell: func(i, j int) dwidget.Cell {
			return dwidget.Cell{Text: labels[l.shown[i]], Color: color}
		},
	})
	frame := th.Border
	if l.Focused() && !off {
		frame = th.Cursor
	}
	theme.Frame(lg, frame, lg.Constraints.Max, max(gtx.Dp(1), 1))
	st.Pop()
}
