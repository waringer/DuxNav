package ui

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/icons"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// maxCrumbItems limits the folders in a breadcrumb dropdown; the menu
// scrolls, but thousands of entries help nobody.
const maxCrumbItems = 1000

// crumbDropdowns opens the dropdowns requested by the breadcrumbs in the
// last frame.
func (u *Window) crumbDropdowns(gtx layout.Context) {
	for i := range u.panes {
		pv := &u.panes[i]
		if pv.drop == nil {
			continue
		}
		d := *pv.drop
		pv.drop = nil
		if !u.ws.Visible(i) {
			continue
		}
		p := u.pane(i)
		pos := u.paneOrigin[i].Add(image.Pt(pv.nav.Width(gtx, u.th)+d.X, markerHeight+gtx.Dp(u.th.BarHeight)))
		u.activate(i)
		u.crumbMenu(p, d, pos)
		pv.dropOpen, pv.dropGen = d, u.menuGen
		u.invalidate() // drawn pressed from the next frame on
	}
}

// crumbMenu lists the subfolders of d.Path; choosing one opens it in the
// lister of p, with the middle button in a new tab behind.
func (u *Window) crumbMenu(p paneParts, d widget.Dropdown, pos image.Point) {
	l := p.l
	var b menuBuilder
	b.items = append(b.items, widget.MenuItem{Label: i18n.T("Loading…"), Disabled: true, ID: -1})
	m := u.openMenu(&b, pos)
	m.Below = true // stays below the bar and scrolls
	gen := u.menuGen
	vis := l.Visibility()
	var servers []string
	if d.Path == app.ThisPC {
		servers = append(servers, u.tree.model.RecentServers...)
	}
	go func() {
		fs, err := app.ListFolders(context.Background(), local.FS{}, d.Path, vis)
		u.post(func() {
			if gen != u.menuGen || !u.menu.IsOpen() {
				return
			}
			u.fillCrumbMenu(m, p, d, fs, servers, err)
		})
	}()
}

func (u *Window) fillCrumbMenu(m *widget.Menu, p paneParts, d widget.Dropdown, fs []app.Folder, servers []string, err error) {
	var b menuBuilder
	x := cmdTarget{p: p}
	// The command line is chosen at the click: the middle button opens a
	// tab behind.
	open := func(path string) func(layout.Context) {
		return func(gtx layout.Context) {
			line := goLine(path)
			if u.menu.Middle() {
				line += " NEWTAB BACKGROUND"
			}
			u.runReported(gtx, x, line)
		}
	}
	for i, f := range fs {
		if i == maxCrumbItems {
			b.add(widget.MenuItem{Label: i18n.Tf("… %d more", len(fs)-i)}, open(d.Path))
			break
		}
		key := icons.FolderKey(f.Path, f.Attr, f.Mod)
		if d.Path == app.ThisPC {
			key = itemKey(f.Path) // drives
		}
		b.add(widget.MenuItem{
			Label:   f.Name,
			Default: d.Next != "" && app.SamePath(f.Path, d.Next),
			Image:   u.folderMenuIcon(key),
		}, open(f.Path))
	}
	if len(servers) > 0 {
		b.sep()
		for _, s := range servers {
			b.add(widget.MenuItem{Label: s, Default: app.SamePath(s, d.Next), Image: u.folderMenuIcon(icons.ItemKey(s, true))}, open(s))
		}
	}
	switch {
	case err != nil:
		b.items = append(b.items, widget.MenuItem{Label: i18n.ErrText(err), Disabled: true, ID: -1})
	case len(b.items) == 0:
		b.items = append(b.items, widget.MenuItem{Label: i18n.T("(no subfolders)"), Disabled: true, ID: -1})
	}
	m.Items = b.items
	u.menuActs = b.acts
}

// pathSuggest answers the queries of a path field: drives and known
// folders for a path without separator (after the entries of base), else
// the folders (and the files with one of exts) of the typed folder that
// start with the typed name.
type pathSuggest struct {
	show   func([]widget.Suggestion) // shows the suggestions
	active func() bool               // the field still wants suggestions
	exts   []string                  // extensions of files to suggest (app.AllFiles); nil: folders only
	// base is the folder of relative paths: its entries come first for a
	// path without separator. Empty (or This PC): none.
	base  string
	query string
	cache suggestCache
}

// suggestCache is the last folder listed for suggestions.
type suggestCache struct {
	dir     string // as listed: expanded, joined to base
	folders []app.Folder
	loading bool
	loaded  bool
}

// dirOf returns the folder to list for typed folder part parent: parent
// expanded, as winpath.Resolve takes it in base; "" if there is none.
func (s *pathSuggest) dirOf(parent string) string {
	if parent == "" {
		return s.base
	}
	d := expandIn(s.base, parent)
	if filepath.IsAbs(d) {
		return d
	}
	d, _ = winpath.Resolve(s.base, d)
	return d
}

// folderOf is the folder relative paths start from in a lister at p: p, or
// where the search p started; "" if there is none (This PC, the recycle
// bin).
func folderOf(p string) string {
	if app.IsSearch(p) {
		return searchEditPath(p)
	}
	if app.IsPseudo(p) {
		return ""
	}
	return p
}

// notFull is the error for a typed path that winpath.Resolve cannot tell.
// p may have marks (command.Args.Marked).
func notFull(p string) error {
	return i18n.Errorf("%s is not a full path", quoteName(command.Unmark(p)))
}

// goPath returns the location that p, typed by the user or a value with
// marks, means in a lister at the location at: variables expanded
// (expandIn), a relative path from folderOf(at).
func goPath(at, p string) (string, error) {
	base := folderOf(at)
	full, ok := app.Location(base, expandIn(base, p))
	if !ok {
		return "", notFull(p)
	}
	return full, nil
}

// matches returns the suggestions for typed text q from listed entries fs
// of its folder (nil: not listed yet).
func (u *Window) matches(q string, fs []app.Folder) []widget.Suggestion {
	parent, prefix := splitQuery(q)
	out := matchFolders(parent, prefix, fs)
	if parent == "" {
		out = append(out, u.rootSuggestions(prefix)...)
	}
	return out
}

// reset lists the folder again in the next query.
func (s *pathSuggest) reset() { s.cache = suggestCache{} }

// splitQuery splits typed text into the folder part (up to the last
// separator) and the beginning of the name being typed.
func splitQuery(q string) (parent, prefix string) {
	i := strings.LastIndexAny(q, `\/`)
	if i < 0 {
		return "", q
	}
	return q[:i+1], q[i+1:]
}

// searchEditPath is the folder the search p started in, the text the path
// bar edits in its tab ("" for other locations): the name of a search is no
// path to go to.
func searchEditPath(p string) string {
	if !app.IsSearch(p) {
		return ""
	}
	q, err := app.ParseSearchPath(p)
	if err != nil {
		return ""
	}
	return q.From
}

// expandIn is expandPath for a path typed in the folder base ("": none). A
// path that begins with base, as the path bar and the field From show it,
// means that folder, also if its name looks like a variable; only the rest is
// expanded.
func expandIn(base, p string) string {
	if base == "" {
		return expandPath(p)
	}
	rest, ok := winpath.Rest(p, base)
	if !ok {
		return expandPath(p)
	}
	return p[:len(p)-len(rest)] + command.Unmark(platform.ExpandEnv(rest))
}

// expandPath expands %VAR% and a leading ~ in a typed path, but not in what
// a placeholder stands for if s has marks (command.Args.Marked). The result
// has none.
func expandPath(s string) string { return command.Unmark(expandMarked(s)) }

func expandMarked(s string) string {
	s = platform.ExpandEnv(s)
	if s == "~" || strings.HasPrefix(s, `~\`) || strings.HasPrefix(s, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			s = home + s[1:]
		}
	}
	return s
}

// listSuggestions lists a folder for suggestions; tests hold it.
var listSuggestions = app.ListFolderFiles

// suggest answers query q of the field of s; hidden folders and files
// only as vis allows.
func (u *Window) suggest(s *pathSuggest, q string, vis app.Visibility) {
	s.query = q
	parent, _ := splitQuery(q)
	dir := s.dirOf(parent)
	c := &s.cache
	switch {
	case dir == "":
		s.show(u.matches(q, nil))
		return
	case c.dir == dir && c.loaded:
		s.show(u.matches(q, c.folders))
		return
	case c.dir == dir && c.loading:
		return
	}
	*c = suggestCache{dir: dir, loading: true}
	s.show(u.matches(q, nil))
	exts, list := s.exts, listSuggestions
	go func() {
		fs, _ := list(context.Background(), local.FS{}, dir, vis, exts)
		u.post(func() {
			if s.cache.dir != dir {
				return // another folder was typed meanwhile
			}
			s.cache = suggestCache{dir: dir, folders: fs, loaded: true}
			if qp, _ := splitQuery(s.query); s.active() && s.dirOf(qp) == dir {
				s.show(u.matches(s.query, fs))
			}
		})
	}()
}

// matchFolders returns parent+name for the folders (and files) starting
// with prefix.
func matchFolders(parent, prefix string, fs []app.Folder) []widget.Suggestion {
	var out []widget.Suggestion
	lp := strings.ToLower(prefix)
	for _, f := range fs {
		if strings.HasPrefix(strings.ToLower(f.Name), lp) {
			out = append(out, widget.Suggestion{Path: parent + f.Name, File: f.File})
		}
	}
	return out
}

// rootSuggestions are the drives and known folders matching prefix, for
// a path without separator yet.
func (u *Window) rootSuggestions(prefix string) []widget.Suggestion {
	lp := strings.ToLower(prefix)
	var out []widget.Suggestion
	if g := u.tree.model.Group(app.GroupThisPC); g != nil {
		for _, n := range g.Children {
			if strings.HasPrefix(strings.ToLower(n.Path), lp) {
				out = append(out, widget.Suggestion{Path: n.Path})
			}
		}
	}
	for _, k := range u.tree.known {
		if strings.HasPrefix(strings.ToLower(i18n.T(k.Name)), lp) {
			out = append(out, widget.Suggestion{Path: k.Path})
		}
	}
	return out
}

// crumbContextMenu opens the context menu of the breadcrumb segment for
// path (empty: This PC). Servers get no clipboard and no shell entries;
// This PC gets the shell entries of its item, nothing of a folder.
func (u *Window) crumbContextMenu(p paneParts, path string, pos image.Point) {
	l := p.l
	u.activate(p.idx)
	x := cmdTarget{p: p}
	open, q := goLine(path), command.Quote(path)
	var b menuBuilder
	u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Open"), Icon: uiicons.MenuOpen, Default: true}, x, open)
	u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Open in new tab"), Icon: uiicons.MenuOpenTab}, x, open+" NEWTAB BACKGROUND")
	if u.ws.Both() {
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Open in other lister"), Icon: uiicons.MenuOpenOther}, x, open+" OTHER")
	}
	_, share, isUNC := vfs.SplitUNC(path)
	folder := !app.IsPseudo(path) && (!isUNC || share != "")
	if folder {
		b.sep()
		if canPaste() {
			u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Paste into folder"), Icon: uiicons.MenuPaste}, x, "Clipboard PASTE TO="+q)
			if canPasteLinks() {
				u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Paste as shortcut into folder"), Icon: uiicons.MenuPaste}, x, "Clipboard PASTELINK TO="+q)
			}
		}
		u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Copy path"), Icon: uiicons.MenuCopyPath}, x, "Clipboard COPYPATHS "+q)
		b.sep()
		if u.favorites.Index(path) >= 0 {
			u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Remove from favorites"), Icon: uiicons.MenuFavoriteRemove}, x, "Favorite REMOVE PATH="+q)
		} else {
			u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Add to favorites"), Icon: uiicons.MenuFavoriteAdd}, x, "Favorite ADD PATH="+q)
		}
		// The own entries: the segment counts as a folder of the list and
		// is what they work on.
		u.addOwnEntries(&b, cmdTarget{p: p, items: []string{path}}, []ctxItem{{filepath.Base(path), true}})
	}
	menu := u.openMenu(&b, pos)
	if menu != nil && (folder || path == app.ThisPC) {
		u.addShellMenu(menu, l, []string{path}, true, false, pos)
	}
}
