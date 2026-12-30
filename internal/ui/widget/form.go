package widget

import (
	"image"
	"image/color"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// choice is a column of rows of which one is chosen, as a focusable
// control: ↑ ↓ Home End and a click choose, and the choice counts at once.
type choice struct {
	Value   int // the chosen row
	focused bool
	rows    []image.Rectangle // of the last layout, in the control
	// none: no row is chosen; every choice counts, the row of Value too.
	none  bool
	typed string // printable text typed in the last update
	// across: the rows stand side by side; ← → choose too.
	across bool
}

// Tag is the tag of the control, for key.FocusCmd and further filters of
// the caller (such as Tab).
func (c *choice) Tag() event.Tag { return c }

// Focused reports whether the control has the keyboard focus.
func (c *choice) Focused() bool { return c.focused }

// update handles the input for n rows; off ignores choices (a click still
// takes the focus). It reports whether Value changed.
func (c *choice) update(gtx layout.Context, n int, off bool) bool {
	k := func(name key.Name) event.Filter { return key.Filter{Focus: c, Name: name} }
	changed := false
	c.typed = ""
	filters := []event.Filter{key.FocusFilter{Target: c},
		k(key.NameUpArrow), k(key.NameDownArrow), k(key.NameHome), k(key.NameEnd),
		pointer.Filter{Target: c, Kinds: pointer.Press}}
	if c.across {
		filters = append(filters, k(key.NameLeftArrow), k(key.NameRightArrow))
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		v := c.Value
		chose := false // a key or a click that chooses, for none
		switch e := ev.(type) {
		case key.FocusEvent:
			c.focused = e.Focus
		case key.EditEvent:
			if !off {
				c.typed += e.Text
			}
		case key.Event:
			if e.State != key.Press || off {
				continue
			}
			switch e.Name {
			case key.NameUpArrow, key.NameLeftArrow:
				v--
			case key.NameDownArrow, key.NameRightArrow:
				v++
			case key.NameHome:
				v = 0
			case key.NameEnd:
				v = n - 1
			}
			chose = true
		case pointer.Event:
			if e.Buttons != pointer.ButtonPrimary {
				continue
			}
			gtx.Execute(key.FocusCmd{Tag: c})
			if off {
				continue
			}
			pt := image.Pt(int(e.Position.X), int(e.Position.Y))
			for i, r := range c.rows {
				if pt.In(r) {
					v, chose = i, true
				}
			}
		}
		if v = max(min(v, n-1), 0); v != c.Value || c.none && chose {
			c.Value, changed = v, true
		}
	}
	return changed
}

// area registers the control for input over size.
func (c *choice) area(gtx layout.Context, size image.Point, off bool) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, c)
	if !off {
		pointer.CursorPointer.Add(gtx.Ops)
	}
}

// RadioGroup is a column of options of which one is chosen (Value); with
// Horizontal a row of them.
type RadioGroup struct {
	choice
	// Horizontal lays the options out side by side, each as wide as its
	// label; ← → choose as ↑ ↓ do.
	Horizontal bool
}

// Update handles the input for n options; off (disabled) ignores choices.
// It reports whether Value changed. Call it before Layout.
func (g *RadioGroup) Update(gtx layout.Context, n int, off bool) bool {
	g.across = g.Horizontal
	return g.update(gtx, n, off)
}

// Layout draws the options, one per row (side by side if Horizontal), as
// wide as the constraints; the chosen one is framed while the group has
// the focus. The mark and the label of an option take clicks, not the space
// right of them.
func (g *RadioGroup) Layout(gtx layout.Context, th *theme.Theme, labels []string, off bool) layout.Dimensions {
	rowH := gtx.Dp(th.RowHeight)
	w := gtx.Constraints.Max.X
	g.rows = g.rows[:0]
	fg := th.Fg
	if off {
		fg = th.FgOff
	}
	x := 0      // the right end of the last option, if Horizontal
	widest := 0 // of the options, if not
	for i, l := range labels {
		tw := th.TextWidth(gtx, l)
		r := image.Rect(0, i*rowH, min(rowH+tw+2*gtx.Dp(th.Pad), w), (i+1)*rowH)
		widest = max(widest, r.Dx())
		if g.Horizontal {
			lw := rowH + tw + 3*gtx.Dp(th.Pad)
			r = image.Rect(x, 0, x+lw, rowH)
			x += lw
		}
		g.rows = append(g.rows, r)
		st := op.Offset(r.Min).Push(gtx.Ops)
		mark(gtx, th, rowH, fg, i == g.Value, true)
		lg := gtx
		lg.Constraints = layout.Exact(image.Pt(max(r.Dx()-rowH, 0), rowH))
		lo := op.Offset(image.Pt(rowH, 0)).Push(gtx.Ops)
		th.Text(lg, l, text.Start, fg)
		lo.Pop()
		if i == g.Value && g.focused {
			lw := min(tw+2*gtx.Dp(th.Pad), max(r.Dx()-rowH, 0))
			fo := op.Offset(image.Pt(rowH, 0)).Push(gtx.Ops)
			theme.Frame(gtx, th.Cursor, image.Pt(lw, rowH), gtx.Dp(1))
			fo.Pop()
		}
		st.Pop()
	}
	if g.Horizontal {
		size := image.Pt(min(x, w), rowH)
		g.area(gtx, size, off)
		return layout.Dimensions{Size: size}
	}
	h := len(labels) * rowH
	defer clip.Rect{Max: image.Pt(widest, h)}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &g.choice)
	if !off {
		for _, r := range g.rows { // no hand right of a shorter option
			st := clip.Rect(r).Push(gtx.Ops)
			pointer.CursorPointer.Add(gtx.Ops)
			st.Pop()
		}
	}
	return layout.Dimensions{Size: image.Pt(w, h)}
}

// PageList is the list of the pages of a panel, one chosen (Value). While
// Off it is grey and takes no clicks, not even for the focus. While None no
// page is shown chosen, and every click or key that chooses counts, even
// for the page of Value.
type PageList struct {
	choice
	Off  bool
	None bool
	// Notices marks pages with a dot at the right: something waits there;
	// nil for none.
	Notices []bool
}

// Update handles the input for n pages. It reports whether Value changed
// (with None: whether a page was chosen). Call it before Layout.
func (p *PageList) Update(gtx layout.Context, n int) bool {
	p.none = p.None
	return p.update(gtx, n, p.Off)
}

// Typed returns the printable text typed in the list during the last
// Update, for a search field of the caller.
func (p *PageList) Typed() string { return p.typed }

// Layout draws the pages, one per bar-high row, the chosen one filled.
func (p *PageList) Layout(gtx layout.Context, th *theme.Theme, labels []string) layout.Dimensions {
	rowH := gtx.Dp(th.BarHeight)
	w := gtx.Constraints.Max.X
	p.rows = p.rows[:0]
	for i, l := range labels {
		r := image.Rect(0, i*rowH, w, (i+1)*rowH)
		p.rows = append(p.rows, r)
		st := op.Offset(r.Min).Push(gtx.Ops)
		lg := gtx
		lg.Constraints = layout.Exact(r.Size())
		if i == p.Value && !p.None {
			bg := th.SelInactive
			if p.focused {
				bg = th.Sel
			}
			theme.Fill(lg, bg, r.Size())
		}
		fg := th.Fg
		if p.Off {
			fg = th.FgOff
		}
		th.Text(lg, l, text.Start, fg)
		if i < len(p.Notices) && p.Notices[i] {
			drawNotice(lg, th, w-gtx.Dp(12), rowH/2)
		}
		if i == p.Value && p.None && p.focused {
			// Where ↑ ↓ start from.
			theme.Frame(lg, th.Cursor, r.Size(), max(gtx.Dp(1), 1))
		}
		st.Pop()
	}
	size := image.Pt(w, len(labels)*rowH)
	if !p.Off {
		p.area(gtx, size, false)
	}
	return layout.Dimensions{Size: size}
}

// Checkbox is a switch with a label.
type Checkbox struct {
	Checked bool
	focused bool
}

// Tag is the tag of the box, for key.FocusCmd and further filters.
func (c *Checkbox) Tag() event.Tag { return c }

// Focused reports whether the box has the keyboard focus.
func (c *Checkbox) Focused() bool { return c.focused }

// Update handles the input: Space and a click switch it; off (disabled)
// ignores them (a click still takes the focus). It reports whether Checked
// changed. Call it before Layout.
func (c *Checkbox) Update(gtx layout.Context, off bool) bool {
	changed := false
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: c},
			key.Filter{Focus: c, Name: key.NameSpace},
			pointer.Filter{Target: c, Kinds: pointer.Press})
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			c.focused = e.Focus
		case key.Event:
			if e.State == key.Press && !off {
				c.Checked, changed = !c.Checked, !changed
			}
		case pointer.Event:
			if e.Buttons != pointer.ButtonPrimary {
				continue
			}
			gtx.Execute(key.FocusCmd{Tag: c})
			if !off {
				c.Checked, changed = !c.Checked, !changed
			}
		}
	}
	return changed
}

// Layout draws the box and its label in one row; the label is framed
// while the box has the focus. Box and label take clicks.
func (c *Checkbox) Layout(gtx layout.Context, th *theme.Theme, label string, off bool) layout.Dimensions {
	rowH := gtx.Dp(th.RowHeight)
	fg := th.Fg
	if off {
		fg = th.FgOff
	}
	mark(gtx, th, rowH, fg, c.Checked, false)
	lw := min(th.TextWidth(gtx, label)+2*gtx.Dp(th.Pad), max(gtx.Constraints.Max.X-rowH, 0))
	lg := gtx
	lg.Constraints = layout.Exact(image.Pt(lw, rowH))
	st := op.Offset(image.Pt(rowH, 0)).Push(gtx.Ops)
	th.Text(lg, label, text.Start, fg)
	if c.focused {
		theme.Frame(gtx, th.Cursor, image.Pt(lw, rowH), gtx.Dp(1))
	}
	st.Pop()
	size := image.Pt(rowH+lw, rowH)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, c)
	if !off {
		pointer.CursorPointer.Add(gtx.Ops)
	}
	return layout.Dimensions{Size: size}
}

// CheckList is a column of rows with a box each, in an order the user can
// change: ↑ ↓ Home End and a click choose the current row (Cursor), Space
// and a click on the box switch it, Alt+↑ ↓ move it.
type CheckList struct {
	Cursor  int
	focused bool
	rows    []image.Rectangle // of the last layout, in the control
	boxW    int               // width of the boxes at the left of the rows
}

// CheckListChange is a change made in a CheckList: row Index switched, or
// (Move) moved to To.
type CheckListChange struct {
	Index, To int
	Move      bool
}

// Tag is the tag of the list, for key.FocusCmd and further filters.
func (l *CheckList) Tag() event.Tag { return l }

// Focused reports whether the list has the keyboard focus.
func (l *CheckList) Focused() bool { return l.focused }

// Move returns the change that moves the current row of n rows by step,
// and whether there is one (not past the ends); for buttons of the caller.
func (l *CheckList) Move(n, step int) (CheckListChange, bool) {
	i := l.Cursor
	j := i + step
	if i < 0 || i >= n || j < 0 || j >= n {
		return CheckListChange{}, false
	}
	l.Cursor = j
	return CheckListChange{Index: i, To: j, Move: true}, true
}

// Update handles the input for n rows; off (disabled) ignores changes but
// still moves the current row. It returns the changes in their order; the
// caller applies them. Call it before Layout.
func (l *CheckList) Update(gtx layout.Context, n int, off bool) []CheckListChange {
	k := func(name key.Name) event.Filter { return key.Filter{Focus: l, Name: name} }
	var out []CheckListChange
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: l},
			key.Filter{Focus: l, Name: key.NameUpArrow, Optional: key.ModAlt},
			key.Filter{Focus: l, Name: key.NameDownArrow, Optional: key.ModAlt},
			k(key.NameHome), k(key.NameEnd), k(key.NameSpace),
			pointer.Filter{Target: l, Kinds: pointer.Press})
		if !ok {
			break
		}
		cur := l.Cursor
		switch e := ev.(type) {
		case key.FocusEvent:
			l.focused = e.Focus
		case key.Event:
			if e.State != key.Press {
				continue
			}
			step := 0
			switch e.Name {
			case key.NameUpArrow:
				step = -1
			case key.NameDownArrow:
				step = 1
			case key.NameHome:
				cur = 0
			case key.NameEnd:
				cur = n - 1
			case key.NameSpace:
				if !off && cur >= 0 && cur < n {
					out = append(out, CheckListChange{Index: cur, To: cur})
				}
			}
			if step != 0 && e.Modifiers.Contain(key.ModAlt) {
				if !off {
					if c, ok := l.Move(n, step); ok {
						out = append(out, c)
					}
				}
				continue
			}
			cur += step
		case pointer.Event:
			if e.Buttons != pointer.ButtonPrimary {
				continue
			}
			gtx.Execute(key.FocusCmd{Tag: l})
			pt := image.Pt(int(e.Position.X), int(e.Position.Y))
			for i, r := range l.rows {
				if !pt.In(r) {
					continue
				}
				cur = i
				if !off && i < n && pt.X < r.Min.X+l.boxW {
					out = append(out, CheckListChange{Index: i, To: i})
				}
			}
		}
		l.Cursor = max(min(cur, n-1), 0)
	}
	return out
}

// CheckListRowHeight is the height of a row of a CheckList, a little more
// than a row of a list.
func CheckListRowHeight(gtx layout.Context, th *theme.Theme) int {
	return gtx.Dp(th.RowHeight) + gtx.Dp(6)
}

// Layout draws the rows in a framed box as wide as the constraints, one
// row per line: the box of checked[i], the UI icon icons[i] (if icons is
// not nil) and labels[i]; unchecked rows are dimmed. The current row is
// filled, and the frame takes the cursor colour, while the list has the
// focus. The box is 1 px of frame higher than the rows.
func (l *CheckList) Layout(gtx layout.Context, th *theme.Theme, labels, icons []string, checked []bool, off bool) layout.Dimensions {
	rowH := CheckListRowHeight(gtx, th)
	b := max(gtx.Dp(1), 1)
	w := gtx.Constraints.Max.X
	size := image.Pt(w, len(labels)*rowH+2*b)
	theme.Fill(gtx, th.Bar, size)
	l.rows = l.rows[:0]
	l.boxW = b + rowH
	iconPx := gtx.Dp(th.UIIcon)
	for i, s := range labels {
		on := i < len(checked) && checked[i]
		fg := th.Fg
		switch {
		case off:
			fg = th.FgOff
		case !on:
			fg = th.FgDim
		}
		r := image.Rect(b, b+i*rowH, w-b, b+(i+1)*rowH)
		l.rows = append(l.rows, r)
		st := op.Offset(r.Min).Push(gtx.Ops)
		switch {
		case i == l.Cursor && l.focused:
			theme.Fill(gtx, th.Sel, r.Size())
		case i == l.Cursor:
			theme.Fill(gtx, th.SelInactive, r.Size())
		case i > 0: // a thin line between rows
			pad := gtx.Dp(th.Pad)
			lo := op.Offset(image.Pt(pad, 0)).Push(gtx.Ops)
			theme.Fill(gtx, th.Border, image.Pt(max(r.Dx()-2*pad, 0), b))
			lo.Pop()
		}
		markFg := th.Fg
		if off {
			markFg = th.FgOff
		}
		mark(gtx, th, rowH, markFg, on, false)
		x := rowH
		if icons != nil {
			ig := gtx
			ig.Constraints = layout.Exact(image.Pt(rowH, rowH))
			io := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
			if i < len(icons) && icons[i] != "" {
				UIIcon(ig, th, icons[i], fg, iconPx)
			}
			io.Pop()
			x += rowH
		}
		lg := gtx
		lg.Constraints = layout.Exact(image.Pt(max(r.Dx()-x, 0), rowH))
		lo := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		th.Text(lg, s, text.Start, fg)
		lo.Pop()
		st.Pop()
	}
	frame := th.Border
	if l.focused && !off {
		frame = th.Cursor
	}
	theme.Frame(gtx, frame, size, b)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, l)
	if !off {
		pointer.CursorPointer.Add(gtx.Ops)
	}
	return layout.Dimensions{Size: size}
}

// mark draws the mark of an option (round) or a box (square) centred in
// a square of side h, filled with the accent when on.
func mark(gtx layout.Context, th *theme.Theme, h int, fg color.NRGBA, on, round bool) {
	s := h * 9 / 16
	o := (h - s) / 2
	r := image.Rect(o, o, o+s, o+s)
	w := max(gtx.Dp(1), 1)
	in := r.Inset(w)
	shape := func(r image.Rectangle) clip.Op {
		if round {
			return clip.Ellipse(r).Op(gtx.Ops)
		}
		return clip.Rect(r).Op()
	}
	paint.FillShape(gtx.Ops, fg, shape(r))
	paint.FillShape(gtx.Ops, th.Bg, shape(in))
	if on {
		c := th.Accent
		if fg == th.FgOff {
			c = th.FgOff
		}
		paint.FillShape(gtx.Ops, c, shape(in.Inset(max(s/6, 1))))
	}
}
