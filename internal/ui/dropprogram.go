package ui

import (
	"errors"
	"image"
	"path/filepath"
	"strings"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/dnd"
	"github.com/waringer/DuxNav/internal/stage"
)

// dropProgram is the program a drop zone starts (U1d): a program row, or
// the program a shortcut points to with what the shortcut adds.
type dropProgram struct {
	path  string // the program
	args  string // parameters before the dropped paths (a shortcut's own)
	dir   string // working folder
	admin bool   // "Run as administrator" (a shortcut)
	name  string // for the drag image, the menu and dialogs
}

// programAt is the program of the program row path: no parameters of its
// own, its folder as working folder (platform.StartDir).
func programAt(path string) *dropProgram {
	return &dropProgram{path: path, dir: platform.StartDir(path), name: filepath.Base(path)}
}

// programOfLink is the program the shortcut lnk points to as link says:
// its parameters, its working folder (none: the program's folder) and
// "Run as administrator"; named like the shortcut.
func programOfLink(lnk string, link platform.Link) *dropProgram {
	p := &dropProgram{path: link.Target, args: link.Args, dir: link.Dir, admin: link.Admin}
	if p.dir == "" {
		p.dir = platform.StartDir(link.Target)
	}
	name := filepath.Base(lnk)
	p.name = name[:len(name)-len(filepath.Ext(name))]
	return p
}

// programZone is the drop zone of the program prog shown by lister l at r.
// Ctrl and Shift drop into the folder of l; in a search (a virtual folder)
// they go nowhere.
func programZone(r image.Rectangle, prog *dropProgram, l *app.Lister) dropZone {
	z := dropZone{r: r, program: prog, l: l}
	if !app.IsPseudo(l.Path) {
		z.dir = l.Path
	}
	return z
}

// opens reports whether a drop with keys k on z starts its program: a
// program zone without Ctrl or Shift.
func (z dropZone) opens(k dnd.Keys) bool {
	return z.program != nil && k&(dnd.Ctrl|dnd.Shift) == 0
}

// onProgram reports whether the program of z is among paths: it is not
// started with itself.
func (z dropZone) onProgram(paths []string) bool {
	for _, p := range paths {
		if app.SamePath(p, z.program.path) {
			return true
		}
	}
	return false
}

// fromArchiver is stage.Volatile: paths an archiver removes right after the
// drop. Tests replace it (their folders lie in the temp folder).
var fromArchiver = stage.Volatile

// errVolatileOpen is the dialog text for files from an archiver dropped on
// a program: they vanish right after the drop.
const errVolatileOpen i18n.Msg = "Files from an archive cannot be passed to a program; extract them first."

// programEffect is what dropping paths on the program of z does: a link
// (nothing is copied or moved) that starts it, none on itself or with files
// from an archiver.
func (z dropZone) programEffect(paths []string) (dnd.Effect, dnd.Label) {
	switch {
	case len(paths) == 0 || z.onProgram(paths) || z.onItself(paths):
		return dnd.None, dnd.Label{}
	case fromArchiver(paths):
		return dnd.None, dnd.Label{Text: i18n.T("Extract first")}
	}
	return dnd.Link, dnd.Label{Text: i18n.Tf("Open with %s", z.program.name)}
}

// startProgram starts a program with a finished parameter text (a variable
// for tests: the real one starts it).
var startProgram = platform.RunParams

// dropOnProgram starts the program of z with paths as its arguments,
// after the program's own parameters, in its working folder. Unlike the
// command Run it takes the paths as they are (no %VAR% or ~ expansion).
// Errors are dialogs; declining the UAC prompt is none.
func (u *Window) dropOnProgram(z dropZone, paths []string) {
	p := *z.program
	if fromArchiver(paths) {
		u.tabError(z.l, i18n.Tf("Cannot open with %s", p.name), i18n.T(errVolatileOpen))
		return
	}

	row := p.path // the row shown as being opened: the shortcut, if any
	if z.via != "" {
		row = z.via
	}
	l, owner := z.l, u.hwnd()
	dlog.Debugf("drop: open %d item(s) with %s (admin %v)", len(paths), p.path, p.admin)
	go func() {
		end := func() {}
		if l != nil && !p.admin { // elevated: waits for the UAC prompt
			end, _ = l.BeginOpen(row, false)
		}
		args, err := platform.PassPaths(paths)
		if err == nil {
			params := strings.TrimSpace(p.args + " " + platform.JoinArgs(args))
			err = startProgram(p.path, params, p.dir, p.admin, owner)
		}
		end()
		if err == nil || errors.Is(err, platform.ErrDeclined) {
			return
		}
		dlog.Errorf("drop: open with %s: %v", p.path, err)
		u.post(func() { u.tabError(l, i18n.Tf("Cannot open with %s", p.name), i18n.ErrText(err)) })
	}()
}

// applyInexactNames makes opening and starting follow lister.inexactNames.
func applyInexactNames(u *Window) {
	platform.SetStartDirect(u.settings.Lister.StartsDirect())
}
