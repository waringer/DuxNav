package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// filterBanner is the line "Filter active" above the list of search results
// whose tab has an advanced filter, which hides hits.
type filterBanner struct {
	clear, edit widget.Button

	// Of the last layout, relative to the banner (tests); empty without.
	text                string
	clearRect, editRect image.Rectangle
}

// bannerMinText is the width the text of the banner keeps: buttons that
// would leave it less are not shown.
const bannerMinText unit.Dp = 160

// filterBannerShown reports whether the tab of l shows the banner.
func (u *Window) filterBannerShown(l *app.Lister) bool {
	return app.IsSearch(l.Path) && !l.Missing && !l.AdvFilter().Empty() && u.settings.Tabs.ShowFilterBanner()
}

// filterBannerEvents handles the buttons of the banner of p, before the
// layout: the banner goes in the same frame.
func (u *Window) filterBannerEvents(gtx layout.Context, p paneParts) {
	b := &p.tv.banner
	if !u.filterBannerShown(p.l) {
		return
	}
	x := cmdTarget{p: p}
	switch {
	case b.clear.Clicked(gtx):
		u.runReported(gtx, x, "Filter CLEAR")
		u.focusList = true // the button with the focus goes
	case b.edit.Clicked(gtx):
		u.runReported(gtx, x, "Filter PANEL")
	default:
		return
	}
	gtx.Execute(op.InvalidateCmd{})
}

// layoutFilterBanner draws the banner of p; nothing if it has none.
func (u *Window) layoutFilterBanner(gtx layout.Context, p paneParts) layout.Dimensions {
	b, th := &p.tv.banner, u.th
	b.text, b.clearRect, b.editRect = "", image.Rectangle{}, image.Rectangle{}
	if !u.filterBannerShown(p.l) {
		return layout.Dimensions{}
	}
	b.text = i18n.Tf("Filter active: %s", u.filterLabel(p.l.AdvFilter()))
	w, h := gtx.Constraints.Max.X, gtx.Dp(th.BarHeight)
	size := image.Pt(w, h+1)
	theme.Fill(gtx, th.Bar, size)
	at := func(r image.Rectangle, f func(gtx layout.Context)) {
		st := op.Offset(r.Min).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(r.Size())
		f(g)
		st.Pop()
	}
	at(image.Rect(0, h, w, h+1), func(gtx layout.Context) { theme.Fill(gtx, th.Border, gtx.Constraints.Max) })

	// From the right: Clear, then Edit left of it, as far as the text
	// keeps its width.
	pad, left, right := gtx.Dp(th.Pad), h, w
	button := func(label string) image.Rectangle {
		bw := widget.ButtonsWidth(gtx, th, []string{label})
		if right-pad-bw-left < gtx.Dp(bannerMinText) {
			return image.Rectangle{}
		}
		r := image.Rect(right-pad-bw, 2, right-pad, h-2)
		right = r.Min.X
		return r
	}
	b.clearRect = button(i18n.T("Clear filter"))
	if !b.clearRect.Empty() {
		b.editRect = button(i18n.T("Edit filter…"))
	}
	at(image.Rect(0, 0, h, h), func(gtx layout.Context) {
		if !widget.UIIcon(gtx, th, uiicons.ListFilter, th.Accent, gtx.Dp(th.UIIcon)) {
			th.Text(gtx, "⚠", text.Middle, th.Accent)
		}
	})
	at(image.Rect(left, 0, max(right-pad, left), h), func(gtx layout.Context) { th.Text(gtx, b.text, text.Start, th.Fg) })
	if !b.clearRect.Empty() {
		at(b.clearRect, func(gtx layout.Context) { focusButton(gtx, th, &b.clear, i18n.T("Clear filter"), true) })
	}
	if !b.editRect.Empty() {
		at(b.editRect, func(gtx layout.Context) { focusButton(gtx, th, &b.edit, i18n.T("Edit filter…"), true) })
	}
	return layout.Dimensions{Size: size}
}
