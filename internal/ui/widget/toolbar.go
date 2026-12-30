package widget

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// ToolIcon returns the icon of a toolbar button at px×px pixels; off asks
// for the look of a disabled button.
type ToolIcon func(px int, off bool) Icon

// ToolButton is a button of a Toolbar: an icon, a text or both, or a
// separator.
type ToolButton struct {
	Text      string
	Tip       string   // tooltip; "" for none
	Icon      ToolIcon // nil: no icon
	Separator bool     // a thin line between groups of buttons
	Disabled  bool     // greyed, clicks do nothing; for Split only the main part
	Menu      bool     // shows an arrow; a click anywhere opens its menu
	Split     bool     // has an arrow of its own that opens its menu
	Notice    bool     // a dot at the top right of the icon (or the text): something waits
	// On draws the button as pressed: what its command sets holds (a
	// switch that is on). For Split only the main part; never when
	// Disabled.
	On bool
}

// hasArrow reports whether it shows the arrow of a menu.
func (it ToolButton) hasArrow() bool { return it.Menu || it.Split }

// ToolClick is the outcome of a click on a toolbar: the button (Index; -1
// for none, ToolMore for the more button) and whether it asks for the
// button's menu (Arrow).
type ToolClick struct {
	Index int
	Arrow bool
	// Drag is the state of an Alt-drag of a button at the end of the
	// frame (ToolDragNone if there is none or nothing happened).
	Drag ToolDrag
	// Context is a press of the secondary button anywhere on the bar, at
	// Pos (bar coordinates); not while a button is dragged. ContextButton
	// is the shown button below it (its arrow included), -1 for none.
	Context       bool
	Pos           f32.Point
	ContextButton int
}

// ToolDragKind says what happened to an Alt-drag of a toolbar button.
type ToolDragKind int

const (
	ToolDragNone   ToolDragKind = iota
	ToolDragMoved               // started or moved
	ToolDragEnded               // released at Pos
	ToolDragCancel              // cancelled (Esc is the caller's)
)

// ToolDrag is a button being dragged with Alt: Index is the button
// (ToolGrip for the whole bar, dragged by its grip), Pos the pointer in bar
// coordinates (it may be outside the bar). Grab is, for ToolGrip, how far
// right of the first button the grip was pressed.
type ToolDrag struct {
	Kind  ToolDragKind
	Index int
	Pos   f32.Point
	Grab  float32
}

// toolPress is a press with Alt on a button that may become a drag.
type toolPress struct {
	on     bool
	active bool // moved beyond dragSlop: a drag, the press no longer clicks
	index  int
	at     f32.Point
	grab   float32 // ToolDrag.Grab
}

// ToolMore is the index of a click on the button that lists the buttons
// that do not fit.
const ToolMore = -2

// ToolGrip is the index of a drag of the whole bar: a press with Alt on
// its grip, GripWidth from where its buttons start (GripX).
const ToolGrip = -3

// GripWidth is the width of the grip at the left edge of a bar; it lies
// over the buttons.
const GripWidth unit.Dp = 8

// moreSymbol marks the button for the buttons that do not fit.
const moreSymbol = "»"

// Toolbar is a row of buttons with icons and texts. Buttons that do not
// fit the width are left out from the end; a button at the end (ToolMore)
// stands for them.
type Toolbar struct {
	// Wake asks for a frame after d (for the tooltip delay).
	Wake func(d time.Duration)
	// AltDrag lets a press with Alt on a shown button drag it beyond
	// dragSlop instead of clicking it (reported in ToolClick.Drag).
	AltDrag bool
	// End puts the buttons at the right end of the bar when they all fit;
	// else they start at the left as always.
	End bool
	// Gap is the room in pixels before the buttons: at the left, with End
	// at the right of them. When they do not all fit it stays as far as
	// the more button leaves room: before the buttons, with End after the
	// more button.
	Gap int
	// Room is the space tooltips stay inside, horizontally, in the
	// coordinates of the bar (the window, for a bar narrower than it);
	// empty: the width of the bar.
	Room image.Rectangle
	// Grip draws the grip over the left edge of the first button (GripX,
	// GripWidth wide). A press with Alt there drags the bar (ToolGrip)
	// whether it is drawn or not, if AltDrag allows it.
	Grip bool
	// Open is the button whose menu is open (Arrow: the arrow of a split
	// button; ToolMore: the more button), nil for none; it is drawn pressed.
	// The caller sets it before each Layout.
	Open *ToolClick
	// Icon is the size of the icons of the buttons, 0 for th.UIIcon. The
	// bar grows with it (Height), the buttons too.
	Icon unit.Dp

	tag     int // of the bar: presses for dragging
	press   toolPress
	altOver bool // the pointer is over the bar with Alt held, as its last event said
	buttons []widget.Clickable
	arrows  []widget.Clickable // the arrows of split buttons
	more    widget.Clickable
	rects   []image.Rectangle // of the buttons in the last layout; empty: not shown
	arrowRs []image.Rectangle // of the arrows of split buttons; empty: none
	moreR   image.Rectangle   // of the more button; empty: all fit
	hidden  int               // first button not shown
	start   int               // x of the first button in the last layout
	pressed ToolClick         // drawn pressed in the last layout; Index -1: none
	tip     Tooltip
}

// Height is the height of the bar in pixels: the bar height of th, more
// for large icons (Icon).
func (b *Toolbar) Height(gtx layout.Context, th *theme.Theme) int {
	return max(gtx.Dp(th.BarHeight), gtx.Dp(b.iconDp(th)+8))
}

// iconDp is the size of the icons of the bar: Icon, th.UIIcon if unset.
func (b *Toolbar) iconDp(th *theme.Theme) unit.Dp {
	if b.Icon > 0 {
		return b.Icon
	}
	return th.UIIcon
}

// Rect returns the rectangle of button i in the last layout (bar
// coordinates); empty if it was not shown.
func (b *Toolbar) Rect(i int) image.Rectangle {
	if i < 0 || i >= len(b.rects) {
		return image.Rectangle{}
	}
	return b.rects[i]
}

// ArrowRect returns the rectangle of the arrow of split button i in the
// last layout (bar coordinates); empty if it has none or was not shown.
func (b *Toolbar) ArrowRect(i int) image.Rectangle {
	if i < 0 || i >= len(b.arrowRs) {
		return image.Rectangle{}
	}
	return b.arrowRs[i]
}

// MoreRect returns the rectangle of the more button in the last layout;
// empty if all buttons fit.
func (b *Toolbar) MoreRect() image.Rectangle { return b.moreR }

// Hidden returns the index of the first button left out in the last
// layout; the number of buttons if all fit.
func (b *Toolbar) Hidden() int { return b.hidden }

// GripX returns where the buttons start in the last layout (bar
// coordinates): the left edge of the grip.
func (b *Toolbar) GripX() int { return b.start }

// Dragging reports whether a button is being dragged.
func (b *Toolbar) Dragging() bool { return b.press.active }

// AltOver reports whether the pointer is over the bar with Alt held, as its
// last pointer event said (Alt pressed or released without moving the
// pointer is not seen).
func (b *Toolbar) AltOver() bool { return b.altOver }

// CancelDrag ends a drag without a drop (Esc); its release does nothing.
func (b *Toolbar) CancelDrag() { b.press = toolPress{} }

// InsertAt returns where a button dropped at x (bar coordinates) goes: the
// index of the shown button it goes before, Hidden() behind the last
// shown one. The left half of a button is before it, the right half
// behind it.
func (b *Toolbar) InsertAt(x int) int {
	for i := range b.hidden {
		if r := b.rects[i]; !r.Empty() && x < (r.Min.X+r.Max.X)/2 {
			return i
		}
	}
	return b.hidden
}

// InsertX returns the x of the gap before button i as InsertAt counts it
// (bar coordinates).
func (b *Toolbar) InsertX(i int) int {
	if i < b.hidden && i < len(b.rects) {
		return b.rects[i].Min.X
	}
	if b.hidden > 0 && b.hidden <= len(b.rects) {
		return b.rects[b.hidden-1].Max.X
	}
	return b.start
}

// buttonAt returns the shown button at pos (bar coordinates); -1 for none.
func (b *Toolbar) buttonAt(pos f32.Point) int {
	pt := image.Pt(int(pos.X), int(pos.Y))
	for i := range min(b.hidden, len(b.rects)) {
		if pt.In(b.rects[i]) {
			return i
		}
	}
	return -1
}

// dragEvents turns presses with Alt on a shown button, or on the grip,
// that move beyond dragSlop into drags; the bar then grabs the pointer, so
// the button does not click. A press of the secondary button is reported
// as Context. It notes whether Alt is held over the bar (AltOver).
func (b *Toolbar) dragEvents(gtx layout.Context) ToolClick {
	c := ToolClick{Index: -1, ContextButton: -1}
	d := &c.Drag
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &b.tag,
			Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Move | pointer.Enter | pointer.Leave})
		if !ok {
			return c
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Leave, pointer.Cancel:
			b.altOver = false
		case pointer.Release:
		default:
			b.altOver = pe.Modifiers.Contain(key.ModAlt)
		}
		p := &b.press
		switch pe.Kind {
		case pointer.Press:
			if pe.Buttons == pointer.ButtonSecondary {
				if !p.active {
					c.Context, c.Pos, c.ContextButton = true, pe.Position, b.buttonAt(pe.Position)
				}
				continue
			}
			*p = toolPress{}
			if !b.AltDrag || pe.Buttons != pointer.ButtonPrimary || !pe.Modifiers.Contain(key.ModAlt) {
				continue
			}
			pt := image.Pt(int(pe.Position.X), int(pe.Position.Y))
			if pt.X >= b.start && pt.X < b.start+gtx.Dp(GripWidth) { // the grip goes first
				*p = toolPress{on: true, index: ToolGrip, at: pe.Position, grab: pe.Position.X - float32(b.start)}
				continue
			}
			for i := range b.hidden {
				if pt.In(b.rects[i]) {
					*p = toolPress{on: true, index: i, at: pe.Position}
				}
			}
		case pointer.Drag:
			if !p.on {
				continue
			}
			if !p.active {
				dd := pe.Position.Sub(p.at)
				if slop := float32(gtx.Dp(dragSlop)); dd.X*dd.X+dd.Y*dd.Y < slop*slop {
					continue
				}
				p.active = true
				gtx.Execute(pointer.GrabCmd{Tag: &b.tag, ID: pe.PointerID})
			}
			*d = ToolDrag{Kind: ToolDragMoved, Index: p.index, Pos: pe.Position, Grab: p.grab}
		case pointer.Release, pointer.Cancel:
			if p.active {
				*d = ToolDrag{Kind: ToolDragEnded, Index: p.index, Pos: pe.Position, Grab: p.grab}
				if pe.Kind == pointer.Cancel {
					d.Kind = ToolDragCancel
				}
			}
			*p = toolPress{}
		}
	}
}

// Pressed returns the button drawn pressed in the last layout (Arrow: the
// arrow of a split button or a menu button), Index -1 for none.
func (b *Toolbar) Pressed() ToolClick { return b.pressed }

// TipShown returns the tooltip drawn by the last Layout, "" if none.
func (b *Toolbar) TipShown() string { return b.tip.Drawn() }

// buttonWidth returns the width of button it in pixels.
func (b *Toolbar) buttonWidth(gtx layout.Context, th *theme.Theme, it ToolButton) int {
	pad := gtx.Dp(th.Pad)
	if it.Separator {
		return pad + 1
	}
	w := pad
	if it.Icon != nil {
		w += gtx.Dp(b.iconDp(th)) + pad
	}
	if it.Text != "" {
		w += th.TextWidth(gtx, it.Text) + pad
	}
	w = max(w, b.Height(gtx, th))
	if it.hasArrow() {
		w += arrowWidth(gtx, th)
	}
	return w
}

// arrowWidth is the width of the arrow of a menu button in pixels.
func arrowWidth(gtx layout.Context, th *theme.Theme) int {
	return gtx.Dp(th.UIIcon)
}

// Width returns the width items take side by side in pixels: the width of
// the bar when it shows them all.
func (b *Toolbar) Width(gtx layout.Context, th *theme.Theme, items []ToolButton) int {
	total := 0
	for _, it := range items {
		total += b.buttonWidth(gtx, th, it)
	}
	return total
}

// fit returns how many of items fit into width w (separators at the end
// left out) and whether the more button is needed.
func (b *Toolbar) fit(gtx layout.Context, th *theme.Theme, items []ToolButton, w int) (int, bool) {
	widths := make([]int, len(items))
	total := 0
	for i, it := range items {
		widths[i] = b.buttonWidth(gtx, th, it)
		total += widths[i]
	}
	if total <= w {
		return len(items), false
	}
	w -= b.Height(gtx, th) // the more button, square
	n, x := 0, 0
	for n < len(items) && x+widths[n] <= w {
		x += widths[n]
		n++
	}
	for n > 0 && items[n-1].Separator {
		n--
	}
	return n, true
}

// Layout draws the bar in the width of gtx and returns the click: the
// button, ToolMore for the more button, Index -1 for none.
func (b *Toolbar) Layout(gtx layout.Context, th *theme.Theme, items []ToolButton) ToolClick {
	for len(b.buttons) < len(items) {
		b.buttons = append(b.buttons, widget.Clickable{})
		b.arrows = append(b.arrows, widget.Clickable{})
	}
	clicked := b.dragEvents(gtx)
	for i, it := range items {
		for b.buttons[i].Clicked(gtx) {
			if !it.Disabled && !it.Separator && i < b.hidden {
				clicked.Index, clicked.Arrow = i, it.Menu
			}
		}
		for b.arrows[i].Clicked(gtx) {
			if it.Split && i < b.hidden {
				clicked.Index, clicked.Arrow = i, true
			}
		}
	}
	for b.more.Clicked(gtx) {
		if b.hidden < len(items) {
			clicked.Index, clicked.Arrow = ToolMore, false
		}
	}
	if clicked.Index != -1 || clicked.Context {
		b.tip.Reset() // no tooltip over what the click changed
	}

	h := b.Height(gtx, th)
	size := image.Pt(gtx.Constraints.Max.X, h)
	theme.Fill(gtx, th.Bar, size)
	// The bar is the parent of its buttons: it sees their presses too.
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &b.tag)
	n, more := b.fit(gtx, th, items, size.X)
	gap := 0 // kept when they do not all fit
	if more {
		gap = min(max(b.Gap, 0), max(size.X-h, 0))
		n, _ = b.fit(gtx, th, items, size.X-gap)
	}
	b.pressed = ToolClick{Index: -1}
	open := func(i int, arrow bool) bool {
		return b.Open != nil && b.Open.Index == i && b.Open.Arrow == arrow
	}
	b.hidden = n
	b.rects = make([]image.Rectangle, len(items))
	b.arrowRs = make([]image.Rectangle, len(items))
	b.moreR = image.Rectangle{}

	pad := gtx.Dp(th.Pad)
	px := gtx.Dp(b.iconDp(th))
	aw := arrowWidth(gtx, th)
	hovered := 0 // hovered button + 1; len(items)+1 for the more button
	x := 0
	switch {
	case more && !b.End:
		x = gap
	case more:
	case b.End:
		x = max(size.X-b.Width(gtx, th, items)-max(b.Gap, 0), 0)
	default:
		x = min(max(b.Gap, 0), max(size.X-b.Width(gtx, th, items), 0))
	}
	b.start = x
	for i, it := range items[:n] {
		w := b.buttonWidth(gtx, th, it)
		r := image.Rect(x, 0, x+w, h)
		b.rects[i] = r
		x += w
		st := op.Offset(r.Min).Push(gtx.Ops)
		if it.Separator {
			m := gtx.Dp(5)
			line := op.Offset(image.Pt(w/2, m)).Push(gtx.Ops)
			theme.Fill(gtx, th.Border, image.Pt(1, h-2*m))
			line.Pop()
			st.Pop()
			continue
		}
		// The main part; a split button has its arrow beside it.
		main := image.Pt(w, h)
		if it.Split {
			main.X -= aw
		}
		c := th.Fg
		if it.Disabled {
			c = th.FgOff
		}
		btn := &b.buttons[i]
		bgtx := gtx
		if it.Disabled {
			bgtx = gtx.Disabled()
		}
		bgtx.Constraints = layout.Exact(main)
		mainHot := false
		btn.Layout(bgtx, func(gtx layout.Context) layout.Dimensions {
			hot := !it.Disabled && btn.Hovered()
			// A menu button opens its menu as an arrow click (ToolClick).
			pressed := hot && btn.Pressed() || it.Menu && open(i, true)
			if pressed {
				b.pressed = ToolClick{Index: i, Arrow: it.Menu}
			}
			theme.ButtonFill(gtx, th, hot, pressed || it.On && !it.Disabled, gtx.Constraints.Max)
			if hot {
				hovered, mainHot = i+1, true
				pointer.CursorPointer.Add(gtx.Ops)
			}
			tx, tw := pad, main.X
			if it.Menu {
				tw -= aw
				drawArrow(gtx, th, tw, aw, c)
			}
			if it.Icon != nil {
				drawIcon(gtx, it.Icon(px, it.Disabled), pad, px)
				tx += px + pad
			}
			if it.Text != "" {
				tgtx := gtx
				tgtx.Constraints = layout.Exact(image.Pt(max(tw-tx, 0), h))
				ts := op.Offset(image.Pt(tx, 0)).Push(gtx.Ops)
				th.Text(tgtx, it.Text, text.Start, c)
				ts.Pop()
			}
			if it.Notice {
				if it.Icon != nil {
					drawNotice(gtx, th, pad+px, (h-px)/2+gtx.Dp(1))
				} else {
					drawNotice(gtx, th, tw-pad/2, h/4)
				}
			}
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		if it.Split {
			b.arrowRs[i] = image.Rect(r.Min.X+main.X, 0, r.Max.X, h)
			arr := &b.arrows[i]
			as := op.Offset(image.Pt(main.X, 0)).Push(gtx.Ops)
			agtx := gtx
			agtx.Constraints = layout.Exact(image.Pt(aw, h))
			arrowHot := false
			arr.Layout(agtx, func(gtx layout.Context) layout.Dimensions {
				hot := arr.Hovered()
				pressed := hot && arr.Pressed() || open(i, true)
				if pressed {
					b.pressed = ToolClick{Index: i, Arrow: true}
					arrowHot = true // the line between the parts
				}
				theme.ButtonFill(gtx, th, hot, pressed, gtx.Constraints.Max)
				if hot {
					hovered, arrowHot = i+1, true
					pointer.CursorPointer.Add(gtx.Ops)
				}
				drawArrow(gtx, th, 0, aw, th.Fg)
				return layout.Dimensions{Size: gtx.Constraints.Max}
			})
			if mainHot || arrowHot { // the line between the two parts
				theme.Fill(gtx, th.Border, image.Pt(1, h))
			}
			as.Pop()
		}
		st.Pop()
	}
	if more {
		r := image.Rect(size.X-h, 0, size.X, h)
		if b.End {
			r = r.Sub(image.Pt(gap, 0))
		}
		b.moreR = r
		st := op.Offset(r.Min).Push(gtx.Ops)
		mgtx := gtx
		mgtx.Constraints = layout.Exact(r.Size())
		b.more.Layout(mgtx, func(gtx layout.Context) layout.Dimensions {
			hot := b.more.Hovered()
			pressed := hot && b.more.Pressed() || open(ToolMore, false)
			if pressed {
				b.pressed = ToolClick{Index: ToolMore}
			}
			theme.ButtonFill(gtx, th, hot, pressed, gtx.Constraints.Max)
			if hot {
				hovered = len(items) + 1
				pointer.CursorPointer.Add(gtx.Ops)
			}
			th.Text(gtx, moreSymbol, text.Middle, th.Fg)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		st.Pop()
	}
	if b.Grip {
		gs := op.Offset(image.Pt(b.start, 0)).Push(gtx.Ops)
		b.drawGrip(gtx, th, h)
		gs.Pop()
	}
	area.Pop()

	b.tip.Wake, b.tip.Room = b.Wake, b.Room
	var tip string
	var r image.Rectangle
	switch i := hovered - 1; {
	case clicked.Index != -1 || hovered == 0 || b.press.active:
		hovered = 0
	case i == len(items):
		tip, r = i18n.T("More buttons"), b.moreR
	default:
		tip, r = items[i].Tip, b.rects[i]
	}
	b.tip.Layout(gtx, th, hovered, tip, r)
	return clicked
}

// drawGrip draws the grip over the left edge of the buttons of a bar of
// height h (at the origin): two
// columns of dots on the color of the bar, with the grab cursor.
func (b *Toolbar) drawGrip(gtx layout.Context, th *theme.Theme, h int) {
	w := gtx.Dp(GripWidth)
	area := clip.Rect{Max: image.Pt(w, h)}.Push(gtx.Ops)
	defer area.Pop()
	theme.Fill(gtx, th.Bar, image.Pt(w, h))
	cur := pointer.CursorGrab
	if b.press.active && b.press.index == ToolGrip {
		cur = pointer.CursorGrabbing
	}
	cur.Add(gtx.Ops)
	dot, step := max(gtx.Dp(2), 1), gtx.Dp(4)
	for _, x := range []int{w/2 - dot - dot/2, w/2 + dot/2} {
		for y := gtx.Dp(5); y+dot <= h-gtx.Dp(5); y += step {
			st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
			theme.Fill(gtx, th.FgDim, image.Pt(dot, dot))
			st.Pop()
		}
	}
}

// drawArrow draws the arrow of a menu button in color c, in the column of
// width w at x.
func drawArrow(gtx layout.Context, th *theme.Theme, x, w int, c color.NRGBA) {
	st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
	agtx := gtx
	agtx.Constraints = layout.Exact(image.Pt(w, gtx.Constraints.Max.Y))
	iconOrText(agtx, th, uiicons.MenuScrollDown, "▾", c)
	st.Pop()
}
