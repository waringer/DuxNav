package ui

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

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
		if s.path, err = runPath(a.Marked("PATH"), base, true); err != nil {
			return fmt.Errorf("Run: %w", err)
		}
		if a.Has("DIR") {
			if s.dir, err = runPath(a.Marked("DIR"), base, false); err != nil {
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
					return nil, i18n.Errorf("%w (%d of %d started)", s.failed(err), i, len(starts))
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
		Title:   i18n.T("Run"),
		Text:    i18n.N(len(starts), "Start %s for %d file?", "Start %s for %d files?", filepath.Base(starts[0].path), len(starts)),
		Buttons: []string{i18n.T("Start"), i18n.T("Cancel")},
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
