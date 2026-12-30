package ui

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// keyHint is a line of the hint above the table.
type keyHint struct {
	text   string
	c      color.NRGBA
	weight font.Weight
}

// keyPanelHints are the lines about recording a key or problems of
// keymap.json; none if all is well.
func (u *Window) keyPanelHints() []keyHint {
	p, st, th := &u.keyPanel, &u.keymapState, u.th
	switch {
	case p.page == pageMouse && p.mode == keyCapture: // the lines above the field
		hs := []keyHint{{i18n.Tf(`Click into the field for "%s" (%s).`, p.target.line, p.target.area), th.Fg, font.Bold}}
		if p.adding {
			hs[0].text = i18n.Tf("Click into the field to add a click on %s.", p.target.area)
		} else if p.target.key != "" {
			hs = append(hs, keyHint{i18n.Tf("Now: %s", p.target.key), th.FgDim, font.Normal})
		}
		hs = append(hs, keyHint{possibleClicks(p.target.target), th.FgDim, font.Normal})
		switch {
		case p.clickWait:
			hs = append(hs, keyHint{i18n.T("Click… click again for a double click."), th.Fg, font.Normal})
		case p.capErr != "":
			hs = append(hs, keyHint{p.capErr + ".", th.Error, font.Normal})
		}
		return append(hs, keyHint{i18n.T("Esc cancels."), th.FgDim, font.Normal})
	case p.page == pageMouse && p.mode == keyConflict:
		return []keyHint{
			{i18n.Tf(`%s runs "%s".`, comboText("mouse", p.cand), p.candLine), th.Fg, font.Bold},
			{i18n.T("Enter replaces it; or click again."), th.Fg, font.Normal},
			{i18n.T("Esc cancels."), th.FgDim, font.Normal},
		}
	}
	switch p.mode {
	case keyCapture: // the lines of the capture view
		hs := []keyHint{{i18n.Tf(`Press the new key for "%s" (%s).`, p.target.line, p.target.area), th.Fg, font.Bold}}
		if p.adding {
			hs[0].text = i18n.Tf("Press the key to add (%s).", p.target.area)
		} else if p.target.key != "" {
			hs = append(hs, keyHint{i18n.Tf("Now: %s", p.target.key), th.FgDim, font.Normal})
		}
		if p.capErr != "" {
			hs = append(hs, keyHint{p.capErr + ".", th.Error, font.Normal})
		}
		return append(hs, keyHint{i18n.T("Esc cancels."), th.FgDim, font.Normal})
	case keyConflict:
		return []keyHint{
			{i18n.Tf(`%s runs "%s".`, comboShown(p.cand), p.candLine), th.Fg, font.Bold},
			{i18n.T("Enter replaces it; or press another key."), th.Fg, font.Normal},
			{i18n.T("Esc cancels."), th.FgDim, font.Normal},
		}
	}
	if st.locked != nil {
		return []keyHint{{i18n.ErrText(st.locked), th.Error, font.Normal}}
	}
	var hs []keyHint
	if st.exists && !st.plain {
		hs = append(hs, keyHint{i18n.Tf("%s has comments or trailing commas; they are lost when a key is changed here.", keymapFile), th.FgDim, font.Normal})
	}
	if n := len(st.problems()); n > 0 {
		hs = append(hs, keyHint{i18n.N(n, "%d entry of %s has an error (shown in red); it is skipped.",
			"%d entries of %s have errors (shown in red); they are skipped.", n, keymapFile), th.Error, font.Normal})
	}
	return hs
}

// keyPanelHint is the text of the hint lines, one per line.
func (u *Window) keyPanelHint() string {
	var ts []string
	for _, h := range u.keyPanelHints() {
		ts = append(ts, h.text)
	}
	return strings.Join(ts, "\n")
}

// cellOf returns cell j of shown row i; the row being edited shows its
// drafts, the area cell framed while it has the focus.
func (p *keyPanel) cellOf(th *theme.Theme, i, j int) dwidget.Cell {
	r := p.rows[p.shown[i]]
	c := th.Fg
	switch r.source {
	case keySrcRemoved:
		c = th.FgDim
	case keySrcError:
		c = th.Error
	}
	if ed := &p.edit; ed.on && i == ed.idx {
		switch j {
		case keyColArea:
			area := ""
			if ed.sec != "mouse" {
				area = areaOf(ed.sec)
			} else {
				area = targetLabel(ed.target, i18n.T)
			}
			return dwidget.Cell{Text: area + " ▾", Color: th.Fg, Frame: ed.cell == keyColArea}
		case keyColKey:
			return dwidget.Cell{Text: ed.key, Color: th.Fg}
		case keyColCommand:
			return dwidget.Cell{Text: ed.line, Color: th.Fg}
		}
	}
	return dwidget.Cell{Text: r.cell(j), Color: c}
}

// layoutKeyPage draws a key page in the panel "Settings", right of the
// list of pages: hint, filter, table and status. keyPanel.origin is set by
// the panel.
func (u *Window) layoutKeyPage(gtx layout.Context) layout.Dimensions {
	p := &u.keyPanel
	th := u.th
	size := gtx.Constraints.Max
	p.drawn = true
	rowH := gtx.Dp(th.BarHeight)
	gapH := gtx.Dp(unit.Dp(6))
	row := func(w func(gtx layout.Context)) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, rowH))
			w(gtx)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
	}
	gap := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(0, gapH)}
	})
	hints := u.keyPanelHints()
	if p.mode != keyView {
		// Recording a key: the hints alone in the middle, in place of
		// filter, table and buttons, so there is nothing to click but ×
		// (it closes the panel, which cancels).
		// The table keeps the focus (the keys come there) though it is not
		// drawn: its tag stays in the frame, in an empty area (in a parent
		// area it would get the clicks on the panel).
		none := clip.Rect{}.Push(gtx.Ops)
		event.Op(gtx.Ops, p.list.Tag())
		none.Pop()
		theme.Frame(gtx, th.Border, size, gtx.Dp(1))
		lineGap := gtx.Dp(unit.Dp(4))
		fieldH, fieldGap := 0, 0
		if p.page == pageMouse {
			fieldH, fieldGap = 4*rowH, 2*rowH
		}
		y := (size.Y - len(hints)*(rowH+lineGap) + lineGap - fieldH - fieldGap) / 2
		for _, h := range hints {
			st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			lg := gtx
			lg.Constraints = layout.Exact(image.Pt(size.X, rowH))
			th.TextWeight(lg, h.text, text.Middle, h.c, h.weight)
			st.Pop()
			y += rowH + lineGap
		}
		if p.page == pageMouse {
			p.layoutClickField(gtx, th, image.Point{}, image.Pt(0, y-lineGap+fieldGap), image.Pt(size.X, fieldH))
		}
		return layout.Dimensions{Size: size}
	}
	var children []layout.FlexChild
	for _, h := range hints {
		children = append(children, row(func(gtx layout.Context) {
			th.TextWeight(gtx, h.text, text.Start, h.c, h.weight)
		}), gap)
	}
	// hints and filter, each followed by a gap
	p.tableY = (1 + len(hints)) * (rowH + gapH)
	var enabled [len(keyPanelButtons)]bool
	for i := range enabled {
		enabled[i] = u.keyActionEnabled(i)
	}
	labels := make([]string, len(keyPanelButtons))
	for i := range labels {
		if labels[i] = i18n.T(keyPanelButtons[i]); p.page == pageMouse {
			labels[i] = i18n.T(mousePanelButtons[i])
		}
	}
	children = append(children,
		row(func(gtx layout.Context) { p.filter.Layout(gtx, th, "") }),
		gap,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			p.list.Layout(gtx, th, dwidget.Rows{
				N:        len(p.shown),
				Cursor:   p.cursor,
				Focused:  p.focused,
				Selected: func(int) bool { return false },
				Cell:     func(i, j int) dwidget.Cell { return p.cellOf(th, i, j) },
			})
			theme.Frame(gtx, th.Border, gtx.Constraints.Max, gtx.Dp(1))
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}),
		gap,
		row(func(gtx layout.Context) {
			sg := gtx // the status ends before the buttons
			sg.Constraints = layout.Exact(image.Pt(max(gtx.Constraints.Max.X-dwidget.ButtonsWidth(gtx, th, labels)-gtx.Dp(th.Pad), 0), rowH))
			th.Text(sg, u.keyPanelStatus(), text.Start, th.FgDim)
			dwidget.Buttons(gtx, th, labels, p.btns[:], enabled[:])
		}),
	)
	layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	return layout.Dimensions{Size: size}
}

// layoutClickField draws the field of the click recorder at pos, size
// sz: only clicks on it count. base is where pos is in the panel.
func (p *keyPanel) layoutClickField(gtx layout.Context, th *theme.Theme, base, pos, sz image.Point) {
	w := min(sz.X-2*gtx.Dp(th.Pad), gtx.Dp(unit.Dp(420)))
	r := image.Rectangle{Min: image.Pt(pos.X+(sz.X-w)/2, pos.Y), Max: image.Pt(pos.X+(sz.X+w)/2, pos.Y+sz.Y)}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	size := r.Size()
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &p.clickTag)
	pointer.CursorPointer.Add(gtx.Ops)
	area.Pop()
	theme.Fill(gtx, th.Bg, size)
	theme.Frame(gtx, th.Accent, size, gtx.Dp(2))
	fg := gtx
	fg.Constraints = layout.Exact(size)
	th.TextWeight(fg, i18n.T("Click here"), text.Middle, th.FgDim, font.Normal)
	p.clickRect = r.Add(base)
}
