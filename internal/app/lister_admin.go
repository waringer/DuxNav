package app

import (
	"context"
	"errors"
	"io/fs"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/vfs"
)

// Errors of Lister.OpenAdmin and of the file system it returns.
var (
	// ErrAdminDeclined: the user declined the prompt.
	ErrAdminDeclined = i18n.Errorf("administrator rights declined")
	// ErrAdminBlocked: a policy forbids administrator rights; trying again
	// will hardly help.
	ErrAdminBlocked = i18n.Errorf("blocked by a policy of your organization")
	// ErrAdminEnded: the file system works no longer (the helper ended).
	// Like ErrAdminOutside it counts as missing rights.
	ErrAdminEnded error = adminError{i18n.Errorf("the administrator rights have ended")}
	// ErrAdminOutside: the path leads out of the folder it was opened for (a
	// link).
	ErrAdminOutside error = adminError{i18n.Errorf("outside the folder opened as admin")}
)

// adminError is an error that matches fs.ErrPermission.
type adminError struct{ error }

func (e adminError) ErrText() string { return i18n.ErrText(e.error) }
func (e adminError) Unwrap() error   { return fs.ErrPermission }

// adminGrant is what "Open as admin" gave a tab: a file system that may
// list root and the folders below it. The tab keeps it while it shows one
// of them.
type adminGrant struct {
	root    string
	fs      vfs.Provider
	release func() // may block
	// ctx ends with the grant; its cause is ErrAdminEnded if the helper
	// ended, context.Canceled if the tab gave the grant up.
	ctx    context.Context
	cancel context.CancelCauseFunc
}

func newGrant(root string, p vfs.Provider, release func()) *adminGrant {
	g := &adminGrant{root: root, fs: p, release: release}
	g.ctx, g.cancel = context.WithCancelCause(context.Background())
	return g
}

// covers reports whether path is the folder of g or lies below it.
func (g *adminGrant) covers(path string) bool {
	if g == nil || IsPseudo(path) {
		return false
	}
	_, in := movedPath(path, g.root, g.root)
	return in
}

// end gives g back, in the background: that asks the helper.
func (g *adminGrant) end() {
	if g != nil {
		g.cancel(nil)
		go g.release()
	}
}

// AsAdmin reports whether the location shown was listed with administrator
// rights (RetryAsAdmin).
func (l *Lister) AsAdmin() bool { return !l.Missing && l.grant.covers(l.Path) }

// CanRetryAsAdmin reports whether RetryAsAdmin would do something: the
// location is denied, and administrator rights were not tried in vain. Not
// while loading, which may be waiting for the prompt.
func (l *Lister) CanRetryAsAdmin() bool {
	return l.OpenAdmin != nil && l.Denied && !l.DeniedAdmin && !l.Loading
}

// AdminBlocked reports whether the last RetryAsAdmin failed with
// ErrAdminBlocked.
func (l *Lister) AdminBlocked() bool { return errors.Is(l.AdminError, ErrAdminBlocked) }

// RetryAsAdmin lists the denied location with administrator rights
// (OpenAdmin). They hold for the folders below too, until the tab leaves it
// or is closed. Only the user asks for this: no other load does. If the
// location turns out to be a file, which nothing told before, its folder is
// listed instead.
func (l *Lister) RetryAsAdmin() {
	if l.CanRetryAsAdmin() {
		l.load(loadTarget{path: l.Path, selectName: l.deniedName, refresh: true, missing: true, admin: true, fileToFolder: true})
	}
}

// openAdmin asks for a grant for the location path of load gen, on its
// goroutine, and hands it to Update; one handed over before ends. It returns
// nil and no error if the load was given up meanwhile.
func (l *Lister) openAdmin(ctx context.Context, gen uint64, path string) (*adminGrant, error) {
	p, release, err := l.OpenAdmin(ctx, path)
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil
		}
		return nil, err
	}
	g := newGrant(path, p, release)
	l.mu.Lock()
	ok := l.inbox.gen == gen && !l.inbox.closed && ctx.Err() == nil
	if ok {
		l.takeGrant().end()
		l.inbox.grant = g
	}
	l.mu.Unlock()
	if !ok {
		g.cancel(nil)
		g.release()
		return nil, nil
	}
	return g, nil
}

// takeGrant removes a grant from the inbox that Update has not seen. The
// caller holds mu.
func (l *Lister) takeGrant() *adminGrant {
	g := l.inbox.grant
	l.inbox.grant = nil
	return g
}

// setGrant replaces the grant of the tab (nil: none).
func (l *Lister) setGrant(g *adminGrant) {
	l.grant.end()
	l.grant = g
}

// fsFor is the file system for path: that of g for its folders, else p.
func fsFor(p vfs.Provider, g *adminGrant, path string) vfs.Provider {
	if g.covers(path) {
		return g.fs
	}
	return p
}

// CanGrantAccess reports whether permanent access to the location can be
// asked for: it is denied. Also when administrator rights were not enough to
// list it. Not while loading.
func (l *Lister) CanGrantAccess() bool {
	return l.OpenAdmin != nil && l.Denied && !l.Loading
}

// rightsChanged lists the location again if it is dir or lies below it: the
// access rights of dir changed, which no watcher reports. One opened as
// admin stays so.
func (l *Lister) rightsChanged(dir string) {
	if _, in := movedPath(l.Path, dir, dir); !in || IsPseudo(l.Path) || l.deferred || l.AsAdmin() {
		return
	}
	if l.Missing {
		l.setGrant(nil) // without the helper from now on
	}
	if !l.suspended && !l.Loading { // else it lists anew anyway
		l.Refresh()
	}
}
