package job

import (
	"context"
	"errors"
	"io/fs"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// ErrElevationDeclined is returned by Config.Elevate when the user declined
// the prompt for administrator rights.
var ErrElevationDeclined = i18n.Errorf("elevation declined")

// errStillDenied: the right was there or was added, and the folder still
// cannot be listed.
var errStillDenied = i18n.Errorf("access is still denied, by another entry, a folder above or the network share; nothing was changed")

// GrantSpec returns the job that gives the current user permanent access to
// read the folder dir and what inherits from it. place is what dir really was
// (platform.RealFolder) when the user was asked; the job changes no other
// folder.
func GrantSpec(dir string, place platform.Folder) Spec {
	return Spec{Kind: Grant, Sources: []string{dir}, Dest: dir, Place: place}
}

// grant runs a Grant job. The user agreed to it already, so a missing right
// leads to the prompt for administrator rights at once, not to a question of
// the job; declining it cancels the job.
func (j *job) grant() {
	j.setState(Running)
	dir, place := j.spec.Dest, j.spec.Place
	j.files.Add(1)
	defer j.filesDone.Add(1)
	j.setCurrent(dir)
	// Of this process: the helper may run under the account of another
	// administrator.
	sid, err := j.q.cfg.UserSID()
	if err != nil {
		j.fail(dir, err, Item{})
		return
	}
	redo := Item{Src: dir}
	var before, after string
	for {
		before, after, err = j.grantRead(place, sid)
		if err == nil {
			break
		}
		if before != after { // failed after the entry was written
			j.touch(dir)
			if terr := j.removeGrant(sid, before, after); terr != nil {
				j.fail(dir, i18n.Errorf("%v, and the new access right could not be removed: %v", err, terr), Item{})
				return
			}
		}
		if errors.Is(err, ErrElevationDeclined) {
			j.cancel()
			return
		}
		if !j.retry(dir, err, redo) {
			return
		}
	}
	j.touch(dir)
	if !j.deniedToUser(place.Path) {
		if before != after {
			j.addGrantUndo(sid, before, after)
		}
		return
	}
	// Something else denies it. The new right would be of no use: take it back.
	if before != after {
		if err := j.removeGrant(sid, before, after); err != nil {
			j.fail(dir, i18n.Errorf("access is still denied, by another entry, a folder above or the network share, and the new right could not be removed: %v", err), Item{})
			return
		}
	}
	j.fail(dir, errStillDenied, Item{})
}

// removeGrant removes the right the Grant job added; if it fails the Undo of the
// job does.
func (j *job) removeGrant(sid, before, after string) error {
	err := j.setRights(j.spec.Place, sid, before)
	if err != nil {
		j.addGrantUndo(sid, before, after).again.Store(true)
	}
	return err
}

func (j *job) addGrantUndo(sid, before, after string) *GrantedRights {
	r := &GrantedRights{Place: j.spec.Place, SID: sid, Before: before, After: after}
	j.addUndo(UndoStep{Op: UndoGrant, To: j.spec.Dest, Rights: r})
	return r
}

// grantRead adds the right, elevated if it has to. As with platform.GrantRead
// it may be there despite an error.
func (j *job) grantRead(dir platform.Folder, sid string) (before, after string, err error) {
	try := func() (string, string, error) {
		rs, ok := j.fsys().(elevate.RightsSetter)
		if !ok {
			return "", "", errUnsupported
		}
		// One call of the system for all that inherits: no progress.
		j.alive()
		defer j.sysSince.Store(0)
		return rs.GrantRead(dir, sid)
	}
	if err := j.gate(); err != nil {
		return "", "", err
	}
	before, after, err = try()
	if before != after || !j.canElevate(err, true) {
		return before, after, err
	}
	if eerr := j.elevate(); errors.Is(eerr, ErrElevationDeclined) {
		return "", "", eerr
	} else if eerr != nil {
		return "", "", &notedError{err, i18n.Errorf("running as administrator failed: %v", eerr)}
	}
	return try()
}

// ungrant takes back the Grant of step u: the account gets the entries it had
// before; those of other accounts stay as they are now. It asks if the
// account's own entries changed since, also while a question was open.
func (j *job) ungrant(u UndoStep) {
	dir, r := u.To, u.Rights
	j.files.Add(1)
	defer j.filesDone.Add(1)
	j.setCurrent(dir)
	redo := Item{Src: dir}
	force := false
	for {
		if j.gate() != nil {
			return
		}
		now, err := j.userRights(r.Place, r.SID)
		if err == nil && (now != r.Before || r.again.Load()) {
			if now != r.Before && now != r.After && !force {
				if j.ask(dir, errChangedSince, false, true, redo) != Force {
					return
				}
				force = true
			}
			err = j.setRights(r.Place, r.SID, r.Before)
			r.again.Store(err != nil)
		}
		if err == nil {
			j.touch(dir)
			return
		}
		if !j.retry(dir, err, redo) {
			return
		}
	}
}

func (j *job) userRights(dir platform.Folder, sid string) (string, error) {
	rs, ok := j.fsys().(elevate.RightsSetter)
	if !ok {
		return "", errUnsupported
	}
	return rs.UserRights(dir, sid)
}

func (j *job) setRights(dir platform.Folder, sid, rights string) error {
	rs, ok := j.fsys().(elevate.RightsSetter)
	if !ok {
		return errUnsupported
	}
	j.alive() // as in grantRead
	defer j.sysSince.Store(0)
	return rs.SetUserRights(dir, sid, rights)
}

// deniedToUser reports whether the user may not list dir without
// administrator rights. It is asked also after a cancel: the right is there.
func (j *job) deniedToUser(dir string) bool {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := j.q.cfg.FS.List(ctx, dir, func([]vfs.Entry) { cancel() }) // the first entries tell it
	return errors.Is(err, fs.ErrPermission)
}
