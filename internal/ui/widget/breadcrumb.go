package widget

import (
	"image"
	"path/filepath"
	"strings"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/widget"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/vfs"
)

// RootLabel is the label of the virtual root that lists all drives, shown
// translated.
const RootLabel = "This PC"

// Breadcrumb shows a path as clickable segments. A click on the free area
// (or StartEdit) switches to a text editor; Enter navigates, Esc cancels.
type Breadcrumb struct {
	Editing bool
	// NoSubdirs hides the separator after the last segment (the current
	// folder has no subfolders to list).
	NoSubdirs bool
	// Icon is the icon of the current location, drawn left of the
	// segments and the editor; nil: none.
	Icon IconFunc
	// Virtual names a virtual location (a path starting with "::", such as
	// the recycle bin), shown as its only segment and in the editor; nil
	// or "": the path itself.
	Virtual func(path string) string
	// EditPath gives the text the editor starts with for path, before
	// Virtual (a search starts with its folder: its name is no path); nil
	// or "": as for any other path.
	EditPath func(path string) string
	// Open is the separator whose list of subfolders is open (its Path),
	// nil for none; it is drawn pressed. The caller sets it before each
	// Layout.
	Open *Dropdown

	field     PathField
	clicks    []widget.Clickable
	seps      []widget.Clickable // separator after each segment: dropdown
	sepX      []int              // left edge of each drawn separator, -1 if hidden
	segRects  []CrumbSegment     // drawn segments of the last layout
	rootClick widget.Clickable   // the location icon: This PC
	back      widget.Clickable   // ‹ before the shown segments when some are hidden: their parent
	backRect  image.Rectangle    // the area of ‹ of the last layout, empty if none
	drop      *Dropdown
	bgTag     int
	segTag    int        // around each segment: presses that may become drags
	press     crumbPress // on a segment
	drag      *CrumbDrag
	menu      *string      // segment a right click (without dragging) ended on
	pressed   crumbPressed // drawn pressed in the last layout
}

// CrumbPart is a part of a Breadcrumb that can be pressed.
type CrumbPart int

const (
	CrumbNone      CrumbPart = iota
	CrumbRoot                // the location icon
	CrumbBack                // ‹ before the shown segments
	CrumbPath                // a segment
	CrumbSeparator           // the separator after a segment
)

// crumbPressed is a part drawn pressed; path is that of its segment.
type crumbPressed struct {
	part CrumbPart
	path string
}

// Pressed returns the part drawn pressed in the last layout and the path
// of its segment (segments and separators); CrumbNone for none.
func (b *Breadcrumb) Pressed() (CrumbPart, string) { return b.pressed.part, b.pressed.path }

// Dropdown is a click on the separator after a segment: list the
// subfolders of Path. Next is the following segment (marked in the list), X
// the left edge of the separator in the bar.
type Dropdown struct {
	Path, Next string
	X          int
}

// CrumbDrag is a segment dragged out of the bar: Path is its location,
// Right tells the right mouse button.
type CrumbDrag struct {
	Path  string
	Right bool
}

// crumbPress is a press on a segment that may become a drag.
type crumbPress struct {
	active  bool
	path    string
	pos     f32.Point
	right   bool
	dragged bool // the press became a drag: its click does not count
}

// Dragged returns a segment drag since the last call.
func (b *Breadcrumb) Dragged() (CrumbDrag, bool) {
	if b.drag == nil {
		return CrumbDrag{}, false
	}
	d := *b.drag
	b.drag = nil
	return d, true
}

// updateDrag turns presses on segments that move dragSlop into drags. The
// segments are those of the last layout, which the user saw.
func (b *Breadcrumb) updateDrag(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &b.segTag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Press:
			b.press = crumbPress{}
			right := pe.Buttons.Contain(pointer.ButtonSecondary)
			if !right && !pe.Buttons.Contain(pointer.ButtonPrimary) {
				continue
			}
			pt := pe.Position.Round()
			for _, s := range b.segRects {
				if pt.In(s.Rect) {
					b.press = crumbPress{active: true, path: s.Path, pos: pe.Position, right: right}
				}
			}
		case pointer.Drag:
			p := &b.press
			if !p.active || p.dragged {
				continue
			}
			d := pe.Position.Sub(p.pos)
			if slop := float32(gtx.Dp(dragSlop)); d.X*d.X+d.Y*d.Y >= slop*slop {
				p.dragged = true
				b.drag = &CrumbDrag{Path: p.path, Right: p.right}
			}
		case pointer.Release, pointer.Cancel:
			if pe.Kind == pointer.Release && b.press.active && b.press.right && !b.press.dragged {
				path := b.press.path
				b.menu = &path
			}
			b.press.active = false // dragged stays until the next press: the click comes later
		}
	}
}

// Menu returns the location of a segment that was right-clicked (not
// dragged) since the last call, for its context menu.
func (b *Breadcrumb) Menu() (string, bool) {
	if b.menu == nil {
		return "", false
	}
	p := *b.menu
	b.menu = nil
	return p, true
}

// Dropdown returns a separator click since the last call.
func (b *Breadcrumb) Dropdown() (Dropdown, bool) {
	if b.drop == nil {
		return Dropdown{}, false
	}
	d := *b.drop
	b.drop = nil
	return d, true
}

type segment struct {
	label, path string
}

// virtualName is the name of the virtual location path, or "" if it is
// none (or has no name).
func (b *Breadcrumb) virtualName(path string) string {
	if b.Virtual == nil || !strings.HasPrefix(path, "::") {
		return ""
	}
	return b.Virtual(path)
}

// segmentsOf is segments, but a virtual location is one segment.
func (b *Breadcrumb) segmentsOf(path string) []segment {
	if strings.HasPrefix(path, "::") {
		label := b.virtualName(path)
		if label == "" {
			label = path
		}
		return []segment{{label, path}}
	}
	return segments(path)
}

// segments splits path into the virtual root, the volume and folders.
func segments(path string) []segment {
	segs := []segment{{i18n.T(RootLabel), ""}}
	if path == "" {
		return segs
	}
	sep := string(filepath.Separator)
	if server, share, ok := vfs.SplitUNC(path); ok {
		// This PC › \\server › share › …
		srv := `\\` + server
		segs = append(segs, segment{srv, srv})
		if share == "" {
			return segs
		}
		acc := srv + sep + share
		segs = append(segs, segment{share, acc})
		for _, part := range strings.Split(path[min(len(acc), len(path)):], sep) {
			if part != "" {
				acc = filepath.Join(acc, part)
				segs = append(segs, segment{part, acc})
			}
		}
		return segs
	}
	vol := filepath.VolumeName(path)
	root := vol + sep
	label := vol
	if label == "" {
		label = sep
	}
	segs = append(segs, segment{label, root})
	acc := root
	for _, part := range strings.Split(strings.Trim(path[len(vol):], sep), sep) {
		if part == "" {
			continue
		}
		acc = filepath.Join(acc, part)
		segs = append(segs, segment{part, acc})
	}
	return segs
}

// CrumbSegment is a drawn segment of the bar: its area, relative to the
// bar, and the location it opens ("" is This PC).
type CrumbSegment struct {
	Rect image.Rectangle
	Path string
}

// Segments returns the segments drawn in the last layout; none while the
// editor is open.
func (b *Breadcrumb) Segments() []CrumbSegment { return b.segRects }

// BackRect returns the area of the button ‹ in the last layout, which leads
// to the parent of the first shown segment while segments are hidden at the
// left; empty if there is none.
func (b *Breadcrumb) BackRect() image.Rectangle { return b.backRect }

// SeparatorX returns the left edge of the separator after segment i (0 is
// This PC) in the last layout, or false if it was not drawn.
func (b *Breadcrumb) SeparatorX(i int) (int, bool) {
	if i < 0 || i >= len(b.sepX) || b.sepX[i] < 0 {
		return 0, false
	}
	return b.sepX[i], true
}

// StartEdit switches to the editor, prefilled with path and fully selected.
func (b *Breadcrumb) StartEdit(path string) {
	b.Editing = true
	if path == "" {
		path = i18n.T(RootLabel)
	}
	if b.EditPath != nil {
		if e := b.EditPath(path); e != "" {
			path = e
		}
	}
	if n := b.virtualName(path); n != "" {
		path = n
	}
	b.field.Hint = i18n.T("Path")
	b.field.Start(path)
}

// StopEdit leaves the editor without navigating.
func (b *Breadcrumb) StopEdit() {
	b.Editing = false
	b.field.CloseSuggestions()
}

// Layout draws the bar and returns a location to navigate to, if any.
func (b *Breadcrumb) Layout(gtx layout.Context, th *theme.Theme, path string) (string, bool) {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(th.BarHeight))
	gtx.Constraints = layout.Exact(size)
	theme.Fill(gtx, th.Bar, size)
	b.pressed = crumbPressed{}
	slot := layoutIcon(gtx, th, b.Icon)
	if b.Editing {
		b.segRects = b.segRects[:0]
		b.press = crumbPress{}
		// The editor starts where the segments do: the text does not jump.
		defer op.Offset(image.Pt(slot, 0)).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Exact(image.Pt(max(size.X-slot, 0), size.Y))
		return b.layoutEditor(gtx, th)
	}
	b.updateDrag(gtx)
	b.segRects = b.segRects[:0]
	target, ok := b.layoutSegments(gtx, th, path, slot)
	// The icon leads to This PC, which has no segment of its own. It is
	// laid out last, on top of the bar's click-to-edit area.
	if path != "" && slot > 0 {
		if b.rootClick.Clicked(gtx) {
			target, ok = "", true
		}
		area := clip.Rect(image.Rect(0, 0, slot, size.Y)).Push(gtx.Ops)
		b.rootClick.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if hot := b.rootClick.Hovered(); hot {
				pressed := b.rootClick.Pressed()
				if pressed {
					b.pressed = crumbPressed{part: CrumbRoot}
				}
				theme.ButtonFill(gtx, th, hot, pressed, image.Pt(slot, size.Y))
				layoutIcon(gtx, th, b.Icon)
			}
			pointer.CursorPointer.Add(gtx.Ops)
			return layout.Dimensions{Size: image.Pt(slot, size.Y)}
		})
		area.Pop()
	}
	return target, ok
}

// layoutEditor draws the path field; Enter or a suggestion navigates, Esc
// and a lost focus end editing.
func (b *Breadcrumb) layoutEditor(gtx layout.Context, th *theme.Theme) (string, bool) {
	pad := gtx.Dp(th.Pad)
	inner := gtx
	inner.Constraints = layout.Exact(image.Pt(max(gtx.Constraints.Max.X-2*pad, 0), gtx.Constraints.Max.Y))
	st := op.Offset(image.Pt(pad, 0)).Push(gtx.Ops)
	ev, ok := b.field.Layout(inner, th)
	st.Pop()
	if !ok {
		return "", false
	}
	b.StopEdit()
	gtx.Execute(op.InvalidateCmd{})
	if ev.Kind == PathSubmit {
		return ev.Text, true
	}
	return "", false
}

// Field returns the path editor, for its suggestions.
func (b *Breadcrumb) Field() *PathField { return &b.field }

// Query returns the editor text when it changed since the last call; the
// caller answers with Field().SetSuggestions.
func (b *Breadcrumb) Query() (string, bool) {
	if !b.Editing {
		return "", false
	}
	return b.field.Query()
}

// Text returns the text of the editor.
func (b *Breadcrumb) Text() string { return b.field.Text() }

// Suggestions returns the paths shown below the editor and the selected
// one (-1).
func (b *Breadcrumb) Suggestions() ([]string, int) {
	s, sel := b.field.Suggestions()
	paths := make([]string, len(s))
	for i, x := range s {
		paths[i] = x.Path
	}
	return paths, sel
}

// layoutSegments draws the segments right of the icon slot (x0 wide); the
// whole bar, slot included, starts editing on a click.
func (b *Breadcrumb) layoutSegments(gtx layout.Context, th *theme.Theme, path string, x0 int) (string, bool) {
	segs := b.segmentsOf(path)
	if len(b.clicks) < len(segs) {
		b.clicks = append(b.clicks, make([]widget.Clickable, len(segs)-len(b.clicks))...)
	}
	if len(b.seps) < len(segs) {
		b.seps = append(b.seps, make([]widget.Clickable, len(segs)-len(b.seps))...)
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &b.bgTag, Kinds: pointer.Press})
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok && pe.Buttons.Contain(pointer.ButtonPrimary) {
			b.StartEdit(path)
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	var target string
	var clicked bool
	for i := range segs {
		if b.clicks[i].Clicked(gtx) && !b.press.dragged {
			target, clicked = segs[i].path, true
		}
	}

	size := gtx.Constraints.Max
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &b.bgTag)
	pointer.CursorText.Add(gtx.Ops)
	area.Pop()

	const sepText = "❯"
	sepW := th.TextWidth(gtx, sepText)
	if hasUIIcon(gtx, th, uiicons.CrumbSeparator) {
		sepW = uiSlot(gtx, th)
	}
	widths := make([]int, len(segs))
	total := 0
	// This PC is always the start, so its label is left out (only its
	// separator, the list of drives, stays) unless it is the location.
	hideRoot := len(segs) > 1
	for i, s := range segs {
		if i > 0 || !hideRoot {
			widths[i] = th.TextWidth(gtx, s.label)
		}
		total += widths[i] + sepW
	}
	// Drop leading segments that do not fit; the last one always stays.
	first := 0
	cut := func(room int) {
		for first < len(segs)-1 && total > room {
			total -= widths[first] + sepW
			first++
		}
	}
	cut(size.X - x0)
	if first > 0 {
		// Segments are hidden: a button before the others leads to the
		// folder of the last hidden one, the parent of the first shown. Its
		// room is taken first, then more segments may have to go.
		backW := sepW
		backX := x0
		x0 += backW
		cut(size.X - x0)
		if b.back.Clicked(gtx) {
			target, clicked = segs[first-1].path, true
		}
		st := op.Offset(image.Pt(backX, 0)).Push(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Exact(image.Pt(backW, size.Y))
		b.back.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
			hot := b.back.Hovered()
			pressed := hot && b.back.Pressed()
			if pressed {
				b.pressed = crumbPressed{part: CrumbBack}
			}
			theme.ButtonFill(gtx, th, hot, pressed, gtx.Constraints.Max)
			pointer.CursorPointer.Add(gtx.Ops)
			return iconOrText(gtx, th, uiicons.TabScrollLeft, "‹", th.FgDim)
		})
		st.Pop()
		b.backRect = image.Rect(backX, 0, backX+backW, size.Y)
	} else {
		b.backRect = image.Rectangle{}
	}

	b.sepX = b.sepX[:0]
	for range segs {
		b.sepX = append(b.sepX, -1)
	}
	x := x0
	for i := first; i < len(segs); i++ {
		w := min(widths[i], size.X-x)
		if w <= 0 && !(i == 0 && hideRoot) {
			break
		}
		if i == 0 && hideRoot {
			w = 0
		}
		if w > 0 {
			b.layoutSegment(gtx, th, segs, i, x, w, size.Y)
		}
		x += w
		// The separator after each segment (also after the last one, unless
		// it has no subfolders) opens the list of subfolders.
		if i == len(segs)-1 && b.NoSubdirs {
			break
		}
		if x+sepW <= size.X {
			sep := &b.seps[i]
			b.sepX[i] = x
			if sep.Clicked(gtx) {
				d := Dropdown{Path: segs[i].path, X: x}
				if i+1 < len(segs) {
					d.Next = segs[i+1].path
				}
				b.drop = &d
			}
			st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
			cgtx := gtx
			cgtx.Constraints = layout.Exact(image.Pt(sepW, size.Y))
			sep.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
				hot := sep.Hovered()
				pressed := hot && sep.Pressed() || b.Open != nil && b.Open.Path == segs[i].path
				if pressed {
					b.pressed = crumbPressed{CrumbSeparator, segs[i].path}
				}
				theme.ButtonFill(gtx, th, hot, pressed, gtx.Constraints.Max)
				pointer.CursorPointer.Add(gtx.Ops)
				return iconOrText(gtx, th, uiicons.CrumbSeparator, sepText, th.FgDim)
			})
			st.Pop()
			x += sepW
		}
	}
	return target, clicked
}

// layoutSegment draws segment i at x, w wide, and remembers its area.
func (b *Breadcrumb) layoutSegment(gtx layout.Context, th *theme.Theme, segs []segment, i, x, w, h int) {
	// The drag area wraps the segment's click area: Gio gives the events
	// to both.
	dragArea := clip.Rect(image.Rect(x, 0, x+w, h)).Push(gtx.Ops)
	event.Op(gtx.Ops, &b.segTag)
	st := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints = layout.Exact(image.Pt(w, h))
	click := &b.clicks[i]
	click.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
		hot := click.Hovered()
		pressed := hot && click.Pressed() && !b.press.dragged
		if pressed {
			b.pressed = crumbPressed{CrumbPath, segs[i].path}
		}
		theme.ButtonFill(gtx, th, hot, pressed, gtx.Constraints.Max)
		pointer.CursorPointer.Add(gtx.Ops)
		c := th.Fg
		if i == len(segs)-1 {
			c = th.FgDir
		}
		return th.Text(gtx, segs[i].label, text.Start, c)
	})
	st.Pop()
	dragArea.Pop()
	b.segRects = append(b.segRects, CrumbSegment{Rect: image.Rect(x, 0, x+w, h), Path: segs[i].path})
}
