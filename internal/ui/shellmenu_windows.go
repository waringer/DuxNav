//go:build windows

package ui

import (
	"context"
	"errors"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/layout"
	"gioui.org/op/paint"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform/com"
	"github.com/waringer/DuxNav/internal/platform/shell"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// nativeState is the Windows-only part of Window.
type nativeState struct {
	menus  []shellMenu        // shell parts of the open menu
	cancel context.CancelFunc // skips the query of the open menu; nil without
	hwnd   atomic.Uintptr     // main window, for dialogs and the clipboard

	opsMu sync.Mutex
	set   *shell.Set  // menus
	fake  menuShell   // stands in for set (tests); set before any menu
	ops   *shell.Lane // file operations (recycle bin), apart from menus
	bin   *shell.Lane // reads the recycle bin, apart from a running recycle job

	// No worker is started any more (opsMu): for menus and the recycle bin
	// (stopMenus ran), for file operations (stopOps ran).
	closing, opsClosing bool
}

// hasRecycleBin reports whether the recycle bin can be shown as a location.
const hasRecycleBin = true

// shellMenu is a menu of the shell (*shell.Menu).
type shellMenu interface {
	Expand(sub uintptr, done func([]shell.Item))
	Invoke(cmd int, o shell.InvokeOptions, done func(error))
	Close()
}

// menuShell answers the queries for shell menus (*shell.Set).
type menuShell interface {
	Query(ctx context.Context, r shell.Request, base func(shellMenu, []shell.Item, []shell.Extension, error), part func(shell.Extension, shellMenu, []shell.Item, error))
	Invoking(ext string) bool
}

// setShell is the menuShell of a set.
type setShell struct{ s *shell.Set }

func (s setShell) Invoking(ext string) bool { return s.s.Invoking(ext) }

func (s setShell) Query(ctx context.Context, r shell.Request, base func(shellMenu, []shell.Item, []shell.Extension, error), part func(shell.Extension, shellMenu, []shell.Item, error)) {
	s.s.Query(ctx, r, func(m *shell.Menu, items []shell.Item, exts []shell.Extension, err error) {
		base(menuOrNil(m), items, exts, err)
	}, func(e shell.Extension, m *shell.Menu, items []shell.Item, err error) {
		part(e, menuOrNil(m), items, err)
	})
}

// menuOrNil is m, but no interface with a nil pointer.
func menuOrNil(m *shell.Menu) shellMenu {
	if m == nil {
		return nil
	}
	return m
}

// menuSet returns the shell for menus, starting it first if needed. It runs
// outside the UI thread: starting initializes OLE.
func (u *Window) menuSet() (menuShell, error) {
	if u.native.fake != nil {
		return u.native.fake, nil
	}
	u.native.opsMu.Lock()
	defer u.native.opsMu.Unlock()
	if u.native.closing {
		return nil, shell.ErrClosed
	}
	if u.native.set == nil {
		s, err := shell.NewSet()
		if err != nil {
			return nil, err
		}
		u.native.set = s
	}
	return setShell{u.native.set}, nil
}

// shellInvoking reports whether a command of the extension ext, or of a base
// menu if ext is empty, is running. It runs outside the UI thread (a start
// may hold opsMu).
func (u *Window) shellInvoking(ext string) bool {
	if u.native.fake != nil {
		return u.native.fake.Invoking(ext)
	}
	u.native.opsMu.Lock()
	s := u.native.set
	u.native.opsMu.Unlock()
	return s != nil && s.Invoking(ext)
}

// What stands in a menu while the shell has not answered yet.
const (
	shellLoading = "Loading…"
	shellSilent  = "Shell extensions are not responding…"
	shellBusy    = "Waiting for a shell command…"
)

// After shellWait a menu says what its shell part waits for; it looks again
// every shellPoll. With the base menu the shell part waits shellGather for
// its extensions; later ones come below it. Variables for the tests.
var (
	shellWait   = 5 * time.Second
	shellPoll   = time.Second
	shellGather = 300 * time.Millisecond
)

// extHint is hint for a part of the extension e; the base menu has no name.
func extHint(e shell.Extension, hint string) string {
	if e.ID == "" {
		return hint
	}
	switch hint {
	case shellSilent:
		return e.Name + " is not responding…"
	case shellBusy:
		return "Waiting for a command of " + e.Name + "…"
	}
	return hint
}

// watchShell keeps the hint of the menu gen current until the extension ext
// (empty: the base menu) answers: set shows it and reports whether the menu
// is still waiting (UI thread). Once a command ended, the shell has
// shellWait again.
func (u *Window) watchShell(gen int, ext string, set func(hint string) bool) {
	shown := shellLoading // UI thread
	var look func()
	look = func() {
		busy := u.shellInvoking(ext)
		u.post(func() {
			if gen != u.menuGen || !u.menu.IsOpen() {
				return
			}
			next := shellPoll
			switch {
			case busy:
				shown = shellBusy
			case shown == shellBusy:
				shown, next = shellLoading, shellWait
			default:
				shown = shellSilent
			}
			if set(shown) {
				time.AfterFunc(next, look)
			}
		})
	}
	time.AfterFunc(shellWait, look)
}

// opsLane returns the lane of file operations; it fails once stopOps ran.
func (u *Window) opsLane() (*shell.Lane, error) {
	u.native.opsMu.Lock()
	defer u.native.opsMu.Unlock()
	if u.native.opsClosing {
		return nil, shell.ErrClosed
	}
	if u.native.ops == nil {
		u.native.ops = shell.NewLane(nil)
	}
	return u.native.ops, nil
}

// binLane returns the lane for reading the recycle bin; it fails once
// stopMenus ran.
func (u *Window) binLane() (*shell.Lane, error) {
	u.native.opsMu.Lock()
	defer u.native.opsMu.Unlock()
	if u.native.closing {
		return nil, shell.ErrClosed
	}
	if u.native.bin == nil {
		u.native.bin = shell.NewLane(func(hangs bool) { u.post(func() { u.binHangs(hangs) }) })
	}
	return u.native.bin, nil
}

// binItems lists the paths of the items in the recycle bin (the $R files
// and folders), on a lane of its own. It runs outside the UI thread.
func (u *Window) binItems(ctx context.Context) ([]string, error) {
	l, err := u.binLane()
	if err != nil {
		return nil, err
	}
	return l.RecycleBin(ctx)
}

// dirOnlyVerbs are shell entries that duplicate our own entries for
// folders (they would open an Explorer window).
var dirOnlyVerbs = map[string]bool{
	"explore": true, "opennewwindow": true, "opennewprocess": true, "opennewtab": true,
}

// ownEntryVerbs are shell verbs our own part of the menu already offers
// (Cut, Copy, Paste, Rename, Delete); their shell entries would be
// duplicates.
var ownEntryVerbs = map[string]bool{
	"cut": true, "copy": true, "paste": true, "rename": true, "delete": true,
}

// addShellMenu appends the entries of the Windows shell menu to the open
// menu m once the worker has built them: for paths, or for the background
// of folder if paths is empty. dirs reports whether a folder is among
// paths; extended shows the extended verbs (Shift).
func (u *Window) addShellMenu(m *widget.Menu, l *app.Lister, paths []string, dirs, extended bool, pos image.Point) {
	// The verbs of the recycle bin would change it past the jobs; search
	// results have a menu for their hits (of several folders), none for
	// the free area. This PC (tree, path bar) is no item of l.
	thisPC := len(paths) == 1 && paths[0] == app.ThisPC
	if app.IsVirtual(l.Path) && !thisPC && (!app.IsSearch(l.Path) || len(paths) == 0) {
		return
	}
	req := shellRequest(l, paths, extended)
	if h, ok := u.hook.(nativeHook); ok {
		req.Owner = h.h.HWND()
	}
	p := &shellPart{u: u, m: m, l: l, paths: paths, dirs: dirs, pos: pos, gen: u.menuGen, own: slices.Clip(m.Items), waiting: true, hint: shellLoading}
	p.render()
	ctx, cancel := context.WithCancel(context.Background())
	u.native.cancel = cancel
	base := func(sm shellMenu, items []shell.Item, exts []shell.Extension, err error) {
		u.post(func() { p.gotBase(sm, items, exts, err) })
	}
	go func() {
		s, err := u.menuSet()
		if err != nil {
			base(nil, nil, nil, err)
			return
		}
		s.Query(ctx, req, base, func(e shell.Extension, sm shellMenu, items []shell.Item, err error) {
			u.post(func() { p.gotPart(e, sm, items, err) })
		})
	}()
	u.watchShell(p.gen, "", func(hint string) bool {
		if p.waiting {
			p.hint = hint
			p.render()
		}
		return p.waiting
	})
}

// shellRequest asks for the menu of paths, or of the background of the
// folder of l if paths is empty. This PC (as a path or as the folder) gets
// the menu of the item This PC, as on the desktop: Map network drive,
// Manage and Properties are there, not in its background.
func shellRequest(l *app.Lister, paths []string, extended bool) shell.Request {
	if len(paths) == 0 && l.Path == app.ThisPC || len(paths) == 1 && paths[0] == app.ThisPC {
		return shell.Request{Paths: []string{shell.ThisPCPath}, Extended: extended}
	}
	req := shell.Request{Paths: paths, Extended: extended, Rename: len(paths) == 1}
	if len(paths) == 0 {
		req.Folder = l.Path
	}
	return req
}

// shellPart is the shell part of an open menu while it is put together. All
// methods run on the UI thread.
//
// The base menu waits shellGather for the extensions. Those that answered
// stand after its first group, in the order of the shell; later ones come
// below everything else, so no entry moves away from under the pointer.
type shellPart struct {
	u     *Window
	m     *widget.Menu
	l     *app.Lister
	paths []string
	dirs  bool
	pos   image.Point
	gen   int // of the menu

	own     []widget.MenuItem // the entries above the shell part
	waiting bool              // for the base menu
	hint    string            // meanwhile
	base    shellMenu
	items   []shell.Item // of the base menu
	exts    []*extPart   // in the order of the shell
	shown   bool         // the base menu and its block are in the menu
	fixed   []widget.MenuItem
	late    []widget.MenuItem
}

// extPart is the part of one extension.
type extPart struct {
	e       shell.Extension
	waiting bool
	hint    string // while waiting
	menu    shellMenu
	items   []shell.Item
}

// gone closes sm and reports true if the menu is not open any more.
func (p *shellPart) gone(sm shellMenu) bool {
	if p.gen == p.u.menuGen && p.u.menu.IsOpen() {
		return false
	}
	if sm != nil {
		sm.Close()
	}
	return true
}

func (p *shellPart) gotBase(sm shellMenu, items []shell.Item, exts []shell.Extension, err error) {
	p.waiting = false
	if p.gone(sm) {
		return
	}
	if errors.Is(err, shell.ErrNotResponding) { // too many workers hang
		p.hint = shellSilent
		p.render()
		return
	}
	if err != nil {
		dlog.Errorf("shell menu: %v", err)
		p.m.Items = p.own
		return
	}
	p.u.native.menus = append(p.u.native.menus, sm)
	p.base, p.items = sm, items
	for _, e := range exts {
		p.exts = append(p.exts, &extPart{e: e, waiting: true, hint: shellLoading})
	}
	if len(exts) == 0 {
		p.show()
		return
	}
	p.hint = shellLoading // it has answered
	p.render()
	time.AfterFunc(shellGather, func() {
		p.u.post(func() {
			if !p.shown && !p.gone(nil) {
				p.show()
			}
		})
	})
}

func (p *shellPart) gotPart(e shell.Extension, sm shellMenu, items []shell.Item, err error) {
	i := slices.IndexFunc(p.exts, func(x *extPart) bool { return x.e.ID == e.ID })
	if i >= 0 {
		p.exts[i].waiting = false
	}
	if p.gone(sm) || i < 0 {
		return
	}
	if err != nil {
		dlog.Errorf("shell menu, %s: %v", e.Name, err)
	}
	x := p.exts[i]
	if sm != nil {
		p.u.native.menus = append(p.u.native.menus, sm)
		x.menu, x.items = sm, items
	}
	switch {
	case !p.shown:
		if !slices.ContainsFunc(p.exts, func(x *extPart) bool { return x.waiting }) {
			p.show()
		}
		return
	case sm != nil:
		p.late = joinGroups(p.late, p.convert(sm, e, items))
	}
	p.m.Stay = true
	p.render()
}

// show puts the base menu and what came of the extensions into the menu.
func (p *shellPart) show() {
	p.shown = true
	head, tail := p.items, []shell.Item(nil)
	if i := slices.IndexFunc(p.items, func(it shell.Item) bool { return it.Separator }); i >= 0 {
		head, tail = p.items[:i], p.items[i:]
	}
	var block []widget.MenuItem
	for _, x := range p.exts {
		if x.menu != nil {
			block = append(block, p.convert(x.menu, x.e, x.items)...)
		}
	}
	p.fixed = joinGroups(p.convert(p.base, shell.Extension{}, head), block, p.convert(p.base, shell.Extension{}, tail))
	for _, x := range p.exts {
		if !x.waiting {
			continue
		}
		p.u.watchShell(p.gen, x.e.ID, func(hint string) bool {
			if x.waiting && x.hint != hint {
				x.hint = hint
				p.m.Stay = true
				p.render()
			}
			return x.waiting
		})
	}
	p.render()
}

// render puts what is known into the menu.
func (p *shellPart) render() {
	var hints []widget.MenuItem
	add := func(label string) {
		hints = append(hints, widget.MenuItem{Label: label, Disabled: true, ID: -1})
	}
	if !p.shown {
		add(p.hint)
	}
	loading := false
	for _, x := range p.exts {
		switch {
		case !p.shown || !x.waiting:
		case x.hint == shellLoading:
			loading = true
		default:
			add(extHint(x.e, x.hint))
		}
	}
	if loading {
		add(shellLoading)
	}
	p.m.Items = joinGroups(p.own, p.fixed, p.late, hints)
}

// joinGroups joins groups with separators between them; it changes none of
// them.
func joinGroups(groups ...[]widget.MenuItem) []widget.MenuItem {
	var out []widget.MenuItem
	for _, g := range groups {
		if len(g) == 0 {
			continue
		}
		if len(out) > 0 {
			out = append(out, widget.MenuItem{Separator: true, ID: -1})
		}
		out = append(out, g...)
	}
	return out
}

// convert converts items of sm, the menu of the extension e (the base menu
// without), and registers their actions.
func (p *shellPart) convert(sm shellMenu, e shell.Extension, items []shell.Item) []widget.MenuItem {
	u, l, paths, dirs, gen, pos := p.u, p.l, p.paths, p.dirs, p.gen, p.pos
	var out []widget.MenuItem
	for _, it := range items {
		if it.Separator { // never the first, never two
			if n := len(out); n > 0 && !out[n-1].Separator {
				out = append(out, widget.MenuItem{Separator: true, ID: -1})
			}
			continue
		}
		verb := strings.ToLower(it.Verb)
		if verb == "open" || ownEntryVerbs[verb] || dirs && dirOnlyVerbs[verb] {
			continue // our own entries come first
		}
		mi := widget.MenuItem{
			ID:       -1,
			Label:    it.Label,
			Shortcut: it.Shortcut,
			Disabled: it.Disabled,
			Checked:  it.Checked,
			Image:    shellImage(it),
		}
		switch {
		case it.Sub != 0:
			sub := it.Sub
			mi.Sub = &widget.Menu{Load: func(wm *widget.Menu) {
				wm.Loading = true
				sm.Expand(sub, func(subItems []shell.Item) {
					u.post(func() {
						if gen != u.menuGen {
							return
						}
						wm.Items = p.convert(sm, e, subItems)
						wm.Loading = false
					})
				})
				u.watchShell(gen, e.ID, func(hint string) bool {
					wm.Wait = extHint(e, hint)
					return wm.Loading
				})
			}}
		case it.Cmd >= 0 && u.ownVerb(verb, l, paths) != nil:
			mi.ID = len(u.menuActs)
			u.menuActs = append(u.menuActs, u.ownVerb(verb, l, paths))
		case it.Cmd >= 0:
			cmd := it.Cmd
			mi.ID = len(u.menuActs)
			u.menuActs = append(u.menuActs, func(layout.Context) {
				sm.Invoke(cmd, shell.InvokeOptions{X: pos.X, Y: pos.Y}, func(err error) {
					var ce *com.Error
					if err == nil || errors.As(err, &ce) && uint32(ce.HR) == 0x800704C7 { // cancelled
						return
					}
					u.post(func() { u.tabError(l, it.Label, err.Error()) })
				})
			})
		default:
			continue
		}
		out = append(out, mi)
	}
	if n := len(out); n > 0 && out[n-1].Separator {
		out = out[:n-1]
	}
	return out
}

// shellImage returns the picture of a shell item's bitmap for the menu,
// faded if the item is disabled; nil without bitmap.
func shellImage(it shell.Item) widget.IconFunc {
	if it.Icon == nil {
		return nil
	}
	ic := widget.Icon{Op: paint.NewImageOp(it.Icon), Ok: true, Faded: it.Disabled}
	return func(int) widget.Icon { return ic }
}

// closeShellMenu releases the shell parts of the menu that just closed and
// skips its queries that still wait.
func (u *Window) closeShellMenu() {
	if u.native.cancel != nil {
		u.native.cancel()
		u.native.cancel = nil
	}
	for _, m := range u.native.menus {
		m.Close()
	}
	u.native.menus = nil
}

// stopMenus returns the workers of menus and for reading the recycle bin, to
// be ended; none is started afterwards.
func (u *Window) stopMenus() (ws []stopper) {
	u.native.opsMu.Lock()
	defer u.native.opsMu.Unlock()
	u.native.closing = true
	if u.native.set != nil {
		ws = append(ws, u.native.set)
	}
	if u.native.bin != nil {
		ws = append(ws, u.native.bin)
	}
	u.native.set, u.native.bin = nil, nil
	return ws
}

// stopOps returns the worker of file operations, to be ended after the jobs
// (a recycle job that is still running holds it); none is started
// afterwards.
func (u *Window) stopOps() (ws []stopper) {
	u.native.opsMu.Lock()
	defer u.native.opsMu.Unlock()
	u.native.opsClosing = true
	if u.native.ops != nil {
		ws = append(ws, u.native.ops)
	}
	u.native.ops = nil
	return ws
}

// ownVerb returns our own action for shell verbs that change files, so they
// run in the job queue (progress, conflicts) instead of the shell; nil for
// all other verbs. "copy" and "cut" stay with the shell: they only fill the
// clipboard.
func (u *Window) ownVerb(verb string, l *app.Lister, paths []string) func(layout.Context) {
	target := l.Path // paste into the folder or, on a folder entry, into it
	if len(paths) == 1 {
		target = paths[0]
	}
	switch verb {
	case "paste":
		return func(layout.Context) { u.paste(l, target) }
	case "pastelink":
		return func(layout.Context) { u.pasteLinks(l, target, job.LinkShortcut, false) }
	case "delete":
		if len(paths) == 0 {
			return nil
		}
		return func(layout.Context) { u.remove(l, paths, false) }
	case "rename":
		if len(paths) != 1 {
			return nil
		}
		name := filepath.Base(paths[0])
		if app.IsSearch(l.Path) {
			name = paths[0] // hits are named by their path
		}
		return func(layout.Context) {
			if p, ok := u.paneOf(l); ok {
				u.startRename(p, l.IndexOf(name))
			}
		}
	}
	return nil
}

// hwnd is the main window (0 before it exists).
func (u *Window) hwnd() uintptr { return u.native.hwnd.Load() }

// recycler moves files into the recycle bin through the shell, on a lane of
// its own so that menus stay responsive meanwhile. Declining the shell's
// question (delete permanently?) is job.ErrDeclined, not an error.
func (u *Window) recycler() func(context.Context, []string, func(orig, bin string)) error {
	return func(ctx context.Context, paths []string, done func(orig, bin string)) error {
		l, err := u.opsLane()
		if err != nil {
			return err
		}
		err = l.Recycle(ctx, paths, u.hwnd(), done)
		if errors.Is(err, shell.ErrAborted) && ctx.Err() == nil {
			return job.ErrDeclined
		}
		if errors.Is(err, shell.ErrNoBin) {
			return job.ErrNoBin
		}
		return err
	}
}
