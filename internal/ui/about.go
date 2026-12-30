package ui

import (
	"image"
	"image/color"
	"math"
	"strings"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/version"
)

// The buttons of the About dialog.
const (
	aboutCopy = iota
	aboutGitHub
	aboutOK
)

// aboutTip is the title of the About dialog and the tooltip of the About
// button of the panel "Settings".
const aboutTip = i18n.Msg("About DuxNav")

// aboutView is the state of the body of the About dialog.
type aboutView struct {
	link   dwidget.Button  // the link to the repository
	linkAt image.Rectangle // where it was drawn, in the body

	// The line of the check for new versions (V1b) and its links.
	status                     string // of the last layout (tests)
	statusBad                  bool
	check, news, install       dwidget.Button
	checkAt, newsAt, installAt image.Rectangle // in the body; empty without
	installText                string          // "Update" or "Restart now"
}

func registerAboutCommand(r *command.Registry[*cmdCtx]) {
	r.Register(command.Spec[*cmdCtx]{
		Name: "About",
		Run: func(c *cmdCtx, _ command.Args) error {
			c.u.showAbout()
			return nil
		},
	})
}

// aboutLink is the text of the link to the repository.
var aboutLink = strings.TrimPrefix(version.Repo, "https://")

// aboutLines are the lines of the About dialog below name and tagline:
// version, build, link and copyright.
func aboutLines() []string {
	return []string{
		i18n.Tf("Version %s", version.Version()),
		version.GoVersion() + " · " + version.Target(),
		aboutLink,
		version.Copyright + " · " + version.License, //i18n:skip names
	}
}

// showAbout shows the About dialog: Copy puts the version and the platform
// on the clipboard, GitHub and the link open the repository in the
// browser.
func (u *Window) showAbout() {
	d := dwidget.Dialog{Title: i18n.T(aboutTip), Body: u.aboutBody,
		Buttons: []string{i18n.T("Copy"), "GitHub", i18n.T("OK")}, Cancel: aboutOK} //i18n:skip a name
	u.ask(d, aboutOK, func(r dwidget.DialogResult) {
		switch r.Button {
		case aboutCopy:
			u.clipNext = version.Summary() // written by dialogUpdate
		case aboutGitHub:
			u.openRepo()
		}
	})
}

// closeAbout closes the About dialog if it is open, for a dialog that
// follows from its link Update or Restart now: that one would wait unseen
// until About is closed. Not while the dialog is drawn. No other dialog has a
// body; its title may be in the language before.
func (u *Window) closeAbout() {
	if u.dlg.IsOpen() && u.dlg.Body != nil {
		u.dlg.Close()
		u.dlgDone = nil
	}
}

// openRepo opens the repository in the browser, off the UI thread
// (ShellExecute may block).
func (u *Window) openRepo() {
	go func() {
		if err := app.OpenURL(version.Repo); err != nil {
			u.post(func() { u.showError("GitHub", i18n.ErrText(err)) }) //i18n:skip a name
		}
	}()
}

// aboutBody draws the body of the About dialog, centred: logo, name,
// tagline, version, build, link, a rule and the copyright.
func (u *Window) aboutBody(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	v := &u.about
	if v.link.Clicked(gtx) {
		u.openRepo()
	}
	if v.check.Clicked(gtx) {
		u.startUpdateCheck(true)
	}
	if v.news.Clicked(gtx) {
		u.runButton(gtx, "Update PAGE")
	}
	if v.install.Clicked(gtx) {
		// May close this dialog, so not while it is drawn.
		u.post(func() { u.runButton(layout.Context{}, "Update INSTALL") })
	}
	w := gtx.Constraints.Max.X
	lines := aboutLines()
	y := 0
	gap := func(dp unit.Dp) { y += gtx.Dp(dp) }
	// at draws f, sized sz, centred at y and moves below it.
	at := func(sz image.Point, f func(gtx layout.Context)) image.Rectangle {
		r := image.Rectangle{Min: image.Pt((w-sz.X)/2, y), Max: image.Pt((w-sz.X)/2+sz.X, y+sz.Y)}
		st := op.Offset(r.Min).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(sz)
		f(g)
		st.Pop()
		y = r.Max.Y
		return r
	}
	// label draws s centred across the width, wrapped if need be.
	label := func(s string, size unit.Sp, c color.NRGBA, weight font.Weight) {
		l := material.Label(th.Theme, size, s)
		l.Color, l.Font.Weight, l.Alignment = c, weight, text.Middle
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, 1<<20)}
		st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		d := l.Layout(lgtx)
		st.Pop()
		y += d.Size.Y
	}

	logo := gtx.Dp(64)
	at(image.Pt(logo, logo), func(gtx layout.Context) { drawLogo(gtx.Ops, logo) })
	gap(10)
	label("DuxNav", th.TextSize*1.8, th.Fg, font.Bold) //i18n:skip a name
	label(i18n.T(version.Tagline), th.TextSize, th.FgDim, font.Normal)
	gap(16)
	label(lines[0], th.TextSize, th.Fg, font.Normal)
	label(lines[1], th.TextSize, th.FgDim, font.Normal)
	gap(10)
	status, bad, canCheck, news := u.updateStatus()
	v.status, v.statusBad = status, bad
	c := th.FgDim
	if bad {
		c = th.Error
	}
	label(status, th.TextSize, c, font.Normal)
	var links []aboutLinkItem
	v.installText = ""
	if s, ok := u.updateAction(); ok {
		v.installText = s
		links = append(links, aboutLinkItem{s, &v.install})
	}
	if news {
		links = append(links, aboutLinkItem{i18n.T(whatsNew), &v.news})
	}
	if canCheck {
		links = append(links, aboutLinkItem{i18n.T("Check now"), &v.check})
	}
	v.newsAt, v.checkAt, v.installAt = image.Rectangle{}, image.Rectangle{}, image.Rectangle{}
	if len(links) > 0 {
		rs := u.aboutLinksLayout(gtx, th, w, y, links)
		for i, l := range links {
			switch l.btn {
			case &v.news:
				v.newsAt = rs[i]
			case &v.install:
				v.installAt = rs[i]
			default:
				v.checkAt = rs[i]
			}
			y = max(y, rs[i].Max.Y)
		}
	}
	gap(10)
	v.linkAt = u.aboutLinksLayout(gtx, th, w, y, []aboutLinkItem{{aboutLink, &v.link}})[0]
	y = v.linkAt.Max.Y
	gap(16)
	at(image.Pt(w, max(gtx.Dp(1), 1)), func(gtx layout.Context) { theme.Fill(gtx, th.Border, gtx.Constraints.Max) })
	gap(10)
	label(lines[3], th.TextSize*0.9, th.FgDim, font.Normal)
	return layout.Dimensions{Size: image.Pt(w, y)}
}

// aboutLinkItem is a link of the About dialog.
type aboutLinkItem struct {
	text string
	btn  *dwidget.Button
}

// aboutLinksLayout draws links side by side, centred at y of a body w
// wide: in the accent colour, underlined under the pointer, with the hand
// cursor. It returns where each was drawn.
func (u *Window) aboutLinksLayout(gtx layout.Context, th *theme.Theme, w, y int, links []aboutLinkItem) []image.Rectangle {
	type laid struct {
		call op.CallOp
		d    layout.Dimensions
	}
	ls := make([]laid, len(links))
	gapX, total := gtx.Dp(24), 0
	for i, k := range links {
		l := material.Label(th.Theme, th.TextSize, k.text)
		l.Color, l.MaxLines = th.Accent, 1
		m := op.Record(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(w, 1<<20)}
		ls[i].d = l.Layout(lgtx)
		ls[i].call = m.Stop()
		total += ls[i].d.Size.X
	}
	total += gapX * (len(links) - 1)
	x := (w - total) / 2
	rs := make([]image.Rectangle, len(links))
	for i, k := range links {
		d, call, c := ls[i].d, ls[i].call, k.btn
		r := image.Rectangle{Min: image.Pt(x, y)}
		r.Max = r.Min.Add(d.Size)
		x = r.Max.X + gapX
		st := op.Offset(r.Min).Push(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Exact(d.Size)
		c.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
			pointer.CursorPointer.Add(gtx.Ops)
			call.Add(gtx.Ops)
			if hot, _ := c.Look(true); hot {
				uy := d.Size.Y - d.Baseline + max(gtx.Dp(2), 1)
				ust := op.Offset(image.Pt(0, uy)).Push(gtx.Ops)
				theme.Fill(gtx, th.Accent, image.Pt(d.Size.X, max(gtx.Dp(1), 1)))
				ust.Pop()
			}
			return layout.Dimensions{Size: d.Size}
		})
		st.Pop()
		rs[i] = r
	}
	return rs
}

// The colours of the logo, as in assets/icon/duxnav.svg and cmd/genicon.
var (
	logoBG      = color.NRGBA{0x6D, 0x28, 0xD9, 0xFF}
	logoPane    = color.NRGBA{0xFF, 0xFF, 0xFF, 0xFF}
	logoBowl    = color.NRGBA{0xFB, 0xBF, 0x24, 0xFF}
	logoChevron = color.NRGBA{0x6D, 0x28, 0xD9, 0xFF}
)

// drawLogo draws the application icon px wide and high: the geometry of
// assets/icon/duxnav.svg on its 180×180 grid.
func drawLogo(ops *op.Ops, px int) {
	s := float32(px) / 180
	pt := func(x, y float32) f32.Point { return f32.Pt(x*s, y*s) }
	rrect := func(x0, y0, x1, y1, r float32, c color.NRGBA) {
		rr := clip.RRect{Rect: image.Rect(int(x0*s+0.5), int(y0*s+0.5), int(x1*s+0.5), int(y1*s+0.5))}
		rr.NW, rr.NE, rr.SE, rr.SW = int(r*s+0.5), int(r*s+0.5), int(r*s+0.5), int(r*s+0.5)
		paint.FillShape(ops, c, rr.Op(ops))
	}
	rrect(0, 0, 180, 180, 40, logoBG)
	rrect(40, 40, 84, 140, 9, logoPane)

	// The bowl: M92 40 H98, a half circle of radius 50 around (98, 90) to
	// (98, 140), H92, closed.
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(pt(92, 40))
	p.LineTo(pt(98, 40))
	const steps = 48
	for i := 1; i <= steps; i++ {
		a := math.Pi * float64(i) / steps
		p.LineTo(pt(98+50*float32(math.Sin(a)), 90-50*float32(math.Cos(a))))
	}
	p.LineTo(pt(92, 140))
	p.Close()
	paint.FillShape(ops, logoBowl, clip.Outline{Path: p.End()}.Op())

	// The chevron: a polyline 12 wide with round caps and join.
	var c clip.Path
	c.Begin(ops)
	c.MoveTo(pt(108, 72))
	c.LineTo(pt(130, 90))
	c.LineTo(pt(108, 108))
	paint.FillShape(ops, logoChevron, clip.Stroke{Path: c.End(), Width: 12 * s}.Op())
	for _, q := range []f32.Point{pt(108, 72), pt(130, 90), pt(108, 108)} {
		var d clip.Path // a disc of radius 6: the round cap or join
		d.Begin(ops)
		const n = 24
		for i := range n {
			a := 2 * math.Pi * float64(i) / n
			at := q.Add(f32.Pt(6*s*float32(math.Cos(a)), 6*s*float32(math.Sin(a))))
			if i == 0 {
				d.MoveTo(at)
			} else {
				d.LineTo(at)
			}
		}
		d.Close()
		paint.FillShape(ops, logoChevron, clip.Outline{Path: d.End()}.Op())
	}
}

// aboutButton is the button of the title row of the panel "Settings" that
// shows the About dialog, with its tooltip kept inside room (in the
// coordinates of the button).
func aboutButton(gtx layout.Context, th *theme.Theme, c *dwidget.Button, tip *dwidget.Tooltip, room image.Rectangle) layout.Dimensions {
	sz := gtx.Constraints.Max
	c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		hot, pressed := c.Look(true)
		theme.ButtonFill(gtx, th, hot, pressed, sz)
		if !dwidget.UIIcon(gtx, th, uiicons.About, th.Fg, gtx.Dp(th.UIIcon)) {
			th.Text(gtx, "i", text.Middle, th.Fg) //i18n:skip in place of an icon
		}
		return layout.Dimensions{Size: sz}
	})
	key := 0
	if c.Hovered() && !c.Pressed() {
		key = 1
	}
	tip.Room = room
	tip.Layout(gtx, th, key, i18n.T(aboutTip), image.Rectangle{Max: sz})
	return layout.Dimensions{Size: sz}
}
