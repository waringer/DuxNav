package ui

import (
	"fmt"
	"image"
	"slices"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// Modes of the viewer (M10c3): Set VIEWERMODE, Shift+F3 and the buttons
// in its info line. A mode stays until another is chosen, also in the
// session.

// The modes of the viewer.
const (
	viewerModeAuto = "auto" // pictures as pictures, binary files as hex, else text
	viewerModeText = "text" // every file as text
	viewerModeHex  = "hex"  // every file as hex
)

var (
	viewerModes      = []string{viewerModeAuto, viewerModeText, viewerModeHex}
	viewerModeLabels = []i18n.Msg{"viewer\x04Auto", "viewer\x04Text", "viewer\x04Hex"}
)

// modeOf is the mode of v; viewerModeAuto if unset.
func (v *viewerView) modeOf() string {
	if slices.Contains(viewerModes, v.mode) {
		return v.mode
	}
	return viewerModeAuto
}

// setViewerMode sets the mode of the viewer (cycle: the one after the
// current, after the last the first) and opens it.
func (u *Window) setViewerMode(m string) {
	v := &u.viewer
	if m == settingCycle {
		i := slices.Index(viewerModes, v.modeOf())
		m = viewerModes[(i+1)%len(viewerModes)]
	}
	v.mode = m
	if !v.show {
		u.setViewerShown(true)
	}
	u.invalidate()
}

// viewerModeButtons are the buttons of the modes in the info line.
type viewerModeButtons [3]dwidget.Button

// layoutViewerInfo draws the info line of the viewer: info in the room
// left of the buttons of the modes at the right. A click on a button sets
// its mode; the list keeps the keyboard focus.
func (u *Window) layoutViewerInfo(gtx layout.Context, info string) {
	th, v := u.th, &u.viewer
	size := gtx.Constraints.Max
	for i := range v.modeBtn {
		if v.modeBtn[i].Clicked(gtx) {
			u.setViewerMode(viewerModes[i]) // a Clickable takes no focus: the list keeps it
		}
	}
	x := size.X
	cur := slices.Index(viewerModes, v.modeOf())
	for i := len(viewerModeLabels) - 1; i >= 0; i-- {
		b, label := &v.modeBtn[i], i18n.T(viewerModeLabels[i])
		w := th.TextWidth(gtx, label)
		x -= w
		st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(w, size.Y))
		b.Open = i == cur // drawn pressed
		b.Layout(g, func(gtx layout.Context) layout.Dimensions {
			hot, pressed := b.Look(true)
			theme.ButtonFill(gtx, th, hot, pressed, gtx.Constraints.Max)
			th.Text(gtx, label, text.Middle, th.Fg)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		st.Pop()
		v.modeRects[i] = image.Rect(x, 0, x+w, size.Y)
	}
	if info != "" {
		g := gtx
		g.Constraints = layout.Exact(image.Pt(max(x, 0), size.Y))
		th.Text(g, info, text.Middle, th.FgDim)
	}
}

// hexInfo is the info line of the hex view.
func hexInfo(name string, d *hexDoc) string {
	return fmt.Sprintf("%s  ·  %s  ·  %s", name, i18n.C("viewer", "Hex"), app.FormatSize(d.size))
}
