package ui

import (
	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// realFolder is a variable for tests.
var realFolder = platform.RealFolder

// grantAccess asks whether to give the user permanent access to the denied
// location of l, and starts the job for it (Go GRANT). Before it asks it finds
// out which folder it really is and where: the job changes only this one, also
// if a link or another folder takes its place while the question is open.
func (c *cmdCtx) grantAccess(l *app.Lister) error {
	if !l.CanGrantAccess() {
		return nil
	}
	u, dir := c.u, l.Path
	return c.later(func() (func() error, error) {
		place, err := realFolder(dir)
		if err != nil {
			return nil, i18n.Errorf("cannot tell where the folder really lies: %w", err)
		}
		return func() error {
			if l.Path == dir && l.CanGrantAccess() {
				u.askGrant(l, dir, place)
			}
			return nil
		}, nil
	})
}

// askGrant asks for grantAccess; place is what dir really is.
func (u *Window) askGrant(l *app.Lister, dir string, place platform.Folder) {
	name := showHidden(dir)
	if !app.SamePath(dir, place.Path) {
		name += "\n\n" + i18n.Tf("The folder really lies here, and its access rights change there:\n%s", showHidden(place.Path))
	}
	what := i18n.T("Your account gets the permanent right to read this folder and everything that inherits its access rights, and to run programs there. All programs you run get it too.")
	if isRoot(dir) || isRoot(place.Path) {
		name += "\n\n" + i18n.T("This is not a single folder: the right holds for the whole drive or share, wherever it is inherited.")
		what = i18n.T("Your account gets the permanent right to read this whole drive or share and everything that inherits its access rights, and to run programs there. All programs you run get it too.")
	}
	u.askTab(l, widget.Dialog{
		Title: i18n.T("Grant permanent access?"),
		Text: name + "\n\n" + what + "\n\n" +
			i18n.Tf("For folders of the system, \"%s\" is the better choice: it changes no rights. Undo takes the right back while DuxNav runs and this is among its last %d jobs, later the Security page of the Windows properties does.",
				i18n.T("Open as admin"), undoMax),
		Buttons: []string{i18n.T("Grant access"), i18n.T("Cancel")},
		Cancel:  1,
	}, 1, func(r widget.DialogResult) {
		if r.Button == 0 {
			u.addJob(job.GrantSpec(dir, place), jobFollow{l: l})
		}
	})
}

// accessChanged updates the views after a Grant job or its Undo, also one
// with errors: whatever it changed.
func (u *Window) accessChanged(i job.Info) {
	if changesAccess(i.Spec) && len(i.Touched) > 0 {
		u.ws.RightsChanged(i.Spec.Dest)
	}
}

// changesAccess reports whether a job of spec is a Grant or takes one back;
// its Dest is the folder then.
func changesAccess(spec job.Spec) bool {
	return spec.Kind == job.Grant ||
		spec.Kind == job.Undo && len(spec.Undo) == 1 && spec.Undo[0].Op == job.UndoGrant
}
