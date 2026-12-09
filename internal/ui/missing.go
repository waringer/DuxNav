package ui

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/icons"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// missingNotice is shown instead of the list while the location of a tab
// is not found (app.Lister.Missing).
type missingNotice struct {
	btns    [3]widget.Button
	enabled [3]bool     // of the last layout; a greyed out button does nothing
	btnsAt  image.Point // top left of the buttons in the list area (tests)
}

// missingLabels are the buttons of the notice, missingLines their commands.
var (
	missingLabels = []string{"Retry", "Go up", "Close tab"}
	missingLines  = []string{"Go REFRESH", "Go UP", "Tab CLOSE"}
)

// missingIconSize is the size of the icon of the notice.
const missingIconSize = 48

// missingReason is the reason line of the notice of l: why it is not
// reachable, or the target of a broken link; "" for none.
func missingReason(l *app.Lister) string {
	switch {
	case l.Unreachable != "":
		return l.Unreachable
	case l.BrokenLink != "":
		return "The link target " + l.BrokenLink + " does not exist"
	}
	return ""
}

// layoutMissing handles the buttons of the notice of pane p and draws it
// centred over the (empty) list, below its header; the list keeps focus
// and keys. Nothing without Missing.
func (u *Window) layoutMissing(gtx layout.Context, p paneParts) {
	if !p.l.Missing {
		return
	}
	th, n := u.th, &p.tv.missing
	x := cmdTarget{p: p}
	for i, line := range missingLines {
		n.enabled[i] = !u.commandDisabled(x, line)
	}
	for i := range n.btns {
		// Clicks before the layout: it drops those not taken yet.
		if n.btns[i].Clicked(gtx) && n.enabled[i] {
			u.runReported(gtx, x, missingLines[i])
			gtx.Execute(op.InvalidateCmd{})
		}
	}

	pad, row, bar := gtx.Dp(th.Pad), gtx.Dp(th.RowHeight), gtx.Dp(th.BarHeight)
	icon := gtx.Dp(missingIconSize)
	size := gtx.Constraints.Max
	header := p.tv.list.HeaderHeight()
	w := max(size.X-2*pad, 0)
	unreachable := p.l.Unreachable != ""
	title, reason := "Folder not found", missingReason(p.l)
	if unreachable {
		title = app.UnreachableTitle(p.l.Path)
	}
	lines := 2
	if reason != "" {
		lines++
	}
	// icon, gap, title, path (, reason), gap, buttons
	h := icon + pad + lines*row + 2*pad + bar
	y := header + max((size.Y-header-h)/2, pad)

	at := func(x, y, w, h int, f func(gtx layout.Context)) {
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(max(w, 0), h))
		f(g)
		st.Pop()
	}
	at(0, y, size.X, icon, func(gtx layout.Context) {
		if unreachable {
			// The shell's disconnected drive (red X), like Explorer; nothing
			// until the icon cache has it.
			if img, ok := u.icons.Icon(icons.DisconnectedDrive, icon); ok {
				defer op.Offset(image.Pt((gtx.Constraints.Max.X-icon)/2, 0)).Push(gtx.Ops).Pop()
				defer clip.Rect{Max: image.Pt(icon, icon)}.Push(gtx.Ops).Pop()
				img.Add(gtx.Ops)
				paint.PaintOp{}.Add(gtx.Ops)
			}
			return
		}
		widget.UIIcon(gtx, th, uiicons.ListMissing, th.FgDim, icon)
	})
	y += icon + pad
	at(pad, y, w, row, func(gtx layout.Context) {
		th.TextWeight(gtx, title, text.Middle, th.Fg, font.Bold)
	})
	y += row
	at(pad, y, w, row, func(gtx layout.Context) {
		th.Text(gtx, p.l.Path, text.Middle, th.FgDim)
	})
	y += row
	if reason != "" {
		at(pad, y, w, row, func(gtx layout.Context) {
			th.Text(gtx, reason, text.Middle, th.FgDim)
		})
		y += row
	}
	y += 2 * pad
	bw := min(widget.ButtonsWidth(gtx, th, missingLabels), w)
	n.btnsAt = image.Pt((size.X-bw)/2, y)
	at(n.btnsAt.X, y, bw, bar, func(gtx layout.Context) {
		widget.ButtonsFramed(gtx, th, missingLabels, n.btns[:], 0, n.enabled[:])
	})
}
