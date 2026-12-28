package ui

import (
	"errors"
	"fmt"
	"slices"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

var favoriteWhat = []string{"TOGGLE", "ADD", "REMOVE", "MOVE", "ICON", "MENU", "MANAGE"}

// favoriteArgs checks the arguments of Favorite and returns what it does.
func favoriteArgs(a command.Args) (string, error) {
	what, err := one("Favorite", a, favoriteWhat...)
	if err != nil {
		return "", err
	}
	if what == "MENU" && a.Has("PATH") {
		return "", errors.New("MENU takes no PATH")
	}
	return what, nil
}

// favoriteTarget returns what Favorite does, the folder and its index in
// the favorites (-1: none). Without PATH the folder is the lister's, or in
// the tree the node's: a favorite node is that favorite; a node without a
// location gives ok false.
func favoriteTarget(c *cmdCtx, a command.Args) (what, path string, i int, ok bool, err error) {
	if what, err = favoriteArgs(a); err != nil {
		return "", "", -1, false, err
	}
	if what == "MENU" { // the menu works on the lister's folder
		return what, c.p.l.Path, -1, true, nil
	}
	switch {
	case a.Has("PATH"):
		if path, err = goPath(c.p.l.Path, a.Marked("PATH")); err != nil {
			return what, "", -1, false, fmt.Errorf("%s: %w", "Favorite", err)
		}
	case c.tree:
		n := c.node
		if n == nil || !n.Navigable() {
			return what, "", -1, false, nil
		}
		if n.Kind == app.NodeFavorite {
			return what, n.Path, n.Index, true, nil
		}
		path = n.Path
	default:
		path = c.p.l.Path
	}
	return what, path, c.u.favorites.Index(path), true, nil
}

// favoriteEnabled: ADD of a favorite and REMOVE of another folder have
// nothing to do; MOVE and ICON need a favorite, MOVE one that can move. In
// the tree, REMOVE without PATH only removes a favorite node (Del on a
// plain folder does nothing). While favorites.json cannot be read, nothing
// changes them. MANAGE always works.
func favoriteEnabled(c *cmdCtx, a command.Args) error {
	what, _, i, ok, err := favoriteTarget(c, a)
	if err != nil {
		return nil // Run reports it
	}
	off := !ok
	switch what {
	case "MANAGE":
		off = false
	case "ADD":
		off = off || i >= 0
	case "REMOVE", "ICON":
		off = off || i < 0
	case "MOVE":
		up := a.String("MOVE") == "up"
		off = off || i < 0 || up && i == 0 || !up && i == len(c.u.favorites.Items)-1
	}
	if what == "REMOVE" && c.tree && !a.Has("PATH") && (c.node == nil || c.node.Kind != app.NodeFavorite) {
		off = true
	}
	switch {
	case off:
		return notHere("Favorite " + what)
	case c.u.favorites.Err != nil && what != "MANAGE" && what != "MENU":
		return fileLocked("Favorite "+what, app.FavoritesFile)
	}
	return nil
}

func runFavorite(c *cmdCtx, a command.Args) error {
	what, path, i, _, err := favoriteTarget(c, a)
	if err != nil {
		return err
	}
	switch what {
	case "TOGGLE":
		c.u.toggleFavorite(path)
	case "ADD":
		c.u.favorites.Add(path)
	case "REMOVE":
		c.u.favorites.Remove(i)
	case "MOVE":
		if a.String("MOVE") == "up" {
			c.u.favorites.Move(i, i-1)
		} else {
			c.u.favorites.Move(i, i+1)
		}
	case "ICON":
		c.u.openIconPanel(path)
	case "MANAGE":
		c.u.openFavoritesPage(c.gtx, path)
	case "MENU":
		pos := c.u.pointer
		if !c.mouse {
			pos = c.u.navMenuPos(c.gtx, c.p.idx, widget.NavFavorite)
		}
		c.u.favoritesMenu(c.p, pos)
	}
	return nil
}

// tabLocks maps the values of Tab LOCK to the lock modes.
var tabLocks = map[string]app.LockMode{"off": app.LockOff, "locked": app.LockHard, "changes": app.LockSoft}

// lockOrder is the order Tab LOCK=cycle steps through, from the last back
// to the first.
var lockOrder = []string{"off", "locked", "changes"}

func registerTabCommands(r *command.Registry[*cmdCtx]) {
	r.Register(command.Spec[*cmdCtx]{
		Name: "Tab",
		Args: append(flags("NEW", "SELECT", "DUPLICATE", "CLOSE", "CLOSEOTHERS", "NEXT", "PREV", "COPYTOOTHER", "MOVETOOTHER", "QUESTION"),
			command.ArgSpec{Name: "LOCK", Kind: command.Enum, Values: []string{"off", "locked", "changes", settingCycle}},
			command.ArgSpec{Name: "MOVE", Kind: command.Enum, Values: []string{"left", "right", "first", "last"}}),
		CheckArgs: oneOf("Tab", tabWhat...),
		Run:       runTab,
		Enabled:   tabEnabled,
		Checked:   tabChecked,
	})
	r.Register(command.Spec[*cmdCtx]{
		Name: "TabGroup",
		Args: append(flags("SAVE", "BOTH"),
			command.ArgSpec{Name: "LOAD", Kind: command.String, Suggest: suggestTabGroup},
			command.ArgSpec{Name: "RENAME", Kind: command.String, Suggest: suggestTabGroup},
			command.ArgSpec{Name: "DELETE", Kind: command.String, Suggest: suggestTabGroup}),
		CheckArgs: checkArgs(tabGroupArgs),
		Run:       runTabGroup,
		Enabled:   tabGroupEnabled,
	})
}

// tabGroupArgs checks the arguments of TabGroup and returns what it does.
func tabGroupArgs(a command.Args) (string, error) {
	what, err := one("TabGroup", a, "SAVE", "LOAD", "RENAME", "DELETE")
	if err != nil {
		return "", err
	}
	if a.Has("BOTH") && what != "SAVE" {
		return "", errors.New("BOTH needs SAVE")
	}
	return what, nil
}

// tabGroupTarget returns what TabGroup a does and, for LOAD, RENAME and
// DELETE, the name of the group as saved ("" if there is none). It only
// reads the groups in memory.
func tabGroupTarget(c *cmdCtx, a command.Args) (what, name string, err error) {
	if what, err = tabGroupArgs(a); err != nil {
		return "", "", err
	}
	if what == "SAVE" {
		return what, "", nil
	}
	if i := groupIndex(c.u.groups, a.String(what)); i >= 0 {
		name = c.u.groups[i].Name
	}
	return what, name, nil
}

// tabGroupEnabled: saving both sides needs the other lister; an unknown
// group cannot be loaded, renamed or deleted. While tabgroups.json cannot
// be read, groups can only be loaded.
func tabGroupEnabled(c *cmdCtx, a command.Args) error {
	what, name, err := tabGroupTarget(c, a)
	switch {
	case err != nil:
		return nil // Run reports it
	case c.u.groupsErr != nil && what != "LOAD":
		return fileLocked("TabGroup "+what, tabGroupsFile)
	case what == "SAVE":
		if a.Has("BOTH") && !c.u.ws.Both() {
			return errNoOther
		}
	case name == "":
		return notHere("TabGroup " + what)
	}
	return nil
}

func runTabGroup(c *cmdCtx, a command.Args) error {
	what, name, err := tabGroupTarget(c, a)
	if err != nil {
		return err
	}
	switch what {
	case "SAVE":
		c.u.saveGroupDialog(c.p.idx, a.Has("BOTH"), nil)
	case "LOAD":
		c.u.loadGroupAsk(name, c.p.idx)
	case "RENAME":
		c.u.renameGroupDialog(name)
	case "DELETE":
		c.u.deleteGroupAsk(name)
	}
	return nil
}

var tabWhat = []string{"NEW", "SELECT", "DUPLICATE", "CLOSE", "CLOSEOTHERS", "NEXT", "PREV", "COPYTOOTHER", "MOVETOOTHER", "MOVE", "LOCK", "QUESTION"}

// tabIndex returns the index of the tab of the command's lister in its
// pane: the current tab for keys and the command bar, the clicked one for
// the tab menu (-1: closed meanwhile).
func (c *cmdCtx) tabIndex() int {
	return c.u.ws.Panes[c.p.idx].Index(c.p.l)
}

// moveTo returns where Tab MOVE=dir puts tab t of n tabs; t itself if it is
// there already.
func moveTo(t, n int, dir string) int {
	switch dir {
	case "left":
		return max(t-1, 0)
	case "right":
		return min(t+1, n-1)
	case "first":
		return 0
	}
	return n - 1
}

// tabEnabled: the last tab of a lister cannot be closed or moved away; MOVE
// needs a place to go; the other lister is needed to copy or move a tab there; QUESTION needs a
// tab with a question.
func tabEnabled(c *cmdCtx, a command.Args) error {
	what, err := one("Tab", a, tabWhat...)
	if err != nil {
		return nil // Run reports it
	}
	n := len(c.u.ws.Panes[c.p.idx].Tabs)
	single := n == 1
	switch what {
	case "QUESTION":
		if _, _, ok := c.u.nextQuestion(); !ok {
			return notHere("Tab QUESTION")
		}
	case "NEW", "NEXT", "PREV":
	default:
		if c.tabIndex() < 0 {
			return notHere("Tab " + what)
		}
	}
	switch what {
	case "COPYTOOTHER", "MOVETOOTHER":
		if !c.u.ws.Both() {
			return errNoOther
		}
		if what == "MOVETOOTHER" && single {
			return notHere("Tab " + what)
		}
	case "MOVE":
		if t := c.tabIndex(); moveTo(t, n, a.String("MOVE")) == t {
			return notHere("Tab MOVE")
		}
	case "CLOSE", "CLOSEOTHERS":
		if single {
			return notHere("Tab " + what)
		}
	}
	return nil
}

func runTab(c *cmdCtx, a command.Args) error {
	what, err := one("Tab", a, tabWhat...)
	if err != nil {
		return err
	}
	u, i := c.u, c.p.idx
	ws := u.ws
	t, l := c.tabIndex(), c.p.l
	switch what {
	case "NEW":
		u.newTab(i)
		u.focusList = true
	case "SELECT":
		// The current tab again: a soft locked one returns to its folder.
		if t == ws.Panes[i].Current {
			l.ReturnToLock()
		}
		ws.SelectTab(i, t)
		u.focusList = true
	case "DUPLICATE":
		u.duplicateTab(i, t)
		u.focusList = true
	case "CLOSE":
		u.closeTab(i, t)
	case "CLOSEOTHERS":
		u.closeOtherTabs(i, t)
	case "NEXT":
		u.selectTab(i, +1)
	case "PREV":
		u.selectTab(i, -1)
	case "COPYTOOTHER":
		u.addTab(1-i, l.Path, ws.Panes[1-i].Current, true, l)
	case "MOVETOOTHER":
		ws.MoveTabToPane(i, t, 1-i, ws.Panes[1-i].Current+1)
		u.focusList = true
	case "MOVE":
		ws.MoveTab(i, t, moveTo(t, len(ws.Panes[i].Tabs), a.String("MOVE")))
	case "LOCK":
		v := a.String("LOCK")
		if v == settingCycle {
			v = lockOrder[(slices.IndexFunc(lockOrder, func(n string) bool { return tabLocks[n] == l.Lock })+1)%len(lockOrder)]
		}
		l.SetLock(tabLocks[v])
	case "QUESTION":
		if !u.gotoQuestion() {
			return notHere("Tab QUESTION")
		}
	}
	return nil
}
