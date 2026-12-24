package ui

import (
	"errors"
	"fmt"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gioui.org/op"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/rename"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
)

// notHere is the error of a command that has nothing to work on in its
// context (no files, nothing to undo, a single tab). A key does nothing
// then, the command bar says so and a menu greys the item out. Commands
// report it from Enabled.
func notHere(cmd string) error { return command.Disabled(cmd) }

// files returns the paths given as positional values, else the items of c.
func (c *cmdCtx) files(a command.Args) []string {
	if p := a.Values("FILES"); len(p) > 0 {
		return p
	}
	return c.Items()
}

// hasFiles reports whether files has any, without collecting them (Enabled
// is asked in every frame).
func (c *cmdCtx) hasFiles(a command.Args) bool {
	if c.items == nil && !c.tree && len(a.Values("FILES")) == 0 {
		return hasTargets(c.p.l)
	}
	return len(c.files(a)) > 0
}

// needFiles is the Enabled of the commands that work on files.
func needFiles(cmd string) func(c *cmdCtx, a command.Args) error {
	return func(c *cmdCtx, a command.Args) error {
		if !c.hasFiles(a) {
			return notHere(cmd)
		}
		return nil
	}
}

// filesArg is the positional argument of the commands that take paths.
var filesArg = command.ArgSpec{Name: "FILES", Kind: command.Path, Files: true}

func registerFileCommands(r *command.Registry[*cmdCtx]) {
	r.Register(command.Spec[*cmdCtx]{
		Name:       "Open",
		Args:       append(flags("NEWTAB", "BACKGROUND", "OTHER", "CONTAINING", "LINKTARGET"), command.ArgSpec{Name: "PATH", Kind: command.Path, Files: true}),
		Positional: "PATH",
		Run:        runOpen,
		CheckArgs: func(a command.Args) error {
			if a.Has("CONTAINING") && a.Has("LINKTARGET") {
				return errContainingLinkTarget
			}
			if a.Has("LINKTARGET") && a.Has("PATH") {
				return errLinkTargetPath
			}
			if a.Has("BACKGROUND") && !a.Has("NEWTAB") {
				return errBackgroundNewTab
			}
			return nil
		},
		Enabled: func(c *cmdCtx, a command.Args) error {
			if a.Has("LINKTARGET") { // a symbolic link or junction
				i, ok := c.cursor()
				if !ok || !linkEntry(c.p.l, i) {
					return notHere("Open LINKTARGET")
				}
				if a.Has("OTHER") && c.other() == nil {
					return errNoOther
				}
				return nil
			}
			// CONTAINING: the folder of PATH, else of the search hit.
			if a.Has("CONTAINING") && !a.Has("PATH") {
				if _, ok := c.cursor(); !ok || !app.IsSearch(c.p.l.Path) {
					return notHere("Open CONTAINING")
				}
				if a.Has("OTHER") && c.other() == nil {
					return errNoOther
				}
				return nil
			}
			if a.Has("PATH") { // file or folder is known only when it runs
				if a.Has("OTHER") && c.other() == nil {
					return errNoOther
				}
				return nil
			}
			i, ok := c.cursor()
			if !ok || !openable(c.p.l, i) {
				return notHere("Open")
			}
			// A new tab or the other lister opens folders only.
			if (a.Has("NEWTAB") || a.Has("OTHER")) && !c.p.l.Entry(i).IsDir() {
				return notHere("Open")
			}
			if a.Has("OTHER") && c.other() == nil {
				return errNoOther
			}
			return nil
		},
	})
	r.Register(command.Spec[*cmdCtx]{
		Name: "Run",
		Each: "EACH",
		Args: append(flags("ADMIN", "EACH", "DIRECT"),
			command.ArgSpec{Name: "PATH", Kind: command.Path, Files: true},
			command.ArgSpec{Name: "DIR", Kind: command.Path},
			command.ArgSpec{Name: "ARGS", Kind: command.String}),
		Positional: "ARGS",
		CheckArgs: func(a command.Args) error {
			if !a.Has("PATH") {
				return errRunNeedsPath
			}
			if a.Has("ADMIN") && a.Has("DIRECT") {
				return errRunDirectAdmin
			}
			return nil
		},
		Run: runRun,
	})
	r.Register(command.Spec[*cmdCtx]{
		Name: "Clipboard",
		Args: append(flags("COPY", "CUT", "PASTE", "PASTELINK", "COPYPATHS", "COPYNAMES"), filesArg, command.ArgSpec{Name: "TO", Kind: command.Path},
			command.ArgSpec{Name: "TYPE", Kind: command.Enum, Values: []string{"shortcut", "hard", "symbolic", "junction"}}, command.ArgSpec{Name: "RELATIVE", Kind: command.Flag}),
		Positional: "FILES",
		CheckArgs:  checkArgs(clipboardArgs),
		Run:        runClipboard,
		Enabled:    clipboardEnabled,
	})
	r.Register(command.Spec[*cmdCtx]{
		Name:       "Delete",
		Args:       append(flags("PERMANENT", "RECYCLEBIN"), filesArg),
		Positional: "FILES",
		Run: func(c *cmdCtx, a command.Args) error {
			if a.Has("RECYCLEBIN") {
				return c.u.emptyBin(c)
			}
			if paths := binDeleteItems(c, a); paths != nil {
				c.u.removeFromBin(c.p.l, paths)
				return nil
			}
			c.u.remove(c.p.l, c.files(a), a.Has("PERMANENT"))
			return nil
		},
		Enabled: func(c *cmdCtx, a command.Args) error {
			switch {
			case a.Has("RECYCLEBIN"):
				if !hasRecycleBin {
					return notHere("Delete")
				}
				return nil
			case len(a.Values("FILES")) == 0 && c.p.l.Path == app.RecycleBin && hasBinItems(c, nil):
				return nil
			}
			return needFiles("Delete")(c, a)
		},
	})
	for _, move := range []bool{false, true} {
		name := "Copy"
		if move {
			name = "Move"
		}
		r.Register(command.Spec[*cmdCtx]{
			Name:       name,
			Args:       []command.ArgSpec{filesArg, {Name: "TO", Kind: command.Path}},
			Positional: "FILES",
			Enabled: func(c *cmdCtx, a command.Args) error {
				if !c.hasFiles(a) {
					return notHere(name)
				}
				if !a.Has("TO") {
					o := c.other()
					if o == nil {
						return errNoOther
					}
					if app.IsPseudo(o.Path) {
						return notHere(name)
					}
				}
				return nil
			},
			Run: func(c *cmdCtx, a command.Args) error {
				paths := c.files(a)
				if !a.Has("TO") {
					c.u.transferTo(paths, c.other().Path, move, c.askTab())
					return nil
				}
				u, base, raw, one, from := c.u, c.p.l.Path, a.String("TO"), len(paths) == 1, c.askTab()
				return c.later(func() (func() error, error) {
					to, into, err := resolveTo(base, raw, one)
					if err != nil {
						return nil, err
					}
					return func() error {
						if into {
							u.transferTo(paths, to, move, from)
						} else {
							u.transferAs(paths[0], to, move, from)
						}
						return nil
					}, nil
				})
			},
		})
	}
	r.Register(command.Spec[*cmdCtx]{
		Name: "Rename",
		// PATTERN renames the items by a rename pattern; its placeholders are
		// its own, not those of the line. PANEL opens the rename panel with
		// its preview instead, PATTERN in its field. PRESET renames by the
		// steps of a rename preset, with PANEL it loads them in the panel.
		// RECURSIVE (with PATTERN, PRESET or PANEL) renames the files in the
		// selected folders and their subfolders instead of the folders; the
		// panel opens with "Include subfolders" checked. PANEL CLOSE closes the
		// panel.
		Args: []command.ArgSpec{
			{Name: "PATTERN", Kind: command.String, Raw: true, Placeholders: renameHints()},
			{Name: "PRESET", Kind: command.String, Suggest: suggestRename},
			{Name: "PANEL", Kind: command.Flag},
			{Name: "RECURSIVE", Kind: command.Flag},
			{Name: "CLOSE", Kind: command.Flag},
		},
		CheckArgs: func(a command.Args) error {
			if a.Has("CLOSE") {
				if !a.Has("PANEL") || a.Has("PATTERN") || a.Has("PRESET") || a.Has("RECURSIVE") {
					return errRenameClose
				}
				return nil
			}
			if a.Has("PATTERN") && a.Has("PRESET") {
				_, err := one("Rename", a, "PATTERN", "PRESET")
				return err
			}
			if a.Has("RECURSIVE") && !a.Has("PANEL") && !a.Has("PATTERN") && !a.Has("PRESET") {
				return errRenameRecursive
			}
			return nil
		},
		Run: func(c *cmdCtx, a command.Args) error {
			if a.Has("CLOSE") {
				c.u.closeRenamePanel()
				return nil
			}
			var preset renamePreset
			if a.Has("PRESET") {
				p, ok := c.u.renamePresetNamed(a.String("PRESET"))
				if !ok {
					c.u.renamePresetMissing(a.String("PRESET"))
					return nil
				}
				preset = p
			}
			if a.Has("PANEL") {
				var steps []renameStep // the last ones
				switch {
				case a.Has("PATTERN"):
					steps = []renameStep{patternStep(a.String("PATTERN"))}
				case a.Has("PRESET"):
					steps = preset.steps
				}
				c.u.openRenamePanel(c.p.l, renameItems(c.p.l), steps, "", a.Has("RECURSIVE"))
				c.gtx.Execute(op.InvalidateCmd{})
				return nil
			}
			if a.Has("RECURSIVE") {
				var p rename.Pipeline
				var err error
				if a.Has("PATTERN") {
					p, err = patternPipeline(a.String("PATTERN"))
				} else {
					p, err = presetPipeline(preset)
				}
				if err != nil {
					return err
				}
				return c.renameTree(p)
			}
			switch {
			case a.Has("PATTERN"):
				return c.renameByPattern(a.String("PATTERN"))
			case a.Has("PRESET"):
				return c.renameBySteps(preset)
			}
			i, _ := c.cursor()
			c.u.startRename(c.p, i)
			c.gtx.Execute(op.InvalidateCmd{})
			return nil
		},
		Enabled: func(c *cmdCtx, a command.Args) error {
			// An unknown preset is not grey: Run says so (a key bound to it
			// would do nothing without a word).
			if a.Has("CLOSE") {
				if !c.u.renamePanel.show {
					return notHere("Rename PANEL CLOSE")
				}
				return nil
			}
			if a.Has("PATTERN") || a.Has("PRESET") || a.Has("PANEL") {
				if !hasTargets(c.p.l) {
					return notHere("Rename")
				}
				return nil
			}
			if i, ok := c.cursor(); !ok || app.IsPseudo(c.p.l.Path) && !app.IsSearch(c.p.l.Path) || c.p.l.Busy(i) {
				return notHere("Rename")
			}
			return nil
		},
	})
	r.Register(command.Spec[*cmdCtx]{
		Name: "CreateFolder",
		Args: []command.ArgSpec{{Name: "NAME", Kind: command.String}},
		Run:  runCreateFolder,
		Enabled: func(c *cmdCtx, _ command.Args) error {
			if app.IsPseudo(c.p.l.Path) {
				return notHere("CreateFolder")
			}
			return nil
		},
	})
	r.Register(command.Spec[*cmdCtx]{
		Name: "Restore",
		// OTHER restores into the folder of the other lister, TO into a
		// folder (one item: as that path); else to the original places.
		Args: append(flags("OTHER"), command.ArgSpec{Name: "TO", Kind: command.Path}),
		CheckArgs: func(a command.Args) error {
			if a.Has("OTHER") && a.Has("TO") {
				_, err := one("Restore", a, "OTHER", "TO")
				return err
			}
			return nil
		},
		Run: func(c *cmdCtx, a command.Args) error {
			l, paths := c.p.l, binItems(c)
			switch {
			case a.Has("OTHER"):
				dir := c.other().Path
				c.u.restoreTo(restoreInto(l, paths, dir), dir, c.askTab())
				return nil
			case a.Has("TO"):
				items := restoreInto(l, paths, "")
				u, base, raw, from := c.u, app.RecycleBin, a.String("TO"), c.askTab()
				if o := c.other(); o != nil && !app.IsPseudo(o.Path) {
					base = o.Path // the bin itself is no folder to start from
				}
				return c.later(func() (func() error, error) {
					to, into, err := resolveTo(base, raw, len(items) == 1)
					if err != nil {
						return nil, err
					}
					return func() error {
						if !into {
							items[0].Dst = to
							u.restoreTo(items, filepath.Dir(to), from)
							return nil
						}
						for i := range items {
							items[i].Dst = filepath.Join(to, items[i].Dst)
						}
						u.restoreTo(items, to, from)
						return nil
					}, nil
				})
			}
			items := restoreItems(l, paths)
			if len(items) == 0 {
				return notHere("Restore")
			}
			c.u.addJob(job.RestoreSpec(items), jobFollow{from: c.askTab()})
			return nil
		},
		Enabled: func(c *cmdCtx, a command.Args) error {
			if c.tree || c.p.l.Path != app.RecycleBin {
				return notHere("Restore") // search hits have Ext too, but are no items of the bin
			}
			if a.Has("OTHER") {
				o := c.other()
				if o == nil {
					return errNoOther
				}
				if app.IsPseudo(o.Path) {
					return notHere("Restore")
				}
			}
			if a.Has("OTHER") || a.Has("TO") {
				if !hasBinItems(c, isBinItem) {
					return notHere("Restore")
				}
				return nil
			}
			if !hasBinItems(c, hasOrigin) {
				return notHere("Restore")
			}
			return nil
		},
	})
	r.Register(command.Spec[*cmdCtx]{
		Name: "Undo",
		Run: func(c *cmdCtx, _ command.Args) error {
			c.u.undoLast(c.p.l)
			return nil
		},
		Enabled: func(c *cmdCtx, _ command.Args) error {
			if len(c.u.jobs.undo) == 0 {
				return notHere("Undo")
			}
			return nil
		},
	})
	r.Register(command.Spec[*cmdCtx]{
		Name: "Favorite",
		Args: append(flags("TOGGLE", "ADD", "REMOVE", "ICON", "MENU", "MANAGE"),
			command.ArgSpec{Name: "MOVE", Kind: command.Enum, Values: []string{"up", "down"}},
			command.ArgSpec{Name: "PATH", Kind: command.Path}),
		CheckArgs: checkArgs(favoriteArgs),
		Run:       runFavorite,
		Enabled:   favoriteEnabled,
	})
	r.Register(command.Spec[*cmdCtx]{
		Name: "ContextMenu",
		Args: flags("TAB", "FOLDER", "EXTENDED"),
		Run:  runContextMenu,
	})
}

// runContextMenu opens the context menu of what the command works on: the
// tab (TAB; the bar's menu on its free area), the tree's node (nil: its
// free area), the entry, or the folder on the free area of the list.
// FOLDER always takes the free area: the folder's menu, whatever is
// selected. From a click it opens at the pointer, from a key below the
// cursor or the tab.
func runContextMenu(c *cmdCtx, a command.Args) error {
	u, ext, free := c.u, a.Has("EXTENDED"), c.free || a.Has("FOLDER")
	at := func(pos func() image.Point) image.Point {
		if c.mouse {
			return u.pointer
		}
		return pos()
	}
	switch {
	case a.Has("TAB"):
		t := -1
		if !c.tabBar {
			t = slices.Index(u.ws.Panes[c.p.idx].Tabs, c.p.l)
		}
		u.tabMenu(c.p.idx, t, at(func() image.Point { return u.tabMenuPos(c.gtx, c.p.idx, t) }))
	case c.tree: // the tree's menu for its node (nil: free area)
		n := c.node
		if free {
			n = nil
		}
		u.treeMenu(n, at(func() image.Point { return u.treeMenuPos(c.gtx) }), ext)
	default:
		p, l := c.p, c.p.l
		row, ok := c.cursor()
		if !ok || free || l.Busy(row) { // a busy entry: the folder's menu
			row = -1
		} else if !l.IsSelected(row) {
			l.RightClick(row)
		}
		u.entryMenu(p, row, at(func() image.Point { return u.cursorMenuPos(c.gtx, p) }), ext)
	}
	return nil
}

func runOpen(c *cmdCtx, a command.Args) error {
	l := c.p.l
	if a.Has("CONTAINING") && a.Has("PATH") {
		path, err := openArgPath(c, a)
		if err != nil {
			return err
		}
		revealIn(c, a, path)
		return nil
	}
	if a.Has("PATH") {
		return openPathCmd(c, a)
	}
	i, _ := c.cursor()
	e := l.Entry(i)
	if a.Has("LINKTARGET") {
		return openLinkTarget(c, a, l.Join(e.Name))
	}
	if a.Has("CONTAINING") {
		revealIn(c, a, l.Join(e.Name))
		return nil
	}
	if !a.Has("NEWTAB") && !a.Has("OTHER") {
		l.Activate(i)
		return nil
	}
	if !e.IsDir() {
		return errOpenNeedsFolder
	}
	openFolderIn(c, a, l.Join(e.Name))
	return nil
}

var errRenameRecursive = errors.New("RECURSIVE (Rename) needs PATTERN, PRESET or PANEL")

var errRenameClose = errors.New("CLOSE (Rename) goes with PANEL alone")

var errOpenNeedsFolder = errors.New("Open: NEWTAB and OTHER need a folder")

var (
	errContainingLinkTarget = errors.New("Open: CONTAINING and LINKTARGET exclude each other")
	errLinkTargetPath       = errors.New("Open: LINKTARGET takes no PATH")
	errBackgroundNewTab     = errors.New("Open: BACKGROUND needs NEWTAB")
)

// openPath finds out in the background what Open PATH opens (a variable
// for tests: the real one starts applications).
var openPath = app.OpenPath

// openPathCmd runs Open PATH: a file opens with its application, a folder
// (or a shortcut to one) in the lister. Relative paths start at the folder
// of the lister.
func openPathCmd(c *cmdCtx, a command.Args) error {
	path, err := openArgPath(c, a)
	if err != nil {
		return err
	}
	folderOnly := a.Has("NEWTAB") || a.Has("OTHER")
	end, ok := c.p.l.BeginOpen(path, !folderOnly)
	if !ok {
		return nil // being opened already
	}
	return c.laterOpening(0, func() (func() error, error) {
		dir, err := openPath(path, !folderOnly)
		end()
		switch {
		case err != nil:
			return nil, fmt.Errorf("Open: %s: %w", path, err)
		case dir == "" && folderOnly:
			return nil, errOpenNeedsFolder
		case dir == "": // a file, opened
			return func() error { return nil }, nil
		}
		return func() error {
			if a.Has("OTHER") && c.other() == nil {
				return errNoOther
			}
			openFolderIn(c, a, dir)
			return nil
		}, nil
	})
}

var errRunNeedsPath = errors.New("Run: PATH= names the program")

var errRunDirectAdmin = errors.New("Run: DIRECT cannot be combined with ADMIN")

// runProgram starts a program (a variable for tests: the real one starts
// it): with direct as a plain process, otherwise by the shell.
var runProgram = func(file string, args []string, dir string, admin, direct bool, owner uintptr) error {
	if direct {
		return platform.Start(file, args, dir)
	}
	return platform.Run(file, args, dir, admin, owner)
}

// runRun runs Run: PATH is the program, the positional values are its
// parameters, DIR the working folder (default: the folder of the lister),
// ADMIN starts it elevated, DIRECT starts it as a plain process without the
// shell (for programs the shell silently does not start, e.g. wt.exe). Relative paths with a folder part start at the
// folder of the lister; a bare name is searched by Windows. Declining the
// UAC prompt is no error. With EACH it starts once per item, one after the
// other, asking first from the number of items of the settings on; the
// first error or declined prompt stops the rest. Unless with ADMIN (which
// waits for the UAC prompt) a start shows as being opened (BeginOpen).
func runRun(c *cmdCtx, a command.Args) error {
	base, dir := folderOf(c.p.l.Path), c.p.l.Path
	if app.IsPseudo(dir) {
		dir = "" // also in a search, whose hits lie in many folders
	}
	each := a.Has("EACH")
	var starts []runStart
	for _, a := range a.Each() {
		s := runStart{args: a.Values("ARGS"), dir: dir}
		var err error
		if s.path, err = runPath(a.String("PATH"), base, true); err != nil {
			return fmt.Errorf("Run: %w", err)
		}
		if a.Has("DIR") {
			if s.dir, err = runPath(a.String("DIR"), base, false); err != nil {
				return fmt.Errorf("Run: DIR: %w", err)
			}
		}
		starts = append(starts, s)
	}
	admin, direct, owner, l := a.Has("ADMIN"), a.Has("DIRECT"), c.u.hwnd(), c.p.l
	start := func() error {
		return c.laterOpening(laterLimit, func() (func() error, error) {
			for i, s := range starts {
				end := func() {}
				if !admin {
					end, _ = l.BeginOpen(s.path, false)
				}
				err := runProgram(s.path, s.args, s.dir, admin, direct, owner)
				end()
				switch {
				case errors.Is(err, platform.ErrDeclined):
					return func() error { return nil }, nil
				case err != nil && each:
					return nil, fmt.Errorf("%w (%d of %d started)", s.failed(err), i, len(starts))
				case err != nil:
					return nil, s.failed(err)
				}
			}
			return func() error { return nil }, nil
		})
	}
	n := c.u.settings.Lister.RunEachAskFrom()
	if !each || n == 0 || len(starts) < n {
		return start()
	}
	u, seq := c.u, c.owner
	u.askTab(l, widget.Dialog{
		Title:   "Run",
		Text:    fmt.Sprintf("Start %s for %d files?", filepath.Base(starts[0].path), len(starts)),
		Buttons: []string{"Start", "Cancel"},
		Cancel:  1,
	}, 0, func(r widget.DialogResult) {
		if r.Button != 0 {
			u.endSeq(seq) // cancelled: nothing runs, nothing is reported
			return
		}
		_ = start() // errPending: the outcome goes to c.done
	})
	return errPending
}

// runStart is one start of a program by Run.
type runStart struct {
	path, dir string
	args      []string
}

// failed is the error of Run for err of the start s. It names the program
// once, also if err does so itself.
func (s runStart) failed(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) && pe.Path == s.path {
		return fmt.Errorf("Run: %w", err)
	}
	return fmt.Errorf("Run: %s: %w", s.path, err)
}

// addressStart is the beginning of an address like https://….
var addressStart = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)

// runPath expands variables and ~ in p and makes a relative path absolute
// from base. With bare, a name without folder part stays as it is (Windows
// searches programs by name, first in the working folder, which is wanted),
// and so does an address like https://…, which the shell opens.
func runPath(p, base string, bare bool) (string, error) {
	full := expandPath(p)
	if full == "" {
		return base, nil
	}
	if bare && filepath.VolumeName(full) == "" && (!strings.ContainsAny(full, `\/`) || addressStart.MatchString(full)) {
		return full, nil
	}
	full, ok := winpath.Resolve(base, full)
	if !ok {
		return "", notFull(p)
	}
	return full, nil
}

// openFolderIn shows folder path as Open does: in the lister of c, with
// NEWTAB in a new tab (with BACKGROUND behind the current one), with OTHER
// in the other lister.
func openFolderIn(c *cmdCtx, a command.Args, path string) {
	l := c.p.l
	if !a.Has("NEWTAB") && !a.Has("OTHER") {
		l.Navigate(path)
		return
	}
	pane := c.p.idx
	if a.Has("OTHER") {
		o := c.other()
		if !a.Has("NEWTAB") {
			o.Navigate(path)
			return
		}
		pane = 1 - pane
	}
	c.u.addTab(pane, path, c.u.ws.Panes[pane].Current, !a.Has("BACKGROUND"), l)
}

// revealIn shows the folder of path with the cursor on path (Open
// CONTAINING): in the lister of c, with NEWTAB in a new tab (with
// BACKGROUND behind the current one), with OTHER in the other lister.
func revealIn(c *cmdCtx, a command.Args, path string) {
	l := c.p.l
	pane := c.p.idx
	switch {
	case !a.Has("NEWTAB") && !a.Has("OTHER"):
		l.Reveal(path)
		return
	case !a.Has("NEWTAB"):
		c.other().Reveal(path)
		return
	case a.Has("OTHER"):
		pane = 1 - pane
	}
	c.u.addTab(pane, filepath.Dir(path), c.u.ws.Panes[pane].Current, !a.Has("BACKGROUND"), l).Reveal(path)
}

// clipboardEnabled: copying needs files, pasting something on the
// clipboard (unless clipboard calls are pending: a copy may not be written
// yet) and, without TO, a real folder.
func clipboardEnabled(c *cmdCtx, a command.Args) error {
	what, err := one("Clipboard", a, "COPY", "CUT", "PASTE", "PASTELINK", "COPYPATHS", "COPYNAMES")
	if err != nil {
		return nil // Run reports it
	}
	switch what {
	case "PASTE", "PASTELINK":
		empty := what == "PASTE" && !canPaste() || what == "PASTELINK" && !canPasteLinks()
		if !a.Has("TO") && app.IsPseudo(c.p.l.Path) || !clipBusy() && empty {
			return notHere("Clipboard " + what)
		}
	default:
		if !c.hasFiles(a) {
			return notHere("Clipboard " + what)
		}
	}
	return nil
}

var errTypeNeedsPasteLink = errors.New("TYPE needs PASTELINK")

var errRelativeNeedsSymbolic = errors.New("RELATIVE needs TYPE=symbolic")

// clipboardArgs checks the arguments of Clipboard and returns what it does.
func clipboardArgs(a command.Args) (string, error) {
	what, err := one("Clipboard", a, "COPY", "CUT", "PASTE", "PASTELINK", "COPYPATHS", "COPYNAMES")
	if err != nil {
		return "", err
	}
	paste := what == "PASTE" || what == "PASTELINK"
	if a.Has("TO") && !paste {
		return "", errors.New("TO needs PASTE or PASTELINK")
	}
	if a.Has("FILES") && paste {
		return "", errors.New("PASTE and PASTELINK take no files")
	}
	if a.Has("TYPE") && what != "PASTELINK" {
		return "", errTypeNeedsPasteLink
	}
	if a.Has("RELATIVE") && (what != "PASTELINK" || a.String("TYPE") != "symbolic") {
		return "", errRelativeNeedsSymbolic
	}
	return what, nil
}

func runClipboard(c *cmdCtx, a command.Args) error {
	what, err := clipboardArgs(a)
	if err != nil {
		return err
	}
	paste := what == "PASTE" || what == "PASTELINK"
	l := c.p.l
	if paste {
		u := c.u
		pasteTo := func(dest string) error {
			// While clipboard calls are pending, a copy may not be written
			// yet: the paste itself, queued after it, finds out.
			if app.IsPseudo(dest) || !clipBusy() && (what == "PASTE" && !canPaste() || what == "PASTELINK" && !canPasteLinks()) {
				return notHere("Clipboard " + what)
			}
			if what == "PASTE" {
				u.paste(l, dest)
			} else {
				u.pasteLinks(l, dest, linkTypeArg(a), a.Has("RELATIVE"))
			}
			return nil
		}
		if !a.Has("TO") {
			return pasteTo(l.Path)
		}
		base, raw := l.Path, a.String("TO")
		return c.later(func() (func() error, error) {
			dest, _, err := resolveTo(base, raw, false)
			if err != nil {
				return nil, err
			}
			return func() error { return pasteTo(dest) }, nil
		})
	}
	paths := c.files(a)
	switch what {
	case "COPY", "CUT":
		tree := c.tree && c.items == nil && len(a.Values("FILES")) == 0
		c.u.clipPaths(paths, what == "CUT", knownKinds(c.p.l, tree, paths))
	case "COPYPATHS":
		writeClipboard(c.gtx, strings.Join(paths, "\r\n"))
	case "COPYNAMES":
		names := make([]string, len(paths))
		for i, p := range paths {
			names[i] = filepath.Base(p)
		}
		writeClipboard(c.gtx, strings.Join(names, "\r\n"))
	}
	return nil
}

// statPath is winpath.Stat; tests replace it to hold the check.
var statPath = winpath.Stat

// resolveTo checks the TO value raw of Copy, Move and Clipboard PASTE
// before a job starts. It reads the file system: never call it on the UI
// thread (cmdCtx.later). A relative path is taken from base, the location of
// the lister (folderOf). An existing folder is returned with into true: the entries
// go into it. With one (a single source) TO may also be the new path of
// that entry, like cp and mv: an existing file (replaced, the job asks) or
// a name that does not exist yet in an existing folder. With a separator at
// its end TO must be an existing folder.
func resolveTo(base, raw string, one bool) (path string, into bool, err error) {
	path = expandPath(raw)
	folder := strings.HasSuffix(path, `\`) || strings.HasSuffix(path, "/") // lost in the resolved form
	if !filepath.IsAbs(path) {
		var ok bool
		if path, ok = winpath.Resolve(folderOf(base), path); !ok {
			return "", false, fmt.Errorf("TO: %w", notFull(raw))
		}
	}
	fi, err := statPath(path)
	switch {
	case err == nil && fi.IsDir():
		return path, true, nil
	case err == nil && one && !folder:
		return path, false, nil
	case err == nil:
		return "", false, errors.New("TO: " + quoteName(path) + " is not a folder")
	case platform.IsNetworkError(err): // before ErrNotExist, which some of them are too
		return "", false, errors.New("TO: " + app.UnreachableText(path, err))
	case !errors.Is(err, fs.ErrNotExist):
		return "", false, fmt.Errorf("TO: %w", err)
	case !one || folder:
		return "", false, errors.New("TO: folder " + quoteName(filepath.Clean(path)) + " not found")
	}
	// A new name in an existing folder.
	dir := filepath.Dir(path)
	switch fi, err := statPath(dir); {
	case platform.IsNetworkError(err):
		return "", false, errors.New("TO: " + app.UnreachableText(dir, err))
	case err != nil || !fi.IsDir():
		return "", false, errors.New("TO: folder " + quoteName(dir) + " not found")
	}
	if err := job.ValidName(filepath.Base(path)); err != nil {
		return "", false, errors.New("TO: " + quoteName(filepath.Base(path)) + ": " + strings.TrimPrefix(err.Error(), "invalid name: "))
	}
	return filepath.Join(dir, filepath.Base(path)), false, nil
}

// runCreateFolder opens the new folders dialog, or with NAME creates that
// folder (a\b nested) after checking the name.
func runCreateFolder(c *cmdCtx, a command.Args) error {
	l := c.p.l
	if !a.Has("NAME") {
		c.u.newFoldersDialog(l)
		return nil
	}
	name := a.String("NAME")
	if err := folderNameError(name); err != nil {
		return errors.New(quoteName(name) + ": " + strings.TrimPrefix(err.Error(), "invalid name: "))
	}
	names := []string{name}
	c.u.addJob(job.Spec{Kind: job.Mkdir, Dest: l.Path, Names: names},
		jobFollow{l: l, dir: l.Path, folders: names})
	return nil
}

// isDisabled reports whether err only says that a command had nothing to do.
func isDisabled(err error) bool {
	return errors.Is(err, command.ErrDisabled) || errors.Is(err, errNoOther)
}

// openArgPath is PATH of Open: variables expanded, relative to the folder
// of the lister, "C:" as the drive.
func openArgPath(c *cmdCtx, a command.Args) (string, error) {
	raw := a.String("PATH")
	path, ok := winpath.Resolve(folderOf(c.p.l.Path), expandPath(raw))
	if !ok {
		return "", fmt.Errorf("Open: %w", notFull(raw))
	}
	return path, nil
}

// linkEntry reports whether row i of l is a symbolic link or junction
// whose target Open LINKTARGET can show: in a folder or search results,
// not in the recycle bin.
func linkEntry(l *app.Lister, i int) bool {
	if app.IsVirtual(l.Path) && !app.IsSearch(l.Path) || l.IsPlaceholder(i) {
		return false
	}
	return l.Entry(i).Attr&vfs.AttrLink != 0
}

// linkDest returns the full path of target, read from the link at path.
func linkDest(path, target string) (string, error) {
	full, ok := winpath.Resolve(filepath.Dir(path), target)
	if !ok {
		return "", notFull(target)
	}
	return full, nil
}

// openLinkTarget shows the target of the link at path (Open LINKTARGET):
// a folder is opened, a file shown in its folder with the cursor on it.
// The target is read in the background.
func openLinkTarget(c *cmdCtx, a command.Args, path string) error {
	return c.later(func() (func() error, error) {
		target, err := winpath.Readlink(path)
		if err == nil {
			target, err = linkDest(path, target)
		}
		var fi os.FileInfo
		if err == nil {
			fi, err = winpath.Stat(target)
		}
		if err != nil {
			return nil, fmt.Errorf("Open: cannot go to the target of %s: %w", path, err)
		}
		return func() error {
			if a.Has("OTHER") && c.other() == nil {
				return errNoOther
			}
			if fi.IsDir() {
				openFolderIn(c, a, target)
			} else {
				revealIn(c, a, target)
			}
			return nil
		}, nil
	})
}

// linkTypeArg is what Clipboard PASTELINK creates: hard or symbolic links
// or junctions by TYPE, else shortcuts.
func linkTypeArg(a command.Args) job.LinkType {
	switch a.String("TYPE") {
	case "hard":
		return job.LinkHard
	case "symbolic":
		return job.LinkSymbolic
	case "junction":
		return job.LinkJunction
	}
	return job.LinkShortcut
}
