package ui

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/icons"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// Width of the icon panel.
const (
	iconPanelDefaultWidth = 320
	iconPanelMinWidth     = 240
	maxRecentIconFiles    = 8
)

// iconFileExts are the files the path field suggests.
var iconFileExts = []string{".ico", ".exe", ".dll", ".icl", ".cpl"}

// systemIconFiles are offered as icon sources if they exist (in System32).
var systemIconFiles = []string{"imageres.dll", "shell32.dll", "ddores.dll", "pifmgr.dll", "moricons.dll", "mmres.dll", "wmploc.dll"}

// existingSystemIconFiles returns the paths of the systemIconFiles that
// exist. It reads the disk: not on the UI goroutine. A variable for tests.
var existingSystemIconFiles = func() []string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		return nil
	}
	var out []string
	for _, f := range systemIconFiles {
		path := filepath.Join(root, "System32", f)
		if _, err := winpath.Stat(path); err == nil {
			out = append(out, path)
		}
	}
	return out
}

// iconFor is what the icon panel chooses an icon for.
type iconFor int

const (
	iconForFavorite iconFor = iota // a favorite, the panel between tree and panes
	iconForToolbar                 // the entry edited in the menu page shown (u.menuPage), the panel at its right
)

// iconPanel chooses the icon of a favorite or of a toolbar entry. It is
// docked between the tree and the panes (favorite) or at the right of the
// panel "Toolbars" (toolbar entry) and not modal: a choice applies at once,
// Undo restores the icon the target had when it became the target. The
// target changes only when another favorite gets the tree cursor or
// another entry is edited.
type iconPanel struct {
	show   bool
	kind   iconFor
	split  dwidget.Splitter // at the left of the panes; its Size is the width (session)
	rsplit dwidget.Splitter // at the right of the panel "Toolbars", as wide as split
	grid   *dwidget.IconGrid
	files  []string // recently used icon files, newest first (session)
	// The existing systemIconFiles, found in the background when the
	// panel opens the first time; until then the source menu omits them.
	system        []string
	systemPending bool // being found or found

	target string  // path of the favorite whose icon is chosen; "" none
	tool   toolRow // the toolbar entry whose icon is chosen, if toolOK
	toolOK bool
	undo   string // its icon when it became the target

	file    string // icon source: "" for the built-in icons, else a file
	count   int    // icons in file; -1 while counting
	problem error  // why file shows no icons; nil if it does
	gen     int    // counting generation; older results are dropped

	closeBtn, sourceBtn, defaultBtn, undoBtn dwidget.Button

	path    dwidget.PathField // the file of the source; Enter makes a typed file the source
	pathSug pathSuggest
	pathGen int    // stat of a typed path; older results are dropped
	shown   string // what the path field shows when not edited
	browse  iconBrowser

	focusReq bool
	drawn    bool            // laid out in this frame (its drop zone counts)
	tag      int             // pointer: a click into the panel focuses the grid
	origin   image.Point     // of the panel in window coordinates
	size     image.Point     // of the panel in the last layout
	combo    image.Rectangle // of the source box in panel coordinates
	field    image.Rectangle // of the path field in panel coordinates
}

func (p *iconPanel) init() {
	p.split = dwidget.Splitter{Bar: 4, MinSize: iconPanelMinWidth, Size: iconPanelDefaultWidth}
	p.rsplit = dwidget.Splitter{Bar: 4, MinSize: iconPanelMinWidth, Size: iconPanelDefaultWidth, SizeSecond: true}
	p.grid = dwidget.NewIconGrid()
	p.browse.init()
	p.setHint()
	p.pathSug = pathSuggest{
		show:   p.path.SetSuggestions,
		active: func() bool { return p.show && p.path.Focused() },
		exts:   iconFileExts,
	}
}

// setHint sets the hint of the path field.
func (p *iconPanel) setHint() { p.path.Hint = i18n.T("Path to .ico, .exe, .dll…") }

// favoriteIcon returns the icon of a favorite at path with the chosen icon
// (Favorite.Icon): a built-in icon in the text color or an icon of a file,
// else (none chosen, or it cannot be drawn) the folder's own icon.
func (u *Window) favoriteIcon(path, icon string, faded bool) dwidget.IconFunc {
	folder := icons.ItemKey(path, true)
	name, named := strings.CutPrefix(icon, app.IconTabler)
	file, index, inFile := app.ParseFileIcon(icon)
	return func(px int) dwidget.Icon {
		switch {
		case named:
			if op, ok := u.th.Icons.Named(name, px, u.th.Fg); ok {
				return dwidget.Icon{Op: op, Ok: true, Faded: faded}
			}
		case inFile:
			if op, ok := u.icons.Icon(icons.FileIconKey(file, index), px); ok {
				return dwidget.Icon{Op: op, Ok: true, Faded: faded}
			}
		}
		op, ok := u.icons.Icon(folder, px)
		return dwidget.Icon{Op: op, Ok: ok, Faded: faded}
	}
}

// openIconPanel shows the icon panel for the favorite at path: the tree
// cursor moves to it, the panel gets the focus.
func (u *Window) openIconPanel(path string) {
	p := &u.iconPanel
	if p.kind != iconForFavorite {
		p.kind, p.target = iconForFavorite, "" // a new target, with its Undo
	}
	u.showIconPanel()
	m := u.tree.model
	if g := m.Group(app.GroupFavorites); g != nil {
		m.Expand(g)
		for _, n := range g.Children {
			if app.SamePath(n.Path, path) {
				if i := indexOfNode(m, n); i >= 0 {
					m.SetCursor(i)
				}
			}
		}
	}
	u.updateIconPanel()
}

// openToolIconPanel shows the icon panel at the right of the panel
// "Toolbars" for the entry being edited, with the focus.
func (u *Window) openToolIconPanel() {
	p := &u.iconPanel
	if p.kind != iconForToolbar || !p.show {
		p.kind, p.toolOK, p.target = iconForToolbar, false, ""
	}
	u.hideToolCmds() // it takes the place of the command list
	u.showIconPanel()
	u.updateIconPanel()
}

// showIconPanel shows the panel with the focus; the system's icon files
// are found in the background the first time.
func (u *Window) showIconPanel() {
	p := &u.iconPanel
	p.show = true
	if !p.systemPending {
		p.systemPending = true
		go func() {
			fs := existingSystemIconFiles()
			u.post(func() { p.system = fs })
		}()
	}
	p.focusReq = true
	u.invalidate()
}

// closeIconPanel hides the panel; the focus goes back (iconPanelLeave).
func (u *Window) closeIconPanel(gtx layout.Context) {
	p := &u.iconPanel
	p.show = false
	p.target, p.toolOK = "", false
	p.browse.open = false
	u.iconPanelLeave(gtx)
}

// iconPanelLeave gives the focus back to where the panel's target is: the
// tree for a favorite; for a toolbar entry the field being edited, else the
// table of the panel "Toolbars". The panel stays.
func (u *Window) iconPanelLeave(gtx layout.Context) {
	if mp := u.menuPage; u.iconPanel.kind == iconForToolbar && mp != nil {
		mp.focusReq = true // the field being edited, else the table
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	u.focusTree(gtx)
}

// iconTarget returns the index of the panel's favorite, or -1 (also for a
// toolbar entry).
func (u *Window) iconTarget() int {
	if u.iconPanel.kind != iconForFavorite || u.iconPanel.target == "" {
		return -1
	}
	return u.favorites.Index(u.iconPanel.target)
}

// iconTargetName returns the name of the panel's target; false without
// one: no favorite, or no entry with an icon being edited.
func (u *Window) iconTargetName() (string, bool) {
	p := &u.iconPanel
	if p.kind == iconForFavorite {
		if i := u.iconTarget(); i >= 0 {
			return u.favorites.Items[i].Name, true
		}
		return "", false
	}
	if !u.toolIconTargeted() {
		return "", false
	}
	r, _ := u.menuPage.editRow()
	return r.label(), true
}

// toolIconTargeted reports whether the entry being edited in the menu page
// shown has an icon and is the panel's target.
func (u *Window) toolIconTargeted() bool {
	p, tp := &u.iconPanel, u.menuPage
	return p.kind == iconForToolbar && p.toolOK && tp != nil && tp.show && tp.edit.on &&
		tp.edit.iconField() >= 0 && p.tool.samePlace(tp.edit.row)
}

// toolIconPending reports whether field Icon of the targeted entry holds a
// text not applied (a choice rejected with its reason): Undo restores it.
func (u *Window) toolIconPending() bool {
	if !u.toolIconTargeted() {
		return false
	}
	ed := &u.menuPage.edit
	f := ed.fields[ed.iconField()]
	return f.editor.Text() != f.orig
}

// updateIconPanel follows the target: for a favorite the tree cursor, for
// a toolbar entry the one being edited (updateToolIconTarget).
func (u *Window) updateIconPanel() {
	p := &u.iconPanel
	if !p.show {
		return
	}
	if p.kind == iconForToolbar {
		u.updateToolIconTarget()
		return
	}
	u.updateFavoriteIconTarget()
}

// updateToolIconTarget makes the entry being edited the target if it has
// an icon, with the source of its icon. Without one (editing ended, a
// toolbar, a separator) the target stays, but cannot be chosen for.
func (u *Window) updateToolIconTarget() {
	mp := u.menuPage
	if mp == nil {
		return
	}
	p, ed := &u.iconPanel, &mp.edit
	if !mp.show || !ed.on || ed.iconField() < 0 || (p.toolOK && p.tool.samePlace(ed.row)) {
		return
	}
	p.tool, p.toolOK = ed.row, true
	p.undo = mp.doc.fieldValue(ed.row, toolFieldIcon)
	u.iconSourceFor(p.undo)
}

// iconSourceFor shows the source of icon: its file, else the built-in
// icons.
func (u *Window) iconSourceFor(icon string) {
	if file, _, ok := app.ParseFileIcon(icon); ok {
		u.setIconSource(file)
	} else {
		u.setIconSource("")
	}
}

// updateFavoriteIconTarget follows the tree cursor: a favorite under it
// becomes the target, with the source of its icon. Anything else under the
// cursor (the tree follows the lister) keeps the target.
func (u *Window) updateFavoriteIconTarget() {
	p := &u.iconPanel
	n := u.tree.model.CursorNode()
	if n == nil || n.Kind != app.NodeFavorite || n.Path == p.target {
		return
	}
	target := n.Path
	p.target = target
	if i := u.iconTarget(); i >= 0 {
		p.undo = u.favorites.Items[i].Icon
		u.iconSourceFor(p.undo)
	}
}

// currentIcon is the icon of the target as applied, "" without one.
func (u *Window) currentIcon() string {
	if u.iconPanel.kind == iconForToolbar {
		if u.toolIconTargeted() {
			return u.menuPage.doc.fieldValue(u.iconPanel.tool, toolFieldIcon)
		}
		return ""
	}
	if i := u.iconTarget(); i >= 0 {
		return u.favorites.Items[i].Icon
	}
	return ""
}

// setIconSource shows the built-in icons ("") or the icons of file; a file
// is counted in the background.
func (u *Window) setIconSource(file string) {
	p := &u.iconPanel
	p.file, p.problem = file, nil
	p.gen++
	p.pathGen++
	p.showPath(file)
	if file == "" {
		p.count = len(uiicons.FavoriteIcons)
		p.grid.Reset(p.count, u.iconIndex(u.currentIcon()))
		return
	}
	p.count = -1
	p.grid.Reset(0, -1)
	gen := p.gen
	go func() {
		n := 0
		var problem error
		if _, err := winpath.Stat(file); err != nil {
			problem = i18n.Errorf("File not found: %s", file)
		} else if n, err = platform.IconCount(file); err != nil {
			problem = i18n.Errorf("Cannot %v.", err)
		} else if n == 0 {
			problem = i18n.Errorf("No icons in %s.", filepath.Base(file))
		}
		u.post(func() {
			if gen != p.gen {
				return
			}
			p.count, p.problem = n, problem
			p.grid.Reset(n, u.iconIndex(u.currentIcon()))
		})
	}()
}

// showPath shows s in the path field, also after editing ends.
func (p *iconPanel) showPath(s string) {
	p.shown = s
	p.path.SetText(s)
}

// iconIndex is the position of icon in the current source, or -1.
func (u *Window) iconIndex(icon string) int {
	p := &u.iconPanel
	if p.file == "" {
		name, ok := strings.CutPrefix(icon, app.IconTabler)
		if !ok {
			return -1
		}
		return slices.Index(uiicons.FavoriteIcons, name)
	}
	if file, index, ok := app.ParseFileIcon(icon); ok && app.SamePath(file, p.file) {
		return index
	}
	return -1
}

// iconAt is icon i of the current source as stored in Favorite.Icon.
func (u *Window) iconAt(i int) string {
	if p := &u.iconPanel; p.file != "" {
		return app.FileIcon(p.file, i)
	}
	return app.IconTabler + uiicons.FavoriteIcons[i]
}

// setTargetIcon sets the icon of the target: of a favorite, or of the
// toolbar entry being edited (its field Icon, applied at once; a button
// that would be bad keeps the reason below the field).
func (u *Window) setTargetIcon(icon string) {
	if u.iconPanel.kind == iconForToolbar {
		if !u.toolIconTargeted() || !u.setToolIcon(u.menuPage, icon) {
			return
		}
	} else {
		i := u.iconTarget()
		if i < 0 {
			return
		}
		if err := u.favorites.Err; err != nil {
			u.showError(i18n.T("Favorites"), i18n.Tf("%s cannot be read, so the icon is not changed:\n%v", app.FavoritesFile, err))
			return
		}
		u.favorites.SetIcon(i, icon)
	}
	if file, _, ok := app.ParseFileIcon(icon); ok {
		u.iconPanel.files = app.AddRecent(u.iconPanel.files, file, maxRecentIconFiles)
	}
}

// iconSourceMenu offers the built-in icons, the system's icon files and the
// recently used ones, below the source box and as wide; the current source
// is checked.
func (u *Window) iconSourceMenu() {
	p := &u.iconPanel
	var b menuBuilder
	b.add(dwidget.MenuItem{Label: i18n.C("icons", "Built-in"), Checked: p.file == ""}, func(layout.Context) { u.setIconSource("") })
	system := p.system // found in the background (openIconPanel)
	add := func(f string) {
		b.add(dwidget.MenuItem{Label: filepath.Base(f), Checked: app.SamePath(f, p.file)},
			func(layout.Context) { u.setIconSource(f) })
	}
	b.sep()
	for _, f := range system {
		add(f)
	}
	if lp := u.listerIconPath(); lp != "" {
		b.sep()
		b.add(dwidget.MenuItem{Label: i18n.Tf("From lister: %s", filepath.Base(lp))},
			func(layout.Context) { u.useIconPath(lp) })
	} else {
		b.sep()
		b.add(dwidget.MenuItem{Label: i18n.T("From lister"), Disabled: true}, func(layout.Context) {})
	}
	b.sep()
	for _, f := range p.files {
		if !slices.ContainsFunc(system, func(s string) bool { return app.SamePath(s, f) }) {
			add(f)
		}
	}
	if m := u.openMenu(&b, p.origin.Add(image.Pt(p.combo.Min.X, p.combo.Max.Y))); m != nil {
		m.Below = true
		m.MinWidth = p.combo.Dx()
	}
}

// iconPanelEvents handles the panel's input; called every frame.
func (u *Window) iconPanelEvents(gtx layout.Context) {
	p := &u.iconPanel
	p.drawn = false // until the layout of this frame
	if p.split.Update(gtx) {
		gtx.Execute(op.InvalidateCmd{})
	}
	if p.rsplit.Update(gtx) {
		p.split.Size = p.rsplit.Size // one width, saved in the session
		gtx.Execute(op.InvalidateCmd{})
	}
	if i, ok := p.grid.Update(gtx); ok {
		u.setTargetIcon(u.iconAt(i))
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: p.grid.Tag(), Name: key.NameEscape},
			pointer.Filter{Target: &p.tag, Kinds: pointer.Press},
		)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.Event:
			if e.State == key.Press {
				u.iconPanelLeave(gtx) // the panel stays
			}
		case pointer.Event:
			// The path field and its suggestions take their own presses.
			pt := image.Pt(int(e.Position.X), int(e.Position.Y))
			inBrowser := p.browse.open && pt.In(p.browse.rect)
			if s, _ := p.path.Suggestions(); !pt.In(p.field) && !inBrowser && len(s) == 0 {
				gtx.Execute(key.FocusCmd{Tag: p.grid.Tag()})
			}
		}
	}
	u.iconBrowseEvents(gtx)
	if p.closeBtn.Clicked(gtx) {
		u.closeIconPanel(gtx)
	}
	if p.sourceBtn.Clicked(gtx) {
		u.openFrom(&p.sourceBtn, u.iconSourceMenu)
	}
	if p.defaultBtn.Clicked(gtx) {
		u.setTargetIcon("")
	}
	if p.undoBtn.Clicked(gtx) {
		u.setTargetIcon(p.undo)
	}
	if p.show && p.focusReq {
		p.focusReq = false
		u.focusList = false
		gtx.Execute(key.FocusCmd{Tag: p.grid.Tag()})
		gtx.Execute(op.InvalidateCmd{})
	}
}

// layoutPanesWithIconPanel lays out the panes with the icon panel at their
// left, if shown. The pane origins move by the panel.
func (u *Window) layoutPanesWithIconPanel(gtx layout.Context) layout.Dimensions {
	p := &u.iconPanel
	p.origin = image.Point{}
	if !p.show || p.kind != iconForFavorite {
		return u.layoutPanes(gtx)
	}
	dims := p.split.Layout(gtx, u.th, u.layoutIconPanel, u.layoutPanes)
	off := image.Pt(p.split.BarPos()+gtx.Dp(p.split.Bar), 0)
	u.paneOrigin[0] = u.paneOrigin[0].Add(off)
	u.paneOrigin[1] = u.paneOrigin[1].Add(off)
	if u.viewerInPanes() { // the viewer among the panes
		u.viewer.origin = u.viewer.origin.Add(off)
	}
	return dims
}

// layoutMenuPageWithIcons lays out menu page mp with the icon panel at its
// right, if shown for an entry; the icon panel's origin moves by the page.
func (u *Window) layoutMenuPageWithIcons(gtx layout.Context, mp *toolPanel) layout.Dimensions {
	p := &u.iconPanel
	p.origin = image.Point{}
	u.toolCmds.origin = image.Point{}
	if u.toolCmds.show {
		return u.layoutMenuPageWithCmds(gtx, mp) // in place of the icon panel
	}
	page := func(gtx layout.Context) layout.Dimensions { return u.layoutMenuPage(gtx, mp) }
	if !p.show || p.kind != iconForToolbar {
		return page(gtx)
	}
	p.rsplit.Size = p.split.Size
	dims := p.rsplit.Layout(gtx, u.th, page, u.layoutIconPanel)
	p.origin = image.Pt(p.rsplit.BarPos()+gtx.Dp(p.rsplit.Bar), 0)
	return dims
}

// layoutIconPanel draws the panel: title, source, grid, name and buttons.
func (u *Window) layoutIconPanel(gtx layout.Context) layout.Dimensions {
	p := &u.iconPanel
	th := u.th
	size := gtx.Constraints.Max
	p.size = size
	p.drawn = true
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &p.tag)
	pass.Pop()
	area.Pop()
	theme.Fill(gtx, th.Bar, size)

	name, ok := u.iconTargetName()
	title, i := i18n.T("Icon"), -1 // i < 0: no target (iconPanelStatus)
	if ok {
		title, i = i18n.Tf("Icon for %s", name), 0
	}
	cur := u.currentIcon()
	p.grid.Sel = u.iconIndex(cur)
	p.grid.Dim = !ok
	p.grid.Message = ""
	switch {
	case p.count < 0:
		p.grid.Message = i18n.T("Loading…")
	case p.problem != nil:
		p.grid.Message = i18n.ErrText(p.problem)
	}
	p.grid.N = max(p.count, 0)
	p.grid.Icon = u.iconPanelIcon

	pad := gtx.Dp(th.Pad)
	rowH := gtx.Dp(th.BarHeight)
	inner := gtx
	inner.Constraints = layout.Exact(image.Pt(max(size.X-2*pad, 0), max(size.Y-2*pad, 0)))
	defer op.Offset(image.Pt(pad, pad)).Push(gtx.Ops).Pop()
	gap := func(dp unit.Dp) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(0, gtx.Dp(dp))}
		})
	}
	row := func(w func(gtx layout.Context) layout.Dimensions) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, rowH))
			w(gtx)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
	}
	layout.Flex{Axis: layout.Vertical}.Layout(inner,
		row(func(gtx layout.Context) layout.Dimensions {
			w := gtx.Constraints.Max.X
			tg := gtx
			tg.Constraints = layout.Exact(image.Pt(max(w-rowH, 0), rowH))
			th.TextWeight(tg, title, text.Start, th.Fg, font.Bold)
			defer op.Offset(image.Pt(w-rowH, 0)).Push(gtx.Ops).Pop()
			bg := gtx
			bg.Constraints = layout.Exact(image.Pt(rowH, rowH))
			return closeButton(bg, th, &p.closeBtn, false)
		}),
		gap(6),
		row(func(gtx layout.Context) layout.Dimensions {
			p.combo = image.Rectangle{Min: image.Pt(pad, pad+rowH+gtx.Dp(6)), Max: image.Pt(pad+gtx.Constraints.Max.X, pad+2*rowH+gtx.Dp(6))}
			return u.layoutSourceBox(gtx)
		}),
		gap(6),
		row(func(gtx layout.Context) layout.Dimensions {
			w := gtx.Constraints.Max.X
			bw := gtx.Dp(36) // "..." button
			fw := max(w-bw-gtx.Dp(6), 0)
			bg := gtx
			bg.Constraints = layout.Exact(image.Pt(bw, rowH))
			st := op.Offset(image.Pt(w-bw, 0)).Push(gtx.Ops)
			panelButton(bg, th, &p.browse.btn, "...", true, text.Middle)
			st.Pop()
			gtx.Constraints = layout.Exact(image.Pt(fw, rowH))
			y := pad + 2*rowH + 2*gtx.Dp(6)
			p.field = image.Rectangle{Min: image.Pt(pad, y), Max: image.Pt(pad+fw, y+rowH)}
			if ev, ok := p.path.Layout(gtx, th); ok {
				u.iconPathEvent(gtx, ev)
			}
			if q, ok := p.path.Query(); ok {
				u.suggest(&p.pathSug, q, u.lister().Visibility())
			} else if !p.path.Focused() && p.pathSug.cache.dir != "" {
				p.pathSug.reset() // list again in the next edit
			}
			theme.Frame(gtx, th.Border, gtx.Constraints.Max, gtx.Dp(1))
			return layout.Dimensions{Size: image.Pt(w, rowH)}
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !p.browse.open {
				return layout.Dimensions{}
			}
			h := u.iconBrowseHeight(gtx)
			y := pad + 3*rowH + 3*gtx.Dp(6)
			p.browse.rect = image.Rectangle{Min: image.Pt(pad, y), Max: image.Pt(pad+gtx.Constraints.Max.X, y+h)}
			defer op.Offset(image.Pt(0, gtx.Dp(6))).Push(gtx.Ops).Pop()
			bg := gtx
			bg.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, h))
			u.layoutIconBrowse(bg)
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h+gtx.Dp(6))}
		}),
		gap(6),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return p.grid.Layout(gtx, th)
		}),
		gap(6),
		row(func(gtx layout.Context) layout.Dimensions {
			th.Text(gtx, u.iconPanelStatus(i), text.Start, th.FgDim)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}),
		gap(6),
		row(func(gtx layout.Context) layout.Dimensions {
			w := gtx.Constraints.Max.X
			bw := (w - gtx.Dp(8)) / 2
			bg := gtx
			bg.Constraints = layout.Exact(image.Pt(bw, rowH))
			panelButton(bg, th, &p.defaultBtn, i18n.C("icon", "Default"), i >= 0 && cur != "", text.Middle)
			defer op.Offset(image.Pt(w-bw, 0)).Push(gtx.Ops).Pop()
			undo := i >= 0 && (cur != p.undo || u.toolIconPending())
			return panelButton(bg, th, &p.undoBtn, i18n.T("Undo"), undo, text.Middle)
		}),
	)
	return layout.Dimensions{Size: size}
}

// iconPathEvent handles the path field: Enter on a file makes it the
// source, on a folder opens it in the browser; Esc gives the focus back
// (iconPanelLeave); leaving the field shows the source (or browsed folder) again.
func (u *Window) iconPathEvent(gtx layout.Context, ev dwidget.PathEvent) {
	p := &u.iconPanel
	switch ev.Kind {
	case dwidget.PathCancel:
		p.path.SetText(p.shown)
		u.iconPanelLeave(gtx)
	case dwidget.PathBlur:
		p.path.SetText(p.shown)
	case dwidget.PathSubmit:
		text := strings.TrimLeft(ev.Text, " \t\r\n") // a name may end with a space
		if text == "" {
			u.setIconSource("")
			return
		}
		path := expandPath(text)
		if ev.File {
			u.setIconSource(path)
			return
		}
		// The field keeps the focus while the path is checked (a clicked
		// suggestion took it).
		p.path.Focus()
		u.useIconPath(path)
	}
}

// useIconPath shows the icons of path: a folder opens in the browser (which
// takes the focus), anything else becomes the source (which reports a
// missing file). Stat may be slow (network), so it runs in the background.
func (u *Window) useIconPath(path string) {
	p := &u.iconPanel
	p.pathGen++
	gen := p.pathGen
	go func() {
		fi, err := winpath.Stat(path)
		u.post(func() {
			if gen != p.pathGen || !p.show {
				return
			}
			if err == nil && fi.IsDir() {
				u.browseIcons(path, "", true)
				return
			}
			u.setIconSource(path)
		})
	}()
}

// listerIconPath is the entry under the cursor of the active lister, or ""
// (none, or This PC).
func (u *Window) listerIconPath() string {
	l := u.lister()
	if app.IsPseudo(l.Path) {
		return ""
	}
	e, ok := u.lister().CursorEntry()
	if !ok || e.Name == ".." {
		return ""
	}
	return l.Join(e.Name)
}

// layoutSourceBox draws the source as a drop-down box: its name, a chevron
// at the right.
func (u *Window) layoutSourceBox(gtx layout.Context) layout.Dimensions {
	p := &u.iconPanel
	th := u.th
	u.markOpen(&p.sourceBtn)
	return p.sourceBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		sz := gtx.Constraints.Max
		hot, pressed := p.sourceBtn.Look(true)
		theme.Fill(gtx, theme.ButtonBg(th, th.Bg, hot, pressed), sz)
		theme.Frame(gtx, th.Border, sz, gtx.Dp(1))
		pad := gtx.Dp(th.Pad)
		px := gtx.Dp(th.UIIcon)
		name := i18n.C("icons", "Built-in")
		if p.file != "" {
			name = filepath.Base(p.file)
		}
		tg := gtx
		tg.Constraints = layout.Exact(image.Pt(max(sz.X-pad-sz.Y, 0), sz.Y))
		st := op.Offset(image.Pt(pad, 0)).Push(gtx.Ops)
		th.Text(tg, name, text.Start, th.Fg)
		st.Pop()
		cg := gtx
		cg.Constraints = layout.Exact(image.Pt(sz.Y, sz.Y))
		st = op.Offset(image.Pt(sz.X-sz.Y, 0)).Push(gtx.Ops)
		if !dwidget.UIIcon(cg, th, uiicons.TreeExpanded, th.FgDim, px) {
			th.Text(cg, "▾", text.Middle, th.FgDim)
		}
		st.Pop()
		return layout.Dimensions{Size: sz}
	})
}

// iconPanelIcon draws icon i of the current source.
func (u *Window) iconPanelIcon(i, px int) dwidget.Icon {
	p := &u.iconPanel
	if p.file == "" {
		op, ok := u.th.Icons.Named(uiicons.FavoriteIcons[i], px, u.th.Fg)
		return dwidget.Icon{Op: op, Ok: ok}
	}
	op, ok := u.icons.Icon(icons.FileIconKey(p.file, i), px)
	return dwidget.Icon{Op: op, Ok: ok}
}

// iconPanelStatus is the line below the grid: what to do without a target,
// else the name of the icon under the cursor or the chosen one. target < 0
// means none.
func (u *Window) iconPanelStatus(target int) string {
	p := &u.iconPanel
	toolbar := p.kind == iconForToolbar
	if target < 0 {
		if toolbar {
			return i18n.T("Edit an entry with an icon (F2).")
		}
		return i18n.T("Select a favorite in the tree.")
	}
	i := p.grid.Sel
	if p.grid.Focused() && p.grid.Cursor >= 0 {
		i = p.grid.Cursor
	}
	switch {
	case i < 0 || i >= p.grid.N:
		switch {
		case u.currentIcon() != "":
		case toolbar:
			return i18n.T("No icon")
		default:
			return i18n.T("Folder icon")
		}
		return ""
	case p.file == "":
		return uiicons.FavoriteIcons[i]
	default:
		return i18n.Tf("%s, icon %d of %d", filepath.Base(p.file), i+1, p.grid.N)
	}
}

// panelButton draws a flat button; a disabled one ignores clicks.
func panelButton(gtx layout.Context, th *theme.Theme, c *dwidget.Button, label string, enabled bool, align text.Alignment) layout.Dimensions {
	sz := gtx.Constraints.Max
	draw := func(gtx layout.Context) layout.Dimensions {
		hot, pressed := c.Look(enabled)
		theme.Fill(gtx, theme.ButtonBg(th, th.Bg, hot, pressed), sz)
		theme.Frame(gtx, th.Border, sz, gtx.Dp(1))
		fg := th.Fg
		if !enabled {
			fg = th.FgDim
		}
		pad := gtx.Dp(th.Pad)
		tg := gtx
		tg.Constraints = layout.Exact(image.Pt(max(sz.X-2*pad, 0), sz.Y))
		st := op.Offset(image.Pt(pad, 0)).Push(gtx.Ops)
		th.Text(tg, label, align, fg)
		st.Pop()
		return layout.Dimensions{Size: sz}
	}
	if !enabled {
		return draw(gtx)
	}
	return c.Layout(gtx, draw)
}
