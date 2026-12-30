package ui

import (
	"image"
	"image/color"
	"path/filepath"
	"slices"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	gwidget "gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// Tabs of a job window.
const (
	tabProgress = iota
	tabErrors   // only while the job has errors
	tabQueue
	tabCount
)

// jobView is the content of a job window.
type jobView struct {
	tab                       int
	tabs                      [tabCount]widget.Button
	skip, pause, abort, close widget.Button
	retryBtn                  widget.Button
	list, errList             gwidget.List
	shownEnd                  int  // job whose errors were shown when it ended
	closed                    bool // Close was clicked; the caller closes the window
	// Retry failed was clicked; the caller starts the new job and binds the
	// window to it.
	retry bool

	// Reordering the Queue tab: a row is dragged, or moved by its ↑/↓
	// buttons (job.Queue.MoveQueued).
	queueTag int                       // pointer events of the queue list
	dragID   int                       // job pressed (0: none)
	dragY    float32                   // where it was pressed
	dragging bool                      // moved far enough to drag
	rowBtns  map[int]*[4]widget.Button // ↑, ↓, ▶ (start now) and × (cancel) per job ID
	// The row selected with the keyboard: its job, its place (taken when
	// the job leaves the queue) and whether to scroll it into view.
	queueSel  int
	queueIdx  int
	queueShow bool
	// The button of the selected row chosen with ← → (1-4: ↑ ↓ ▶ ×, 0: none),
	// pressed with Space.
	queueBtn int
	// Jobs started now (job.Queue.StartNow); the caller opens their windows.
	started []int

	// The question of the job (conflict, failure) is asked here rather than
	// in the main window, which this window covers.
	dlg      widget.Dialog
	asking   *jobQuestion // the question dlg shows
	answered any          // key of the question last answered here
	reg      *jobWindows  // shares answered questions with the main window; may be nil
	raise    bool         // a question came up: the caller brings the window to the front

	// Keyboard: keyTag has the focus unless the question has it; btnSel is
	// the selected button of the bottom row, chosen anew (jobRowDefault)
	// when the row changes between running and ended.
	keyTag    int
	btnSel    int
	btnsEnded bool
	btnsInit  bool
	bottom    []jobRowBtn // the bottom row of this frame (rowButtons)
}

// jobRowBtn is a button of the bottom row of a job window.
type jobRowBtn struct {
	c     *widget.Button
	label string
	alt   string // another label it may have: the button is wide enough for both
	on    bool
	press func()
}

// rowButtons are the buttons of the bottom row, left to right: Retry failed
// and Close once job i ended, else Skip, Pause and Abort.
func (v *jobView) rowButtons(q *job.Queue, i job.Info) []jobRowBtn {
	if i.State.Finished() {
		var b []jobRowBtn
		if canRetry(i) {
			b = append(b, jobRowBtn{c: &v.retryBtn, label: i18n.T("Retry failed"), on: true, press: func() { v.retry = true; logJobButton("RETRY", i.ID) }})
		}
		return append(b, jobRowBtn{c: &v.close, label: i18n.T("Close"), on: true, press: func() { v.closed = true }})
	}
	pause, other, press := i18n.T("Pause"), i18n.T("Resume"), func() { q.Pause(i.ID); logJobButton("PAUSE", i.ID) }
	if i.Paused {
		pause, other, press = other, pause, func() { q.Resume(i.ID); logJobButton("RESUME", i.ID) }
	}
	return []jobRowBtn{
		{c: &v.skip, label: i18n.T("Skip"), on: canSkip(i), press: func() { q.Skip(i.ID); logJobButton("SKIP", i.ID) }},
		{c: &v.pause, label: pause, alt: other, on: jobActive(i), press: press},
		{c: &v.abort, label: i18n.T("Abort"), on: jobActive(i), press: func() { q.Cancel(i.ID); logJobButton("ABORT", i.ID) }},
	}
}

// jobRowDefault is the button selected first: Close once the job ended,
// else Pause.
func jobRowDefault(btns []jobRowBtn, ended bool) int {
	if ended {
		return len(btns) - 1
	}
	return 1
}

// moveSel moves the selection of the bottom row by dir, over disabled
// buttons.
func (v *jobView) moveSel(btns []jobRowBtn, dir int) {
	n := len(btns)
	for k := 1; k <= n; k++ {
		if j := ((v.btnSel+dir*k)%n + n) % n; btns[j].on {
			v.btnSel = j
			return
		}
	}
}

// jobKeys are the keys of a job window (besides its question).
func (v *jobView) jobKeys() []event.Filter {
	f := func(n key.Name, opt key.Modifiers) event.Filter {
		return key.Filter{Focus: &v.keyTag, Name: n, Optional: opt}
	}
	return []event.Filter{
		key.FocusFilter{Target: &v.keyTag},
		f(key.NameLeftArrow, 0), f(key.NameRightArrow, 0),
		f(key.NameTab, key.ModShift|key.ModShortcut),
		f(key.NameReturn, 0), f(key.NameEnter, 0), f(key.NameSpace, 0),
		f(key.NameEscape, 0),
		f(key.NameUpArrow, key.ModShortcut), f(key.NameDownArrow, key.ModShortcut),
		f(key.NamePageUp, 0), f(key.NamePageDown, 0),
		f(key.NameHome, 0), f(key.NameEnd, 0),
		key.Filter{Focus: &v.keyTag, Name: key.NameReturn, Required: key.ModShortcut},
		key.Filter{Focus: &v.keyTag, Name: key.NameEnter, Required: key.ModShortcut},
		f(key.NameDeleteForward, 0),
	}
}

// handleKeys processes the keys of the window: the bottom row (← → Tab,
// Enter, Space), Esc closes the window, Ctrl+Tab changes the page, the
// arrows and page keys scroll the error list. On the Queue page they select
// a row instead (queueKey). It returns queue with the changes made.
func (v *jobView) handleKeys(gtx layout.Context, q *job.Queue, btns []jobRowBtn, errs int, queue []job.Info) []job.Info {
	queue = slices.Clone(queue)
	v.fixQueueSel(queue)
	for {
		ev, ok := gtx.Event(v.jobKeys()...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		if v.tab == tabQueue {
			var done bool
			if queue, done = v.queueKey(q, ke, queue); done {
				continue
			}
		}
		var l *gwidget.List
		if v.tab == tabErrors {
			l = &v.errList
		}
		if ke.Modifiers.Contain(key.ModShortcut) && ke.Name != key.NameTab {
			continue // Ctrl+↑ ↓ and Ctrl+Enter only act on queue rows
		}
		switch ke.Name {
		case key.NameLeftArrow:
			v.moveSel(btns, -1)
		case key.NameRightArrow:
			v.moveSel(btns, +1)
		case key.NameTab:
			back := ke.Modifiers.Contain(key.ModShift)
			switch {
			case ke.Modifiers.Contain(key.ModShortcut):
				v.tab = nextTab(v.tab, back, errs > 0)
			case back:
				v.moveSel(btns, -1)
			default:
				v.moveSel(btns, +1)
			}
		case key.NameReturn, key.NameEnter, key.NameSpace:
			if b := btns[v.btnSel]; b.on {
				b.press()
			}
		case key.NameEscape:
			v.closed = true // a running job goes on, as when closed by the mouse
		case key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd:
			if l != nil {
				scrollList(l, ke.Name)
			}
		}
	}
	return queue
}

// nextTab is the page after (or with back before) tab; Errors only exists
// while the job has errors.
func nextTab(tab int, back, errs bool) int {
	for range tabCount {
		if back {
			tab = (tab + tabCount - 1) % tabCount
		} else {
			tab = (tab + 1) % tabCount
		}
		if tab != tabErrors || errs {
			return tab
		}
	}
	return tab
}

// scrollList scrolls l by a row, a page or to an end.
func scrollList(l *gwidget.List, k key.Name) {
	page := float32(max(l.Position.Count-1, 1))
	switch k {
	case key.NameUpArrow:
		l.ScrollBy(-1)
	case key.NameDownArrow:
		l.ScrollBy(1)
	case key.NamePageUp:
		l.ScrollBy(-page)
	case key.NamePageDown:
		l.ScrollBy(page)
	case key.NameHome:
		l.ScrollTo(0)
	case key.NameEnd:
		l.ScrollBy(1 << 20)
	}
}

// askQuestion shows the question job i waits for, closes one it no longer
// waits for and passes answers to q.
func (v *jobView) askQuestion(gtx layout.Context, q *job.Queue, i job.Info) {
	if r, ok := v.dlg.Update(gtx); ok && v.asking != nil {
		if v.reg != nil {
			v.reg.markAnswered(v.asking.key)
		}
		v.asking.answer(q, r)
		v.answered = v.asking.key
		v.asking = nil
	}
	cur, ok := questionOf(i)
	if v.asking != nil && (!ok || cur.key != v.asking.key) {
		v.dlg.Close() // cancelled, ended or answered elsewhere
		v.asking = nil
	}
	if v.asking != nil || !ok || cur.key == v.answered || (v.reg != nil && v.reg.isAnswered(cur.key)) {
		return
	}
	v.asking = &cur
	v.dlg.Title, v.dlg.Text, v.dlg.Buttons = cur.dlg.Title, cur.dlg.Text, cur.dlg.Buttons
	v.dlg.Cancel, v.dlg.Option, v.dlg.Checked, v.dlg.Input = cur.dlg.Cancel, cur.dlg.Option, false, false
	v.dlg.OptionKey, v.dlg.AllMods, v.dlg.Options = cur.dlg.OptionKey, cur.dlg.AllMods, cur.dlg.Options
	v.dlg.Show(cur.def)
	v.raise = true
}

// Layout draws the tabs and the page of job i (queue: jobs waiting behind
// it) and handles the buttons. When a job ends with errors, the Errors tab
// comes up once.
func (v *jobView) Layout(gtx layout.Context, th *theme.Theme, q *job.Queue, i job.Info, queue []job.Info) layout.Dimensions {
	for k := range v.tabs {
		if v.tabs[k].Clicked(gtx) {
			v.tab = k
		}
	}
	ended := i.State.Finished()
	btns := v.rowButtons(q, i)
	v.bottom = btns
	if !v.btnsInit || v.btnsEnded != ended || v.btnSel >= len(btns) {
		v.btnsInit, v.btnsEnded, v.btnSel = true, ended, jobRowDefault(btns, ended)
	}
	for _, b := range btns {
		if b.c.Clicked(gtx) && b.on {
			b.press()
		}
	}
	queue = v.handleKeys(gtx, q, btns, len(i.Errors), queue)
	v.askQuestion(gtx, q, i)
	// The window has the keys unless the question has them: at the start
	// and again after each answer. Not while the question is open, it set
	// its own focus this frame. Nothing else in the window takes the focus.
	if !v.dlg.IsOpen() && !gtx.Focused(&v.keyTag) {
		gtx.Execute(key.FocusCmd{Tag: &v.keyTag})
		gtx.Execute(op.InvalidateCmd{}) // deliver it
	}
	if failed(i) && v.shownEnd != i.ID {
		v.shownEnd, v.tab = i.ID, tabErrors
	}
	if v.tab == tabErrors && len(i.Errors) == 0 {
		v.tab = tabProgress
	}

	size := gtx.Constraints.Max
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &v.keyTag)
	area.Pop()
	theme.Fill(gtx, th.Bg, size)
	tabH := gtx.Dp(th.BarHeight)
	v.layoutTabs(gtx, th, len(i.Errors), len(queue), tabH)

	st := op.Offset(image.Pt(0, tabH)).Push(gtx.Ops)
	pgtx := gtx
	pgtx.Constraints = layout.Exact(image.Pt(size.X, max(size.Y-tabH, 0)))
	switch v.tab {
	case tabProgress:
		v.layoutProgress(pgtx, th, i)
	case tabErrors:
		v.layoutErrors(pgtx, th, i)
	default:
		v.layoutQueue(pgtx, th, q, queue)
	}
	st.Pop()
	v.dlg.Layout(gtx, th)
	return layout.Dimensions{Size: size}
}

func (v *jobView) layoutTabs(gtx layout.Context, th *theme.Theme, errs, queued, h int) {
	w := gtx.Constraints.Max.X
	theme.Fill(gtx, th.Bar, image.Pt(w, h))
	labels := [tabCount]string{i18n.T("Progress"), i18n.Tf("Errors (%d)", errs), i18n.Tf("Queue (%d)", queued)}
	x := 0
	for k, l := range labels {
		if k == tabErrors && errs == 0 {
			continue
		}
		tw := th.TextWidth(gtx, l) + gtx.Dp(12)
		st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Exact(image.Pt(tw, h))
		v.tabs[k].Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
			sz := gtx.Constraints.Max
			hot, pressed := v.tabs[k].Look(k != v.tab) // the current tab: neither
			bg, fg := theme.ButtonBg(th, th.Bar, hot, pressed), th.FgDim
			if k == v.tab {
				bg, fg = th.Bg, th.Fg
			}
			theme.Fill(gtx, bg, sz)
			if k == v.tab {
				theme.Fill(gtx, th.Accent, image.Pt(sz.X, gtx.Dp(2)))
			}
			th.Text(gtx, l, text.Middle, fg)
			return layout.Dimensions{Size: sz}
		})
		st.Pop()
		x += tw
	}
}

// layoutProgress draws the Progress page:
//
//	From:  C:\src\file.mkv
//	To:    D:\dest
//
//	Current item:  file.mkv
//	[=====                         ]
//	                      387 MB / 14.8 GB
//	0 / 1 items       00:31 elapsed   05:56 remaining
//	[==                            ]
//	waiting for your answer
//	[Pause]                                 [Abort]
func (v *jobView) layoutProgress(gtx layout.Context, th *theme.Theme, i job.Info) {
	size := gtx.Constraints.Max
	rh := gtx.Dp(th.RowHeight)
	m := gtx.Dp(8) // outer margin
	barH := gtx.Dp(14)
	w := max(size.X-2*m, 0)
	fromLabel, toLabel := i18n.T("From:"), i18n.T("To:")
	labelW := textsWidth(gtx, th, fromLabel, toLabel)

	at := func(x, y int, sz image.Point, f func(gtx layout.Context)) {
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Exact(sz)
		f(cgtx)
		st.Pop()
	}
	textAt := func(x, y, width int, s string, align text.Alignment, c color.NRGBA) {
		at(x, y, image.Pt(max(width, 0), rh), func(gtx layout.Context) { th.Text(gtx, s, align, c) })
	}
	bar := func(y int, frac float64) {
		at(m, y, image.Pt(w, barH), func(gtx layout.Context) {
			sz := gtx.Constraints.Max
			theme.Fill(gtx, th.MeterBg, sz)
			theme.Fill(gtx, th.Accent, image.Pt(int(float64(sz.X)*min(max(frac, 0), 1)), sz.Y))
			theme.Frame(gtx, th.Border, sz, gtx.Dp(1))
		})
	}

	y := m
	from, to := jobFromTo(i.Spec)
	textAt(m, y, labelW, fromLabel, text.Start, th.FgDim)
	textAt(m+labelW, y, w-labelW, from, text.Start, th.Fg)
	y += rh
	if to != "" {
		textAt(m, y, labelW, toLabel, text.Start, th.FgDim)
		textAt(m+labelW, y, w-labelW, to, text.Start, th.Fg)
	}
	y += rh + gtx.Dp(10)

	// Current item.
	itemLabel := i18n.T("Current item:")
	itemW := th.TextWidth(gtx, itemLabel)
	textAt(m, y, itemW, itemLabel, text.Start, th.FgDim)
	textAt(m+itemW, y, w-itemW, filepath.Base(i.Current), text.Start, th.Fg)
	y += rh
	// The bar stays between two files and for folders and other items
	// without a size (empty then), so the page does not flicker.
	frac := 0.0
	if i.CurrentSize > 0 {
		frac = float64(i.CurrentDone) / float64(i.CurrentSize)
	}
	bar(y, frac)
	y += barH
	if i.CurrentSize > 0 {
		textAt(m, y, w, app.FormatSize(i.CurrentDone)+" / "+app.FormatSize(i.CurrentSize), text.End, th.FgDim)
	}
	y += rh + gtx.Dp(4)

	// Items and time.
	textAt(m, y, w/2, jobItems(i), text.Start, th.FgDim)
	textAt(m+w/2, y, w-w/2, jobTimes(i, gtx.Now), text.End, th.FgDim)
	y += rh
	bar(y, i.Progress())
	y += barH + gtx.Dp(4)

	// State.
	state, c := jobStateLine(i), th.FgDim
	if i.Conflict != nil || i.Failure != nil {
		c = th.Error
	}
	textAt(m, y, w, state, text.Start, c)
	y += rh + gtx.Dp(4)

	by := size.Y - gtx.Dp(th.BarHeight) - m

	// Throughput graph between the state line and the buttons.
	if gh := by - 2*m - y; gh >= gtx.Dp(40) {
		at(m, y, image.Pt(w, gh), func(gtx layout.Context) { layoutGraph(gtx, th, i) })
	}

	v.layoutButtons(gtx, th, i)
}

// layoutButtons draws the button row at the bottom of a page: Skip, Pause
// and Abort while the job runs, Close once it ended.
func (v *jobView) layoutButtons(gtx layout.Context, th *theme.Theme, i job.Info) {
	size := gtx.Constraints.Max
	m := gtx.Dp(8)
	bh := gtx.Dp(th.BarHeight)
	by := size.Y - bh - m
	at := func(x, y int, sz image.Point, f func(gtx layout.Context)) {
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Exact(sz)
		f(cgtx)
		st.Pop()
	}
	at(0, by-m, image.Pt(size.X, 1), func(gtx layout.Context) { theme.Fill(gtx, th.Border, gtx.Constraints.Max) })
	// Left aligned, the last one (Close, Abort) at the right.
	x := m
	for k, b := range v.bottom {
		w := gtx.Dp(90)
		if b.c == &v.retryBtn {
			w = gtx.Dp(110)
		}
		w = max(w, textsWidth(gtx, th, b.label, b.alt))
		bx := x
		if k == len(v.bottom)-1 {
			bx = size.X - m - w
		}
		at(bx, by, image.Pt(w, bh), func(gtx layout.Context) {
			jobButtonSel(gtx, th, b.c, "", b.label, b.on, k == v.btnSel)
		})
		x += w + gtx.Dp(8)
	}
}

// layoutErrors draws the errors of the job, the message above the path, both
// wrapped, and the button row.
func (v *jobView) layoutErrors(gtx layout.Context, th *theme.Theme, i job.Info) {
	size := gtx.Constraints.Max
	m := gtx.Dp(8)
	rh := gtx.Dp(th.RowHeight)
	listH := max(size.Y-gtx.Dp(th.BarHeight)-3*m, 0)
	v.errList.Axis = layout.Vertical
	st := op.Offset(image.Pt(0, m)).Push(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints = layout.Exact(image.Pt(size.X, max(listH-m, 0)))
	material.List(th.Theme, &v.errList).Layout(lgtx, len(i.Errors), func(gtx layout.Context, k int) layout.Dimensions {
		e := i.Errors[k]
		w := gtx.Constraints.Max.X
		h := wrapRows(gtx, th, m, 0, w-2*m, errorLine(e), th.Error)
		h += wrapRows(gtx, th, m, h, w-2*m, e.Path, th.Fg)
		return layout.Dimensions{Size: image.Pt(w, h+rh/2)}
	})
	st.Pop()
	v.layoutButtons(gtx, th, i)
}

// jobButtonSel draws a small framed button filling the constraints with
// the theme's icon id, or label if the theme has none; disabled unless on
// (clicks are then ignored by the caller). It is framed in the accent
// colour if sel (the button Enter or Space presses).
func jobButtonSel(gtx layout.Context, th *theme.Theme, c *widget.Button, id, label string, on, sel bool) {
	c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		sz := gtx.Constraints.Max
		fg := th.Fg
		if !on {
			fg = th.FgOff
		}
		hot, pressed := c.Look(on)
		theme.Fill(gtx, theme.ButtonBg(th, th.Bar, hot, pressed), sz)
		frame := th.Border
		if sel {
			frame = th.Accent
		}
		theme.Frame(gtx, frame, sz, gtx.Dp(1))
		px := min(gtx.Dp(th.UIIcon), min(sz.X, sz.Y)*3/4)
		switch {
		case id != "" && widget.UIIcon(gtx, th, id, fg, px):
		case label == playIcon:
			drawPlay(gtx, sz, fg)
		default:
			th.Text(gtx, label, text.Middle, fg)
		}
		return layout.Dimensions{Size: sz}
	})
}

// playIcon is the label of a button that shows a drawn play triangle: the
// glyph ▶ comes from a fallback font, too wide for a small button.
const playIcon = "▶"

// drawPlay draws a play triangle centered in sz.
func drawPlay(gtx layout.Context, sz image.Point, c color.NRGBA) {
	h := float32(min(sz.X, sz.Y)) * 0.4
	w := h * 0.87
	x, y := (float32(sz.X)-w)/2+w*0.08, (float32(sz.Y)-h)/2 // optical center
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(x, y))
	p.LineTo(f32.Pt(x+w, y+h/2))
	p.LineTo(f32.Pt(x, y+h))
	p.Close()
	paint.FillShape(gtx.Ops, c, clip.Outline{Path: p.End()}.Op())
}

// graphStep is the width of one history value in the graph.
const graphStep = unit.Dp(2)

// layoutGraph draws the throughput of job i over its run into the exact
// constraints: the history as a filled curve, the average as a line with
// its value on the left and the current rate on the right.
func layoutGraph(gtx layout.Context, th *theme.Theme, i job.Info) {
	size := gtx.Constraints.Max
	theme.Fill(gtx, th.Graph, size)
	defer theme.Frame(gtx, th.Border, size, gtx.Dp(1))
	w, h := float32(size.X), float32(size.Y)

	// A fixed time scale: each value takes graphStep, the newest is at the
	// right edge, older ones scroll out on the left. A young job fills only
	// the right part, like Directory Opus.
	px := float32(gtx.Dp(graphStep))
	hist := i.History
	if n := int(w/px) + 1; len(hist) > n {
		hist = hist[len(hist)-n:]
	}
	xOf := func(k int) float32 { return w - float32(len(hist)-1-k)*px }
	peak := float32(0)
	for _, v := range hist {
		peak = max(peak, v)
	}
	avg := float32(0)
	if !i.Running.IsZero() {
		if secs := jobEnd(i, gtx.Now).Sub(i.Running).Seconds(); secs > 0 {
			avg = float32(float64(i.BytesDone) / secs)
		}
	}
	peak = max(peak, avg, float32(i.Rate))
	if peak <= 0 {
		return
	}
	top := peak * 1.15 // headroom for the labels
	yOf := func(v float32) float32 { return h - h*v/top }

	// Grid.
	for k := 1; k < 4; k++ {
		y := int(h * float32(k) / 4)
		st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		theme.Fill(gtx, th.GraphGrid, image.Pt(size.X, 1))
		st.Pop()
	}

	// Curve, filled below.
	if len(hist) >= 2 {
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(f32.Pt(xOf(0), h))
		for k, v := range hist {
			p.LineTo(f32.Pt(xOf(k), yOf(v)))
		}
		p.LineTo(f32.Pt(w, h))
		p.Close()
		fill := th.Accent
		fill.A = 0x50
		paint.FillShape(gtx.Ops, fill, clip.Outline{Path: p.End()}.Op())

		p.Begin(gtx.Ops)
		for k, v := range hist {
			pt := f32.Pt(xOf(k), yOf(v))
			if k == 0 {
				p.MoveTo(pt)
			} else {
				p.LineTo(pt)
			}
		}
		paint.FillShape(gtx.Ops, th.Accent, clip.Stroke{Path: p.End(), Width: float32(gtx.Dp(1.5))}.Op())
	}

	rh := gtx.Dp(th.RowHeight)
	label := func(y int, s string, align text.Alignment) {
		y = min(max(y, 0), size.Y-rh)
		st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Exact(image.Pt(size.X, rh))
		th.Text(cgtx, s, align, th.Fg)
		st.Pop()
	}
	if avg > 0 {
		y := int(yOf(avg))
		st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		theme.Fill(gtx, th.FgDim, image.Pt(size.X, 1))
		st.Pop()
		label(y-rh, i18n.Tf("%s/s average", app.FormatSize(int64(avg))), text.Start)
	}
	if i.Rate > 0 && i.State == job.Running {
		label(int(yOf(float32(i.Rate)))-rh, app.FormatSize(int64(i.Rate))+"/s", text.End)
	}
}
