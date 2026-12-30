package widget

import (
	"image"
	"image/color"
	"math"
	"slices"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// TabItem is one tab of a TabBar.
type TabItem struct {
	Label string
	Lock  TabLock
	Icon  IconFunc // icon of the location; nil: none
	Busy  bool     // the tab loads: a turning arc instead of the icon
	// Question: a question waits in the tab for an answer: the question
	// mark in the attention color instead of the icon, a line of that
	// color at the top, and the scroll button towards it in that color
	// while the tab is out of view.
	Question bool
}

// layoutQuestionMark draws the question mark of a tab waiting for an
// answer in the icon slot and returns the slot width.
func layoutQuestionMark(gtx layout.Context, th *theme.Theme) int {
	px := gtx.Dp(th.IconSize)
	st := op.Offset(image.Pt(gtx.Dp(th.Pad), 0)).Push(gtx.Ops)
	qgtx := gtx
	qgtx.Constraints = layout.Exact(image.Pt(px, gtx.Constraints.Max.Y))
	if !UIIcon(qgtx, th, uiicons.TabQuestion, th.Attention, px) {
		th.Text(qgtx, "?", text.Middle, th.Attention)
	}
	st.Pop()
	return iconSlot(gtx, th)
}

// busyTurn is how long the arc of a loading tab takes for one turn.
const busyTurn = time.Second

// layoutBusyMark draws the arc of a loading tab in the icon slot, turned
// by gtx.Now, and returns the slot width; the caller redraws while it
// shows.
func layoutBusyMark(gtx layout.Context, th *theme.Theme) int {
	px := gtx.Dp(th.IconSize)
	r := float32(px) * 0.4
	c := f32.Pt(float32(gtx.Dp(th.Pad))+float32(px)/2, float32(gtx.Constraints.Max.Y)/2)
	start := 2 * math.Pi * float64(gtx.Now.UnixNano()%int64(busyTurn)) / float64(busyTurn)
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(c.Add(f32.Pt(r*float32(math.Cos(start)), r*float32(math.Sin(start)))))
	p.ArcTo(c, c, 1.5*math.Pi) // three quarters of a circle
	st := clip.Stroke{Path: p.End(), Width: max(float32(px)/8, 1.5)}.Op().Push(gtx.Ops)
	paint.ColorOp{Color: th.Accent}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	st.Pop()
	return iconSlot(gtx, th)
}

// TabCloseMode is when the tabs show their ×.
type TabCloseMode uint8

const (
	// TabCloseHover shows the × only on the hovered tab, over the end of
	// its name; the tabs keep no room for it.
	TabCloseHover TabCloseMode = iota
	// TabCloseAlways keeps room for the × in each tab and shows it on the
	// current and the hovered one.
	TabCloseAlways
	// TabCloseNever shows no ×.
	TabCloseNever
)

// TabLock is the lock shown on a tab.
type TabLock uint8

const (
	TabUnlocked TabLock = iota
	TabLockHard         // closed lock
	TabLockSoft         // open lock: may navigate, returns when left
)

// lockID is the UI icon of lock k.
func (k TabLock) lockID() string {
	if k == TabLockSoft {
		return uiicons.TabLockedSoft
	}
	return uiicons.TabLocked
}

// TabEventKind is the kind of a TabEvent.
type TabEventKind uint8

const (
	TabSelected TabEventKind = iota // primary click on a tab
	TabClosed                       // click on ×
	TabNew                          // click on +
	TabMiddle                       // middle click on a tab (Index) or the free area (-1), with Mods
	TabDouble                       // double click on a tab (Index) or the free area (-1), with Mods
	TabMenu                         // secondary click on a tab (Index) or the free area (-1), with Mods
	TabExtra                        // mouse button 4 or 5 (Button) on a tab (Index) or elsewhere on the bar (-1), with Mods
	TabMoved                        // a tab was dragged from Index to To
	// TabDragging: a tab (Index) is dragged with the pointer outside the
	// bar, at Pos (relative to the bar); Out is false when it came back.
	TabDragging
	// TabDragEnded: the drag of tab Index ended at Pos (Out: outside the
	// bar) with Mods; Cancelled if the pointer was cancelled.
	TabDragEnded
)

// TabEvent is reported by TabBar.Update.
type TabEvent struct {
	Kind  TabEventKind
	Index int
	Pos   f32.Point // TabMenu, TabDragging, TabDragEnded: position relative to the bar
	To    int       // TabMoved: new position
	Out   bool      // TabDragging, TabDragEnded: the pointer is outside the bar
	Mods  key.Modifiers
	// Button: TabExtra, ButtonQuaternary or ButtonQuinary.
	Button pointer.Buttons
	// Cancelled: TabDragEnded by a pointer cancel.
	Cancelled bool
}

// TabBar shows the tabs of a pane. Tabs that do not fit are reached with
// the ‹ › buttons.
type TabBar struct {
	// WheelDownRight makes the wheel turned down show the tabs further
	// right; by default it shows those further left.
	WheelDownRight bool
	// Close is when the tabs show their ×.
	Close TabCloseMode
	// Wake asks for a frame after d (for the tooltip delay).
	Wake func(d time.Duration)
	// NoTips hides the tips of cut names: something covers the bar.
	NoTips bool
	// TipRoom is the space the tips of cut names stay inside, relative to
	// the bar; empty: the width of the bar.
	TipRoom image.Rectangle
	nameTip TextTip // of the tabs

	tag   int
	first int // first visible tab

	// geometry of the last layout, relative to the bar
	tabs      []image.Rectangle // per tab; empty if not visible
	busy      []bool            // per tab: the loading mark (BusyShown)
	closes    []image.Rectangle // × per tab (where a click closes)
	xs        []bool            // per tab: the × is drawn
	plus      image.Rectangle
	left      image.Rectangle
	right     image.Rectangle
	markLeft  bool        // ‹ is marked: a tab left of the view has a question
	markRight bool        // › is marked: a tab right of the view has a question
	hov       int         // hovered tab + 1, 0 for none
	ptr       image.Point // pointer position, valid while ptrIn
	ptrIn     bool        // the pointer is over the bar
	lastFree  time.Duration
	lastTab   int           // tab + 1 of the last primary click, for double clicks; 0: none
	lastTabAt time.Duration // its time
	current   int
	ensureCur bool
	drag      int  // dragged tab + 1, 0 for none
	dragStart int  // position of the dragged tab when the drag began
	dragOut   bool // the dragged tab is outside the bar
	insert    int  // insertion mark before tab insert-1, 0 for none (ShowInsert)
	size      image.Point
	maxFirst  int // largest first of the last layout (0: all tabs fit)
	wheelAcc  float32
	tip       Tooltip // of the buttons
	// down is a press of the primary button on a button (+ ‹ ›) at downAt,
	// held until its release; pressed is the button drawn pressed in the
	// last layout (empty: none).
	down    bool
	downAt  image.Point
	pressed image.Rectangle

	// want is the restored first visible tab + 1 (0: none). It holds while
	// the bar shows wantN tabs with wantCur current and the user did not
	// scroll: layouts only clamp it, so a first frame at another window
	// size does not lose it.
	want, wantN, wantCur int
}

// First returns the first visible tab, as saved in a session.
func (b *TabBar) First() int {
	if b.want > 0 {
		return b.want - 1
	}
	return b.first
}

// Restore scrolls the bar so that tab first is the first visible one, as
// far as the width allows, for a bar of n tabs with current current. With
// first < 0 (nothing saved) it scrolls just far enough to show current.
func (b *TabBar) Restore(first, current, n int) {
	b.current = current
	if first < 0 {
		b.want, b.ensureCur = 0, true
		return
	}
	b.first = first
	b.want, b.wantN, b.wantCur = first+1, n, current
}

// tabWheelStep is the wheel distance (px) that scrolls the bar by one tab:
// a mouse wheel notch is 120.
const tabWheelStep = 120

const (
	tabMaxWidth unit.Dp = 220
	tabMinWidth unit.Dp = 70
	tabClose    unit.Dp = 26
)

// Update processes pointer input and returns the events since the last frame.
func (b *TabBar) Update(gtx layout.Context) []TabEvent {
	b.wheel(gtx)
	var evs []TabEvent
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &b.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Move | pointer.Enter | pointer.Leave})
		if !ok {
			return evs
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		p := image.Pt(int(pe.Position.X), int(pe.Position.Y))
		hit := b.tabAt(p)
		switch pe.Kind {
		case pointer.Move, pointer.Enter:
			b.hov = hit + 1
			b.ptr, b.ptrIn = p, true
			continue
		case pointer.Leave:
			b.hov = 0
			b.ptrIn = false
			continue
		case pointer.Drag:
			if b.down { // held on a button: is the pointer still over it?
				b.ptr = p
			}
			from := b.drag - 1
			if from < 0 {
				continue
			}
			// Outside the bar the tab may go to the other lister.
			out := !p.In(image.Rectangle{Max: b.size})
			// Leaving the bar undoes the reordering on the way: the tab
			// passed over its neighbours, it was not meant to move there.
			if out && !b.dragOut && from != b.dragStart {
				evs = append(evs, TabEvent{Kind: TabMoved, Index: from, To: b.dragStart})
				from = b.dragStart
				b.drag = from + 1
			}
			if out || b.dragOut {
				b.dragOut = out
				evs = append(evs, TabEvent{Kind: TabDragging, Index: from, Pos: pe.Position, Out: out})
			}
			// Crossing the middle of another tab moves the dragged tab there
			// (not just touching it: tabs differ in width and would swap back).
			if !out && hit >= 0 && hit != from && b.pastMiddle(p, from, hit) {
				evs = append(evs, TabEvent{Kind: TabMoved, Index: from, To: hit})
				b.drag = hit + 1
			}
			continue
		case pointer.Release, pointer.Cancel:
			b.down = false
			b.ptr = p // not followed while a tab is dragged
			if from := b.drag - 1; from >= 0 {
				evs = append(evs, TabEvent{Kind: TabDragEnded, Index: from, Pos: pe.Position, Out: b.dragOut, Mods: pe.Modifiers, Cancelled: pe.Kind == pointer.Cancel})
			}
			b.drag, b.dragOut = 0, false
			continue
		}
		b.nameTip.Hush()
		if extra := pe.Buttons & (pointer.ButtonQuaternary | pointer.ButtonQuinary); extra != 0 {
			idx := hit
			if p.In(b.left) || p.In(b.right) || p.In(b.plus) {
				idx = -1
			}
			evs = append(evs, TabEvent{Kind: TabExtra, Index: idx, Mods: pe.Modifiers, Button: extra})
			continue
		}
		if p.In(b.left) || p.In(b.right) || p.In(b.plus) {
			b.tip.Reset() // no tooltip over what the click changed
			if pe.Buttons.Contain(pointer.ButtonPrimary) {
				b.down, b.downAt, b.ptr, b.ptrIn = true, p, p, true
			}
		}
		switch {
		case p.In(b.left):
			b.first, b.want = max(b.first-1, 0), 0
		case p.In(b.right):
			b.first, b.want = min(b.first+1, len(b.tabs)-1), 0
		case p.In(b.plus):
			if pe.Buttons.Contain(pointer.ButtonPrimary) {
				evs = append(evs, TabEvent{Kind: TabNew, Index: -1})
			}
		case hit >= 0:
			switch {
			case pe.Buttons.Contain(pointer.ButtonTertiary):
				evs = append(evs, TabEvent{Kind: TabMiddle, Index: hit, Mods: pe.Modifiers})
			case pe.Buttons.Contain(pointer.ButtonSecondary):
				evs = append(evs, TabEvent{Kind: TabMenu, Index: hit, Pos: pe.Position, Mods: pe.Modifiers})
			case pe.Buttons.Contain(pointer.ButtonPrimary):
				if p.In(b.closes[hit]) {
					evs = append(evs, TabEvent{Kind: TabClosed, Index: hit})
					b.lastTab = 0
					break
				}
				evs = append(evs, TabEvent{Kind: TabSelected, Index: hit})
				b.drag, b.dragStart = hit+1, hit
				if b.lastTab == hit+1 && pe.Time-b.lastTabAt < DoubleClickTime {
					evs = append(evs, TabEvent{Kind: TabDouble, Index: hit, Mods: pe.Modifiers})
					b.lastTab = 0
				} else {
					b.lastTab, b.lastTabAt = hit+1, pe.Time
				}
			}
		default: // free area
			switch {
			case pe.Buttons.Contain(pointer.ButtonTertiary):
				evs = append(evs, TabEvent{Kind: TabMiddle, Index: -1, Mods: pe.Modifiers})
			case pe.Buttons.Contain(pointer.ButtonSecondary):
				evs = append(evs, TabEvent{Kind: TabMenu, Index: -1, Pos: pe.Position, Mods: pe.Modifiers})
			case pe.Buttons.Contain(pointer.ButtonPrimary):
				if b.lastFree > 0 && pe.Time-b.lastFree < DoubleClickTime {
					evs = append(evs, TabEvent{Kind: TabDouble, Index: -1, Mods: pe.Modifiers})
					b.lastFree = 0
				} else {
					b.lastFree = pe.Time
				}
			}
		}
	}
}

// wheel scrolls an overflowing bar by one tab per wheel notch, for both
// wheel directions. A horizontal wheel to the right shows the tabs further
// right; the vertical wheel turned down shows those further left, unless
// WheelDownRight is set.
func (b *TabBar) wheel(gtx layout.Context) {
	r := pointer.ScrollRange{}
	if b.maxFirst > 0 {
		r = pointer.ScrollRange{Min: -1 << 30, Max: 1 << 30}
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &b.tag, Kinds: pointer.Scroll, ScrollX: r, ScrollY: r})
		if !ok {
			return
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		dy := pe.Scroll.Y
		if !b.WheelDownRight {
			dy = -dy
		}
		b.wheelAcc += pe.Scroll.X + dy
		if b.wheelAcc >= tabWheelStep || b.wheelAcc <= -tabWheelStep {
			b.want = 0
		}
		for b.wheelAcc >= tabWheelStep {
			b.wheelAcc -= tabWheelStep
			b.first = min(b.first+1, b.maxFirst)
		}
		for b.wheelAcc <= -tabWheelStep {
			b.wheelAcc += tabWheelStep
			b.first = max(b.first-1, 0)
		}
	}
}

// InsertAt returns where a tab dropped at x (relative to the bar) goes:
// before the visible tab whose middle lies right of x, else behind the
// last visible tab.
func (b *TabBar) InsertAt(x int) int {
	at := 0
	for i, r := range b.tabs {
		if r.Empty() {
			continue
		}
		if x < (r.Min.X+r.Max.X)/2 {
			return i
		}
		at = i + 1
	}
	return at
}

// ShowInsert shows the insertion mark before tab i (i = number of tabs:
// behind the last); -1 hides it.
func (b *TabBar) ShowInsert(i int) { b.insert = i + 1 }

// layoutTip shows the tooltip of the button under the pointer.
func (b *TabBar) layoutTip(gtx layout.Context, th *theme.Theme, maxFirst int) {
	b.tip.Wake, b.tip.Above = b.Wake, true // the bar is at the bottom
	key, tip, r := 0, "", image.Rectangle{}
	switch {
	case b.hovers(b.plus):
		key, tip, r = 1, i18n.T("New tab (behind the last one)"), b.plus
	case b.first > 0 && b.hovers(b.left):
		key, tip, r = 2, i18n.T("Scroll tabs left"), b.left
	case b.first < maxFirst && b.hovers(b.right):
		key, tip, r = 3, i18n.T("Scroll tabs right"), b.right
	}
	b.tip.Layout(gtx, th, key, tip, r)
}

// TipShown returns the tooltip drawn by the last Layout, "" if none.
func (b *TabBar) TipShown() string { return b.tip.Drawn() }

// hovers reports whether the pointer is over r (not while a tab is dragged).
func (b *TabBar) hovers(r image.Rectangle) bool {
	return b.ptrIn && b.drag == 0 && b.ptr.In(r)
}

func (b *TabBar) tabAt(p image.Point) int {
	for i, r := range b.tabs {
		if p.In(r) {
			return i
		}
	}
	return -1
}

// Height is the height of the bar in pixels.
// BusyShown reports whether tab i showed the loading mark in the last
// layout (tests).
func (b *TabBar) BusyShown(i int) bool { return i >= 0 && i < len(b.busy) && b.busy[i] }

// QuestionMarks reports whether ‹ and › were drawn in the attention color
// in the last layout: a tab out of view on that side has a question.
func (b *TabBar) QuestionMarks() (left, right bool) { return b.markLeft, b.markRight }

func (b *TabBar) Height(gtx layout.Context, th *theme.Theme) int {
	return gtx.Dp(th.RowHeight) + gtx.Dp(4)
}

// Layout draws the tabs; current is highlighted, in the accent color if
// active is set.
func (b *TabBar) Layout(gtx layout.Context, th *theme.Theme, items []TabItem, current int, active bool) layout.Dimensions {
	b.pressed = image.Rectangle{}
	size := image.Pt(gtx.Constraints.Max.X, b.Height(gtx, th))
	b.size = size
	theme.Fill(gtx, th.Bar, size)
	if current != b.current {
		b.current, b.ensureCur = current, true
	}

	n := len(items)
	if b.want > 0 {
		if n == b.wantN && current == b.wantCur {
			// Start from the restored tab each frame, exactly as saved
			// (the current tab may have been scrolled out of view).
			b.first, b.ensureCur = b.want-1, false
		} else {
			b.want = 0
		}
	}
	b.tabs = resize(b.tabs, n)
	b.closes = resize(b.closes, n)
	b.xs = slices.Grow(b.xs[:0], n)[:n]
	b.busy = b.busy[:0]
	for _, it := range items {
		b.busy = append(b.busy, it.Busy)
	}
	if b.hov > n {
		b.hov = 0
	}
	widths := make([]int, n)
	for i, it := range items {
		widths[i] = tabWidth(gtx, th, it, b.Close)
	}
	closeW := gtx.Dp(tabClose)
	btn := size.Y
	avail := size.X - btn // room for "+"
	total := 0
	for _, w := range widths {
		total += w
	}
	overflow := total > avail
	if overflow {
		avail -= 2 * btn // ‹ ›
	}
	b.first = min(max(b.first, 0), max(n-1, 0))
	if !overflow {
		b.first = 0
	}
	if b.ensureCur && overflow && current >= 0 && current < n {
		if current < b.first {
			b.first = current
		}
		for b.first < current && sum(widths[b.first:current+1]) > avail {
			b.first++
		}
		b.ensureCur = false
	}
	maxFirst := 0
	if overflow {
		// Do not scroll further than needed to show the last tab completely.
		maxFirst = n - 1
		for maxFirst > 0 && sum(widths[maxFirst-1:]) <= avail {
			maxFirst--
		}
		b.first = min(b.first, maxFirst)
	}
	b.maxFirst = maxFirst

	clear(b.tabs)
	clear(b.closes)
	clear(b.xs)
	// With ‹ › the tabs start behind the left button and end before "+" and
	// the right one, each button at the edge of its side.
	x0 := 0
	if overflow {
		x0 = btn
	}
	x := x0
	last := b.first - 1 // the last tab drawn
	for i := b.first; i < n; i++ {
		// Stop at the first tab that does not fit: narrower tabs behind it
		// must not be drawn, that would leave a gap.
		if x+widths[i] > x0+avail && i > b.first {
			break
		}
		w := min(widths[i], x0+avail-x)
		r := image.Rect(x, 0, x+w, size.Y)
		b.tabs[i] = r
		if b.Close != TabCloseNever {
			b.closes[i] = image.Rect(r.Max.X-closeW, 0, r.Max.X, size.Y)
		}
		b.xs[i] = showsX(b.Close, i == current, i == b.hov-1)
		b.drawTab(gtx, th, items[i], r, b.Close, i == current, active, i == b.hov-1, b.hovers(b.closes[i]))
		x += w
		last = i
	}
	b.plus = image.Rect(x, 0, x+btn, size.Y)
	b.drawButton(gtx, th, uiicons.TabNew, "+", b.plus, th.FgDim, true)
	b.left, b.right = image.Rectangle{}, image.Rectangle{}
	b.markLeft, b.markRight = false, false
	if overflow {
		b.left = image.Rect(0, 0, btn, size.Y)
		b.right = image.Rect(size.X-btn, 0, size.X, size.Y)
		// Buttons at the stop are greyed out.
		l, r := th.FgDim, th.FgDim
		if b.first <= 0 {
			l = th.FgOff
		}
		if b.first >= maxFirst {
			r = th.FgOff
		}
		// A question waiting in a tab out of view marks the button
		// towards it.
		hidden := func(its []TabItem) bool {
			return slices.ContainsFunc(its, func(it TabItem) bool { return it.Question })
		}
		if b.markLeft = hidden(items[:min(b.first, n)]); b.markLeft {
			l = th.Attention
		}
		if b.markRight = hidden(items[min(last+1, n):]); b.markRight {
			r = th.Attention
		}
		b.drawButton(gtx, th, uiicons.TabScrollLeft, "‹", b.left, l, b.first > 0)
		b.drawButton(gtx, th, uiicons.TabScrollRight, "›", b.right, r, b.first < maxFirst)
	}
	b.layoutTip(gtx, th, maxFirst)
	b.layoutTextTip(gtx, th, items)

	if i := b.insert - 1; i >= 0 {
		b.drawInsert(gtx, th, i, x)
	}
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &b.tag)
	area.Pop()
	return layout.Dimensions{Size: size}
}

func (b *TabBar) drawTab(gtx layout.Context, th *theme.Theme, it TabItem, r image.Rectangle, mode TabCloseMode, current, active, hover, closeHover bool) {
	st := op.Offset(r.Min).Push(gtx.Ops)
	defer st.Pop()
	size := r.Size()
	switch {
	case current:
		theme.Fill(gtx, th.Bg, size)
		mark := th.FgOff
		if active {
			mark = th.Accent
		}
		theme.Fill(gtx, mark, image.Pt(size.X, gtx.Dp(2)))
	case hover:
		theme.Fill(gtx, th.BarHover, size)
	}
	if it.Question {
		theme.Fill(gtx, th.Attention, image.Pt(size.X, gtx.Dp(2)))
	}
	// separator
	line := op.Offset(image.Pt(size.X-1, gtx.Dp(4))).Push(gtx.Ops)
	theme.Fill(gtx, th.Border, image.Pt(1, size.Y-gtx.Dp(8)))
	line.Pop()

	// showX: the × is drawn; end: the room at the right end the name
	// leaves free (for the × or as padding).
	showX := showsX(mode, current, hover)
	closeW := gtx.Dp(tabClose)
	end := gtx.Dp(th.Pad)
	if showX || mode == TabCloseAlways {
		end = closeW
	}
	tgtx := gtx
	tgtx.Constraints = layout.Exact(image.Pt(max(size.X-end, 0), size.Y))
	var slot int
	switch {
	case it.Question:
		slot = layoutQuestionMark(tgtx, th)
	case it.Busy:
		slot = layoutBusyMark(tgtx, th)
	default:
		slot = layoutIcon(tgtx, th, it.Icon)
	}
	c := th.FgDim
	if current {
		c = th.Fg
	}
	if lockIcon(gtx, th, it) {
		// The lock between the folder icon and the text.
		lst := op.Offset(image.Pt(slot+gtx.Dp(th.Pad), 0)).Push(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints = layout.Exact(image.Pt(gtx.Dp(th.UIIcon), size.Y))
		uiIcon(lgtx, th, it.Lock.lockID(), c)
		lst.Pop()
		slot += uiSlot(gtx, th)
	}
	tgtx.Constraints = layout.Exact(image.Pt(max(size.X-end-slot, 0), size.Y))
	tst := op.Offset(image.Pt(slot, 0)).Push(gtx.Ops)
	th.Text(tgtx, tabText(gtx, th, it), text.Start, c)
	tst.Pop()
	if showX {
		cst := op.Offset(image.Pt(size.X-closeW-gtx.Dp(2), 0)).Push(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Exact(image.Pt(closeW, size.Y))
		cc := th.FgDim
		if closeHover {
			// A rounded square behind the ×: the tab itself may already
			// show the hover color.
			s := min(closeW, size.Y) - gtx.Dp(6)
			o := image.Pt((closeW-s)/2, (size.Y-s)/2)
			rr := clip.UniformRRect(image.Rectangle{Min: o, Max: o.Add(image.Pt(s, s))}, gtx.Dp(3)).Push(gtx.Ops)
			paint.Fill(gtx.Ops, th.Border)
			rr.Pop()
			cc = th.Fg
		}
		iconOrText(cgtx, th, uiicons.TabClose, "×", cc)
		cst.Pop()
	}
}

// showsX reports whether a tab shows its × in mode.
func showsX(mode TabCloseMode, current, hover bool) bool {
	switch mode {
	case TabCloseAlways:
		return current || hover
	case TabCloseHover:
		return hover
	}
	return false
}

// tabWidth is the width of tab it in the bar: its natural one between the
// limits.
func tabWidth(gtx layout.Context, th *theme.Theme, it TabItem, mode TabCloseMode) int {
	return min(max(tabNaturalWidth(gtx, th, it, mode), gtx.Dp(tabMinWidth)), gtx.Dp(tabMaxWidth))
}

// tabNaturalWidth is the width tab it needs to show its whole name; only
// TabCloseAlways keeps room for the ×, the others a padding after the name.
func tabNaturalWidth(gtx layout.Context, th *theme.Theme, it TabItem, mode TabCloseMode) int {
	end := gtx.Dp(th.Pad)
	if mode == TabCloseAlways {
		end = gtx.Dp(tabClose)
	}
	w := th.TextWidth(gtx, tabText(gtx, th, it)) + end
	if it.Icon != nil || it.Busy || it.Question {
		w += iconSlot(gtx, th)
	}
	if lockIcon(gtx, th, it) {
		w += uiSlot(gtx, th)
	}
	return w
}

// LayoutTabGhost draws tab it as it follows the pointer while it is
// dragged to the other lister, at the current offset, as wide and with the
// × as the current tab in a bar with mode.
func LayoutTabGhost(gtx layout.Context, th *theme.Theme, it TabItem, mode TabCloseMode) {
	var b TabBar
	size := image.Pt(tabWidth(gtx, th, it, mode), b.Height(gtx, th))
	b.drawTab(gtx, th, it, image.Rectangle{Max: size}, mode, true, true, false, false)
	theme.Frame(gtx, th.Accent, size, max(gtx.Dp(1), 1))
}

// drawInsert draws the insertion mark before tab i; end is the right edge
// of the visible tabs.
func (b *TabBar) drawInsert(gtx layout.Context, th *theme.Theme, i, end int) {
	x := end
	if i < len(b.tabs) && !b.tabs[i].Empty() {
		x = b.tabs[i].Min.X
	}
	w := max(gtx.Dp(2), 1)
	st := op.Offset(image.Pt(max(x-w/2, 0), 0)).Push(gtx.Ops)
	theme.Fill(gtx, th.Accent, image.Pt(w, b.size.Y))
	st.Pop()
}

// drawButton draws a button of the bar in r; an enabled button under the
// pointer gets the hover color, the pressed color while the primary button is held on it.
func (b *TabBar) drawButton(gtx layout.Context, th *theme.Theme, id, sym string, r image.Rectangle, c color.NRGBA, enabled bool) {
	st := op.Offset(r.Min).Push(gtx.Ops)
	gtx.Constraints = layout.Exact(r.Size())
	if enabled && b.hovers(r) {
		pressed := b.down && b.downAt.In(r)
		if pressed {
			b.pressed = r
		}
		theme.ButtonFill(gtx, th, true, pressed, r.Size())
		c = th.Fg
	}
	iconOrText(gtx, th, id, sym, c)
	st.Pop()
}

// PressedRect returns the button (+ ‹ ›) drawn pressed in the last layout;
// empty for none.
func (b *TabBar) PressedRect() image.Rectangle { return b.pressed }

// lockIcon reports whether tab it shows the theme's lock icon.
func lockIcon(gtx layout.Context, th *theme.Theme, it TabItem) bool {
	return it.Lock != TabUnlocked && hasUIIcon(gtx, th, it.Lock.lockID())
}

// tabText is the text of tab it; locked tabs without lock icon get 🔒
// (🔓 soft).
func tabText(gtx layout.Context, th *theme.Theme, it TabItem) string {
	if it.Lock != TabUnlocked && !lockIcon(gtx, th, it) {
		if it.Lock == TabLockSoft {
			return "🔓 " + it.Label
		}
		return "🔒 " + it.Label
	}
	return it.Label
}

func resize(rs []image.Rectangle, n int) []image.Rectangle {
	if cap(rs) < n {
		return make([]image.Rectangle, n)
	}
	return rs[:n]
}

func sum(ws []int) int {
	s := 0
	for _, w := range ws {
		s += w
	}
	return s
}

// PlusRect returns the + button of the last layout, relative to the bar.
func (b *TabBar) PlusRect() image.Rectangle { return b.plus }

// TabRect returns the area of tab i in the last layout, relative to the
// bar (empty if hidden or unknown).
func (b *TabBar) TabRect(i int) image.Rectangle {
	if i < 0 || i >= len(b.tabs) {
		return image.Rectangle{}
	}
	return b.tabs[i]
}

// CloseRect returns the area of the × of tab i in the last layout.
func (b *TabBar) CloseRect(i int) image.Rectangle { return b.closes[i] }

// pastMiddle reports whether p has crossed the middle of tab to, coming
// from tab from.
func (b *TabBar) pastMiddle(p image.Point, from, to int) bool {
	mid := (b.tabs[to].Min.X + b.tabs[to].Max.X) / 2
	if to > from {
		return p.X >= mid
	}
	return p.X <= mid
}
