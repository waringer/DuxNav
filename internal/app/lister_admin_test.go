package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/vfs"
)

// adminHelper stands in for the elevated helper.
type adminHelper struct {
	mu              sync.Mutex
	fs              vfs.Provider
	err             error
	asked, released int
	prompt          chan struct{} // OpenAdmin waits for it (UAC), nil: not at all
}

func (a *adminHelper) open(ctx context.Context, dir string) (vfs.Provider, func(), error) {
	a.mu.Lock()
	a.asked++
	p, err, prompt := a.fs, a.err, a.prompt
	a.mu.Unlock()
	if prompt != nil {
		<-prompt // like UAC, which does not end with ctx
	}
	if err != nil {
		return nil, nil, err
	}
	return p, func() { a.mu.Lock(); a.released++; a.mu.Unlock() }, nil
}

// want waits for the numbers of prompts and of grants given back (that is
// done in the background).
func (a *adminHelper) want(t *testing.T, what string, asked, released int) {
	t.Helper()
	var x, y int
	for range 200 {
		a.mu.Lock()
		x, y = a.asked, a.released
		a.mu.Unlock()
		if x == asked && y == released {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("%s: asked %d, released %d, want %d and %d", what, x, y, asked, released)
}

// adminTree is deniedTree with the folder deep in sub, denied too; the
// helper may list both. The harness shows the notice of sub.
func adminTree(t *testing.T) (h *harness, a *adminHelper, home, sub, deep string) {
	t.Helper()
	f, home, sub := deniedTree()
	deep = filepath.Join(sub, "deep")
	f.dirs[sub] = append(f.dirs[sub], dirE("deep"))
	f.dirs[deep] = []vfs.Entry{fileE("z.txt", 1)}
	f.deny[deep] = true
	h = newDenyHarness(t, f, home)
	a = &adminHelper{fs: denyFS{dirs: f.dirs}}
	h.l.OpenAdmin = a.open
	h.l.Navigate(sub)
	h.settle(t)
	wantMissing(t, h.l, sub)
	return h, a, home, sub, deep
}

func wantAdmin(t *testing.T, l *Lister, path string, rows int) {
	t.Helper()
	if l.Missing || !l.AsAdmin() || l.Path != path || l.Len() != rows || l.Message != "" {
		t.Fatalf("missing %v, as admin %v, path %q (want %q), rows %d, message %q", l.Missing, l.AsAdmin(), l.Path, path, l.Len(), l.Message)
	}
}

// The rights hold for the folder and those below, with F5, history and
// while the tab is hidden, and end when the tab leaves or is closed.
func TestRetryAsAdmin(t *testing.T) {
	h, a, home, sub, deep := adminTree(t)
	l := h.l
	do := func(f func()) { t.Helper(); f(); h.settle(t) }
	do(l.RetryAsAdmin)
	wantAdmin(t, l, sub, 2)
	do(func() { l.Navigate(deep) })
	wantAdmin(t, l, deep, 1)
	do(l.Back)
	wantAdmin(t, l, sub, 2)
	do(l.Forward)
	do(l.Up)
	wantAdmin(t, l, sub, 2)
	do(l.Refresh)
	l.Suspend()
	do(l.Resume)
	wantAdmin(t, l, sub, 2)
	if err := l.Provider().List(t.Context(), sub, func([]vfs.Entry) {}); err != nil {
		t.Errorf("Provider is not the helper's: %v", err)
	}
	a.want(t, "inside", 1, 0)

	do(l.Up)
	if l.Path != home || l.AsAdmin() || l.grant != nil {
		t.Fatalf("outside: path %q, as admin %v", l.Path, l.AsAdmin())
	}
	a.want(t, "left", 1, 1)
	do(l.Back)
	wantMissing(t, l, sub)
	a.want(t, "back", 1, 1)
	do(l.RetryAsAdmin)
	wantAdmin(t, l, sub, 2)
	l.Close()
	a.want(t, "closed", 2, 2)
}

// Nothing but RetryAsAdmin asks the user.
func TestAdminNeverUnasked(t *testing.T) {
	h, a, _, sub, _ := adminTree(t)
	h.l.Refresh()
	h.settle(t)
	h.l.Restore(sub)
	h.settle(t)
	h.l.Suspend()
	h.l.Resume()
	h.settle(t)
	h.l.Defer(sub)
	h.l.Resume()
	h.settle(t)
	wantMissing(t, h.l, sub)
	a.want(t, "loads", 0, 0)
}

// Declined, the notice stays as it was; another failure says why. Both can
// be tried again.
func TestAdminNotGiven(t *testing.T) {
	noPipe := errors.New("no pipe")
	for err, want := range map[error]error{ErrAdminDeclined: nil, noPipe: noPipe} {
		h, a, _, sub, _ := adminTree(t)
		h.l.DeniedLink = "link"
		a.err = err
		h.l.RetryAsAdmin()
		h.settle(t)
		wantMissing(t, h.l, sub)
		if !h.l.Denied || h.l.AdminError != want || h.l.DeniedAdmin || h.l.DeniedLink != "link" || !h.l.CanRetryAsAdmin() {
			t.Fatalf("%v: denied %v, error %v, admin %v, link %q", err, h.l.Denied, h.l.AdminError, h.l.DeniedAdmin, h.l.DeniedLink)
		}
		h.l.Refresh()
		h.settle(t)
		if h.l.AdminError != nil {
			t.Errorf("after Retry: error %v", h.l.AdminError)
		}
	}
}

// Denied to the helper too, there is nothing more to try there; the rights
// for the folder above stay. A helper that ended, or a link out of the
// folder, can be asked again.
func TestAdminDenied(t *testing.T) {
	h, a, _, sub, deep := adminTree(t)
	h.l.RetryAsAdmin()
	h.settle(t)
	f := a.fs.(denyFS)
	f.deny = map[string]bool{deep: true}
	h.l.grant.fs = f
	h.l.Navigate(deep)
	h.settle(t)
	wantMissing(t, h.l, deep)
	if !h.l.DeniedAdmin || h.l.CanRetryAsAdmin() {
		t.Fatalf("denied to the helper: %v, retry %v", h.l.DeniedAdmin, h.l.CanRetryAsAdmin())
	}
	h.l.Up()
	h.settle(t)
	wantAdmin(t, h.l, sub, 2)

	h.l.grant.fs = errListFS{f, ErrAdminOutside}
	h.l.Navigate(deep)
	h.settle(t)
	if !h.l.Denied || !h.l.CanRetryAsAdmin() || h.l.grant == nil {
		t.Fatalf("outside: denied %v, retry %v", h.l.Denied, h.l.CanRetryAsAdmin())
	}
	a.want(t, "outside", 1, 0)

	h.l.grant.fs = errListFS{f, ErrAdminEnded}
	h.l.Refresh()
	h.settle(t)
	if !h.l.Denied || !h.l.CanRetryAsAdmin() || h.l.grant != nil {
		t.Fatalf("ended: denied %v, retry %v", h.l.Denied, h.l.CanRetryAsAdmin())
	}
	a.want(t, "ended", 1, 1)
}

// errListFS fails every listing with err.
type errListFS struct {
	denyFS
	err error
}

func (f errListFS) List(context.Context, string, func([]vfs.Entry)) error { return f.err }

// The prompt is waited for in the background; a tab that went elsewhere or
// was closed meanwhile gives the rights back.
func TestAdminGivenUp(t *testing.T) {
	for name, leave := range map[string]func(l *Lister, home string){
		"navigate": func(l *Lister, home string) { l.Navigate(home) },
		"close":    func(l *Lister, _ string) { l.Close() },
	} {
		h, a, home, _, _ := adminTree(t)
		a.prompt = make(chan struct{})
		release := sync.OnceFunc(func() { close(a.prompt) })
		returnsWhile(t, "RetryAsAdmin", release, func() {
			h.l.RetryAsAdmin()
			a.want(t, "prompt", 1, 0)
			for range 5 {
				h.l.Update()
			}
			leave(h.l, home)
		})
		release()
		a.want(t, name, 1, 1)
		if name == "navigate" {
			h.settle(t)
			if h.l.Path != home || h.l.grant != nil {
				t.Fatalf("path %q, grant %v", h.l.Path, h.l.grant)
			}
		}
	}
	// Given, but not seen by Update yet.
	h, a, home, _, _ := adminTree(t)
	h.l.RetryAsAdmin()
	for h.l.mu.Lock(); h.l.inbox.grant == nil; h.l.mu.Lock() {
		h.l.mu.Unlock()
		time.Sleep(time.Millisecond)
	}
	h.l.mu.Unlock()
	h.l.Navigate(home)
	a.want(t, "unseen", 1, 1)
}

// After new rights a denied tab lists anew without the helper; a tab that
// shows the folder as admin and one beside it stay as they are.
func TestRightsChangedTabs(t *testing.T) {
	h, a, _, sub, deep := adminTree(t)
	helper := denyFS{dirs: a.fs.(denyFS).dirs, deny: map[string]bool{}}
	a.fs = helper
	l := h.l
	w := &Workspace{Panes: [2]*Pane{{Tabs: []*Lister{l}}, {}}}
	l.RetryAsAdmin()
	h.settle(t)
	gen := l.gen
	w.RightsChanged(sub)
	if l.gen != gen || !l.AsAdmin() {
		t.Fatal("the tab opened as admin was listed again")
	}
	// The helper is denied too: the grant stays with the notice.
	helper.deny[deep] = true
	l.Navigate(deep)
	h.settle(t)
	if !l.DeniedAdmin || l.CanRetryAsAdmin() || !l.CanGrantAccess() {
		t.Fatalf("denied to the helper: %v, can grant %v", l.DeniedAdmin, l.CanGrantAccess())
	}
	w.RightsChanged(deep + "x")
	if l.Loading {
		t.Fatal("a tab beside the folder was listed again")
	}
	delete(l.fs.(denyFS).deny, deep)
	l.Suspend()
	w.RightsChanged(sub)
	if l.Loading {
		t.Fatal("a hidden tab was listed")
	}
	l.Resume()
	h.settle(t)
	if l.Missing || l.AsAdmin() || l.Len() != 1 {
		t.Fatalf("missing %v, as admin %v, rows %d", l.Missing, l.AsAdmin(), l.Len())
	}
	a.want(t, "granted", 1, 1)
}

// Only the error itself counts as blocked, also inside another one, not one
// that reads the same.
func TestAdminBlocked(t *testing.T) {
	for _, c := range []struct {
		err  error
		want bool
	}{
		{nil, false},
		{ErrAdminBlocked, true},
		{fmt.Errorf("x: %w", ErrAdminBlocked), true},
		{errors.New(ErrAdminBlocked.Error()), false},
	} {
		if l := (&Lister{AdminError: c.err}); l.AdminBlocked() != c.want {
			t.Errorf("%v: blocked %v", c.err, !c.want)
		}
	}
}
