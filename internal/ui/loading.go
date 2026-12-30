package ui

import (
	"image"
	"path/filepath"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// Loading indicator of a lister (F1g): a running bar below the column
// header, while the old location is still shown a scrim with "Opening …",
// and a mark on the tab. While the system does not answer opening a file or
// starting a program (F1h8a): the bar and the mark, later a text without
// scrim – it may also be waiting for an answer of the user (UAC). While DuxNav
// copies a file to open it (A1d2) the text comes with the bar. The same
// for a command that checks something in the background (F11k), sooner.
const (
	loadBarHeight unit.Dp = 3
	loadBarPeriod         = 1200 * time.Millisecond // one run of the segment
	loadFrame             = 33 * time.Millisecond   // redraw while it moves

	openBarAfter  = 2 * time.Second
	openTextAfter = 10 * time.Second

	waitTextAfter = 2 * time.Second
)

// loadingState is the indicator of a tab: when a redraw at the threshold
// was asked for, and what the last layout showed (tests).
type loadingState struct {
	woken     time.Time // load start a redraw at the threshold was asked for
	openWoken time.Time // same for the start of opening
	waitWoken time.Time // same for the start of a command (waitShown)
	bar       bool
	opening   string
	unopened  string          // the text about opening a file
	copying   string          // the text about copying it first (OpenCopy)
	waiting   string          // the text about a command
	text      string          // the text in the box
	box       image.Rectangle // behind it, in the list area
}

// loadShown reports whether l has been loading for busyCursorDelay at now;
// before that it asks for a redraw at the threshold, once per load (a
// timer: InvalidateCmd{At} replays events).
func (u *Window) loadShown(l *app.Lister, now time.Time) bool {
	if !l.Loading {
		return false
	}
	start := l.LoadStart()
	if rest := start.Add(busyCursorDelay).Sub(now); rest > 0 {
		if s := &u.view(l).loading; !s.woken.Equal(start) {
			s.woken = start
			u.wakeAfter(rest)
		}
		return false
	}
	return true
}

// openShown returns what the system has not opened for openBarAfter at now
// and since when it was asked to; like loadShown.
func (u *Window) openShown(l *app.Lister, now time.Time) (path string, start time.Time, ok bool) {
	path, start, ok = l.Unopened()
	if !ok {
		return "", time.Time{}, false
	}
	if rest := start.Add(openBarAfter).Sub(now); rest > 0 {
		if s := &u.view(l).loading; !s.openWoken.Equal(start) {
			s.openWoken = start
			u.wakeAfter(rest)
		}
		return "", time.Time{}, false
	}
	return path, start, true
}

// tabItem is the tab of l in the tab bar, with the loading mark.
func (u *Window) tabItem(gtx layout.Context, l *app.Lister) widget.TabItem {
	_, _, opening := u.openShown(l, gtx.Now)
	_, waiting := u.waitShown(l, gtx.Now, nil)
	return widget.TabItem{Label: tabLabel(l.Path, u.settings.Tabs.DriveInLabel()), Lock: widget.TabLock(l.Lock), Icon: u.locationIcon(l.Path), Busy: u.loadShown(l, gtx.Now) || opening || waiting, Question: u.tabAsking(l)}
}

// layoutLoading draws the indicator of pane p over its list, below the
// header. It only draws: clicks and keys reach the list. A command of the
// open command or prompt bar shows there.
func (u *Window) layoutLoading(gtx layout.Context, p paneParts) {
	s := &p.tv.loading
	s.bar, s.opening, s.unopened, s.copying, s.waiting = false, "", "", "", ""
	s.text, s.box = "", image.Rectangle{}
	th := u.th
	size := gtx.Constraints.Max
	header := p.tv.list.HeaderHeight()
	var start time.Time // of the run of the bar
	path, since, opening := u.openShown(p.l, gtx.Now)
	cmd, waiting := u.waitShown(p.l, gtx.Now, u.barRun(p.tv))
	switch {
	case u.loadShown(p.l, gtx.Now):
		start = p.l.LoadStart()
		if target, ok := p.l.Opening(); ok {
			s.opening = target
			r := clip.Rect{Min: image.Pt(0, header), Max: size}.Push(gtx.Ops)
			paint.ColorOp{Color: th.Overlay}.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			r.Pop()
			u.loadingBox(gtx, s, header, i18n.Tf("Opening %s…", target))
		}
	case opening:
		start = since
		if done, total, ok := p.l.Copying(); ok {
			s.copying = i18n.Tf("Copying %s: %s of %s…", filepath.Base(path), app.FormatSize(done), app.FormatSize(total))
			u.loadingBox(gtx, s, header, s.copying)
		} else if gtx.Now.Sub(since) >= openTextAfter {
			s.unopened = i18n.Tf("Windows has not opened %s yet…", filepath.Base(path))
			u.loadingBox(gtx, s, header, s.unopened)
		}
	case waiting:
		start = cmd.start
		if gtx.Now.Sub(start) >= waitTextAfter {
			s.waiting = i18n.Tf("Running %s…", cmd.line)
			u.loadingBox(gtx, s, header, s.waiting)
		}
	default:
		return
	}
	s.bar = true
	h := gtx.Dp(loadBarHeight)
	w := size.X
	seg := w * 3 / 10
	// The segment runs in from the left and out at the right.
	phase := float32(gtx.Now.Sub(start)%loadBarPeriod) / float32(loadBarPeriod)
	x := int(phase*float32(w+seg)) - seg
	r := clip.Rect{Min: image.Pt(max(x, 0), header), Max: image.Pt(min(x+seg, w), header+h)}.Push(gtx.Ops)
	paint.ColorOp{Color: th.Accent}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	r.Pop()
	u.wakeAfter(loadFrame)
}

// loadingBox draws msg in the middle of the list below header, on a solid
// box with a frame: over the rows it would be hard to read. s keeps the text
// and the place of the box.
func (u *Window) loadingBox(gtx layout.Context, s *loadingState, header int, msg string) {
	th, size := u.th, gtx.Constraints.Max
	pad, row := gtx.Dp(th.Pad), gtx.Dp(th.RowHeight)
	bw := min(th.TextWidth(gtx, msg)+4*pad, max(size.X-2*pad, 0))
	bh := row + 2*pad
	box := image.Rectangle{Min: image.Pt((size.X-bw)/2, header+max((size.Y-header-bh)/2, 0))}
	box.Max = box.Min.Add(image.Pt(bw, bh))
	st := op.Offset(box.Min).Push(gtx.Ops)
	theme.Fill(gtx, th.Bar, box.Size())
	theme.Frame(gtx, th.Border, box.Size(), max(gtx.Dp(1), 1))
	g := gtx
	g.Constraints = layout.Exact(image.Pt(max(bw-2*pad, 0), row))
	ts := op.Offset(image.Pt(pad, pad)).Push(gtx.Ops)
	th.Text(g, msg, text.Middle, th.Fg)
	ts.Pop()
	st.Pop()
	s.text, s.box = msg, box
}
