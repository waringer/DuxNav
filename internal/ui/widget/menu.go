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

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// MenuItem is one entry of a Menu.
type MenuItem struct {
	ID        int
	Label     string // plain text: menus have no mnemonics
	Shortcut  string // shown right-aligned, e.g. "Ctrl+T"
	Disabled  bool
	Checked   bool
	Icon      string   // UI icon of the theme, in the check column (a check wins)
	Image     IconFunc // picture in the check column if there is no Icon (shell items)
	Default   bool     // drawn bold (the action of a double click)
	Separator bool
	Sub       *Menu
	Tip       string // shown when the pointer rests on the item
	Notice    bool   // a dot at the top right of the check column: something waits
}

// leadIcon returns the icon of the check column and its text symbol if the
// theme lacks it: the check of a checked item, else the item's icon (no
// symbol: the column stays empty). Without either the column shows Image.
func (it MenuItem) leadIcon() (id, sym string) {
	switch {
	case it.Checked:
		return uiicons.MenuCheck, "✓"
	case it.Icon != "":
		return it.Icon, ""
	}
	return "", ""
}

// Menu is a list of items. A submenu may be filled lazily: Load is called
// once when it opens first; set Loading while the items are fetched and
// clear it when they are in place.
type Menu struct {
	Items   []MenuItem
	Loading bool
	Load    func(m *Menu)
	// Wait is shown while Loading; empty: "Loading…".
	Wait string
	// Below keeps a root menu below its position: it scrolls instead of
	// moving up (dropdowns of a bar).
	Below bool
	// Up opens a root menu above its position where it fits there (menus
	// of a bar at the bottom of the window); else as without.
	Up bool
	// Stay keeps the top edge of a root menu that is shown, as far as it
	// fits into the window: late items do not move the others.
	Stay bool
	// Right is where a root menu ends that has no room to the right of its
	// position (window coordinates): the right edge of the button it belongs
	// to. 0: its position.
	Right int
	// MinWidth, in px, makes a root menu at least this wide (a drop-down
	// as wide as its box).
	MinWidth int
	// Preselect is the item highlighted when the menu opens, plus one; 0:
	// none.
	Preselect int

	loadCalled bool
}

// message is the text shown in place of items, empty with items.
func (m *Menu) message() string {
	switch {
	case m.Loading && m.Wait != "":
		return m.Wait
	case m.Loading:
		return i18n.T("Loading…")
	case len(m.Items) == 0:
		return i18n.T("(empty)")
	}
	return ""
}

// SubmenuDelay is how long the pointer must rest on an item before its
// submenu opens.
const SubmenuDelay = 300 * time.Millisecond

const (
	menuPad      unit.Dp = 4
	menuSepH     unit.Dp = 7
	menuMinWidth unit.Dp = 160
	menuCheckW   unit.Dp = 24
	menuArrowW   unit.Dp = 20
)

// MenuHost shows one popup menu with its open submenus above the window.
// Call Update before and Layout after the window content, both with the
// full window constraints.
type MenuHost struct {
	open    bool
	anchor  image.Point
	levels  []*menuLevel
	pressed bool // a press happened inside the menu (release then chooses)
	middle  bool // that press was with the middle button
	tag     int
	focus   bool // request the keyboard focus

	// Wake asks for a frame after d (any goroutine), for the submenu
	// delay; nil: InvalidateCmd{At}, which replays input events.
	Wake func(d time.Duration)

	pendingSub  int // item index of the deepest level whose submenu opens at subAt
	pendingFrom int // level of pendingSub
	subAt       time.Time

	// pointed is the level whose highlighted item the pointer rests on,
	// -1 if the keyboard moved the highlight: only those items show tips.
	pointed int
	tip     Tooltip
}

type menuLevel struct {
	m      *Menu
	rect   image.Rectangle   // window coordinates
	rows   []image.Rectangle // per item; empty if scrolled out
	up     image.Rectangle   // scroll arrows (empty without scrolling)
	down   image.Rectangle
	sel    int             // highlighted item, -1 for none
	scroll int             // first visible item
	from   image.Rectangle // row of the parent item (submenus)
}

// Open shows m with its top-left corner at pos (window coordinates). The
// menu is moved or flipped to stay inside the window.
func (h *MenuHost) Open(m *Menu, pos image.Point) {
	h.open = true
	h.anchor = pos
	h.levels = []*menuLevel{{m: m, sel: m.Preselect - 1}}
	h.pressed = false
	h.middle = false
	h.focus = true
	h.pendingSub = -1
	h.pointed = -1
	h.tip.Reset()
	h.loadIfNeeded(m)
}

// Close hides the menu.
func (h *MenuHost) Close() {
	h.open = false
	h.levels = nil
}

// IsOpen reports whether the menu is shown.
func (h *MenuHost) IsOpen() bool { return h.open }

func (h *MenuHost) loadIfNeeded(m *Menu) {
	if m.Load != nil && !m.loadCalled {
		m.loadCalled = true
		m.Load(m)
	}
}

// Update processes input. It returns the chosen item; the menu is closed
// then.
func (h *MenuHost) Update(gtx layout.Context) (MenuItem, bool) {
	// Always poll: the router only delivers events to filters it saw in the
	// previous frame, so the menu must subscribe before it opens.
	if it, ok := h.pointerEvents(gtx); ok {
		return it, true
	}
	if it, ok := h.keyEvents(gtx); ok {
		h.middle = false
		return it, true
	}
	if h.open && h.pendingSub >= 0 && !gtx.Now.Before(h.subAt) {
		if h.pendingFrom < len(h.levels) && h.levels[h.pendingFrom].sel == h.pendingSub {
			h.openSub(h.pendingFrom, h.pendingSub)
		}
		h.pendingSub = -1
	}
	return MenuItem{}, false
}

func (h *MenuHost) pointerEvents(gtx layout.Context) (MenuItem, bool) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &h.tag,
			Kinds:   pointer.Press | pointer.Release | pointer.Move | pointer.Drag | pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
		})
		if !ok {
			return MenuItem{}, false
		}
		if !h.open {
			continue
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		p := image.Pt(int(pe.Position.X), int(pe.Position.Y))
		li, row := h.hit(p)
		switch pe.Kind {
		case pointer.Move, pointer.Drag:
			h.pointed = li
			if li >= 0 {
				h.hover(gtx, li, row)
			}
		case pointer.Scroll:
			if li >= 0 {
				h.scrollBy(h.levels[li], int(pe.Scroll.Y)/max(gtx.Dp(20), 1)+sign(pe.Scroll.Y))
			}
		case pointer.Press:
			if li < 0 {
				h.Close() // click outside: consumed, like Windows menus
				return MenuItem{}, false
			}
			if pe.Buttons.Contain(pointer.ButtonSecondary) {
				h.pressed = false // the right button never chooses an item
				continue
			}
			h.pressed = true
			h.middle = pe.Buttons.Contain(pointer.ButtonTertiary)
			lv := h.levels[li]
			switch {
			case p.In(lv.up):
				h.scrollBy(lv, -1)
			case p.In(lv.down):
				h.scrollBy(lv, 1)
			case row >= 0 && lv.m.Items[row].Sub != nil && !lv.m.Items[row].Disabled:
				h.levels = h.levels[:li+1]
				lv.sel = row
				h.openSub(li, row)
			}
		case pointer.Release:
			if !h.pressed || li < 0 || row < 0 {
				continue
			}
			it := h.levels[li].m.Items[row]
			if it.Sub == nil && !it.Disabled && !it.Separator {
				h.Close()
				return it, true
			}
		}
	}
}

func sign(f float32) int {
	switch {
	case f > 0:
		return 1
	case f < 0:
		return -1
	}
	return 0
}

// Middle reports whether the item Update returned was chosen with the
// middle button (e.g. to open a folder in a new tab).
func (h *MenuHost) Middle() bool { return h.middle }

// hit returns the deepest level containing p and the selectable item
// under p (-1 if none).
func (h *MenuHost) hit(p image.Point) (level, item int) {
	for li := len(h.levels) - 1; li >= 0; li-- {
		lv := h.levels[li]
		if !p.In(lv.rect) {
			continue
		}
		for i, r := range lv.rows {
			if p.In(r) {
				if it := lv.m.Items[i]; it.Separator || it.Disabled {
					return li, -1
				}
				return li, i
			}
		}
		return li, -1
	}
	return -1, -1
}

func (h *MenuHost) hover(gtx layout.Context, li, row int) {
	lv := h.levels[li]
	if lv.sel == row {
		return
	}
	lv.sel = row
	h.levels = h.levels[:li+1] // another item: close deeper submenus
	if row >= 0 && lv.m.Items[row].Sub != nil {
		h.pendingSub, h.pendingFrom = row, li
		h.subAt = gtx.Now.Add(SubmenuDelay)
		if h.Wake != nil {
			h.Wake(SubmenuDelay)
		} else {
			gtx.Execute(op.InvalidateCmd{At: h.subAt})
		}
	}
}

func (h *MenuHost) openSub(li, row int) {
	lv := h.levels[li]
	sub := lv.m.Items[row].Sub
	h.levels = append(h.levels[:li+1], &menuLevel{m: sub, sel: -1, from: lv.rows[row]})
	h.loadIfNeeded(sub)
}

func (h *MenuHost) scrollBy(lv *menuLevel, d int) {
	lv.scroll = min(max(lv.scroll+d, 0), max(len(lv.m.Items)-1, 0))
}

func (h *MenuHost) keyEvents(gtx layout.Context) (MenuItem, bool) {
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &h.tag},
			key.Filter{Focus: &h.tag, Name: key.NameUpArrow},
			key.Filter{Focus: &h.tag, Name: key.NameDownArrow},
			key.Filter{Focus: &h.tag, Name: key.NameLeftArrow},
			key.Filter{Focus: &h.tag, Name: key.NameRightArrow},
			key.Filter{Focus: &h.tag, Name: key.NameHome},
			key.Filter{Focus: &h.tag, Name: key.NameEnd},
			key.Filter{Focus: &h.tag, Name: key.NameReturn},
			key.Filter{Focus: &h.tag, Name: key.NameEnter},
			key.Filter{Focus: &h.tag, Name: key.NameEscape},
			key.Filter{Focus: &h.tag, Name: key.NameTab, Optional: key.ModShift | key.ModShortcut},
			key.Filter{Focus: &h.tag, Name: "", Optional: key.ModShift},
		)
		if !ok {
			return MenuItem{}, false
		}
		if !h.open {
			continue
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		h.pointed = -1 // the keyboard leads: no tip until the pointer moves
		li := len(h.levels) - 1
		lv := h.levels[li]
		switch e.Name {
		case key.NameUpArrow:
			lv.sel = lv.step(lv.sel, -1)
			lv.reveal()
		case key.NameDownArrow:
			lv.sel = lv.step(lv.sel, 1)
			lv.reveal()
		case key.NameHome:
			lv.sel = lv.step(-1, 1)
			lv.reveal()
		case key.NameEnd:
			lv.sel = lv.step(len(lv.m.Items), -1)
			lv.reveal()
		case key.NameLeftArrow, key.NameEscape:
			if li == 0 {
				if e.Name == key.NameEscape {
					h.Close()
				}
				continue
			}
			h.levels = h.levels[:li]
		case key.NameRightArrow:
			if lv.sel >= 0 && lv.m.Items[lv.sel].Sub != nil && len(lv.rows) > lv.sel {
				h.openSub(li, lv.sel)
				sub := h.levels[li+1]
				sub.sel = sub.step(-1, 1)
			}
		case key.NameReturn, key.NameEnter:
			if it, ok := h.activate(li, lv.sel); ok {
				return it, true
			}
		case key.NameTab:
			// swallowed: the focus stays in the menu
		default:
			// swallowed: menus have no mnemonics, a letter does nothing
		}
	}
}

// activate chooses item i of level li, or opens its submenu.
func (h *MenuHost) activate(li, i int) (MenuItem, bool) {
	lv := h.levels[li]
	if i < 0 || i >= len(lv.m.Items) {
		return MenuItem{}, false
	}
	it := lv.m.Items[i]
	if it.Disabled || it.Separator {
		return MenuItem{}, false
	}
	if it.Sub != nil {
		if len(lv.rows) > i {
			h.openSub(li, i)
			sub := h.levels[li+1]
			sub.sel = sub.step(-1, 1)
		}
		return MenuItem{}, false
	}
	h.Close()
	return it, true
}

// step returns the next selectable item from i in direction d (wrapping).
func (lv *menuLevel) step(i, d int) int {
	n := len(lv.m.Items)
	for k := 0; k < n; k++ {
		i += d
		if i < 0 {
			i = n - 1
		} else if i >= n {
			i = 0
		}
		if it := lv.m.Items[i]; !it.Separator && !it.Disabled {
			return i
		}
	}
	return -1
}

// reveal scrolls the selected item into view.
func (lv *menuLevel) reveal() {
	if lv.sel < 0 {
		return
	}
	if lv.sel < lv.scroll {
		lv.scroll = lv.sel
	} else if lv.sel < len(lv.rows) && lv.rows[lv.sel].Empty() && lv.sel > lv.scroll {
		lv.scroll++ // one step per key press; Layout corrects the rest
		for lv.scroll < lv.sel && lv.lastVisible() < lv.sel {
			lv.scroll++
		}
	}
}

func (lv *menuLevel) lastVisible() int {
	last := -1
	for i, r := range lv.rows {
		if !r.Empty() {
			last = i
		}
	}
	return last
}

// Layout draws the open menu levels on top of everything drawn before. gtx
// must have the window size as constraints.
func (h *MenuHost) Layout(gtx layout.Context, th *theme.Theme) {
	if !h.open {
		return
	}
	win := gtx.Constraints.Max
	// Catch all pointer input while open (click outside closes).
	area := clip.Rect{Max: win}.Push(gtx.Ops)
	event.Op(gtx.Ops, &h.tag)
	area.Pop()
	if h.focus {
		gtx.Execute(key.FocusCmd{Tag: &h.tag})
		h.focus = false
	}
	for li, lv := range h.levels {
		var anchor image.Point
		var flipX image.Point // anchor when flipping left
		if li == 0 {
			anchor, flipX = h.anchor, h.anchor
			if lv.m.Right > 0 {
				flipX.X = lv.m.Right
			}
		} else {
			parent := h.levels[li-1].rect
			pad := gtx.Dp(menuPad)
			anchor = image.Pt(parent.Max.X-2, lv.from.Min.Y-pad)
			flipX = image.Pt(parent.Min.X+2, anchor.Y)
		}
		h.layoutLevel(gtx, th, lv, anchor, flipX, win)
	}
	h.layoutTip(gtx, th)
}

// layoutTip shows the tip of the item the pointer rests on, below its row
// (above at the bottom of the window); keyboard highlights show none.
func (h *MenuHost) layoutTip(gtx layout.Context, th *theme.Theme) {
	h.tip.Wake, h.tip.Fit = h.Wake, true
	key, tip, r := 0, "", image.Rectangle{}
	if li := h.pointed; li >= 0 && li < len(h.levels) {
		if lv := h.levels[li]; lv.sel >= 0 && lv.sel < len(lv.rows) && !lv.rows[lv.sel].Empty() {
			key = li<<16 | (lv.sel + 1)
			tip, r = lv.m.Items[lv.sel].Tip, lv.rows[lv.sel]
		}
	}
	h.tip.Layout(gtx, th, key, tip, r)
}

// TipDrawn returns the tip drawn by the last Layout ("" if none) and its
// top edge in window coordinates.
func (h *MenuHost) TipDrawn() (string, int) { return h.tip.Drawn(), h.tip.DrawnY() }

func (h *MenuHost) layoutLevel(gtx layout.Context, th *theme.Theme, lv *menuLevel, anchor, flipX, win image.Point) {
	items := lv.m.Items
	rowH := gtx.Dp(th.RowHeight)
	sepH := gtx.Dp(menuSepH)
	pad := gtx.Dp(menuPad)
	checkW, arrowW := gtx.Dp(menuCheckW), gtx.Dp(menuArrowW)

	// Size.
	labelW, keyW := 0, 0
	total := 0
	for _, it := range items {
		if it.Separator {
			total += sepH
			continue
		}
		total += rowH
		labelW = max(labelW, th.TextWidth(gtx, it.Label))
		if it.Shortcut != "" {
			keyW = max(keyW, th.TextWidth(gtx, it.Shortcut))
		}
	}
	msg := lv.m.message()
	if msg != "" {
		total = rowH
		labelW = max(labelW, th.TextWidth(gtx, msg))
	}
	w := max(checkW+labelW+keyW+arrowW, gtx.Dp(menuMinWidth), lv.m.MinWidth)
	w = min(w, win.X)
	hgt := total + 2*pad
	avail := win.Y
	if lv.m.Below && lv.from.Empty() && win.Y-anchor.Y >= 4*rowH+2*pad {
		avail = win.Y - anchor.Y
	}
	scrolling := hgt > avail
	if scrolling {
		hgt = avail
	} else {
		lv.scroll = 0
	}

	// Position: right/below the anchor, flipped at the window edges.
	x, y := anchor.X, anchor.Y
	if x+w > win.X {
		x = flipX.X - w
	}
	switch {
	case lv.m.Stay && lv.from.Empty() && !lv.rect.Empty():
		y = lv.rect.Min.Y
	case lv.m.Up && lv.from.Empty() && anchor.Y-hgt >= 0:
		y = anchor.Y - hgt // above, where it fits
	case y+hgt > win.Y:
		if lv.from.Empty() {
			y = anchor.Y - hgt // root menu: open upwards
		} else {
			y = win.Y - hgt // submenu: align with the bottom edge
		}
	}
	x = min(max(x, 0), max(win.X-w, 0))
	y = min(max(y, 0), max(win.Y-hgt, 0))
	lv.rect = image.Rect(x, y, x+w, y+hgt)

	st := op.Offset(lv.rect.Min).Push(gtx.Ops)
	defer st.Pop()
	theme.Fill(gtx, th.Bar, lv.rect.Size())
	theme.Frame(gtx, th.Border, lv.rect.Size(), 1)

	lv.rows = resize(lv.rows, len(items))
	lv.up, lv.down = image.Rectangle{}, image.Rectangle{}
	top, bottom := pad, hgt-pad
	if scrolling {
		lv.up = image.Rect(x, y+pad, x+w, y+pad+rowH)
		lv.down = image.Rect(x, y+hgt-pad-rowH, x+w, y+hgt-pad)
		top += rowH
		bottom -= rowH
		h.arrow(gtx, th, uiicons.MenuScrollUp, "▲", image.Pt(0, pad), w, rowH, lv.scroll > 0)
	}
	if msg != "" {
		h.row(gtx, th, MenuItem{Label: msg, Disabled: true}, image.Pt(0, top), w, rowH, false)
	}
	cy := top
	for i := range items {
		lv.rows[i] = image.Rectangle{}
		if i < lv.scroll {
			continue
		}
		it := items[i]
		ih := rowH
		if it.Separator {
			ih = sepH
		}
		if cy+ih > bottom {
			continue
		}
		lv.rows[i] = image.Rect(x, y+cy, x+w, y+cy+ih)
		if it.Separator {
			line := op.Offset(image.Pt(pad, cy+sepH/2)).Push(gtx.Ops)
			theme.Fill(gtx, th.Border, image.Pt(w-2*pad, 1))
			line.Pop()
		} else {
			h.row(gtx, th, it, image.Pt(0, cy), w, rowH, i == lv.sel)
		}
		cy += ih
	}
	if scrolling {
		h.arrow(gtx, th, uiicons.MenuScrollDown, "▼", image.Pt(0, hgt-pad-rowH), w, rowH, lv.lastVisible() < len(items)-1)
	}
}

func (h *MenuHost) row(gtx layout.Context, th *theme.Theme, it MenuItem, at image.Point, w, rowH int, selected bool) {
	st := op.Offset(at).Push(gtx.Ops)
	defer st.Pop()
	pad := gtx.Dp(menuPad)
	if selected {
		bg := op.Offset(image.Pt(pad/2, 0)).Push(gtx.Ops)
		theme.Fill(gtx, th.Sel, image.Pt(w-pad, rowH))
		bg.Pop()
	}
	c := th.Fg
	if it.Disabled {
		c = th.FgOff
	}
	checkW, arrowW := gtx.Dp(menuCheckW), gtx.Dp(menuArrowW)
	cell := func(x, cw int, s string, align text.Alignment, weight font.Weight) {
		o := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		cg := gtx
		cg.Constraints = layout.Exact(image.Pt(max(cw, 0), rowH))
		th.TextWeight(cg, s, align, c, weight)
		o.Pop()
	}
	icon := func(x, cw int, id, sym string) {
		o := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		cg := gtx
		cg.Constraints = layout.Exact(image.Pt(max(cw, 0), rowH))
		iconOrText(cg, th, id, sym, c)
		o.Pop()
	}
	if id, sym := it.leadIcon(); id != "" {
		icon(0, checkW, id, sym)
	} else if it.Image != nil {
		cg := gtx
		cg.Constraints = layout.Exact(image.Pt(checkW, rowH))
		px := gtx.Dp(th.UIIcon)
		drawIcon(cg, it.Image(px), (checkW-px)/2, px)
	}
	if it.Notice {
		px := gtx.Dp(th.UIIcon)
		drawNotice(gtx, th, (checkW+px)/2, (rowH-px)/2+gtx.Dp(1))
	}
	label := it.Label
	weight := font.Normal
	if it.Default {
		weight = font.Bold
	}
	cell(checkW, w-checkW-arrowW, label, text.Start, weight)
	if it.Shortcut != "" {
		cell(checkW, w-checkW-arrowW, it.Shortcut, text.End, font.Normal)
	}
	if it.Sub != nil {
		icon(w-arrowW, arrowW, uiicons.MenuSubmenu, "›")
	}
}

func (h *MenuHost) arrow(gtx layout.Context, th *theme.Theme, id, sym string, at image.Point, w, rowH int, on bool) {
	st := op.Offset(at).Push(gtx.Ops)
	cg := gtx
	cg.Constraints = layout.Exact(image.Pt(w, rowH))
	c := th.FgDim
	if !on {
		c = th.FgOff
	}
	iconOrText(cg, th, id, sym, c)
	st.Pop()
}

// Rect returns the area of the open menu level li in window coordinates
// (tests and positioning of follow-up popups).
func (h *MenuHost) Rect(li int) image.Rectangle {
	if li >= len(h.levels) {
		return image.Rectangle{}
	}
	return h.levels[li].rect
}

// ItemRect returns the area of item i of level li in window coordinates.
func (h *MenuHost) ItemRect(li, i int) image.Rectangle {
	if li >= len(h.levels) || i >= len(h.levels[li].rows) {
		return image.Rectangle{}
	}
	return h.levels[li].rows[i]
}

// Levels is the number of open menu levels.
func (h *MenuHost) Levels() int { return len(h.levels) }

// Center returns the center of r as a pointer position.
func Center(r image.Rectangle) f32.Point {
	c := r.Min.Add(r.Max).Div(2)
	return f32.Pt(float32(c.X), float32(c.Y))
}

// Menu returns the menu shown at level li (0 is the root), or nil.
func (h *MenuHost) Menu(li int) *Menu {
	if li < 0 || li >= len(h.levels) {
		return nil
	}
	return h.levels[li].m
}
