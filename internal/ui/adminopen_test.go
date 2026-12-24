package ui

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// adminDriver shows the notice of root/sub, denied without administrator
// rights; open stands in for the helper.
func adminDriver(t *testing.T, open func(ctx context.Context, dir string) (vfs.Provider, func(), error)) (d *uiDriver, sub string) {
	return adminDriverFS(t, open, func(sub string) vfs.Provider { return denyListFS{deny: sub} })
}

// adminDriverFS is adminDriver with the file system of the user from user,
// which must deny sub.
func adminDriverFS(t *testing.T, open func(ctx context.Context, dir string) (vfs.Provider, func(), error), user func(sub string) vfs.Provider) (d *uiDriver, sub string) {
	t.Helper()
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	root := t.TempDir()
	sub = filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "a.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	oldFS, oldOpen := localFS, openAdmin
	localFS = func() vfs.Provider { return user(sub) }
	openAdmin = func(*Window) func(context.Context, string) (vfs.Provider, func(), error) { return open }
	t.Cleanup(func() { localFS, openAdmin = oldFS, oldOpen })
	d = newDriver(t)
	d.u.Open(root)
	d.settle()
	if err := d.runOn("Go ADMIN"); err == nil {
		t.Fatal("Go ADMIN in a folder shown ran")
	}
	d.u.lister().Navigate(sub)
	d.settle()
	if !d.u.lister().Denied {
		t.Fatal("not denied")
	}
	return d, sub
}

// "Open as admin" in the notice lists the folder; the status bar says so.
func TestOpenAsAdmin(t *testing.T) {
	var asked atomic.Int32
	hold := make(chan struct{})
	d, sub := adminDriver(t, func(context.Context, string) (vfs.Provider, func(), error) {
		asked.Add(1)
		<-hold // the UAC prompt
		return local.FS{}, func() {}, nil
	})
	l := d.u.lister()
	if s := missingLabels(l); s[0] != "Open as admin" || len(s) != 5 || s[1] != "Grant access…" || !d.tv().missing.enabled[0] {
		t.Fatalf("buttons %v, enabled %v", s, d.tv().missing.enabled)
	}
	d.click(d.missingButton(0, 0))
	d.waitFor("the prompt", func() bool { return asked.Load() == 1 })
	d.frame()
	if d.tv().missing.enabled[0] {
		t.Error("the button is enabled while the prompt is open")
	}
	close(hold)
	d.settle()
	if l.Missing || l.Path != sub || l.Len() != 1 || !strings.Contains(d.u.status(l).Left, "as admin") {
		t.Fatalf("missing %v, path %q, rows %d, status %q", l.Missing, l.Path, l.Len(), d.u.status(l).Left)
	}
	l.Up()
	d.settle()
	if s := d.u.status(l).Left; strings.Contains(s, "admin") {
		t.Errorf("status outside %q", s)
	}
}

// What came of the attempt is said in the notice, never in a dialog.
func TestOpenAsAdminFails(t *testing.T) {
	for _, c := range []struct {
		fs      vfs.Provider
		err     error
		reason  string
		enabled bool
	}{
		{nil, app.ErrAdminDeclined, "", true},
		{nil, errors.New("no pipe"), "No administrator rights: no pipe", true},
		{denyListFS{}, nil, "Administrator rights are not enough", false},
	} {
		d, _ := adminDriver(t, func(_ context.Context, dir string) (vfs.Provider, func(), error) {
			if c.err != nil {
				return nil, nil, c.err
			}
			return denyListFS{deny: dir}, func() {}, nil
		})
		if err := d.runOn("Go ADMIN"); err != nil {
			t.Fatal(err)
		}
		d.settle()
		l := d.u.lister()
		if !l.Denied || missingReason(l) != c.reason || d.tv().missing.enabled[0] != c.enabled || d.u.dlg.IsOpen() || d.tq().IsOpen() {
			t.Errorf("%v: denied %v, reason %q, enabled %v, dialog %v", c.err, l.Denied, missingReason(l), d.tv().missing.enabled, d.u.dlg.IsOpen())
		}
	}
}

// The refusals of the helper reach the lister as missing rights.
func TestAdminErr(t *testing.T) {
	for err, want := range map[error]error{
		elevate.ErrGone:                             app.ErrAdminEnded,
		elevate.ErrNotLeased:                        app.ErrAdminEnded,
		fmt.Errorf("%w: x", elevate.ErrOutsideJob):  app.ErrAdminOutside,
		fmt.Errorf("%w: x", elevate.ErrForeignLink): app.ErrAdminOutside,
	} {
		if got := adminErr(err); got != want || !errors.Is(got, fs.ErrPermission) {
			t.Errorf("%v: %v", err, got)
		}
	}
	if err := adminErr(fs.ErrNotExist); err != fs.ErrNotExist {
		t.Errorf("not found: %v", err)
	}
	if adminErr(nil) != nil {
		t.Error("nil became an error")
	}
}

// goneFS is the helper's file system after its end.
type goneFS struct{ local.FS }

func (goneFS) Watch(context.Context, string, func(vfs.Changes)) error { return elevate.ErrGone }

// adminFS passes the watch on, with the errors the lister knows.
func TestAdminWatch(t *testing.T) {
	if err := (adminFS{goneFS{}}).Watch(t.Context(), "", nil); err != app.ErrAdminEnded {
		t.Errorf("helper ended: %v", err)
	}
	if err := (adminFS{struct{ vfs.Provider }{}}).Watch(t.Context(), "", nil); err != vfs.ErrUnsupported {
		t.Errorf("no watcher: %v", err)
	}
	for fs, watched := range map[vfs.Provider]bool{local.FS{}: true, goneFS{}: false} {
		d, _ := adminDriver(t, func(context.Context, string) (vfs.Provider, func(), error) {
			return adminFS{fs}, func() {}, nil
		})
		if err := d.runOn("Go ADMIN"); err != nil {
			t.Fatal(err)
		}
		d.settle()
		l := d.u.lister()
		if !watched {
			d.waitFor("WatchFailed", func() bool { d.frame(); return l.WatchFailed })
		}
		if s := d.u.status(l).Left; !strings.Contains(s, "as admin") || strings.Contains(s, "not watched") == watched {
			t.Errorf("watched %v: status %q", watched, s)
		}
	}
}

// In a narrow tab the buttons of the notice go on to further rows, within
// the height ButtonsHeight says.
func TestNoticeButtonsWrap(t *testing.T) {
	d, _ := adminDriver(t, func(context.Context, string) (vfs.Provider, func(), error) { return nil, nil, app.ErrAdminDeclined })
	labels := missingLabels(d.u.lister())
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	btns := make([]widget.Button, len(labels))
	for _, w := range []int{1000, 200, 60} {
		gtx.Constraints.Max.X, gtx.Constraints.Max.Y = w, 1000
		got := widget.ButtonsWrapped(gtx, d.u.th, labels, btns, 0, nil).Size
		if h := widget.ButtonsHeight(gtx, d.u.th, labels, w); got.Y != h || (h > gtx.Dp(d.u.th.BarHeight)) != (w < 1000) {
			t.Errorf("width %d: height %d, ButtonsHeight %d", w, got.Y, h)
		}
	}
}
