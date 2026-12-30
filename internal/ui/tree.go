package ui

import (
	"image"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/icons"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// Default and minimum width of the folder tree.
const (
	treeDefaultWidth = 220
	treeMinWidth     = 120
)

// treeState is the folder tree on the left of the window.
type treeState struct {
	model    *app.Tree
	view     *widget.Tree
	split    widget.Splitter
	show     bool
	focused  bool
	focusReq bool      // focus the tree in the next frame
	clicked  *app.Node // clicked row waiting for TreeOpened
	revealed string    // the lister location the tree last followed
	synced   bool      // revealed is valid
	header   widget.IconBar

	renaming    *app.Node // node the rename editor was opened for
	showRename  bool      // bring the row of the editor into view
	scrollLater bool      // scroll to the cursor once renaming ended

	top int // height of the header: the rows start below it

	typed   string // type-ahead prefix
	typedAt time.Time

	// The standard folders, asked for once at the start (before the first
	// frame): the shell may be slow to answer.
	known []platform.KnownFolder
}

// knownFolders asks the shell for the standard folders; a variable for
// tests.
var knownFolders = platform.KnownFolders

// initTree (re)creates the tree from the settings and the favorites.
func (u *Window) initTree() {
	t := &u.tree
	var servers []string
	if t.model != nil {
		servers = t.model.RecentServers
		t.model.Close()
	}
	if t.known == nil {
		t.known = knownFolders()
		if hasRecycleBin {
			t.known = append(t.known, platform.KnownFolder{Name: app.RecycleBinLabel, Path: app.RecycleBin})
		}
	}
	t.model = app.NewTree(local.FS{}, u.invalidate, u.settings.Tree, t.known)
	t.model.SetRecentServers(servers)
	t.model.SetFavorites(u.favorites.Items)
	u.favorites.OnChange = func() {
		u.takePendingFavorites()
		u.tree.model.SetFavorites(u.favorites.Items)
		if p := &u.favPanel; p.show { // a change from the tree or ★
			p.setRows(p.loadRows())
		}
	}
	u.favorites.OnSaveError = func(err error) {
		u.post(func() { u.showError(i18n.T("Favorites"), notSaved(app.FavoritesFile, err)) })
	}
	u.favorites.OnMove = func(i int, from, to string) {
		u.tree.model.MoveFavorite(i, to)
		if p := &u.iconPanel; p.target == from { // the same favorite: Undo stays
			p.target = to
		}
	}
	if t.view == nil {
		t.view = widget.NewTree()
		t.view.Wake = u.wakeAfter
		t.split = widget.Splitter{Bar: 4, MinSize: treeMinWidth, Size: treeDefaultWidth}
		t.show = true
	}
	t.synced = false
}

// updateTree applies background results and follows the active lister.
func (u *Window) updateTree() {
	t := &u.tree
	t.model.Update()
	if !t.show {
		return
	}
	l := u.lister()
	if !t.synced || l.Path != t.revealed {
		t.revealed, t.synced = l.Path, true
		t.model.Reveal(l.Path)
	}
}

// startRename opens the rename editor on node n with text; hint is why an
// earlier name was rejected, "" if none.
func (t *treeState) startRename(n *app.Node, text, hint string) {
	t.renaming, t.showRename = n, true
	t.view.ResumeRename(indexOfNode(t.model, n), text, hint)
}

// followTreeRename keeps the rename editor of the tree on its node when rows
// appear or vanish above it, as followRename does in the list. It closes the
// editor when the node is gone; the tree then takes the focus over.
func (u *Window) followTreeRename(gtx layout.Context) {
	t := &u.tree
	if !t.view.Renaming() {
		t.renaming = nil
		return
	}
	i := indexOfNode(t.model, t.renaming)
	if i == t.view.RenameRow() {
		return
	}
	if i < 0 {
		t.renaming = nil
		if t.view.RenameFocused(gtx) {
			t.focusReq = true
		}
	}
	t.view.MoveRename(i)
	t.showRename = true
}

// scrollTree brings the row into view that the tree asks for: the one of
// the rename editor first, which would lose the focus off screen. What the
// model asks for meanwhile waits until renaming ends.
func (t *treeState) scrollTree() {
	m := t.model
	if t.view.Renaming() {
		if m.ScrollTo >= 0 {
			m.ScrollTo, t.scrollLater = -1, true
		}
		if t.showRename {
			t.view.EnsureVisible(t.view.RenameRow())
		}
		t.showRename = false
		return
	}
	if t.scrollLater {
		t.scrollLater, m.ScrollTo = false, m.Cursor
	}
	if m.ScrollTo >= 0 {
		t.view.EnsureVisible(m.ScrollTo)
		m.ScrollTo = -1
	}
}

// treeVisible reports whether the tree is drawn: shown and not in place of
// the panel "Settings", which hides it while open.
func (u *Window) treeVisible() bool { return u.tree.show && !u.setPanel.show }

// setTreeShown shows or hides the tree; while the panel "Settings" is open
// (the tree is away) it does nothing.
func (u *Window) setTreeShown(on bool) {
	if u.setPanel.show {
		return
	}
	u.tree.show = on
	u.tree.synced = false
	if !on && u.tree.focused {
		u.focusList = true
	}
}

// focusTree gives the tree the keyboard focus (shown if hidden). The focus
// moves in the next frame, after a closing menu would give it to the list.
func (u *Window) focusTree(gtx layout.Context) {
	if u.setPanel.show { // the tree is away
		return
	}
	if !u.tree.show {
		u.setTreeShown(true)
	}
	u.tree.focusReq = true
	gtx.Execute(op.InvalidateCmd{})
}

// treeFocus executes a focus request of focusTree.
func (u *Window) treeFocus(gtx layout.Context) {
	if u.tree.focusReq {
		u.tree.focusReq = false
		u.focusList = false
		gtx.Execute(key.FocusCmd{Tag: u.tree.view.Tag()})
		gtx.Execute(op.InvalidateCmd{})
	}
}

// toggleFavorite adds path to the favorites or removes it.
func (u *Window) toggleFavorite(path string) {
	if i := u.favorites.Index(path); i >= 0 {
		u.favorites.Remove(i)
	} else {
		u.favorites.Add(path)
	}
}

// treeRows describes the tree for the widget.
func (u *Window) treeRows() widget.TreeRows {
	m := u.tree.model
	return widget.TreeRows{
		N:       m.Len(),
		Cursor:  m.Cursor,
		Focused: u.tree.focused,
		NoTips:  u.navTipsBlocked(),
		Row: func(i int) widget.TreeRow {
			n := m.Node(i)
			dim := n.Err != "" || n.Kind != app.NodeGroup && u.jobMarks.dimmed(n.Path) // copied or moved right now
			r := widget.TreeRow{Label: n.Label, Depth: n.Depth, Bold: n.Kind == app.NodeGroup, Dim: dim}
			switch {
			case n.Expanded && n.Expandable():
				r.Expander = widget.Expanded
			case n.Expandable():
				r.Expander = widget.Collapsed
			}
			r.MarkBlanks = n.Kind != app.NodeGroup && n.Kind != app.NodeDrive && u.settings.Lister.MarksBlanks()
			r.Current = n.Navigable() && app.SamePath(n.Path, m.Current)
			r.Icon = u.nodeIcon(n)
			return r
		},
	}
}

// groupIcons are the theme's icons of the group headers.
var groupIcons = map[string]string{
	app.GroupFavorites: uiicons.TreeGroupFavorites,
	app.GroupKnown:     uiicons.TreeGroupKnown,
	app.GroupThisPC:    uiicons.TreeGroupThisPC,
	app.GroupNetwork:   uiicons.TreeGroupNetwork,
}

// nodeIcon returns the icon of a tree node: the OS icon of its item, or the
// theme's icon for group headers (nil if the theme has none).
func (u *Window) nodeIcon(n *app.Node) widget.IconFunc {
	var k icons.Key
	switch n.Kind {
	case app.NodeGroup:
		id, ok := groupIcons[n.Group]
		if !ok {
			return nil
		}
		return func(px int) widget.Icon {
			op, ok := u.th.Icons.Icon(id, px, u.th.Fg)
			return widget.Icon{Op: op, Ok: ok}
		}
	case app.NodeDir:
		k = icons.FolderKey(n.Path, n.Attr, n.Mod)
	case app.NodeFavorite:
		f := u.favoriteIcon(n.Path, n.Icon, n.Err != "" || u.cut.has(n.Path) || u.jobMarks.dimmed(n.Path))
		return func(px int) widget.Icon { return u.jobBadge(f(px), n.Path, px) }
	default: // known folders, drives, servers, shares
		k = itemKey(n.Path)
	}
	// A server or share found disconnected keeps its icon, faded.
	faded := n.Err != "" || u.cut.has(n.Path) || u.jobMarks.dimmed(n.Path) ||
		platform.RemoteDisconnected(n.Path) // memory only
	return func(px int) widget.Icon {
		var op paint.ImageOp
		var ok bool
		if n.Path == app.RecycleBin {
			op, ok = u.binIcon(px) // full or empty
		} else {
			op, ok = u.icons.Icon(k, px)
		}
		return u.jobBadge(widget.Icon{Op: op, Ok: ok, Faded: faded}, n.Path, px)
	}
}

// folderMenuIcon returns the OS icon for key, for the check column of a menu.
func (u *Window) folderMenuIcon(k icons.Key) widget.IconFunc {
	return func(px int) widget.Icon {
		op, ok := u.icons.Icon(k, px)
		return widget.Icon{Op: op, Ok: ok}
	}
}

// treeEvents handles clicks and keys of the tree.
func (u *Window) treeEvents(gtx layout.Context) {
	t := &u.tree
	m := t.model
	// A click waits for a second one only if a double click does something.
	t.view.DelayClick = func(mods key.Modifiers) bool {
		return mouseLine(u.keys.mouse, "TreeFolder", "DoubleClick", mods) != ""
	}
	for _, ev := range t.view.Update(gtx, u.treeRows()) {
		if ev.Index >= m.Len() {
			continue
		}
		if ev.Kind == widget.TreeToggled {
			t.clicked = nil
		}
		var n *app.Node
		if ev.Index >= 0 {
			n = m.Node(ev.Index)
		}
		switch ev.Kind {
		case widget.TreeClicked:
			m.SetCursor(ev.Index)
			t.clicked = n // opened by TreeOpened unless a double click follows
		case widget.TreeOpened:
			if t.clicked != nil {
				u.mouseRun(gtx, u.treeTarget(t.clicked), "TreeFolder", "Click", ev.Mods)
				t.clicked = nil
			}
		case widget.TreeToggled:
			m.SetCursor(ev.Index)
			if ev.Double {
				u.mouseRun(gtx, u.treeTarget(n), "TreeFolder", "DoubleClick", ev.Mods)
			} else {
				u.runReported(gtx, u.treeTarget(n), "Tree TOGGLE") // the expander
			}
		case widget.TreeMiddle:
			u.treeClick(gtx, n, "MiddleClick", ev.Mods)
		case widget.TreeExtra:
			u.treeClick(gtx, n, extraClick(ev.Button), ev.Mods)
		case widget.TreeMenu:
			if n != nil {
				m.SetCursor(ev.Index)
			}
			u.treeClick(gtx, n, "RightClick", ev.Mods) // by default the node's menu
		case widget.TreeDragged:
			u.treeDrag(n, ev.Secondary)
		case widget.TreeRenamed:
			n = t.renaming // rows may have moved since the editor was opened
			if n == nil {
				continue
			}
			switch n.Kind {
			case app.NodeFavorite:
				u.favorites.Rename(n.Index, strings.TrimSpace(ev.Text))
			case app.NodeDir:
				u.treeRenameFolder(n, ev.Text)
			}
		}
	}
	u.treeKeys(gtx)
}

// treeRenameFolder renames the folder of node n to text, as the list
// renames an entry: a name that cannot be used brings the editor back with
// the reason; a rename that fails in the job does so too (renameAgain).
func (u *Window) treeRenameFolder(n *app.Node, text string) {
	old := filepath.Base(n.Path)
	text = cutLineBreak(text)
	switch {
	case text == old:
		return
	case job.BlankName(text):
		u.tree.startRename(n, old, i18n.T("The name must not be empty"))
		return
	}
	if err := job.ValidName(text); err != nil {
		u.tree.startRename(n, text, i18n.ErrText(err))
		return
	}
	u.addJob(job.Spec{Kind: job.Rename, Sources: []string{n.Path}, Names: []string{text}},
		jobFollow{treeFrom: n.Path, renameTo: text})
}

// treeRenameAgain opens the tree's editor again after a failed rename of
// the folder f.treeFrom, with the rejected name and the error below it; false
// if that is not possible (folder gone from the tree, another rename open).
func (u *Window) treeRenameAgain(f jobFollow, e job.Error) bool {
	m, v := u.tree.model, u.tree.view
	if v.Renaming() {
		return false
	}
	for i := range m.Len() {
		if n := m.Node(i); n.Kind == app.NodeDir && app.SamePath(n.Path, f.treeFrom) {
			u.tree.startRename(n, f.renameTo, i18n.ErrText(e.Reason()))
			return true
		}
	}
	return false
}

// treeClick runs the binding of click on tree node n, or on the free
// area of the tree if n is nil.
func (u *Window) treeClick(gtx layout.Context, n *app.Node, click string, mods key.Modifiers) {
	if n == nil {
		x := u.treeTarget(nil)
		x.free = true
		u.mouseRun(gtx, x, "TreeBackground", click, mods)
		return
	}
	u.mouseRun(gtx, u.treeTarget(n), "TreeFolder", click, mods)
}

// treeDrag drags the folder of node n out of the window: folders,
// favorites and known folders fully, drives, servers and shares only as
// links (see dragEffects); groups and missing favorites not at all.
func (u *Window) treeDrag(n *app.Node, right bool) {
	if n == nil || n.Kind == app.NodeFavorite && n.Err != "" {
		return
	}
	switch n.Kind {
	case app.NodeDir, app.NodeFavorite, app.NodeKnown, app.NodeDrive, app.NodeServer, app.NodeShare:
		u.dragPath(n.Path, right)
	}
}

// treeOpen opens the location of n in the active lister; a group header
// without a location toggles instead.
func (u *Window) treeOpen(n *app.Node) {
	if !n.Navigable() {
		u.tree.model.Toggle(n)
		return
	}
	if u.tabAsking(u.lister()) {
		return // the tab waits for the answer to a question (U3b)
	}
	u.lister().Navigate(n.Path)
}

func (u *Window) treeKeys(gtx layout.Context) {
	t := &u.tree
	m := t.model
	tag := t.view.Tag()
	// The keys run commands on the cursor node (u.keys.tree); typing
	// jumps here.
	filters := append([]event.Filter{key.FocusFilter{Target: tag}}, bindingFilters(tag, u.keys.tree)...)
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			t.focused = e.Focus
		case key.EditEvent:
			u.treeTypeAhead(gtx.Now, printable(e.Text))
		case key.Event:
			if e.State != key.Press {
				continue
			}
			if e.Name == key.NameEscape && u.cancelBarDrag() {
				continue
			}
			if line, ok := lookupBinding(u.keys.tree, e); ok {
				u.runReported(gtx, u.treeTarget(m.CursorNode()), line)
			}
		}
	}
}

// treeTypeAhead moves the cursor to the next row starting with the typed
// text; typing within a second extends the prefix.
func (u *Window) treeTypeAhead(now time.Time, s string) {
	t := &u.tree
	if s == "" {
		return
	}
	if now.Sub(t.typedAt) > time.Second {
		t.typed = ""
	}
	t.typedAt = now
	t.typed += strings.ToLower(s)
	m := t.model
	start := m.Cursor
	if len(t.typed) == len(s) {
		start++ // a new search starts after the cursor
	}
	for k := range m.Len() {
		i := (start + k) % m.Len()
		if strings.HasPrefix(strings.ToLower(m.Node(i).Label), t.typed) {
			m.SetCursor(i)
			return
		}
	}
}

// treeMenuPos is the window position for a keyboard-opened tree menu.
func (u *Window) treeMenuPos(gtx layout.Context) image.Point {
	y, ok := u.treeRowTop(u.tree.model.Cursor)
	if !ok {
		y = u.treeRowsTop()
	}
	return image.Pt(gtx.Dp(40), y+gtx.Dp(u.th.RowHeight))
}

// treeMenu opens the context menu of tree node n (nil: free area).
func (u *Window) treeMenu(n *app.Node, pos image.Point, extended bool) {
	x := u.treeTarget(n)
	var b menuBuilder
	if n == nil {
		u.treeViewItems(&b, x)
		u.openMenu(&b, pos)
		return
	}
	if n.Navigable() {
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Open"), Icon: uiicons.MenuOpen, Default: true}, x, "Tree OPEN")
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Open in new tab"), Icon: uiicons.MenuOpenTab}, x, "Tree OPEN NEWTAB")
		if u.ws.Both() {
			u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Open in other lister"), Icon: uiicons.MenuOpenOther}, x, "Tree OPEN OTHER")
		}
	}
	if n.Expandable() {
		label, icon := i18n.T("Expand"), uiicons.MenuExpand
		if n.Expanded {
			label, icon = i18n.T("Collapse"), uiicons.MenuCollapse
		}
		u.cmdItem(&b, widget.MenuItem{Label: label, Icon: icon}, x, "Tree TOGGLE")
	}
	b.sep()
	u.treeClipboardItems(&b, x)
	if n.Kind == app.NodeFavorite {
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Rename"), Icon: uiicons.MenuRename}, x, "Tree RENAME")
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Change icon…"), Icon: uiicons.MenuFavoriteIcon}, x, "Favorite ICON")
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Move up"), Icon: uiicons.MenuMoveUp}, x, "Favorite MOVE=up")
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Move down"), Icon: uiicons.MenuMoveDown}, x, "Favorite MOVE=down")
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Remove from favorites"), Icon: uiicons.MenuFavoriteRemove}, x, "Tree DELETE")
	} else if n.Navigable() && !app.IsVirtual(n.Path) {
		if n.Kind == app.NodeDir {
			u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Rename"), Icon: uiicons.MenuRename}, x, "Tree RENAME")
			u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Delete"), Icon: uiicons.MenuDelete}, x, "Tree DELETE")
			u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Delete permanently"), Icon: uiicons.MenuDeletePermanent}, x, "Tree DELETE PERMANENT")
		}
		if u.favorites.Index(n.Path) >= 0 {
			u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Remove from favorites"), Icon: uiicons.MenuFavoriteRemove}, x, "Favorite TOGGLE")
		} else {
			u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Add to favorites"), Icon: uiicons.MenuFavoriteAdd}, x, "Favorite TOGGLE")
		}
	}
	if forgettableServer(u.tree.model, n) {
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Remove from list"), Icon: uiicons.MenuFavoriteRemove}, x, "Tree DELETE")
	}
	if n.Kind == app.NodeGroup && n.Group == app.GroupNetwork && len(u.tree.model.RecentServers) > 0 {
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Clear recent servers"), Icon: uiicons.MenuRemove}, x, "Tree CLEARSERVERS")
	}
	if n.Kind != app.NodeGroup && !app.IsVirtual(n.Path) || n.Group == app.GroupThisPC {
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Refresh"), Icon: uiicons.MenuRefresh}, x, "Tree REFRESH")
	}
	if n.Path == app.RecycleBin {
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Empty recycle bin"), Icon: uiicons.MenuEmptyBin}, x, "Delete RECYCLEBIN")
	}
	b.sep()
	u.treeViewItems(&b, x)
	// The own entries of a real folder: it counts as a folder of the list.
	if treeFolder(n) {
		u.addOwnEntries(&b, x, []ctxItem{{filepath.Base(n.Path), true}})
	}
	menu := u.openMenu(&b, pos)
	// Shell entries for real folders and This PC (not for other groups,
	// servers or virtual folders).
	switch {
	case menu == nil:
	case n.Kind == app.NodeGroup && n.Group == app.GroupThisPC:
		u.addShellMenu(menu, u.lister(), []string{app.ThisPC}, true, extended, pos)
	case n.Kind != app.NodeGroup && n.Kind != app.NodeServer && !app.IsVirtual(n.Path):
		u.addShellMenu(menu, u.lister(), []string{n.Path}, true, extended, pos)
	}
}

func indexOfNode(m *app.Tree, n *app.Node) int {
	for i := range m.Len() {
		if m.Node(i) == n {
			return i
		}
	}
	return -1
}

// layoutTree draws the tree.
func (u *Window) layoutTree(gtx layout.Context) layout.Dimensions {
	t := &u.tree
	t.header.Wake = u.wakeAfter
	// The buttons run the commands of the tree's view items.
	if i := t.header.Layout(gtx, u.th, i18n.T("Folders"), u.treeHeaderItems()); i >= 0 && i < len(treeHeaderLines) {
		u.runReported(gtx, u.treeTarget(nil), treeHeaderLines[i])
	}
	t.top = t.header.Height(gtx, u.th)

	t.scrollTree()
	st := op.Offset(image.Pt(0, t.top)).Push(gtx.Ops)
	vgtx := gtx
	vgtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-t.top, 0)
	vgtx.Constraints.Min.Y = min(vgtx.Constraints.Min.Y, vgtx.Constraints.Max.Y)
	d := t.view.Layout(vgtx, u.th, u.treeRows())
	st.Pop()
	d.Size.Y += t.top
	return d
}

// treeRowTop returns the top of tree row i in window coordinates (below
// the toolbars and the header); false if the row is not on screen.
func (u *Window) treeRowTop(i int) (int, bool) {
	y, ok := u.tree.view.RowTop(i)
	return u.treeRowsTop() + y, ok
}

// treeRowsTop is where the rows of the tree start in window coordinates:
// below the toolbars and the tree header.
func (u *Window) treeRowsTop() int { return u.barTop + u.tree.top }

// treeCollapseAll collapses all folders of the tree (header, menu).
func (u *Window) treeCollapseAll() { u.tree.model.CollapseAll() }

// setTreeFollow switches whether the tree follows the active lister (header,
// menu, Tree FOLLOW) and saves it as tree.follow in settings.json; if that
// cannot be read, it holds until the end.
func (u *Window) setTreeFollow(on bool) {
	if u.settings.Tree.Follow == on {
		return
	}
	u.settings.Tree.Follow = on
	u.saveSetting("tree.follow", on)
	u.applyTreeFollow()
}

// applyTreeFollow gives the tree the follow switch of the settings.
func (u *Window) applyTreeFollow() {
	u.tree.model.SetFollow(u.settings.Tree.Follow)
	u.tree.synced = false
}

// treeHeaderLines are the commands of the buttons of the tree header, in
// their order: collapse all, follow the lister, hide.
var treeHeaderLines = []string{"Tree COLLAPSEALL", "Tree FOLLOW=toggle", "Set TREE=toggle"}

// treeHeaderItems returns the buttons of the tree header, in the order of
// treeHeaderLines. The tips show the tree's key of the command, as the
// tree's menu does (keymap.json).
func (u *Window) treeHeaderItems() []widget.IconButton {
	items := []widget.IconButton{
		{ID: uiicons.TreeCollapseAll, Sym: "−", Tip: i18n.T("Collapse all")},
		{ID: uiicons.TreeFollow, Sym: "◎", Tip: i18n.T("Follow the lister"), Off: !u.tree.model.Follow},
		{ID: uiicons.TreeHide, Sym: "×", Tip: i18n.T("Hide folder tree")},
	}
	for i := range items {
		if k := shortcutIn(u.keys.tree, treeHeaderLines[i]); k != "" {
			items[i].Tip += " (" + k + ")"
		}
	}
	return items
}

// treeViewItems adds the entries of the tree header to a tree menu.
func (u *Window) treeViewItems(b *menuBuilder, x cmdTarget) {
	u.cmdItem(b, widget.MenuItem{Label: i18n.T("Collapse all"), Icon: uiicons.TreeCollapseAll}, x, treeHeaderLines[0])
	u.cmdItem(b, widget.MenuItem{Label: i18n.T("Follow the lister"), Checked: u.tree.model.Follow}, x, treeHeaderLines[1])
	u.cmdItem(b, widget.MenuItem{Label: i18n.T("Hide folder tree"), Icon: uiicons.MenuTreeHide}, x, treeHeaderLines[2])
}

// drivesChanged reloads the drives in the tree and in listers showing
// This PC (a USB drive was added or removed, a network drive connected).
// The drive icons are asked again: they show whether a drive is connected.
// So are the types of the drives: a letter may mean another one now.
func (u *Window) drivesChanged() {
	u.sizes.ForgetDrives()
	// Also servers and shares: their icons fail to load while the server is
	// off, and the cache keeps that failure.
	u.icons.Forget(func(k icons.Key) bool { return k.IsDrive() || k.IsNetRoot() })
	u.tree.model.RefreshDrives()
	u.tree.model.RefreshFailed()
	for i, p := range u.ws.Panes {
		if l := p.Lister(); u.ws.Visible(i) && l.Path == app.ThisPC && !l.Loading {
			l.Refresh()
		}
	}
}

// itemKey returns the key of the item icon of folder path. A drive root
// found disconnected gets the shell's disconnected drive icon: the shell
// itself keeps showing such a drive as connected.
func itemKey(path string) icons.Key {
	if platform.DriveDisconnected(path) {
		return icons.DisconnectedDrive
	}
	return icons.ItemKey(path, true)
}

// treeClipboardItems adds Cut, Copy, Paste and Copy path for folder nodes
// (not for groups, servers, This PC or missing favorites). Cut is left out
// for drives and known folders.
func (u *Window) treeClipboardItems(b *menuBuilder, x cmdTarget) {
	n := x.node
	if !treeFolder(n) {
		return
	}
	if n.Kind == app.NodeDir || n.Kind == app.NodeFavorite {
		u.cmdItem(b, widget.MenuItem{Label: i18n.T("Cut"), Icon: uiicons.MenuCut}, x, "Clipboard CUT")
	}
	u.cmdItem(b, widget.MenuItem{Label: i18n.T("Copy"), Icon: uiicons.MenuCopy}, x, "Clipboard COPY")
	if canPaste() {
		to := " TO=" + command.Quote(n.Path)
		u.cmdItem(b, widget.MenuItem{Label: i18n.T("Paste into folder"), Icon: uiicons.MenuPaste}, x, "Clipboard PASTE"+to)
		if canPasteLinks() {
			u.cmdItem(b, widget.MenuItem{Label: i18n.T("Paste as shortcut into folder"), Icon: uiicons.MenuPaste}, x, "Clipboard PASTELINK"+to)
		}
	}
	u.cmdItem(b, widget.MenuItem{Label: i18n.T("Copy path"), Icon: uiicons.MenuCopyPath}, x, "Clipboard COPYPATHS")
	b.sep()
}
