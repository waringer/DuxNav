package ui

import (
	"fmt"
	"image"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// menuBuilder collects items and their actions; an item's ID indexes acts.
type menuBuilder struct {
	items []widget.MenuItem
	acts  []func(gtx layout.Context)
	pre   int  // the item highlighted at the start, plus one (widget.Menu.Preselect)
	up    bool // open above the anchor (widget.Menu.Up)
	right int  // where it ends without room to the right (widget.Menu.Right)
}

func (b *menuBuilder) add(it widget.MenuItem, act func(gtx layout.Context)) {
	it.ID = len(b.acts)
	b.items = append(b.items, it)
	b.acts = append(b.acts, act)
}

func (b *menuBuilder) sep() {
	if n := len(b.items); n > 0 && !b.items[n-1].Separator {
		b.items = append(b.items, widget.MenuItem{Separator: true, ID: -1})
	}
}

// openMenu shows the built menu at pos (window coordinates).
func (u *Window) openMenu(b *menuBuilder, pos image.Point) *widget.Menu {
	if len(b.items) == 0 {
		return nil
	}
	u.closeShellMenu() // a menu replaced while open
	u.runMenuClosed()
	u.menuGen++
	u.menuActs = b.acts
	m := &widget.Menu{Items: b.items, Preselect: b.pre, Up: b.up, Right: b.right}
	u.menu.Open(m, pos)
	u.menuOpen = true
	return m
}

// menuOpenFrom reports whether the menu opened as u.menuGen = gen is still
// open (gen 0: none), for the button that opened it to stay pressed.
func (u *Window) menuOpenFrom(gen int) bool {
	return gen != 0 && gen == u.menuGen && u.menu.IsOpen()
}

// openFrom runs open, the click of button b, and notes the menu it opened,
// if any, for b to be drawn pressed while it is open (markOpen).
func (u *Window) openFrom(b *widget.Button, open func()) {
	gen := u.menuGen
	open()
	if u.menuGen != gen {
		b.MenuGen = u.menuGen
		u.invalidate() // drawn pressed from the next frame on
	}
}

// markOpen sets b.Open while the menu b opened is open; call it before
// laying b out.
func (u *Window) markOpen(b *widget.Button) { b.Open = u.menuOpenFrom(b.MenuGen) }

// menuUpdate runs the action of a chosen item and gives the focus back to
// the list when the menu closes.
func (u *Window) menuUpdate(gtx layout.Context) {
	if it, ok := u.menu.Update(gtx); ok && it.ID >= 0 && it.ID < len(u.menuActs) {
		u.menuActs[it.ID](gtx)
	}
	// menuOpen is from the previous frame: the menu may also be closed
	// outside of Update.
	if u.menuOpen && !u.menu.IsOpen() {
		u.closeShellMenu() // after the chosen command: the worker keeps the order
		u.menuActs = nil
		u.runMenuClosed()
		u.focusList = true
	}
	u.menuOpen = u.menu.IsOpen()
}

// entryMenu opens the context menu of pane p: for the selected entries if
// row >= 0, else for the folder itself.
// extended (Shift held) adds the extended verbs of the shell menu.
func (u *Window) entryMenu(p paneParts, row int, pos image.Point, extended bool) {
	l := p.l
	var b menuBuilder
	if row < 0 {
		u.folderMenu(&b, p)
		// The own entries are for the folder itself, as for a folder in
		// the list.
		u.addOwnEntries(&b, folderTarget(p), []ctxItem{{filepath.Base(l.Path), true}})
		if m := u.openMenu(&b, pos); m != nil {
			u.addShellMenu(m, l, nil, true, extended, pos)
		}
		return
	}
	names := l.SelectedNames()
	if len(names) == 0 {
		names = []string{l.Entry(row).Name}
	}
	e := *l.Entry(row)
	full := l.Join(e.Name)
	paths := make([]string, len(names))
	for i, n := range names {
		paths[i] = l.Join(n)
	}
	// The commands work on the entries the menu was opened for, even if
	// the cursor or the list changes meanwhile.
	x := cmdTarget{p: p, items: paths, entry: e.Name}
	switch {
	case app.IsSearch(l.Path):
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Open"), Icon: uiicons.MenuOpen, Default: true}, x, "Open")
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Open containing folder"), Icon: uiicons.MenuOpen}, x, "Open CONTAINING")
	case app.IsVirtual(l.Path): // nothing in the recycle bin opens
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Restore"), Icon: uiicons.MenuRestore}, x, "Restore")
		if o := u.ws.Panes[1-p.idx].Lister(); u.ws.Both() && !app.IsPseudo(o.Path) {
			u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Restore to other lister"), Icon: uiicons.MenuMoveOther}, x, "Restore OTHER")
		}
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Delete permanently"), Icon: uiicons.MenuDeletePermanent}, x, "Delete")
	default:
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Open"), Icon: uiicons.MenuOpen, Default: true}, x, "Open")
	}
	if e.IsDir() && (!app.IsVirtual(l.Path) || app.IsSearch(l.Path)) {
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Open in new tab"), Icon: uiicons.MenuOpenTab}, x, "Open NEWTAB")
		if u.ws.Both() {
			u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Open in other lister"), Icon: uiicons.MenuOpenOther}, x, "Open OTHER")
		}
	}
	if len(paths) == 1 {
		u.linkItems(&b, x, l, row)
	}
	b.sep()
	search := app.IsSearch(l.Path)
	if !app.IsPseudo(l.Path) || search { // hits are real files
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Cut"), Icon: uiicons.MenuCut}, x, "Clipboard CUT")
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Copy"), Icon: uiicons.MenuCopy}, x, "Clipboard COPY")
		if e.IsDir() && len(paths) == 1 && canPaste() {
			to := " TO=" + command.Quote(full)
			u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Paste into folder"), Icon: uiicons.MenuPaste}, x, "Clipboard PASTE"+to)
			if canPasteLinks() {
				u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Paste as shortcut into folder"), Icon: uiicons.MenuPaste}, x, "Clipboard PASTELINK"+to)
				u.pasteLinkMenu(&b, x, i18n.T("Paste as link into folder"), to)
			}
		}
		if o := u.ws.Panes[1-p.idx].Lister(); u.ws.Both() && !app.IsPseudo(o.Path) {
			u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Copy to other lister"), Icon: uiicons.MenuCopyOther}, x, "Copy")
			u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Move to other lister"), Icon: uiicons.MenuMoveOther}, x, "Move")
		}
		b.sep()
		if len(paths) == 1 {
			u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Rename"), Icon: uiicons.MenuRename}, x, "Rename")
		}
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Delete"), Icon: uiicons.MenuDelete}, x, "Delete")
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Delete permanently"), Icon: uiicons.MenuDeletePermanent}, x, "Delete PERMANENT")
		b.sep()
	}
	label := i18n.T("Copy path")
	if len(paths) > 1 {
		label = i18n.T("Copy paths")
	}
	u.cmdItem(&b, widget.MenuItem{Label: label, Icon: uiicons.MenuCopyPath}, x, "Clipboard COPYPATHS")
	// The entries the menu is for, from the list (no file system); the
	// patterns see the name, also of a search hit.
	var items []ctxItem
	for i := 0; i < l.Len(); i++ {
		if l.IsSelected(i) {
			items = append(items, ctxItem{l.Entry(i).DisplayName(), l.Entry(i).IsDir()})
		}
	}
	if len(items) == 0 {
		items = []ctxItem{{e.DisplayName(), e.IsDir()}}
	}
	dirs := slices.ContainsFunc(items, func(it ctxItem) bool { return it.dir })
	if dirs && !app.IsPseudo(l.Path) {
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Calculate size"), Icon: uiicons.MenuSize}, x, "Sizes")
	}
	u.addOwnEntries(&b, x, items)
	if m := u.openMenu(&b, pos); m != nil {
		u.addShellMenu(m, l, paths, dirs, extended, pos)
	}
}

// folderTarget is the target of the own entries of the menu of the free
// area of pane p: its folder, as an entry of the menu. Under This PC there
// is none; the list is empty, not nil, so that the selection does not
// count instead.
func folderTarget(p paneParts) cmdTarget {
	items := []string{}
	if !app.IsPseudo(p.l.Path) {
		items = []string{p.l.Path}
	}
	return cmdTarget{p: p, items: items}
}

// folderMenu fills the menu for a click on the free area of a list.
func (u *Window) folderMenu(b *menuBuilder, p paneParts) {
	l, x := p.l, cmdTarget{p: p}
	u.cmdItem(b, widget.MenuItem{Label: i18n.T("Refresh"), Icon: uiicons.MenuRefresh}, x, "Go REFRESH")
	if !app.IsPseudo(l.Path) {
		u.cmdItem(b, widget.MenuItem{Label: i18n.T("Copy path"), Icon: uiicons.MenuCopyPath}, x, "Clipboard COPYPATHS {source}")
		b.sep()
		u.cmdItem(b, widget.MenuItem{Label: i18n.T("Paste"), Icon: uiicons.MenuPaste}, x, "Clipboard PASTE")
		u.cmdItem(b, widget.MenuItem{Label: i18n.T("Paste as shortcut"), Icon: uiicons.MenuPaste}, x, "Clipboard PASTELINK")
		u.pasteLinkMenu(b, x, i18n.T("Paste as link"), "")
		u.cmdItem(b, widget.MenuItem{Label: i18n.T("New folders…"), Icon: uiicons.MenuNewFolder}, x, "CreateFolder")
	}
	if l.Path == app.RecycleBin {
		u.cmdItem(b, widget.MenuItem{Label: i18n.T("Empty recycle bin"), Icon: uiicons.MenuEmptyBin}, x, "Delete RECYCLEBIN")
	}
	b.sep()
	u.cmdItem(b, widget.MenuItem{Label: i18n.T("Select all"), Icon: uiicons.MenuSelectAll}, x, "Select ALL")
	u.tabSettings(b, x)
}

// tabSettings adds the switches kept per tab (folder and tab menu); x is
// the pane with the tab they work on.
func (u *Window) tabSettings(b *menuBuilder, x cmdTarget) {
	l := x.p.l
	b.sub(i18n.T("View"), uiicons.MenuView, func(sb *menuBuilder) { u.viewMenu(sb, x) })
	b.sub(i18n.T("Sort by"), uiicons.MenuSort, func(sb *menuBuilder) { u.sortMenu(sb, x) })
	b.sub(i18n.T("Group by"), uiicons.MenuGroupBy, func(sb *menuBuilder) { u.groupMenu(sb, x) })
	u.presetsMenu(b, x)
	u.cmdItem(b, widget.MenuItem{Label: i18n.T("Show hidden files"), Checked: l.ShowHidden}, x, "Set HIDDEN=toggle")
	u.cmdItem(b, widget.MenuItem{Label: i18n.T("Show system files"), Checked: l.ShowSystem}, x, "Set SYSTEM=toggle")
	b.sub(i18n.T("Filter"), uiicons.MenuFilter, func(sb *menuBuilder) {
		u.cmdItem(sb, widget.MenuItem{Label: i18n.T("Edit filter…"), Icon: uiicons.MenuFilter}, x, "Filter PANEL")
		sb.sep()
		u.filterPresetItems(sb, x, false)
		if !l.AdvFilter().Empty() || l.Filter != "" { // Filter CLEAR clears both
			sb.sep()
			u.cmdItem(sb, widget.MenuItem{Label: i18n.T("Clear filter"), Icon: uiicons.MenuFilterClear}, x, "Filter CLEAR")
		}
		sb.trimSep()
	})
	// Like Ctrl+F: also at This PC, where the panel searches its From.
	u.cmdItem(b, widget.MenuItem{Label: i18n.T("Search…"), Icon: uiicons.MenuSearch}, x, "Search PANEL")
	if !app.IsPseudo(l.Path) {
		label := i18n.T("Folder sizes")
		if l.Sizes.AutoRefused(l.Path) {
			label = i18n.T("Folder sizes (local drives only)") // greyed out: Set FOLDERSIZES is not available
		}
		u.cmdItem(b, widget.MenuItem{Label: label, Checked: l.FolderSizes}, x, "Set FOLDERSIZES=toggle")
	}
}

// tabMenu opens the context menu of tab t of pane i (t < 0: free area).
func (u *Window) tabMenu(i, t int, pos image.Point) {
	pane := u.ws.Panes[i]
	var b menuBuilder
	if t < 0 {
		// The free area of the tab bar: the current tab of the lister.
		x := cmdTarget{p: u.tabParts(i, pane.Lister())}
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("New tab"), Icon: uiicons.MenuOpenTab}, x, "Tab NEW")
		b.sep()
		u.groupsMenu(&b, x)
		u.openMenu(&b, pos)
		return
	}
	// The items work on tab t, not necessarily the current one.
	x := cmdTarget{p: u.tabParts(i, pane.Tabs[t])}
	u.groupsMenu(&b, x)
	b.sep()
	u.lockMenu(&b, x)
	u.tabSettings(&b, x)
	b.sep()
	u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Duplicate"), Icon: uiicons.MenuTabDuplicate}, x, "Tab DUPLICATE")
	if u.ws.Both() {
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Open in other lister"), Icon: uiicons.MenuOpenOther}, x, "Tab COPYTOOTHER")
		// Like dragging it there; the last tab of a lister stays.
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Move to other lister"), Icon: uiicons.MenuMoveOther}, x, "Tab MOVETOOTHER")
	}
	b.sep()
	u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Close"), Icon: uiicons.MenuTabClose}, x, "Tab CLOSE")
	u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Close others"), Icon: uiicons.MenuTabClose}, x, "Tab CLOSEOTHERS")
	u.openMenu(&b, pos)
}

// tabParts returns the parts of tab l of pane i (any tab, not only the
// current one).
func (u *Window) tabParts(i int, l *app.Lister) paneParts {
	return paneParts{idx: i, l: l, tv: u.view(l), pv: &u.panes[i]}
}

// historyMenu lists the back (forward if fwd) locations of the lister of
// p; item i goes i+1 steps.
func (u *Window) historyMenu(p paneParts, fwd bool, pos image.Point) {
	back, forward := p.l.History()
	list, cmd := back, "Go BACK"
	if fwd {
		list, cmd = forward, "Go FORWARD"
	}
	x := cmdTarget{p: p}
	var b menuBuilder
	for i, path := range list {
		label := tabLabelFull(path)
		u.cmdItem(&b, widget.MenuItem{Label: label}, x, fmt.Sprintf("%s COUNT=%d", cmd, i+1))
	}
	u.openMenu(&b, pos)
}

// goLine returns the command line that opens path (This PC too).
func goLine(path string) string {
	if path == app.ThisPC {
		return "Go THISPC"
	}
	if path == app.RecycleBin {
		return "Go RECYCLEBIN"
	}
	return "Go PATH=" + command.Quote(path)
}

// tabLabelFull is the full path, or the root label for ThisPC.
func tabLabelFull(p string) string {
	if p == app.ThisPC {
		return i18n.T(widget.RootLabel)
	}
	if n := app.VirtualName(p); n != "" {
		return n
	}
	return p
}

func writeClipboard(gtx layout.Context, s string) {
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(s))})
}

// cursorMenuPos is the window position for a keyboard-opened menu: below
// the cursor row of pane p, or the top-left of its list.
func (u *Window) cursorMenuPos(gtx layout.Context, p paneParts) image.Point {
	org := u.paneOrigin[p.idx]
	top := gtx.Dp(markerHeight) + gtx.Dp(u.th.BarHeight) + 1
	x := org.X + gtx.Dp(40)
	if r, ok := p.tv.list.ItemRect(p.l.Cursor, u.th, gtx); ok && p.l.Len() > 0 {
		if p.tv.list.Mode != widget.ModeDetails {
			x = org.X + r.Min.X + gtx.Dp(40)
		}
		return image.Pt(x, org.Y+top+r.Max.Y)
	}
	return image.Pt(x, org.Y+top+gtx.Dp(u.th.RowHeight))
}

// tabMenuPos is the window position for a keyboard-opened tab menu: below
// tab t of pane i, or the start of its tab bar (t < 0 or hidden).
func (u *Window) tabMenuPos(gtx layout.Context, i, t int) image.Point {
	pv := &u.panes[i]
	bar := pv.tabsRect.Add(u.paneOrigin[i])
	x := bar.Min.X + gtx.Dp(40)
	if r := pv.tabs.TabRect(t); !r.Empty() {
		x = bar.Min.X + r.Min.X + gtx.Dp(40)
	}
	return image.Pt(x, bar.Max.Y)
}

// navMenuPos is the window position for a keyboard-opened menu of button
// a of the top bar of pane i: below the button.
func (u *Window) navMenuPos(gtx layout.Context, i int, a widget.NavAction) image.Point {
	r := u.panes[i].navRect.Add(u.paneOrigin[i])
	return image.Pt(r.Min.X+int(a)*gtx.Dp(u.th.BarHeight), r.Max.Y)
}

// favoritesMenu lists the favorites; choosing one opens it in the lister
// of p.
func (u *Window) favoritesMenu(p paneParts, pos image.Point) {
	x := cmdTarget{p: p}
	var b menuBuilder
	for _, f := range u.favorites.Items {
		it := widget.MenuItem{Label: f.Name, Shortcut: tabLabelFull(f.Path), Image: u.favoriteIcon(f.Path, f.Icon, false)}
		u.cmdItem(&b, it, x, goLine(f.Path))
	}
	b.sep()
	if u.favorites.Index(p.l.Path) >= 0 {
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Remove this folder"), Icon: uiicons.MenuFavoriteRemove}, x, "Favorite TOGGLE")
	} else {
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Add this folder"), Icon: uiicons.MenuFavoriteAdd}, x, "Favorite TOGGLE")
	}
	u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Manage favorites…"), Icon: uiicons.MenuFavoriteManage}, x, "Favorite MANAGE")
	u.openMenu(&b, pos)
}

// runMenuClosed runs and drops menuClosed.
func (u *Window) runMenuClosed() {
	if f := u.menuClosed; f != nil {
		u.menuClosed = nil
		f()
	}
}

// pasteLinkMenu adds the submenu label with the kinds of links to the files
// on the clipboard (Clipboard PASTELINK TYPE=…, to: " TO=…" or ""). Hard
// links are left out when our own copy holds only folders, junctions when
// it holds only files.
func (u *Window) pasteLinkMenu(b *menuBuilder, x cmdTarget, label, to string) {
	b.sub(label, uiicons.MenuPaste, func(sb *menuBuilder) {
		u.cmdItem(sb, widget.MenuItem{Label: i18n.T("Shortcut"), Icon: uiicons.MenuPaste}, x, "Clipboard PASTELINK"+to)
		if !u.clipOwn.onlyFolders() {
			u.cmdItem(sb, widget.MenuItem{Label: i18n.T("Hard link"), Icon: uiicons.MenuPaste}, x, "Clipboard PASTELINK TYPE=hard"+to)
		}
		u.cmdItem(sb, widget.MenuItem{Label: i18n.T("Symbolic link"), Icon: uiicons.MenuPaste}, x, "Clipboard PASTELINK TYPE=symbolic"+to)
		if !u.clipOwn.onlyFiles() {
			u.cmdItem(sb, widget.MenuItem{Label: i18n.T("Junction"), Icon: uiicons.MenuPaste}, x, "Clipboard PASTELINK TYPE=junction"+to)
		}
	})
}
