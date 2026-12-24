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
// is not found, not reachable or denied (app.Lister.Missing).
type missingNotice struct {
	btns    [len(missingButtons)]widget.Button
	enabled [len(missingButtons)]bool // of the last layout; a greyed out button does nothing
	btnsAt  image.Point               // top left of the buttons in the list area (tests)
}

// missingButton is a button of the notice and its command.
type missingButton struct{ label, line string }

// missingButtons are the buttons of the notice. The first deniedButtons are
// only there for a denied location (missingFirst).
var missingButtons = [...]missingButton{
	{"Open as admin", "Go ADMIN"}, {"Grant access…", "Go GRANT"},
	{"Retry", "Go REFRESH"}, {"Go up", "Go UP"}, {"Close tab", "Tab CLOSE"},
}

const deniedButtons = 2

// missingFirst is the first of missingButtons in the notice of l, the main
// one.
func missingFirst(l *app.Lister) int {
	if l.Denied && l.OpenAdmin != nil {
		return 0
	}
	return deniedButtons
}

// missingLabels are the labels of the buttons in the notice of l.
func missingLabels(l *app.Lister) []string {
	var s []string
	for _, b := range missingButtons[missingFirst(l):] {
		s = append(s, b.label)
	}
	return s
}

// missingIconSize is the size of the icon of the notice.
const missingIconSize = 48

// missingTitle is the title of the notice of l.
func missingTitle(l *app.Lister) string {
	switch {
	case l.Unreachable != "":
		return app.UnreachableTitle(l.Path)
	case l.Denied:
		return "Access denied"
	}
	return "Folder not found"
}

// missingIcon is the theme icon of the notice of l (Unreachable has one of
// the shell).
func missingIcon(l *app.Lister) string {
	if l.Denied {
		return uiicons.ListDenied
	}
	return uiicons.ListMissing
}

// missingReason is the reason line of the notice of l: why it is not
// reachable or administrator rights did not help, the target of a broken
// link, or the link that led to a denied folder; "" for none.
func missingReason(l *app.Lister) string {
	switch {
	case l.DeniedAdmin:
		return "Administrator rights are not enough"
	case l.AdminError != "":
		return "No administrator rights: " + l.AdminError
	case l.DeniedLink != "":
		return "Opened through the link " + l.DeniedLink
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
	first := missingFirst(p.l)
	for i, b := range missingButtons {
		n.enabled[i] = i >= first && !u.commandDisabled(x, b.line)
	}
	for i := range n.btns {
		// Clicks before the layout: it drops those not taken yet.
		if n.btns[i].Clicked(gtx) && n.enabled[i] {
			u.runReported(gtx, x, missingButtons[i].line)
			gtx.Execute(op.InvalidateCmd{})
		}
	}

	pad, row := gtx.Dp(th.Pad), gtx.Dp(th.RowHeight)
	icon := gtx.Dp(missingIconSize)
	size := gtx.Constraints.Max
	header := p.tv.list.HeaderHeight()
	w := max(size.X-2*pad, 0)
	unreachable := p.l.Unreachable != ""
	title, reason := missingTitle(p.l), missingReason(p.l)
	labels := missingLabels(p.l)
	bw := min(widget.ButtonsWidth(gtx, th, labels), w)
	bh := widget.ButtonsHeight(gtx, th, labels, bw)
	lines := 2
	if reason != "" {
		lines++
	}
	// icon, gap, title, path (, reason), gap, buttons
	h := icon + pad + lines*row + 2*pad + bh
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
		widget.UIIcon(gtx, th, missingIcon(p.l), th.FgDim, icon)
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
	n.btnsAt = image.Pt((size.X-bw)/2, y)
	at(n.btnsAt.X, y, bw, bh, func(gtx layout.Context) {
		widget.ButtonsWrapped(gtx, th, labels, n.btns[first:], 0, n.enabled[first:])
	})
}
