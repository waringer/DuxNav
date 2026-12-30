package ui

import (
	"image"
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/widget/material"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// fixQueueSel keeps the selected queue row on its job; once the job left
// the queue (started, cancelled), the row now at its place is selected.
func (v *jobView) fixQueueSel(queue []job.Info) {
	if v.queueSel == 0 {
		return
	}
	if k := slices.IndexFunc(queue, func(i job.Info) bool { return i.ID == v.queueSel }); k >= 0 {
		v.queueIdx = k
		return
	}
	v.queueSel = 0
	if len(queue) > 0 {
		v.queueIdx = min(v.queueIdx, len(queue)-1)
		v.queueSel = queue[v.queueIdx].ID
	} else {
		v.queueBtn = 0
	}
}

// queueBtnOn reports whether button d (↑ ↓ ▶ ×) of row k of n is enabled.
func queueBtnOn(d, k, n int) bool {
	return (d == 0 && k > 0) || (d == 1 && k < n-1) || d > 1
}

// moveQueueBtn moves the chosen button of row k of n by dir (0: to the
// next enabled one if it is disabled), over disabled buttons.
func (v *jobView) moveQueueBtn(k, n, dir int) {
	d := v.queueBtn - 1
	if d < 0 {
		if dir == 0 {
			return
		}
		d = len(queueButtons) // ← takes the last, → the first
		if dir > 0 {
			d = -1
		}
	} else if dir == 0 {
		if queueBtnOn(d, k, n) {
			return
		}
		dir = 1
	}
	for range len(queueButtons) {
		d = (d + dir + len(queueButtons)) % len(queueButtons)
		if queueBtnOn(d, k, n) {
			v.queueBtn = d + 1
			return
		}
	}
}

// queueKey handles ke on the Queue page: ↑ ↓, Page↑ Page↓, Home and End
// select a row, Ctrl+↑ ↓ move its job, Ctrl+Enter starts it now and Del
// cancels it; ← → and Tab choose a button of the row, Space and Enter press
// it. The bottom row is not shown on this page, so these keys never reach
// it. It reports whether ke was one of them.
func (v *jobView) queueKey(q *job.Queue, ke key.Event, queue []job.Info) ([]job.Info, bool) {
	ctrl := ke.Modifiers.Contain(key.ModShortcut)
	k := slices.IndexFunc(queue, func(i job.Info) bool { return i.ID == v.queueSel })
	sel := func(to int) {
		if len(queue) == 0 {
			return
		}
		to = min(max(to, 0), len(queue)-1)
		v.queueSel, v.queueIdx = queue[to].ID, to
		v.queueShow = true
	}
	// The actions on the selected row, as by its buttons ↑ ↓ ▶ ×.
	move := func(dir int) {
		to := k + dir
		if k >= 0 && to >= 0 && to < len(queue) && q.MoveQueued(queue[k].ID, queue[to].ID) {
			logJobMove(queue[k].ID, dir)
			queue = moveQueued(queue, queue[k].ID, queue[to].ID)
			v.queueIdx, v.queueShow = to, true
		}
	}
	start := func() {
		if k >= 0 && q.StartNow(queue[k].ID) {
			logJobButton("START", queue[k].ID)
			v.started = append(v.started, queue[k].ID)
			queue = slices.Delete(queue, k, k+1)
			v.fixQueueSel(queue)
		}
	}
	cancel := func() {
		if k >= 0 {
			q.Cancel(queue[k].ID)
			logJobButton("ABORT", queue[k].ID)
			queue = slices.Delete(queue, k, k+1)
			v.fixQueueSel(queue)
		}
	}
	page := max(v.list.Position.Count-1, 1)
	row := ke.Name == key.NameUpArrow || ke.Name == key.NameDownArrow || ke.Name == key.NamePageUp ||
		ke.Name == key.NamePageDown || ke.Name == key.NameHome || ke.Name == key.NameEnd
	switch {
	case ke.Name == key.NameUpArrow && ctrl:
		move(-1)
	case ke.Name == key.NameDownArrow && ctrl:
		move(+1)
	case ke.Name == key.NameUpArrow:
		if k < 0 {
			sel(0)
		} else {
			sel(k - 1)
		}
	case ke.Name == key.NameDownArrow:
		sel(k + 1) // none selected: the first
	case ke.Name == key.NamePageUp:
		sel(k - page)
	case ke.Name == key.NamePageDown:
		sel(max(k, 0) + page)
	case ke.Name == key.NameHome:
		sel(0)
	case ke.Name == key.NameEnd:
		sel(len(queue) - 1)
	case ke.Name == key.NameLeftArrow || ke.Name == key.NameRightArrow || ke.Name == key.NameTab && !ctrl:
		if k < 0 {
			break
		}
		dir := 1
		if ke.Name == key.NameLeftArrow || ke.Name == key.NameTab && ke.Modifiers.Contain(key.ModShift) {
			dir = -1
		}
		v.moveQueueBtn(k, len(queue), dir)
	case !ctrl && (ke.Name == key.NameSpace || ke.Name == key.NameReturn || ke.Name == key.NameEnter):
		// The bottom row is not shown on this page: without a row button
		// these keys do nothing.
		if k < 0 || v.queueBtn == 0 || !queueBtnOn(v.queueBtn-1, k, len(queue)) {
			break
		}
		switch v.queueBtn - 1 {
		case 0:
			move(-1)
		case 1:
			move(+1)
		case 2:
			start()
		case 3:
			cancel()
		}
	case ctrl && (ke.Name == key.NameReturn || ke.Name == key.NameEnter):
		start()
	case ke.Name == key.NameDeleteForward:
		cancel()
	default:
		return queue, false
	}
	if row {
		// A button disabled in the new row (↑ in the first) gives way; not
		// after a move, so Space on ↑ stays on ↑.
		if k := slices.IndexFunc(queue, func(i job.Info) bool { return i.ID == v.queueSel }); k >= 0 && !ctrl {
			v.moveQueueBtn(k, len(queue), 0)
		}
	}
	return queue, true
}

// logJobMove logs a move of job id by one place (logJobButton).
func logJobMove(id, dir int) {
	what := "DOWN"
	if dir < 0 {
		what = "UP"
	}
	logJobButton(what, id)
}

// showQueueSel scrolls the queue list so that the selected row is visible.
func (v *jobView) showQueueSel() {
	if !v.queueShow || v.queueSel == 0 {
		return
	}
	v.queueShow = false
	p := v.list.Position
	switch k := v.queueIdx; {
	case k < p.First:
		v.list.ScrollTo(k)
	case p.Count > 1 && k > p.First+p.Count-2:
		v.list.ScrollTo(k - p.Count + 2)
	}
}

// layoutQueue draws the jobs waiting behind the shown one, in the order
// they will run. A row can be dragged by its grip to another place or
// moved by one with its ↑/↓ buttons.
func (v *jobView) layoutQueue(gtx layout.Context, th *theme.Theme, q *job.Queue, queue []job.Info) {
	m := gtx.Dp(8)
	if len(queue) == 0 {
		v.dragID, v.dragging = 0, false
		st := op.Offset(image.Pt(m, m)).Push(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Exact(image.Pt(max(gtx.Constraints.Max.X-2*m, 0), gtx.Dp(th.RowHeight)))
		th.Text(cgtx, i18n.T("No queued jobs"), text.Start, th.FgDim)
		st.Pop()
		return
	}
	v.list.Axis = layout.Vertical
	st := op.Offset(image.Pt(0, m)).Push(gtx.Ops)
	defer st.Pop()
	gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-m, 0)
	gtx.Constraints.Min.Y = min(gtx.Constraints.Min.Y, gtx.Constraints.Max.Y)
	ls := material.List(th.Theme, &v.list)
	rh := gtx.Dp(th.RowHeight)
	g := queueGeometry{w: gtx.Constraints.Max.X, rowH: 3*rh + rh/2, btn: rh, m: m, bar: gtx.Dp(ls.Width()), grip: gtx.Dp(12)}
	queue = v.updateQueue(gtx, q, queue, g)
	v.fixQueueSel(queue)
	v.showQueueSel()

	// Parent area of the list: the rows get its pointer events (a handler
	// beside the list would get none).
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	defer area.Pop()
	event.Op(gtx.Ops, &v.queueTag)
	fromLabel, toLabel := i18n.T("From:"), i18n.T("To:")
	labels := []string{fromLabel, toLabel}
	for _, i := range queue {
		if l := jobKindName(i.Spec) + ":"; !slices.Contains(labels, l) {
			labels = append(labels, l)
		}
	}
	labelW := textsWidth(gtx, th, labels...)
	if v.dragging {
		pointer.CursorGrabbing.Add(gtx.Ops)
	}
	ls.Layout(gtx, len(queue), func(gtx layout.Context, k int) layout.Dimensions {
		i := queue[k]
		w := gtx.Constraints.Max.X
		if (v.dragging && i.ID == v.dragID) || (!v.dragging && i.ID == v.queueSel) {
			theme.Fill(gtx, th.Sel, image.Pt(w, g.rowH))
		}
		layoutGrip(gtx, th, g, !v.dragging)
		from, to := jobFromTo(i.Spec)
		rows := [][2]string{{jobKindName(i.Spec) + ":", queueCount(i)}, {fromLabel, from}}
		if to != "" {
			rows = append(rows, [2]string{toLabel, to})
		}
		for r, row := range rows {
			x := g.textX()
			valueW := w - x - m - labelW
			if r < 2 {
				valueW = g.btnX() - x - labelW - m // beside the buttons
			}
			st := op.Offset(image.Pt(x, r*rh)).Push(gtx.Ops)
			cgtx := gtx
			cgtx.Constraints = layout.Exact(image.Pt(labelW, rh))
			th.Text(cgtx, row[0], text.Start, th.FgDim)
			st.Pop()
			st = op.Offset(image.Pt(x+labelW, r*rh)).Push(gtx.Ops)
			cgtx.Constraints = layout.Exact(image.Pt(max(valueW, 0), rh))
			th.Text(cgtx, row[1], text.Start, th.Fg)
			st.Pop()
		}
		b := v.rowBtns[i.ID]
		for d, btn := range queueButtons {
			st := op.Offset(g.btnAt(d)).Push(gtx.Ops)
			cgtx := gtx
			cgtx.Constraints = layout.Exact(image.Pt(g.btn, g.btn))
			chosen := !v.dragging && i.ID == v.queueSel && v.queueBtn == d+1
			jobButtonSel(cgtx, th, &b[d], btn[0], btn[1], queueBtnOn(d, k, len(queue)), chosen)
			st.Pop()
		}
		return layout.Dimensions{Size: image.Pt(w, g.rowH)}
	})
}

// queueButtons are the icon IDs and fallback labels of the buttons of a
// queue row: move up, move down, start now, cancel.
var queueButtons = [4][2]string{
	{uiicons.JobUp, "↑"}, {uiicons.JobDown, "↓"}, {uiicons.JobStart, playIcon}, {uiicons.JobCancel, "×"},
}

// queueGeometry is the layout of the Queue tab: rows of height rowH with
// a grip (grip wide, after the margin m) at the left to drag them and the
// buttons (btn square) at the right, before the scroll bar: ↑/↓ on the
// first line, ▶/× below them.
type queueGeometry struct{ w, rowH, btn, m, bar, grip int }

// onGrip reports whether x lies on the grip column (margins included).
func (g queueGeometry) onGrip(x float32) bool { return x >= 0 && int(x) < g.textX() }

// textX is the left edge of the text of a row.
func (g queueGeometry) textX() int { return g.m + g.grip + g.m/2 }

// layoutGrip draws the grip of a queue row: two columns of dots, with the
// grab cursor over it unless cursor is false (a row is being dragged).
func layoutGrip(gtx layout.Context, th *theme.Theme, g queueGeometry, cursor bool) {
	area := clip.Rect{Max: image.Pt(g.textX(), g.rowH)}.Push(gtx.Ops)
	if cursor {
		pointer.CursorGrab.Add(gtx.Ops)
	}
	area.Pop()
	ig := gtx
	ig.Constraints = layout.Exact(image.Pt(g.grip, g.rowH))
	st := op.Offset(image.Pt(g.m, 0)).Push(ig.Ops)
	ok := widget.UIIcon(ig, th, uiicons.JobGrip, th.FgDim, ig.Dp(th.UIIcon))
	st.Pop()
	if ok {
		return
	}
	dot, gap := max(gtx.Dp(2), 1), gtx.Dp(4)
	x0 := g.m + (g.grip-gap-dot)/2
	y0 := (g.rowH - 2*gap - dot) / 2
	for c := range 2 {
		for r := range 3 {
			st := op.Offset(image.Pt(x0+c*gap, y0+r*gap)).Push(gtx.Ops)
			theme.Fill(gtx, th.FgDim, image.Pt(dot, dot))
			st.Pop()
		}
	}
}

// btnX is the left edge of the ↑ button.
func (g queueGeometry) btnX() int { return g.w - g.bar - g.m - 2*g.btn - g.m/2 }

// btnAt is the top left of button d (↑, ↓, ▶, ×) in a row.
func (g queueGeometry) btnAt(d int) image.Point {
	return image.Pt(g.btnX()+d%2*(g.btn+g.m/2), d/2*(g.btn+g.m/2))
}

// updateQueue handles the buttons (↑/↓, start now, cancel) and dragging
// of the queue rows. It returns queue with the changes made: later events
// of the same frame and the layout see them before the next snapshot does.
func (v *jobView) updateQueue(gtx layout.Context, q *job.Queue, queue []job.Info, g queueGeometry) []job.Info {
	queue = slices.Clone(queue)
	move := func(id, target int) bool {
		if !q.MoveQueued(id, target) {
			return false
		}
		queue = moveQueued(queue, id, target)
		return true
	}
	drop := func(id int) {
		queue = slices.DeleteFunc(queue, func(i job.Info) bool { return i.ID == id })
	}
	if v.rowBtns == nil {
		v.rowBtns = map[int]*[4]widget.Button{}
	}
	for id := range v.rowBtns {
		if !slices.ContainsFunc(queue, func(i job.Info) bool { return i.ID == id }) {
			delete(v.rowBtns, id)
		}
	}
	for _, i := range slices.Clone(queue) { // move and drop change queue
		b := v.rowBtns[i.ID]
		if b == nil {
			b = new([4]widget.Button)
			v.rowBtns[i.ID] = b
		}
		up, down, now, cancel := b[0].Clicked(gtx), b[1].Clicked(gtx), b[2].Clicked(gtx), b[3].Clicked(gtx)
		k := slices.IndexFunc(queue, func(o job.Info) bool { return o.ID == i.ID })
		switch {
		case k < 0:
		case cancel:
			q.Cancel(i.ID)
			logJobButton("ABORT", i.ID)
			drop(i.ID)
		case now:
			if q.StartNow(i.ID) {
				logJobButton("START", i.ID)
				v.started = append(v.started, i.ID)
				drop(i.ID)
			}
		case up && k > 0:
			if move(i.ID, queue[k-1].ID) {
				logJobMove(i.ID, -1)
			}
		case down && k < len(queue)-1:
			if move(i.ID, queue[k+1].ID) {
				logJobMove(i.ID, +1)
			}
		}
	}
	rowAt := func(y float32) int {
		k := v.list.Position.First + (int(y)+v.list.Position.Offset)/g.rowH
		if y < 0 || k < 0 || k >= len(queue) {
			return -1
		}
		return k
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &v.queueTag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		k := rowAt(pe.Position.Y)
		switch pe.Kind {
		case pointer.Press:
			v.dragID, v.dragging = 0, false
			// Only the grip drags.
			if !pe.Buttons.Contain(pointer.ButtonPrimary) || k < 0 || !g.onGrip(pe.Position.X) {
				continue
			}
			v.dragID, v.dragY = queue[k].ID, pe.Position.Y
		case pointer.Drag:
			if v.dragID == 0 {
				continue
			}
			if !v.dragging {
				d := pe.Position.Y - v.dragY
				v.dragging = d*d > float32(gtx.Dp(4)*gtx.Dp(4))
			}
			if v.dragging && k >= 0 && queue[k].ID != v.dragID {
				move(v.dragID, queue[k].ID)
			}
		case pointer.Release, pointer.Cancel:
			v.dragID, v.dragging = 0, false
		}
	}
	return queue
}

// moveQueued is job.Queue.MoveQueued on the list queue: id takes the place
// of target.
func moveQueued(queue []job.Info, id, target int) []job.Info {
	from := slices.IndexFunc(queue, func(i job.Info) bool { return i.ID == id })
	to := slices.IndexFunc(queue, func(i job.Info) bool { return i.ID == target })
	if from < 0 || to < 0 || from == to {
		return queue
	}
	i := queue[from]
	queue = slices.Delete(queue, from, from+1)
	return slices.Insert(queue, to, i)
}

// jobKindName names the kind of job s in the queue: a Link says what it
// creates. job.Kind.String has the names for the log.
func jobKindName(s job.Spec) string {
	switch s.Kind {
	case job.Copy:
		return i18n.T("Copy")
	case job.Move:
		return i18n.T("Move")
	case job.Delete:
		return i18n.T("Delete")
	case job.Recycle:
		return i18n.T("Recycle")
	case job.Mkdir:
		return i18n.T("New folder")
	case job.Rename, job.BulkRename:
		return i18n.T("Rename")
	case job.Create:
		return i18n.T("New file")
	case job.Undo:
		return i18n.T("Undo")
	case job.Restore:
		return i18n.T("Restore")
	case job.Grant:
		return i18n.T("Grant access")
	case job.Link:
		switch s.LinkType {
		case job.LinkHard:
			return i18n.T("Hard link")
		case job.LinkSymbolic:
			return i18n.T("Symbolic link")
		case job.LinkJunction:
			return i18n.T("Junction")
		}
		return i18n.T("Shortcut")
	}
	return i18n.T("Job")
}
