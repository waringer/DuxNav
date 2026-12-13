package ui

import (
	"errors"
	"image"
	"slices"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// cmdTarget is what a command works on: pane p and, from a menu, the
// entries the menu was opened for. A key or the command bar leaves them
// empty: the selection and the cursor count then.
type cmdTarget struct {
	p     paneParts
	items []string // replaces the selection or the cursor entry (Items)
	entry string   // name of the entry replacing the cursor (Open, Rename)
	// tree: the command comes from the folder tree and works on node (its
	// cursor node, or the one its menu was opened for; nil: none).
	tree bool
	node *app.Node
	// mouse: the command comes from a click, a menu opens at the pointer.
	mouse bool
	// free: the click was on the free area of the list or the tree, not
	// on an entry; tabBar: on the free area of the tab bar.
	free, tabBar bool
	// via is where the command comes from, for the log at level Debug:
	// viaKey, viaMouse …; "" if not said.
	via string
}

// Values of cmdTarget.via.
const (
	viaKey         = "key"
	viaMouse       = "mouse"
	viaMenu        = "menu"
	viaToolbar     = "toolbar"
	viaCommandLine = "command line"
	viaButton      = "button"
)

// treeTarget is the target of a command from the folder tree: node n,
// navigated in the active lister.
func (u *Window) treeTarget(n *app.Node) cmdTarget {
	return cmdTarget{p: u.pane(u.ws.Active), tree: true, node: n}
}

// treeFolder reports whether tree node n is a real folder: files can be
// copied from and pasted into it (not groups, servers, This PC or missing
// favorites).
func treeFolder(n *app.Node) bool {
	if n == nil || app.IsPseudo(n.Path) || n.Kind == app.NodeFavorite && n.Err != "" {
		return false
	}
	switch n.Kind {
	case app.NodeDir, app.NodeFavorite, app.NodeKnown, app.NodeDrive, app.NodeShare:
		return true
	}
	return false
}

// cmdCtx is the context a command runs in: the window, the frame and the
// target.
type cmdCtx struct {
	cmdTarget
	u   *Window
	gtx layout.Context
	// done gets the outcome of a command that finishes in the background
	// (later), on the UI thread.
	done func(error)
	// answers are the answers to the {prompt:…} of the line, by label.
	answers map[string]string
	// owner is the sequence the line runs in, nil if none: jobs the
	// command starts belong to it (u.jobOwner).
	owner *cmdSeq
}

// Answer returns the answer to the prompt labelled label (command.Answerer).
func (c *cmdCtx) Answer(label string) (string, bool) {
	s, ok := c.answers[label]
	return s, ok
}

// cursor returns the row of the entry the command works on: the menu's
// entry, else the cursor; ok is false if there is none (any more).
func (c *cmdCtx) cursor() (int, bool) {
	l := c.p.l
	if c.entry != "" {
		i := l.IndexOf(c.entry)
		return i, i >= 0
	}
	return l.Cursor, l.Cursor >= 0 && l.Cursor < l.Len()
}

// errPending is returned by a command that finishes in the background; its
// outcome reaches cmdCtx.done.
var errPending = errors.New("pending")

// later runs check off the UI thread, which never touches the file system
// itself (the UI stays responsive). If check succeeds, act runs on the UI
// thread; the outcome of both goes to c.done. later returns errPending.
func (c *cmdCtx) later(check func() (act func() error, err error)) error {
	u, done, owner := c.u, c.done, c.owner
	go func() {
		act, err := check()
		u.post(func() {
			if err == nil {
				u.jobOwner = owner // jobs act starts belong to the sequence
				err = act()
				u.jobOwner = nil
			}
			if done != nil {
				done(err)
			}
		})
	}()
	return errPending
}

// Source is the folder of the lister; none for search results, whose
// hits lie in many folders.
func (c *cmdCtx) Source() string {
	if app.IsSearch(c.p.l.Path) {
		return ""
	}
	return c.p.l.Path
}

// Virtual: in the recycle bin the placeholders for the folder and its
// entries fail ({file} would name the $R files). Search hits are real
// files. Commands from the tree work on its node.
func (c *cmdCtx) Virtual() bool {
	return !c.tree && app.IsVirtual(c.p.l.Path) && !app.IsSearch(c.p.l.Path)
}

// Dest is the folder of the other lister, if both are shown.
func (c *cmdCtx) Dest() (string, bool) {
	o := c.other()
	if o == nil || app.IsPseudo(o.Path) {
		return "", false
	}
	return o.Path, true
}

func (c *cmdCtx) Items() []string {
	if c.items != nil {
		return c.items
	}
	if c.tree {
		if treeFolder(c.node) {
			return []string{c.node.Path}
		}
		return nil
	}
	return targets(c.p.l)
}

// other returns the lister of the other pane, nil if only one is shown.
func (c *cmdCtx) other() *app.Lister {
	if !c.u.ws.Dual {
		return nil
	}
	return c.u.ws.Panes[1-c.p.idx].Lister()
}

// commands are the commands of the UI. Set in init: commands open menus
// whose items check commands (an initialization cycle otherwise).
var commands *command.Registry[*cmdCtx]

func init() { commands = newCommands() }

// runCommandOn runs command line on target x. A line with a {prompt:…}
// asks for it first (askPrompt) and returns errPending; done gets the
// outcome once the line has run.
func (u *Window) runCommandOn(gtx layout.Context, x cmdTarget, line string, done func(error)) error {
	return u.runAnswered(gtx, x, line, nil, done, done)
}

// commandDisabled reports whether line has nothing to do on x (a menu
// greys it out). It runs nothing.
func (u *Window) commandDisabled(x cmdTarget, line string) bool {
	if u.blockedByQuestion(x, line) {
		return true
	}
	return isDisabled(commands.Check(&cmdCtx{cmdTarget: x, u: u}, line))
}

// errNoOther is returned by commands that need both listers.
var errNoOther = errors.New("no other lister")

// one returns the single one of names that a has, or an error naming them
// all if a has none or several.
func one(cmd string, a command.Args, names ...string) (string, error) {
	var got string
	for _, n := range names {
		if a.Has(n) {
			if got != "" {
				return "", errors.New(cmd + ": " + got + " and " + n + " exclude each other")
			}
			got = n
		}
	}
	if got == "" {
		return "", errors.New(cmd + " needs one of " + joinOr(names))
	}
	return got, nil
}

// oneOf is the CheckArgs of a command that needs exactly one of names.
func oneOf(cmd string, names ...string) func(command.Args) error {
	return func(a command.Args) error { _, err := one(cmd, a, names...); return err }
}

// checkArgs makes a CheckArgs of a check that also returns what the
// command does.
func checkArgs(f func(command.Args) (string, error)) func(command.Args) error {
	return func(a command.Args) error { _, err := f(a); return err }
}

func joinOr(names []string) string {
	s := ""
	for i, n := range names {
		switch {
		case i == 0:
		case i == len(names)-1:
			s += " or "
		default:
			s += ", "
		}
		s += n
	}
	return s
}

func flags(names ...string) []command.ArgSpec {
	out := make([]command.ArgSpec, len(names))
	for i, n := range names {
		out[i] = command.ArgSpec{Name: n, Kind: command.Flag}
	}
	return out
}

// switchArg is the value of a setting argument: on, off or toggle.
var switchArg = []string{"toggle", "on", "off"}

// switched returns the new state of a setting that is cur for value v.
func switched(cur bool, v string) bool {
	switch v {
	case "on":
		return true
	case "off":
		return false
	}
	return !cur
}

// viewArgs maps the values of Set VIEW to the views.
var viewArgs = map[string]app.ViewMode{
	"details": app.ViewDetails, "list": app.ViewList, "medium": app.ViewIcons, "large": app.ViewLargeIcons,
}

func newCommands() *command.Registry[*cmdCtx] {
	r := &command.Registry[*cmdCtx]{}
	r.Register(command.Spec[*cmdCtx]{
		Name: "Go",
		Args: append(flags("UP", "BACK", "FORWARD", "REFRESH", "THISPC", "RECYCLEBIN", "NEWTAB", "BACKGROUND", "OTHER", "MENU"),
			command.ArgSpec{Name: "PATH", Kind: command.Path},
			command.ArgSpec{Name: "COUNT", Kind: command.Int}),
		Positional: "PATH",
		CheckArgs:  checkArgs(goArgs),
		Run:        runGo,
		Enabled:    goEnabled,
	})
	r.Register(command.Spec[*cmdCtx]{
		Name: "Select",
		Args: append(flags("ALL", "INVERT", "NONE", "TOGGLE", "SAMEASOTHER", "PROMPT", "DESELECT"),
			command.ArgSpec{Name: "PATTERN", Kind: command.String}),
		CheckArgs: checkArgs(selectArgs),
		Run:       runSelect,
	})
	r.Register(command.Spec[*cmdCtx]{
		Name: "Set",
		Args: []command.ArgSpec{
			{Name: "VIEW", Kind: command.Enum, Values: []string{"details", "list", "medium", "large"}},
			{Name: "HIDDEN", Kind: command.Enum, Values: switchArg},
			{Name: "SYSTEM", Kind: command.Enum, Values: switchArg},
			{Name: "DUAL", Kind: command.Enum, Values: switchArg},
			{Name: "HORIZONTAL", Kind: command.Enum, Values: switchArg},
			{Name: "TREE", Kind: command.Enum, Values: switchArg},
			{Name: "TOOLBAR", Kind: command.Enum, Values: switchArg},
			{Name: "SORT", Kind: command.Enum, Values: sortNames[:]}, // as saved in the session
			{Name: "SORTORDER", Kind: command.Enum, Values: []string{"asc", "desc", "toggle"}},
			{Name: "FOLDERSIZES", Kind: command.Enum, Values: switchArg},
		},
		CheckArgs: setArgs,
		Run:       runSet,
		Enabled: func(c *cmdCtx, a command.Args) error {
			// Automatic folder sizes only where AutoAllowed (local drives).
			if a.Has("FOLDERSIZES") && !c.p.l.Sizes.AutoAllowed(c.p.l.Path) {
				return notHere("Set FOLDERSIZES")
			}
			// Origin and date deleted only in the recycle bin, the folder
			// only in search results.
			if v := a.String("SORT"); v != "" && !sortIn(sortKey(v), colKind(c.p.l.Path)) {
				return notHere("Set SORT")
			}
			return nil
		},
	})
	r.Register(command.Spec[*cmdCtx]{
		Name: "Column",
		Args: append(flags("RESET"),
			command.ArgSpec{Name: "SHOW", Kind: command.Enum, Values: columnIDs()},
			command.ArgSpec{Name: "HIDE", Kind: command.Enum, Values: columnIDs()},
			command.ArgSpec{Name: "TOGGLE", Kind: command.Enum, Values: columnIDs()},
			command.ArgSpec{Name: "FIT", Kind: command.Enum, Values: append(columnIDs(), "ALL")},
			command.ArgSpec{Name: "FILL", Kind: command.Enum, Values: append(columnIDs(), "NONE")}),
		CheckArgs: oneOf("Column", columnArgs...),
		Run:       runColumn,
		Enabled:   columnEnabled,
	})
	r.Register(command.Spec[*cmdCtx]{
		Name:      "Focus",
		Args:      flags("OTHER", "TREE", "PATH", "LIST"),
		CheckArgs: oneOf("Focus", "OTHER", "TREE", "PATH", "LIST"),
		Run:       runFocus,
	})
	r.Register(command.Spec[*cmdCtx]{
		Name: "Sizes",
		Args: flags("CANCEL"),
		Run: func(c *cmdCtx, a command.Args) error {
			if a.Has("CANCEL") {
				c.p.l.CancelSizes()
			} else {
				c.p.l.CalcSizes()
			}
			return nil
		},
	})
	r.Register(command.Spec[*cmdCtx]{
		Name: "CommandLine",
		Run: func(c *cmdCtx, _ command.Args) error {
			c.u.showCommandBar(c.gtx, c.p)
			return nil
		},
	})
	registerFileCommands(r)
	registerTabCommands(r)
	registerTreeCommands(r)
	registerCursorCommands(r)
	registerKeymapCommand(r)
	registerToolbarsCommand(r)
	registerToolbarCommand(r)
	registerSettingsCommand(r)
	registerSettingCommand(r)
	registerDiagnosticsCommand(r)
	registerAboutCommand(r)
	registerUpdateCommand(r)
	registerPresetCommand(r)
	registerRenamePresetCommand(r)
	registerFilterPresetCommand(r)
	registerSearchCommand(r)
	registerFilterCommand(r)
	return r
}

// goArgs checks which arguments of Go go together and returns what it
// does (CheckArgs).
func goArgs(a command.Args) (string, error) {
	what, err := one("Go", a, "UP", "BACK", "FORWARD", "REFRESH", "PATH", "THISPC", "RECYCLEBIN")
	if err != nil {
		return "", err
	}
	location := what == "PATH" || what == "THISPC" || what == "RECYCLEBIN"
	switch {
	case a.Has("NEWTAB") && !location:
		return "", errors.New("NEWTAB needs PATH, THISPC or RECYCLEBIN")
	case a.Has("BACKGROUND") && !a.Has("NEWTAB"):
		return "", errors.New("BACKGROUND needs NEWTAB")
	case a.Has("COUNT") && what != "BACK" && what != "FORWARD":
		return "", errors.New("COUNT needs BACK or FORWARD")
	case a.Has("MENU") && what != "BACK" && what != "FORWARD":
		return "", errors.New("MENU needs BACK or FORWARD")
	case a.Has("MENU") && a.Has("COUNT"):
		return "", errors.New("MENU takes no COUNT")
	case what == "PATH" && len(a.Values("PATH")) > 1:
		return "", errors.New("more than one PATH")
	}
	return what, nil
}

// goTarget checks the arguments of Go and returns what it does, the pane
// and the lister it works in, and the steps of BACK and FORWARD.
func goTarget(c *cmdCtx, a command.Args) (what string, pane int, l *app.Lister, count int, err error) {
	if what, err = goArgs(a); err != nil {
		return
	}
	count = 1
	if a.Has("COUNT") {
		if count = a.Int("COUNT"); count < 1 {
			err = errors.New("COUNT must be at least 1")
			return
		}
	}
	pane, l = c.p.idx, c.p.l
	if a.Has("OTHER") {
		if l = c.other(); l == nil {
			err = errNoOther
			return
		}
		pane = 1 - pane
	}
	return
}

// goEnabled: BACK and FORWARD need that many steps of history; OTHER
// needs the other lister.
func goEnabled(c *cmdCtx, a command.Args) error {
	what, _, l, count, err := goTarget(c, a)
	if err != nil {
		if errors.Is(err, errNoOther) {
			return err
		}
		return nil // Run reports it
	}
	back, fwd := l.History()
	if what == "BACK" && count > len(back) || what == "FORWARD" && count > len(fwd) || what == "UP" && !l.CanUp() ||
		what == "RECYCLEBIN" && !hasRecycleBin {
		return notHere("Go " + what)
	}
	return nil
}

func runGo(c *cmdCtx, a command.Args) error {
	what, pane, l, count, err := goTarget(c, a)
	if err != nil {
		return err
	}
	if a.Has("MENU") { // the history menu of that lister, below its button
		fwd, btn := what == "FORWARD", widget.NavBack
		if fwd {
			btn = widget.NavForward
		}
		pos := c.u.pointer
		if !c.mouse {
			pos = c.u.navMenuPos(c.gtx, pane, btn)
		}
		c.u.historyMenu(c.u.tabParts(pane, l), fwd, pos)
		return nil
	}
	switch what {
	case "UP":
		l.Up()
	case "BACK":
		l.BackTo(count - 1)
	case "FORWARD":
		l.ForwardTo(count - 1)
	case "REFRESH":
		l.Reload()
	case "PATH", "THISPC", "RECYCLEBIN":
		path := app.ThisPC
		switch what {
		case "PATH":
			path = expandPath(a.String("PATH"))
		case "RECYCLEBIN":
			path = app.RecycleBin
		}
		if a.Has("NEWTAB") {
			bg := a.Has("BACKGROUND")
			c.u.addTab(pane, path, c.u.ws.Panes[pane].Current, !bg, l)
			if !bg {
				c.u.focusList = true
			}
		} else {
			l.Navigate(path)
		}
	}
	return nil
}

// selectArgs checks the arguments of Select and returns what it does.
func selectArgs(a command.Args) (string, error) {
	what, err := one("Select", a, "ALL", "INVERT", "NONE", "TOGGLE", "SAMEASOTHER", "PROMPT", "PATTERN")
	if err != nil {
		return "", err
	}
	if a.Has("DESELECT") && what != "PATTERN" && what != "PROMPT" {
		return "", errors.New("DESELECT needs PATTERN or PROMPT")
	}
	return what, nil
}

func runSelect(c *cmdCtx, a command.Args) error {
	what, err := selectArgs(a)
	if err != nil {
		return err
	}
	l, tv := c.p.l, c.p.tv
	switch what {
	case "ALL":
		l.SelectAll()
	case "INVERT":
		l.InvertSelection()
	case "NONE":
		l.ClearSelection()
	case "TOGGLE":
		l.ToggleAtCursor()
	case "SAMEASOTHER":
		if o := c.other(); o != nil {
			l.SelectNames(o.SelectedSet())
		}
	case "PROMPT":
		tv.patternSelect = !a.Has("DESELECT")
		tv.pattern.Show("*")
		c.gtx.Execute(op.InvalidateCmd{})
	case "PATTERN":
		pat, err := app.ParsePattern(a.String("PATTERN"))
		if err != nil {
			return err
		}
		l.SelectPattern(pat, !a.Has("DESELECT"))
	}
	return nil
}

// setArgs checks the arguments of Set: several settings at once are fine,
// none is not.
func setArgs(a command.Args) error {
	names := []string{"VIEW", "HIDDEN", "SYSTEM", "DUAL", "HORIZONTAL", "TREE", "TOOLBAR", "SORT", "SORTORDER", "FOLDERSIZES"}
	if !slices.ContainsFunc(names, a.Has) {
		return errors.New("Set needs one of " + joinOr(names))
	}
	return nil
}

func runSet(c *cmdCtx, a command.Args) error {
	u, l := c.u, c.p.l
	if a.Has("SORT") || a.Has("SORTORDER") {
		s := l.Sort
		if v := a.String("SORT"); v != "" {
			// A new key sorts by it alone, like a click on a column header;
			// only the direction keeps the further levels.
			s = app.SortSpec{Key: sortKey(v), Desc: s.Desc}
		}
		switch a.String("SORTORDER") {
		case "asc":
			s.Desc = false
		case "desc":
			s.Desc = true
		case "toggle":
			s.Desc = !s.Desc
		}
		l.SetSortSpec(s)
	}
	if v := a.String("FOLDERSIZES"); v != "" {
		l.SetFolderSizes(switched(l.FolderSizes, v))
	}
	if v := a.String("VIEW"); v != "" {
		l.SetView(viewArgs[v])
	}
	if v := a.String("HIDDEN"); v != "" {
		l.SetShowHidden(switched(l.ShowHidden, v))
	}
	if v := a.String("SYSTEM"); v != "" {
		l.SetShowSystem(switched(l.ShowSystem, v))
	}
	if v := a.String("DUAL"); v != "" && switched(u.ws.Dual, v) != u.ws.Dual {
		u.ws.ToggleDual()
		u.focusList = true
	}
	if v := a.String("HORIZONTAL"); v != "" {
		u.ws.Horizontal = switched(u.ws.Horizontal, v)
	}
	if v := a.String("TREE"); v != "" {
		u.setTreeShown(switched(u.tree.show, v))
	}
	if v := a.String("TOOLBAR"); v != "" {
		u.toolbarOff = !switched(!u.toolbarOff, v)
	}
	return nil
}

func runFocus(c *cmdCtx, a command.Args) error {
	what, err := one("Focus", a, "OTHER", "TREE", "PATH", "LIST")
	if err != nil {
		return err
	}
	switch what {
	case "LIST":
		c.u.focusList = true
	case "OTHER":
		if !c.u.ws.Dual {
			return errNoOther
		}
		c.u.activate(1 - c.p.idx)
	case "TREE":
		c.u.focusTree(c.gtx)
	case "PATH":
		c.p.tv.crumb.StartEdit(c.p.l.Path)
		c.gtx.Execute(op.InvalidateCmd{})
	}
	return nil
}

// binding binds a key to a command line.
type binding struct {
	name     key.Name
	mods     key.Modifiers // exactly these modifiers
	optional key.Modifiers // and any of these
	line     string
}

func (b binding) matches(e key.Event) bool {
	return e.Name == b.name && e.Modifiers&^b.optional == b.mods
}

// defaultListBindings are the default keys of the lists that run commands;
// keymap.json changes them (keymap.go, Window.keys). Esc, Backspace in a
// filter and typing stay in listKey. The cursor keys come last
// (cursorBindings).
var defaultListBindings = append([]binding{
	{key.NameUpArrow, key.ModAlt, 0, "Go UP"},
	{key.NameDeleteBackward, 0, 0, "Go UP"},
	{key.NameLeftArrow, key.ModAlt, 0, "Go BACK"},
	{key.NameBack, 0, 0, "Go BACK"},
	{key.NameRightArrow, key.ModAlt, 0, "Go FORWARD"},
	{key.NameF5, 0, 0, "Go REFRESH"},
	{"A", key.ModShortcut, 0, "Select ALL"},
	{"I", key.ModShortcut, 0, "Select INVERT"},
	{key.NameSpace, key.ModShortcut, 0, "Select TOGGLE"},
	{"S", key.ModShortcut | key.ModShift, 0, "Select SAMEASOTHER"},
	{"F", key.ModShortcut, 0, "Search PANEL"},
	{"F", key.ModShortcut | key.ModShift, 0, "Filter PANEL"},
	{"+", key.ModShortcut, key.ModShift, "Select PROMPT"},
	{"-", key.ModShortcut, 0, "Select PROMPT DESELECT"},
	{"2", key.ModShortcut | key.ModShift, 0, "Set VIEW=large"}, // as in Explorer
	{"3", key.ModShortcut | key.ModShift, 0, "Set VIEW=medium"},
	{"5", key.ModShortcut | key.ModShift, 0, "Set VIEW=list"},
	{"6", key.ModShortcut | key.ModShift, 0, "Set VIEW=details"},
	{"H", key.ModShortcut, 0, "Set HIDDEN=toggle"},
	{"H", key.ModShortcut | key.ModShift, 0, "Set SYSTEM=toggle"},
	{key.NameF9, 0, 0, "Set DUAL=toggle"},
	{key.NameF9, key.ModShortcut, 0, "Set HORIZONTAL=toggle"},
	{key.NameF8, 0, 0, "Set TREE=toggle"},
	{key.NameTab, 0, 0, "Focus OTHER"},
	{"E", key.ModShortcut | key.ModShift, 0, "Focus TREE"},
	{key.NameF4, 0, 0, "Focus PATH"},
	{"L", key.ModShortcut, 0, "Focus PATH"},
	{"S", key.ModShortcut | key.ModAlt, 0, "Sizes"},
	{"P", key.ModShortcut | key.ModShift, 0, "CommandLine"},
	{key.NameReturn, 0, 0, "Open"},
	{key.NameEnter, 0, 0, "Open"},
	{"C", key.ModShortcut, 0, "Clipboard COPY"},
	{key.NameInsert, key.ModShortcut, 0, "Clipboard COPY"}, // CUA
	{"X", key.ModShortcut, 0, "Clipboard CUT"},
	{"V", key.ModShortcut, 0, "Clipboard PASTE"},
	{key.NameInsert, key.ModShift, 0, "Clipboard PASTE"},
	{"V", key.ModShortcut | key.ModShift, 0, "Clipboard PASTELINK"},
	{key.NameDeleteForward, 0, 0, "Delete"},
	{key.NameDeleteForward, key.ModShift, 0, "Delete PERMANENT"},
	{key.NameF2, 0, 0, "Rename"},
	{key.NameF2, key.ModShift, 0, "Rename PANEL"},
	{"N", key.ModShortcut, 0, "CreateFolder"},
	{"Z", key.ModShortcut, 0, "Undo"},
	{"T", key.ModShortcut, 0, "Tab DUPLICATE"},
	{"W", key.ModShortcut, 0, "Tab CLOSE"},
	{key.NameTab, key.ModShortcut, 0, "Tab NEXT"},
	{key.NameTab, key.ModShortcut | key.ModShift, 0, "Tab PREV"},
	{"Q", key.ModShortcut | key.ModShift, 0, "Tab QUESTION"},
	{"D", key.ModShortcut, 0, "Favorite TOGGLE"},
	{"K", key.ModShortcut, 0, "Keymap"},
	{"B", key.ModShortcut | key.ModShift, 0, "Toolbars"},
	{",", key.ModShortcut, 0, "Settings"},
	{key.NameF1, 0, 0, "About"},
	{key.NameF10, key.ModShift, 0, "ContextMenu"},
}, cursorBindings(true)...)

// keyLabels are the names of keys in menus where key.Name is a symbol.
var keyLabels = map[key.Name]string{
	key.NameReturn: "Enter", key.NameEnter: "Enter", key.NameDeleteForward: "Del",
	key.NameDeleteBackward: "Backspace", key.NameInsert: "Ins", key.NameEscape: "Esc",
	key.NameUpArrow: "Up", key.NameDownArrow: "Down", key.NameLeftArrow: "Left", key.NameRightArrow: "Right",
	key.NameHome: "Home", key.NameEnd: "End", key.NamePageUp: "PgUp", key.NamePageDown: "PgDn",
	"+": "Plus", "-": "Minus",
}

// label is the text of b in a menu, e.g. "Ctrl+Shift+V".
func (b binding) label() string {
	s := ""
	if b.mods&key.ModCommand != 0 { // the shortcut modifier on macOS
		s += "Cmd+"
	}
	if b.mods&key.ModCtrl != 0 {
		s += "Ctrl+"
	}
	if b.mods&key.ModAlt != 0 {
		s += "Alt+"
	}
	if b.mods&key.ModShift != 0 {
		s += "Shift+"
	}
	if l, ok := keyLabels[b.name]; ok {
		return s + l
	}
	return s + string(b.name)
}

// sameLine reports whether two command lines are the same, ignoring case
// and spacing.
func sameLine(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
}

// shortcutIn returns the key of line in binding table bs (the list's or the
// tree's), "" if none.
func shortcutIn(bs []binding, line string) string {
	for _, b := range bs {
		if sameLine(b.line, line) {
			return b.label()
		}
	}
	return ""
}

// lookupBinding returns the command line bound to e in bs.
func lookupBinding(bs []binding, e key.Event) (string, bool) {
	for _, b := range bs {
		if b.matches(e) {
			return b.line, true
		}
	}
	return "", false
}

// bindingFilters returns the key filters for the keys of bs on tag.
func bindingFilters(tag event.Tag, bs []binding) []event.Filter {
	out := make([]event.Filter, len(bs))
	for i, b := range bs {
		out[i] = key.Filter{Focus: tag, Name: b.name, Required: b.mods, Optional: b.optional}
	}
	return out
}

// runBinding runs the command line of a key in pane p. Errors show as a
// dialog, but a key whose command has nothing to work on does nothing, as
// before there were commands (no other lister, no files, nothing to undo).
func (u *Window) runBinding(gtx layout.Context, p paneParts, line string) {
	u.runReported(gtx, cmdTarget{p: p, via: viaKey}, line)
}

// runReported runs line on x for a key or a menu: an error shows as a
// dialog in the tab of x (also one from the background), nothing to do
// stays silent.
func (u *Window) runReported(gtx layout.Context, x cmdTarget, line string) {
	report := func(err error) {
		if err != nil && !isDisabled(err) {
			u.cmdError(x, line, err)
		}
	}
	if err := u.runCommandOn(gtx, x, line, report); !errors.Is(err, errPending) {
		report(err)
	}
}

// cmdItem adds menu item it that runs line on x: the key text comes from
// the binding table, and the item is greyed out if the command has nothing
// to do there.
func (u *Window) cmdItem(b *menuBuilder, it widget.MenuItem, x cmdTarget, line string) {
	if it.Shortcut == "" { // the favorites menu shows the path there
		bs := u.keys.list
		if x.tree {
			bs = u.keys.tree
		}
		it.Shortcut = shortcutIn(bs, line)
	}
	it.Disabled = it.Disabled || u.commandDisabled(x, line)
	x.via = viaMenu
	b.add(it, func(gtx layout.Context) { u.runReported(gtx, x, line) })
}

// cmdHistoryLen is how many command lines the command bar remembers.
const cmdHistoryLen = 20

// showCommandBar opens the command bar of pane p.
func (u *Window) showCommandBar(gtx layout.Context, p paneParts) {
	p.tv.cmdBar.History = u.cmdHistory
	p.tv.cmdBar.Complete = true
	p.tv.cmdBar.Show("")
	p.tv.cmdSug.reset() // list the folders again
	gtx.Execute(op.InvalidateCmd{})
}

// layoutCommandBar draws the command bar of pane p. A submitted line runs
// at the start of the next frame (runCommandBar), with the input handling,
// not in the middle of the layout.
func (u *Window) layoutCommandBar(gtx layout.Context, p paneParts) layout.Dimensions {
	tv := p.tv
	if !tv.cmdBar.Open {
		return layout.Dimensions{}
	}
	if s, ok := tv.cmdBar.Layout(gtx, u.th, "Command:"); ok {
		tv.cmdLine, tv.cmdPending = s, true
		gtx.Execute(op.InvalidateCmd{})
	}
	if line, caret, ok := tv.cmdBar.Query(); ok {
		c := commands.Complete(line, caret)
		tv.cmdQuery = cmdQuery{line: line, caret: caret, seq: tv.cmdBar.Seq(), c: c}
		u.suggestCmdPaths(&tv.cmdSug, c, p.l.Path, u.otherFolder(p.idx), p.l.Visibility())
		gtx.Execute(op.InvalidateCmd{})
	}
	tv.cmdBar.Info = commandSyntax(tv.cmdBar.Text())
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, tv.cmdBar.Height(gtx, u.th))}
}

// cmdQuery is a completion asked for by the command bar.
type cmdQuery struct {
	line  string
	caret int
	seq   int // InputBar.Seq when asked
	c     command.Completion
	dir   bool // for a path field (field Path): folders of line, not c
}

// cmdPathExts are the files to suggest for a path argument: all for one
// that may name files, else none.
func cmdPathExts(files bool) []string {
	if files {
		return app.AllFiles
	}
	return nil
}

// suggestCmdPaths shows completion c with s: with a path value its paths
// follow (relative to folder base, hidden ones as vis allows), listed in
// the background; without one at once.
func (u *Window) suggestCmdPaths(s *pathSuggest, c command.Completion, base, dest string, vis app.Visibility) {
	q := c.Path
	if q == nil {
		s.show(nil)
		return
	}
	if exts := cmdPathExts(q.Files); len(exts) != len(s.exts) {
		s.reset() // another kind of argument: list again
		s.exts = exts
	}
	if q.Var == "" {
		s.base = base
		u.suggest(s, q.Value, vis)
		return
	}
	// After {source} or {dest}: the entries of that folder, with the typed
	// rest as an absolute path (no drives, no base).
	dir := base
	if q.Var == "dest" {
		dir = dest
	}
	v := varValue(q)
	if app.IsPseudo(dir) || !strings.HasPrefix(v, `\`) && !strings.HasPrefix(v, "/") {
		s.show(nil)
		return
	}
	s.base = ""
	u.suggest(s, strings.TrimRight(dir, `\/`)+v, vis)
}

// varValue is the path typed after {source} or {dest}: right after it the
// entries of its folder are asked for.
func varValue(q *command.PathQuery) string {
	if q.Value == "" {
		return `\`
	}
	return q.Value
}

// otherFolder returns the folder of the lister beside pane idx, "" with
// one lister ({dest}).
func (u *Window) otherFolder(idx int) string {
	if !u.ws.Dual {
		return ""
	}
	return u.ws.Panes[1-idx].Lister().Path
}

// showCmdPaths shows the completions of the last query of the command bar
// with paths, the suggestions of cmdSug for its path value.
func (tv *tabView) showCmdPaths(paths []widget.Suggestion) {
	tv.cmdBar.SetCompletions(cmdCompletions(tv.cmdQuery.c, paths))
}

// cmdCompletions returns what the list of a command line shows for
// completion c: its items, then paths (the suggestions for its path
// value), with the part of the line they replace.
func cmdCompletions(c command.Completion, paths []widget.Suggestion) (from, to int, items []widget.Completion) {
	items = make([]widget.Completion, 0, len(c.Items)+len(paths))
	for _, it := range c.Items {
		items = append(items, widget.Completion{Text: it.Text, Label: it.Label})
	}
	from, to = c.From, c.To
	if q := c.Path; q != nil {
		from, to = q.From, q.To
		parent, _ := splitQuery(q.Value)
		if q.Var != "" {
			parent, _ = splitQuery(varValue(q))
		}
		for _, s := range paths {
			p, label := s.Path, s.Path
			if q.Var != "" {
				// Asked for as a full path: back to the part after the
				// placeholder.
				label = p[strings.LastIndexAny(p, `\/`)+1:]
				p = parent + label
			} else if parent != "" && strings.HasPrefix(p, parent) {
				label = p[len(parent):]
			}
			if !s.File && !strings.HasSuffix(p, `\`) && !strings.HasSuffix(p, "/") {
				p, label = p+`\`, label+`\`
			}
			items = append(items, widget.Completion{Text: command.PathValue(p, !s.File), Label: label})
		}
	}
	return from, to, items
}

// cursorLine returns the line of text that byte offset caret is in: its
// start and end (before the "\n").
func cursorLine(text string, caret int) (start, end int) {
	caret = min(max(caret, 0), len(text))
	start = strings.LastIndexByte(text[:caret], '\n') + 1
	end = len(text)
	if i := strings.IndexByte(text[caret:], '\n'); i >= 0 {
		end = caret + i
	}
	return start, end
}

// shiftCompletion returns completion c of a line moved by off bytes: the
// parts it replaces in the text the line starts at off in.
func shiftCompletion(c command.Completion, off int) command.Completion {
	c.From += off
	c.To += off
	if c.Path != nil {
		q := *c.Path
		q.From += off
		q.To += off
		c.Path = &q
	}
	return c
}

// commandSyntax is the syntax of the command that line starts with, "" if
// none is known.
func commandSyntax(line string) string {
	name, _, _ := strings.Cut(strings.TrimSpace(line), " ")
	return commands.Syntax(name)
}

// runCommandBar runs the line submitted in the command bar of pane p. On
// success the bar closes; an error shows below the input, which stays.
func (u *Window) runCommandBar(gtx layout.Context, p paneParts) {
	tv := p.tv
	if !tv.cmdPending {
		return
	}
	tv.cmdPending = false
	line := strings.TrimSpace(tv.cmdLine)
	if line == "" {
		tv.cmdBar.Close()
		u.focusList = true
		return
	}
	if n := len(u.cmdHistory); n == 0 || u.cmdHistory[n-1] != line {
		u.cmdHistory = append(u.cmdHistory, line)
		if len(u.cmdHistory) > cmdHistoryLen {
			u.cmdHistory = slices.Delete(u.cmdHistory, 0, len(u.cmdHistory)-cmdHistoryLen)
		}
	}
	tv.cmdBar.History = u.cmdHistory
	done := func(err error) { u.commandBarDone(tv, p.l, line, err) }
	if err := u.runCommandOn(gtx, cmdTarget{p: p, via: viaCommandLine}, line, done); !errors.Is(err, errPending) {
		done(err) // else the bar stays open until the background check ends
	}
}

// commandBarDone ends the command line of the bar of tv with outcome err:
// an error shows below the input, which stays; success closes the bar. l
// is the lister of the bar: a late error shows in its tab.
func (u *Window) commandBarDone(tv *tabView, l *app.Lister, line string, err error) {
	defer u.invalidate()
	if err != nil {
		if tv.cmdBar.Open {
			tv.cmdBar.Hint = err.Error()
		} else if !isDisabled(err) { // closed while the check ran
			u.tabError(l, "Command failed", line+"\n"+err.Error())
		}
		return
	}
	if !tv.cmdBar.Open {
		return // closed while the check ran: leave the focus where it is
	}
	tv.cmdBar.Close()
	// Back to the list, unless the command moved the focus elsewhere (the
	// rename editor ends when it loses the focus).
	if !tv.crumb.Editing && !u.tree.focusReq && !tv.pattern.Open && !tv.list.Renaming() {
		u.focusList = true
	}
}
