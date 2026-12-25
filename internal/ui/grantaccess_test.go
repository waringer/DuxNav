package ui

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/elevation"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// lockedFS denies a folder until GrantRead opens it.
type lockedFS struct {
	local.FS
	dir     string
	open    *atomic.Bool
	granted *atomic.Int32
	err     error
	place   *atomic.Value // of the last GrantRead
}

func (f lockedFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	if app.SamePath(dir, f.dir) && !f.open.Load() {
		return &fs.PathError{Op: "open", Path: dir, Err: fs.ErrPermission}
	}
	return f.FS.List(ctx, dir, out)
}

func (f lockedFS) GrantRead(place platform.Folder, _ string) (string, string, error) {
	f.place.Store(place)
	f.granted.Add(1)
	if f.err != nil {
		return "", "", f.err
	}
	f.open.Store(true)
	return "", "read", nil
}

func (f lockedFS) UserRights(platform.Folder, string) (string, error) {
	if f.open.Load() {
		return "read", nil
	}
	return "", nil
}

func (f lockedFS) SetUserRights(_ platform.Folder, _, rights string) error {
	f.open.Store(rights != "")
	return nil
}

// grantDriver shows the notice of a denied folder; f changes its rights for
// the jobs, nothing real is touched.
func grantDriver(t *testing.T, err error) (*uiDriver, lockedFS) {
	t.Helper()
	f := lockedFS{open: new(atomic.Bool), granted: new(atomic.Int32), err: err, place: new(atomic.Value)}
	d, sub := adminDriverFS(t, func(context.Context, string) (vfs.Provider, func(), error) { return nil, nil, app.ErrAdminDeclined }, func(sub string) vfs.Provider { f.dir = sub; return f })
	f.dir = sub
	u := d.u
	u.jobs.follow = map[int]jobFollow{}
	u.jobs.q = job.New(job.Config{FS: f,
		OnChange: func() { u.post(u.jobsChanged) },
		OnDone:   func(i job.Info) { u.post(func() { u.jobDone(i) }) },
		UserSID:  func() (string, error) { return "S-1-5-32-546", nil }})
	t.Cleanup(func() { u.jobs.q.Close(exitJobsWait) })
	return d, f
}

// "Grant access…" asks first, with Cancel selected, and then lists the
// folder in every tab that shows it, not as admin.
func TestGrantAccess(t *testing.T) {
	d, f := grantDriver(t, nil)
	l := d.u.lister()
	if !d.tv().missing.enabled[1] {
		t.Fatal("the button is greyed out")
	}
	d.click(d.missingButton(0, 1))
	d.tabDialogIs("Grant permanent access?") // once it is known where the folder lies
	if q := d.tq(); !strings.Contains(q.Text, f.dir) || !strings.Contains(q.Text, "Undo") {
		t.Fatalf("question %q", q.Text)
	}
	d.key(key.NameReturn, 0) // the selected button
	d.settle()
	if d.tq().IsOpen() || f.granted.Load() != 0 || !l.Denied {
		t.Fatalf("Enter: open %v, granted %d, denied %v", d.tq().IsOpen(), f.granted.Load(), l.Denied)
	}
	if err := d.runOn("Go GRANT"); err != nil {
		t.Fatal(err)
	}
	d.tabDialogIs("Grant permanent access?")
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.waitFor("the list", func() bool { d.frame(); return !l.Missing && l.Len() == 1 })
	d.settle()
	if f.granted.Load() != 1 || l.AsAdmin() || d.tq().IsOpen() || d.u.dlg.IsOpen() {
		t.Fatalf("granted %d, admin %v, question %v", f.granted.Load(), l.AsAdmin(), d.tq().IsOpen())
	}
	if err := d.runOn("Go GRANT"); err == nil {
		t.Error("Go GRANT ran in a folder that is not denied")
	}
	// Undo takes the right back; the tab shows the notice again.
	if err := d.runOn("Undo"); err != nil {
		t.Fatal(err)
	}
	d.waitFor("the notice", func() bool { d.frame(); return l.Denied })
	d.settle()
	if f.open.Load() || d.tq().IsOpen() || len(d.u.jobs.undo) != 0 || len(d.u.jobs.q.Snapshot()) != 0 {
		t.Errorf("open %v, question %v, %d more to undo", f.open.Load(), d.tq().IsOpen(), len(d.u.jobs.undo))
	}
}

// An error is the question of the job in the tab; no window follows it.
func TestGrantAccessFails(t *testing.T) {
	d, f := grantDriver(t, &fs.PathError{Op: "grant", Path: "x", Err: fs.ErrPermission})
	d.u.lister().DeniedAdmin = true // tried in vain: granting may still work
	if err := d.runOn("Go GRANT"); err != nil {
		t.Fatal(err)
	}
	d.tabDialogIs("Grant permanent access?")
	d.key(key.NameLeftArrow, 0)
	d.key(key.NameReturn, 0)
	d.waitFor("the error", func() bool { d.frame(); return d.tq().IsOpen() && d.tq().Title == "Cannot grant access" })
	d.key(key.NameRightArrow, 0) // from Retry to Skip: the job ends with the error
	d.key(key.NameReturn, 0)
	d.waitFor("the end of the question", func() bool { d.frame(); return !d.tq().IsOpen() })
	d.settle()
	if !d.u.lister().Denied || f.granted.Load() != 1 || len(d.u.jobs.q.Snapshot()) != 0 {
		t.Errorf("denied %v, granted %d", d.u.lister().Denied, f.granted.Load())
	}
}

// Tabs below the folder list again, those beside it and those loading do not.
func TestRightsChanged(t *testing.T) {
	d, f := grantDriver(t, nil)
	f.open.Store(true)
	d.u.ws.RightsChanged(filepath.Dir(f.dir) + "x")
	d.settle()
	if !d.u.lister().Denied {
		t.Fatal("a tab beside the folder was listed again")
	}
	d.u.ws.RightsChanged(filepath.Dir(f.dir))
	d.settle()
	if d.u.lister().Denied {
		t.Fatal("the tab below was not listed again")
	}
}

// A declined prompt reaches the jobs as the error they know.
func TestElevateErr(t *testing.T) {
	if err := elevateErr(elevation.ErrDeclined); !errors.Is(err, job.ErrElevationDeclined) {
		t.Errorf("declined: %v", err)
	}
	if other := errors.New("no pipe"); elevateErr(other) != other {
		t.Error("another error changed")
	}
}

// swapRealFolder makes f tell where a folder lies.
func swapRealFolder(t *testing.T, f func(string) (platform.Folder, error)) {
	old := realFolder
	realFolder = f
	t.Cleanup(func() { realFolder = old })
}

// The question names the place of the folder if it is another one, and the job
// gets it, with the folder that lay there before the question.
func TestGrantAccessPlace(t *testing.T) {
	for _, place := range []string{"", `D:\else\where`} {
		d, f := grantDriver(t, nil)
		want := place
		if want == "" {
			want = f.dir
		}
		swapRealFolder(t, func(string) (platform.Folder, error) { return platform.Folder{Path: want, ID: "asked"}, nil })
		if err := d.runOn("Go GRANT"); err != nil {
			t.Fatal(err)
		}
		d.waitFor("the question", func() bool { d.frame(); return d.tq().IsOpen() })
		if q := d.tq(); !strings.Contains(q.Text, f.dir) || strings.Contains(q.Text, "really lies") != (place != "") || !strings.Contains(q.Text, want) {
			t.Errorf("place %q: %s", place, q.Text)
		}
		swapRealFolder(t, func(string) (platform.Folder, error) { return platform.Folder{Path: want, ID: "later"}, nil })
		d.key(key.NameLeftArrow, 0)
		d.key(key.NameReturn, 0)
		d.waitFor("the list", func() bool { d.frame(); return !d.u.lister().Missing })
		if got, _ := f.place.Load().(platform.Folder); got.Path != want || got.ID != "asked" {
			t.Errorf("granted to %+v, want the folder asked about at %q", got, want)
		}
	}
}

// Without a place there is no question; neither if the tab went elsewhere
// while it was looked up.
func TestGrantAccessNoQuestion(t *testing.T) {
	d, f := grantDriver(t, nil)
	swapRealFolder(t, func(string) (platform.Folder, error) { return platform.Folder{}, errors.New("no such place") })
	d.click(d.missingButton(0, 1))
	d.waitFor("the message", func() bool { d.frame(); return d.tq().IsOpen() })
	if q := d.tq(); strings.Contains(q.Title, "Grant") || !strings.Contains(q.Text, "no such place") {
		t.Errorf("%s: %s", q.Title, q.Text)
	}
	if f.granted.Load() != 0 {
		t.Error("granted")
	}

	d, f = grantDriver(t, nil)
	asked, answer := make(chan struct{}), make(chan struct{})
	swapRealFolder(t, func(p string) (platform.Folder, error) {
		close(asked)
		<-answer
		return platform.Folder{Path: p}, nil
	})
	d.click(d.missingButton(0, 1))
	d.frame()
	<-asked
	d.u.lister().Navigate(filepath.Dir(f.dir))
	close(answer)
	d.waitFor("the end of the command", func() bool { return len(d.tv().waiting) == 0 })
	d.settle()
	if d.tq().IsOpen() || d.u.dlg.IsOpen() {
		t.Error("asked for a folder the tab left")
	}
}
