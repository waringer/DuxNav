package widget

import (
	"image"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/widget"

	"github.com/waringer/DuxNav/internal/ui/theme"
)

// Completion is a candidate offered for an editor: Text replaces the
// completed part of the input, Label is what the list shows.
type Completion struct {
	Text, Label string
}

// maxCompletions is the number of completions shown at a time; the list
// scrolls through more.
const maxCompletions = 10

// Completer is the list of completions of a one-line editor (the command
// bar, the command cell of the key panel). The owner of the editor asks
// with Query, answers with Set, passes keys to Key and draws the list with
// Layout. Call Reset whenever the editor gets a new text.
type Completer struct {
	// MultiLine is for an editor of several lines: ↑ ↓ move its caret
	// unless the list is open, and Enter takes a selected completion (Key)
	// as the editor has no submit.
	MultiLine bool

	lastText string
	query    bool
	from, to int // the part of the text the completions replace (bytes)
	comps    []Completion
	sel      int // selected completion, -1: none
	top      int // first completion shown
	seq      int // counts queries and closed lists (Seq)
	tag      int
	rowH     int
}

// Reset forgets the list and takes text as the editor's text, without
// asking for completions.
func (c *Completer) Reset(text string) {
	c.lastText, c.query = text, false
	c.Close()
}

// Close hides the list; a late answer to an earlier query is stale.
func (c *Completer) Close() {
	c.comps, c.sel, c.top = nil, -1, 0
	c.seq++
}

// Ask asks for the list (Ctrl+Space).
func (c *Completer) Ask() { c.query = true }

// Changed notes the editor's text after its events: a new text asks for
// completions when ask is set and drops the selection.
func (c *Completer) Changed(text string, ask bool) {
	if text != c.lastText {
		c.lastText, c.query = text, ask
		c.sel = -1
	}
}

// Query returns the text of ed and its caret (a byte offset) when the text
// changed since the last call, or the list was asked for; the owner
// answers with Set.
func (c *Completer) Query(ed *widget.Editor) (string, int, bool) {
	if !c.query {
		return "", 0, false
	}
	c.query = false
	c.seq++
	t, caret := editorLine(ed)
	return t, caret, true
}

// Seq changes with each Query and whenever the list closes (Esc, submit,
// a taken completion): a late answer to an older query is stale.
func (c *Completer) Seq() int { return c.seq }

// Set shows items (maxCompletions at a time); each replaces the bytes
// from:to of the text. A selected completion stays selected if items has
// it at the same place (more arrived).
func (c *Completer) Set(from, to int, items []Completion) {
	keep := c.sel >= 0 && c.sel < len(c.comps) && c.sel < len(items) && c.comps[c.sel] == items[c.sel] &&
		from == c.from && to == c.to
	c.from, c.to, c.comps = from, to, items
	if !keep {
		c.sel, c.top = -1, 0
	}
}

// Open reports whether the list shows completions.
func (c *Completer) Open() bool { return len(c.comps) > 0 }

// Completions returns the completions and the selected one (-1).
func (c *Completer) Completions() ([]Completion, int) { return c.comps, c.sel }

// Shown returns the completions in view.
func (c *Completer) Shown() []Completion {
	return c.comps[c.top:min(c.top+maxCompletions, len(c.comps))]
}

// Filters are the keys of the list for an editor with focus tag ed: ↑ ↓
// (with MultiLine only while the list is open), Tab (without Shift),
// Ctrl+Space and, on a selected completion, → (with MultiLine also
// Enter). Poll them before the editor, which takes the arrows itself.
func (c *Completer) Filters(ed event.Tag) []event.Filter {
	fs := []event.Filter{
		key.Filter{Focus: ed, Name: key.NameTab},
		key.Filter{Focus: ed, Name: key.NameSpace, Required: key.ModShortcut},
	}
	if !c.MultiLine || c.Open() {
		fs = append(fs,
			key.Filter{Focus: ed, Name: key.NameUpArrow},
			key.Filter{Focus: ed, Name: key.NameDownArrow})
	}
	if c.sel >= 0 {
		// → takes a selected completion; otherwise it moves the caret.
		fs = append(fs, key.Filter{Focus: ed, Name: key.NameRightArrow})
		if c.MultiLine {
			fs = append(fs,
				key.Filter{Focus: ed, Name: key.NameReturn},
				key.Filter{Focus: ed, Name: key.NameEnter})
		}
	}
	return fs
}

// Key handles ke for the list of ed: with the list open ↓ ↑ select, Tab
// (or → on a selected one, with MultiLine also Enter) takes one and Esc
// closes it; Ctrl+Space asks for it. It reports whether it used the key.
func (c *Completer) Key(ed *widget.Editor, ke key.Event) bool {
	n := len(c.comps)
	switch {
	case ke.Name == key.NameSpace && ke.Modifiers.Contain(key.ModShortcut):
		c.query = true
	case n == 0 || ke.Modifiers != 0:
		return false // Ctrl+Tab and the like stay with the owner
	case ke.Name == key.NameEscape:
		c.Close() // the first Esc closes the list
	case ke.Name == key.NameDownArrow:
		c.sel = min(c.sel+1, n-1)
		c.reveal()
	case ke.Name == key.NameUpArrow:
		c.sel = max(c.sel-1, -1)
		c.reveal()
	case ke.Name == key.NameTab:
		c.Take(ed, max(c.sel, 0))
	case ke.Name == key.NameRightArrow && c.sel >= 0 && c.sel < n:
		c.Take(ed, c.sel)
	case c.MultiLine && (ke.Name == key.NameReturn || ke.Name == key.NameEnter) && c.sel >= 0 && c.sel < n:
		c.Take(ed, c.sel) // like Tab: the editor goes on, so its arguments follow
	default:
		return false
	}
	return true
}

// TakeSelected puts a selected completion into ed (Enter); it reports
// whether there was one.
func (c *Completer) TakeSelected(ed *widget.Editor) bool {
	if c.sel < 0 || c.sel >= len(c.comps) {
		return false
	}
	c.Take(ed, c.sel)
	c.query = false
	return true
}

// Take puts completion i into the text of ed and asks for the next
// completions (after KEY= its values, after a word the next arguments).
func (c *Completer) Take(ed *widget.Editor, i int) {
	comp := c.comps[i]
	t := ed.Text()
	from, to := min(c.from, len(t)), min(max(c.to, c.from), len(t))
	t = t[:from] + comp.Text + t[to:]
	caret := utf8.RuneCountInString(t[:from+len(comp.Text)])
	ed.SetText(t)
	ed.SetCaret(caret, caret)
	c.lastText, c.query = t, true
	c.Close()
}

// scroll moves the first shown completion by n, within the list.
func (c *Completer) scroll(n int) {
	c.top = min(max(c.top+n, 0), max(len(c.comps)-maxCompletions, 0))
}

// reveal scrolls the selected completion into view.
func (c *Completer) reveal() {
	switch {
	case c.sel < 0:
	case c.sel < c.top:
		c.top = c.sel
	case c.sel >= c.top+maxCompletions:
		c.top = c.sel - maxCompletions + 1
	}
}

// Clicks returns a clicked completion; hovering selects, the wheel
// scrolls. The list is drawn deferred, outside the handlers of the window:
// a press on it reaches no other handler.
func (c *Completer) Clicks(gtx layout.Context) (i int, picked bool) {
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  &c.tag,
			Kinds:   pointer.Press | pointer.Move | pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: -1 << 30, Max: 1 << 30},
		})
		if !ok {
			return i, picked
		}
		pe, ok := ev.(pointer.Event)
		if !ok || c.rowH <= 0 {
			continue
		}
		if pe.Kind == pointer.Scroll {
			switch {
			case pe.Scroll.Y > 0:
				c.scroll(1)
			case pe.Scroll.Y < 0:
				c.scroll(-1)
			}
			continue
		}
		j := c.top + int(pe.Position.Y)/c.rowH
		if j < c.top || j >= len(c.comps) {
			continue
		}
		if pe.Kind == pointer.Move {
			c.sel = j
			continue
		}
		if pe.Buttons.Contain(pointer.ButtonPrimary) && !picked {
			i, picked = j, true
		}
	}
}

// Size is the size of the list in pixels (at most w wide), zero if it is
// closed.
func (c *Completer) Size(gtx layout.Context, th *theme.Theme, w int) image.Point {
	if len(c.comps) == 0 {
		return image.Point{}
	}
	rowH, pad := gtx.Dp(th.RowHeight), gtx.Dp(th.Pad)
	lw := 0
	for _, comp := range c.comps {
		lw = max(lw, th.TextWidth(gtx, comp.Label))
	}
	return image.Pt(min(lw+2*pad+c.barWidth(gtx), w), rowH*len(c.Shown()))
}

// barWidth is the width of the scrollbar, with more completions than
// shown.
func (c *Completer) barWidth(gtx layout.Context) int {
	if len(c.comps) > maxCompletions {
		return gtx.Dp(4)
	}
	return 0
}

// Layout draws the list with its top left corner at pos (at most w wide),
// over the rest of the window.
func (c *Completer) Layout(gtx layout.Context, th *theme.Theme, pos image.Point, w int) {
	size := c.Size(gtx, th, w)
	if size == (image.Point{}) {
		return
	}
	c.rowH = gtx.Dp(th.RowHeight)
	n, shown, bar := len(c.comps), c.Shown(), c.barWidth(gtx)
	m := op.Record(gtx.Ops)
	st := op.Offset(pos).Push(gtx.Ops)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &c.tag)
	theme.Fill(gtx, th.Bar, size)
	for i, comp := range shown {
		row := op.Offset(image.Pt(0, i*c.rowH)).Push(gtx.Ops)
		cg := gtx
		cg.Constraints = layout.Exact(image.Pt(size.X-bar, c.rowH))
		if c.top+i == c.sel {
			theme.Fill(cg, th.Sel, cg.Constraints.Max)
		}
		layout.Inset{Left: th.Pad}.Layout(cg, func(gtx layout.Context) layout.Dimensions {
			return th.Text(gtx, comp.Label, text.Start, th.Fg)
		})
		row.Pop()
	}
	if bar > 0 {
		y0, y1 := size.Y*c.top/n, size.Y*(c.top+len(shown))/n
		thumb := op.Offset(image.Pt(size.X-bar, y0)).Push(gtx.Ops)
		theme.Fill(gtx, th.FgDim, image.Pt(bar, max(y1-y0, 1)))
		thumb.Pop()
	}
	theme.Frame(gtx, th.Border, size, 1)
	area.Pop()
	st.Pop()
	op.Defer(gtx.Ops, m.Stop())
}

// editorLine returns the text of ed and its caret as a byte offset.
func editorLine(ed *widget.Editor) (string, int) {
	t := ed.Text()
	caret, _ := ed.Selection()
	return t, byteOffset(t, caret)
}

// byteOffset converts rune offset r of s to a byte offset.
func byteOffset(s string, r int) int {
	i := 0
	for ; r > 0 && i < len(s); r-- {
		_, n := utf8.DecodeRuneInString(s[i:])
		i += n
	}
	return i
}
