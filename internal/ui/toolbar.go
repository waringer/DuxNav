package ui

import (
	"cmp"
	"fmt"
	"image"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/icons"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// toolbarView is a toolbar of the window with its widget state.
type toolbarView struct {
	def    toolbarDef
	icons  []widget.ToolIcon // per button; nil: none
	greyed []bool            // per button: disabled in the last frame
	on     []bool            // per button: drawn on in the last frame (its command holds)
	bar    widget.Toolbar
	// open is the click that opened the menu u.menuGen = openGen, drawn
	// pressed while that menu is open; openGen 0: none.
	open    widget.ToolClick
	openGen int
	row     int // toolbars with the same row stand side by side (toolbarRows)
	nat     int // the width of its buttons in the last layout (px)
	wish    int // where its buttons would start by its offset in the last layout (window x, rowWish)
	offDp   int // its offset by wish (dp from the edge of its side)
}

// toolbarRows returns the row of each of tbs: a toolbar starts a row of
// its own unless it says rowSame and the one before it is at the same
// position. Hidden toolbars and those without buttons count too, so that
// showing or hiding one moves no other.
func toolbarRows(tbs []toolbarDef) []int {
	rows := make([]int, len(tbs))
	row := -1
	for i, def := range tbs {
		if i == 0 || def.Row != rowSame || def.Position != tbs[i-1].Position {
			row++
		}
		rows[i] = row
	}
	return rows
}

// setToolbars shows the toolbars tbs, those that can be read, in their
// rows; hidden ones and those without buttons are left out (as by
// shownBars).
func (u *Window) setToolbars(tbs []toolbarDef) {
	u.toolbars = nil
	rows := toolbarRows(tbs)
	for j, def := range tbs {
		if def.Hidden || len(def.Buttons) == 0 {
			continue
		}
		tv := toolbarView{def: def, icons: make([]widget.ToolIcon, len(def.Buttons)), greyed: make([]bool, len(def.Buttons)), on: make([]bool, len(def.Buttons)), row: rows[j]}
		for i, b := range def.Buttons {
			tv.icons[i] = u.toolIcon(b.Icon)
		}
		tv.bar.Wake = u.wakeAfter
		tv.bar.End = def.Align == alignRight
		u.toolbars = append(u.toolbars, tv)
	}
}

// toolIcon returns the drawing of a toolbar icon (toolButton.Icon): a
// built-in icon in the text color, or an icon of a file from the icon
// cache (loaded in the background); nil without an icon.
func (u *Window) toolIcon(icon string) widget.ToolIcon {
	if name, ok := strings.CutPrefix(icon, app.IconTabler); ok {
		return func(px int, off bool) widget.Icon {
			c := u.th.Fg
			if off {
				c = u.th.FgOff
			}
			op, ok := u.th.Icons.Named(name, px, c)
			return widget.Icon{Op: op, Ok: ok}
		}
	}
	if path, ok := strings.CutPrefix(icon, iconShell); ok {
		key := icons.ItemKey(expandPath(path), false) // asked from the item: folders too
		return func(px int, off bool) widget.Icon {
			op, ok := u.icons.Icon(key, px)
			return widget.Icon{Op: op, Ok: ok, Faded: off}
		}
	}
	if file, index, ok := app.ParseFileIcon(icon); ok {
		key := icons.FileIconKey(file, index)
		return func(px int, off bool) widget.Icon {
			op, ok := u.icons.Icon(key, px)
			return widget.Icon{Op: op, Ok: ok, Faded: off}
		}
	}
	return nil
}

// toolTip returns the tooltip of button b: its tip, else its text, else
// its command line, with the key bound to the command (a key has a single
// line).
func (u *Window) toolTip(b toolButton) string {
	tip := shownTip(b)
	if tip == "" {
		tip = shownLabel(b)
	}
	if len(b.Command) == 1 {
		if k := shortcutIn(u.keys.list, b.Command[0]); k != "" {
			tip += " (" + k + ")"
		}
	}
	if u.buttonNotice(b) {
		tip = i18n.Tf("%s – DuxNav %s is available", tip, u.upd.found.Tag)
	}
	return tip
}

// toolbarTarget is what toolbar buttons work on: the active lister.
func (u *Window) toolbarTarget() cmdTarget {
	return cmdTarget{p: u.pane(u.ws.Active)}
}

// rowWish returns where each toolbar of a row of width w would start
// (window x) by its offset (toolbarDef.Offset in pixels, -1 for none),
// nat being their natural widths and right saying which stand at the
// right: a left one that far from the left edge, a right one ending that
// far from the right edge. Without an offset a left one follows the left
// one before it, a right one comes before the right one after it, with a
// line of 1 pixel between; the first of each at its edge.
func rowWish(nat, offs []int, right []bool, w int) []int {
	n := len(nat)
	s := make([]int, n)
	end, seen := 0, false // after the left one before
	for i := range n {
		if right[i] {
			continue
		}
		switch {
		case offs[i] >= 0:
			s[i] = offs[i]
		case seen:
			s[i] = end + 1
		}
		end, seen = s[i]+nat[i], true
	}
	start, seen := w, false // of the right one after
	for i := n - 1; i >= 0; i-- {
		if !right[i] {
			continue
		}
		e := w
		switch {
		case offs[i] >= 0:
			e = w - offs[i]
		case seen:
			e = start - 1
		}
		s[i], start, seen = e-nat[i], e-nat[i], true
	}
	return s
}

// stackSide lays out one side of a row from its edge: ids in the order of
// their starts st (pixels from that edge), with a line of 1 pixel between
// two. One starting before the end of the one before it lies over it: the
// one lower down (earlier in the row, a smaller index) gets shorter in nat
// on the side facing the other, down to minW (its more button); what is
// left pushes the outer one out. gaps gets the room before each, from the
// edge for the first.
func stackSide(ids, st, nat []int, minW int, gaps []int) {
	end := 0 // where the next one may start
	for k, i := range ids {
		s := st[i]
		if k > 0 && s < end {
			o := end - s
			if p := ids[k-1]; p < i { // the one before is lower: its end
				cut := min(o, nat[p]-min(nat[p], minW))
				nat[p] -= cut
				end -= cut
			} else { // this one is lower: its start
				cut := min(o, nat[i]-min(nat[i], minW))
				nat[i] -= cut
				s += cut
			}
			s = max(s, end)
		}
		gaps[i] = max(s-end, 0)
		end = s + nat[i] + 1
	}
}

// rowSpans returns the x, the width and the gap in effect of each toolbar
// of a row of width w; nat are their natural widths, offs their offsets
// (toolbarDef.Offset in pixels, -1 for none), right says which stand at
// the right. Each stands where rowWish puts it, the left ones in the order
// of their starts, the right ones of their ends, with a line of 1 pixel
// between two neighbours; the gap before a toolbar (towards its edge) is
// part of its width. Two lying over each other: the one lower down
// (earlier in the row) gets shorter on the side facing the other, down to
// minW (its more button), on one side by stackSide, then the last left and
// the first right one if one of them has an offset. If all fit, the room left goes to the last left
// one, without one to the first right one. Else the gaps shrink by the
// same share; if they fit only without them, the gaps are 0 and each gets
// a share of the width by its width, at least minW while there is room
// for that.
func rowSpans(nat, offs []int, right []bool, w, minW int) (xs, ws, gs []int) {
	n := len(nat)
	xs, ws, gs = make([]int, n), make([]int, n), make([]int, n)
	if n == 0 {
		return xs, ws, gs
	}
	wish := rowWish(nat, offs, right, w)
	st := make([]int, n) // from the edge of its side
	var ls, rs []int
	for i := range n {
		if right[i] {
			rs = append(rs, i)
			st[i] = w - (wish[i] + nat[i])
		} else {
			ls = append(ls, i)
			st[i] = wish[i]
		}
	}
	byStart := func(a, b int) int { return cmp.Compare(st[a], st[b]) }
	slices.SortStableFunc(ls, byStart)
	slices.SortStableFunc(rs, byStart)
	nat = slices.Clone(nat)
	gaps := make([]int, n)
	stackSide(ls, st, nat, minW, gaps)
	stackSide(rs, st, nat, minW, gaps)
	slices.Reverse(rs)
	order := slices.Concat(ls, rs) // left to right
	lefts := len(ls)
	room := max(w-(n-1), 0) // without the lines
	total, gapSum := 0, 0
	for i, v := range nat {
		total += v
		gapSum += gaps[i]
	}
	// The last left and the first right one lying over each other, one of
	// them placed by its offset: the lower one gets shorter, down to minW.
	// Packed ones short of room share it as before.
	if lefts > 0 && lefts < n && (offs[order[lefts-1]] >= 0 || offs[order[lefts]] >= 0) {
		p := min(order[lefts-1], order[lefts])
		if cut := min(total+gapSum-room, nat[p]-min(nat[p], minW)); cut > 0 {
			nat[p] -= cut
			total -= cut
		}
	}
	owner := order[0]
	if lefts > 0 {
		owner = order[lefts-1]
	}
	switch {
	case total+gapSum <= room:
		for i, v := range nat {
			gs[i] = max(gaps[i], 0)
			ws[i] = v + gs[i]
		}
		ws[owner] += room - total - gapSum
	case total <= room:
		// The gaps shrink to the room there is.
		for i, v := range nat {
			gs[i] = max(gaps[i], 0) * (room - total) / gapSum
			ws[i] = v + gs[i]
		}
	case room >= n*minW:
		// Above minW each gets its share of what is left.
		over := 0
		for _, v := range nat {
			over += max(v-minW, 0)
		}
		extra := room - n*minW
		for i, v := range nat {
			ws[i] = minW
			if over > 0 {
				ws[i] += extra * max(v-minW, 0) / over
			}
		}
	default:
		for i := range ws {
			ws[i] = room / n
		}
	}
	used := 0
	for _, v := range ws {
		used += v
	}
	if total <= room {
		ws[owner] += room - used // what rounding of the gaps left
	} else {
		ws[order[n-1]] += room - used // what rounding left
	}
	x := 0
	for k, i := range order {
		if k > 0 {
			x++ // the line
		}
		xs[i] = x
		x += ws[i]
	}
	return xs, ws, gs
}

// rowStart reports whether toolbar i of the window starts a row.
func (u *Window) rowStart(i int) bool {
	return i == 0 || u.toolbars[i].row != u.toolbars[i-1].row
}

// toolbarRects returns the places of the toolbars in a window of size w×h,
// items being their buttons: the rows at the top from 0, each with a line
// below, those at the bottom ending at h, each with a line above; the
// toolbars of a row side by side by rowSpans. It also returns the heights
// the two take.
func (u *Window) toolbarRects(gtx layout.Context, items [][]widget.ToolButton, w, h int) (rs []image.Rectangle, top, bottom int) {
	rs = make([]image.Rectangle, len(u.toolbars))
	icon := u.toolbarIconDp()
	for i := range u.toolbars {
		u.toolbars[i].bar.Icon = icon // before the heights below
	}
	for i := range u.toolbars {
		if u.rowStart(i) && u.toolbars[i].def.Position == posBottom {
			bottom += u.toolbars[i].bar.Height(gtx, u.th) + 1
		}
	}
	yb := h - bottom
	minW := gtx.Dp(u.th.BarHeight)
	for i := 0; i < len(u.toolbars); {
		end := i + 1
		for end < len(u.toolbars) && !u.rowStart(end) {
			end++
		}
		bh := u.toolbars[i].bar.Height(gtx, u.th)
		var y int
		if u.toolbars[i].def.Position == posBottom {
			y = yb + 1
			yb += bh + 1
		} else {
			y = top
			top += bh + 1
		}
		var nat, offs []int
		var right []bool
		for k := i; k < end; k++ {
			u.toolbars[k].nat = u.toolbars[k].bar.Width(gtx, u.th, items[k])
			nat = append(nat, u.toolbars[k].nat)
			o := -1
			if p := u.toolbars[k].def.Offset; p != nil {
				o = gtx.Dp(unit.Dp(*p))
			}
			offs = append(offs, o)
			right = append(right, u.toolbars[k].def.Align == alignRight)
		}
		xs, ws, gs := rowSpans(nat, offs, right, w, minW)
		wish := rowWish(nat, offs, right, w)
		for k := i; k < end; k++ {
			rs[k] = image.Rect(xs[k-i], y, xs[k-i]+ws[k-i], y+bh)
			u.toolbars[k].bar.Gap = gs[k-i]
			u.toolbars[k].wish = wish[k-i]
			off := wish[k-i]
			if right[k-i] {
				off = w - (wish[k-i] + nat[k-i])
			}
			u.toolbars[k].offDp = pxToDp(max(off, 0), gtx.Metric)
		}
		i = end
	}
	return rs, top, bottom
}

// toolbarIconDp is the size of the icons in the toolbars of the window
// (appearance.toolbarIcons).
func (u *Window) toolbarIconDp() unit.Dp {
	if u.settings.Appearance.LargeToolbarIcons() {
		return largeToolbarIcon
	}
	return u.th.UIIcon
}

// largeToolbarIcon is the size of large toolbar icons.
const largeToolbarIcon unit.Dp = 24

// layoutToolbars draws the visible toolbars in their rows: those at the
// top of gtx with a line below, those at the bottom with a line above, a
// line between two toolbars of a row; it runs the command of a clicked
// button and returns the heights the two take.
func (u *Window) layoutToolbars(gtx layout.Context) (int, int) {
	u.barRects = u.barRects[:0]
	if u.toolbarOff || len(u.toolbars) == 0 {
		return 0, 0
	}
	x := u.toolbarTarget()
	items := make([][]widget.ToolButton, len(u.toolbars))
	for i := range u.toolbars {
		items[i] = u.toolbarItems(i, x)
	}
	rs, top, bottom := u.toolbarRects(gtx, items, gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
	type barDragEv struct {
		bar int
		d   widget.ToolDrag
	}
	var drags []barDragEv
	allowDrag := u.barDragAllowed()
	grip := allowDrag && (u.barGrip || u.barMove.on)
	altOver := false
	for i := range u.toolbars {
		tv := &u.toolbars[i]
		r := rs[i]
		atBottom := tv.def.Position == posBottom
		tv.bar.AltDrag = allowDrag
		tv.bar.Grip = grip
		tv.bar.Room = image.Rectangle{Max: gtx.Constraints.Max}.Sub(r.Min)
		st := op.Offset(r.Min).Push(gtx.Ops)
		bgtx := gtx
		bgtx.Constraints = layout.Exact(image.Pt(r.Dx(), gtx.Constraints.Max.Y))
		tv.bar.Open = nil
		if u.menuOpenFrom(tv.openGen) {
			tv.bar.Open = &tv.open
		}
		clicked := tv.bar.Layout(bgtx, u.th, items[i])
		st.Pop()
		altOver = altOver || tv.bar.AltOver()
		if clicked.Drag.Kind != widget.ToolDragNone {
			drags = append(drags, barDragEv{i, clicked.Drag})
		}
		if clicked.Context && !u.barDrag.on && !u.barMove.on {
			u.toolbarContextMenu(r.Min.Add(image.Pt(int(clicked.Pos.X), int(clicked.Pos.Y))), i, clicked.ContextButton)
		}
		gen := u.menuGen
		switch k := clicked.Index; {
		case k == widget.ToolMore:
			u.toolbarMore(tv, i, x, tv.bar.MoreRect().Add(r.Min))
		case k >= 0 && clicked.Arrow:
			u.toolbarMenu(tv, i, k, x, tv.bar.Rect(k).Add(r.Min))
		case k >= 0:
			u.runLines(gtx, seqKey{bar: i, button: k}, tv.def.Buttons[k].Command)
		}
		if u.menuGen != gen && (clicked.Arrow || clicked.Index == widget.ToolMore) {
			// The menu of a button opened: it is drawn pressed from the
			// next frame on.
			tv.open, tv.openGen = widget.ToolClick{Index: clicked.Index, Arrow: clicked.Arrow}, u.menuGen
			gtx.Execute(op.InvalidateCmd{})
		}
		u.barRects = append(u.barRects, r)
		if r.Min.X > 0 { // the line to the toolbar on the left
			line := op.Offset(image.Pt(r.Min.X-1, r.Min.Y)).Push(gtx.Ops)
			theme.Fill(gtx, u.th.Border, image.Pt(1, r.Dy()))
			line.Pop()
		}
		if !u.rowStart(i) {
			continue
		}
		ly := r.Max.Y // the line below the row, at the bottom above it
		if atBottom {
			ly = r.Min.Y - 1
		}
		line := op.Offset(image.Pt(0, ly)).Push(gtx.Ops)
		theme.Fill(gtx, u.th.Border, image.Pt(gtx.Constraints.Max.X, 1))
		line.Pop()
	}
	// Drags last: they need the places of all bars, and a drop rebuilds
	// them.
	for _, dv := range drags {
		if dv.d.Index == widget.ToolGrip {
			u.barMoveEvent(dv.bar, dv.d, rs, gtx.Metric)
			continue
		}
		u.barDragEvent(dv.bar, dv.d, rs)
	}
	// The grips follow Alt over the toolbars in the next frame.
	if altOver != u.barGrip {
		u.barGrip = altOver
		u.invalidate()
	}
	if len(rs) == len(u.toolbars) {
		u.layoutBarMove(gtx)
		u.layoutBarDrag(gtx, rs)
		if fd := u.fileDrop; fd.on && !fd.panel {
			u.layoutBarLine(gtx, rs, fd.toBar, fd.toSlot)
		}
	}
	return top, bottom
}

// toolbarItems returns the buttons of toolbar i of the window as the
// widget shows them, greyed as their commands are for x.
func (u *Window) toolbarItems(i int, x cmdTarget) []widget.ToolButton {
	tv := &u.toolbars[i]
	items := make([]widget.ToolButton, len(tv.def.Buttons))
	for k, b := range tv.def.Buttons {
		if b.Separator {
			items[k] = widget.ToolButton{Separator: true}
			continue
		}
		// Later lines depend on the first; a running sequence keeps its
		// button greyed until it ends. A menu button is never greyed,
		// only its items; a split button only in its main part.
		tv.greyed[k] = len(b.Command) > 0 &&
			(u.seqRunning(seqKey{bar: i, button: k}) || u.commandDisabled(x, b.Command.first()))
		tv.on[k] = len(b.Command) > 0 && u.linesChecked(x, b.Command)
		items[k] = widget.ToolButton{Text: shownText(b), Tip: u.toolTip(b), Icon: tv.icons[k], Disabled: tv.greyed[k],
			Menu: b.Menu != nil && !b.split(), Split: b.split(), Notice: u.buttonNotice(b),
			On: tv.on[k]}
	}
	return items
}

// openBarMenu opens the menu b of the button of tv at r (window
// coordinates): below it, for a toolbar at the bottom above it. Without
// room to its right the menu ends where the button does.
func (u *Window) openBarMenu(tv *toolbarView, b *menuBuilder, r image.Rectangle) {
	pos := image.Pt(r.Min.X, r.Max.Y)
	if tv.def.Position == posBottom {
		b.up = true
		pos = r.Min
	}
	b.right = r.Max.X
	u.openMenu(b, pos)
}

// toolbarMore opens the menu of the buttons of tv that did not fit; r is
// the more button (window coordinates), bar the index of tv.
func (u *Window) toolbarMore(tv *toolbarView, bar int, x cmdTarget, r image.Rectangle) {
	var b menuBuilder
	for k := tv.bar.Hidden(); k < len(tv.def.Buttons); k++ {
		bt := tv.def.Buttons[k]
		if bt.Separator {
			b.sep()
			continue
		}
		it := toolMenuItem(shownLabel(bt), tv.icons[k])
		it.Notice = u.buttonNotice(bt)
		key := seqKey{bar: bar, button: k}
		switch {
		case bt.split(): // its own command first, then its menu
			b.subItem(it, func(sb *menuBuilder) {
				main := toolMenuItem(shownLabel(bt), tv.icons[k])
				main.Tip = shownTip(bt)
				main.Checked = u.linesChecked(x, bt.Command)
				u.linesItem(sb, main, x, key, bt.Command)
				sb.sep()
				u.toolMenuItems(sb, x, key, bt.Menu)
			})
		case bt.Menu != nil:
			b.subItem(it, func(sb *menuBuilder) { u.toolMenuItems(sb, x, key, bt.Menu) })
		default:
			it.Tip = shownTip(bt)
			it.Checked = u.linesChecked(x, bt.Command)
			u.linesItem(&b, it, x, key, bt.Command)
		}
	}
	b.trimSep()
	u.openBarMenu(tv, &b, r)
}

// toolbarMenu opens the menu of button k of tv at r (window coordinates);
// bar is the index of tv.
func (u *Window) toolbarMenu(tv *toolbarView, bar, k int, x cmdTarget, r image.Rectangle) {
	var b menuBuilder
	u.toolMenuItems(&b, x, seqKey{bar: bar, button: k}, tv.def.Buttons[k].Menu)
	u.openBarMenu(tv, &b, r)
}

// toolMenuItems adds the items of the menu of a toolbar button to b, with
// their submenus; key is the button's, or the submenu's within it. Items
// with several lines run as sequences of their own.
func (u *Window) toolMenuItems(b *menuBuilder, x cmdTarget, key seqKey, items []toolButton) {
	for j, mi := range items {
		if mi.Separator {
			b.sep()
			continue
		}
		it := toolMenuItem(shownText(mi), u.toolIcon(mi.Icon))
		it.Tip = shownTip(mi)
		it.Notice = u.buttonNotice(mi)
		it.Checked = u.linesChecked(x, mi.Command)
		ik := key
		ik.item += fmt.Sprintf("/%d", j)
		if mi.Menu != nil {
			b.subItem(it, func(sb *menuBuilder) { u.toolMenuItems(sb, x, ik, mi.Menu) })
			continue
		}
		u.linesItem(b, it, x, ik, mi.Command)
	}
	b.trimSep()
}

// toolMenuItem returns a menu item showing label (no mnemonic) and icon
// (nil: none).
func toolMenuItem(label string, icon widget.ToolIcon) widget.MenuItem {
	it := widget.MenuItem{Label: label}
	if icon != nil {
		it.Image = func(px int) widget.Icon { return icon(px, false) }
	}
	return it
}
