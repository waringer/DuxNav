package widget

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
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
	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// Expander is the state of a tree row's expander.
type Expander uint8

const (
	NoExpander Expander = iota
	Collapsed
	Expanded
)

// TreeRow describes one row of a Tree.
type TreeRow struct {
	Label    string
	Depth    int
	Expander Expander
	Bold     bool     // group headers
	Dim      bool     // missing favorites
	Current  bool     // the location of the active lister
	Icon     IconFunc // nil: no icon slot (group headers)
	// MarkBlanks draws the blanks at the edges of Label as Cell.MarkBlanks.
	MarkBlanks bool
}

// TreeRows describes the content of a Tree for one frame.
type TreeRows struct {
	N       int
	Cursor  int
	Focused bool
	Row     func(i int) TreeRow
	// NoTips hides the tips of cut labels: something covers the tree.
	NoTips bool
}

// TreeEventKind is the kind of a TreeEvent.
type TreeEventKind uint8

const (
	TreeClicked TreeEventKind = iota // primary click on a row (not on the expander): move the cursor
	TreeOpened                       // the click was not followed by a second one (or need not wait): open the clicked row
	TreeToggled                      // click on the expander or double click (Double)
	TreeMiddle                       // middle click on a row; Index -1 on the free area
	TreeExtra                        // mouse button 4 or 5 (Button) on a row; Index -1 on the free area
	TreeMenu                         // secondary click, at the release; Index -1 on the free area
	TreeDragged                      // row Index was dragged (Secondary: with the right button)
	TreeRenamed                      // the rename editor was submitted (Text as typed)
)

// TreeEvent is reported by Tree.Update.
type TreeEvent struct {
	Kind      TreeEventKind
	Index     int
	Text      string
	Mods      key.Modifiers
	Secondary bool
	Double    bool // TreeToggled: by a double click, not the expander
	// Button: TreeExtra, ButtonQuaternary or ButtonQuinary.
	Button pointer.Buttons
}

// TreeIndent is the indentation per level.
const TreeIndent = unit.Dp(14)

// Tree is a virtualized tree view. The model lives outside: the widget
// only draws rows and reports input.
type Tree struct {
	list   widget.List
	tag    int
	rowH   int
	indent int
	width  int        // of the last layout, px
	height int        // of the last layout, px
	barW   int        // scrollbar width, px
	drag   edgeScroll // DragScroll

	lastClickRow  int
	lastClickTime time.Duration
	pending       bool      // a click waits for TreeOpened
	pendingAt     time.Time // frame time of that click
	pendingWake   bool      // Wake was called for it
	pendingMods   key.Modifiers

	// DelayClick reports whether a click with mods waits for the double
	// click time before TreeOpened (a double click may follow); nil: always.
	DelayClick func(mods key.Modifiers) bool

	// Wake asks for a frame after d (any goroutine), for the double click
	// time; nil: InvalidateCmd{At}, which replays input events.
	Wake func(d time.Duration)

	// TipRoom is the space the tips of cut labels stay inside, relative to
	// the tree; empty: the tree.
	TipRoom image.Rectangle
	tip     TextTip
	rowW    int // width of the rows in the last layout, px

	press     treePress
	renameRow int // row being renamed, -1 if none
	editor    widget.Editor
	editFocus bool
	edited    bool   // editor had the focus
	hint      string // why the rejected name is not taken, shown below the editor row

	// Hover: the mouse over the tree and the row drawn under it.
	ptr   f32.Point // relative to the tree, valid while ptrIn
	ptrIn bool
	hov   int // row under the pointer plus one, 0 for none
}

// NewTree creates an empty tree view.
func NewTree() *Tree {
	t := &Tree{lastClickRow: -1, renameRow: -1}
	t.list.Axis = layout.Vertical
	return t
}

// treePress is a button press on the tree that may become a drag.
type treePress struct {
	active    bool
	row       int // -1: the free area
	pos       f32.Point
	secondary bool
	mods      key.Modifiers
	dragged   bool
}

// DragScroll scrolls the tree while something is dragged over it at y
// (relative to the tree) near its top or bottom edge. It reports whether
// it keeps scrolling; the caller asks for the next frame.
func (t *Tree) DragScroll(now time.Time, y float32) bool {
	if t.rowH <= 0 {
		return false
	}
	scrolling, _ := t.drag.step(now, zoneDepth(y, t.height, t.rowH), t.rowH, &t.list.Position, dragSpeed)
	return scrolling
}

// StopDragScroll ends a drag scroll.
func (t *Tree) StopDragScroll() { t.drag.stop() }

// Tag is the event tag of the rows; it takes the keyboard focus on click.
func (t *Tree) Tag() event.Tag { return &t.tag }

// PageRows is the number of fully visible rows.
func (t *Tree) PageRows() int { return max(t.list.Position.Count-1, 1) }

// EnsureVisible scrolls minimally so that row i is fully visible.
func (t *Tree) EnsureVisible(i int) {
	p := &t.list.Position
	switch {
	case i < p.First || (i == p.First && p.Offset > 0):
		t.list.ScrollTo(i)
	case p.Count > 0 && i >= p.First+p.Count-1:
		p.First = i - p.Count + 2
		p.Offset = 0
		p.BeforeEnd = true
	}
}

// StartRename shows an editor with text over row i.
func (t *Tree) StartRename(i int, s string) {
	t.renameRow = i
	t.editor.SingleLine = true
	t.editor.Submit = true
	t.editor.SetText(s)
	t.editor.SetCaret(len(t.editor.Text()), 0)
	t.editFocus = true
	t.edited = false
	t.hint = ""
}

// ResumeRename shows the editor over row i again with the rejected text s
// and the reason below the row.
func (t *Tree) ResumeRename(i int, s, hint string) {
	t.StartRename(i, s)
	t.hint = hint
}

// RenameError is the reason shown below the editor row, "" if none.
func (t *Tree) RenameError() string {
	if t.renameRow < 0 {
		return ""
	}
	return t.hint
}

// Renaming reports whether the rename editor is open.
func (t *Tree) Renaming() bool { return t.renameRow >= 0 }

// RenameRow is the row being renamed, -1 if none.
func (t *Tree) RenameRow() int { return t.renameRow }

// MoveRename moves the open editor to row i with its text and focus, when
// the rows changed; -1 closes it without a result.
func (t *Tree) MoveRename(i int) { t.renameRow = i }

// RenameFocused reports whether the open rename editor has the focus or is
// about to get it.
func (t *Tree) RenameFocused(gtx layout.Context) bool {
	return t.renameRow >= 0 && (t.editFocus || gtx.Focused(&t.editor))
}

// RowAt returns the row at y (relative to the tree), or -1.
func (t *Tree) RowAt(y float32, n int) int {
	if t.rowH <= 0 {
		return -1
	}
	row := t.list.Position.First + (int(y)+t.list.Position.Offset)/t.rowH
	if row < 0 || row >= n {
		return -1
	}
	return row
}

// hoverAt returns the row under the mouse as the tree stands, -1 if none:
// not while a button is down or over the scrollbar.
func (t *Tree) hoverAt(n int) int {
	if !t.ptrIn || t.press.active || onScrollbar(&t.list, t.ptr.X, t.width, t.barW) {
		return -1
	}
	return t.RowAt(t.ptr.Y, n)
}

// Hovered returns the row drawn under the mouse, -1 if none.
func (t *Tree) Hovered() int { return t.hov - 1 }

// RowTop returns the top of row i relative to the tree and whether it is
// visible.
func (t *Tree) RowTop(i int) (int, bool) {
	p := t.list.Position
	if t.rowH <= 0 || i < p.First || (p.Count > 0 && i >= p.First+p.Count) {
		return 0, false
	}
	return (i-p.First)*t.rowH - p.Offset, true
}

// VisibleRows returns the first row on screen and how many follow.
func (t *Tree) VisibleRows() (first, n int) {
	return t.list.Position.First, t.list.Position.Count
}

// Update processes pointer input and the rename editor. rows describes the
// rows of the last frame.
func (t *Tree) Update(gtx layout.Context, rows TreeRows) []TreeEvent {
	var evs []TreeEvent
	evs = t.updateEditor(gtx, evs)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &t.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Move | pointer.Enter | pointer.Leave})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Move, pointer.Enter:
			if pe.Source == pointer.Mouse {
				t.ptr, t.ptrIn = pe.Position, true
			}
			continue
		case pointer.Leave, pointer.Cancel:
			t.ptrIn = false
		case pointer.Drag:
			t.ptr = pe.Position
		}
		if t.rowH <= 0 {
			continue
		}
		row := t.RowAt(pe.Position.Y, rows.N)
		switch pe.Kind {
		case pointer.Press:
			t.tip.Hush()
			if extra := pe.Buttons & (pointer.ButtonQuaternary | pointer.ButtonQuinary); extra != 0 {
				evs = append(evs, TreeEvent{Kind: TreeExtra, Index: row, Mods: pe.Modifiers, Button: extra})
				continue
			}
			if pe.Buttons&(pointer.ButtonPrimary|pointer.ButtonSecondary|pointer.ButtonTertiary) == 0 {
				continue
			}
			if onScrollbar(&t.list, pe.Position.X, t.width, t.barW) {
				continue
			}
			if t.renameRow >= 0 {
				t.renameRow = -1 // a click elsewhere cancels the rename
			}
			gtx.Execute(key.FocusCmd{Tag: &t.tag})
			t.press = treePress{}
			switch {
			case pe.Buttons.Contain(pointer.ButtonSecondary):
				// The menu opens at the release, unless the press becomes a drag.
				t.press = treePress{active: true, row: row, pos: pe.Position, secondary: true, mods: pe.Modifiers}
			case pe.Buttons.Contain(pointer.ButtonTertiary):
				evs = append(evs, TreeEvent{Kind: TreeMiddle, Index: row, Mods: pe.Modifiers})
			case row < 0:
			case t.onExpander(rows.Row(row), pe.Position.X):
				evs = append(evs, TreeEvent{Kind: TreeToggled, Index: row})
				t.lastClickRow = -1
			default:
				t.press = treePress{active: true, row: row, pos: pe.Position}
				if row == t.lastClickRow && pe.Time-t.lastClickTime < DoubleClickTime {
					// A double click: the first click did not open if it waited.
					t.pending = false
					evs = append(evs, TreeEvent{Kind: TreeToggled, Index: row, Mods: pe.Modifiers, Double: true})
					t.lastClickRow = -1
				} else {
					evs = append(evs, TreeEvent{Kind: TreeClicked, Index: row, Mods: pe.Modifiers})
					t.lastClickRow, t.lastClickTime = row, pe.Time
					if t.DelayClick == nil || t.DelayClick(pe.Modifiers) {
						t.pending, t.pendingAt, t.pendingWake, t.pendingMods = true, gtx.Now, false, pe.Modifiers
					} else {
						t.pending = false
						evs = append(evs, TreeEvent{Kind: TreeOpened, Index: -1, Mods: pe.Modifiers})
					}
				}
			}
		case pointer.Drag:
			p := &t.press
			if !p.active || p.dragged || p.row < 0 {
				continue
			}
			d := pe.Position.Sub(p.pos)
			if slop := float32(gtx.Dp(dragSlop)); d.X*d.X+d.Y*d.Y >= slop*slop {
				p.dragged = true
				t.pending = false // a drag does not open
				t.lastClickRow = -1
				evs = append(evs, TreeEvent{Kind: TreeDragged, Index: p.row, Secondary: p.secondary})
			}
		case pointer.Release:
			if p := t.press; p.active && p.secondary && !p.dragged {
				evs = append(evs, TreeEvent{Kind: TreeMenu, Index: p.row, Mods: p.mods})
			}
			t.press = treePress{}
		case pointer.Cancel:
			t.press = treePress{}
		}
	}
	// A single click opens once the double click time (set from the OS)
	// has passed without a second click.
	if t.pending {
		if at := t.pendingAt.Add(DoubleClickTime); !gtx.Now.Before(at) {
			t.pending = false
			evs = append(evs, TreeEvent{Kind: TreeOpened, Index: -1, Mods: t.pendingMods})
		} else if t.Wake == nil {
			gtx.Execute(op.InvalidateCmd{At: at})
		} else if !t.pendingWake {
			t.pendingWake = true
			t.Wake(at.Sub(gtx.Now))
		}
	}
	return evs
}

func (t *Tree) updateEditor(gtx layout.Context, evs []TreeEvent) []TreeEvent {
	if t.renameRow < 0 {
		return evs
	}
	// Before editor.Update, which would move by words itself.
	for {
		ev, ok := gtx.Event(WordFilters(&t.editor)...)
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok {
			WordKey(&t.editor, ke)
		}
	}
	for {
		ev, ok := t.editor.Update(gtx)
		if !ok {
			break
		}
		if s, ok := ev.(widget.SubmitEvent); ok && t.renameRow >= 0 {
			evs = append(evs, TreeEvent{Kind: TreeRenamed, Index: t.renameRow, Text: s.Text})
			t.renameRow = -1
		}
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &t.editor, Name: key.NameEscape})
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			t.renameRow = -1
		}
	}
	if t.renameRow < 0 {
		gtx.Execute(key.FocusCmd{Tag: &t.tag})
		return evs
	}
	if t.editFocus {
		gtx.Execute(key.FocusCmd{Tag: &t.editor})
		t.editFocus = false
	} else if gtx.Focused(&t.editor) {
		t.edited = true
	} else if t.edited {
		t.renameRow = -1 // focus moved elsewhere
	}
	return evs
}

// drawExpanderIn draws expander e (▸ or ▾, nothing for NoExpander) in a
// slot w px wide at x, h px high. Shared by Tree and ColumnList.
func drawExpanderIn(gtx layout.Context, th *theme.Theme, e Expander, x, w, h int) {
	if e == NoExpander {
		return
	}
	id, sym := uiicons.TreeCollapsed, "▸"
	if e == Expanded {
		id, sym = uiicons.TreeExpanded, "▾"
	}
	// Text pads both sides: widen the cell by the padding.
	pad := gtx.Dp(th.Pad)
	st := op.Offset(image.Pt(x+gtx.Dp(2)-pad, 0)).Push(gtx.Ops)
	cg := gtx
	cg.Constraints = layout.Exact(image.Pt(w+2*pad, h))
	iconOrText(cg, th, id, sym, th.FgDim)
	st.Pop()
}

// drawExpander draws expander e in the expander slot of a ColumnList row
// at x (an icon slot wide).
func drawExpander(gtx layout.Context, th *theme.Theme, e Expander, x, h int) {
	drawExpanderIn(gtx, th, e, x, iconSlot(gtx, th), h)
}

func (t *Tree) onExpander(r TreeRow, x float32) bool {
	if r.Expander == NoExpander {
		return false
	}
	left := float32(r.Depth * t.indent)
	return x >= left && x < left+float32(t.indent)+float32(t.indent)/2
}

// Layout draws the rows.
func (t *Tree) Layout(gtx layout.Context, th *theme.Theme, rows TreeRows) layout.Dimensions {
	t.rowH = gtx.Dp(th.RowHeight)
	t.indent = gtx.Dp(TreeIndent)
	// As ColumnList.layout: the hover of the last layout, again after it.
	t.hov = t.hoverAt(rows.N) + 1
	defer func() {
		if h := t.hoverAt(rows.N) + 1; h != t.hov {
			t.hov = h
			gtx.Execute(op.InvalidateCmd{})
		}
	}()
	theme.Fill(gtx, th.Bg, gtx.Constraints.Max)
	// Parent area of the list: see ColumnList.layoutRows.
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	defer area.Pop()
	event.Op(gtx.Ops, &t.tag)

	ls := material.List(th.Theme, &t.list)
	t.width, t.barW = gtx.Constraints.Max.X, gtx.Dp(ls.Width())
	t.height = gtx.Constraints.Max.Y
	dims := ls.Layout(gtx, rows.N, func(gtx layout.Context, i int) layout.Dimensions {
		r := rows.Row(i)
		size := image.Pt(gtx.Constraints.Max.X, t.rowH)
		t.rowW = size.X
		if r.Current {
			sel := th.SelInactive
			if rows.Focused {
				sel = th.Sel
			}
			theme.Fill(gtx, sel, size)
		}
		if i == t.hov-1 {
			theme.Fill(gtx, th.Hover, size)
		}
		if i == rows.Cursor && rows.Focused {
			theme.Frame(gtx, th.Cursor, size, gtx.Dp(1))
		}
		x := r.Depth * t.indent
		drawExpanderIn(gtx, th, r.Expander, x, t.indent, t.rowH)
		x += t.indent
		if r.Icon != nil {
			// The icon sits where the text started; the text follows it.
			st := op.Offset(image.Pt(x-gtx.Dp(th.Pad), 0)).Push(gtx.Ops)
			ig := gtx
			ig.Constraints = layout.Exact(image.Pt(max(size.X-x+gtx.Dp(th.Pad), 0), t.rowH))
			layoutIcon(ig, th, r.Icon)
			st.Pop()
		}
		x = t.labelX(gtx, th, r)
		w := max(size.X-x, 0)
		st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		cg := gtx
		cg.Constraints = layout.Exact(image.Pt(w, t.rowH))
		if i == t.renameRow {
			// A framed box on the background, its text where the label's
			// would be (the label has the padding in it).
			theme.Fill(cg, th.Bg, cg.Constraints.Max)
			theme.Frame(cg, th.Accent, cg.Constraints.Max, gtx.Dp(1))
			layout.W.Layout(cg, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				ed := material.Editor(th.Theme, &t.editor, "")
				ed.TextSize = th.TextSize
				ed.Color = th.Fg
				ed.SelectionColor = th.Sel
				return layout.Inset{Left: th.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layoutEditor(gtx, th, ed, r.MarkBlanks, edgeBlanks)
				})
			})
		} else {
			c := th.Fg
			if r.Dim {
				c = th.FgDim
			}
			weight := font.Normal
			if r.Bold {
				weight = font.Bold
			}
			label, marks := Cell{Text: r.Label, MarkBlanks: r.MarkBlanks}.shown()
			th.TextMarked(cg, label, marks, text.Start, c, weight, font.Regular)
		}
		st.Pop()
		return layout.Dimensions{Size: size}
	})
	t.layoutHint(gtx, th)
	t.layoutTextTip(gtx, th, rows)
	return dims
}

// layoutHint draws the reason a rename was rejected below the row of the
// editor (above it for the last row on screen).
func (t *Tree) layoutHint(gtx layout.Context, th *theme.Theme) {
	if t.renameRow < 0 || t.hint == "" {
		return
	}
	p := t.list.Position
	y := (t.renameRow-p.First)*t.rowH - p.Offset + t.rowH
	if y < 0 || y > t.height {
		return
	}
	if y+t.rowH > t.height {
		y -= 2 * t.rowH
	}
	st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	defer st.Pop()
	sz := image.Pt(t.width, t.rowH)
	theme.Fill(gtx, th.Bar, sz)
	theme.Frame(gtx, th.Error, sz, gtx.Dp(1))
	cg := gtx
	cg.Constraints = layout.Exact(sz)
	th.Text(cg, t.hint, text.Start, th.Error)
}
