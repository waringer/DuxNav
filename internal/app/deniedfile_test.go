package app

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/waringer/DuxNav/internal/vfs"
)

// hidingFS is a denyFS that does not tell what an entry of a denied folder
// is, as Windows does if the entry inherits the rights of the folder.
type hidingFS struct{ denyFS }

func (f hidingFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	if f.deny[filepath.Dir(dir)] {
		return &fs.PathError{Op: "open", Path: dir, Err: fs.ErrPermission}
	}
	return f.denyFS.List(ctx, dir, out)
}

func (f hidingFS) Stat(dir, name string) (vfs.Entry, error) {
	if f.deny[dir] {
		return vfs.Entry{}, &fs.PathError{Op: "stat", Path: filepath.Join(dir, name), Err: fs.ErrPermission}
	}
	return f.denyFS.Stat(dir, name)
}

// deniedFile is adminTree with the files a.txt and z.txt in sub; the path of
// z.txt was opened. hidden: only the helper may tell that it is a file.
func deniedFile(t *testing.T, hidden bool) (h *harness, a *adminHelper, home, sub, file string) {
	t.Helper()
	h, a, home, sub, _ = adminTree(t)
	f := h.l.fs.(denyFS)
	f.dirs[sub] = []vfs.Entry{fileE("a.txt", 1), dirE("deep"), fileE("z.txt", 1)}
	if hidden {
		h.l.fs = hidingFS{f}
	}
	h.l.Navigate(home)
	h.settle(t)
	file = filepath.Join(sub, "z.txt")
	h.l.Navigate(file)
	h.settle(t)
	return h, a, home, sub, file
}

func wantCursor(t *testing.T, l *Lister, name string) {
	t.Helper()
	if e, ok := l.CursorEntry(); !ok || e.Name != name || !l.IsSelected(l.IndexOf(name)) {
		t.Fatalf("cursor %v %v, want %q selected", ok, e, name)
	}
}

// The path of a file in a denied folder shows the notice of the folder; once
// that can be listed, as admin or with new rights, the file has the cursor.
func TestDeniedFolderOfFile(t *testing.T) {
	for name, open := range map[string]func(l *Lister, sub string){
		"admin": func(l *Lister, _ string) { l.RetryAsAdmin() },
		"retry": func(l *Lister, sub string) { delete(l.fs.(denyFS).deny, sub); l.Refresh() },
		"grant": func(l *Lister, sub string) { delete(l.fs.(denyFS).deny, sub); l.rightsChanged(sub) },
	} {
		t.Run(name, func(t *testing.T) {
			h, a, _, sub, _ := deniedFile(t, false)
			wantMissing(t, h.l, sub)
			// Declined and tried again, the name stays.
			a.err = ErrAdminDeclined
			h.l.RetryAsAdmin()
			h.settle(t)
			h.l.Refresh()
			h.settle(t)
			wantMissing(t, h.l, sub)
			a.err = nil
			h.l.ScrollTo, h.l.Place = -1, Place{OK: true} // the empty list was drawn
			open(h.l, sub)
			h.settle(t)
			if h.l.Missing || h.l.Path != sub || h.l.Len() != 3 {
				t.Fatalf("missing %v, path %q, rows %d", h.l.Missing, h.l.Path, h.l.Len())
			}
			wantCursor(t, h.l, "z.txt")
			if h.l.ScrollTo != h.l.Cursor || h.l.Anchored {
				t.Errorf("scroll to %d, anchored %v, want the cursor", h.l.ScrollTo, h.l.Anchored)
			}
			// Drawn before with more rows than there are now.
			h.l.ScrollTo, h.l.Place = -1, Place{Row: 99, Top: -3, OK: true}
			h.l.Refresh()
			h.settle(t)
			if h.l.ScrollTo != 2 || !h.l.Anchored || h.l.ScrollAnchor != -3 {
				t.Errorf("refreshed: scroll to %d, anchored %v at %d", h.l.ScrollTo, h.l.Anchored, h.l.ScrollAnchor)
			}
		})
	}
}

// If nothing tells that it is a file, the notice is for its path; the helper
// tells, and its folder is listed with rights of its own.
func TestDeniedFileAsAdmin(t *testing.T) {
	h, a, home, sub, file := deniedFile(t, true)
	wantMissing(t, h.l, file)
	h.l.RetryAsAdmin()
	h.settle(t)
	wantAdmin(t, h.l, sub, 3)
	wantCursor(t, h.l, "z.txt")
	if h.l.grant.root != sub {
		t.Fatalf("rights for %q", h.l.grant.root)
	}
	a.want(t, "folder", 2, 1)
	h.l.Navigate(home)
	h.settle(t)
	a.want(t, "left", 2, 2)
}

// A folder in a denied folder stays the folder.
func TestDeniedFolderInDenied(t *testing.T) {
	h, a, _, sub, _ := deniedFile(t, true)
	deep := filepath.Join(sub, "deep")
	h.l.Navigate(deep)
	h.settle(t)
	wantMissing(t, h.l, deep)
	h.l.RetryAsAdmin()
	h.settle(t)
	wantAdmin(t, h.l, deep, 1)
	a.want(t, "deep", 1, 0)
}

// Without the rights for the folder the notice is for that, with the reason,
// and can be tried again; the rights for the file are given back.
func TestDeniedFileFolderNotGiven(t *testing.T) {
	h, a, _, sub, file := deniedFile(t, true)
	h.l.OpenAdmin = func(ctx context.Context, dir string) (vfs.Provider, func(), error) {
		if dir == sub {
			return nil, nil, errors.New("no pipe")
		}
		return a.open(ctx, dir)
	}
	wantMissing(t, h.l, file)
	h.l.RetryAsAdmin()
	h.settle(t)
	wantMissing(t, h.l, sub)
	if !h.l.Denied || h.l.AdminError == nil || h.l.AdminError.Error() != "no pipe" || !h.l.CanRetryAsAdmin() || h.l.grant != nil {
		t.Fatalf("denied %v, error %v, retry %v, grant %v", h.l.Denied, h.l.AdminError, h.l.CanRetryAsAdmin(), h.l.grant)
	}
	a.want(t, "file", 1, 1)
	h.l.OpenAdmin = a.open
	h.l.RetryAsAdmin()
	h.settle(t)
	wantAdmin(t, h.l, sub, 3)
	wantCursor(t, h.l, "z.txt")
}

// A tab left while the rights for the folder are asked for gives both back.
func TestDeniedFileGivenUp(t *testing.T) {
	h, a, home, sub, _ := deniedFile(t, true)
	asked, goOn := make(chan struct{}), make(chan struct{})
	h.l.OpenAdmin = func(ctx context.Context, dir string) (vfs.Provider, func(), error) {
		if dir == sub {
			close(asked)
			<-goOn
		}
		return a.open(ctx, dir)
	}
	h.l.RetryAsAdmin()
	<-asked
	h.l.Navigate(home)
	close(goOn)
	h.settle(t)
	if h.l.Path != home || h.l.grant != nil {
		t.Fatalf("path %q, grant %v", h.l.Path, h.l.grant)
	}
	a.want(t, "both", 2, 2)
}
