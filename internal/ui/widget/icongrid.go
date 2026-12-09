package widget

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// IconGrid shows icons in a scrolling grid that fills its constraints: as
// many columns as fit the width. Sel is the chosen icon (filled), Cursor
// the keyboard position (framed while focused).
//
// A click chooses an icon and focuses the grid. The arrow keys, Home/End
// and Page Up/Down move the cursor, Enter and Space choose it. The wheel
// and the scrollbar (drag, click on the track) scroll by rows. With a
// Message the grid shows that text instead of icons.
//
// Update must be called in every frame.
type IconGrid struct {
	N       int
	Icon    func(i, px int) Icon // icon i at px×px pixels
	Sel     int                  // chosen icon, -1 for none
	Cursor  int                  // keyboard position, -1 for none
	Message string               // shown instead of the icons if not empty
	Dim     bool                 // icons drawn faded, no input (nothing to choose for)

	tag     int
	focused bool
	reveal  bool
	top     int // first visible row
	hover   int // -1 for none
	lastHit int
	cols    int // of the last layout
	rows    int // visible rows of the last layout
	cell    int // cell size in px of the last layout
	sb      widget.Scrollbar
	sbRows  float32 // scrollbar movement not yet applied, in rows
}

// Grid layout in dp.
const (
	GridCell unit.Dp = 36
	gridIcon unit.Dp = 24
)

// NewIconGrid returns an empty grid.
func NewIconGrid() *IconGrid {
	return &IconGrid{Sel: -1, Cursor: -1, hover: -1, lastHit: -1, cols: 1, rows: 1}
}

// Tag is the grid's focus and pointer tag.
func (g *IconGrid) Tag() event.Tag { return &g.tag }

// Focused reports whether the grid has the keyboard focus.
func (g *IconGrid) Focused() bool { return g.focused }

// Reset shows new icons: chosen sel (also the cursor), scrolled to it.
func (g *IconGrid) Reset(n, sel int) {
	g.N = n
	if sel < 0 || sel >= n {
		sel = -1
	}
	g.Sel, g.Cursor = sel, sel
	g.top, g.hover, g.lastHit = 0, -1, -1
	g.reveal = true
}

func (g *IconGrid) totalRows() int { return (g.N + g.cols - 1) / g.cols }

func (g *IconGrid) scrollTo(top int) {
	g.top = max(min(top, g.totalRows()-g.rows), 0)
}

// move puts the cursor on icon i (clamped) and keeps it visible.
func (g *IconGrid) move(i int) {
	if g.N == 0 {
		return
	}
	g.Cursor = max(min(i, g.N-1), 0)
	g.reveal = true
}

// Update processes input and returns the icon chosen in this frame.
func (g *IconGrid) Update(gtx layout.Context) (chosen int, ok bool) {
	choose := func(i int) {
		if i >= 0 && i < g.N {
			g.Sel, g.Cursor = i, i
			chosen, ok = i, true
		}
	}
	k := func(name key.Name) event.Filter { return key.Filter{Focus: &g.tag, Name: name} }
	filters := []event.Filter{
		key.FocusFilter{Target: &g.tag},
		k(key.NameReturn), k(key.NameEnter), k(key.NameSpace),
		k(key.NameLeftArrow), k(key.NameRightArrow), k(key.NameUpArrow), k(key.NameDownArrow),
		k(key.NameHome), k(key.NameEnd), k(key.NamePageUp), k(key.NamePageDown),
		pointer.Filter{Target: &g.tag,
			Kinds:   pointer.Press | pointer.Move | pointer.Enter | pointer.Leave | pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
		},
	}
	for {
		ev, more := gtx.Event(filters...)
		if !more {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			g.focused = e.Focus
		case key.Event:
			if e.State == key.Press && g.active() {
				g.key(e.Name, choose)
			}
		case pointer.Event:
			g.pointer(gtx, e, choose)
		}
	}
	return chosen, ok
}

// active reports whether there are icons to move over and choose.
func (g *IconGrid) active() bool { return g.N > 0 && g.Message == "" && !g.Dim }

func (g *IconGrid) key(name key.Name, choose func(int)) {
	switch name {
	case key.NameReturn, key.NameEnter, key.NameSpace:
		choose(g.Cursor)
		return
	}
	if g.Cursor < 0 {
		g.move(max(g.Sel, 0))
		return
	}
	cols, page := g.cols, g.cols*max(g.rows, 1)
	switch name {
	case key.NameLeftArrow:
		g.move(g.Cursor - 1)
	case key.NameRightArrow:
		g.move(g.Cursor + 1)
	case key.NameUpArrow:
		if g.Cursor >= cols {
			g.move(g.Cursor - cols)
		}
	case key.NameDownArrow:
		if g.Cursor+cols < g.N {
			g.move(g.Cursor + cols)
		}
	case key.NameHome:
		g.move(0)
	case key.NameEnd:
		g.move(g.N - 1)
	case key.NamePageUp:
		g.move(g.Cursor - page)
	case key.NamePageDown:
		g.move(g.Cursor + page)
	}
}

// hit returns the icon at grid position pos, or -1.
func (g *IconGrid) hit(pos image.Point) int {
	if g.cell <= 0 || pos.X < 0 || pos.Y < 0 {
		return -1
	}
	c, r := pos.X/g.cell, pos.Y/g.cell
	if c >= g.cols || r >= g.rows {
		return -1
	}
	if i := (g.top+r)*g.cols + c; i < g.N {
		return i
	}
	return -1
}

func (g *IconGrid) pointer(gtx layout.Context, e pointer.Event, choose func(int)) {
	i := g.hit(image.Pt(int(e.Position.X), int(e.Position.Y)))
	switch e.Kind {
	case pointer.Move, pointer.Enter:
		g.hover = i
	case pointer.Leave:
		g.hover = -1
	case pointer.Scroll:
		step := max(gtx.Dp(GridCell), 1)
		rows := int(e.Scroll.Y) / step
		if rows == 0 && e.Scroll.Y != 0 {
			rows = 1
			if e.Scroll.Y < 0 {
				rows = -1
			}
		}
		g.scrollTo(g.top + rows)
		g.hover = -1
	case pointer.Press:
		gtx.Execute(key.FocusCmd{Tag: &g.tag})
		if e.Buttons.Contain(pointer.ButtonPrimary) && g.active() {
			choose(i)
		}
	}
}

// Layout draws the grid into the constraints and returns their size.
func (g *IconGrid) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	size := gtx.Constraints.Max
	theme.Fill(gtx, th.Bg, size)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &g.tag)
	defer area.Pop()
	defer theme.Frame(gtx, th.Border, size, gtx.Dp(1))
	if g.Message != "" {
		pad := gtx.Dp(th.Pad)
		mg := gtx
		mg.Constraints = layout.Exact(image.Pt(max(size.X-2*pad, 0), gtx.Dp(th.RowHeight)))
		defer op.Offset(image.Pt(pad, pad)).Push(gtx.Ops).Pop()
		th.Text(mg, g.Message, text.Start, th.FgDim)
		return layout.Dimensions{Size: size}
	}
	g.cell = gtx.Dp(GridCell)
	sb := material.Scrollbar(th.Theme, &g.sb)
	bar := gtx.Dp(sb.Width())
	g.cols = max((size.X-bar)/g.cell, 1)
	g.rows = max(size.Y/g.cell, 1)
	if g.reveal && g.Cursor >= 0 {
		r := g.Cursor / g.cols
		if r < g.top {
			g.scrollTo(r)
		} else if r >= g.top+g.rows {
			g.scrollTo(r - g.rows + 1)
		}
	}
	g.reveal = false
	g.scrollTo(g.top)
	px := gtx.Dp(gridIcon)
	for r := range g.rows + 1 { // a partly visible last row
		for c := range g.cols {
			i := (g.top+r)*g.cols + c
			if i >= g.N {
				break
			}
			st := op.Offset(image.Pt(c*g.cell, r*g.cell)).Push(gtx.Ops)
			cs := image.Pt(g.cell, g.cell)
			switch {
			case i == g.Sel:
				theme.Fill(gtx, th.Sel, cs)
			case i == g.hover && g.active():
				theme.Fill(gtx, th.BarHover, cs)
			}
			if i == g.Cursor && g.focused {
				theme.Frame(gtx, th.Accent, cs, gtx.Dp(1))
			}
			if g.Icon != nil {
				cg := gtx
				cg.Constraints = layout.Exact(cs)
				ic := g.Icon(i, px)
				ic.Faded = ic.Faded || g.Dim
				drawIcon(cg, ic, (g.cell-px)/2, px)
			}
			st.Pop()
		}
	}
	if total := g.totalRows(); total > g.rows {
		// The same scrollbar as the lists: drag the thumb, click the track.
		st := op.Offset(image.Pt(size.X-bar, 0)).Push(gtx.Ops)
		bg := gtx
		bg.Constraints = layout.Exact(image.Pt(bar, size.Y))
		t := float32(total)
		sb.Layout(bg, layout.Vertical, float32(g.top)/t, float32(min(g.top+g.rows, total))/t)
		st.Pop()
		if d := g.sb.ScrollDistance(); d != 0 {
			g.sbRows += d * t
			n := int(g.sbRows) // whole rows; the rest waits for more movement
			g.sbRows -= float32(n)
			g.scrollTo(g.top + n)
			g.hover = -1
			gtx.Execute(op.InvalidateCmd{})
		}
	} else {
		g.sbRows = 0
	}
	return layout.Dimensions{Size: size}
}
