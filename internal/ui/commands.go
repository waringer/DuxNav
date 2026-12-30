package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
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
	// run is the line of the command or prompt bar the command comes from,
	// nil if it comes from elsewhere.
	run *cmdRun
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
	// line is the command line.
	line string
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

// laterLimit is how long later waits for its check (a variable for the
// tests): a drive that does not answer must not start something minutes
// later, nor keep a sequence waiting.
var laterLimit = 30 * time.Second

// errNoAnswer is the outcome of a check that did not answer in time.
type errNoAnswer time.Duration

func (e errNoAnswer) Error() string {
	return fmt.Sprintf("no answer after %v", time.Duration(e).Round(time.Second))
}

func (e errNoAnswer) ErrText() string {
	return i18n.Tf("no answer after %v", time.Duration(e).Round(time.Second))
}

// later runs check off the UI thread, which never touches the file system
// itself (the UI stays responsive). If check succeeds, act runs on the UI
// thread; the outcome of both goes to c.done. later returns errPending.
//
// A check that takes longer than laterLimit ends with errNoAnswer; its
// answer, if it still comes, is dropped (logged), act never runs. act does
// not run either if the tab of the command was closed meanwhile. After Esc
// in the bar of the command (cancelRun) neither act nor c.done runs.
//
// The tab shows the command while it waits (layoutLoading), and the same
// command does not start again meanwhile: later returns errStillRunning.
func (c *cmdCtx) later(check func() (act func() error, err error)) error {
	return c.laterFor(laterLimit, true, check)
}

// laterWait is later without a time limit, for what Windows itself opens
// (the log, the recycle bin): a program slow to start is no error.
func (c *cmdCtx) laterWait(check func() (act func() error, err error)) error {
	return c.laterFor(0, true, check)
}

// laterOpening is later with time limit limit (0: none) for commands that
// show what they start themselves (BeginOpen) and decide themselves whether
// it starts twice.
func (c *cmdCtx) laterOpening(limit time.Duration, check func() (act func() error, err error)) error {
	return c.laterFor(limit, false, check)
}

func (c *cmdCtx) laterFor(limit time.Duration, show bool, check func() (act func() error, err error)) error {
	u, done, owner, run := c.u, c.done, c.owner, c.run
	end := func() {}
	if show {
		var err error
		if end, err = c.beginWaiting(); err != nil {
			return err
		}
	}
	var l *app.Lister
	if !c.tree {
		l = c.p.l
	}
	var decided atomic.Bool // the first of answer and time limit wins
	// ended takes the command off its tab and reports whether its outcome
	// still counts.
	ended := func() bool {
		end()
		if run != nil && run.cancelled {
			dlog.Printf("command: cancelled, result dropped")
			return false
		}
		return true
	}
	finish := func(err error) {
		if done != nil {
			done(err)
		}
	}
	answered := func(act func() error, err error) {
		u.post(func() {
			if ended() {
				u.laterDone(l, owner, act, err, finish)
			}
		})
	}
	if limit > 0 {
		t := time.AfterFunc(limit, func() {
			if decided.CompareAndSwap(false, true) {
				u.post(func() {
					if ended() {
						finish(errNoAnswer(limit))
					}
				})
			}
		})
		go func() {
			act, err := check()
			if !decided.CompareAndSwap(false, true) {
				dlog.Printf("command: late answer dropped (err %v)", err)
				return
			}
			t.Stop()
			answered(act, err)
		}()
		return errPending
	}
	go func() { answered(check()) }()
	return errPending
}

// laterDone runs act of a check that answered (err nil), unless tab l was
// closed meanwhile, and hands the outcome to finish; on the UI thread.
func (u *Window) laterDone(l *app.Lister, owner *cmdSeq, act func() error, err error, finish func(error)) {
	if err == nil {
		if l != nil && !u.tabOpen(l) {
			dlog.Printf("command: tab closed, result dropped")
		} else {
			u.jobOwner = owner // jobs act starts belong to the sequence
			err = act()
			u.jobOwner = nil
		}
	}
	finish(err)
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
	if !c.u.ws.Both() {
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
var errNoOther = i18n.Errorf("no other lister")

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
	"details": app.ViewDetails, "power": app.ViewPower, "list": app.ViewList, "medium": app.ViewIcons, "large": app.ViewLargeIcons,
	"xlarge": app.ViewXLargeIcons, "huge": app.ViewHugeIcons,
}

func newCommands() *command.Registry[*cmdCtx] {
	r := &command.Registry[*cmdCtx]{}
	r.Register(command.Spec[*cmdCtx]{
		Name: "Go",
		Args: append(flags("UP", "BACK", "FORWARD", "REFRESH", "ADMIN", "GRANT", "THISPC", "RECYCLEBIN", "NEWTAB", "BACKGROUND", "OTHER", "MENU"),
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
			{Name: "VIEW", Kind: command.Enum, Values: append(slices.Clone(viewNames), settingCycle, viewLarger, viewSmaller)},
			{Name: "HIDDEN", Kind: command.Enum, Values: switchArg},
			{Name: "SYSTEM", Kind: command.Enum, Values: switchArg},
			{Name: "DUAL", Kind: command.Enum, Values: switchArg},
			{Name: "HORIZONTAL", Kind: command.Enum, Values: switchArg},
			{Name: "TREE", Kind: command.Enum, Values: switchArg},
			{Name: "VIEWER", Kind: command.Enum, Values: switchArg},
			{Name: "VIEWERMODE", Kind: command.Enum, Values: append(slices.Clone(viewerModes), settingCycle)},
			{Name: "TOOLBAR", Kind: command.Enum, Values: switchArg},
			{Name: "SORT", Kind: command.Enum, Values: sortNames[:]}, // as saved in the session
			{Name: "THEN", Kind: command.Enum, Values: sortNames[:]},
			{Name: "SORTORDER", Kind: command.Enum, Values: []string{"asc", "desc", "toggle"}},
			{Name: "GROUP", Kind: command.Enum, Values: groupArgs()},
			{Name: "FOLDERSIZES", Kind: command.Enum, Values: switchArg},
		},
		CheckArgs: setArgs,
		Run:       runSet,
		Checked:   setChecked,
		Enabled: func(c *cmdCtx, a command.Args) error {
			// Automatic folder sizes not where AutoRefused (only local drives).
			if a.Has("FOLDERSIZES") && c.p.l.Sizes.AutoRefused(c.p.l.Path) {
				return notHere("Set FOLDERSIZES")
			}
			// Origin and date deleted only in the recycle bin, the folder
			// only in search results.
			if v := a.String("SORT"); v != "" && !sortIn(sortKey(v), colKind(c.p.l.Path)) {
				return notHere("Set SORT")
			}
			if v := a.String("THEN"); v != "" && !sortIn(sortKey(v), colKind(c.p.l.Path)) {
				return notHere("Set THEN")
			}
			return groupEnabled(c, a)
		},
	})
	r.Register(command.Spec[*cmdCtx]{
		Name: "Column",
		Args: append(flags("RESET"),
			command.ArgSpec{Name: "SHOW", Kind: command.Enum, Values: columnIDs()},
			command.ArgSpec{Name: "HIDE", Kind: command.Enum, Values: columnIDs()},
			command.ArgSpec{Name: "TOGGLE", Kind: command.Enum, Values: columnIDs()},
			command.ArgSpec{Name: "FIT", Kind: command.Enum, Values: append(columnIDs(), fitAll)},
			command.ArgSpec{Name: "FILL", Kind: command.Enum, Values: append(columnIDs(), fillNone)}),
		CheckArgs: oneOf("Column", columnArgs...),
		Run:       runColumn,
		Enabled:   columnEnabled,
		Checked:   columnChecked,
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
	registerGroupCommand(r)
	registerKeymapCommand(r)
	registerToolbarsCommand(r)
	registerToolbarCommand(r)
	registerSettingsCommand(r)
	registerDiagnosticsCommand(r)
	registerBackupCommand(r)
	registerAboutCommand(r)
	registerUpdateCommand(r)
	registerPresetCommand(r)
	registerRenamePresetCommand(r)
	registerFilterPresetCommand(r)
	registerSearchCommand(r)
	registerFilterCommand(r)
	registerJobsCommand(r)
	return r
}

// goArgs checks which arguments of Go go together and returns what it
// does (CheckArgs).
func goArgs(a command.Args) (string, error) {
	what, err := one("Go", a, "UP", "BACK", "FORWARD", "REFRESH", "ADMIN", "GRANT", "PATH", "THISPC", "RECYCLEBIN")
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

// goEnabled: BACK and FORWARD need that many steps of history, ADMIN and
// GRANT a denied location; OTHER needs the other lister.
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
		what == "ADMIN" && !l.CanRetryAsAdmin() || what == "GRANT" && !l.CanGrantAccess() ||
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
	case "ADMIN":
		l.RetryAsAdmin()
	case "GRANT":
		return c.grantAccess(l)
	case "PATH", "THISPC", "RECYCLEBIN":
		path := app.ThisPC
		switch what {
		case "PATH":
			// Relative to the lister of the command also with OTHER, as the
			// suggestions of the command bar are.
			if path, err = goPath(c.p.l.Path, a.Marked("PATH")); err != nil {
				return err
			}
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
	names := []string{"VIEW", "HIDDEN", "SYSTEM", "DUAL", "HORIZONTAL", "TREE", "VIEWER", "VIEWERMODE", "TOOLBAR", "SORT", "THEN", "SORTORDER", "GROUP", "FOLDERSIZES"}
	if !slices.ContainsFunc(names, a.Has) {
		return errors.New("Set needs one of " + joinOr(names))
	}
	if v := a.String("THEN"); v != "" && v == a.String("SORT") {
		return errors.New("SORT and THEN need different columns")
	}
	return nil
}

func runSet(c *cmdCtx, a command.Args) error {
	u, l := c.u, c.p.l
	if a.Has("SORT") || a.Has("SORTORDER") || a.Has("THEN") {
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
		if v := a.String("THEN"); v != "" {
			s = s.Added(sortKey(v))
		}
		l.SetSortSpec(s)
	}
	if v := a.String("FOLDERSIZES"); v != "" {
		l.SetFolderSizes(switched(l.FolderSizes, v))
	}
	if v := a.String("VIEW"); v != "" {
		l.SetView(viewAfter(l.View, v))
	}
	if v := a.String("GROUP"); v != "" {
		l.SetGroup(groupOf(v))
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
	if v := a.String("VIEWER"); v != "" {
		u.setViewerShown(switched(u.viewer.show, v))
	}
	if v := a.String("VIEWERMODE"); v != "" {
		u.setViewerMode(strings.ToLower(v))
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
		if !c.u.ws.Both() {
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
