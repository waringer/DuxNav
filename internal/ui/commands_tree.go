package ui

import (
	"errors"
	"path/filepath"

	"gioui.org/io/key"
	"gioui.org/op"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
)

// defaultTreeBindings are the default keys of the folder tree that run
// commands, with the tree's node as the target; keymap.json changes them
// (keymap.go, Window.keys). Type-ahead stays in treeKeys. The cursor keys
// come last (cursorBindings).
var defaultTreeBindings = append([]binding{
	{key.NameReturn, 0, 0, "Tree OPEN"},
	{key.NameEnter, 0, 0, "Tree OPEN"},
	{key.NameEscape, 0, 0, "Focus LIST"},
	{key.NameTab, 0, 0, "Focus LIST"},
	{"E", key.ModShortcut | key.ModShift, 0, "Focus LIST"},
	{key.NameF2, 0, 0, "Tree RENAME"},
	{key.NameF5, 0, 0, "Tree REFRESH"},
	{key.NameF8, 0, 0, "Set TREE=toggle"},
	{key.NameF3, 0, 0, "Set VIEWER=toggle"},
	{key.NameF3, key.ModShift, 0, "Set VIEWERMODE=cycle"},
	{key.NameF10, key.ModShift, 0, "ContextMenu"},
	{key.NameDeleteForward, 0, 0, "Tree DELETE"},
	{key.NameDeleteForward, key.ModShift, 0, "Tree DELETE PERMANENT"},
	{"D", key.ModShortcut, 0, "Favorite TOGGLE"},
	{"J", key.ModShortcut, 0, "Jobs"},
	{"K", key.ModShortcut, 0, "Keymap"},
	{"B", key.ModShortcut | key.ModShift, 0, "Toolbars"},
	{",", key.ModShortcut, 0, "Settings"},
	{key.NameF1, 0, 0, "About"},
}, cursorBindings(false)...)

var treeWhat = []string{"OPEN", "TOGGLE", "REFRESH", "RENAME", "DELETE", "COLLAPSEALL", "CLEARSERVERS", "FOLLOW"}

func registerTreeCommands(r *command.Registry[*cmdCtx]) {
	r.Register(command.Spec[*cmdCtx]{
		Name: "Tree",
		Args: append(flags("OPEN", "NEWTAB", "BACKGROUND", "OTHER", "TOGGLE", "REFRESH", "RENAME", "DELETE", "PERMANENT", "COLLAPSEALL", "CLEARSERVERS"),
			command.ArgSpec{Name: "FOLLOW", Kind: command.Enum, Values: switchArg}),
		CheckArgs: checkArgs(treeArgs),
		Run:       runTree,
		Enabled:   treeEnabled,
	})
}

// treeNode returns the node a tree command works on: the node of the
// tree's context, else the cursor node of the tree (command bar).
func (c *cmdCtx) treeNode() *app.Node {
	if c.tree {
		return c.node
	}
	return c.u.tree.model.CursorNode()
}

// treeArgs checks the arguments of Tree and returns what it does.
func treeArgs(a command.Args) (string, error) {
	what, err := one("Tree", a, treeWhat...)
	if err != nil {
		return "", err
	}
	if (a.Has("NEWTAB") || a.Has("OTHER")) && what != "OPEN" {
		return "", errors.New("NEWTAB and OTHER need OPEN")
	}
	if a.Has("NEWTAB") && a.Has("OTHER") {
		return "", errors.New("NEWTAB and OTHER exclude each other")
	}
	if a.Has("BACKGROUND") && !a.Has("NEWTAB") {
		return "", errors.New("BACKGROUND needs NEWTAB")
	}
	if a.Has("PERMANENT") && what != "DELETE" {
		return "", errors.New("PERMANENT needs DELETE")
	}
	return what, nil
}

// forgettableServer reports whether Tree DELETE forgets server node n of
// m: a visited server on which no favorite lies (that one would stay).
func forgettableServer(m *app.Tree, n *app.Node) bool {
	return n.Kind == app.NodeServer && m.IsRecentServer(n.Path) && !m.FavoriteServer(n.Path)
}

// treeEnabled: only expandable nodes toggle, only favorites and folders are renamed
// and deleted (a favorite is removed, never its folder; a visited server
// is forgotten), CLEARSERVERS needs visited servers,
// groups other than This PC are not reloaded, a new tab or the other
// lister needs a location; without a node only COLLAPSEALL and FOLLOW.
func treeEnabled(c *cmdCtx, a command.Args) error {
	what, err := treeArgs(a)
	if err != nil {
		return nil // Run reports it
	}
	if what == "COLLAPSEALL" || what == "FOLLOW" {
		return nil
	}
	if what == "CLEARSERVERS" {
		if len(c.u.tree.model.RecentServers) == 0 {
			return notHere("Tree CLEARSERVERS")
		}
		return nil
	}
	n := c.treeNode()
	off := n == nil
	if !off {
		switch what {
		case "OPEN":
			if a.Has("OTHER") && !c.u.ws.Both() {
				return errNoOther
			}
			off = (a.Has("NEWTAB") || a.Has("OTHER")) && !n.Navigable()
		case "TOGGLE":
			off = !n.Expandable()
		case "REFRESH":
			off = n.Kind == app.NodeGroup && n.Group != app.GroupThisPC
		case "RENAME":
			off = n.Kind != app.NodeFavorite && n.Kind != app.NodeDir || indexOfNode(c.u.tree.model, n) < 0
		case "DELETE":
			// A favorite is removed from the favorites (not deleted for
			// good); a folder goes to the recycle bin or is deleted.
			// A visited server is forgotten, unless a favorite lies on it.
			off = n.Kind != app.NodeDir && (n.Kind != app.NodeFavorite || a.Has("PERMANENT"))
			if n.Kind == app.NodeServer && !a.Has("PERMANENT") {
				off = !forgettableServer(c.u.tree.model, n)
			}
		}
	}
	switch {
	case off:
		return notHere("Tree " + what)
	case (what == "RENAME" || what == "DELETE") && n.Kind == app.NodeFavorite && c.u.favorites.Err != nil:
		return fileLocked("Tree "+what, app.FavoritesFile)
	}
	return nil
}

func runTree(c *cmdCtx, a command.Args) error {
	what, err := treeArgs(a)
	if err != nil {
		return err
	}
	u, m := c.u, c.u.tree.model
	n := c.treeNode()
	switch what {
	case "OPEN":
		switch {
		case a.Has("NEWTAB"):
			fg := !a.Has("BACKGROUND")
			u.addTab(u.ws.Active, n.Path, u.ws.Panes[u.ws.Active].Current, fg, u.lister())
			if fg {
				u.focusList = true
			}
		case a.Has("OTHER"):
			u.ws.Panes[1-u.ws.Active].Lister().Navigate(n.Path)
		default:
			u.treeOpen(n)
		}
	case "TOGGLE":
		m.Toggle(n)
	case "REFRESH":
		m.Reload(n)
	case "RENAME":
		name := n.Label
		if n.Kind == app.NodeDir {
			name = filepath.Base(n.Path) // the folder itself is renamed
		}
		u.tree.view.StartRename(indexOfNode(m, n), name)
		c.gtx.Execute(op.InvalidateCmd{})
	case "DELETE":
		switch n.Kind {
		case app.NodeFavorite:
			u.favorites.Remove(n.Index)
		case app.NodeServer:
			m.RemoveRecentServer(n.Path)
		default:
			u.remove(nil, []string{n.Path}, a.Has("PERMANENT"))
		}
	case "COLLAPSEALL":
		u.treeCollapseAll()
	case "CLEARSERVERS":
		m.ClearRecentServers()
	case "FOLLOW":
		u.setTreeFollow(switched(m.Follow, a.String("FOLLOW")))
	}
	return nil
}
